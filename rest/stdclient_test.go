package rest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestStdClientDo(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	resp, err := NewStdClient(nil).Do(&Request{
		Context: context.Background(),
		Method:  http.MethodPost,
		URL:     server.URL,
		Query:   url.Values{"page": {"2"}},
		Header:  http.Header{"X-Test": {"yes"}, "Content-Type": {"application/json"}},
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

func TestStdClientResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	_, err := NewStdClient(nil).Do(&Request{
		Context:          context.Background(),
		Method:           http.MethodGet,
		URL:              server.URL,
		Header:           make(http.Header),
		MaxResponseBytes: 4,
	})
	var limitErr *MaxResponseBytesError
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
}

func TestStdClientDoesNotDecodeFailureBodyIntoResult(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "too many requests")
	}))
	t.Cleanup(server.Close)

	result := payload{Name: "unchanged"}
	resp, err := NewStdClient(nil).Do(&Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Result:  &result,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.RawResponse.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.RawResponse.StatusCode)
	}
	if string(resp.Body) != "too many requests" {
		t.Fatalf("body = %q, want failure body", resp.Body)
	}
	if result.Name != "unchanged" {
		t.Fatalf("result = %+v, failure body was decoded into result", result)
	}
}

func TestStdClientDecodesJSONFailureIntoSharedResult(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"name":"invalid"}`)
	}))
	t.Cleanup(server.Close)

	var result payload
	resp, err := NewStdClient(nil).Do(&Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Result:  &result,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode() != http.StatusBadRequest || result.Name != "invalid" {
		t.Fatalf("status = %d result = %+v", resp.StatusCode(), result)
	}
}

func TestStdClientDecodesJSONFailureIntoErrorTarget(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"name":"invalid"}`)
	}))
	t.Cleanup(server.Close)

	result := payload{Name: "unchanged"}
	var apiErr payload
	resp, err := NewStdClient(nil).Do(&Request{
		Context:     context.Background(),
		Method:      http.MethodGet,
		URL:         server.URL,
		Header:      make(http.Header),
		Result:      &result,
		ErrorResult: &apiErr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode() != http.StatusBadRequest || result.Name != "unchanged" || apiErr.Name != "invalid" {
		t.Fatalf("status = %d result = %+v error = %+v", resp.StatusCode(), result, apiErr)
	}
}

func TestStdClientReturnsInvalidSuccessResultError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "not json")
	}))
	t.Cleanup(server.Close)

	var result struct {
		Name string `json:"name"`
	}
	resp, err := NewStdClient(nil).Do(&Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Result:  &result,
	})
	if err == nil {
		t.Fatal("expected JSON decode error")
	}
	if resp == nil || string(resp.Body) != "not json" {
		t.Fatalf("response = %#v, want preserved response body", resp)
	}
}

func TestStdClientDoesNotDecodeNonJSONSuccessBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	result := struct {
		Name string `json:"name"`
	}{Name: "unchanged"}
	resp, err := NewStdClient(nil).Do(&Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Result:  &result,
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Body) != `{"name":"response"}` {
		t.Fatalf("body = %q, want preserved text body", resp.Body)
	}
	if result.Name != "unchanged" {
		t.Fatalf("result = %+v, non-JSON response was decoded", result)
	}
}

func TestStdClientRetryUsesRetryAfterBeforeDecodingResult(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, "too many requests")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	var result payload
	req := &Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Result:  &result,
	}
	call, err := ApplyRequestOptions(req, 0)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := Do(*new(Conf).With(Adapter(NewStdClient(nil)), Retry(RetryPolicy{Count: 1})), req, call)
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if resp.RawResponse.StatusCode != http.StatusOK || result.Name != "response" {
		t.Fatalf("status = %d result = %+v", resp.RawResponse.StatusCode, result)
	}
}

func TestStdClientRetryDecodesOnlyTheWinningBody(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		if attempts == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"code":"stale","name":"old"}`)
			return
		}
		_, _ = io.WriteString(w, `{"name":"response"}`)
	}))
	t.Cleanup(server.Close)

	var result payload
	req := &Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     server.URL,
		Header:  make(http.Header),
		Result:  &result,
	}
	call, err := ApplyRequestOptions(req, 0)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := Do(*new(Conf).With(Adapter(NewStdClient(nil)), Retry(RetryPolicy{Count: 1, Wait: 0})), req, call)
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || resp.StatusCode() != http.StatusOK || result.Name != "response" || result.Code != "" {
		t.Fatalf("attempts = %d status = %d result = %+v", attempts, resp.StatusCode(), result)
	}
}

func TestStdClientStreamLeavesBodyOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "stream")
	}))
	t.Cleanup(server.Close)

	resp, err := NewStdClient(nil).Do(&Request{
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
}

func TestStdClientStreamResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345")
	}))
	t.Cleanup(server.Close)

	resp, err := NewStdClient(nil).Do(&Request{
		Context:          context.Background(),
		Method:           http.MethodGet,
		URL:              server.URL,
		Header:           make(http.Header),
		Stream:           true,
		MaxResponseBytes: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.RawResponse.Body)
	_ = resp.RawResponse.Body.Close()
	var limitErr *MaxResponseBytesError
	if !errors.As(err, &limitErr) || limitErr.Limit != 4 {
		t.Fatalf("error = %v", err)
	}
	if string(body) != "1234" {
		t.Fatalf("body = %q", body)
	}
}
