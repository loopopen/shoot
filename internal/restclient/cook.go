package restclient

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/loopopen/shoot/internal/shoot"
	"github.com/loopopen/shoot/internal/tools/logx"
)

func (g *Generator) cookClient(typeName string) {
	g.data.SigMap = make(map[string]string)
	g.data.HTTPMethodMap = make(map[string]string)
	g.data.PathMap = make(map[string]string)
	g.data.AliasMap = make(map[string]map[string]string)
	g.data.PathParamsMap = make(map[string][]string)
	g.data.QueryParamsMap = make(map[string][]string)
	g.data.QueryOptMap = make(map[string]map[string]string)
	g.data.IsParamPtrMap = make(map[string]map[string]bool)
	g.data.BodyParamMap = make(map[string]string)
	g.data.QueryDictMap = make(map[string]string)
	g.data.ReturnResultMap = make(map[string]returnModel)
	g.data.ReturnErrorMap = make(map[string]returnModel)
	g.data.ErrReturnMap = make(map[string]string)
	g.data.CtxParamMap = make(map[string]string)
	g.data.RequestOptionsMap = make(map[string]string)
	g.data.ResponseMap = make(map[string]bool)
	g.data.StreamResponseMap = make(map[string]bool)
	g.data.StaticHeaders = make(map[string]string)
	g.data.MethodHeadersMap = make(map[string]map[string]string)
	g.data.DefaultHeaders = map[string]map[string]string{}
	g.data.BodyHTTPMethods = []string{http.MethodPost, http.MethodPut, http.MethodPatch}

	for _, f := range g.Pkg().Syntax {
		ast.Inspect(f, func(n ast.Node) bool {
			if !g.testNode(typeName, n) {
				return true
			}

			ts, _ := n.(*ast.TypeSpec)
			iface, _ := ts.Type.(*ast.InterfaceType)
			for _, field := range iface.Methods.List {
				//shoot.Rest[Client]
				//todo:
				if len(field.Names) == 0 {
					if field.Doc != nil {
						headers := parseHeaders(field.Doc.Text(), g.flags.sign)
						for k, v := range headers {
							g.data.StaticHeaders[k] = v
						}
					}
				} else {
					ftype, ok := field.Type.(*ast.FuncType)
					if !ok {
						continue
					}

					doc := field.Doc.Text()
					methodName := field.Names[0].Name
					g.data.SigMap[methodName] = g.generatedMethodSignature(field)
					g.data.MethodHeadersMap[methodName] = parseHeaders(doc, g.flags.sign)

					if field.Doc == nil {
						logx.Warnf("method %s without comments will be ignored", methodName)
						continue
					}

					httpMethod, path, pathParams, ok := parsePath(doc, g.flags.sign) //pathParams ~ [id]
					if !ok {
						logx.Warnf("method %s with bad comments will be ignored", methodName)
						continue
					}

					g.data.MethodList = append(g.data.MethodList, methodName)

					g.data.HTTPMethodMap[methodName] = httpMethod //http mehod
					g.data.PathMap[methodName] = path             //http path

					asMap := parseAlias(doc, g.flags.sign) //userID -> id
					reversMap := make(map[string]string)   //id -> userID
					for k, v := range asMap {
						reversMap[v] = k
					}
					g.data.AliasMap[methodName] = asMap

					var realPathParams []string
					for _, name := range pathParams {
						if real, ok := reversMap[name]; ok {
							realPathParams = append(realPathParams, real) //fix path param
						} else {
							realPathParams = append(realPathParams, name)
						}
					}
					g.data.PathParamsMap[methodName] = realPathParams

					//------------Params---------------
					if g.data.IsParamPtrMap[methodName] == nil {
						g.data.IsParamPtrMap[methodName] = make(map[string]bool)
					}
					if ftype.Params != nil {
						for _, param := range ftype.Params.List {
							if len(param.Names) == 0 {
								logx.Fatalf("method %s has an unnamed parameter; all REST client parameters must be named", methodName)
							}
							for _, name := range param.Names {
								if err := g.handleExpr(param.Type, name, methodName, httpMethod); err != nil {
									logx.Fatalf("%s", err)
								}
								if _, ok := param.Type.(*ast.StarExpr); ok {
									g.data.IsParamPtrMap[methodName][name.Name] = true
								}
							}
						}
					}

					//------------Results---------------
					n := 0
					if ftype.Results != nil {
						n = len(ftype.Results.List)
					}
					if n < 2 {
						logx.Fatalf("method %s should at least return response and error", methodName)
					}
					if n > 4 {
						logx.Fatalf("method %s must not return more than four values", methodName)
					}

					switch responseClassOf(g.Pkg().TypesInfo.TypeOf(ftype.Results.List[n-2].Type)) {
					case responseWrapped:
						g.data.ResponseMap[methodName] = true
					case responseStream:
						g.data.StreamResponseMap[methodName] = true
					case responseRaw:
						// Kept for source compatibility. New clients should return
						// *rest.Response so parsed bodies remain inspectable.
					default:
						logx.Fatalf("the second to last return value of method %s must be *rest.Response, *rest.StreamResponse, or *http.Response", methodName)
					}
					if !isErrorType(g.Pkg().TypesInfo.TypeOf(ftype.Results.List[n-1].Type)) {
						logx.Fatalf("the last return value of method %s must be an error", methodName)
					}

					// Values before the response are models. One model is shared by
					// success and failure. Two models split 2xx and every other status.
					modelCount := n - 2
					if modelCount > 0 {
						if g.data.StreamResponseMap[methodName] {
							logx.Fatalf("method %s cannot return a decoded result with *rest.StreamResponse", methodName)
						}
						for i := 0; i < modelCount; i++ {
							if len(ftype.Results.List[i].Names) > 0 {
								logx.Fatalf("method %s with named return list is not supported", methodName)
							}
						}
						name, isPtr := getReturnTypeName(ftype.Results.List[0].Type)
						g.data.ReturnResultMap[methodName] = returnModel{Type: name, IsPtr: isPtr}
						if modelCount == 2 {
							name, isPtr = getReturnTypeName(ftype.Results.List[1].Type)
							g.data.ReturnErrorMap[methodName] = returnModel{Type: name, IsPtr: isPtr}
						}
					}
					g.data.ErrReturnMap[methodName] = strings.Repeat("nil, ", n-1) + "err"
					g.data.DefaultHeaders[methodName] = methodDefaultHeaders(
						g.data.ReturnResultMap[methodName].Type != "" || g.data.ReturnErrorMap[methodName].Type != "",
						g.data.BodyParamMap[methodName] != "",
					)

					//todo: check alias={a:alias}, a exists?
				}
			}
			return false
		})
	}
}

