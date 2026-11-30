package req

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	goReq "github.com/imroc/req/v3"
	"github.com/loopopen/shoot/httpc"
	"github.com/loopopen/shoot/middleware"
)

func TestClientUsesReqPipeline(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Req-Middleware") != "yes" {
			t.Error("Req request middleware did not run")
		}
		if got := r.Header.Values("X-Multi"); len(got) != 2 || got[0] != "one" || got[1] != "two" {
			t.Errorf("multi-value header = %v", got)
		}
		if got := r.URL.Query()["tag"]; len(got) != 2 || got[0] != "one" || got[1] != "two" {
			t.Errorf("multi-value query = %v", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"name":"request"}` {
			t.Errorf("body = %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	before, after := false, false
	reqClient := goReq.C().
		OnBeforeRequest(func(_ *goReq.Client, req *goReq.Request) error {
			before = true
			req.SetHeader("X-Req-Middleware", "yes")
			return nil
		}).
		OnAfterResponse(func(_ *goReq.Client, _ *goReq.Response) error {
			after = true
			return nil
		})

	var result payload
	resp, err := New(reqClient).Do(&httpc.Request{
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
	resp, err := New(nil).Do(&httpc.Request{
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

func TestClientResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	resp, err := New(nil).Do(&httpc.Request{
		Context:          context.Background(),
		Method:           http.MethodGet,
		URL:              server.URL,
		MaxResponseBytes: 4,
	})
	var limitErr *middleware.MaxResponseBytesError
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
	if got := string(resp.Body); got != "1234" {
		t.Fatalf("body = %q", got)
	}
}

func TestClientStreamLeavesBodyOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "stream")
	}))
	t.Cleanup(server.Close)

	after := false
	reqClient := goReq.C().OnAfterResponse(func(_ *goReq.Client, _ *goReq.Response) error {
		after = true
		return nil
	})
	resp, err := New(reqClient).Do(&httpc.Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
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
		t.Fatal("Req response middleware did not run")
	}
}

func TestClientStreamResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	resp, err := New(nil).Do(&httpc.Request{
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
	var limitErr *middleware.MaxResponseBytesError
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
	if string(body) != "1234" {
		t.Fatalf("body = %q", body)
	}
}
