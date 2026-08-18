package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// Error codes used across the API envelope.
const (
	CodeValidation     = "VALIDATION_ERROR"
	CodeUnauthorized   = "UNAUTHORIZED"
	CodeForbidden      = "FORBIDDEN"
	CodeNotFound       = "NOT_FOUND"
	CodeStatusConflict = "INVALID_STATUS_TRANSITION"
	CodeInternal       = "INTERNAL"
	CodeDBUnavailable  = "DB_UNAVAILABLE"
)

// APIError is a typed error carrying an HTTP status, a machine code and details.
type APIError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *APIError) Error() string {
	if e.Details != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Details)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func New(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

func Validation(msg string, details any) *APIError {
	return &APIError{Status: http.StatusBadRequest, Code: CodeValidation, Message: msg, Details: details}
}

func Unauthorized() *APIError {
	return New(http.StatusUnauthorized, CodeUnauthorized, "身份缺失")
}

func Forbidden() *APIError {
	return New(http.StatusForbidden, CodeForbidden, "权限不足")
}

func NotFound(msg string) *APIError {
	return New(http.StatusNotFound, CodeNotFound, msg)
}

func Conflict(msg string) *APIError {
	return New(http.StatusConflict, CodeStatusConflict, msg)
}

func Internal(msg string) *APIError {
	return New(http.StatusInternalServerError, CodeInternal, msg)
}

func DBUnavailable(msg string) *APIError {
	return New(http.StatusServiceUnavailable, CodeDBUnavailable, msg)
}

// As extracts an APIError from an error chain.
func As(err error) (*APIError, bool) {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}
