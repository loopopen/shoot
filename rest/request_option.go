package rest

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/docker/go-units"
)

// RequestOption customizes a single outgoing HTTP request.
//
// A generated REST method may optionally accept ...RequestOption as its last
// parameter. Options are applied after configured and statically declared
// headers, so request-specific values take precedence.
type RequestOption func(*requestOptions) error

// retryOverrides records retry settings explicitly overridden for one call.
// Pointer fields distinguish an unset option from an explicit zero value.
type retryOverrides struct {
	retryCount         *int
	retryWait          *time.Duration
	retryMaxWait       *time.Duration
	allowNonIdempotent *bool
	disableDefaults    *bool
	retryStrategy      RetryDelayStrategy
	retryConditions    []RetryCondition
}

type requestOptions struct {
	request *Request
	timeout time.Duration
	retryOverrides
}

// call is the resolved per-request policy produced by Request.Apply.
// Per-attempt timeouts are applied by Do.
type call struct {
	attemptTimeout time.Duration
	retryOverrides
}

// AttemptTimeout is the per-attempt timeout recorded for this call.
// A non-positive duration means the client-level timeout is disabled.
func (c call) AttemptTimeout() time.Duration {
	return c.attemptTimeout
}

// WithHeader sets a header on a single outgoing HTTP request.
func WithHeader(name, value string) RequestOption {
	return func(options *requestOptions) error {
		options.request.Header.Set(name, value)
		return nil
	}
}

// WithHeaders sets headers on a single outgoing HTTP request. Header values
// replace existing values with the same name.
func WithHeaders(headers http.Header) RequestOption {
	return func(options *requestOptions) error {
		for name, values := range headers {
			options.request.Header.Del(name)
			for _, value := range values {
				options.request.Header.Add(name, value)
			}
		}
		return nil
	}
}

// WithBearerToken sets the Authorization header using Bearer authentication.
func WithBearerToken(token string) RequestOption {
	return WithHeader("Authorization", "Bearer "+token)
}

// WithBasicAuth sets the Authorization header using HTTP Basic authentication.
func WithBasicAuth(username, password string) RequestOption {
	return func(options *requestOptions) error {
		req := &http.Request{Header: options.request.Header}
		req.SetBasicAuth(username, password)
		return nil
	}
}

// WithAccept sets the Accept header.
func WithAccept(mediaType string) RequestOption {
	return WithHeader("Accept", mediaType)
}

// WithContentType sets the Content-Type header.
func WithContentType(mediaType string) RequestOption {
	return WithHeader("Content-Type", mediaType)
}

// WithUserAgent sets the User-Agent header.
func WithUserAgent(userAgent string) RequestOption {
	return WithHeader("User-Agent", userAgent)
}

// WithQueryParam sets one query parameter, replacing existing values for key.
func WithQueryParam(key, value string) RequestOption {
	return func(options *requestOptions) error {
		if options.request.Query == nil {
			options.request.Query = make(url.Values)
		}
		options.request.Query.Set(key, value)
		return nil
	}
}

// WithQueryParams sets query parameters, replacing existing values for each
// supplied key while preserving multiple supplied values.
func WithQueryParams(values url.Values) RequestOption {
	return func(options *requestOptions) error {
		if options.request.Query == nil {
			options.request.Query = make(url.Values)
		}
		for key, items := range values {
			options.request.Query.Del(key)
			for _, item := range items {
				options.request.Query.Add(key, item)
			}
		}
		return nil
	}
}

// WithCookie adds a cookie to a single outgoing HTTP request.
func WithCookie(cookie *http.Cookie) RequestOption {
	return WithCookies(cookie)
}

// WithCookies adds cookies to a single outgoing HTTP request.
func WithCookies(cookies ...*http.Cookie) RequestOption {
	return func(options *requestOptions) error {
		for _, cookie := range cookies {
			if cookie == nil {
				return fmt.Errorf("cookie must not be nil")
			}
		}
		options.request.Cookies = append(options.request.Cookies, cookies...)
		return nil
	}
}

// WithTimeout sets the per-attempt timeout for a single request. Each retry
// receives a fresh timeout derived from the parent context, so it cannot
// extend the caller's context. A non-positive duration disables the
// client-level per-attempt timeout for that request.
func WithTimeout(timeout time.Duration) RequestOption {
	return func(options *requestOptions) error {
		options.timeout = timeout
		return nil
	}
}

// WithRetryCount overrides the number of additional attempts for one request.
func WithRetryCount(count int) RequestOption {
	return func(options *requestOptions) error {
		options.retryCount = &count
		return nil
	}
}

// WithRetryWait overrides the backoff window for one request.
// wait is the base delay and max is the cap used by the default strategy.
func WithRetryWait(wait, max time.Duration) RequestOption {
	return func(options *requestOptions) error {
		options.retryWait = &wait
		options.retryMaxWait = &max
		return nil
	}
}

// WithAllowNonIdempotentRetry allows POST and PATCH to be retried for one request.
func WithAllowNonIdempotentRetry() RequestOption {
	return func(options *requestOptions) error {
		allow := true
		options.allowNonIdempotent = &allow
		return nil
	}
}

// WithoutDefaultRetryConditions disables the built-in status and network
// conditions for one request. Conditions added explicitly still run.
func WithoutDefaultRetryConditions() RequestOption {
	return func(options *requestOptions) error {
		disable := true
		options.disableDefaults = &disable
		return nil
	}
}

// WithRetryCondition adds a retry condition for one request. Request
// conditions run after the defaults and before client-level conditions.
// The first condition that returns true selects a retry.
func WithRetryCondition(condition RetryCondition) RequestOption {
	return func(options *requestOptions) error {
		if condition == nil {
			return fmt.Errorf("retry condition must not be nil")
		}
		options.retryConditions = append(options.retryConditions, condition)
		return nil
	}
}

// WithRetryStrategy overrides the delay strategy for one request.
// A Retry-After header on 429 and 503 is still honored first.
func WithRetryStrategy(strategy RetryDelayStrategy) RequestOption {
	return func(options *requestOptions) error {
		if strategy == nil {
			return fmt.Errorf("retry strategy must not be nil")
		}
		options.retryStrategy = strategy
		return nil
	}
}

// WithMaxResponseBytes sets the response body limit for one call. Zero or
// negative removes the limit, including a client-level default. For a stream,
// an explicit positive limit is enforced while the caller reads the body.
func WithMaxResponseBytes(n int64) RequestOption {
	return func(options *requestOptions) error {
		options.request.MaxResponseBytes = n
		return nil
	}
}

// WithMaxResponseSize sets the response body limit for one call using a size
// string such as "20m" or "1g". "0" or an empty string removes the limit.
func WithMaxResponseSize(size string) RequestOption {
	return func(options *requestOptions) error {
		n, err := ParseByteSize(size)
		if err != nil {
			return err
		}
		return WithMaxResponseBytes(n)(options)
	}
}

// WithRequestModifier applies a custom request mutation. Use it for request
// properties that do not have a dedicated option.
func WithRequestModifier(modifier func(*Request) error) RequestOption {
	return func(options *requestOptions) error {
		if modifier == nil {
			return fmt.Errorf("request modifier must not be nil")
		}
		return modifier(options.request)
	}
}

// ParseByteSize parses a byte size such as "20m" or "1g". Empty and "0"
// disable the response body limit.
func ParseByteSize(s string) (int64, error) {
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	return units.RAMInBytes(s)
}
