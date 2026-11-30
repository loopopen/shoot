package httpc

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func newRequest(t *testing.T) *Request {
	t.Helper()
	return &Request{
		Context: context.Background(),
		Method:  http.MethodGet,
		URL:     "https://example.com",
		Query:   url.Values{"keep": {"yes"}, "replace": {"old"}},
		Header:  make(http.Header),
	}
}

func applyOptions(t *testing.T, req *Request, options ...RequestOption) func() {
	t.Helper()
	call, err := ApplyRequestOptions(req, 0, options...)
	if err != nil {
		t.Fatal(err)
	}
	return call.Cancel
}

func TestRequestHeaderOptions(t *testing.T) {
	req := newRequest(t)
	req.Header.Add("Authorization", "old")

	cleanup := applyOptions(t, req,
		WithHeader("Authorization", "first"),
		WithHeaders(http.Header{"X-Value": {"one", "two"}}),
		WithBearerToken("token"),
		WithAccept("application/xml"),
		WithContentType("application/json"),
		WithUserAgent("shoot-test"),
	)
	defer cleanup()

	if got := req.Header.Values("Authorization"); len(got) != 1 || got[0] != "Bearer token" {
		t.Fatalf("Authorization values = %v, want [Bearer token]", got)
	}
	if got := req.Header.Values("X-Value"); len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("X-Value values = %v, want [one two]", got)
	}
	if got := req.Header.Get("Accept"); got != "application/xml" {
		t.Fatalf("Accept = %q, want application/xml", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got := req.Header.Get("User-Agent"); got != "shoot-test" {
		t.Fatalf("User-Agent = %q, want shoot-test", got)
	}
}

func TestWithBasicAuth(t *testing.T) {
	req := newRequest(t)
	cleanup := applyOptions(t, req, WithBasicAuth("user", "password"))
	defer cleanup()

	httpReq, _ := http.NewRequest(http.MethodGet, req.URL, nil)
	httpReq.Header = req.Header
	username, password, ok := httpReq.BasicAuth()
	if !ok || username != "user" || password != "password" {
		t.Fatalf("BasicAuth() = %q, %q, %v", username, password, ok)
	}
}

func TestRequestQueryOptions(t *testing.T) {
	req := newRequest(t)
	cleanup := applyOptions(t, req,
		WithQueryParam("replace", "new"),
		WithQueryParams(url.Values{
			"multi":   {"one", "two"},
			"replace": {"newest"},
		}),
	)
	defer cleanup()

	query := req.Query
	if got := query.Get("keep"); got != "yes" {
		t.Fatalf("keep = %q, want yes", got)
	}
	if got := query.Get("replace"); got != "newest" {
		t.Fatalf("replace = %q, want newest", got)
	}
	if got := query["multi"]; len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("multi = %v, want [one two]", got)
	}
}

func TestWithCookies(t *testing.T) {
	req := newRequest(t)
	cleanup := applyOptions(t, req,
		WithCookie(&http.Cookie{Name: "session", Value: "abc"}),
		WithCookies(&http.Cookie{Name: "theme", Value: "dark"}),
	)
	defer cleanup()

	cookies := req.Cookies
	if len(cookies) != 2 || cookies[0].Name != "session" || cookies[1].Name != "theme" {
		t.Fatalf("cookies = %v", cookies)
	}
}

