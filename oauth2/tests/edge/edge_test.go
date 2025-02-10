package edge

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/company/oauth2-module/oauth2/common"
	"github.com/company/oauth2-module/oauth2/tests/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TokenEdgeCases tests edge cases for token generation and validation
func TestTokenEdgeCases(t *testing.T) {
	t.Run("Token Length", func(t *testing.T) {
		cases := []struct {
			name   string
			length int
			valid  bool
		}{
			{"Zero Length", 0, false},
			{"Minimum Length", 16, true},
			{"Maximum Length", 4096, true},
			{"Excessive Length", 8192, false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				token := generateToken(tc.length)
				err := validateToken(token)
				if tc.valid {
					assert.NoError(t, err)
				} else {
					assert.Error(t, err)
				}
			})
		}
	})

	t.Run("Token Characters", func(t *testing.T) {
		cases := []struct {
			name  string
			token string
			valid bool
		}{
			{"Valid Base64", "dGVzdHRva2Vu", true},
			{"Invalid Base64", "invalid!@#", false},
			{"Empty String", "", false},
			{"Whitespace", "  ", false},
			{"Unicode", "τσκεν", false},
			{"Control Characters", string([]byte{0x00, 0x01, 0x02}), false},
			{"SQL Injection", "' OR '1'='1", false},
			{"XSS", "<script>alert(1)</script>", false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := validateToken(tc.token)
				if tc.valid {
					assert.NoError(t, err)
				} else {
					assert.Error(t, err)
				}
			})
		}
	})
}

// ScopeEdgeCases tests edge cases for OAuth2 scopes
func TestScopeEdgeCases(t *testing.T) {
	t.Run("Scope Format", func(t *testing.T) {
		cases := []struct {
			name   string
			scopes []string
			valid  bool
		}{
			{"Valid Scopes", []string{"read", "write"}, true},
			{"Empty Scope List", []string{}, true},
			{"Empty Scope String", []string{""}, false},
			{"Whitespace Scope", []string{" "}, false},
			{"Invalid Characters", []string{"read/write"}, false},
			{"Duplicate Scopes", []string{"read", "read"}, false},
			{"Case Sensitivity", []string{"READ", "read"}, false},
			{"Very Long Scope", []string{strings.Repeat("a", 1000)}, false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := validateScopes(tc.scopes)
				if tc.valid {
					assert.NoError(t, err)
				} else {
					assert.Error(t, err)
				}
			})
		}
	})
}

// TimeEdgeCases tests edge cases for time-related functionality
func TestTimeEdgeCases(t *testing.T) {
	t.Run("Token Expiration", func(t *testing.T) {
		cases := []struct {
			name     string
			issuedAt time.Time
			expiresIn time.Duration
			valid    bool
		}{
			{"Valid Future Expiration", time.Now(), time.Hour, true},
			{"Already Expired", time.Now().Add(-time.Hour), time.Hour, false},
			{"Zero Duration", time.Now(), 0, false},
			{"Negative Duration", time.Now(), -time.Hour, false},
			{"Far Future", time.Now(), 365*24*time.Hour, false},
			{"Zero Time", time.Time{}, time.Hour, false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := validateExpiration(tc.issuedAt, tc.expiresIn)
				if tc.valid {
					assert.NoError(t, err)
				} else {
					assert.Error(t, err)
				}
			})
		}
	})
}

