package httpc

import (
	"net/http"
	"testing"
)

func TestJSONContentType(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{value: "application/json", want: true},
		{value: "application/json; charset=utf-8", want: true},
		{value: "text/json", want: true},
		{value: "application/problem+json", want: true},
		{value: "APPLICATION/JSON", want: true},
		{value: "text/plain; charset=utf-8", want: false},
		{value: "text/html", want: false},
		{value: "", want: false},
		{value: "json", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := JSONContentType(tt.value); got != tt.want {
				t.Fatalf("JSONContentType(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestDecodeResponse(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}
	tests := []struct {
		name       string
		status     int
		mediaType  string
		body       string
		useError   bool
		wantResult payload
		wantError  payload
		wantErr    bool
	}{
		{
			name:       "success json",
			status:     http.StatusOK,
			mediaType:  "application/json",
			body:       `{"name":"response"}`,
			wantResult: payload{Name: "response", Code: "keep"},
		},
		{
			name:       "success problem json",
			status:     http.StatusCreated,
			mediaType:  "application/problem+json; charset=utf-8",
			body:       `{"name":"created"}`,
			wantResult: payload{Name: "created", Code: "keep"},
		},
		{
			name:       "failure json shares result",
			status:     http.StatusBadRequest,
			mediaType:  "application/json",
			body:       `{"name":"invalid"}`,
			wantResult: payload{Name: "invalid", Code: "keep"},
		},
		{
			name:      "failure json uses error target",
			status:    http.StatusBadRequest,
			mediaType: "application/json",
			body:      `{"name":"invalid"}`,
			useError:  true,
			wantError: payload{Name: "invalid", Code: "keep"},
		},
		{
			name:       "success json leaves error target",
			status:     http.StatusOK,
			mediaType:  "text/json",
			body:       `{"name":"response"}`,
			useError:   true,
			wantResult: payload{Name: "response", Code: "keep"},
		},
		{
			name:      "redirect uses error target",
			status:    http.StatusFound,
			mediaType: "application/json",
			body:      `{"name":"moved"}`,
			useError:  true,
			wantError: payload{Name: "moved", Code: "keep"},
		},
		{
			name:      "plain failure stays raw",
			status:    http.StatusTooManyRequests,
			mediaType: "text/plain",
			body:      "too many requests",
		},
		{
			name:      "plain success stays raw",
			status:    http.StatusOK,
			mediaType: "text/plain; charset=utf-8",
			body:      `{"name":"response"}`,
		},
		{
			name:   "missing content type stays raw",
			status: http.StatusBadRequest,
			body:   `{"name":"invalid"}`,
		},
		{
			name:      "empty json body",
			status:    http.StatusBadRequest,
			mediaType: "application/json",
		},
		{
			name:      "invalid json",
			status:    http.StatusOK,
			mediaType: "application/json",
			body:      "not json",
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := payload{Name: "unchanged", Code: "keep"}
			apiErr := payload{Name: "unchanged", Code: "keep"}
			header := make(http.Header)
			if tt.mediaType != "" {
				header.Set("Content-Type", tt.mediaType)
			}
			resp := &Response{
				RawResponse: &http.Response{StatusCode: tt.status, Header: header},
				Body:        []byte(tt.body),
			}
			var errorTarget any
			if tt.useError {
				errorTarget = &apiErr
			}
			err := DecodeResponse(resp, &result, errorTarget)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected decode error")
				}
				if string(resp.Body) != tt.body {
					t.Fatalf("body = %q, want preserved body", resp.Body)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantResult := tt.wantResult
			if wantResult == (payload{}) {
				wantResult = payload{Name: "unchanged", Code: "keep"}
			}
			wantError := tt.wantError
			if wantError == (payload{}) {
				wantError = payload{Name: "unchanged", Code: "keep"}
			}
			if result != wantResult {
				t.Fatalf("result = %+v, want %+v", result, wantResult)
			}
			if apiErr != wantError {
				t.Fatalf("error = %+v, want %+v", apiErr, wantError)
			}
		})
	}
	if err := DecodeResponse(nil, &struct{}{}, nil); err != nil {
		t.Fatal(err)
	}
}
