package http

import (
	"context"
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/loopopen/shoot/httpc"
	"github.com/loopopen/shoot/middleware"
)

func TestClientDo(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.URL.Query().Get("page") != "2" || r.Header.Get("X-Test") != "yes" {
			t.Errorf("request query=%v header=%v", r.URL.Query(), r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"name":"request"}` {
			t.Errorf("body = %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	var result payload
	resp, err := New(nil).Do(&httpc.Request{
		Context: context.Background(),
		Method:  nethttp.MethodPost,
		URL:     server.URL,
		Query:   url.Values{"page": {"2"}},
		Header:  nethttp.Header{"X-Test": {"yes"}, "Content-Type": {"application/json"}},
		Body:    payload{Name: "request"},
		Result:  &result,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "response" || string(resp.Body) != `{"name":"response"}` {
		t.Fatalf("result=%+v body=%s", result, resp.Body)
	}
}

func TestClientResponseLimit(t *testing.T) {
	server := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	_, err := New(nil).Do(&httpc.Request{
		Context:          context.Background(),
		Method:           nethttp.MethodGet,
		URL:              server.URL,
		Header:           make(nethttp.Header),
		MaxResponseBytes: 4,
	})
	var limitErr *middleware.MaxResponseBytesError
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
}

func TestClientStreamLeavesBodyOpen(t *testing.T) {
	server := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		_, _ = io.WriteString(w, "stream")
	}))
	t.Cleanup(server.Close)

	resp, err := New(nil).Do(&httpc.Request{
		Context: context.Background(),
		Method:  nethttp.MethodGet,
		URL:     server.URL,
		Header:  make(nethttp.Header),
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
}
