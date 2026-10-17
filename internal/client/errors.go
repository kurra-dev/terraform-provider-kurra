package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// FieldError names one field at fault in a validation_error response,
// mirrors kurra's internal/api.FieldError.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// APIError is a Go error for a non-2xx response from kurra's admin API,
// carrying the stable code/message/details envelope contributing/api.md
// §4 documents: {"error":{"code":...,"message":...,"details":[...]}}.
//
// This is parsed by hand from the raw response body rather than through
// the generated client's per-status JSON404/JSON500/... fields: the
// vendored OpenAPI spec (openapi/swagger.yaml) documents error responses
// as a bare ApiError object (matching kurra's Go-level api.APIError
// struct), but kurra's actual handlers (WriteError, internal/api/errors.go)
// wrap it in an "error" key before writing it, so the spec doesn't match
// the real wire format. That's a documentation bug in the kurra monorepo
// itself (every @Failure annotation there needs an object{error=ApiError}
// wrapper to match reality), not something to route around per-call here.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Details    []FieldError
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("kurra API error (%d %s): %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("kurra API error: unexpected response (status %d)", e.StatusCode)
}

type errorEnvelope struct {
	Error struct {
		Code    string       `json:"code"`
		Message string       `json:"message"`
		Details []FieldError `json:"details"`
	} `json:"error"`
}

// parseError builds an *APIError from a non-2xx response's raw body. If
// the body doesn't match kurra's error envelope (an upstream proxy error
// page, for instance), the resulting APIError still carries the status
// code with an empty Code, so callers can still report something useful.
func parseError(statusCode int, body []byte) *APIError {
	var env errorEnvelope
	if err := json.Unmarshal(body, &env); err != nil || env.Error.Code == "" {
		return &APIError{StatusCode: statusCode, Message: string(body)}
	}
	return &APIError{
		StatusCode: statusCode,
		Code:       env.Error.Code,
		Message:    env.Error.Message,
		Details:    env.Error.Details,
	}
}

// IsNotFound reports whether err is a kurra 404 not_found response.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}