// responseClass is the kind of response result a REST method returns.
type responseClass int

const (
	responseInvalid responseClass = iota
	responseWrapped               // *rest.Response
	responseStream                // *rest.StreamResponse
	responseRaw                   // *http.Response
)

// responseClassOf classifies typ by identity.
// Import names are irrelevant, and type aliases match their target.
// A defined type is distinct even when its underlying type is the same.
func responseClassOf(typ types.Type) responseClass {
	if typ == nil {
		return responseInvalid
	}
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok {
		return responseInvalid
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return responseInvalid
	}
	path, name := named.Obj().Pkg().Path(), named.Obj().Name()
	switch {
	case path == shoot.SelfPkgPath+"/rest" && name == "Response":
		return responseWrapped
	case path == shoot.SelfPkgPath+"/rest" && name == "StreamResponse":
		return responseStream
	case path == "net/http" && name == "Response":
		return responseRaw
	default:
		return responseInvalid
	}
}

// isErrorType reports whether typ is the predeclared error type.
// An alias of error matches; a defined error type does not.
func isErrorType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	return types.Identical(typ, types.Universe.Lookup("error").Type())
}

func exprToString(expr ast.Expr) string {
	var buf bytes.Buffer
	err := printer.Fprint(&buf, token.NewFileSet(), expr)
	if err != nil {
		logx.Fatalf("print expr: %s", err)
	}
	return buf.String()
}

