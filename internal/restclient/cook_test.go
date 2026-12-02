package restclient

import (
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"reflect"
	"strings"
	"testing"
	"text/template"

	"github.com/loopopen/shoot/internal/shoot"
	"github.com/loopopen/shoot/internal/transfer"
)

func Test_parsePath(t *testing.T) {
	type args struct {
		doc string
	}
	tests := []struct {
		name  string
		args  args
		want  string
		want1 string
		want2 []string
		want3 bool
	}{
		{
			name: "normal case with quotes",
			args: args{
				doc: shoot.Sign + `Get("/api/users{id}")`,
			},
			want:  "GET",
			want1: "/api/users{id}",
			want2: []string{"id"},
			want3: true,
		},
		{
			name: "normal case without quotes",
			args: args{
				doc: shoot.Sign + `Get(/api/users{id})`,
			},
			want:  "GET",
			want1: "/api/users{id}",
			want2: []string{"id"},
			want3: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, got1, got2, got3 := parsePath(tt.args.doc, shoot.Sign)
			if got != tt.want {
				t.Errorf("parsePath() got = %v, want %v", got, tt.want)
			}
			if got1 != tt.want1 {
				t.Errorf("parsePath() got1 = %v, want %v", got1, tt.want1)
			}
			if !reflect.DeepEqual(got2, tt.want2) {
				t.Errorf("parsePath() got2 = %v, want %v", got2, tt.want2)
			}
			if got3 != tt.want3 {
				t.Errorf("parsePath() got3 = %v, want %v", got3, tt.want3)
			}
		})
	}
}

func Test_parseHeaders(t *testing.T) {
	type args struct {
		doc string
	}
	tests := []struct {
		name string
		args args
		want map[string]string
	}{
		{
			name: "multi-line",
			args: args{
				doc: shoot.Sign + `headers=
 {Content-Type:application/json},
 {Accept:application/json},`,
			},
			want: map[string]string{
				"Content-Type": "application/json",
				"Accept":       "application/json",
			},
		},
		{
			name: "one-line",
			args: args{
				doc: shoot.Sign + `headers={A:a},{B:b}`,
			},
			want: map[string]string{
				"A": "a",
				"B": "b",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseHeaders(tt.args.doc, shoot.Sign)
			for k, v := range tt.want {
				if v != got[k] {
					t.Errorf("value of %s got = %s, want %s", k, got[k], v)
				}
			}
		})
	}
}

