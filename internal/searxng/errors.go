package searxng

import (
	"errors"
	"fmt"
	"net/http"
	"unicode/utf8"
)

var (
	errBadRequest           = errors.New("bad request: the query parameters may be invalid")
	errUnauthorized         = errors.New("unauthorized: authentication is required")
	errForbidden            = errors.New("forbidden: access denied")
	errNotFound             = errors.New("not found: the search endpoint could not be found")
	errRateLimited          = errors.New("rate limited: too many requests, please wait before making more searches")
	errInternalServerError  = errors.New("internal server error: the search engine encountered an internal error")
	errBadGateway           = errors.New("bad gateway: received an invalid response from an upstream server")
	errServiceUnavailable   = errors.New("service unavailable: the search engine is temporarily unavailable")
	errGatewayTimeout       = errors.New("gateway timeout: timed out waiting for an upstream server")
	errSearchMethodRejected = errors.New(
		"search method rejected: SearXNG rejected the search request; " +
			"check reverse proxy method handling or set SEARXNG_ALLOW_GET_FALLBACK=1 to opt in to GET fallback",
	)
	errUnexpectedStatus = errors.New("unexpected status code received")
)

// ValidationError represents a user-provided parameter validation failure.
type ValidationError struct {
	Field   string // Field is the name of the invalid field
	Message string // Message describes the validation failure
}

var _ error = (*ValidationError)(nil)

// NewValidationError creates a new ValidationError.
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

// Error implements the error interface for ValidationError.
func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation error on %q: %s", e.Field, e.Message)
}

// Is implements the errors.Is interface for ValidationError.
func (e *ValidationError) Is(target error) bool {
	ve, ok := target.(*ValidationError)
	if !ok {
		return false
	}

	return e.Field == ve.Field && e.Message == ve.Message
}

// truncateBody returns a truncated preview of body for error messages.
// The result is guaranteed to end on a valid UTF-8 rune boundary.
func truncateBody(body []byte, maxLen int) string {
	if len(body) == 0 || maxLen <= 0 {
		return ""
	}

	truncated := truncateBytesToValidUTF8(body, maxLen)

	return string(truncated)
}

// buildErrorPreview returns a preview of body suitable for storage in
// SearXNGError.ResponseBody. The size and UTF-8 safety contract are
// defined by MaxErrorDisplayBytes; see its doc comment for details.
func buildErrorPreview(body []byte) string {
	return truncateBody(body, MaxErrorDisplayBytes)
}

// truncateBytesToValidUTF8 returns data truncated to at most maxBytes bytes,
// walking back to a valid UTF-8 rune boundary to avoid splitting multi-byte sequences.
func truncateBytesToValidUTF8(data []byte, maxBytes int) []byte {
	if maxBytes <= 0 {
		return data[:0]
	}

	if len(data) <= maxBytes {
		return data
	}

	data = data[:maxBytes]

	// Walk back to a valid UTF-8 rune boundary.
	// Only strip truly invalid trailing bytes (size == 1), not valid runes like
	// U+FFFD which also decode as RuneError but with size == 3.
	for len(data) > 0 {
		rn, size := utf8.DecodeLastRune(data)
		if rn == utf8.RuneError && size == 1 {
			data = data[:len(data)-1]

			continue
		}

		break
	}

	return data
}

// truncateStringToValidUTF8 returns text truncated to at most maxBytes bytes
// without allocating, walking back to a valid UTF-8 rune boundary to avoid
// splitting multi-byte sequences.
func truncateStringToValidUTF8(text string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}

	if len(text) <= maxBytes {
		return text
	}

	text = text[:maxBytes]

	// Walk back to a valid UTF-8 rune boundary.
	for len(text) > 0 {
		rn, size := utf8.DecodeLastRuneInString(text)
		if rn == utf8.RuneError && size == 1 {
			text = text[:len(text)-1]

			continue
		}

		break
	}

	return text
}

// SearXNGError represents an error that occurred during communication with
// the SearXNG service.
type SearXNGError struct {
	StatusCode      int    // HTTP status code if available
	RespContentType string // Content-Type header from response
	ResponseBody    string // Truncated response body for debugging
	UnderlyingErr   error  // The original error that caused this
}

var _ error = (*SearXNGError)(nil)

// NewSearXNGError creates a new SearXNGError.
// The body string is truncated to at most MaxErrorDisplayBytes bytes,
// walking back to a valid UTF-8 rune boundary so multi-byte sequences
// are never split. See MaxErrorDisplayBytes doc comment for details.
func NewSearXNGError(statusCode int, contentType, body string, err error) *SearXNGError {
	return &SearXNGError{
		StatusCode:      statusCode,
		RespContentType: contentType,
		ResponseBody:    truncateStringToValidUTF8(body, MaxErrorDisplayBytes),
		UnderlyingErr:   err,
	}
}

// Error implements the error interface for SearXNGError.
func (e *SearXNGError) Error() string {
	if e.UnderlyingErr != nil {
		if e.RespContentType != "" {
			return fmt.Sprintf(
				"searxng error (status %d) - content-type %s: %v",
				e.StatusCode, e.RespContentType, e.UnderlyingErr,
			)
		}

		return fmt.Sprintf("searxng error (status %d): %v", e.StatusCode, e.UnderlyingErr)
	}

	return fmt.Sprintf("searxng error: status %d, content-type: %s", e.StatusCode, e.RespContentType)
}

// Unwrap returns the underlying error for errors.Is/ errors.As support.
func (e *SearXNGError) Unwrap() error {
	return e.UnderlyingErr
}

// HTTPStatusError creates a SearXNGError from an HTTP status code.
func HTTPStatusError(statusCode int, contentType string, body []byte) error {
	var err error

	switch statusCode {
	case http.StatusBadRequest:
		err = errBadRequest
	case http.StatusUnauthorized:
		err = errUnauthorized
	case http.StatusForbidden:
		err = errForbidden
	case http.StatusNotFound:
		err = errNotFound
	case http.StatusTooManyRequests:
		err = errRateLimited
	case http.StatusInternalServerError:
		err = errInternalServerError
	case http.StatusBadGateway:
		err = errBadGateway
	case http.StatusServiceUnavailable:
		err = errServiceUnavailable
	case http.StatusGatewayTimeout:
		err = errGatewayTimeout
	case http.StatusMethodNotAllowed, http.StatusNotImplemented:
		err = errSearchMethodRejected
	default:
		err = errUnexpectedStatus
	}

	return &SearXNGError{
		StatusCode:      statusCode,
		RespContentType: contentType,
		ResponseBody:    buildErrorPreview(body),
		UnderlyingErr:   err,
	}
}

// HTMLResponseError is a specialized error returned when SearXNG returns HTML instead of JSON.
type HTMLResponseError struct {
	Body          string // Truncated HTML body
	UnderlyingErr error  // The underlying network error if any
}

var _ error = (*HTMLResponseError)(nil)

// Error implements the error interface for HTMLResponseError.
func (e *HTMLResponseError) Error() string {
	return "searxng returned html instead of json - json output may not be enabled on the server"
}

// Unwrap returns the underlying error for errors.Is/errors.As support.
func (e *HTMLResponseError) Unwrap() error {
	return e.UnderlyingErr
}
