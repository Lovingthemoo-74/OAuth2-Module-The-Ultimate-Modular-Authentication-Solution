package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

const (
	tokenPrefix     = "token:"
	revokedPrefix   = "revoked:"
	defaultTokenTTL = 24 * time.Hour
)

// RedisTokenStore implements the TokenStore interface using Redis
type RedisTokenStore struct {
	client *redis.Client
	ttl    time.Duration
}

// NewRedisTokenStore creates a new Redis-based token store
func NewRedisTokenStore(client *redis.Client, ttl time.Duration) *RedisTokenStore {
	if ttl == 0 {
		ttl = defaultTokenTTL
	}
	return &RedisTokenStore{
		client: client,
		ttl:    ttl,
	}
}

// Store saves a token and its claims in Redis
func (s *RedisTokenStore) Store(ctx context.Context, token string, claims map[string]interface{}) error {
	// Convert claims to JSON
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return fmt.Errorf("failed to marshal claims: %w", err)
	}

	// Calculate TTL based on token expiration
	ttl := s.ttl
	if exp, ok := claims["exp"].(float64); ok {
		expTime := time.Unix(int64(exp), 0)
		if ttl = time.Until(expTime); ttl < 0 {
			return fmt.Errorf("token already expired")
		}
	}

	// Store token with claims
	key := s.tokenKey(token)
	if err := s.client.Set(ctx, key, claimsJSON, ttl).Err(); err != nil {
		return fmt.Errorf("failed to store token: %w", err)
	}

	return nil
}

// Get retrieves token claims from Redis
func (s *RedisTokenStore) Get(ctx context.Context, token string) (map[string]interface{}, error) {
	// Get token claims
	key := s.tokenKey(token)
	claimsJSON, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, fmt.Errorf("token not found")
		}
		return nil, fmt.Errorf("failed to get token: %w", err)
	}

	// Parse claims
	var claims map[string]interface{}
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		return nil, fmt.Errorf("failed to unmarshal claims: %w", err)
	}

	return claims, nil
}

// Delete removes a token and marks it as revoked
func (s *RedisTokenStore) Delete(ctx context.Context, token string) error {
	// Execute in a transaction
	pipe := s.client.Pipeline()

	// Remove token
	tokenKey := s.tokenKey(token)
	pipe.Del(ctx, tokenKey)

	// Mark as revoked
	revokedKey := s.revokedKey(token)
	pipe.Set(ctx, revokedKey, "1", s.ttl)

	// Execute transaction
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("failed to revoke token: %w", err)
	}

	return nil
}

// IsRevoked checks if a token has been revoked
func (s *RedisTokenStore) IsRevoked(ctx context.Context, token string) (bool, error) {
	key := s.revokedKey(token)
	exists, err := s.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("failed to check revocation: %w", err)
	}
	return exists > 0, nil
}

// CleanupExpired removes expired tokens and revocations
func (s *RedisTokenStore) CleanupExpired(ctx context.Context) error {
	// Redis automatically removes expired keys, but we can force cleanup
	if err := s.client.Do(ctx, "SCAN", "0", "MATCH", tokenPrefix+"*").Err(); err != nil {
		return fmt.Errorf("failed to cleanup expired tokens: %w", err)
	}
	if err := s.client.Do(ctx, "SCAN", "0", "MATCH", revokedPrefix+"*").Err(); err != nil {
		return fmt.Errorf("failed to cleanup expired revocations: %w", err)
	}
	return nil
}

// Helper functions to generate Redis keys
func (s *RedisTokenStore) tokenKey(token string) string {
	return tokenPrefix + token
}

func (s *RedisTokenStore) revokedKey(token string) string {
	return revokedPrefix + token
}

// Metrics returns store metrics
func (s *RedisTokenStore) Metrics(ctx context.Context) (map[string]int64, error) {
	pipe := s.client.Pipeline()

	// Count active tokens
	tokenCount := pipe.Do(ctx, "SCAN", "0", "MATCH", tokenPrefix+"*", "COUNT")
	
	// Count revoked tokens
	revokedCount := pipe.Do(ctx, "SCAN", "0", "MATCH", revokedPrefix+"*", "COUNT")

	// Execute pipeline
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("failed to get metrics: %w", err)
	}

	// Parse results
	metrics := map[string]int64{
		"active_tokens":  tokenCount.Val().(int64),
		"revoked_tokens": revokedCount.Val().(int64),
	}

	return metrics, nil
}

// Health checks Redis connection
func (s *RedisTokenStore) Health(ctx context.Context) error {
	if err := s.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis health check failed: %w", err)
	}
	return nil
}

// Close closes the Redis connection
func (s *RedisTokenStore) Close() error {
	return s.client.Close()
}