func TestTemplateDefaultHeaders(t *testing.T) {
	tmpl, err := template.New("rest").Funcs(template.FuncMap{
		"camelCase":  transfer.ToCamelCaseGO,
		"pascalCase": transfer.ToPascalCase,
		"firstLower": transfer.FirstLowerLetter,
		"in": func(s string, list []string) bool {
			for _, x := range list {
				if s == x {
					return true
				}
			}
			return false
		},
		"cond": func(cond bool, a, b string) string {
			if cond {
				return a
			}
			return b
		},
	}).Parse(tmplTxt)
	if err != nil {
		t.Fatal(err)
	}

	data := NewTmplData("shoot rest -type=Client", "test")
	data.SetTypeName("Client")
	data.SetPackageName("client")
	data.MethodList = []string{"Get", "Set", "Download"}
	data.SigMap = map[string]string{
		"Get":      "Get(ctx context.Context) (*KV, *shootrest.Response, error)",
		"Set":      "Set(ctx context.Context, kv *KV) (*shootrest.Response, error)",
		"Download": "Download(ctx context.Context) (*shootrest.StreamResponse, error)",
	}
	data.HTTPMethodMap = map[string]string{"Get": "GET", "Set": "POST", "Download": "GET"}
	data.PathMap = map[string]string{"Get": "/get", "Set": "/set", "Download": "/download"}
	data.BodyHTTPMethods = []string{"POST", "PUT", "PATCH"}
	data.BodyParamMap = map[string]string{"Set": "kv"}
	data.ReturnResultMap = map[string]returnModel{"Get": {Type: "*KV", IsPtr: true}}
	data.DefaultHeaders = map[string]map[string]string{
		"Get": methodDefaultHeaders(true, false),
		"Set": methodDefaultHeaders(false, true),
	}
	data.ResponseMap = map[string]bool{"Get": true, "Set": true}
	data.StreamResponseMap = map[string]bool{"Download": true}
	data.ErrReturnMap = map[string]string{
		"Get":      "nil, nil, err",
		"Set":      "nil, err",
		"Download": "nil, err",
	}
	data.CtxParamMap = map[string]string{"Get": "ctx", "Set": "ctx", "Download": "ctx"}
	data.MethodHeadersMap = map[string]map[string]string{
		"Download": {"Content-Type": "application/zip"},
	}
	data.StaticHeaders = map[string]string{}
	data.AliasMap = map[string]map[string]string{}
	data.PathParamsMap = map[string][]string{}
	data.QueryParamsMap = map[string][]string{}
	data.IsParamPtrMap = map[string]map[string]bool{}
	data.QueryDictMap = map[string]string{}
	data.RequestOptionsMap = map[string]string{}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	src := buf.String()
	get := methodSrc(t, src, "Get")
	set := methodSrc(t, src, "Set")
	download := methodSrc(t, src, "Download")
	if !strings.Contains(get, `req_.Header.Set("Accept", "application/json")`) {
		t.Fatalf("Get missing Accept:\n%s", get)
	}
	if strings.Contains(set, `req_.Header.Set("Accept", "application/json")`) {
		t.Fatalf("Set has Accept:\n%s", set)
	}
	if !strings.Contains(set, `req_.Header.Set("Content-Type", "application/json")`) {
		t.Fatalf("Set missing Content-Type:\n%s", set)
	}
	if strings.Contains(download, `req_.Header.Set("Accept", "application/json")`) {
		t.Fatalf("Download has Accept:\n%s", download)
	}
	if !strings.Contains(download, `req_.Header.Set("Content-Type", "application/zip")`) {
		t.Fatalf("Download missing explicit Content-Type:\n%s", download)
	}
	if !strings.Contains(download, "Stream: true") || strings.Contains(download, "MaxResponseBytes:") {
		t.Fatalf("Download missing response-limit exemption:\n%s", download)
	}
	if !strings.Contains(get, "MaxResponseBytes: _c.maxResponseBytes") || !strings.Contains(set, "MaxResponseBytes: _c.maxResponseBytes") {
		t.Fatalf("non-stream method exempts the response limit:\nget:\n%s\nset:\n%s", get, set)
	}
	assertNoBlankLinesInFunctions(t, src)
}