// ConcurrencyEdgeCases tests edge cases in concurrent scenarios
func TestConcurrencyEdgeCases(t *testing.T) {
	t.Run("Concurrent Token Generation", func(t *testing.T) {
		ctx := context.Background()
		tokens := make(map[string]bool)
		done := make(chan bool)

		// Generate tokens concurrently
		for i := 0; i < 100; i++ {
			go func() {
				token := generateToken(32)
				tokens[token] = true
				done <- true
			}()
		}

		// Wait for all goroutines
		for i := 0; i < 100; i++ {
			<-done
		}

		// Verify all tokens are unique
		assert.Equal(t, 100, len(tokens))
	})

	t.Run("Race Conditions", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		// Simulate concurrent access to shared resource
		resource := &struct {
			value int
			used  bool
		}{0, false}

		errors := make(chan error, 100)
		for i := 0; i < 100; i++ {
			go func() {
				if err := useResource(ctx, resource); err != nil {
					errors <- err
				}
			}()
		}

		// Check for errors
		select {
		case err := <-errors:
			t.Errorf("Race condition detected: %v", err)
		case <-ctx.Done():
			// Test completed without race conditions
		}
	})
}

// BoundaryEdgeCases tests boundary conditions
func TestBoundaryEdgeCases(t *testing.T) {
	t.Run("Numeric Boundaries", func(t *testing.T) {
		cases := []struct {
			name  string
			value int64
			valid bool
		}{
			{"Zero", 0, true},
			{"Positive", 1, true},
			{"Negative", -1, false},
			{"Max Int64", math.MaxInt64, false},
			{"Min Int64", math.MinInt64, false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := validateNumericValue(tc.value)
				if tc.valid {
					assert.NoError(t, err)
				} else {
					assert.Error(t, err)
				}
			})
		}
	})

	t.Run("String Boundaries", func(t *testing.T) {
		cases := []struct {
			name  string
			value string
			valid bool
		}{
			{"Empty String", "", false},
			{"Single Character", "a", true},
			{"Max Length", strings.Repeat("a", 256), true},
			{"Exceeds Max Length", strings.Repeat("a", 257), false},
			{"Invalid UTF-8", string([]byte{0xFF, 0xFE, 0xFD}), false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := validateString(tc.value)
				if tc.valid {
					assert.NoError(t, err)
				} else {
					assert.Error(t, err)
				}
			})
		}
	})
}

// Helper functions

func generateToken(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)[:length]
}

func validateToken(token string) error {
	if len(token) == 0 || len(token) > 4096 {
		return common.ErrInvalidTokenLength
	}
	if !isValidBase64(token) {
		return common.ErrInvalidTokenFormat
	}
	return nil
}

func isValidBase64(s string) bool {
	_, err := base64.URLEncoding.DecodeString(s)
	return err == nil
}

func validateScopes(scopes []string) error {
	seen := make(map[string]bool)
	for _, scope := range scopes {
		if scope == "" || strings.TrimSpace(scope) == "" {
			return common.ErrInvalidScope
		}
		if strings.ContainsAny(scope, "/\\<>") {
			return common.ErrInvalidScope
		}
		if len(scope) > 100 {
			return common.ErrInvalidScope
		}
		if seen[scope] {
			return common.ErrDuplicateScope
		}
		seen[scope] = true
	}
	return nil
}

func validateExpiration(issuedAt time.Time, expiresIn time.Duration) error {
	if issuedAt.IsZero() {
		return common.ErrInvalidTime
	}
	if expiresIn <= 0 {
		return common.ErrInvalidDuration
	}
	if expiresIn > 30*24*time.Hour {
		return common.ErrExpirationTooLong
	}
	if time.Now().After(issuedAt.Add(expiresIn)) {
		return common.ErrTokenExpired
	}
	return nil
}

func validateNumericValue(value int64) error {
	if value < 0 {
		return common.ErrInvalidValue
	}
	if value > math.MaxInt32 {
		return common.ErrValueTooLarge
	}
	return nil
}

func validateString(s string) error {
	if len(s) == 0 {
		return common.ErrEmptyString
	}
	if len(s) > 256 {
		return common.ErrStringTooLong
	}
	if !utf8.ValidString(s) {
		return common.ErrInvalidUTF8
	}
	return nil
}

func useResource(ctx context.Context, resource *struct {
	value int
	used  bool
}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		if resource.used {
			return common.ErrResourceInUse
		}
		resource.used = true
		resource.value++
		resource.used = false
		return nil
	}
}