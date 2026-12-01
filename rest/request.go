package rest

import (
	"context"
	"net/http"
	"net/url"
)

// Request describes an HTTP call without committing generated code to a
// particular HTTP client library. Body, Result, and ErrorResult are semantic
// values. The selected client encodes Body. Result receives a 2xx JSON body.
// ErrorResult receives every other status. A nil ErrorResult makes Result
// receive both. Empty and non-JSON bodies are not decoded. Do clears Result
// and ErrorResult on each attempt and decodes only the winning response. A
// positive MaxResponseBytes on a stream is enforced while its body is read.
type Request struct {
	Context          context.Context
	Method           string
	URL              string
	Query            url.Values
	Header           http.Header
	Cookies          []*http.Cookie
	Body             any
	Result           any
	ErrorResult      any
	Stream           bool
	MaxResponseBytes int64
}