func TestTemplateFunctionsStayCompact(t *testing.T) {
	tmpl := template.Must(template.New("rest").Funcs(template.FuncMap{
		"camelCase":  transfer.ToCamelCaseGO,
		"pascalCase": transfer.ToPascalCase,
		"firstLower": transfer.FirstLowerLetter,
		"in": func(s string, list []string) bool {
			for _, x := range list {
				if s == x {
					return true
				}
			}
			return false
		},
		"cond": func(cond bool, a, b string) string {
			if cond {
				return a
			}
			return b
		},
	}).Parse(tmplTxt))

	result := func(typ string, ptr bool) returnModel {
		return returnModel{Type: typ, IsPtr: ptr}
	}

	data := NewTmplData("shoot rest -type=Client", "test")
	data.SetTypeName("Client")
	data.SetPackageName("client")
	data.MethodList = []string{"GetUser", "QueryDict", "Raw", "Values", "Failed"}
	data.SigMap = map[string]string{
		"GetUser":   "GetUser(ctx context.Context, userID string, pageSize int, pageIdx *int) (*User, *shootrest.Response, error)",
		"QueryDict": "QueryDict(ctx context.Context, params *map[string]string) (*QueryUsersResp, *shootrest.Response, error)",
		"Raw":       "Raw(ctx context.Context) (*http.Response, error)",
		"Values":    "Values(ctx context.Context, req QueryReq) ([]User, *shootrest.Response, error)",
		"Failed":    "Failed(ctx context.Context, userID string) (*User, *APIError, *shootrest.Response, error)",
	}
	data.HTTPMethodMap = map[string]string{
		"GetUser": "GET", "QueryDict": "GET", "Raw": "GET", "Values": "GET", "Failed": "GET",
	}
	data.PathMap = map[string]string{
		"GetUser": "/users/{id}", "QueryDict": "/users", "Raw": "/raw", "Values": "/users", "Failed": "/users/{id}",
	}
	data.BodyHTTPMethods = []string{"POST", "PUT", "PATCH"}
	data.PathParamsMap = map[string][]string{"GetUser": {"userID"}}
	data.AliasMap = map[string]map[string]string{
		"GetUser": {"userID": "id", "pageSize": "size", "pageIdx": "page_idx"},
	}
	data.QueryParamsMap = map[string][]string{"GetUser": {"pageSize", "pageIdx"}, "Values": {"req"}}
	data.IsParamPtrMap = map[string]map[string]bool{"GetUser": {"pageIdx": true}, "QueryDict": {"params": true}}
	data.QueryDictMap = map[string]string{"QueryDict": "params"}
	data.ReturnResultMap = map[string]returnModel{
		"GetUser":   result("User", true),
		"QueryDict": result("QueryUsersResp", true),
		"Values":    result("[]User", false),
		"Failed":    result("User", true),
	}
	data.ReturnErrorMap = map[string]returnModel{
		"Failed": result("APIError", true),
	}
	data.DefaultHeaders = map[string]map[string]string{
		"GetUser":   methodDefaultHeaders(true, false),
		"QueryDict": methodDefaultHeaders(true, false),
		"Values":    methodDefaultHeaders(true, false),
		"Failed":    methodDefaultHeaders(true, false),
	}
	data.ResponseMap = map[string]bool{"GetUser": true, "QueryDict": true, "Values": true, "Failed": true}
	data.ErrReturnMap = map[string]string{
		"GetUser": "nil, nil, err", "QueryDict": "nil, nil, err", "Raw": "nil, err", "Values": "nil, nil, err",
		"Failed": "nil, nil, nil, err",
	}
	data.CtxParamMap = map[string]string{"GetUser": "ctx", "QueryDict": "ctx", "Raw": "ctx", "Values": "ctx", "Failed": "ctx"}
	data.StaticHeaders = map[string]string{"Tenant-Id": "123"}
	data.MethodHeadersMap = map[string]map[string]string{}
	data.RequestOptionsMap = map[string]string{}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	assertNoBlankLinesInFunctions(t, raw)
	if strings.Contains(raw, "}\n\n\nfunc") {
		t.Fatalf("more than one blank line between functions:\n%s", raw)
	}

	formatted, err := format.Source([]byte(raw))
	if err != nil {
		t.Fatalf("format: %v\n%s", err, raw)
	}
	src := string(formatted)
	assertNoBlankLinesInFunctions(t, src)

	getUser := methodSrc(t, src, "GetUser")
	for _, line := range []string{
		`path_ := "/users/{id}"`,
		`path_ = strings.Replace(path_, "{id}", url.PathEscape(fmt.Sprint(userID)), 1)`,
		`req_.Query.Set("size", fmt.Sprintf("%v", pageSize))`,
		`if pageIdx != nil {`,
		`req_.Query.Set("page_idx", fmt.Sprintf("%v", *pageIdx))`,
		`req_.Header.Set("Accept", "application/json")`,
		`req_.Header.Set("Tenant-Id", "123")`,
		`return &r_, response_, nil`,
	} {
		if !strings.Contains(getUser, line) {
			t.Fatalf("GetUser missing %s\n%s", line, getUser)
		}
	}
	if strings.Contains(getUser, "\n\n") {
		t.Fatalf("GetUser has a blank line:\n%s", getUser)
	}

	queryDict := methodSrc(t, src, "QueryDict")
	if !strings.Contains(queryDict, "if params != nil {\n\t\tfor k, v := range *params {") {
		t.Fatalf("QueryDict pointer map:\n%s", queryDict)
	}

	rawFn := methodSrc(t, src, "Raw")
	if !strings.Contains(rawFn, "response_.Body = io.NopCloser(bytes.NewReader(resp_.Body))") ||
		strings.Contains(rawFn, `Header.Set("Accept"`) {
		t.Fatalf("Raw response:\n%s", rawFn)
	}

	values := methodSrc(t, src, "Values")
	if !strings.Contains(values, "return r_, response_, nil") || strings.Contains(values, "return &r_") {
		t.Fatalf("non-pointer result:\n%s", values)
	}

	failed := methodSrc(t, src, "Failed")
	for _, line := range []string{
		"var r_ User",
		"var e_ APIError",
		"ErrorResult:",
		"&e_,",
		"return nil, nil, response_, err",
		`if response_ != nil && !response_.IsSuccess() {`,
		`if len(resp_.Body) > 0 && shootrest.JSONContentType(response_.Header().Get("Content-Type")) {`,
		"return nil, &e_, response_, nil",
		"return nil, nil, response_, nil",
		"return &r_, nil, response_, nil",
	} {
		if !strings.Contains(failed, line) {
			t.Fatalf("Failed missing %s\n%s", line, failed)
		}
	}
	if strings.Contains(getUser, "ErrorResult:") {
		t.Fatalf("shared result should leave ErrorResult unset:\n%s", getUser)
	}
}

