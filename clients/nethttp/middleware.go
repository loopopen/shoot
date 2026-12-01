package nethttp

import (
	"log"
	"net/http"
	"time"
)

// Middleware wraps a net/http transport.
type Middleware func(next http.RoundTripper) http.RoundTripper

// RoundTripper adapts a function to http.RoundTripper.
type RoundTripper func(req *http.Request) (*http.Response, error)

// RoundTrip implements http.RoundTripper.
func (f RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func loggingMiddleware(next http.RoundTripper) http.RoundTripper {
	return RoundTripper(func(req *http.Request) (*http.Response, error) {
		start := time.Now()
		resp, err := next.RoundTrip(req)
		if err != nil {
			log.Printf("[HTTP] %s %s failed: %v (%d ms)", req.Method, req.URL.String(), err, time.Since(start).Milliseconds())
			return nil, err
		}
		log.Printf("[HTTP] %s %s -> %d (%d ms)", req.Method, req.URL.String(), resp.StatusCode, time.Since(start).Milliseconds())
		return resp, nil
	})
}
