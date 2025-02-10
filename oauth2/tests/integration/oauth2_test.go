package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/your-org/oauth2/core"
	"github.com/your-org/oauth2/storage/redis"
	"github.com/alicebob/miniredis/v2"
	goredis "github.com/go-redis/redis/v8"
)

func setupIntegrationTest(t *testing.T) (*core.TokenManager, *redis.RedisTokenStore, func()) {
	// Start miniredis
	s, err := miniredis.Run()
	require.NoError(t, err)

	// Create Redis client
	client := goredis.NewClient(&goredis.Options{
		Addr: s.Addr(),
	})

	// Create token store
	store := redis.NewRedisTokenStore(client, time.Hour)

	// Generate test keys
	privateKey, publicKey := generateTestKeys(t)

	// Create token manager
	manager := core.NewTokenManager(privateKey, publicKey, store)

	// Return cleanup function
	cleanup := func() {
		client.Close()
		s.Close()
	}

	return manager, store, cleanup
}

func TestCompleteOAuth2Flow(t *testing.T) {
	manager, store, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()

	// 1. Generate Access Token
	t.Run("Generate Access Token", func(t *testing.T) {
		claims := map[string]interface{}{
			"sub":   "user123",
			"aud":   "client456",
			"scope": []string{"read", "write"},
			"exp":   time.Now().Add(time.Hour).Unix(),
			"iat":   time.Now().Unix(),
			"type":  "access",
		}

		token, err := manager.GenerateToken(claims)
		require.NoError(t, err)
		assert.NotEmpty(t, token)

		// Verify token can be validated
		validatedClaims, err := manager.VerifyToken(token)
		require.NoError(t, err)
		assert.Equal(t, claims["sub"], validatedClaims["sub"])
		assert.Equal(t, claims["aud"], validatedClaims["aud"])
	})

	// 2. Generate Refresh Token
	var refreshToken string
	t.Run("Generate Refresh Token", func(t *testing.T) {
		claims := map[string]interface{}{
			"sub":   "user123",
			"aud":   "client456",
			"exp":   time.Now().Add(24 * time.Hour).Unix(),
			"iat":   time.Now().Unix(),
			"type":  "refresh",
		}

		token, err := manager.GenerateToken(claims)
		require.NoError(t, err)
		assert.NotEmpty(t, token)
		refreshToken = token

		// Verify refresh token
		validatedClaims, err := manager.VerifyToken(token)
		require.NoError(t, err)
		assert.Equal(t, "refresh", validatedClaims["type"])
	})

	// 3. Use Refresh Token
	t.Run("Use Refresh Token", func(t *testing.T) {
		newToken, err := manager.RefreshToken(ctx, refreshToken)
		require.NoError(t, err)
		assert.NotEmpty(t, newToken)

		// Verify new token
		claims, err := manager.VerifyToken(newToken)
		require.NoError(t, err)
		assert.Equal(t, "access", claims["type"])
	})

	// 4. Token Revocation
	t.Run("Token Revocation", func(t *testing.T) {
		// Generate token to revoke
		claims := map[string]interface{}{
			"sub":  "user123",
			"exp":  time.Now().Add(time.Hour).Unix(),
			"type": "access",
		}

		token, err := manager.GenerateToken(claims)
		require.NoError(t, err)

		// Revoke token
		err = manager.RevokeToken(ctx, token)
		require.NoError(t, err)

		// Verify token is revoked
		_, err = manager.VerifyToken(token)
		assert.Error(t, err)
		assert.Equal(t, core.ErrTokenRevoked, err)
	})

	// 5. Token Expiration
	t.Run("Token Expiration", func(t *testing.T) {
		claims := map[string]interface{}{
			"sub":  "user123",
			"exp":  time.Now().Add(time.Second).Unix(),
			"type": "access",
		}

		token, err := manager.GenerateToken(claims)
		require.NoError(t, err)

		// Wait for token to expire
		time.Sleep(2 * time.Second)

		// Verify token is expired
		_, err = manager.VerifyToken(token)
		assert.Error(t, err)
		assert.Equal(t, core.ErrTokenExpired, err)
	})

	// 6. Concurrent Token Operations
	t.Run("Concurrent Operations", func(t *testing.T) {
		numGoroutines := 100
		done := make(chan bool)

		for i := 0; i < numGoroutines; i++ {
			go func(id int) {
				// Generate token
				claims := map[string]interface{}{
					"sub":  "user123",
					"exp":  time.Now().Add(time.Hour).Unix(),
					"type": "access",
					"jti":  id,
				}

				token, err := manager.GenerateToken(claims)
				assert.NoError(t, err)

				// Verify token
				validatedClaims, err := manager.VerifyToken(token)
				assert.NoError(t, err)
				assert.Equal(t, id, validatedClaims["jti"])

				// Revoke token
				err = manager.RevokeToken(ctx, token)
				assert.NoError(t, err)

				done <- true
			}(i)
		}

		// Wait for all goroutines
		for i := 0; i < numGoroutines; i++ {
			<-done
		}
	})

	// 7. Token Store Metrics
	t.Run("Token Store Metrics", func(t *testing.T) {
		// Generate some tokens
		for i := 0; i < 5; i++ {
			claims := map[string]interface{}{
				"sub":  "user123",
				"exp":  time.Now().Add(time.Hour).Unix(),
				"type": "access",
			}
			token, err := manager.GenerateToken(claims)
			require.NoError(t, err)

			// Revoke some tokens
			if i < 2 {
				err = manager.RevokeToken(ctx, token)
				require.NoError(t, err)
			}
		}

		// Get metrics
		metrics, err := store.Metrics(ctx)
		require.NoError(t, err)

		assert.Equal(t, int64(3), metrics["active_tokens"])
		assert.Equal(t, int64(2), metrics["revoked_tokens"])
	})
}