func assertNoBlankLinesInFunctions(t *testing.T, src string) {
	t.Helper()
	depth := 0
	for i, line := range strings.Split(src, "\n") {
		if depth > 0 && strings.TrimSpace(line) == "" {
			t.Fatalf("blank line %d inside a function\n%s", i+1, src)
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
	}
}

func methodSrc(t *testing.T, src, name string) string {
	t.Helper()
	start := strings.Index(src, "func (_c *client) "+name+"(")
	if start < 0 {
		t.Fatalf("missing %s", name)
	}
	rest := src[start+1:]
	next := strings.Index(rest, "\nfunc ")
	if next < 0 {
		return src[start:]
	}
	return src[start : start+1+next]
}

func TestMethodDefaultHeaders(t *testing.T) {
	if got := methodDefaultHeaders(true, false); got["Accept"] != "application/json" || got["Content-Type"] != "" {
		t.Fatalf("json result headers = %v", got)
	}
	if got := methodDefaultHeaders(false, true); got["Content-Type"] != "application/json" || got["Accept"] != "" {
		t.Fatalf("json body headers = %v", got)
	}
	if got := methodDefaultHeaders(true, true); got["Accept"] != "application/json" || got["Content-Type"] != "application/json" {
		t.Fatalf("json result and body headers = %v", got)
	}
	if got := methodDefaultHeaders(false, false); got != nil {
		t.Fatalf("raw response headers = %v", got)
	}
}

func TestParseQueryTag(t *testing.T) {
	tests := []struct {
		tag     string
		want    queryTag
		wantErr string
	}{
		{tag: `query:"-"`, want: queryTag{Ignored: true}},
		{tag: "`query:\"-\"`", want: queryTag{Ignored: true}},
		{tag: `query:"alias=lang,omitempty"`, want: queryTag{Alias: "lang", OmitEmpty: true}},
		{tag: `query:"alias=page_size"`, want: queryTag{Alias: "page_size"}},
		{tag: `query:"alias=pub_date,dateformat=2006-01-02,omitempty"`, want: queryTag{Alias: "pub_date", DateFormat: "2006-01-02", OmitEmpty: true}},
		{tag: `query:"unixmilli,utc"`, want: queryTag{UnixMilli: true, UTC: true}},
		{tag: `query:"csv"`, want: queryTag{CSV: true}},
		{tag: `json:"id"`},
		{tag: ""},
		{tag: `query:"unknown=1"`, wantErr: `unknown query option "unknown"`},
		{tag: `query:"dateformat=2006-01-02,unix"`, wantErr: "cannot be combined"},
		{tag: `query:"utc"`, wantErr: "utc requires"},
		{tag: `query:"-,omitempty"`, wantErr: "cannot be combined"},
		{tag: `query:"omitempty=true"`, wantErr: "does not take a value"},
	}
	for _, tt := range tests {
		got, err := parseQueryTag(tt.tag)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("parseQueryTag(%q) error = %v, want %q", tt.tag, err, tt.wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseQueryTag(%q): %v", tt.tag, err)
		}
		if got != tt.want {
			t.Fatalf("parseQueryTag(%q) = %+v, want %+v", tt.tag, got, tt.want)
		}
	}
}

func TestHandleStructSkipsQueryDash(t *testing.T) {
	pkg := types.NewPackage("example.com/books", "books")
	st := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, pkg, "PageSize", types.Typ[types.Int], false),
		types.NewField(token.NoPos, pkg, "Ignore", types.Typ[types.String], false),
		types.NewField(token.NoPos, pkg, "language", types.Typ[types.String], false),
	}, []string{
		`query:"alias=page_size"`,
		`query:"-"`,
		`query:"alias=lang,omitempty"`,
	})

	g := &Generator{data: NewTmplData("test", "test")}
	g.data.QueryParamsMap = map[string][]string{}
	g.data.IsParamPtrMap = map[string]map[string]bool{}
	g.data.AliasMap = map[string]map[string]string{}
	g.data.QueryOptMap = map[string]map[string]string{}
	if err := g.handleStruct(st, ast.NewIdent("req"), "QueryBooks"); err != nil {
		t.Fatal(err)
	}

	got := g.data.QueryParamsMap["QueryBooks"]
	want := []string{"req.PageSize", "req.Language()"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("query params = %#v, want %#v", got, want)
	}
	if alias := g.data.AliasMap["QueryBooks"]["req.PageSize"]; alias != "page_size" {
		t.Fatalf("PageSize alias = %q", alias)
	}
	if alias := g.data.AliasMap["QueryBooks"]["req.Language()"]; alias != "lang" {
		t.Fatalf("language alias = %q", alias)
	}
	if _, ok := g.data.AliasMap["QueryBooks"]["req.Ignore"]; ok {
		t.Fatal("ignored field was given a query alias")
	}
	if lit := g.data.QueryOptMap["QueryBooks"]["req.Language()"]; lit != "new(shootquery.Option).With(shootquery.OmitEmpty(true))" {
		t.Fatalf("language encoding = %q", lit)
	}
	if _, ok := g.data.QueryOptMap["QueryBooks"]["req.PageSize"]; ok {
		t.Fatal("plain field was given a query encoding")
	}
}

