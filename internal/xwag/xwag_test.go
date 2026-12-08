package xwag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectIncludesUnknowAndSkipsUnrelatedGeneratedDeclarations(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "model", "enums")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package enums

type Action int32

const (
	ActionUnknow Action = iota // 未知
	ActionCreate               // 新增
	ActionUpdate               // 修改
)

type DimStatus int32

const (
	DimStatusEnabled  DimStatus = iota // 启用中
	DimStatusDisabled                  // 已停用
)
`
	if err := os.WriteFile(filepath.Join(dir, "enums.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package enums

const _action_max = ActionUnknow | ActionCreate | ActionUpdate

var _action_string_map = map[Action]string{
	ActionUnknow: "Unknow",
	ActionCreate: "Create",
	ActionUpdate: "Update",
}

var _dimStatus_string_map = map[DimStatus]string{
	DimStatusEnabled:  "Enabled",
	DimStatusDisabled: "Disabled",
}
`
	if err := os.WriteFile(filepath.Join(dir, "enums.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}

	defs, err := collect(root, false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, item := range defs {
		for _, value := range item.values {
			got[item.schema] = append(got[item.schema], value.value)
		}
	}
	if strings.Join(got["enums.Action"], ",") != "Unknow,Create,Update" {
		t.Fatalf("Action = %v", got["enums.Action"])
	}
	if strings.Join(got["enums.DimStatus"], ",") != "Enabled,Disabled" {
		t.Fatalf("DimStatus = %v", got["enums.DimStatus"])
	}
}

func TestCollectUsesGeneratedStringsForEachEnum(t *testing.T) {
	root := t.TempDir()
	src := `package enums

type MetricStatus int32

const (
	MetricStatusEnabled MetricStatus = iota
	MetricStatusDisabled
)

type DisplayMode int32

const (
	DisplayModeHTTPServer DisplayMode = iota
	DisplayModeFriendlyName
)
`
	if err := os.WriteFile(filepath.Join(root, "enums.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package enums

var _metricStatus_string_map = map[MetricStatus]string{
	MetricStatusEnabled:  "enabled",
	MetricStatusDisabled: "disabled",
}

var _displayMode_string_map = map[DisplayMode]string{
	DisplayModeHTTPServer:   "httpServer",
	DisplayModeFriendlyName: "friendlyName",
}
`
	if err := os.WriteFile(filepath.Join(root, "enums.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}

	defs, err := collect(root, false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, item := range defs {
		for _, value := range item.values {
			got[item.schema] = append(got[item.schema], value.value)
		}
	}
	if strings.Join(got["enums.MetricStatus"], ",") != "enabled,disabled" {
		t.Fatalf("MetricStatus = %v", got["enums.MetricStatus"])
	}
	if strings.Join(got["enums.DisplayMode"], ",") != "httpServer,friendlyName" {
		t.Fatalf("DisplayMode = %v", got["enums.DisplayMode"])
	}
}

func TestCollectSkipsEnumsWithoutGeneratedStrings(t *testing.T) {
	root := t.TempDir()
	src := `package enums

type MetricStatus int32

const (
	MetricStatusEnabled MetricStatus = iota
	MetricStatusDisabled
)
`
	if err := os.WriteFile(filepath.Join(root, "status.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := collect(root, false)
	if err == nil || strings.Contains(err.Error(), "has no generated string map") {
		t.Fatalf("error = %v, want the enum skipped", err)
	}
}

func TestCollectKeepsMappedEnumWhenAnotherHasNoMap(t *testing.T) {
	root := t.TempDir()
	src := `package tracking

type EventStatus uint8

const (
	EventStatusWaiting EventStatus = 1
	EventStatusReady   EventStatus = 3
)

type Action int32

const (
	ActionCreate Action = iota
)
`
	if err := os.WriteFile(filepath.Join(root, "status.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package tracking

var _action_string_map = map[Action]string{
	ActionCreate: "Create",
}
`
	if err := os.WriteFile(filepath.Join(root, "status.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}
	defs, err := collect(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 1 || defs[0].schema != "tracking.Action" {
		t.Fatalf("defs = %+v, want only tracking.Action", defs)
	}
}

func TestCollectStrictRequiresGeneratedStrings(t *testing.T) {
	root := t.TempDir()
	src := `package enums

type MetricStatus int32

const (
	MetricStatusEnabled MetricStatus = iota
	MetricStatusDisabled
)
`
	if err := os.WriteFile(filepath.Join(root, "status.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := collect(root, true)
	if err == nil || !strings.Contains(err.Error(), "has no generated string map") {
		t.Fatalf("error = %v, want missing generated string map", err)
	}
}

func TestCollectRejectsIncompleteGeneratedStrings(t *testing.T) {
	root := t.TempDir()
	src := `package enums

type MetricStatus int32

const (
	MetricStatusEnabled MetricStatus = iota
	MetricStatusDisabled
)
`
	if err := os.WriteFile(filepath.Join(root, "status.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package enums

var _metricStatus_string_map = map[MetricStatus]string{
	MetricStatusEnabled: "enabled",
}
`
	if err := os.WriteFile(filepath.Join(root, "status.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := collect(root, true)
	if err == nil || !strings.Contains(err.Error(), "MetricStatusDisabled is missing") {
		t.Fatalf("error = %v, want incomplete generated string map", err)
	}
}

func TestRunRejectsRemovedCaseFlag(t *testing.T) {
	err := Run([]string{"-case=snake"})
	if err == nil || !strings.Contains(err.Error(), "flag provided but not defined") {
		t.Fatalf("error = %v, want unknown -case flag", err)
	}
}

func TestRunRewritesDocs(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	src := `package enums

type Action int32

const (
	ActionUnknow Action = iota // 未知
	ActionCreate               // 新增
	ActionDelete               // 删除
)
`
	if err := os.WriteFile(filepath.Join(root, "enums.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package enums

var _action_string_map = map[Action]string{
	ActionUnknow: "Unknow",
	ActionCreate: "Create",
	ActionDelete: "Delete",
}
`
	if err := os.WriteFile(filepath.Join(root, "enums.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "definitions:\n  enums.Action:\n    enum:\n    - 3\n    - 0\n    format: int32\n    type: integer\n  example.Kept:\n    type: object\nswagger: \"2.0\"\n"
	if err := os.WriteFile(filepath.Join(docs, "swagger.yaml"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(nil); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(docs, "swagger.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "int32") || !strings.Contains(string(text), "    - Create\n") {
		t.Fatalf("yaml = %s", text)
	}
	if !strings.Contains(string(text), "  example.Kept:\n") {
		t.Fatalf("following schema lost: %s", text)
	}
	if err := Run(nil); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(filepath.Join(docs, "swagger.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != string(again) {
		t.Fatal("rewrite is not stable")
	}

	custom := filepath.Join(root, "api-docs")
	if err := os.Mkdir(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonRaw := `{
	"swagger": "2.0",
    "definitions": {
        "enums.Action": {
            "enum": [3, 0],
            "format": "int32",
            "type": "integer"
        }
    }
}`
	files := map[string]string{
		"admin_swagger.yaml": raw,
		"admin_swagger.json": jsonRaw,
		"admin_docs.go":      "package docs\n\nconst doc = `" + jsonRaw + "`\n",
		"ignored.txt":        raw,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(custom, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run([]string{"api-docs"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"admin_swagger.yaml", "admin_swagger.json", "admin_docs.go"} {
		customText, err := os.ReadFile(filepath.Join(custom, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(customText), "int32") || !strings.Contains(string(customText), "Unknow") {
			t.Fatalf("%s was not rewritten: %s", name, customText)
		}
	}
	ignored, err := os.ReadFile(filepath.Join(custom, "ignored.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(ignored) != raw {
		t.Fatalf("unsupported file was rewritten: %s", ignored)
	}
}

func TestRewriteYAMLOpenAPI31Schemas(t *testing.T) {
	raw := `components:
  schemas:
    enums.Action:
      enum:
      - 0
      - 1
      type: integer
    example.Kept:
      type: object
openapi: 3.1.0
`
	defs := []enumDef{{
		schema: "enums.Action",
		values: []enumValue{
			{name: "ActionUnknow", value: "unknow", comment: "未知"},
			{name: "ActionCreate", value: "create", comment: "新增"},
		},
	}}

	got, err := rewriteYAML(raw, defs, specOpenAPI3)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"components:\n  schemas:\n",
		"    enums.Action:\n      type: string\n",
		"      - unknow\n      - create\n",
		"    example.Kept:\n      type: object\n",
		"openapi: 3.1.0\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("OpenAPI 3.1 YAML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "type: integer") {
		t.Fatalf("integer enum was not rewritten:\n%s", got)
	}
}

func TestDetectSpecVersion(t *testing.T) {
	yamlCases := []struct {
		name string
		doc  string
		want specVersion
	}{
		{name: "Swagger 2", doc: "definitions: {}\nswagger: \"2.0\"\n", want: specSwagger2},
		{name: "OpenAPI 3.0", doc: "openapi: 3.0.3\n", want: specOpenAPI3},
		{name: "OpenAPI 3.1", doc: "openapi: 3.1.0\n", want: specOpenAPI3},
	}
	for _, tc := range yamlCases {
		t.Run("yaml "+tc.name, func(t *testing.T) {
			got, err := detectYAMLSpecVersion(tc.doc)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("version = %v, want %v", got, tc.want)
			}
		})
	}

	jsonCases := []struct {
		name string
		doc  string
		want specVersion
	}{
		{name: "Swagger 2 JSON", doc: `{"swagger":"2.0"}`, want: specSwagger2},
		{name: "Swagger 2.x JSON", doc: `{"swagger":"2.1"}`, want: specSwagger2},
		{name: "Swagger 2 docs.go", doc: "package docs\nconst doc = `\n{\"swagger\": \"2.0\"}\n`", want: specSwagger2},
		{name: "OpenAPI 3 JSON", doc: `{"openapi":"3.1.0"}`, want: specOpenAPI3},
	}
	for _, tc := range jsonCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := detectJSONSpecVersion(tc.doc)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("version = %v, want %v", got, tc.want)
			}
		})
	}

	for _, doc := range []string{`{"swagger":"1.2"}`, `{"openapi":"2.0.0"}`, `{}`} {
		if _, err := detectJSONSpecVersion(doc); err == nil {
			t.Fatalf("expected version error for %s", doc)
		}
	}
}

func TestRunRewritesEnumTypedParameters(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	src := `package api

type Action int32

const (
	ActionUnknow Action = iota
	ActionCreate
)

// listActions godoc
// @Param status query api.Action false "Action status"
// @Router /actions [get]
func listActions() {}
`
	if err := os.WriteFile(filepath.Join(root, "api.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package api

var _action_string_map = map[Action]string{
	ActionUnknow: "unknow",
	ActionCreate: "create",
}
`
	if err := os.WriteFile(filepath.Join(root, "api.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonRaw := `{
  "components": {"schemas": {"api.Action": {"enum": [0, 1], "type": "integer"}}},
  "paths": {"/actions": {"get": {"parameters": [
    {"description": "Action status", "in": "query", "name": "status", "schema": {"enum": [0, 1], "type": "integer"}}
  ]}}},
  "openapi": "3.1.0"
}`
	yamlRaw := `components:
  schemas:
    api.Action:
      enum:
      - 0
      - 1
      type: integer
openapi: 3.1.0
paths:
  /actions:
    get:
      parameters:
      - description: Action status
        in: query
        name: status
        schema:
          enum:
          - 0
          - 1
          type: integer
      responses: {}
`
	files := map[string]string{
		"swagger.json": jsonRaw,
		"swagger.yaml": yamlRaw,
		"docs.go":      "package docs\n\nconst docTemplate = `" + jsonRaw + "`\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(docs, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := Run(nil); err != nil {
		t.Fatal(err)
	}
	for name := range files {
		content, err := os.ReadFile(filepath.Join(docs, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if strings.Count(text, "unknow") != 2 || strings.Count(text, "create") != 2 {
			t.Fatalf("%s did not rewrite both the component and parameter enum:\n%s", name, text)
		}
		if strings.Contains(text, `"type": "integer"`) || strings.Contains(text, "type: integer") {
			t.Fatalf("%s still contains an integer enum:\n%s", name, text)
		}
	}
}

func TestRunRewritesSwagger2EnumTypedParameters(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	src := `package api

type Action int32

const (
	ActionUnknow Action = iota // Unknown action.
	ActionCreate               // Create action.
)

// listActions godoc
// @Param status query api.Action false "Action status"
// @Router /actions [get]
func listActions() {}
`
	if err := os.WriteFile(filepath.Join(root, "api.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package api

var _action_string_map = map[Action]string{
	ActionUnknow: "unknow",
	ActionCreate: "create",
}
`
	if err := os.WriteFile(filepath.Join(root, "api.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonRaw := `{
  "swagger": "2.0",
  "paths": {"/actions": {"get": {"parameters": [
    {"enum": [0, 1], "format": "int32", "type": "integer", "description": "Action status", "name": "status", "in": "query"}
  ]}}},
  "definitions": {"api.Action": {"enum": [0, 1], "format": "int32", "type": "integer"}}
}`
	yamlRaw := `definitions:
  api.Action:
    enum:
    - 0
    - 1
    format: int32
    type: integer
paths:
  /actions:
    get:
      parameters:
      - description: Action status
        enum:
        - 0
        - 1
        format: int32
        in: query
        name: status
        type: integer
      responses: {}
swagger: "2.0"
`
	files := map[string]string{
		"swagger.json": jsonRaw,
		"swagger.yaml": yamlRaw,
		"docs.go":      "package docs\n\nconst docTemplate = `" + jsonRaw + "`\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(docs, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run(nil); err != nil {
		t.Fatal(err)
	}
	for name := range files {
		content, err := os.ReadFile(filepath.Join(docs, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if strings.Count(text, "unknow") != 2 || strings.Count(text, "create") != 2 {
			t.Fatalf("%s did not rewrite both Swagger 2 enums:\n%s", name, text)
		}
		if strings.Contains(text, "int32") || strings.Contains(text, "type: integer") || strings.Contains(text, `"type": "integer"`) {
			t.Fatalf("%s still contains an integer enum:\n%s", name, text)
		}
		if !strings.Contains(text, "Action status") || !strings.Contains(text, "status") || !strings.Contains(text, "query") {
			t.Fatalf("%s lost parameter metadata:\n%s", name, text)
		}
	}
}

func TestCollectBindsEnumFieldsFromQueryStruct(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n\ngo 1.24.0\n")
	writeFile(t, filepath.Join(root, "enums", "status.go"), `package enums

type Action int32

const (
	ActionUnknow Action = iota // 未知
	ActionCreate
)

type ObjectType int32

const (
	ObjectTypeUnknow ObjectType = iota
	ObjectTypeMetric
)
`)
	writeFile(t, filepath.Join(root, "enums", "status.shootenum.go"), `package enums

var _action_string_map = map[Action]string{
	ActionUnknow: "Unknow",
	ActionCreate: "Create",
}

var _objectType_string_map = map[ObjectType]string{
	ObjectTypeUnknow: "Unknow",
	ObjectTypeMetric: "Metric",
}
`)
	writeFile(t, filepath.Join(root, "request", "list.go"), `package request

import "example.com/app/enums"

type Page struct {
	ObjectType enums.ObjectType `+"`json:\"objectType\" form:\"objectType\"`"+`
}

type ChangeList struct {
	Page
	Action   *enums.Action `+"`json:\"actionType\" form:\"action\"`"+`
	Keyword  string        `+"`json:\"keyword\" form:\"keyword\"`"+`
	Hidden   enums.Action  `+"`json:\"-\"`"+`
	Ignored  enums.Action  `+"`swaggerignore:\"true\"`"+`
	Items    []enums.Action `+"`json:\"items\" form:\"items\"`"+`
	internal enums.Action
}
`)
	writeFile(t, filepath.Join(root, "api", "api.go"), `package api

import req "example.com/app/request"

type Kind int32

const (
	KindUnknow Kind = iota
	KindCreate
)

type Filter struct {
	Status Kind `+"`form:\"kind\"`"+`
	Note   Kind
}

// list godoc
// @Param data query req.ChangeList false "filter"
// @Router /changes [get]
func list() {}

// create godoc
// @Param data body req.ChangeList true "body"
// @Router /changes [post]
func create() {}

// local godoc
// @Param data query Filter false "local"
// @Param status query api.Kind false "direct"
// @Router /local [get]
func local() {}
`)
	writeFile(t, filepath.Join(root, "api", "api.shootenum.go"), `package api

var _kind_string_map = map[Kind]string{
	KindUnknow: "Unknow",
	KindCreate: "Create",
}
`)

	defs, err := collect(root, false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, item := range defs {
		for _, binding := range item.bindings {
			got[item.schema] = append(got[item.schema], binding.method+" "+binding.path+" "+binding.in+" "+binding.name)
		}
	}
	assertBindings(t, got["enums.Action"], "get /changes query action")
	assertBindings(t, got["enums.ObjectType"], "get /changes query objectType")
	assertBindings(t, got["api.Kind"], "get /local query kind", "get /local query note", "get /local query status")
	for schema, bindings := range got {
		for _, binding := range bindings {
			if strings.Contains(binding, "post ") {
				t.Fatalf("%s body parameter was expanded: %s", schema, binding)
			}
		}
	}
}

func TestRunRewritesQueryStructEnumParameters(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n\ngo 1.24.0\n")
	writeFile(t, filepath.Join(root, "enums", "status.go"), `package enums

type Action int32

const (
	ActionUnknow Action = iota // 未知
	ActionCreate               // 新增
)
`)
	writeFile(t, filepath.Join(root, "enums", "status.shootenum.go"), `package enums

var _action_string_map = map[Action]string{
	ActionUnknow: "Unknow",
	ActionCreate: "Create",
}
`)
	writeFile(t, filepath.Join(root, "request", "list.go"), `package request

import "example.com/app/enums"

type ChangeList struct {
	Action  enums.Action `+"`json:\"action\" form:\"action\"`"+` // 变更类型，空表示不限
	Keyword string       `+"`json:\"keyword\" form:\"keyword\"`"+`
}
`)
	writeFile(t, filepath.Join(root, "api", "api.go"), `package api

import "example.com/app/request"

// list godoc
// @Param data query request.ChangeList false "筛选与分页"
// @Router /changes [get]
func list() {}
`)
	docs := filepath.Join(root, "docs")
	jsonRaw := `{
  "swagger": "2.0",
  "paths": {"/changes": {"get": {"parameters": [
    {"enum": [0, 1, 1], "format": "int32", "type": "integer", "description": "变更类型，空表示不限", "name": "action", "in": "query"},
    {"maxLength": 200, "type": "string", "description": "编码、名称、说明或操作人", "name": "keyword", "in": "query"}
  ]}}},
  "definitions": {"enums.Action": {"enum": [0, 1, 1], "format": "int32", "type": "integer"}}
}`
	yamlRaw := `definitions:
  enums.Action:
    enum:
    - 0
    - 1
    - 1
    format: int32
    type: integer
paths:
  /changes:
    get:
      parameters:
      - description: 变更类型，空表示不限
        enum:
        - 0
        - 1
        - 1
        format: int32
        in: query
        name: action
        type: integer
      - description: 编码、名称、说明或操作人
        in: query
        maxLength: 200
        name: keyword
        type: string
      responses: {}
swagger: "2.0"
`
	files := map[string]string{
		"swagger.json": jsonRaw,
		"swagger.yaml": yamlRaw,
		"docs.go":      "package docs\n\nconst docTemplate = `" + jsonRaw + "`\n",
	}
	for name, content := range files {
		writeFile(t, filepath.Join(docs, name), content)
	}
	if err := Run(nil); err != nil {
		t.Fatal(err)
	}
	for name := range files {
		content, err := os.ReadFile(filepath.Join(docs, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if !strings.Contains(text, "Unknow") || !strings.Contains(text, "Create") {
			t.Fatalf("%s did not rewrite the query struct enum:\n%s", name, text)
		}
		if strings.Contains(text, "int32") || strings.Contains(text, "type: integer") || strings.Contains(text, `"type": "integer"`) {
			t.Fatalf("%s still contains an integer enum:\n%s", name, text)
		}
		if !strings.Contains(text, "变更类型，空表示不限") || !strings.Contains(text, "keyword") || !strings.Contains(text, "编码、名称、说明或操作人") {
			t.Fatalf("%s lost parameter metadata:\n%s", name, text)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertBindings(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("bindings = %v, want %v", got, want)
	}
	seen := map[string]int{}
	for _, binding := range got {
		seen[binding]++
	}
	for _, binding := range want {
		if seen[binding] != 1 {
			t.Fatalf("bindings = %v, want %v", got, want)
		}
	}
}
