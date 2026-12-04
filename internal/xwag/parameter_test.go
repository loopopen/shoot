package xwag

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRewriteSwagger2OtherParameterLocations(t *testing.T) {
	item := enumDef{
		schema: "api.Action",
		values: []enumValue{
			{name: "ActionUnknow", value: "unknow"},
			{name: "ActionCreate", value: "create"},
		},
		bindings: []paramBinding{
			{path: "/tasks/{pathStatus}", method: "post", name: "pathStatus", in: "path"},
			{path: "/tasks/{pathStatus}", method: "post", name: "headerStatus", in: "header"},
			{path: "/tasks/{pathStatus}", method: "post", name: "formStatus", in: "formdata"},
			{path: "/body", method: "post", name: "payload", in: "body"},
		},
	}
	jsonRaw := `{
  "swagger": "2.0",
  "paths": {
    "/tasks/{pathStatus}": {"post": {"parameters": [
      {"in": "path", "name": "pathStatus", "required": true, "type": "integer", "enum": [0, 1]},
      {"in": "header", "name": "headerStatus", "type": "integer", "enum": [0, 1]},
      {"in": "formData", "name": "formStatus", "type": "integer", "enum": [0, 1]}
    ]}},
    "/body": {"post": {"parameters": [
      {"in": "body", "name": "payload", "schema": {"type": "integer"}}
    ]}}
  },
  "definitions": {"api.Action": {"type": "integer", "enum": [0, 1]}}
}`
	yamlRaw := `definitions:
  api.Action:
    type: integer
    enum:
    - 0
    - 1
paths:
  /body:
    post:
      parameters:
      - in: body
        name: payload
        schema:
          type: integer
      responses: {}
  /tasks/{pathStatus}:
    post:
      parameters:
      - in: path
        name: pathStatus
        required: true
        type: integer
      - in: header
        name: headerStatus
        type: integer
      - in: formData
        name: formStatus
        type: integer
      responses: {}
swagger: "2.0"
`

	jsonGot, err := rewriteJSON(jsonRaw, []enumDef{item}, specSwagger2)
	if err != nil {
		t.Fatal(err)
	}
	assertSwagger2ParameterEnums(t, jsonGot)
	yamlGot, err := rewriteYAML(yamlRaw, []enumDef{item}, specSwagger2)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(yamlGot, "type: integer") || strings.Count(yamlGot, "- unknow") != 5 {
		t.Fatalf("Swagger 2 YAML parameters were not all rewritten:\n%s", yamlGot)
	}
}