func TestHandleStructQueryEncoding(t *testing.T) {
	pkg := types.NewPackage("example.com/books", "books")
	timeType := timeNamedType()
	st := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, pkg, "PubDate", timeType, false),
		types.NewField(token.NoPos, pkg, "IDs", types.NewSlice(types.Typ[types.String]), false),
		types.NewField(token.NoPos, pkg, "When", types.NewPointer(timeType), false),
	}, []string{
		`query:"dateformat=2006-01-02,omitempty"`,
		`query:"csv"`,
		`query:"unix,utc"`,
	})
	g := newQueryGenerator()
	if err := g.handleStruct(st, ast.NewIdent("req"), "Search"); err != nil {
		t.Fatal(err)
	}
	got := g.data.QueryOptMap["Search"]
	want := map[string]string{
		"req.PubDate": `new(shootquery.Option).With(shootquery.DateFormat("2006-01-02"), shootquery.OmitEmpty(true))`,
		"req.IDs":     "new(shootquery.Option).With(shootquery.Csv(true))",
		"req.When":    "new(shootquery.Option).With(shootquery.Unix(true), shootquery.Utc(true))",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("encoding = %#v, want %#v", got, want)
	}

	bad := []struct {
		name string
		typ  types.Type
		tag  string
	}{
		{name: "date on string", typ: types.Typ[types.String], tag: `query:"dateformat=2006-01-02"`},
		{name: "csv on int", typ: types.Typ[types.Int], tag: `query:"csv"`},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			st := types.NewStruct([]*types.Var{
				types.NewField(token.NoPos, pkg, "Field", tt.typ, false),
			}, []string{tt.tag})
			g := newQueryGenerator()
			if err := g.handleStruct(st, ast.NewIdent("req"), "Search"); err == nil {
				t.Fatal("expected a type error")
			}
		})
	}
}

