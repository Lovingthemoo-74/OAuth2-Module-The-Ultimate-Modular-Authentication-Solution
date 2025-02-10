package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidationResult(t *testing.T) {
	t.Run("NewValidationResult", func(t *testing.T) {
		result := NewValidationResult()
		assert.True(t, result.Valid)
		assert.Empty(t, result.Errors)
	})

	t.Run("AddError", func(t *testing.T) {
		result := NewValidationResult()
		result.AddError(ErrInvalidEmail)

		assert.False(t, result.Valid)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, ErrInvalidEmail, result.Errors[0])
	})

	t.Run("AddErrorf", func(t *testing.T) {
		result := NewValidationResult()
		result.AddErrorf("test error: %s", "detail")

		assert.False(t, result.Valid)
		assert.Len(t, result.Errors, 1)
		assert.Contains(t, result.Errors[0].Error(), "test error: detail")
	})

	t.Run("AddValidationError", func(t *testing.T) {
		result := NewValidationResult()
		result.AddValidationError("email", "invalid format")

		assert.False(t, result.Valid)
		assert.Len(t, result.Errors, 1)
		assert.Contains(t, result.Errors[0].Error(), "invalid format")
	})

	t.Run("GetErrors", func(t *testing.T) {
		result := NewValidationResult()
		result.AddError(ErrInvalidEmail)
		result.AddError(ErrInvalidURL)

		errors := result.GetErrors()
		assert.Len(t, errors, 2)
		assert.Equal(t, ErrInvalidEmail, errors[0])
		assert.Equal(t, ErrInvalidURL, errors[1])
	})

	t.Run("Error", func(t *testing.T) {
		result := NewValidationResult()
		assert.Empty(t, result.Error())

		result.AddError(ErrInvalidEmail)
		assert.NotEmpty(t, result.Error())
	})

	t.Run("HasErrors", func(t *testing.T) {
		result := NewValidationResult()
		assert.False(t, result.HasErrors())

		result.AddError(ErrInvalidEmail)
		assert.True(t, result.HasErrors())
	})

	t.Run("Validate", func(t *testing.T) {
		result := NewValidationResult()
		
		// Test successful validation
		result.Validate(func() error {
			return nil
		})
		assert.False(t, result.HasErrors())

		// Test failed validation
		result.Validate(func() error {
			return ErrInvalidEmail
		})
		assert.True(t, result.HasErrors())
	})

	t.Run("ValidateField", func(t *testing.T) {
		result := NewValidationResult()
		
		result.ValidateField("email", func() error {
			return ErrInvalidEmail
		})

		assert.True(t, result.HasErrors())
		assert.Contains(t, result.Errors[0].Error(), "email")
	})
}

func TestMergeResults(t *testing.T) {
	t.Run("Merge Empty Results", func(t *testing.T) {
		result1 := NewValidationResult()
		result2 := NewValidationResult()

		merged := MergeResults(result1, result2)
		assert.True(t, merged.Valid)
		assert.Empty(t, merged.Errors)
	})

	t.Run("Merge With Errors", func(t *testing.T) {
		result1 := NewValidationResult()
		result1.AddError(ErrInvalidEmail)

		result2 := NewValidationResult()
		result2.AddError(ErrInvalidURL)

		merged := MergeResults(result1, result2)
		assert.False(t, merged.Valid)
		assert.Len(t, merged.Errors, 2)
	})

	t.Run("Merge Valid and Invalid", func(t *testing.T) {
		result1 := NewValidationResult()
		result2 := NewValidationResult()
		result2.AddError(ErrInvalidEmail)

		merged := MergeResults(result1, result2)
		assert.False(t, merged.Valid)
		assert.Len(t, merged.Errors, 1)
	})
}

func TestValidateStruct(t *testing.T) {
	type TestStruct struct {
		Email string
		URL   string
	}

	t.Run("Valid Struct", func(t *testing.T) {
		ts := TestStruct{
			Email: "test@example.com",
			URL:   "https://example.com",
		}

		err := ValidateStruct(func() *ValidationResult {
			result := NewValidationResult()
			result.ValidateField("email", func() error {
				return ValidateEmail(ts.Email)
			})
			result.ValidateField("url", func() error {
				_, err := ValidateURL(ts.URL)
				return err
			})
			return result
		})

		assert.NoError(t, err)
	})

	t.Run("Invalid Struct", func(t *testing.T) {
		ts := TestStruct{
			Email: "invalid-email",
			URL:   "invalid-url",
		}

		err := ValidateStruct(func() *ValidationResult {
			result := NewValidationResult()
			result.ValidateField("email", func() error {
				return ValidateEmail(ts.Email)
			})
			result.ValidateField("url", func() error {
				_, err := ValidateURL(ts.URL)
				return err
			})
			return result
		})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "validation failed")
	})
}

func TestCommonErrors(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		check func(error) bool
	}{
		{
			name:  "String Too Long",
			err:   ErrStringTooLong,
			check: func(err error) bool { return err == ErrStringTooLong },
		},
		{
			name:  "Invalid URL",
			err:   ErrInvalidURL,
			check: func(err error) bool { return err == ErrInvalidURL },
		},
		{
			name:  "Invalid Email",
			err:   ErrInvalidEmail,
			check: func(err error) bool { return err == ErrInvalidEmail },
		},
		{
			name:  "Invalid Username",
			err:   ErrInvalidUsername,
			check: func(err error) bool { return err == ErrInvalidUsername },
		},
		{
			name:  "Resource Not Found",
			err:   ErrResourceNotFound,
			check: func(err error) bool { return err == ErrResourceNotFound },
		},
		{
			name:  "Operation Timeout",
			err:   ErrOperationTimeout,
			check: func(err error) bool { return err == ErrOperationTimeout },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.True(t, tt.check(tt.err))
			assert.NotEmpty(t, tt.err.Error())
		})
	}
}