func TestRewriteOpenAPI3OtherParameterLocations(t *testing.T) {
	item := enumDef{
		schema: "api.Action",
		values: []enumValue{
			{name: "ActionUnknow", value: "unknow"},
			{name: "ActionCreate", value: "create"},
		},
		bindings: []paramBinding{
			{path: "/tasks/{pathStatus}", method: "post", name: "pathStatus", in: "path"},
			{path: "/tasks/{pathStatus}", method: "post", name: "headerStatus", in: "header"},
			{path: "/body", method: "post", name: "payload", in: "body"},
			{path: "/form", method: "post", name: "formStatus", in: "formdata"},
		},
	}
	jsonRaw := `{
  "openapi": "3.1.0",
  "components": {"schemas": {"api.Action": {"type": "integer", "enum": [0, 1]}}},
  "paths": {
    "/tasks/{pathStatus}": {"post": {"parameters": [
      {"in": "path", "name": "pathStatus", "schema": {"type": "integer", "enum": [0, 1]}},
      {"in": "header", "name": "headerStatus", "schema": {"type": "integer", "enum": [0, 1]}}
    ]}},
    "/body": {"post": {"requestBody": {"content": {
      "application/json": {"schema": {"type": "object"}},
      "text/plain": {"schema": {"title": "payload", "type": "integer"}}
    }}}},
    "/form": {"post": {"requestBody": {"content": {
      "application/x-www-form-urlencoded": {"schema": {"type": "object", "properties": {
        "formStatus": {"description": "Form status", "type": "integer"}
      }}}
    }}}}
  }
}`
	yamlRaw := `components:
  schemas:
    api.Action:
      type: integer
      enum:
      - 0
      - 1
openapi: 3.1.0
paths:
  /body:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
          text/plain:
            schema:
              title: payload
              type: integer
      responses: null
  /form:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              properties:
                formStatus:
                  description: Form status
                  type: integer
              type: object
      responses: null
  /tasks/{pathStatus}:
    post:
      parameters:
      - in: path
        name: pathStatus
        schema:
          type: integer
      - in: header
        name: headerStatus
        schema:
          type: integer
      responses: null
`

	jsonGot, err := rewriteJSON(jsonRaw, []enumDef{item}, specOpenAPI3)
	if err != nil {
		t.Fatal(err)
	}
	assertOpenAPI3ParameterEnums(t, jsonGot)
	yamlGot, err := rewriteYAML(yamlRaw, []enumDef{item}, specOpenAPI3)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(yamlGot, "type: integer") || strings.Count(yamlGot, "- unknow") != 6 {
		t.Fatalf("OpenAPI 3 YAML parameters were not all rewritten:\n%s", yamlGot)
	}
	if !strings.Contains(yamlGot, "description: Form status") {
		t.Fatalf("form parameter description was lost:\n%s", yamlGot)
	}
}

func assertSwagger2ParameterEnums(t *testing.T, text string) {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(text), &document); err != nil {
		t.Fatal(err)
	}
	paths := document["paths"].(map[string]any)
	tasks := paths["/tasks/{pathStatus}"].(map[string]any)["post"].(map[string]any)
	for _, raw := range tasks["parameters"].([]any) {
		assertJSONEnum(t, raw.(map[string]any))
	}
	body := paths["/body"].(map[string]any)["post"].(map[string]any)
	bodyParameter := body["parameters"].([]any)[0].(map[string]any)
	assertJSONEnum(t, bodyParameter["schema"].(map[string]any))
}

func assertOpenAPI3ParameterEnums(t *testing.T, text string) {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(text), &document); err != nil {
		t.Fatal(err)
	}
	paths := document["paths"].(map[string]any)
	tasks := paths["/tasks/{pathStatus}"].(map[string]any)["post"].(map[string]any)
	for _, raw := range tasks["parameters"].([]any) {
		parameter := raw.(map[string]any)
		assertJSONEnum(t, parameter["schema"].(map[string]any))
	}
	body := paths["/body"].(map[string]any)["post"].(map[string]any)
	bodyContent := body["requestBody"].(map[string]any)["content"].(map[string]any)
	for _, mediaValue := range bodyContent {
		media := mediaValue.(map[string]any)
		assertJSONEnum(t, media["schema"].(map[string]any))
	}
	form := paths["/form"].(map[string]any)["post"].(map[string]any)
	formContent := form["requestBody"].(map[string]any)["content"].(map[string]any)
	formMedia := formContent["application/x-www-form-urlencoded"].(map[string]any)
	formSchema := formMedia["schema"].(map[string]any)
	formProperty := formSchema["properties"].(map[string]any)["formStatus"].(map[string]any)
	assertJSONEnum(t, formProperty)
	if formProperty["description"] != "Form status" {
		t.Fatalf("form description = %v, want Form status", formProperty["description"])
	}
}

func assertJSONEnum(t *testing.T, schema map[string]any) {
	t.Helper()
	if schema["type"] != "string" {
		t.Fatalf("enum type = %v, want string: %#v", schema["type"], schema)
	}
	values, ok := schema["enum"].([]any)
	if !ok || len(values) != 2 || values[0] != "unknow" || values[1] != "create" {
		t.Fatalf("enum = %#v, want [unknow create]", schema["enum"])
	}
}