func TestTemplateQueryEncoding(t *testing.T) {
	tmpl := template.Must(template.New("rest").Funcs(template.FuncMap{
		"camelCase":  transfer.ToCamelCaseGO,
		"pascalCase": transfer.ToPascalCase,
		"firstLower": transfer.FirstLowerLetter,
		"in": func(s string, list []string) bool {
			for _, x := range list {
				if s == x {
					return true
				}
			}
			return false
		},
		"cond": func(cond bool, a, b string) string {
			if cond {
				return a
			}
			return b
		},
	}).Parse(tmplTxt))

	data := NewTmplData("shoot rest -type=Client", "test")
	data.SetTypeName("Client")
	data.SetPackageName("client")
	data.MethodList = []string{"Search"}
	data.SigMap = map[string]string{"Search": "Search(ctx context.Context, req SearchReq) (*shootrest.Response, error)"}
	data.HTTPMethodMap = map[string]string{"Search": "GET"}
	data.PathMap = map[string]string{"Search": "/search"}
	data.BodyHTTPMethods = []string{"POST", "PUT", "PATCH"}
	data.QueryParamsMap = map[string][]string{"Search": {"req.Language()", "req.PageSize", "pageIdx", "req.IDs"}}
	data.AliasMap = map[string]map[string]string{"Search": {
		"req.Language()": "lang",
		"req.PageSize":   "page_size",
		"pageIdx":        "page_idx",
		"req.IDs":        "id",
	}}
	data.IsParamPtrMap = map[string]map[string]bool{"Search": {"pageIdx": true}}
	data.QueryOptMap = map[string]map[string]string{"Search": {
		"req.Language()": "new(shootquery.Option).With(shootquery.OmitEmpty(true))",
		"req.IDs":        "new(shootquery.Option).With(shootquery.Csv(true))",
	}}
	data.ErrReturnMap = map[string]string{"Search": "nil, err"}
	data.DefaultHeaders = map[string]map[string]string{}
	data.StaticHeaders = map[string]string{}
	data.MethodHeadersMap = map[string]map[string]string{}
	data.ResponseMap = map[string]bool{"Search": true}
	data.CtxParamMap = map[string]string{"Search": "ctx"}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	src := buf.String()
	assertNoBlankLinesInFunctions(t, src)
	body := methodSrc(t, src, "Search")
	for _, line := range []string{
		`if err := shootquery.SetQuery(req_.Query, "lang", req.Language(), new(shootquery.Option).With(shootquery.OmitEmpty(true))); err != nil {`,
		`return nil, err`,
		`req_.Query.Set("page_size", fmt.Sprintf("%v", req.PageSize))`,
		`if pageIdx != nil {`,
		`req_.Query.Set("page_idx", fmt.Sprintf("%v", *pageIdx))`,
		`if err := shootquery.SetQuery(req_.Query, "id", req.IDs, new(shootquery.Option).With(shootquery.Csv(true))); err != nil {`,
	} {
		if !strings.Contains(body, line) {
			t.Fatalf("Search missing %s\n%s", line, body)
		}
	}
}

func newQueryGenerator() *Generator {
	g := &Generator{data: NewTmplData("test", "test")}
	g.data.QueryParamsMap = map[string][]string{}
	g.data.IsParamPtrMap = map[string]map[string]bool{}
	g.data.AliasMap = map[string]map[string]string{}
	g.data.QueryOptMap = map[string]map[string]string{}
	return g
}

func timeNamedType() types.Type {
	pkg := types.NewPackage("time", "time")
	obj := types.NewTypeName(token.NoPos, pkg, "Time", nil)
	return types.NewNamed(obj, types.NewStruct(nil, nil), nil)
}

