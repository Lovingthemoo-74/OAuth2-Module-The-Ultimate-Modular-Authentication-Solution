package redis

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestRedis(t *testing.T) (*RedisTokenStore, *miniredis.Miniredis, func()) {
	// Start miniredis server
	s, err := miniredis.Run()
	require.NoError(t, err)

	// Create Redis client
	client := redis.NewClient(&redis.Options{
		Addr: s.Addr(),
	})

	// Create token store
	store := NewRedisTokenStore(client, time.Hour)

	// Return cleanup function
	cleanup := func() {
		client.Close()
		s.Close()
	}

	return store, s, cleanup
}

func TestTokenStorage(t *testing.T) {
	store, _, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()
	token := "test-token"
	claims := map[string]interface{}{
		"sub": "user123",
		"exp": float64(time.Now().Add(time.Hour).Unix()),
	}

	// Test storing token
	err := store.Store(ctx, token, claims)
	require.NoError(t, err)

	// Test retrieving token
	retrievedClaims, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, claims["sub"], retrievedClaims["sub"])
}

func TestTokenExpiration(t *testing.T) {
	store, s, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()
	token := "expiring-token"
	claims := map[string]interface{}{
		"sub": "user123",
		"exp": float64(time.Now().Add(time.Hour).Unix()),
	}

	// Store token
	err := store.Store(ctx, token, claims)
	require.NoError(t, err)

	// Fast forward time
	s.FastForward(2 * time.Hour)

	// Token should be expired
	_, err = store.Get(ctx, token)
	assert.Error(t, err)
}

func TestTokenRevocation(t *testing.T) {
	store, _, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()
	token := "revoked-token"
	claims := map[string]interface{}{
		"sub": "user123",
		"exp": float64(time.Now().Add(time.Hour).Unix()),
	}

	// Store token
	err := store.Store(ctx, token, claims)
	require.NoError(t, err)

	// Revoke token
	err = store.Delete(ctx, token)
	require.NoError(t, err)

	// Check if token is revoked
	isRevoked, err := store.IsRevoked(ctx, token)
	require.NoError(t, err)
	assert.True(t, isRevoked)

	// Try to get revoked token
	_, err = store.Get(ctx, token)
	assert.Error(t, err)
}

func TestConcurrentAccess(t *testing.T) {
	store, _, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()
	numGoroutines := 100
	done := make(chan bool)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			token := fmt.Sprintf("token-%d", id)
			claims := map[string]interface{}{
				"sub": fmt.Sprintf("user-%d", id),
				"exp": float64(time.Now().Add(time.Hour).Unix()),
			}

			// Store token
			err := store.Store(ctx, token, claims)
			assert.NoError(t, err)

			// Get token
			retrievedClaims, err := store.Get(ctx, token)
			assert.NoError(t, err)
			assert.Equal(t, claims["sub"], retrievedClaims["sub"])

			// Revoke token
			err = store.Delete(ctx, token)
			assert.NoError(t, err)

			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < numGoroutines; i++ {
		<-done
	}
}

func TestMetrics(t *testing.T) {
	store, _, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()

	// Store some tokens
	for i := 0; i < 5; i++ {
		token := fmt.Sprintf("token-%d", i)
		claims := map[string]interface{}{
			"sub": fmt.Sprintf("user-%d", i),
			"exp": float64(time.Now().Add(time.Hour).Unix()),
		}
		err := store.Store(ctx, token, claims)
		require.NoError(t, err)
	}

	// Revoke some tokens
	for i := 0; i < 2; i++ {
		token := fmt.Sprintf("token-%d", i)
		err := store.Delete(ctx, token)
		require.NoError(t, err)
	}

	// Get metrics
	metrics, err := store.Metrics(ctx)
	require.NoError(t, err)

	assert.Equal(t, int64(3), metrics["active_tokens"])
	assert.Equal(t, int64(2), metrics["revoked_tokens"])
}

func TestHealthCheck(t *testing.T) {
	store, s, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()

	// Test healthy connection
	err := store.Health(ctx)
	assert.NoError(t, err)

	// Test unhealthy connection
	s.Close()
	err = store.Health(ctx)
	assert.Error(t, err)
}

func BenchmarkTokenOperations(b *testing.B) {
	store, _, cleanup := setupTestRedis(b)
	defer cleanup()

	ctx := context.Background()
	claims := map[string]interface{}{
		"sub": "user123",
		"exp": float64(time.Now().Add(time.Hour).Unix()),
	}

	b.Run("Store", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			token := fmt.Sprintf("bench-token-%d", i)
			err := store.Store(ctx, token, claims)
			require.NoError(b, err)
		}
	})

	b.Run("Get", func(b *testing.B) {
		token := "bench-get-token"
		err := store.Store(ctx, token, claims)
		require.NoError(b, err)

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := store.Get(ctx, token)
			require.NoError(b, err)
		}
	})

	b.Run("Revoke", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			token := fmt.Sprintf("bench-revoke-%d", i)
			err := store.Store(ctx, token, claims)
			require.NoError(b, err)
			err = store.Delete(ctx, token)
			require.NoError(b, err)
		}
	})
}

func TestCleanupExpired(t *testing.T) {
	store, s, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()

	// Store tokens with different expiration times
	for i := 0; i < 5; i++ {
		token := fmt.Sprintf("token-%d", i)
		claims := map[string]interface{}{
			"sub": fmt.Sprintf("user-%d", i),
			"exp": float64(time.Now().Add(time.Duration(i) * time.Hour).Unix()),
		}
		err := store.Store(ctx, token, claims)
		require.NoError(t, err)
	}

	// Fast forward time
	s.FastForward(3 * time.Hour)

	// Cleanup expired tokens
	err := store.CleanupExpired(ctx)
	require.NoError(t, err)

	// Check remaining tokens
	metrics, err := store.Metrics(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(2), metrics["active_tokens"]) // Only tokens with 3h and 4h expiration should remain
}

func TestEdgeCases(t *testing.T) {
	store, _, cleanup := setupTestRedis(t)
	defer cleanup()

	ctx := context.Background()

	t.Run("Empty token", func(t *testing.T) {
		err := store.Store(ctx, "", nil)
		assert.Error(t, err)
	})

	t.Run("Nil claims", func(t *testing.T) {
		err := store.Store(ctx, "token", nil)
		assert.Error(t, err)
	})

	t.Run("Already expired token", func(t *testing.T) {
		claims := map[string]interface{}{
			"exp": float64(time.Now().Add(-time.Hour).Unix()),
		}
		err := store.Store(ctx, "expired", claims)
		assert.Error(t, err)
	})

	t.Run("Invalid JSON in claims", func(t *testing.T) {
		claims := map[string]interface{}{
			"invalid": make(chan int), // channels cannot be marshaled to JSON
		}
		err := store.Store(ctx, "invalid", claims)
		assert.Error(t, err)
	})
}