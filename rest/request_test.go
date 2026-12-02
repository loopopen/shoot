package rest

import (
	"context"
	"net/http"
	"testing"
)

func TestNewRequest(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "value")
	req := NewRequest(ctx, http.MethodGet, "https://example.com/items")

	if req.Context != ctx {
		t.Fatal("Context was not preserved")
	}
	if req.Method != http.MethodGet {
		t.Fatalf("Method = %q, want %q", req.Method, http.MethodGet)
	}
	if req.URL != "https://example.com/items" {
		t.Fatalf("URL = %q, want %q", req.URL, "https://example.com/items")
	}
	if req.Query == nil {
		t.Fatal("Query is nil")
	}
	if req.Header == nil {
		t.Fatal("Header is nil")
	}
}

func TestNewRequestWithNilContext(t *testing.T) {
	req := NewRequest(nil, http.MethodGet, "https://example.com")
	if req.Context == nil {
		t.Fatal("Context is nil")
	}
	if req.Context != context.Background() {
		t.Fatal("Context is not context.Background()")
	}
}
