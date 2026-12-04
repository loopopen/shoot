package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestListTasksUsesStringEnum(t *testing.T) {
	response := testRequest(t, "/api/v1/tasks?status=done")
	defer response.Body.Close()
	body := readBody(t, response)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.StatusCode, http.StatusOK, body)
	}
	if !strings.Contains(body, `"status":"done"`) {
		t.Fatalf("response does not contain string enum: %s", body)
	}
}

func TestListTasksAcceptsUnknowEnum(t *testing.T) {
	response := testRequest(t, "/api/v1/tasks?status=unknow")
	defer response.Body.Close()
	body := readBody(t, response)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.StatusCode, http.StatusOK, body)
	}
	if !strings.Contains(body, `"status":"unknow"`) {
		t.Fatalf("response does not contain unknow enum: %s", body)
	}
}

func TestListTasksRejectsInvalidEnum(t *testing.T) {
	response := testRequest(t, "/api/v1/tasks?status=stopped")
	defer response.Body.Close()
	body := readBody(t, response)

	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d: %s", response.StatusCode, http.StatusBadRequest, body)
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
			request := httptest.NewRequest(test.method, test.target, strings.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			if test.header != "" {
				request.Header.Set("X-Task-Status", test.header)
			}
			response := sendRequest(t, request)
			defer response.Body.Close()
			body := readBody(t, response)

			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d: %s", response.StatusCode, http.StatusOK, body)
			}
			if !strings.Contains(body, `"status":"done"`) {
				t.Fatalf("response does not contain string enum: %s", body)
			}
		})
	}
}

func TestSwaggerMiddleware(t *testing.T) {
	uiResponse := testRequest(t, "/swagger")
	defer uiResponse.Body.Close()
	uiBody := readBody(t, uiResponse)
	if uiResponse.StatusCode != http.StatusOK {
		t.Fatalf("Swagger UI status = %d, want %d: %s", uiResponse.StatusCode, http.StatusOK, uiBody)
	}
	if !strings.Contains(uiBody, "SwaggerUIBundle") || !strings.Contains(uiBody, "swagger.json") {
		t.Fatalf("unexpected Swagger UI response: %s", uiBody)
	}

	specResponse := testRequest(t, "/swagger.json")
	defer specResponse.Body.Close()
	if specResponse.StatusCode != http.StatusOK {
		t.Fatalf("Swagger spec status = %d, want %d", specResponse.StatusCode, http.StatusOK)
	}
}

func TestSwaggerSchemaUsesStringEnum(t *testing.T) {
	var document map[string]any
	if err := json.Unmarshal(swaggerJSON, &document); err != nil {
		t.Fatal(err)
	}
	if document["openapi"] != "3.1.0" {
		t.Fatalf("OpenAPI version = %v, want 3.1.0", document["openapi"])
	}
	components := document["components"].(map[string]any)
	schemas := components["schemas"].(map[string]any)
	assertStringEnum(t, schemas["model.TaskStatus"].(map[string]any))

	paths := document["paths"].(map[string]any)
	for _, test := range []struct {
		path   string
		method string
		in     string
	}{
		{path: "/tasks", method: "get", in: "query"},
		{path: "/tasks/{status}", method: "get", in: "path"},
		{path: "/tasks/header", method: "get", in: "header"},
	} {
		operation := paths[test.path].(map[string]any)[test.method].(map[string]any)
		parameter := operation["parameters"].([]any)[0].(map[string]any)
		if parameter["in"] != test.in {
			t.Fatalf("%s parameter in = %v, want %s", test.path, parameter["in"], test.in)
		}
		assertStringEnum(t, parameter["schema"].(map[string]any))
	}

	bodyOperation := paths["/tasks/body"].(map[string]any)["post"].(map[string]any)
	bodyContent := bodyOperation["requestBody"].(map[string]any)["content"].(map[string]any)
	bodySchema := bodyContent["application/json"].(map[string]any)["schema"].(map[string]any)
	if bodySchema["$ref"] != "#/components/schemas/model.CreateTaskRequest" {
		t.Fatalf("body schema ref = %v, want CreateTaskRequest", bodySchema["$ref"])
	}
	requestSchema := schemas["model.CreateTaskRequest"].(map[string]any)
	statusProperty := requestSchema["properties"].(map[string]any)["status"].(map[string]any)
	if statusProperty["$ref"] != "#/components/schemas/model.TaskStatus" {
		t.Fatalf("request status ref = %v, want TaskStatus", statusProperty["$ref"])
	}

	formOperation := paths["/tasks/form"].(map[string]any)["post"].(map[string]any)
	formContent := formOperation["requestBody"].(map[string]any)["content"].(map[string]any)
	formSchema := formContent["application/x-www-form-urlencoded"].(map[string]any)["schema"].(map[string]any)
	formProperties := formSchema["properties"].(map[string]any)
	assertStringEnum(t, formProperties["status"].(map[string]any))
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

func testRequest(t *testing.T, target string) *http.Response {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	return sendRequest(t, request)
}

func sendRequest(t *testing.T, request *http.Request) *http.Response {
	t.Helper()
	response, err := newApp().Test(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
