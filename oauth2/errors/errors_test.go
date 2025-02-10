package errors

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestError(t *testing.T) {
	t.Run("NewError", func(t *testing.T) {
		err := NewError(http.StatusBadRequest, "test error")
		require.NotNil(t, err)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.Equal(t, "test error", err.Message)
		assert.NotNil(t, err.Details)
	})

	t.Run("WithError", func(t *testing.T) {
		originalErr := fmt.Errorf("original error")
		err := NewError(http.StatusBadRequest, "test error").WithError(originalErr)
		
		assert.Equal(t, "test error: original error", err.Error())
		assert.Equal(t, originalErr, err.Unwrap())
	})

	t.Run("WithDetails", func(t *testing.T) {
		details := map[string]interface{}{
			"key1": "value1",
			"key2": 123,
		}
		err := NewError(http.StatusBadRequest, "test error").WithDetails(details)
		
		assert.Equal(t, details, err.Details)
	})

	t.Run("WithDetail", func(t *testing.T) {
		err := NewError(http.StatusBadRequest, "test error").
			WithDetail("key1", "value1").
			WithDetail("key2", 123)
		
		assert.Equal(t, "value1", err.Details["key1"])
		assert.Equal(t, 123, err.Details["key2"])
	})
}

func TestValidationError(t *testing.T) {
	t.Run("NewValidationError", func(t *testing.T) {
		err := NewValidationError("email", "invalid email format")
		require.Error(t, err)

		var appErr *Error
		require.True(t, IsValidation(err))
		require.True(t, Error.As(err, &appErr))

		validationErrors := GetValidationErrors(err)
		require.Len(t, validationErrors, 1)
		assert.Equal(t, "email", validationErrors[0].Field)
		assert.Equal(t, "invalid email format", validationErrors[0].Message)
	})

	t.Run("AddValidationError", func(t *testing.T) {
		err := NewValidationError("email", "invalid email format")
		err = AddValidationError(err, "password", "too short")

		validationErrors := GetValidationErrors(err)
		require.Len(t, validationErrors, 2)
		assert.Equal(t, "email", validationErrors[0].Field)
		assert.Equal(t, "password", validationErrors[1].Field)
	})

	t.Run("AddValidationError to non-validation error", func(t *testing.T) {
		err := fmt.Errorf("some error")
		err = AddValidationError(err, "field", "message")

		validationErrors := GetValidationErrors(err)
		require.Len(t, validationErrors, 1)
		assert.Equal(t, "field", validationErrors[0].Field)
	})
}

func TestErrorChecks(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		checker  func(error) bool
		expected bool
	}{
		{
			name:     "IsNotFound with NotFound error",
			err:      ErrNotFound,
			checker:  IsNotFound,
			expected: true,
		},
		{
			name:     "IsNotFound with other error",
			err:      ErrBadRequest,
			checker:  IsNotFound,
			expected: false,
		},
		{
			name:     "IsUnauthorized with Unauthorized error",
			err:      ErrUnauthorized,
			checker:  IsUnauthorized,
			expected: true,
		},
		{
			name:     "IsUnauthorized with other error",
			err:      ErrBadRequest,
			checker:  IsUnauthorized,
			expected: false,
		},
		{
			name:     "IsForbidden with Forbidden error",
			err:      ErrForbidden,
			checker:  IsForbidden,
			expected: true,
		},
		{
			name:     "IsForbidden with other error",
			err:      ErrBadRequest,
			checker:  IsForbidden,
			expected: false,
		},
		{
			name:     "IsValidation with Validation error",
			err:      ErrValidation,
			checker:  IsValidation,
			expected: true,
		},
		{
			name:     "IsValidation with other error",
			err:      ErrBadRequest,
			checker:  IsValidation,
			expected: false,
		},
		{
			name:     "IsRateLimit with RateLimit error",
			err:      ErrRateLimit,
			checker:  IsRateLimit,
			expected: true,
		},
		{
			name:     "IsRateLimit with other error",
			err:      ErrBadRequest,
			checker:  IsRateLimit,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.checker(tt.err))
		})
	}
}

func TestGetStatusCode(t *testing.T) {
	t.Run("Get status code from app error", func(t *testing.T) {
		err := NewError(http.StatusBadRequest, "test error")
		assert.Equal(t, http.StatusBadRequest, GetStatusCode(err))
	})

	t.Run("Get status code from standard error", func(t *testing.T) {
		err := fmt.Errorf("standard error")
		assert.Equal(t, http.StatusInternalServerError, GetStatusCode(err))
	})
}

func TestGetErrorResponse(t *testing.T) {
	t.Run("Get response from app error", func(t *testing.T) {
		err := NewError(http.StatusBadRequest, "test error").
			WithDetail("key", "value")

		response := GetErrorResponse(err)
		assert.Equal(t, http.StatusBadRequest, response["code"])
		assert.Equal(t, "test error", response["message"])
		assert.NotNil(t, response["details"])
	})

	t.Run("Get response from standard error", func(t *testing.T) {
		err := fmt.Errorf("standard error")
		response := GetErrorResponse(err)
		assert.Equal(t, http.StatusInternalServerError, response["code"])
		assert.Equal(t, "internal server error", response["message"])
		assert.Nil(t, response["details"])
	})
}

func TestErrorWrapping(t *testing.T) {
	t.Run("Wrap standard error", func(t *testing.T) {
		originalErr := fmt.Errorf("original error")
		wrappedErr := NewError(http.StatusBadRequest, "wrapped error").
			WithError(originalErr)

		assert.True(t, Error.Is(wrappedErr, originalErr))
	})

	t.Run("Wrap app error", func(t *testing.T) {
		originalErr := NewError(http.StatusNotFound, "not found")
		wrappedErr := NewError(http.StatusBadRequest, "wrapped error").
			WithError(originalErr)

		var notFoundErr *Error
		assert.True(t, Error.As(wrappedErr, &notFoundErr))
		assert.Equal(t, http.StatusNotFound, notFoundErr.StatusCode)
	})
}