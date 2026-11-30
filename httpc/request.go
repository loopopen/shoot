package httpc

import (
	"context"
	"net/http"
	"net/url"
)

// Request describes an HTTP call without committing generated code to a
// particular HTTP client library. Body and Result are semantic values: the
// selected client implementation is responsible for encoding and decoding them.
type Request struct {
	Context          context.Context
	Method           string
	URL              string
	Query            url.Values
	Header           http.Header
	Cookies          []*http.Cookie
	Body             any
	Result           any
	Stream           bool
	MaxResponseBytes int64
}
