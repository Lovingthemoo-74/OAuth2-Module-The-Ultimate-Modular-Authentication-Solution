package password

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasswordValidator(t *testing.T) {
	validator := NewValidator(DefaultPolicy())

	t.Run("Basic Requirements", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			wantErr  error
		}{
			{
				name:     "Valid Password",
				password: "P@ssw0rd123!",
				wantErr:  nil,
			},
			{
				name:     "Too Short",
				password: "Short1!",
				wantErr:  ErrPasswordTooShort,
			},
			{
				name:     "No Uppercase",
				password: "password123!@#",
				wantErr:  ErrMissingUppercase,
			},
			{
				name:     "No Lowercase",
				password: "PASSWORD123!@#",
				wantErr:  ErrMissingLowercase,
			},
			{
				name:     "No Numbers",
				password: "Password!@#$",
				wantErr:  ErrMissingNumber,
			},
			{
				name:     "No Special",
				password: "Password123",
				wantErr:  ErrMissingSpecial,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := validator.ValidatePassword(tt.password, "", nil)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Username Check", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			username string
			wantErr  error
		}{
			{
				name:     "Contains Username",
				password: "MyUser123!@#",
				username: "MyUser",
				wantErr:  ErrContainsUsername,
			},
			{
				name:     "Contains Username Case Insensitive",
				password: "myUSER123!@#",
				username: "MyUser",
				wantErr:  ErrContainsUsername,
			},
			{
				name:     "Valid Password",
				password: "Str0ngP@ssw0rd",
				username: "MyUser",
				wantErr:  nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := validator.ValidatePassword(tt.password, tt.username, nil)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Common Passwords", func(t *testing.T) {
		// Add a common password to the validator
		validator.commonPasswords["password123"] = struct{}{}

		err := validator.ValidatePassword("Password123!@#", "", nil)
		assert.ErrorIs(t, err, ErrCommonPassword)
	})

	t.Run("Sequential Characters", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			wantErr  error
		}{
			{
				name:     "Sequential Ascending",
				password: "Abcd123!@#",
				wantErr:  ErrSequentialChars,
			},
			{
				name:     "Sequential Descending",
				password: "Zyxw123!@#",
				wantErr:  ErrSequentialChars,
			},
			{
				name:     "Valid Password",
				password: "Abx3Kp9$mN",
				wantErr:  nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := validator.ValidatePassword(tt.password, "", nil)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Repeated Characters", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			wantErr  error
		}{
			{
				name:     "Too Many Repeated",
				password: "Paassss123!",
				wantErr:  ErrRepeatedChars,
			},
			{
				name:     "Valid Repetition",
				password: "Pass123!@#",
				wantErr:  nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := validator.ValidatePassword(tt.password, "", nil)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Keyboard Patterns", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			wantErr  error
		}{
			{
				name:     "QWERTY Pattern",
				password: "qwerty123!@#",
				wantErr:  ErrKeyboardPattern,
			},
			{
				name:     "Reversed Pattern",
				password: "poiuyt123!@#",
				wantErr:  ErrKeyboardPattern,
			},
			{
				name:     "Valid Password",
				password: "Kj8#mP9$nB2",
				wantErr:  nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := validator.ValidatePassword(tt.password, "", nil)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Personal Information", func(t *testing.T) {
		userInfo := map[string]string{
			"birthdate": "1990-01-01",
			"phone":     "123-456-7890",
			"postcode": "12345",
		}

		tests := []struct {
			name     string
			password string
			wantErr  error
		}{
			{
				name:     "Contains Year",
				password: "Pass1990!@#",
				wantErr:  ErrContainsPersonalInfo,
			},
			{
				name:     "Contains Phone",
				password: "Pass1234567890!",
				wantErr:  ErrContainsPersonalInfo,
			},
			{
				name:     "Contains Postcode",
				password: "Pass12345!@#",
				wantErr:  ErrContainsPersonalInfo,
			},
			{
				name:     "Valid Password",
				password: "K9$mP8#nB2@x",
				wantErr:  nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := validator.ValidatePassword(tt.password, "", userInfo)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Entropy Check", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			minEntropy float64
			wantErr  error
		}{
			{
				name:     "Low Entropy",
				password: "aaaaaaaaaa1!",
				minEntropy: 60.0,
				wantErr:  ErrInsufficientEntropy,
			},
			{
				name:     "High Entropy",
				password: "K9$mP8#nB2@xL5",
				minEntropy: 60.0,
				wantErr:  nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				policy := DefaultPolicy()
				policy.MinEntropy = tt.minEntropy
				validator := NewValidator(policy)

				err := validator.ValidatePassword(tt.password, "", nil)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("Password Requirements", func(t *testing.T) {
		reqs := validator.GenerateRequirements()
		assert.NotEmpty(t, reqs)
		assert.Contains(t, reqs[0], "Minimum length")
		assert.Contains(t, reqs, "- At least one uppercase letter")
		assert.Contains(t, reqs, "- At least one lowercase letter")
		assert.Contains(t, reqs, "- At least one number")
		assert.Contains(t, reqs, "- At least one special character")
	})

	t.Run("Helper Functions", func(t *testing.T) {
		t.Run("containsInsensitive", func(t *testing.T) {
			assert.True(t, containsInsensitive("Password123", "PASS"))
			assert.True(t, containsInsensitive("PASSWORD123", "pass"))
			assert.False(t, containsInsensitive("Password123", "xyz"))
		})

		t.Run("hasSequentialChars", func(t *testing.T) {
			assert.True(t, hasSequentialChars("abc123"))
			assert.True(t, hasSequentialChars("xyz123"))
			assert.False(t, hasSequentialChars("acd123"))
		})

		t.Run("hasRepeatedChars", func(t *testing.T) {
			assert.True(t, hasRepeatedChars("aaa123", 2))
			assert.False(t, hasRepeatedChars("aa123", 2))
		})

		t.Run("calculateEntropy", func(t *testing.T) {
			entropy1 := calculateEntropy("aaaaa")
			entropy2 := calculateEntropy("aB1#x")
			assert.Greater(t, entropy2, entropy1)
		})
	})
}