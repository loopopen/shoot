package xwag

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"unicode"
)

// sourceIndex resolves struct types named by swag @Param comments.
// swag names a parameter from the json tag, then replaces that name with the
// form, header, or uri tag when the parameter location uses it.
type sourceIndex struct {
	moduleDir  string
	modulePath string
	byImport   map[string]*pkgSources
	byDir      map[string]*pkgSources
}

type pkgSources struct {
	importPath string
	name       string
	files      []*ast.File
	structs    map[string]*structDecl
}

type structDecl struct {
	file *ast.File
	typ  *ast.StructType
}

func indexSources(root string) (*sourceIndex, error) {
	index := &sourceIndex{
		byImport: map[string]*pkgSources{},
		byDir:    map[string]*pkgSources{},
	}
	index.moduleDir, index.modulePath = findModule(root)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		base := entry.Name()
		if !strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".shoot") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		pkg := index.byDir[dir]
		if pkg == nil {
			pkg = &pkgSources{
				importPath: index.importPath(dir),
				name:       file.Name.Name,
				structs:    map[string]*structDecl{},
			}
			index.byDir[dir] = pkg
			if pkg.importPath != "" {
				index.byImport[pkg.importPath] = pkg
			}
		}
		if file.Name.Name != pkg.name {
			return fmt.Errorf("%s package %s does not match %s", path, file.Name.Name, pkg.name)
		}
		pkg.files = append(pkg.files, file)
		collectStructs(file, pkg)
		return nil
	})
	return index, err
}

func collectStructs(file *ast.File, pkg *pkgSources) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok || typeSpec.Assign.IsValid() {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			pkg.structs[typeSpec.Name.Name] = &structDecl{file: file, typ: structType}
		}
	}
}

func findModule(root string) (string, string) {
	dir := root
	for {
		if modulePath, ok := readModulePath(filepath.Join(dir, "go.mod")); ok {
			return dir, modulePath
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ""
		}
		dir = parent
	}
}

func readModulePath(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && fields[0] == "module" {
			return fields[1], true
		}
	}
	return "", false
}

func (index *sourceIndex) importPath(dir string) string {
	if index.moduleDir == "" || index.modulePath == "" {
		return ""
	}
	rel, err := filepath.Rel(index.moduleDir, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return index.modulePath
	}
	return index.modulePath + "/" + rel
}

func (index *sourceIndex) structEnumFields(filename string, file *ast.File, schema, in string, known map[string]int) []namedSchema {
	decl, pkg, typeName := index.lookupStruct(filename, file, schema)
	if decl == nil {
		return nil
	}
	var fields []namedSchema
	index.walkStruct(decl, pkg, typeName, in, known, map[string]bool{}, &fields)
	return fields
}

func (index *sourceIndex) walkStruct(decl *structDecl, pkg *pkgSources, typeName, in string, known map[string]int, seen map[string]bool, fields *[]namedSchema) {
	key := pkg.importPath + "\x00" + pkg.name + "\x00" + typeName
	if seen[key] {
		return
	}
	seen[key] = true
	if decl.typ.Fields == nil {
		return
	}
	for _, field := range decl.typ.Fields.List {
		if skipSwaggerField(field) {
			continue
		}
		names := propertyNames(field)
		if len(names) == 0 {
			embedded, embeddedPkg, embeddedName := index.lookupStructExpr(decl.file, pkg, field.Type)
			if embedded != nil {
				index.walkStruct(embedded, embeddedPkg, embeddedName, in, known, seen, fields)
			}
			continue
		}
		schema, ok := enumSchema(decl.file, pkg, index, field.Type, known)
		if !ok {
			continue
		}
		for _, name := range names {
			*fields = append(*fields, namedSchema{name: overrideName(field, in, name), schema: schema})
		}
	}
}

func (index *sourceIndex) lookupStruct(filename string, file *ast.File, schema string) (*structDecl, *pkgSources, string) {
	qualifier, typeName, qualified := strings.Cut(schema, ".")
	if !qualified {
		typeName = schema
		if decl, pkg := index.lookupLocalStruct(filename, file, typeName); decl != nil {
			return decl, pkg, typeName
		}
		for _, pkg := range dotImported(index, file) {
			if decl := pkg.structs[typeName]; decl != nil {
				return decl, pkg, typeName
			}
		}
		return nil, nil, ""
	}
	for _, pkg := range index.pkgsForQualifier(file, qualifier) {
		if decl := pkg.structs[typeName]; decl != nil {
			return decl, pkg, typeName
		}
	}
	if file.Name.Name == qualifier {
		decl, pkg := index.lookupLocalStruct(filename, file, typeName)
		return decl, pkg, typeName
	}
	return nil, nil, ""
}

