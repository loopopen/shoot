package swagfix

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/loopopen/shoot/internal/transfer"
)

type enumValue struct {
	name    string
	value   string
	comment string
}

type enumDef struct {
	schema string
	values []enumValue
}

func collect(root string, enumCase transfer.Case) ([]enumDef, error) {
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
		if !strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".shoot") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		group := byDir[dir]
		if group == nil {
			group = &dirEnums{pkg: file.Name.Name, types: map[string][]enumValue{}}
			byDir[dir] = group
		}
		if file.Name.Name != group.pkg {
			return fmt.Errorf("%s package %s does not match %s", path, file.Name.Name, group.pkg)
		}
		intTypes := integerTypes(file)
		for name := range intTypes {
			group.intTypes = appendSeen(group.intTypes, name)
		}
		collectConsts(file, group, enumCase)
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
	return defs, nil
}

type dirEnums struct {
	pkg      string
	intTypes []string
	order    []string
	types    map[string][]enumValue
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

func collectConsts(file *ast.File, group *dirEnums, enumCase transfer.Case) {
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
				if constName == "_" || constName == typeName+"Unknow" || !strings.HasPrefix(constName, typeName) {
					continue
				}
				group.types[typeName] = append(group.types[typeName], enumValue{
					name:    constName,
					value:   enumCase.Apply(strings.TrimPrefix(constName, typeName)),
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
