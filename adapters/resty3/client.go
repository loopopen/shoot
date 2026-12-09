// Package resty3 adapts resty.dev/v3 to the internal HTTP client SPI.
package resty3

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/loopopen/shoot/rest"
	"resty.dev/v3"
)

// Client executes semantic shoot requests through Resty v3's high-level request
// pipeline, including request and response middleware, authentication, retries,
// logging, tracing, hooks, and configured transport behavior.
type Client struct {
	client *resty.Client
}

var _ rest.Executor = (*Client)(nil)

// New constructs a Resty v3 adapter. The supplied client is used directly so its
// configured middleware and hooks remain active. A nil client uses resty.New.
// Close a client you created when the application shuts down.
func New(client *resty.Client) *Client {
	if client == nil {
		client = resty.New()
	}
	return &Client{client: client}
}

// RestyClient returns the wrapped Resty client.
func (c *Client) RestyClient() *resty.Client {
	if c == nil {
		return nil
	}
	return c.client
}

// Do implements the internal HTTP client SPI.
func (c *Client) Do(req *rest.Request) (*rest.Response, error) {
	if c == nil || c.client == nil {
		return nil, errors.New("shoot/resty3: client must not be nil")
	}
	if req == nil {
		return nil, errors.New("shoot/resty3: request must not be nil")
	}

	ctx := req.Context
	if ctx == nil {
		ctx = context.Background()
	}
	restyReq := c.client.R().
		SetContext(ctx).
		SetQueryParamsFromValues(req.Query).
		SetCookies(req.Cookies)
	setHeaders(restyReq, req.Header)
	if req.Body != nil {
		restyReq.SetBody(req.Body)
	}

	responseLimit := req.MaxResponseBytes
	if req.Stream {
		// Resty does not buffer this body. Its default auto-parse middleware
		// returns immediately; user response middleware still runs.
		restyReq.SetResponseDoNotParse(true)
	} else {
		// Buffer the body before response middleware. Resty v3 otherwise drops
		// the bytes after automatic unmarshalling, and Response.Bytes swallows
		// a size-limit error that occurs during that later read.
		restyReq.SetResponseBodyUnlimitedReads(true)
		if responseLimit > 0 {
			restyReq.SetResponseBodyLimit(responseLimit)
		}
	}

	resp, err := restyReq.Execute(req.Method, req.URL)
	if responseLimit > 0 && errors.Is(err, resty.ErrReadExceedsThresholdLimit) {
		err = &rest.ErrMaxResponseBytes{Limit: responseLimit}
	}
	if resp == nil {
		return nil, err
	}
	result := &rest.Response{RawResponse: resp.RawResponse}
	if req.Stream {
		// Use Resty's wrapped body so decompression and the per-attempt timeout
		// cancel stay attached. RawResponse.Body is the inner reader.
		if result.RawResponse != nil && resp.Body != nil {
			result.RawResponse.Body = resp.Body
		}
		if responseLimit > 0 && result.RawResponse != nil && result.RawResponse.Body != nil {
			result.RawResponse.Body = &limitedBody{
				ReadCloser: result.RawResponse.Body,
				reader:     http.MaxBytesReader(nil, result.RawResponse.Body, responseLimit),
				limit:      responseLimit,
			}
		}
		return result, err
	}
	result.Body = append([]byte(nil), resp.Bytes()...)
	if err != nil {
		return result, err
	}
	if decErr := rest.DecodeResponse(result, req.Result, req.ErrorResult); decErr != nil {
		return result, decErr
	}
	return result, nil
}

func setHeaders(req *resty.Request, headers http.Header) {
	for name, values := range headers {
		// SetHeaderMultiValues joins values with a comma. Repeated header
		// fields must stay as separate values.
		req.Header.Del(name)
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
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
		err = &rest.ErrMaxResponseBytes{Limit: b.limit}
	}
	return n, err
}
