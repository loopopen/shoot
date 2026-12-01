// Package resty2 adapts github.com/go-resty/resty/v2 to the internal HTTP client SPI.
package resty2

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"

	goResty "github.com/go-resty/resty/v2"
	"github.com/loopopen/shoot/httpc"
)

// Client executes semantic shoot requests through Resty's high-level request
// pipeline, including Resty request middleware, authentication, logging,
// tracing, hooks, and configured transport behavior.
type Client struct {
	client *goResty.Client
}

var _ httpc.ClientIface = (*Client)(nil)

// New constructs a Resty adapter. The supplied client is used directly so its
// configured middleware and hooks remain active.
func New(client *goResty.Client) *Client {
	if client == nil {
		client = goResty.New()
	}
	return &Client{client: client}
}

// RestyClient returns the wrapped Resty client.
func (c *Client) RestyClient() *goResty.Client {
	if c == nil {
		return nil
	}
	return c.client
}

// Do implements the internal HTTP client SPI.
func (c *Client) Do(req *httpc.Request) (*httpc.Response, error) {
	if c == nil || c.client == nil {
		return nil, errors.New("shoot/resty2: client must not be nil")
	}
	if req == nil {
		return nil, errors.New("shoot/resty2: request must not be nil")
	}

	ctx := req.Context
	if ctx == nil {
		ctx = context.Background()
	}
	restyReq := c.client.R().
		SetContext(ctx).
		SetHeaderMultiValues(req.Header).
		SetQueryParamsFromValues(req.Query).
		SetCookies(req.Cookies)
	if req.Body != nil {
		restyReq.SetBody(req.Body)
	}
	if req.Stream {
		restyReq.SetDoNotParseResponse(true)
	} else {
		if req.MaxResponseBytes > 0 {
			limit := req.MaxResponseBytes
			if limit > math.MaxInt {
				limit = math.MaxInt
			}
			restyReq.SetResponseBodyLimit(int(limit))
		}
	}

	resp, err := restyReq.Execute(req.Method, req.URL)
	if resp == nil {
		return nil, err
	}
	result := &httpc.Response{RawResponse: resp.RawResponse}
	if req.Stream {
		if req.MaxResponseBytes > 0 && result.RawResponse != nil && result.RawResponse.Body != nil {
			result.RawResponse.Body = &limitedBody{
				ReadCloser: result.RawResponse.Body,
				reader:     http.MaxBytesReader(nil, result.RawResponse.Body, req.MaxResponseBytes),
				limit:      req.MaxResponseBytes,
			}
		}
		return result, err
	}
	result.Body = append([]byte(nil), resp.Body()...)
	if err != nil {
		return result, err
	}
	if decErr := httpc.DecodeResponse(result, req.Result, req.ErrorResult); decErr != nil {
		return result, decErr
	}
	return result, nil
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