func (index *sourceIndex) lookupStructExpr(file *ast.File, pkg *pkgSources, expr ast.Expr) (*structDecl, *pkgSources, string) {
	qualifier, typeName, ok := typeNameOf(expr)
	if !ok {
		return nil, nil, ""
	}
	if qualifier == "" {
		if decl := pkg.structs[typeName]; decl != nil {
			return decl, pkg, typeName
		}
		for _, imported := range dotImported(index, file) {
			if decl := imported.structs[typeName]; decl != nil {
				return decl, imported, typeName
			}
		}
		return nil, nil, ""
	}
	for _, imported := range index.pkgsForQualifier(file, qualifier) {
		if decl := imported.structs[typeName]; decl != nil {
			return decl, imported, typeName
		}
	}
	if qualifier == pkg.name {
		if decl := pkg.structs[typeName]; decl != nil {
			return decl, pkg, typeName
		}
	}
	return nil, nil, ""
}

func enumSchema(file *ast.File, pkg *pkgSources, index *sourceIndex, expr ast.Expr, known map[string]int) (string, bool) {
	qualifier, typeName, ok := typeNameOf(expr)
	if !ok {
		return "", false
	}
	var candidates []string
	if qualifier == "" {
		candidates = append(candidates, pkg.name+"."+typeName)
		for _, imported := range dotImported(index, file) {
			candidates = append(candidates, imported.name+"."+typeName)
		}
	} else {
		for _, imported := range index.pkgsForQualifier(file, qualifier) {
			candidates = append(candidates, imported.name+"."+typeName)
		}
		if qualifier == pkg.name {
			candidates = append(candidates, pkg.name+"."+typeName)
		}
	}
	for _, schema := range candidates {
		if _, ok := known[schema]; ok {
			return schema, true
		}
	}
	return "", false
}

func typeNameOf(expr ast.Expr) (string, string, bool) {
	switch typed := expr.(type) {
	case *ast.StarExpr:
		return typeNameOf(typed.X)
	case *ast.Ident:
		return "", typed.Name, true
	case *ast.SelectorExpr:
		qualifier, ok := typed.X.(*ast.Ident)
		if !ok {
			return "", "", false
		}
		return qualifier.Name, typed.Sel.Name, true
	default:
		return "", "", false
	}
}

func (index *sourceIndex) pkgsForQualifier(file *ast.File, qualifier string) []*pkgSources {
	var matched []*pkgSources
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		imported := index.byImport[path]
		if spec.Name != nil {
			if spec.Name.Name == qualifier && imported != nil {
				return []*pkgSources{imported}
			}
			continue
		}
		if imported != nil && imported.name == qualifier {
			matched = append(matched, imported)
		}
	}
	return matched
}

func dotImported(index *sourceIndex, file *ast.File) []*pkgSources {
	var matched []*pkgSources
	for _, spec := range file.Imports {
		if spec.Name == nil || spec.Name.Name != "." {
			continue
		}
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if imported := index.byImport[path]; imported != nil {
			matched = append(matched, imported)
		}
	}
	return matched
}

func (index *sourceIndex) lookupLocalStruct(filename string, file *ast.File, typeName string) (*structDecl, *pkgSources) {
	pkg := index.byDir[filepath.Dir(filename)]
	if pkg == nil || file.Name.Name != pkg.name {
		return nil, nil
	}
	decl := pkg.structs[typeName]
	if decl == nil {
		return nil, nil
	}
	return decl, pkg
}

func skipSwaggerField(field *ast.Field) bool {
	if len(field.Names) > 0 && !ast.IsExported(field.Names[0].Name) {
		return true
	}
	if field.Tag == nil {
		return false
	}
	tag := structTag(field)
	if strings.EqualFold(tag.Get("swaggerignore"), "true") {
		return true
	}
	return tagHead(tag, "json") == "-"
}

func propertyNames(field *ast.Field) []string {
	if len(field.Names) > 1 {
		names := make([]string, len(field.Names))
		for i, name := range field.Names {
			names[i] = lowerCamel(name.Name)
		}
		return names
	}
	if field.Tag != nil {
		tag := structTag(field)
		if name := tagHead(tag, "json"); name != "" {
			return []string{name}
		}
		if name := tagHead(tag, "form"); name != "" {
			return []string{name}
		}
	}
	if len(field.Names) == 0 {
		return nil
	}
	return []string{lowerCamel(field.Names[0].Name)}
}

func overrideName(field *ast.Field, in, fallback string) string {
	tag := structTag(field)
	var key string
	switch in {
	case "query", "formdata":
		key = "form"
	case "header":
		key = "header"
	case "path":
		key = "uri"
	}
	if key != "" {
		if name := tagHead(tag, key); name != "" {
			return name
		}
	}
	return fallback
}

func structTag(field *ast.Field) reflect.StructTag {
	if field.Tag == nil {
		return ""
	}
	return reflect.StructTag(strings.Trim(field.Tag.Value, "`"))
}

func tagHead(tag reflect.StructTag, key string) string {
	value := strings.TrimSpace(strings.Split(tag.Get(key), ",")[0])
	return strings.TrimRight(value, "[]")
}

// lowerCamel matches swag's default struct property names.
func lowerCamel(name string) string {
	runes := []rune(name)
	out := make([]rune, len(runes))
	flag := false
	for i, curr := range runes {
		if (i == 0 && unicode.IsUpper(curr)) || (flag && unicode.IsUpper(curr)) {
			out[i] = unicode.ToLower(curr)
			flag = true
			continue
		}
		out[i] = curr
		flag = false
	}
	return string(out)
}
