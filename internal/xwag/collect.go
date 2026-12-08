package xwag

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type enumValue struct {
	name    string
	value   string
	comment string
}

type enumDef struct {
	schema   string
	values   []enumValue
	bindings []paramBinding
}

type paramBinding struct {
	path   string
	method string
	name   string
	in     string
}

func collect(root string, strict bool) ([]enumDef, error) {
	byDir := map[string]*dirEnums{}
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
		if !strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") {
			return nil
		}
		generatedEnum := strings.Contains(base, ".shootenum")
		if strings.Contains(base, ".shoot") && !generatedEnum {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		group := byDir[dir]
		if group == nil {
			group = &dirEnums{
				pkg:              file.Name.Name,
				types:            map[string][]enumValue{},
				generatedStrings: map[string]map[string]string{},
			}
			byDir[dir] = group
		}
		if file.Name.Name != group.pkg {
			return fmt.Errorf("%s package %s does not match %s", path, file.Name.Name, group.pkg)
		}
		if generatedEnum {
			return collectGeneratedStrings(file, group)
		}
		intTypes := integerTypes(file)
		for name := range intTypes {
			group.intTypes = appendSeen(group.intTypes, name)
		}
		collectConsts(file, group)
		return nil
	})
	if err != nil {
		return nil, err
	}

	var defs []enumDef
	seen := map[string]string{}
	for _, group := range byDir {
		intSet := map[string]bool{}
		for _, name := range group.intTypes {
			intSet[name] = true
		}
		for _, typeName := range group.order {
			if !intSet[typeName] {
				continue
			}
			values := group.types[typeName]
			if len(values) == 0 {
				continue
			}
			generatedStrings := group.generatedStrings[typeName]
			if len(generatedStrings) == 0 {
				if strict {
					return nil, fmt.Errorf("enum %s.%s has no generated string map; run shoot enum first", group.pkg, typeName)
				}
				continue
			}
			for i := range values {
				generated, ok := generatedStrings[values[i].name]
				if !ok {
					return nil, fmt.Errorf("enum %s.%s constant %s is missing from its generated string map; rerun shoot enum", group.pkg, typeName, values[i].name)
				}
				values[i].value = generated
			}
			schema := group.pkg + "." + typeName
			signature := signatureOf(values)
			if prev, ok := seen[schema]; ok && prev != signature {
				return nil, fmt.Errorf("duplicate enum %s", schema)
			}
			if _, ok := seen[schema]; ok {
				continue
			}
			seen[schema] = signature
			defs = append(defs, enumDef{schema: schema, values: values})
		}
	}
	if len(defs) == 0 {
		return nil, fmt.Errorf("%s has no integer enums", root)
	}
	if err := collectParamBindings(root, defs); err != nil {
		return nil, err
	}
	return defs, nil
}

// collectParamBindings preserves the Go enum type that swag drops when it
// expands a parameter into an inline OpenAPI schema. A primitive @Param keeps
// its own name. A struct @Param is expanded by swag into one parameter per
// field, so each integer-enum field is bound under the name swag emits.
// A binding is identified by operation path, method, parameter location, and name.
func collectParamBindings(root string, defs []enumDef) error {
	bySchema := make(map[string]int, len(defs))
	for i := range defs {
		bySchema[defs[i].schema] = i
	}
	sources, err := indexSources(root)
	if err != nil {
		return err
	}

	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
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
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Doc == nil {
				continue
			}
			params, routers := parseSwagAnnotations(fn.Doc)
			for _, param := range params {
				for _, field := range paramSchemas(sources, bySchema, path, file, param) {
					index, ok := bySchema[field.schema]
					if !ok {
						continue
					}
					for _, router := range routers {
						binding := paramBinding{
							path:   router.path,
							method: router.method,
							name:   field.name,
							in:     param.in,
						}
						defs[index].bindings = appendBinding(defs[index].bindings, binding)
					}
				}
			}
		}
		return nil
	})
}

type namedSchema struct {
	name   string
	schema string
}

// paramSchemas returns the OpenAPI parameter names that still carry param's
// enum type after swag parsing. Struct parameters in query, formData, header,
// and path are flattened to their enum fields.
func paramSchemas(sources *sourceIndex, bySchema map[string]int, filename string, file *ast.File, param annotatedParam) []namedSchema {
	if _, ok := bySchema[param.schema]; ok {
		return []namedSchema{{name: param.name, schema: param.schema}}
	}
	switch param.in {
	case "query", "formdata", "header", "path":
	default:
		return nil
	}
	fields := sources.structEnumFields(filename, file, param.schema, param.in, bySchema)
	out := make([]namedSchema, 0, len(fields))
	for _, field := range fields {
		if _, ok := bySchema[field.schema]; !ok {
			continue
		}
		out = append(out, field)
	}
	return out
}

type annotatedParam struct {
	name   string
	in     string
	schema string
}

type annotatedRouter struct {
	path   string
	method string
}

