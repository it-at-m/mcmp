package snow

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// APIError represents an unsuccessful HTTP response from the ServiceNow API.
// It allows callers to evaluate the HTTP status code and the message returned
// by ServiceNow via errors.As, without having to parse the error string.
type APIError struct {
	StatusCode int    // HTTP status code returned by ServiceNow
	Message    string // message returned by ServiceNow (JSON field "message" or "error")
	Body       string // raw response body
	Err        error  // optional wrapped error
}

// Error returns the ServiceNow message for client errors (4xx) only, so that
// e.g. a HTTP 400 with body {"message":"... not a valid choice!"} results in
// exactly that message instead of a decorated string.
func (e *APIError) Error() string {
	if e.StatusCode >= 400 && e.StatusCode < 500 && e.Message != "" {
		return e.Message
	}
	if e.Message != "" {
		return fmt.Sprintf("HTTP status code: %d, message: %s", e.StatusCode, e.Message)
	}
	if e.Body != "" {
		return fmt.Sprintf("HTTP status code: %d, body: %s", e.StatusCode, e.Body)
	}
	return fmt.Sprintf("HTTP status code: %d", e.StatusCode)
}

// Unwrap returns the optional wrapped error.
func (e *APIError) Unwrap() error { return e.Err }

// IsBadRequest reports whether the error was caused by a HTTP 400 response.
func (e *APIError) IsBadRequest() bool { return e.StatusCode == http.StatusBadRequest }

// IsClientError reports whether the error was caused by a HTTP 4xx response.
// Such errors are usually permanent (invalid input) and should not be retried.
func (e *APIError) IsClientError() bool {
	return e.StatusCode >= 400 && e.StatusCode < 500
}

// newAPIError builds an *APIError from a HTTP status code and the raw response body.
// If the body contains a JSON object with "message" (or "error"), this value is used
// as the human readable error message.
func newAPIError(statusCode int, body string) *APIError {
	apiErr := &APIError{
		StatusCode: statusCode,
		Body:       body,
	}

	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return apiErr
	}

	var payload struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err == nil {
		if payload.Message != "" {
			apiErr.Message = payload.Message
		} else if payload.Error != "" {
			apiErr.Message = payload.Error
		}
	}

	return apiErr
}
