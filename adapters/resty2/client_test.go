package resty2

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-resty/resty/v2"
	"github.com/loopopen/shoot/rest"
)

func TestClientUsesRestyPipeline(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Resty-Middleware") != "yes" {
			t.Error("Resty request middleware did not run")
		}
		if got := r.Header.Values("X-Multi"); len(got) != 2 || got[0] != "one" || got[1] != "two" {
			t.Errorf("multi-value header = %v", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	before, after := false, false
	restyClient := resty.New().
		OnBeforeRequest(func(_ *resty.Client, req *resty.Request) error {
			before = true
			req.SetHeader("X-Resty-Middleware", "yes")
			return nil
		}).
		OnAfterResponse(func(_ *resty.Client, _ *resty.Response) error {
			after = true
			return nil
		})

	var result payload
	resp, err := New(restyClient).Do(&rest.Request{
		Context: context.Background(),
		Method:  http.MethodPost,
		URL:     server.URL,
		Header: http.Header{
			"Content-Type": {"application/json"},
			"X-Multi":      {"one", "two"},
		},
		Body:   payload{Name: "request"},
		Result: &result,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !before || !after {
		t.Fatalf("middleware before=%v after=%v", before, after)
	}
	if result.Name != "response" || string(resp.Body) != `{"name":"response"}` {
		t.Fatalf("result=%+v body=%s", result, resp.Body)
	}
}

func TestClientStreamUsesRawResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "stream")
	}))
	t.Cleanup(server.Close)

	after := false
	restyClient := resty.New().OnAfterResponse(func(_ *resty.Client, _ *resty.Response) error {
		after = true
		return nil
	})
	resp, err := New(restyClient).Do(&rest.Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Stream:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.RawResponse.Body)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.RawResponse.Body.Close()
	if string(body) != "stream" || resp.Body != nil {
		t.Fatalf("stream=%q buffered=%q", body, resp.Body)
	}
	if after {
		t.Fatal("Resty response middleware unexpectedly ran for a raw stream")
	}
}

func TestClientResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	resp, err := New(nil).Do(&rest.Request{
		Context:          context.Background(),
		Method:           http.MethodGet,
		URL:              server.URL,
		MaxResponseBytes: 4,
	})
	var limitErr *rest.ErrMaxResponseBytes
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
	if resp == nil {
		t.Fatal("response is nil")
	}
}

func TestClientStreamResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	resp, err := New(nil).Do(&rest.Request{
		Context:          context.Background(),
		Method:           http.MethodGet,
		URL:              server.URL,
		Stream:           true,
		MaxResponseBytes: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.RawResponse.Body)
	_ = resp.RawResponse.Body.Close()
	var limitErr *rest.ErrMaxResponseBytes
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
	if string(body) != "1234" {
		t.Fatalf("body = %q", body)
	}
}
