// Package nethttp adapts net/http to the internal HTTP client SPI.
package nethttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/loopopen/shoot/httpc"
)

// Option configures a standard-library client adapter.
type Option func(*options)

type options struct {
	middlewares []Middleware
	logging     bool
}

// WithMiddleware adds a RoundTripper middleware around the client's existing
// transport. Middlewares run in the order supplied.
func WithMiddleware(m Middleware) Option {
	return func(o *options) {
		if m != nil {
			o.middlewares = append(o.middlewares, m)
		}
	}
}

// WithLogging enables shoot's standard transport logging middleware.
func WithLogging() Option {
	return func(o *options) { o.logging = true }
}

// Client executes semantic shoot requests with net/http.
type Client struct {
	client *http.Client
}

var _ httpc.ClientIface = (*Client)(nil)

// New constructs an adapter. The supplied http.Client is shallow-copied before
// its transport is wrapped, so the caller's client is not mutated.
func New(client *http.Client, opts ...Option) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	clone := *client
	transport := clone.Transport
	if transport == nil {
		if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = defaultTransport.Clone()
		} else {
			transport = http.DefaultTransport
		}
	}
	config := new(options)
	for _, opt := range opts {
		if opt != nil {
			opt(config)
		}
	}
	for i := len(config.middlewares) - 1; i >= 0; i-- {
		transport = config.middlewares[i](transport)
	}
	if config.logging {
		transport = loggingMiddleware(transport)
	}
	clone.Transport = transport
	return &Client{client: &clone}
}

// HTTPClient exposes the adapter's underlying cloned client.
func (c *Client) HTTPClient() *http.Client {
	if c == nil {
		return nil
	}
	return c.client
}

// Do implements the internal HTTP client SPI.
func (c *Client) Do(req *httpc.Request) (*httpc.Response, error) {
	if c == nil || c.client == nil {
		return nil, errors.New("shoot/nethttp: client must not be nil")
	}
	if req == nil {
		return nil, errors.New("shoot/nethttp: request must not be nil")
	}

	body, err := encodeBody(req.Body)
	if err != nil {
		return nil, err
	}
	ctx := req.Context
	if ctx == nil {
		ctx = context.Background()
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return nil, err
	}
	httpReq.Header = req.Header.Clone()
	query := httpReq.URL.Query()
	for key, values := range req.Query {
		query.Del(key)
		for _, value := range values {
			query.Add(key, value)
		}
	}
	httpReq.URL.RawQuery = query.Encode()
	for _, cookie := range req.Cookies {
		httpReq.AddCookie(cookie)
	}

	raw, err := c.client.Do(httpReq)
	if raw == nil {
		return nil, err
	}
	response := &httpc.Response{RawResponse: raw}
	if err != nil {
		return response, err
	}
	if req.Stream {
		return response, nil
	}

	response.Body, err = readBody(raw, req.MaxResponseBytes)
	closeErr := raw.Body.Close()
	if err != nil {
		return response, err
	}
	if closeErr != nil {
		return response, closeErr
	}
	// Result describes a successful JSON response. Error responses and successful
	// non-JSON responses must remain undecoded so callers can inspect their raw
	// body, status, and headers.
	if req.Result != nil && len(response.Body) > 0 &&
		raw.StatusCode >= http.StatusOK && raw.StatusCode < http.StatusMultipleChoices &&
		isJSONContentType(raw.Header.Get("Content-Type")) {
		if err := json.Unmarshal(response.Body, req.Result); err != nil {
			return response, fmt.Errorf("shoot/nethttp: decode response body: %w", err)
		}
	}
	return response, nil
}

func isJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	mediaType = strings.ToLower(mediaType)
	return mediaType == "application/json" || mediaType == "text/json" || strings.HasSuffix(mediaType, "+json")
}

func encodeBody(body any) (io.Reader, error) {
	switch value := body.(type) {
	case nil:
		return nil, nil
	case io.Reader:
		return value, nil
	case []byte:
		return bytes.NewReader(value), nil
	case string:
		return strings.NewReader(value), nil
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("shoot/nethttp: encode request body: %w", err)
		}
		return bytes.NewReader(encoded), nil
	}
}

func readBody(resp *http.Response, limit int64) ([]byte, error) {
	if resp.Body == nil {
		return nil, nil
	}
	if limit <= 0 {
		return io.ReadAll(resp.Body)
	}
	if resp.ContentLength > limit {
		return nil, &httpc.MaxResponseBytesError{Limit: limit}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return body, err
	}
	if int64(len(body)) > limit {
		return body[:limit], &httpc.MaxResponseBytesError{Limit: limit}
	}
	return body, nil
}