func TestWithDeadlineCleansUpContext(t *testing.T) {
	req := newRequest(t)
	cleanup := applyOptions(t, req, WithDeadline(time.Now().Add(time.Hour)))
	if _, ok := req.Context.Deadline(); !ok {
		t.Fatal("request context has no deadline")
	}

	cleanup()
	select {
	case <-req.Context.Done():
		if req.Context.Err() != context.Canceled {
			t.Fatalf("context error = %v, want context.Canceled", req.Context.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("request context was not canceled by cleanup")
	}
}

func TestClientDefaultTimeoutStaysPerAttempt(t *testing.T) {
	req := newRequest(t)
	call, err := ApplyRequestOptions(req, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer call.Cancel()

	if _, ok := req.Context.Deadline(); ok {
		t.Fatal("per-attempt timeout was attached to the parent context")
	}
	if call.attemptTimeout != time.Hour {
		t.Fatalf("attempt timeout = %v, want 1h", call.attemptTimeout)
	}
}

func TestRequestTimeoutOverridesClientDefault(t *testing.T) {
	req := newRequest(t)
	call, err := ApplyRequestOptions(req, time.Minute, WithTimeout(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	defer call.Cancel()

	if _, ok := req.Context.Deadline(); ok {
		t.Fatal("per-attempt timeout was attached to the parent context")
	}
	if call.attemptTimeout != 2*time.Hour {
		t.Fatalf("attempt timeout = %v, want 2h", call.attemptTimeout)
	}
}

func TestRequestTimeoutCanDisableClientDefault(t *testing.T) {
	req := newRequest(t)
	call, err := ApplyRequestOptions(req, time.Minute, WithTimeout(0))
	if err != nil {
		t.Fatal(err)
	}
	defer call.Cancel()

	if _, ok := req.Context.Deadline(); ok {
		t.Fatal("request context unexpectedly has a deadline")
	}
	if call.attemptTimeout != 0 {
		t.Fatalf("attempt timeout = %v, want 0", call.attemptTimeout)
	}
}

func TestUpstreamContextCanExpireBeforeRequestTimeout(t *testing.T) {
	parent, cancelParent := context.WithTimeout(context.Background(), time.Hour)
	defer cancelParent()
	req := newRequest(t)
	req.Context = parent
	call, err := ApplyRequestOptions(req, time.Minute, WithTimeout(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	defer call.Cancel()

	got, ok := req.Context.Deadline()
	want, _ := parent.Deadline()
	if !ok || !got.Equal(want) {
		t.Fatalf("deadline = %v, %v; want upstream deadline %v", got, ok, want)
	}
}

func TestWithDeadline(t *testing.T) {
	req := newRequest(t)
	want := time.Now().Add(time.Hour)
	cleanup := applyOptions(t, req, WithDeadline(want))
	defer cleanup()

	got, ok := req.Context.Deadline()
	if !ok || !got.Equal(want) {
		t.Fatalf("deadline = %v, %v; want %v, true", got, ok, want)
	}
}

func TestWithRequestModifierError(t *testing.T) {
	req := newRequest(t)
	wantErr := context.Canceled
	call, err := ApplyRequestOptions(
		req,
		0,
		WithTimeout(time.Hour),
		WithRequestModifier(func(*Request) error {
			return wantErr
		}),
	)
	defer call.Cancel()
	if err != wantErr {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if req.Context.Err() != nil {
		t.Fatalf("context error = %v, want nil", req.Context.Err())
	}
}

func TestWithMaxResponseSize(t *testing.T) {
	req := newRequest(t)
	if _, err := ApplyRequestOptions(req, 0, WithMaxResponseSize("8")); err != nil {
		t.Fatal(err)
	}
	if req.MaxResponseBytes != 8 {
		t.Fatalf("MaxResponseBytes = %d, want 8", req.MaxResponseBytes)
	}
}

func TestWithMaxResponseSizeRejectsBadUnit(t *testing.T) {
	req := newRequest(t)
	if _, err := ApplyRequestOptions(req, 0, WithMaxResponseSize("20x")); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseByteSize(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{in: "0", want: 0},
		{in: "", want: 0},
		{in: "4", want: 4},
		{in: "4b", want: 4},
		{in: "20m", want: 20 << 20},
		{in: "1g", want: 1 << 30},
		{in: "1G", want: 1 << 30},
		{in: "1.5k", want: 1536},
		{in: "2kb", want: 2048},
		{in: "20x", wantErr: true},
		{in: "-1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseByteSize(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseByteSize(%q) = %d", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("parseByteSize(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}
