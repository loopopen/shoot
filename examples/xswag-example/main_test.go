package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestListTasksUsesStringEnum(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/tasks?status=done", nil)

	newRouter().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"status":"done"`) {
		t.Fatalf("response does not contain string enum: %s", response.Body.String())
	}
}

func TestListTasksAcceptsUnknowEnum(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/tasks?status=unknow", nil)

	newRouter().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"status":"unknow"`) {
		t.Fatalf("response does not contain unknow enum: %s", response.Body.String())
	}
}

func TestListTasksRejectsInvalidEnum(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/tasks?status=stopped", nil)

	newRouter().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
}

func TestOtherParameterStylesUseStringEnum(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		target      string
		body        string
		contentType string
		header      string
	}{
		{name: "path", method: http.MethodGet, target: "/api/v1/tasks/done"},
		{name: "header", method: http.MethodGet, target: "/api/v1/tasks/header", header: "done"},
		{name: "body", method: http.MethodPost, target: "/api/v1/tasks/body", body: `{"status":"done"}`, contentType: "application/json"},
		{name: "formData", method: http.MethodPost, target: "/api/v1/tasks/form", body: url.Values{"status": {"done"}}.Encode(), contentType: "application/x-www-form-urlencoded"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.target, strings.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			if test.header != "" {
				request.Header.Set("X-Task-Status", test.header)
			}

			newRouter().ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
			}
			if !strings.Contains(response.Body.String(), `"status":"done"`) {
				t.Fatalf("response does not contain string enum: %s", response.Body.String())
			}
		})
	}
}

func TestSwaggerUIUsesSwagger2Document(t *testing.T) {
	router := newRouter()

	indexResponse := httptest.NewRecorder()
	indexRequest := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	router.ServeHTTP(indexResponse, indexRequest)
	if indexResponse.Code != http.StatusOK {
		t.Fatalf("Swagger UI status = %d, want %d", indexResponse.Code, http.StatusOK)
	}
	if !strings.Contains(indexResponse.Body.String(), "Swagger UI") {
		t.Fatalf("unexpected Swagger UI index: %s", indexResponse.Body.String())
	}

	initializerResponse := httptest.NewRecorder()
	initializerRequest := httptest.NewRequest(http.MethodGet, "/swagger/swagger-initializer.js", nil)
	router.ServeHTTP(initializerResponse, initializerRequest)
	if initializerResponse.Code != http.StatusOK {
		t.Fatalf("Swagger initializer status = %d, want %d", initializerResponse.Code, http.StatusOK)
	}
	if !strings.Contains(initializerResponse.Body.String(), `url: "/swagger.json"`) {
		t.Fatalf("Swagger UI does not use /swagger.json: %s", initializerResponse.Body.String())
	}
	if !strings.Contains(initializerResponse.Body.String(), "defaultModelsExpandDepth: 1") {
		t.Fatalf("Swagger UI models are not enabled: %s", initializerResponse.Body.String())
	}
}

func TestSwaggerSchemaUsesStringEnum(t *testing.T) {
	var document map[string]any
	if err := json.Unmarshal(swaggerJSON, &document); err != nil {
		t.Fatal(err)
	}
	if document["swagger"] != "2.0" {
		t.Fatalf("Swagger version = %v, want 2.0", document["swagger"])
	}
	if document["basePath"] != "/api/v1" {
		t.Fatalf("basePath = %v, want /api/v1", document["basePath"])
	}
	definitions, ok := document["definitions"].(map[string]any)
	if !ok {
		t.Fatal("Swagger document has no definitions")
	}
	schema, ok := definitions["model.TaskStatus"].(map[string]any)
	if !ok {
		t.Fatalf("model.TaskStatus schema is missing: %#v", definitions)
	}
	assertStringEnum(t, schema)

	paths := document["paths"].(map[string]any)
	for _, test := range []struct {
		path   string
		method string
		in     string
	}{
		{path: "/tasks", method: "get", in: "query"},
		{path: "/tasks/{status}", method: "get", in: "path"},
		{path: "/tasks/header", method: "get", in: "header"},
		{path: "/tasks/form", method: "post", in: "formData"},
	} {
		operation := paths[test.path].(map[string]any)[test.method].(map[string]any)
		parameter := operation["parameters"].([]any)[0].(map[string]any)
		if parameter["in"] != test.in {
			t.Fatalf("%s parameter in = %v, want %s", test.path, parameter["in"], test.in)
		}
		assertStringEnum(t, parameter)
	}

	bodyOperation := paths["/tasks/body"].(map[string]any)["post"].(map[string]any)
	bodyParameter := bodyOperation["parameters"].([]any)[0].(map[string]any)
	if bodyParameter["in"] != "body" {
		t.Fatalf("body parameter in = %v, want body", bodyParameter["in"])
	}
	bodySchema := bodyParameter["schema"].(map[string]any)
	if bodySchema["$ref"] != "#/definitions/model.CreateTaskRequest" {
		t.Fatalf("body schema ref = %v, want CreateTaskRequest", bodySchema["$ref"])
	}
	requestSchema := definitions["model.CreateTaskRequest"].(map[string]any)
	statusProperty := requestSchema["properties"].(map[string]any)["status"].(map[string]any)
	if statusProperty["$ref"] != "#/definitions/model.TaskStatus" {
		t.Fatalf("request status ref = %v, want TaskStatus", statusProperty["$ref"])
	}
}

func assertStringEnum(t *testing.T, schema map[string]any) {
	t.Helper()
	if schema["type"] != "string" {
		t.Fatalf("enum type = %v, want string", schema["type"])
	}
	values, ok := schema["enum"].([]any)
	want := []any{"unknow", "pending", "running", "done"}
	if !ok || len(values) != len(want) {
		t.Fatalf("enum values = %#v, want %v", schema["enum"], want)
	}
	for i := range want {
		if values[i] != want[i] {
			t.Fatalf("enum[%d] = %v, want %v", i, values[i], want[i])
		}
	}
}
