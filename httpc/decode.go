package httpc

import (
	"encoding/json"
	"fmt"
	"mime"
	"strings"
)

// JSONContentType reports whether a Content-Type header names a JSON body.
// Parameters such as charset are ignored. An empty or unparsable value is not
// JSON, and the body itself is not inspected.
func JSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	mediaType = strings.ToLower(mediaType)
	return mediaType == "application/json" || mediaType == "text/json" || strings.HasSuffix(mediaType, "+json")
}

// DecodeResponse unmarshals a JSON body into result or errorResult.
// A 2xx body is written to result. Any other status is written to errorResult,
// or to result when errorResult is nil. Empty and non-JSON bodies are left
// untouched. Invalid JSON returns an error and leaves the response body in place.
func DecodeResponse(resp *Response, result, errorResult any) error {
	if resp == nil || len(resp.Body) == 0 || !JSONContentType(resp.Header().Get("Content-Type")) {
		return nil
	}
	target := result
	if !resp.IsSuccess() && errorResult != nil {
		target = errorResult
	}
	if target == nil {
		return nil
	}
	if err := json.Unmarshal(resp.Body, target); err != nil {
		return fmt.Errorf("shoot: decode response body: %w", err)
	}
	return nil
}
