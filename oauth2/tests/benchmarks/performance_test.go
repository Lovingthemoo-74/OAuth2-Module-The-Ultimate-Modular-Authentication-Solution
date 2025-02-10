package benchmarks

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"

	"github.com/your-org/oauth2/core"
	redisstore "github.com/your-org/oauth2/storage/redis"
)

func BenchmarkTokenOperations(b *testing.B) {
	manager, cleanup := setupBenchmarkTest(b)
	defer cleanup()

	ctx := context.Background()

	b.Run("Token Generation", func(b *testing.B) {
		claims := map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			token, err := manager.GenerateToken(claims)
			require.NoError(b, err)
			require.NotEmpty(b, token)
		}
	})

	b.Run("Token Validation", func(b *testing.B) {
		// Generate token once
		token, err := manager.GenerateToken(map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		})
		require.NoError(b, err)

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			claims, err := manager.VerifyToken(token)
			require.NoError(b, err)
			require.NotNil(b, claims)
		}
	})

	b.Run("Token Revocation", func(b *testing.B) {
		tokens := make([]string, b.N)
		claims := map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		// Pre-generate tokens
		for i := 0; i < b.N; i++ {
			token, err := manager.GenerateToken(claims)
			require.NoError(b, err)
			tokens[i] = token
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			err := manager.RevokeToken(ctx, tokens[i])
			require.NoError(b, err)
		}
	})
}

func BenchmarkConcurrentOperations(b *testing.B) {
	manager, cleanup := setupBenchmarkTest(b)
	defer cleanup()

	ctx := context.Background()

	b.Run("Concurrent Token Generation", func(b *testing.B) {
		var wg sync.WaitGroup
		claims := map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				token, err := manager.GenerateToken(claims)
				require.NoError(b, err)
				require.NotEmpty(b, token)
			}()
		}
		wg.Wait()
	})

	b.Run("Concurrent Token Validation", func(b *testing.B) {
		// Generate tokens
		tokens := make([]string, b.N)
		claims := map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		for i := 0; i < b.N; i++ {
			token, err := manager.GenerateToken(claims)
			require.NoError(b, err)
			tokens[i] = token
		}

		var wg sync.WaitGroup
		b.ResetTimer()

		for i := 0; i < b.N; i++ {
			wg.Add(1)
			go func(token string) {
				defer wg.Done()
				claims, err := manager.VerifyToken(token)
				require.NoError(b, err)
				require.NotNil(b, claims)
			}(tokens[i])
		}
		wg.Wait()
	})
}

func BenchmarkStorageOperations(b *testing.B) {
	s, err := miniredis.Run()
	require.NoError(b, err)
	defer s.Close()

	client := redis.NewClient(&redis.Options{
		Addr: s.Addr(),
	})
	defer client.Close()

	store := redisstore.NewRedisTokenStore(client, time.Hour)
	ctx := context.Background()

	b.Run("Store Operations", func(b *testing.B) {
		claims := map[string]interface{}{
			"sub": "user123",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			err := store.Store(ctx, "token"+string(rune(i)), claims)
			require.NoError(b, err)
		}
	})

	b.Run("Get Operations", func(b *testing.B) {
		// Pre-store a token
		token := "benchmark-token"
		claims := map[string]interface{}{
			"sub": "user123",
			"exp": time.Now().Add(time.Hour).Unix(),
		}
		err := store.Store(ctx, token, claims)
		require.NoError(b, err)

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			claims, err := store.Get(ctx, token)
			require.NoError(b, err)
			require.NotNil(b, claims)
		}
	})
}

func BenchmarkComplexOperations(b *testing.B) {
	manager, cleanup := setupBenchmarkTest(b)
	defer cleanup()

	ctx := context.Background()

	b.Run("Generate-Validate-Revoke Cycle", func(b *testing.B) {
		claims := map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			// Generate
			token, err := manager.GenerateToken(claims)
			require.NoError(b, err)

			// Validate
			claims, err := manager.VerifyToken(token)
			require.NoError(b, err)
			require.NotNil(b, claims)

			// Revoke
			err = manager.RevokeToken(ctx, token)
			require.NoError(b, err)
		}
	})

	b.Run("Concurrent Mixed Operations", func(b *testing.B) {
		var wg sync.WaitGroup
		claims := map[string]interface{}{
			"sub": "user123",
			"aud": "client456",
			"exp": time.Now().Add(time.Hour).Unix(),
		}

		tokens := make(chan string, b.N)

		b.ResetTimer()
		// Generators
		for i := 0; i < b.N/3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				token, err := manager.GenerateToken(claims)
				require.NoError(b, err)
				tokens <- token
			}()
		}

		// Validators
		for i := 0; i < b.N/3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				token := <-tokens
				claims, err := manager.VerifyToken(token)
				require.NoError(b, err)
				require.NotNil(b, claims)
				tokens <- token
			}()
		}

		// Revokers
		for i := 0; i < b.N/3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				token := <-tokens
				err := manager.RevokeToken(ctx, token)
				require.NoError(b, err)
			}()
		}

		wg.Wait()
	})
}

// Helper function to set up benchmark environment
func setupBenchmarkTest(b *testing.B) (*core.TokenManager, func()) {
	s, err := miniredis.Run()
	require.NoError(b, err)

	client := redis.NewClient(&redis.Options{
		Addr: s.Addr(),
	})

	store := redisstore.NewRedisTokenStore(client, time.Hour)
	privateKey, publicKey := generateTestKeys(b)
	manager := core.NewTokenManager(privateKey, publicKey, store)

	cleanup := func() {
		client.Close()
		s.Close()
	}

	return manager, cleanup
}

// Helper function to generate test RSA keys
func generateTestKeys(b *testing.B) (*rsa.PrivateKey, *rsa.PublicKey) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(b, err)
	return key, &key.PublicKey
}