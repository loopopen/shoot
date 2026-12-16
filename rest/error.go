package rest

import "fmt"

// ErrMaxResponseBytes reports that a response body exceeds its limit. For a
// streaming response, it is returned by Body.Read rather than by the request.
type ErrMaxResponseBytes struct {
	Limit int64
}

func (e *ErrMaxResponseBytes) Error() string {
	return fmt.Sprintf("response body exceeds %d bytes", e.Limit)
}

// Deprecated: Use [ErrMaxResponseBytes].
type MaxResponseBytesError = ErrMaxResponseBytes
