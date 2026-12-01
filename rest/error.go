package rest

import "fmt"

// MaxResponseBytesError reports that a response body exceeds its limit. For a
// streaming response, it is returned by Body.Read rather than by the request.
type MaxResponseBytesError struct {
	Limit int64
}

func (e *MaxResponseBytesError) Error() string {
	return fmt.Sprintf("response body exceeds %d bytes", e.Limit)
}