// generatedMethodSignature is the method signature copied into the generated
// client. The rest package is always spelled shootrest, matching the import
// in the template, whatever local name the source file used.
func (g *Generator) generatedMethodSignature(method *ast.Field) string {
	sig := methodSignature(method)
	ftype, ok := method.Type.(*ast.FuncType)
	if !ok {
		return sig
	}
	seen := map[string]bool{}
	ast.Inspect(ftype, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok || seen[ident.Name] {
			return true
		}
		pkgName, ok := g.Pkg().TypesInfo.Uses[ident].(*types.PkgName)
		if !ok || pkgName.Imported() == nil || pkgName.Imported().Path() != shoot.SelfPkgPath+"/rest" {
			return true
		}
		seen[ident.Name] = true
		if ident.Name != "shootrest" {
			sig = replacePkgQualifier(sig, ident.Name, "shootrest")
		}
		return true
	})
	return sig
}

// replacePkgQualifier rewrites a package selector prefix.
// A name that only ends with the qualifier, such as shootrest, is left alone.
func replacePkgQualifier(sig, from, to string) string {
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(from) + `\.`)
	return re.ReplaceAllString(sig, "${1}"+to+".")
}

func methodSignature(method *ast.Field) string {
	funcName := method.Names[0].Name
	funcType, ok := method.Type.(*ast.FuncType)
	if !ok {
		return ""
	}

	params := formatFieldList(funcType.Params)
	results := formatFieldList(funcType.Results)

	if results != "" {
		return fmt.Sprintf("%s(%s) (%s)", funcName, params, results)
	}
	return fmt.Sprintf("%s(%s)", funcName, params)
}

func formatFieldList(fl *ast.FieldList) string {
	if fl == nil || len(fl.List) == 0 {
		return ""
	}
	var parts []string
	for _, f := range fl.List {
		typeStr := exprToString(f.Type)
		if len(f.Names) == 0 {
			parts = append(parts, typeStr)
		} else {
			for _, name := range f.Names {
				parts = append(parts, fmt.Sprintf("%s %s", name.Name, typeStr))
			}
		}
	}
	return strings.Join(parts, ", ")
}

