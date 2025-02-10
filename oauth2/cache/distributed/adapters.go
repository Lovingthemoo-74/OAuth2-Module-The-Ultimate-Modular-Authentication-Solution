package distributed

import (
    "context"
    "fmt"
    "time"

    "github.com/company/oauth2-module/oauth2/storage"
)

// TokenCache handles caching for OAuth2 tokens
type TokenCache struct {
    cache *Cache
}

// NewTokenCache creates a new token cache
func NewTokenCache(cache *Cache) *TokenCache {
    return &TokenCache{cache: cache}
}

// GetToken retrieves a token from cache
func (c *TokenCache) GetToken(ctx context.Context, id string) (*storage.Token, error) {
    var token storage.Token
    err := c.cache.Get(ctx, fmt.Sprintf("token:%s", id), &token)
    if err != nil {
        return nil, err
    }
    return &token, nil
}

// SetToken stores a token in cache
func (c *TokenCache) SetToken(ctx context.Context, token *storage.Token) error {
    // Calculate remaining time until expiration
    expiration := time.Until(token.ExpiresAt)
    if expiration <= 0 {
        return nil // Don't cache expired tokens
    }

    return c.cache.Set(ctx, fmt.Sprintf("token:%s", token.ID), token, expiration)
}

// DeleteToken removes a token from cache
func (c *TokenCache) DeleteToken(ctx context.Context, id string) error {
    return c.cache.Delete(ctx, fmt.Sprintf("token:%s", id))
}

// UserCache handles caching for users
type UserCache struct {
    cache *Cache
}

// NewUserCache creates a new user cache
func NewUserCache(cache *Cache) *UserCache {
    return &UserCache{cache: cache}
}

// GetUser retrieves a user from cache
func (c *UserCache) GetUser(ctx context.Context, id string) (*storage.User, error) {
    var user storage.User
    err := c.cache.Get(ctx, fmt.Sprintf("user:%s", id), &user)
    if err != nil {
        return nil, err
    }
    return &user, nil
}

// SetUser stores a user in cache
func (c *UserCache) SetUser(ctx context.Context, user *storage.User) error {
    return c.cache.Set(ctx, fmt.Sprintf("user:%s", user.ID), user)
}

// DeleteUser removes a user from cache
func (c *UserCache) DeleteUser(ctx context.Context, id string) error {
    return c.cache.Delete(ctx, fmt.Sprintf("user:%s", id))
}

// ClientCache handles caching for OAuth2 clients
type ClientCache struct {
    cache *Cache
}

// NewClientCache creates a new client cache
func NewClientCache(cache *Cache) *ClientCache {
    return &ClientCache{cache: cache}
}

// GetClient retrieves a client from cache
func (c *ClientCache) GetClient(ctx context.Context, id string) (*storage.Client, error) {
    var client storage.Client
    err := c.cache.Get(ctx, fmt.Sprintf("client:%s", id), &client)
    if err != nil {
        return nil, err
    }
    return &client, nil
}

// SetClient stores a client in cache
func (c *ClientCache) SetClient(ctx context.Context, client *storage.Client) error {
    return c.cache.Set(ctx, fmt.Sprintf("client:%s", client.ID), client)
}

// DeleteClient removes a client from cache
func (c *ClientCache) DeleteClient(ctx context.Context, id string) error {
    return c.cache.Delete(ctx, fmt.Sprintf("client:%s", id))
}

// RateLimitCache handles rate limiting data
type RateLimitCache struct {
    cache *Cache
}

// NewRateLimitCache creates a new rate limit cache
func NewRateLimitCache(cache *Cache) *RateLimitCache {
    return &RateLimitCache{cache: cache}
}

// Increment increments the counter for a key
func (c *RateLimitCache) Increment(ctx context.Context, key string, window time.Duration) (int64, error) {
    fullKey := fmt.Sprintf("ratelimit:%s", key)
    
    // Use pipeline to ensure atomic operations
    pipe := c.cache.redis.Pipeline()
    incr := pipe.IncrBy(ctx, fullKey, 1)
    pipe.Expire(ctx, fullKey, window)
    
    _, err := pipe.Exec(ctx)
    if err != nil {
        return 0, err
    }
    
    return incr.Val(), nil
}

// Reset resets the counter for a key
func (c *RateLimitCache) Reset(ctx context.Context, key string) error {
    return c.cache.Delete(ctx, fmt.Sprintf("ratelimit:%s", key))
}

// SessionCache handles session data
type SessionCache struct {
    cache *Cache
}

// NewSessionCache creates a new session cache
func NewSessionCache(cache *Cache) *SessionCache {
    return &SessionCache{cache: cache}
}

// GetSession retrieves a session from cache
func (c *SessionCache) GetSession(ctx context.Context, id string) (map[string]interface{}, error) {
    var session map[string]interface{}
    err := c.cache.Get(ctx, fmt.Sprintf("session:%s", id), &session)
    if err != nil {
        return nil, err
    }
    return session, nil
}

// SetSession stores a session in cache
func (c *SessionCache) SetSession(ctx context.Context, id string, data map[string]interface{}, expiration time.Duration) error {
    return c.cache.Set(ctx, fmt.Sprintf("session:%s", id), data, expiration)
}

// DeleteSession removes a session from cache
func (c *SessionCache) DeleteSession(ctx context.Context, id string) error {
    return c.cache.Delete(ctx, fmt.Sprintf("session:%s", id))
}

// Example usage:
//
// redis := redis.NewClient(&redis.Options{
//     Addr: "localhost:6379",
// })
//
// baseCache := NewCache(redis, Config{
//     Prefix:     "oauth2",
//     Expiration: 24 * time.Hour,
// })
//
// tokenCache := NewTokenCache(baseCache)
// userCache := NewUserCache(baseCache)
// clientCache := NewClientCache(baseCache)
// rateLimitCache := NewRateLimitCache(baseCache)
// sessionCache := NewSessionCache(baseCache)
//
// // Cache a token
// token := &storage.Token{ID: "123", UserID: "456"}
// err := tokenCache.SetToken(ctx, token)
//
// // Get cached token
// cachedToken, err := tokenCache.GetToken(ctx, "123")
//
// // Rate limiting
// count, err := rateLimitCache.Increment(ctx, "api:user:456", time.Hour)
// if count > limit {
//     // Rate limit exceeded
// }