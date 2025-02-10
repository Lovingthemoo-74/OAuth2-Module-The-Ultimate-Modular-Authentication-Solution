package errors

import (
	"errors"
	"fmt"
	"net/http"
)

// Common error types
var (
	ErrNotFound          = NewError(http.StatusNotFound, "resource not found")
	ErrUnauthorized      = NewError(http.StatusUnauthorized, "unauthorized")
	ErrForbidden         = NewError(http.StatusForbidden, "forbidden")
	ErrBadRequest        = NewError(http.StatusBadRequest, "bad request")
	ErrInternalServer    = NewError(http.StatusInternalServerError, "internal server error")
	ErrServiceUnavailable = NewError(http.StatusServiceUnavailable, "service unavailable")
	ErrConflict          = NewError(http.StatusConflict, "conflict")
	ErrValidation        = NewError(http.StatusUnprocessableEntity, "validation error")
	ErrRateLimit         = NewError(http.StatusTooManyRequests, "rate limit exceeded")
)

// Error represents an application error
type Error struct {
	Code       int                    `json:"code"`
	Message    string                 `json:"message"`
	Details    map[string]interface{} `json:"details,omitempty"`
	Err        error                  `json:"-"`
	StatusCode int                    `json:"-"`
}

// NewError creates a new Error
func NewError(statusCode int, message string) *Error {
	return &Error{
		Code:       statusCode,
		Message:    message,
		StatusCode: statusCode,
		Details:    make(map[string]interface{}),
	}
}

// Error implements the error interface
func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

// Unwrap implements the errors.Unwrap interface
func (e *Error) Unwrap() error {
	return e.Err
}

// WithError wraps an error
func (e *Error) WithError(err error) *Error {
	e.Err = err
	return e
}

// WithDetails adds details to the error
func (e *Error) WithDetails(details map[string]interface{}) *Error {
	e.Details = details
	return e
}

// WithDetail adds a single detail to the error
func (e *Error) WithDetail(key string, value interface{}) *Error {
	if e.Details == nil {
		e.Details = make(map[string]interface{})
	}
	e.Details[key] = value
	return e
}

// ValidationError represents a validation error
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// NewValidationError creates a validation error
func NewValidationError(field, message string) error {
	return ErrValidation.WithDetails(map[string]interface{}{
		"validationErrors": []ValidationError{{
			Field:   field,
			Message: message,
		}},
	})
}

// AddValidationError adds a validation error to an existing error
func AddValidationError(err error, field, message string) error {
	var appErr *Error
	if !errors.As(err, &appErr) {
		return NewValidationError(field, message)
	}

	validationErrors, ok := appErr.Details["validationErrors"].([]ValidationError)
	if !ok {
		validationErrors = make([]ValidationError, 0)
	}

	validationErrors = append(validationErrors, ValidationError{
		Field:   field,
		Message: message,
	})

	appErr.Details["validationErrors"] = validationErrors
	return appErr
}

// IsNotFound checks if an error is a not found error
func IsNotFound(err error) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.StatusCode == http.StatusNotFound
}

// IsUnauthorized checks if an error is an unauthorized error
func IsUnauthorized(err error) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.StatusCode == http.StatusUnauthorized
}

// IsForbidden checks if an error is a forbidden error
func IsForbidden(err error) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.StatusCode == http.StatusForbidden
}

// IsValidation checks if an error is a validation error
func IsValidation(err error) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.StatusCode == http.StatusUnprocessableEntity
}

// IsRateLimit checks if an error is a rate limit error
func IsRateLimit(err error) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.StatusCode == http.StatusTooManyRequests
}

// GetValidationErrors extracts validation errors from an error
func GetValidationErrors(err error) []ValidationError {
	var appErr *Error
	if !errors.As(err, &appErr) {
		return nil
	}

	validationErrors, ok := appErr.Details["validationErrors"].([]ValidationError)
	if !ok {
		return nil
	}

	return validationErrors
}

// GetStatusCode gets the HTTP status code for an error
func GetStatusCode(err error) int {
	var appErr *Error
	if !errors.As(err, &appErr) {
		return http.StatusInternalServerError
	}
	return appErr.StatusCode
}

// GetErrorResponse gets a standardized error response
func GetErrorResponse(err error) map[string]interface{} {
	var appErr *Error
	if !errors.As(err, &appErr) {
		return map[string]interface{}{
			"code":    http.StatusInternalServerError,
			"message": "internal server error",
		}
	}

	response := map[string]interface{}{
		"code":    appErr.Code,
		"message": appErr.Message,
	}

	if len(appErr.Details) > 0 {
		response["details"] = appErr.Details
	}

	return response
}