// methodDefaultHeaders sets Accept only when the response is decoded as JSON,
// and Content-Type only when the method sends a JSON body.
func methodDefaultHeaders(jsonResult, jsonBody bool) map[string]string {
	headers := make(map[string]string)
	if jsonResult {
		headers["Accept"] = "application/json"
	}
	if jsonBody {
		headers["Content-Type"] = "application/json"
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

func parseHeaders(doc, sign string) map[string]string {
	headers := make(map[string]string)
	regHeaders := regexp.MustCompile(regexp.QuoteMeta(sign) + `.*?\bheaders=((?:\s*{[^\n]+},?)+)`)
	ms := regHeaders.FindStringSubmatch(doc)
	if len(ms) > 0 {
		kvMap := parseKV(ms[1])
		for k, v := range kvMap {
			headers[k] = v
		}
	}
	return headers
}

func parseKV(str string) map[string]string {
	regKV := regexp.MustCompile(`{([\w|-]+)\W*:\W*([^}]+)}`)
	kvLst := regKV.FindAllStringSubmatch(str, -1)
	if len(kvLst) == 0 {
		return nil
	}
	kvMap := make(map[string]string)
	for _, kv := range kvLst {
		kvMap[kv[1]] = kv[2]
	}
	return kvMap
}

func parsePath(doc, sign string) (string, string, []string, bool) {
	patReq := fmt.Sprintf(`(?im)^%s\s*(get|post|put|patch|delete)\((.*)\)\W*;?\W*$`, regexp.QuoteMeta(sign))
	regReq := regexp.MustCompile(patReq)
	ms := regReq.FindStringSubmatch(doc)
	if len(ms) == 0 {
		return "", "", nil, false
	}
	method := strings.ToUpper(ms[1])
	path := strings.TrimSpace(ms[2])

	regPath := regexp.MustCompile(`^("[^"]+"|[^"]+)$`)
	if !regPath.MatchString(path) {
		logx.Fatalf("bad path format: %s", path)
	}

	path = strings.Trim(path, `"`)

	regPathParam := regexp.MustCompile(`{(\w+)}`)
	psLst := regPathParam.FindAllStringSubmatch(path, -1)
	var pathParams []string
	for _, ps := range psLst {
		pathParams = append(pathParams, ps[1])
	}
	return method, path, pathParams, true
}

func parseAlias(doc, sign string) map[string]string {
	patAlias := fmt.Sprintf(`(?m)^%s.*?\balias=([^;\n]+)(;.*|\s*)$`, regexp.QuoteMeta(sign))
	regAlias := regexp.MustCompile(patAlias)
	ms := regAlias.FindStringSubmatch(doc)
	if len(ms) == 0 {
		return nil
	}
	aliasLst := ms[1] //{userID:id},...
	kvMap := parseKV(aliasLst)
	return kvMap
}

func getReturnTypeName(expr ast.Expr) (string, bool) {
	isPtr := false
	var typeName string
	switch t := expr.(type) {
	case *ast.StarExpr:
		typeName = exprToString(t.X)
		isPtr = true
	case *ast.ArrayType:
		typeName = exprToString(t)
	case *ast.MapType:
		typeName = exprToString(t)
	default:
		logx.Fatalf("unsupported return type: %T", expr)
	}
	return typeName, isPtr
}

type fieldInfo struct {
	Name       string
	Type       string
	Tag        string
	Alias      string
	IsExported bool
	IsPtr      bool
	Ignored    bool
	GoType     types.Type
	Query      queryTag
}

// queryTag is the parsed query struct tag. "-" ignores the field.
// The other options encode a query value; they do not validate it.
type queryTag struct {
	Alias      string
	Ignored    bool
	OmitEmpty  bool
	DateFormat string
	Unix       bool
	UnixMilli  bool
	UTC        bool
	CSV        bool
}

// func extractStructFields(pkgPath, typeName string) ([]fieldInfo, error) {
// 	fset := token.NewFileSet()
// 	pkgs, err := parser.ParseDir(fset, pkgPath, nil, parser.ParseComments)
// 	if err != nil {
// 		return nil, fmt.Errorf("failed to parse package: %w", err)
// 	}

// 	var fields []fieldInfo
// 	for _, pkg := range pkgs {
// 		for _, file := range pkg.Files {
// 			for _, decl := range file.Decls {
// 				genDecl, ok := decl.(*ast.GenDecl)
// 				if !ok {
// 					continue
// 				}
// 				if genDecl.Tok != token.TYPE {
// 					continue
// 				}
// 				for _, spec := range genDecl.Specs {
// 					typeSpec, ok := spec.(*ast.TypeSpec)
// 					if !ok {
// 						continue
// 					}
// 					if typeSpec.Name.Name != typeName {
// 						continue
// 					}
// 					structType, ok := typeSpec.Type.(*ast.StructType)
// 					if !ok {
// 						continue
// 					}
// 					for _, field := range structType.Fields.List {
// 						var alias string
// 						var rawTag string
// 						if field.Tag != nil {
// 							rawTag = field.Tag.Value
// 							alias = parseFieldAlias(rawTag)
// 						}
// 						_, ok := field.Type.(*ast.StarExpr)
// 						for _, name := range field.Names {
// 							fields = append(fields, fieldInfo{
// 								Name:       name.Name,
// 								Type:       exprToString(field.Type),
// 								Tag:        rawTag,
// 								Alias:      alias,
// 								IsExported: name.IsExported(),
// 								IsPtr:      ok,
// 							})
// 						}
// 						// Handle anonymous fields (embedded structs)
// 						if len(field.Names) == 0 {
// 							fields = append(fields, fieldInfo{
// 								Name:       exprToString(field.Type),
// 								Type:       exprToString(field.Type),
// 								Tag:        rawTag,
// 								Alias:      alias,
// 								IsExported: true,
// 							})
// 						}
// 					}
// 				}
// 			}
// 		}
// 	}
// 	return fields, nil
// }

// func getPkgDir(importPath string) (string, error) {
// 	pkg, err := build.Import(importPath, "", build.FindOnly)
// 	if err != nil {
// 		return "", err
// 	}
// 	return pkg.Dir, nil
// }

func parseFieldAlias(tag string) string {
	parsed, err := parseQueryTag(tag)
	if err != nil {
		return ""
	}
	return parsed.Alias
}

// parseQueryTag reads a query struct tag.
// `query:"-"` ignores the field and cannot be combined with other options.
// Options are comma-separated. A bare word is a flag; key=value carries a value.
func parseQueryTag(tag string) (queryTag, error) {
	t := reflect.StructTag(strings.Trim(tag, "`"))
	value := t.Get("query")
	if value == "" {
		return queryTag{}, nil
	}
	if value == "-" {
		return queryTag{Ignored: true}, nil
	}

	var parsed queryTag
	timeModes := 0
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "-" {
			return queryTag{}, fmt.Errorf("query:%q cannot be combined with other options", "-")
		}
		key, val, hasValue := strings.Cut(part, "=")
		key = strings.TrimSpace(key)
		switch key {
		case "alias":
			if !hasValue || val == "" {
				return queryTag{}, fmt.Errorf("query option %q requires a value", key)
			}
			parsed.Alias = val
		case "dateformat":
			if !hasValue || val == "" {
				return queryTag{}, fmt.Errorf("query option %q requires a value", key)
			}
			parsed.DateFormat = val
			timeModes++
		case "omitempty":
			if err := rejectQueryFlagValue(key, hasValue); err != nil {
				return queryTag{}, err
			}
			parsed.OmitEmpty = true
		case "unix":
			if err := rejectQueryFlagValue(key, hasValue); err != nil {
				return queryTag{}, err
			}
			parsed.Unix = true
			timeModes++
		case "unixmilli":
			if err := rejectQueryFlagValue(key, hasValue); err != nil {
				return queryTag{}, err
			}
			parsed.UnixMilli = true
			timeModes++
		case "utc":
			if err := rejectQueryFlagValue(key, hasValue); err != nil {
				return queryTag{}, err
			}
			parsed.UTC = true
		case "csv":
			if err := rejectQueryFlagValue(key, hasValue); err != nil {
				return queryTag{}, err
			}
			parsed.CSV = true
		default:
			return queryTag{}, fmt.Errorf("unknown query option %q", key)
		}
	}
	if timeModes > 1 {
		return queryTag{}, fmt.Errorf("dateformat, unix, and unixmilli cannot be combined")
	}
	if parsed.UTC && timeModes == 0 {
		return queryTag{}, fmt.Errorf("utc requires dateformat, unix, or unixmilli")
	}
	return parsed, nil
}

func rejectQueryFlagValue(key string, hasValue bool) error {
	if hasValue {
		return fmt.Errorf("query option %q does not take a value", key)
	}
	return nil
}

// queryOptLiteral is the Go expression for *shootquery.Option, or "" when the
// field keeps the plain Query.Set encoding. Slices and arrays always use
// SetQuery so elements are repeated instead of printed as one value.
func (t queryTag) queryOptLiteral(list bool) string {
	if !t.OmitEmpty && t.DateFormat == "" && !t.Unix && !t.UnixMilli && !t.UTC && !t.CSV && !list {
		return ""
	}
	var opts []string
	if t.DateFormat != "" {
		opts = append(opts, "shootquery.DateFormat("+strconv.Quote(t.DateFormat)+")")
	}
	if t.Unix {
		opts = append(opts, "shootquery.Unix(true)")
	}
	if t.UnixMilli {
		opts = append(opts, "shootquery.UnixMilli(true)")
	}
	if t.UTC {
		opts = append(opts, "shootquery.Utc(true)")
	}
	if t.CSV {
		opts = append(opts, "shootquery.Csv(true)")
	}
	if t.OmitEmpty {
		opts = append(opts, "shootquery.OmitEmpty(true)")
	}
	if len(opts) == 0 {
		return "new(shootquery.Option)"
	}
	return "new(shootquery.Option).With(" + strings.Join(opts, ", ") + ")"
}
