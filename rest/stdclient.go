package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

var _ Executor = (*StdClient)(nil)

// StdClient executes REST requests with the standard library's net/http
// client. It is the implementation used by New when no Executor is configured.
type StdClient struct {
	client *http.Client
}

// NewStdClient constructs the standard-library REST client. A nil client uses
// http.DefaultClient. A non-nil client is used directly so its transport,
// redirect policy, cookie jar, and timeout remain active.
func NewStdClient(client *http.Client) *StdClient {
	if client == nil {
		client = http.DefaultClient
	}
	return &StdClient{client: client}
}

// Do implements the internal HTTP client SPI.
func (c *StdClient) Do(req *Request) (*Response, error) {
	if c == nil || c.client == nil {
		return nil, errors.New("shoot/rest: default client must not be nil")
	}
	if req == nil {
		return nil, errors.New("shoot/rest: request must not be nil")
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
	response := &Response{RawResponse: raw}
	if err != nil {
		return response, err
	}
	if req.Stream {
		if req.MaxResponseBytes > 0 && raw.Body != nil {
			raw.Body = &limitedBody{
				ReadCloser: raw.Body,
				reader:     http.MaxBytesReader(nil, raw.Body, req.MaxResponseBytes),
				limit:      req.MaxResponseBytes,
			}
		}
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
	if err := DecodeResponse(response, req.Result, req.ErrorResult); err != nil {
		return response, err
	}
	return response, nil
}

type limitedBody struct {
	io.ReadCloser
	reader io.Reader
	limit  int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		err = &MaxResponseBytesError{Limit: b.limit}
	}
	return n, err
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
			return nil, fmt.Errorf("shoot/rest: encode request body: %w", err)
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
		return nil, &MaxResponseBytesError{Limit: limit}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return body, err
	}
	if int64(len(body)) > limit {
		return body[:limit], &MaxResponseBytesError{Limit: limit}
	}
	return body, nil
}
