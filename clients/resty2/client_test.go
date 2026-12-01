package resty2

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	goResty "github.com/go-resty/resty/v2"
	"github.com/loopopen/shoot/httpc"
)

func TestClientUsesRestyPipeline(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Resty-Middleware") != "yes" {
			t.Error("Resty request middleware did not run")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	before, after := false, false
	restyClient := goResty.New().
		OnBeforeRequest(func(_ *goResty.Client, req *goResty.Request) error {
			before = true
			req.SetHeader("X-Resty-Middleware", "yes")
			return nil
		}).
		OnAfterResponse(func(_ *goResty.Client, _ *goResty.Response) error {
			after = true
			return nil
		})

	var result payload
	resp, err := New(restyClient).Do(&httpc.Request{
		Context: context.Background(),
		Method:  http.MethodPost,
		URL:     server.URL,
		Header:  http.Header{"Content-Type": {"application/json"}},
		Body:    payload{Name: "request"},
		Result:  &result,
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
	restyClient := goResty.New().OnAfterResponse(func(_ *goResty.Client, _ *goResty.Response) error {
		after = true
		return nil
	})
	resp, err := New(restyClient).Do(&httpc.Request{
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
