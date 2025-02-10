package common

import "github.com/company/oauth2-module/oauth2/errors"

// Common error definitions
var (
	// Validation errors
	ErrStringTooLong      = errors.NewValidationError("string", "string exceeds maximum length")
	ErrInvalidURL         = errors.NewValidationError("url", "invalid URL format")
	ErrRelativeURL        = errors.NewValidationError("url", "relative URLs are not allowed")
	ErrInvalidEmail       = errors.NewValidationError("email", "invalid email format")
	ErrInvalidUsername    = errors.NewValidationError("username", "invalid username format")
	ErrUnsupportedLanguage = errors.NewValidationError("language", "unsupported language")

	// Parameter errors
	ErrInvalidParameter  = errors.NewError(400, "invalid parameter")
	ErrMissingParameter  = errors.NewError(400, "missing required parameter")
	ErrInvalidPageSize   = errors.NewError(400, "invalid page size")
	ErrInvalidPageNumber = errors.NewError(400, "invalid page number")
	ErrInvalidTimeRange  = errors.NewError(400, "invalid time range")
	ErrInvalidDuration   = errors.NewError(400, "invalid duration format")

	// Resource errors
	ErrResourceNotFound    = errors.NewError(404, "resource not found")
	ErrResourceExists      = errors.NewError(409, "resource already exists")
	ErrResourceUnavailable = errors.NewError(503, "resource temporarily unavailable")
	ErrResourceLocked      = errors.NewError(423, "resource is locked")
	ErrResourceQuota      = errors.NewError(429, "resource quota exceeded")

	// Operation errors
	ErrOperationTimeout    = errors.NewError(504, "operation timed out")
	ErrOperationCancelled  = errors.NewError(499, "operation cancelled")
	ErrOperationForbidden  = errors.NewError(403, "operation forbidden")
	ErrOperationUnsupported = errors.NewError(405, "operation not supported")
	ErrOperationConflict   = errors.NewError(409, "operation conflict")
)

// ValidationResult represents the result of a validation operation
type ValidationResult struct {
	Valid   bool
	Errors  []error
}

// NewValidationResult creates a new validation result
func NewValidationResult() *ValidationResult {
	return &ValidationResult{
		Valid:  true,
		Errors: make([]error, 0),
	}
}

// AddError adds an error to the validation result
func (r *ValidationResult) AddError(err error) {
	r.Valid = false
	r.Errors = append(r.Errors, err)
}

// AddErrorf adds a formatted error to the validation result
func (r *ValidationResult) AddErrorf(format string, args ...interface{}) {
	r.AddError(errors.NewError(400, format, args...))
}

// AddValidationError adds a validation error for a specific field
func (r *ValidationResult) AddValidationError(field, message string) {
	r.AddError(errors.NewValidationError(field, message))
}

// GetErrors returns all validation errors
func (r *ValidationResult) GetErrors() []error {
	return r.Errors
}

// Error returns a combined error message
func (r *ValidationResult) Error() string {
	if len(r.Errors) == 0 {
		return ""
	}
	return r.Errors[0].Error()
}

// HasErrors checks if there are any validation errors
func (r *ValidationResult) HasErrors() bool {
	return !r.Valid
}

// Validate runs a validation function and adds any errors
func (r *ValidationResult) Validate(fn func() error) {
	if err := fn(); err != nil {
		r.AddError(err)
	}
}

// ValidateField validates a field with a validation function
func (r *ValidationResult) ValidateField(field string, fn func() error) {
	if err := fn(); err != nil {
		r.AddValidationError(field, err.Error())
	}
}

// MergeResults merges multiple validation results
func MergeResults(results ...*ValidationResult) *ValidationResult {
	merged := NewValidationResult()
	for _, result := range results {
		if result.HasErrors() {
			merged.Valid = false
			merged.Errors = append(merged.Errors, result.Errors...)
		}
	}
	return merged
}

// ValidateStruct validates a struct using a validation function
func ValidateStruct(validate func() *ValidationResult) error {
	result := validate()
	if result.HasErrors() {
		return errors.NewError(400, "validation failed").
			WithDetails(map[string]interface{}{
				"validationErrors": result.Errors,
			})
	}
	return nil
}