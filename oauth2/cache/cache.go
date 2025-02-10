package cache

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/redis/go-redis/v9"
)

const (
    defaultExpiration = 15 * time.Minute
    cleanupInterval  = 1 * time.Hour
)

// Cache represents a caching layer
type Cache struct {
    client *redis.Client
    prefix string
}

// Config holds cache configuration
type Config struct {
    Prefix     string
    Expiration time.Duration
}

// NewCache creates a new cache instance
func NewCache(client *redis.Client, config Config) *Cache {
    if config.Expiration == 0 {
        config.Expiration = defaultExpiration
    }

    return &Cache{
        client: client,
        prefix: config.Prefix,
    }
}

// Set stores a value in the cache
func (c *Cache) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
    data, err := json.Marshal(value)
    if err != nil {
        return fmt.Errorf("failed to marshal value: %w", err)
    }

    key = c.prefixKey(key)
    return c.client.Set(ctx, key, data, expiration).Err()
}

// Get retrieves a value from the cache
func (c *Cache) Get(ctx context.Context, key string, value interface{}) error {
    key = c.prefixKey(key)
    data, err := c.client.Get(ctx, key).Bytes()
    if err != nil {
        if err == redis.Nil {
            return nil
        }
        return fmt.Errorf("failed to get value: %w", err)
    }

    return json.Unmarshal(data, value)
}

// Delete removes a value from the cache
func (c *Cache) Delete(ctx context.Context, key string) error {
    key = c.prefixKey(key)
    return c.client.Del(ctx, key).Err()
}

// Clear removes all values with the cache prefix
func (c *Cache) Clear(ctx context.Context) error {
    pattern := c.prefixKey("*")
    iter := c.client.Scan(ctx, 0, pattern, 0).Iterator()

    var keys []string
    for iter.Next(ctx) {
        keys = append(keys, iter.Val())
    }

    if err := iter.Err(); err != nil {
        return fmt.Errorf("failed to scan keys: %w", err)
    }

    if len(keys) > 0 {
        return c.client.Del(ctx, keys...).Err()
    }

    return nil
}

// SetMulti stores multiple values in the cache
func (c *Cache) SetMulti(ctx context.Context, items map[string]interface{}, expiration time.Duration) error {
    pipe := c.client.Pipeline()

    for key, value := range items {
        data, err := json.Marshal(value)
        if err != nil {
            return fmt.Errorf("failed to marshal value for key %s: %w", key, err)
        }

        key = c.prefixKey(key)
        pipe.Set(ctx, key, data, expiration)
    }

    _, err := pipe.Exec(ctx)
    return err
}

// GetMulti retrieves multiple values from the cache
func (c *Cache) GetMulti(ctx context.Context, keys []string) (map[string][]byte, error) {
    prefixedKeys := make([]string, len(keys))
    for i, key := range keys {
        prefixedKeys[i] = c.prefixKey(key)
    }

    pipe := c.client.Pipeline()
    cmds := make(map[string]*redis.StringCmd, len(keys))

    for i, key := range prefixedKeys {
        cmds[keys[i]] = pipe.Get(ctx, key)
    }

    _, err := pipe.Exec(ctx)
    if err != nil && err != redis.Nil {
        return nil, fmt.Errorf("failed to execute pipeline: %w", err)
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

// Exists checks if a key exists in the cache
func (c *Cache) Exists(ctx context.Context, key string) (bool, error) {
    key = c.prefixKey(key)
    exists, err := c.client.Exists(ctx, key).Result()
    if err != nil {
        return false, fmt.Errorf("failed to check key existence: %w", err)
    }
    return exists > 0, nil
}

// TTL gets the remaining time to live of a key
func (c *Cache) TTL(ctx context.Context, key string) (time.Duration, error) {
    key = c.prefixKey(key)
    ttl, err := c.client.TTL(ctx, key).Result()
    if err != nil {
        return 0, fmt.Errorf("failed to get TTL: %w", err)
    }
    return ttl, nil
}

// Increment atomically increments a key by 1
func (c *Cache) Increment(ctx context.Context, key string) (int64, error) {
    key = c.prefixKey(key)
    return c.client.Incr(ctx, key).Result()
}

// IncrementBy atomically increments a key by the given amount
func (c *Cache) IncrementBy(ctx context.Context, key string, value int64) (int64, error) {
    key = c.prefixKey(key)
    return c.client.IncrBy(ctx, key, value).Result()
}

// prefixKey adds the cache prefix to a key
func (c *Cache) prefixKey(key string) string {
    return fmt.Sprintf("%s:%s", c.prefix, key)
}