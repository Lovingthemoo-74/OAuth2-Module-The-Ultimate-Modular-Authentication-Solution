package cache

import (
    "context"
    "fmt"
    "time"

    "github.com/company/oauth2-module/oauth2/core"
    "github.com/company/oauth2-module/oauth2/storage/redis"
)

const (
    tokenCachePrefix = "token_cache"
    tokenExpiration = 15 * time.Minute
)

// TokenCache implements token caching
type TokenCache struct {
    cache *Cache
}

// NewTokenCache creates a new token cache instance
func NewTokenCache(cache *Cache) *TokenCache {
    return &TokenCache{
        cache: cache,
    }
}

// StoreToken caches a token and its details
func (tc *TokenCache) StoreToken(ctx context.Context, token string, details *redis.TokenDetails) error {
    key := fmt.Sprintf("token:%s", token)
    return tc.cache.Set(ctx, key, details, tokenExpiration)
}

// GetToken retrieves token details from cache
func (tc *TokenCache) GetToken(ctx context.Context, token string) (*redis.TokenDetails, error) {
    key := fmt.Sprintf("token:%s", token)
    var details redis.TokenDetails
    err := tc.cache.Get(ctx, key, &details)
    if err != nil {
        return nil, err
    }
    return &details, nil
}

// InvalidateToken removes a token from cache
func (tc *TokenCache) InvalidateToken(ctx context.Context, token string) error {
    key := fmt.Sprintf("token:%s", token)
    return tc.cache.Delete(ctx, key)
}

// StoreUserTokens caches all tokens for a user
func (tc *TokenCache) StoreUserTokens(ctx context.Context, userID string, tokens []string) error {
    key := fmt.Sprintf("user_tokens:%s", userID)
    return tc.cache.Set(ctx, key, tokens, tokenExpiration)
}

// GetUserTokens retrieves all tokens for a user from cache
func (tc *TokenCache) GetUserTokens(ctx context.Context, userID string) ([]string, error) {
    key := fmt.Sprintf("user_tokens:%s", userID)
    var tokens []string
    err := tc.cache.Get(ctx, key, &tokens)
    if err != nil {
        return nil, err
    }
    return tokens, nil
}

// InvalidateUserTokens removes all cached tokens for a user
func (tc *TokenCache) InvalidateUserTokens(ctx context.Context, userID string) error {
    key := fmt.Sprintf("user_tokens:%s", userID)
    return tc.cache.Delete(ctx, key)
}

// StoreAuthCode caches an authorization code
func (tc *TokenCache) StoreAuthCode(ctx context.Context, code string, request *core.AuthorizationRequest) error {
    key := fmt.Sprintf("auth_code:%s", code)
    return tc.cache.Set(ctx, key, request, 10*time.Minute) // Auth codes have shorter expiration
}

// GetAuthCode retrieves an authorization code from cache
func (tc *TokenCache) GetAuthCode(ctx context.Context, code string) (*core.AuthorizationRequest, error) {
    key := fmt.Sprintf("auth_code:%s", code)
    var request core.AuthorizationRequest
    err := tc.cache.Get(ctx, key, &request)
    if err != nil {
        return nil, err
    }
    return &request, nil
}

// InvalidateAuthCode removes an authorization code from cache
func (tc *TokenCache) InvalidateAuthCode(ctx context.Context, code string) error {
    key := fmt.Sprintf("auth_code:%s", code)
    return tc.cache.Delete(ctx, key)
}

// StoreTokenRevocation caches token revocation status
func (tc *TokenCache) StoreTokenRevocation(ctx context.Context, token string, revoked bool) error {
    key := fmt.Sprintf("revoked:%s", token)
    return tc.cache.Set(ctx, key, revoked, tokenExpiration)
}

// IsTokenRevoked checks if a token is revoked from cache
func (tc *TokenCache) IsTokenRevoked(ctx context.Context, token string) (bool, error) {
    key := fmt.Sprintf("revoked:%s", token)
    var revoked bool
    err := tc.cache.Get(ctx, key, &revoked)
    if err != nil {
        return false, err
    }
    return revoked, nil
}

// PreloadTokens caches multiple tokens and their details
func (tc *TokenCache) PreloadTokens(ctx context.Context, tokens map[string]*redis.TokenDetails) error {
    items := make(map[string]interface{}, len(tokens))
    for token, details := range tokens {
        key := fmt.Sprintf("token:%s", token)
        items[key] = details
    }
    return tc.cache.SetMulti(ctx, items, tokenExpiration)
}

// ClearTokenCache removes all token-related cache entries
func (tc *TokenCache) ClearTokenCache(ctx context.Context) error {
    return tc.cache.Clear(ctx)
}

// RefreshTokenExpiration extends the expiration of a cached token
func (tc *TokenCache) RefreshTokenExpiration(ctx context.Context, token string) error {
    details, err := tc.GetToken(ctx, token)
    if err != nil {
        return err
    }
    return tc.StoreToken(ctx, token, details)
}