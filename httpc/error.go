package httpc

import "fmt"

// MaxResponseBytesError is returned when a response body exceeds its limit.
type MaxResponseBytesError struct {
	Limit int64
}

func (e *MaxResponseBytesError) Error() string {
	return fmt.Sprintf("response body exceeds %d bytes", e.Limit)
}