func TestErrorCases(t *testing.T) {
	manager, _, cleanup := setupIntegrationTest(t)
	defer cleanup()

	ctx := context.Background()

	t.Run("Invalid Token Format", func(t *testing.T) {
		_, err := manager.VerifyToken("invalid-token")
		assert.Error(t, err)
	})

	t.Run("Missing Required Claims", func(t *testing.T) {
		claims := map[string]interface{}{
			// Missing sub claim
			"exp": time.Now().Add(time.Hour).Unix(),
		}
		_, err := manager.GenerateToken(claims)
		assert.Error(t, err)
	})

	t.Run("Invalid Refresh Token", func(t *testing.T) {
		_, err := manager.RefreshToken(ctx, "invalid-refresh-token")
		assert.Error(t, err)
	})

	t.Run("Double Revocation", func(t *testing.T) {
		claims := map[string]interface{}{
			"sub":  "user123",
			"exp":  time.Now().Add(time.Hour).Unix(),
			"type": "access",
		}

		token, err := manager.GenerateToken(claims)
		require.NoError(t, err)

		// First revocation
		err = manager.RevokeToken(ctx, token)
		require.NoError(t, err)

		// Second revocation should not error
		err = manager.RevokeToken(ctx, token)
		assert.NoError(t, err)
	})
}

func BenchmarkTokenOperations(b *testing.B) {
	manager, _, cleanup := setupIntegrationTest(b)
	defer cleanup()

	ctx := context.Background()
	claims := map[string]interface{}{
		"sub":  "user123",
		"exp":  time.Now().Add(time.Hour).Unix(),
		"type": "access",
	}

	b.Run("Generate and Verify", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			token, err := manager.GenerateToken(claims)
			require.NoError(b, err)

			_, err = manager.VerifyToken(token)
			require.NoError(b, err)
		}
	})

	b.Run("Generate and Revoke", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			token, err := manager.GenerateToken(claims)
			require.NoError(b, err)

			err = manager.RevokeToken(ctx, token)
			require.NoError(b, err)
		}
	})
}