func parseSwagAnnotations(group *ast.CommentGroup) ([]annotatedParam, []annotatedRouter) {
	var params []annotatedParam
	var routers []annotatedRouter
	for _, comment := range group.List {
		text := strings.TrimSpace(comment.Text)
		text = strings.TrimPrefix(text, "//")
		text = strings.TrimPrefix(text, "/*")
		text = strings.TrimSuffix(text, "*/")
		for _, line := range strings.Split(text, "\n") {
			fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "*")))
			if len(fields) == 0 {
				continue
			}
			switch strings.ToLower(fields[0]) {
			case "@param":
				if len(fields) >= 4 {
					params = append(params, annotatedParam{
						name:   fields[1],
						in:     strings.ToLower(fields[2]),
						schema: fields[3],
					})
				}
			case "@router":
				if len(fields) >= 3 {
					routers = append(routers, annotatedRouter{
						path:   fields[1],
						method: strings.ToLower(strings.Trim(fields[2], "[]")),
					})
				}
			}
		}
	}
	return params, routers
}

func appendBinding(bindings []paramBinding, binding paramBinding) []paramBinding {
	for _, existing := range bindings {
		if existing == binding {
			return bindings
		}
	}
	return append(bindings, binding)
}

type dirEnums struct {
	pkg              string
	intTypes         []string
	order            []string
	types            map[string][]enumValue
	generatedStrings map[string]map[string]string
}

// collectGeneratedStrings reads the exact enum strings emitted by shoot enum.
// Each enum has its own map[EnumType]string, so different enum types can use
// different -case settings in the same package.
func collectGeneratedStrings(file *ast.File, group *dirEnums) error {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, expression := range valueSpec.Values {
				literal, ok := expression.(*ast.CompositeLit)
				if !ok {
					continue
				}
				typeName, ok := enumStringMapType(literal.Type)
				if !ok {
					continue
				}
				values := group.generatedStrings[typeName]
				if values == nil {
					values = map[string]string{}
					group.generatedStrings[typeName] = values
				}
				for _, element := range literal.Elts {
					pair, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					name, ok := pair.Key.(*ast.Ident)
					if !ok || !strings.HasPrefix(name.Name, typeName) {
						continue
					}
					text, ok := pair.Value.(*ast.BasicLit)
					if !ok || text.Kind != token.STRING {
						continue
					}
					value, err := strconv.Unquote(text.Value)
					if err != nil {
						return fmt.Errorf("invalid generated enum string %s.%s: %w", typeName, name.Name, err)
					}
					if previous, exists := values[name.Name]; exists && previous != value {
						return fmt.Errorf("conflicting generated enum string %s.%s: %q and %q", typeName, name.Name, previous, value)
					}
					values[name.Name] = value
				}
			}
		}
	}
	return nil
}

func enumStringMapType(expression ast.Expr) (string, bool) {
	mapType, ok := expression.(*ast.MapType)
	if !ok {
		return "", false
	}
	key, keyOK := mapType.Key.(*ast.Ident)
	value, valueOK := mapType.Value.(*ast.Ident)
	if !keyOK || !valueOK || value.Name != "string" {
		return "", false
	}
	return key.Name, true
}

func integerTypes(file *ast.File) map[string]bool {
	found := map[string]bool{}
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
			ident, ok := typeSpec.Type.(*ast.Ident)
			if ok && isIntegerType(ident.Name) {
				found[typeSpec.Name.Name] = true
			}
		}
	}
	return found
}

func collectConsts(file *ast.File, group *dirEnums) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		typeName := ""
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if valueSpec.Type == nil && len(valueSpec.Values) > 0 {
				typeName = ""
				continue
			}
			if valueSpec.Type != nil {
				ident, ok := valueSpec.Type.(*ast.Ident)
				if !ok {
					typeName = ""
					continue
				}
				typeName = ident.Name
			}
			if typeName == "" {
				continue
			}
			for _, name := range valueSpec.Names {
				constName := name.Name
				if constName == "_" || !strings.HasPrefix(constName, typeName) {
					continue
				}
				group.types[typeName] = append(group.types[typeName], enumValue{
					name:    constName,
					comment: commentText(valueSpec.Comment),
				})
				group.order = appendSeen(group.order, typeName)
			}
		}
	}
}

func appendSeen(list []string, name string) []string {
	for _, item := range list {
		if item == name {
			return list
		}
	}
	return append(list, name)
}

func signatureOf(values []enumValue) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = value.name + "\x00" + value.value + "\x00" + value.comment
	}
	return strings.Join(parts, "\x01")
}

func isIntegerType(name string) bool {
	switch name {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return true
	default:
		return false
	}
}

func commentText(group *ast.CommentGroup) string {
	if group == nil {
		return ""
	}
	var parts []string
	for _, comment := range group.List {
		text := strings.TrimSpace(comment.Text)
		text = strings.TrimPrefix(text, "//")
		text = strings.TrimPrefix(text, "/*")
		text = strings.TrimSuffix(text, "*/")
		text = strings.TrimSpace(text)
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " ")
}
