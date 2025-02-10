package redis

import (
    "context"
    "encoding/json"
    "fmt"
    "strings"
    "time"

    "github.com/redis/go-redis/v9"
)

// QueryOptimizer provides optimized Redis query operations
type QueryOptimizer struct {
    client *redis.Client
}

// NewQueryOptimizer creates a new query optimizer
func NewQueryOptimizer(client *redis.Client) *QueryOptimizer {
    return &QueryOptimizer{
        client: client,
    }
}

// BatchGet retrieves multiple keys in a single operation
func (o *QueryOptimizer) BatchGet(ctx context.Context, keys []string) (map[string][]byte, error) {
    if len(keys) == 0 {
        return make(map[string][]byte), nil
    }

    pipe := o.client.Pipeline()
    cmds := make(map[string]*redis.StringCmd, len(keys))

    for _, key := range keys {
        cmds[key] = pipe.Get(ctx, key)
    }

    _, err := pipe.Exec(ctx)
    if err != nil && err != redis.Nil {
        return nil, fmt.Errorf("failed to execute batch get: %w", err)
    }

    result := make(map[string][]byte)
    for key, cmd := range cmds {
        val, err := cmd.Bytes()
        if err == nil {
            result[key] = val
        }
    }

    return result, nil
}

// BatchSet stores multiple key-value pairs in a single operation
func (o *QueryOptimizer) BatchSet(ctx context.Context, items map[string]interface{}, expiration time.Duration) error {
    if len(items) == 0 {
        return nil
    }

    pipe := o.client.Pipeline()

    for key, value := range items {
        data, err := json.Marshal(value)
        if err != nil {
            return fmt.Errorf("failed to marshal value for key %s: %w", key, err)
        }
        pipe.Set(ctx, key, data, expiration)
    }

    _, err := pipe.Exec(ctx)
    return err
}

// BatchDelete removes multiple keys in a single operation
func (o *QueryOptimizer) BatchDelete(ctx context.Context, keys []string) error {
    if len(keys) == 0 {
        return nil
    }

    return o.client.Del(ctx, keys...).Err()
}

// ScanKeys efficiently iterates over keys matching a pattern
func (o *QueryOptimizer) ScanKeys(ctx context.Context, pattern string, callback func(keys []string) error) error {
    var cursor uint64
    var err error
    var keys []string

    for {
        keys, cursor, err = o.client.Scan(ctx, cursor, pattern, 100).Result()
        if err != nil {
            return fmt.Errorf("failed to scan keys: %w", err)
        }

        if len(keys) > 0 {
            if err := callback(keys); err != nil {
                return err
            }
        }

        if cursor == 0 {
            break
        }
    }

    return nil
}

// BatchHashGet retrieves multiple hash fields in a single operation
func (o *QueryOptimizer) BatchHashGet(ctx context.Context, key string, fields []string) (map[string]string, error) {
    if len(fields) == 0 {
        return make(map[string]string), nil
    }

    result, err := o.client.HMGet(ctx, key, fields...).Result()
    if err != nil {
        return nil, fmt.Errorf("failed to get hash fields: %w", err)
    }

    values := make(map[string]string)
    for i, field := range fields {
        if result[i] != nil {
            values[field] = result[i].(string)
        }
    }

    return values, nil
}

// BatchHashSet stores multiple hash fields in a single operation
func (o *QueryOptimizer) BatchHashSet(ctx context.Context, key string, fields map[string]interface{}) error {
    if len(fields) == 0 {
        return nil
    }

    return o.client.HMSet(ctx, key, fields).Err()
}

// SearchSortedSet searches a sorted set with optimization
func (o *QueryOptimizer) SearchSortedSet(ctx context.Context, key string, min, max string, offset, count int64) ([]string, error) {
    return o.client.ZRangeByScore(ctx, key, &redis.ZRangeBy{
        Min:    min,
        Max:    max,
        Offset: offset,
        Count:  count,
    }).Result()
}

// OptimizedTokenSearch performs an optimized token search
func (o *QueryOptimizer) OptimizedTokenSearch(ctx context.Context, pattern string, limit int64) ([]TokenDetails, error) {
    var tokens []TokenDetails
    var processedCount int64

    err := o.ScanKeys(ctx, pattern, func(keys []string) error {
        if processedCount >= limit {
            return nil
        }

        values, err := o.BatchGet(ctx, keys)
        if err != nil {
            return err
        }

        for _, data := range values {
            if processedCount >= limit {
                break
            }

            var token TokenDetails
            if err := json.Unmarshal(data, &token); err != nil {
                continue
            }

            tokens = append(tokens, token)
            processedCount++
        }

        return nil
    })

    if err != nil {
        return nil, fmt.Errorf("failed to search tokens: %w", err)
    }

    return tokens, nil
}

// OptimizedUserTokens efficiently retrieves all tokens for a user
func (o *QueryOptimizer) OptimizedUserTokens(ctx context.Context, userID string) ([]TokenDetails, error) {
    pattern := fmt.Sprintf("token:*:user:%s", userID)
    return o.OptimizedTokenSearch(ctx, pattern, 100)
}

// OptimizedTokenRevocation efficiently handles token revocation
func (o *QueryOptimizer) OptimizedTokenRevocation(ctx context.Context, token string, userID string) error {
    pipe := o.client.Pipeline()

    // Mark token as revoked
    revokedKey := fmt.Sprintf("revoked:%s", token)
    pipe.Set(ctx, revokedKey, "1", 24*time.Hour)

    // Remove from user's active tokens
    userTokensKey := fmt.Sprintf("user_tokens:%s", userID)
    pipe.SRem(ctx, userTokensKey, token)

    // Execute operations
    _, err := pipe.Exec(ctx)
    return err
}

// OptimizedTokenCleanup efficiently cleans up expired tokens
func (o *QueryOptimizer) OptimizedTokenCleanup(ctx context.Context) error {
    now := time.Now()
    pattern := "token:*"

    return o.ScanKeys(ctx, pattern, func(keys []string) error {
        values, err := o.BatchGet(ctx, keys)
        if err != nil {
            return err
        }

        var expiredKeys []string
        for key, data := range values {
            var token TokenDetails
            if err := json.Unmarshal(data, &token); err != nil {
                continue
            }

            if token.ExpiresAt.Before(now) {
                expiredKeys = append(expiredKeys, key)
            }
        }

        if len(expiredKeys) > 0 {
            return o.BatchDelete(ctx, expiredKeys)
        }

        return nil
    })
}