func TestResponseClassOfRespectsAlias(t *testing.T) {
	restPkg := types.NewPackage("github.com/loopopen/shoot/rest", "rest")
	response := namedType(restPkg, "Response")
	stream := namedType(restPkg, "StreamResponse")
	httpPkg := types.NewPackage("net/http", "http")
	raw := namedType(httpPkg, "Response")
	userPkg := types.NewPackage("example.com/app", "app")

	aliasResponse := aliasType(userPkg, "Response", response)
	aliasPtr := aliasType(userPkg, "ResponsePtr", types.NewPointer(response))
	aliasChain := aliasType(userPkg, "Resp", aliasResponse)
	aliasStream := aliasType(userPkg, "Stream", stream)
	aliasRaw := aliasType(userPkg, "Raw", types.NewPointer(raw))
	defined := namedType(userPkg, "MyResponse")

	tests := []struct {
		name string
		typ  types.Type
		want responseClass
	}{
		{name: "pointer to rest.Response", typ: types.NewPointer(response), want: responseWrapped},
		{name: "pointer to alias of Response", typ: types.NewPointer(aliasResponse), want: responseWrapped},
		{name: "alias of *Response", typ: aliasPtr, want: responseWrapped},
		{name: "alias chain", typ: types.NewPointer(aliasChain), want: responseWrapped},
		{name: "pointer to StreamResponse", typ: types.NewPointer(stream), want: responseStream},
		{name: "pointer to alias of StreamResponse", typ: types.NewPointer(aliasStream), want: responseStream},
		{name: "pointer to http.Response", typ: types.NewPointer(raw), want: responseRaw},
		{name: "alias of *http.Response", typ: aliasRaw, want: responseRaw},
		{name: "defined type with the same shape", typ: types.NewPointer(defined), want: responseInvalid},
		{name: "Response value", typ: response, want: responseInvalid},
		{name: "nil", typ: nil, want: responseInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := responseClassOf(tt.typ); got != tt.want {
				t.Fatalf("responseClassOf() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsErrorTypeRespectsAlias(t *testing.T) {
	errType := types.Universe.Lookup("error").Type()
	userPkg := types.NewPackage("example.com/app", "app")
	alias := aliasType(userPkg, "Err", errType)
	chain := aliasType(userPkg, "Failure", alias)
	defined := types.NewNamed(types.NewTypeName(token.NoPos, userPkg, "MyError", nil), errType.Underlying(), nil)

	if !isErrorType(errType) || !isErrorType(alias) || !isErrorType(chain) {
		t.Fatal("error and aliases of error were rejected")
	}
	if isErrorType(defined) || isErrorType(nil) || isErrorType(types.Typ[types.String]) {
		t.Fatal("a defined error type, nil, or string was accepted")
	}
}

func TestReplacePkgQualifier(t *testing.T) {
	sig := "Get(ctx context.Context, opts ...rest.RequestOption) (*KV, *rest.Response, error)"
	got := replacePkgQualifier(sig, "rest", "shootrest")
	want := "Get(ctx context.Context, opts ...shootrest.RequestOption) (*KV, *shootrest.Response, error)"
	if got != want {
		t.Fatalf("replacePkgQualifier() = %s, want %s", got, want)
	}

	aliased := "Get(opts ...shootrest.RequestOption) (*shootrest.Response, error)"
	if got := replacePkgQualifier(aliased, "rest", "shootrest"); got != aliased {
		t.Fatalf("shootrest qualifier was rewritten: %s", got)
	}
	if got := replacePkgQualifier("Parse(interest.Field)", "rest", "shootrest"); got != "Parse(interest.Field)" {
		t.Fatalf("interest qualifier was rewritten: %s", got)
	}
	short := replacePkgQualifier("Get(r r.Response) (*r.StreamResponse, error)", "r", "shootrest")
	if short != "Get(r shootrest.Response) (*shootrest.StreamResponse, error)" {
		t.Fatalf("short alias qualifier = %s", short)
	}
}

func namedType(pkg *types.Package, name string) *types.Named {
	obj := types.NewTypeName(token.NoPos, pkg, name, nil)
	return types.NewNamed(obj, types.NewStruct(nil, nil), nil)
}

func aliasType(pkg *types.Package, name string, rhs types.Type) *types.Alias {
	obj := types.NewTypeName(token.NoPos, pkg, name, nil)
	return types.NewAlias(obj, rhs)
}

func TestSetBodyParamNameRejectsAmbiguousBinding(t *testing.T) {
	g := &Generator{data: NewTmplData("test", "test")}
	g.data.BodyParamMap = make(map[string]string)

	if err := g.setBodyParamName("Update", "payload"); err != nil {
		t.Fatalf("first body parameter returned error: %v", err)
	}
	if err := g.setBodyParamName("Update", "options"); err == nil {
		t.Fatal("second body parameter did not return an ambiguity error")
	}
}
