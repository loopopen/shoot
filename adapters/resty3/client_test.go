package resty3

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/loopopen/shoot/rest"
	"resty.dev/v3"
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
		if got := r.URL.Query()["tag"]; len(got) != 2 || got[0] != "one" || got[1] != "two" {
			t.Errorf("multi-value query = %v", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "{\"name\":\"request\"}\n" {
			t.Errorf("body = %q", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	before, after := false, false
	restyClient := resty.New()
	t.Cleanup(func() { _ = restyClient.Close() })
	restyClient.
		AddRequestMiddleware(func(_ *resty.Client, req *resty.Request) error {
			before = true
			req.SetHeader("X-Resty-Middleware", "yes")
			return nil
		}).
		AddResponseMiddleware(func(_ *resty.Client, _ *resty.Response) error {
			after = true
			return nil
		})

	var result payload
	resp, err := New(restyClient).Do(&rest.Request{
		Context: context.Background(),
		Method:  http.MethodPost,
		URL:     server.URL,
		Query:   url.Values{"tag": {"one", "two"}},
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

func TestClientDecodesErrorResult(t *testing.T) {
	type payload struct {
		Message string `json:"message"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"message":"invalid"}`)
	}))
	t.Cleanup(server.Close)

	var result payload
	resp, err := New(nil).Do(&rest.Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Result:  &result,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.RawResponse.StatusCode != http.StatusBadRequest || result.Message != "invalid" {
		t.Fatalf("status=%d result=%+v", resp.RawResponse.StatusCode, result)
	}
}

func TestClientStreamLeavesBodyOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "stream")
	}))
	t.Cleanup(server.Close)

	after := false
	restyClient := resty.New()
	t.Cleanup(func() { _ = restyClient.Close() })
	restyClient.AddResponseMiddleware(func(_ *resty.Client, _ *resty.Response) error {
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
	if !after {
		t.Fatal("Resty response middleware did not run")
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
	if resp == nil || string(resp.Body) != "1234" {
		t.Fatalf("response = %#v", resp)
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
