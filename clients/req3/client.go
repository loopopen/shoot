// Package req3 adapts github.com/imroc/req/v3 to the internal HTTP client SPI.
package req3

import (
	"context"
	"errors"
	"io"
	"net/http"

	imrocreq "github.com/imroc/req/v3"
	"github.com/loopopen/shoot/httpc"
)

// Client executes semantic shoot requests through Req's high-level request
// pipeline, including Req middleware, authentication, retries, debugging,
// tracing, automatic encoding and decoding, and configured transport behavior.
type Client struct {
	client   *imrocreq.Client
	limitKey *responseLimitKey
}

var _ httpc.ClientIface = (*Client)(nil)

type responseLimitKey struct{ marker byte }

// New constructs a Req adapter. The supplied client is used directly so its
// configured middleware and transport behavior remain active.
func New(client *imrocreq.Client) *Client {
	if client == nil {
		client = imrocreq.C()
	}
	adapter := &Client{
		client:   client,
		limitKey: new(responseLimitKey),
	}
	adapter.installResponseLimit()
	return adapter
}

// ReqClient returns the wrapped Req client.
func (c *Client) ReqClient() *imrocreq.Client {
	if c == nil {
		return nil
	}
	return c.client
}

// Do implements the internal HTTP client SPI.
func (c *Client) Do(req *httpc.Request) (*httpc.Response, error) {
	if c == nil || c.client == nil {
		return nil, errors.New("shoot/req3: client must not be nil")
	}
	if req == nil {
		return nil, errors.New("shoot/req3: request must not be nil")
	}

	ctx := req.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if req.MaxResponseBytes > 0 {
		ctx = context.WithValue(ctx, c.limitKey, req.MaxResponseBytes)
	}

	reqRequest := c.client.R().
		SetContext(ctx).
		SetQueryParamsFromValues(req.Query).
		SetCookies(req.Cookies...)
	setHeaders(reqRequest, req.Header)
	if req.Body != nil {
		reqRequest.SetBody(req.Body)
	}
	if req.Stream {
		reqRequest.DisableAutoReadResponse()
	}

	resp, err := reqRequest.Send(req.Method, req.URL)
	if resp == nil || resp.Response == nil {
		return nil, err
	}
	result := &httpc.Response{RawResponse: resp.Response}
	if !req.Stream {
		result.Body = append([]byte(nil), resp.Bytes()...)
	}
	if err != nil || req.Stream {
		return result, err
	}
	if decErr := httpc.DecodeResponse(result, req.Result, req.ErrorResult); decErr != nil {
		return result, decErr
	}
	return result, nil
}

func setHeaders(req *imrocreq.Request, headers http.Header) {
	for name, values := range headers {
		for i, value := range values {
			if i == 0 {
				req.SetHeader(name, value)
				continue
			}
			req.Headers.Add(name, value)
		}
	}
}

func (c *Client) installResponseLimit() {
	if c.client.GetTransport() == nil {
		return
	}
	key := c.limitKey
	c.client.GetTransport().WrapRoundTripFunc(func(next http.RoundTripper) imrocreq.HttpRoundTripFunc {
		return func(req *http.Request) (*http.Response, error) {
			resp, err := next.RoundTrip(req)
			if err != nil || resp == nil || resp.Body == nil {
				return resp, err
			}
			limit, _ := req.Context().Value(key).(int64)
			if limit <= 0 {
				return resp, nil
			}
			resp.Body = &limitedBody{
				ReadCloser: resp.Body,
				reader:     http.MaxBytesReader(nil, resp.Body, limit),
				limit:      limit,
			}
			return resp, nil
		}
	})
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
		err = &httpc.MaxResponseBytesError{Limit: b.limit}
	}
	return n, err
}
