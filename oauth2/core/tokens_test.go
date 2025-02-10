package core

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenGeneration(t *testing.T) {
	tests := []struct {
		name        string
		claims      map[string]interface{}
		expectError bool
	}{
		{
			name: "valid token with standard claims",
			claims: map[string]interface{}{
				"sub": "user123",
				"aud": "client456",
				"exp": time.Now().Add(time.Hour).Unix(),
				"iat": time.Now().Unix(),
				"scope": []string{"read", "write"},
			},
			expectError: false,
		},
		{
			name: "token with missing required claims",
			claims: map[string]interface{}{
				"sub": "user123",
				// Missing aud
				"exp": time.Now().Add(time.Hour).Unix(),
			},
			expectError: true,
		},
		{
			name: "token with expired time",
			claims: map[string]interface{}{
				"sub": "user123",
				"aud": "client456",
				"exp": time.Now().Add(-time.Hour).Unix(),
				"iat": time.Now().Unix(),
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := GenerateToken(tt.claims)
			if tt.expectError {
				assert.Error(t, err)
				assert.Empty(t, token)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, token)

				// Verify token
				claims, err := VerifyToken(token)
				assert.NoError(t, err)
				assert.Equal(t, tt.claims["sub"], claims["sub"])
				assert.Equal(t, tt.claims["aud"], claims["aud"])
			}
		})
	}
}

func TestTokenValidation(t *testing.T) {
	tests := []struct {
		name        string
		token       string
		expectError bool
	}{
		{
			name:        "valid token",
			token:       "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...", // Add actual test token
			expectError: false,
		},
		{
			name:        "invalid format",
			token:       "invalid-token",
			expectError: true,
		},
		{
			name:        "expired token",
			token:       "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...", // Add expired test token
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims, err := VerifyToken(tt.token)
			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, claims)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, claims)
			}
		})
	}
}

func TestTokenRevocation(t *testing.T) {
	ctx := context.Background()
	token := "valid-token"

	// Test revocation
	err := RevokeToken(ctx, token)
	require.NoError(t, err)

	// Verify token is revoked
	isRevoked, err := IsTokenRevoked(ctx, token)
	require.NoError(t, err)
	assert.True(t, isRevoked)

	// Test double revocation
	err = RevokeToken(ctx, token)
	assert.NoError(t, err) // Should be idempotent
}

func TestTokenRefresh(t *testing.T) {
	tests := []struct {
		name        string
		refreshToken string
		expectError bool
	}{
		{
			name:         "valid refresh token",
			refreshToken: "valid-refresh-token",
			expectError:  false,
		},
		{
			name:         "invalid refresh token",
			refreshToken: "invalid-refresh-token",
			expectError:  true,
		},
		{
			name:         "expired refresh token",
			refreshToken: "expired-refresh-token",
			expectError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newToken, err := RefreshToken(context.Background(), tt.refreshToken)
			if tt.expectError {
				assert.Error(t, err)
				assert.Empty(t, newToken)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, newToken)

				// Verify new token
				claims, err := VerifyToken(newToken)
				assert.NoError(t, err)
				assert.NotNil(t, claims)
			}
		})
	}
}

func TestTokenSecurity(t *testing.T) {
	// Test token signing
	token, err := GenerateToken(map[string]interface{}{
		"sub": "user123",
		"aud": "client456",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	require.NoError(t, err)

	// Test signature verification
	isValid, err := VerifySignature(token)
	require.NoError(t, err)
	assert.True(t, isValid)

	// Test tampered token
	tamperedToken := token[:len(token)-5] + "xxxxx"
	isValid, err = VerifySignature(tamperedToken)
	assert.Error(t, err)
	assert.False(t, isValid)
}

func TestTokenConcurrency(t *testing.T) {
	const numGoroutines = 100
	done := make(chan bool)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			token, err := GenerateToken(map[string]interface{}{
				"sub": "user123",
				"aud": "client456",
				"exp": time.Now().Add(time.Hour).Unix(),
				"jti": id,
			})
			assert.NoError(t, err)
			assert.NotEmpty(t, token)

			claims, err := VerifyToken(token)
			assert.NoError(t, err)
			assert.Equal(t, id, claims["jti"])

			done <- true
		}(i)
	}

	for i := 0; i < numGoroutines; i++ {
		<-done
	}
}

func BenchmarkTokenGeneration(b *testing.B) {
	claims := map[string]interface{}{
		"sub": "user123",
		"aud": "client456",
		"exp": time.Now().Add(time.Hour).Unix(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		token, err := GenerateToken(claims)
		require.NoError(b, err)
		require.NotEmpty(b, token)
	}
}

func BenchmarkTokenValidation(b *testing.B) {
	token, err := GenerateToken(map[string]interface{}{
		"sub": "user123",
		"aud": "client456",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	require.NoError(b, err)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		claims, err := VerifyToken(token)
		require.NoError(b, err)
		require.NotNil(b, claims)
	}
}