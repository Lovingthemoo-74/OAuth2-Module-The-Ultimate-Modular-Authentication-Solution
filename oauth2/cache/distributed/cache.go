package distributed

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/go-redis/redis/v8"
    "github.com/vmihailenco/msgpack/v5"
)

// Cache represents a distributed cache
type Cache struct {
    redis      *redis.Client
    prefix     string
    expiration time.Duration
}

// Config represents cache configuration
type Config struct {
    Prefix     string        `json:"prefix"`
    Expiration time.Duration `json:"expiration"`
}

// NewCache creates a new distributed cache
func NewCache(redis *redis.Client, config Config) *Cache {
    return &Cache{
        redis:      redis,
        prefix:     config.Prefix,
        expiration: config.Expiration,
    }
}

// Set stores a value in the cache
func (c *Cache) Set(ctx context.Context, key string, value interface{}, expiration ...time.Duration) error {
    exp := c.expiration
    if len(expiration) > 0 {
        exp = expiration[0]
    }

    // Use MessagePack for efficient serialization
    data, err := msgpack.Marshal(value)
    if err != nil {
        return fmt.Errorf("failed to marshal value: %w", err)
    }

    fullKey := c.buildKey(key)
    return c.redis.Set(ctx, fullKey, data, exp).Err()
}

// Get retrieves a value from the cache
func (c *Cache) Get(ctx context.Context, key string, value interface{}) error {
    fullKey := c.buildKey(key)
    data, err := c.redis.Get(ctx, fullKey).Bytes()
    if err != nil {
        if err == redis.Nil {
            return ErrNotFound
        }
        return fmt.Errorf("failed to get value: %w", err)
    }

    if err := msgpack.Unmarshal(data, value); err != nil {
        return fmt.Errorf("failed to unmarshal value: %w", err)
    }

    return nil
}

// Delete removes a value from the cache
func (c *Cache) Delete(ctx context.Context, key string) error {
    fullKey := c.buildKey(key)
    return c.redis.Del(ctx, fullKey).Err()
}

// SetMulti stores multiple values in the cache
func (c *Cache) SetMulti(ctx context.Context, items map[string]interface{}, expiration ...time.Duration) error {
    exp := c.expiration
    if len(expiration) > 0 {
        exp = expiration[0]
    }

    pipe := c.redis.Pipeline()
    for key, value := range items {
        data, err := msgpack.Marshal(value)
        if err != nil {
            return fmt.Errorf("failed to marshal value for key %s: %w", key, err)
        }

        fullKey := c.buildKey(key)
        pipe.Set(ctx, fullKey, data, exp)
    }

    _, err := pipe.Exec(ctx)
    return err
}

// GetMulti retrieves multiple values from the cache
func (c *Cache) GetMulti(ctx context.Context, keys []string) (map[string][]byte, error) {
    fullKeys := make([]string, len(keys))
    for i, key := range keys {
        fullKeys[i] = c.buildKey(key)
    }

    pipe := c.redis.Pipeline()
    cmds := make([]*redis.StringCmd, len(fullKeys))
    for i, key := range fullKeys {
        cmds[i] = pipe.Get(ctx, key)
    }

    _, err := pipe.Exec(ctx)
    if err != nil && err != redis.Nil {
        return nil, fmt.Errorf("failed to get multiple values: %w", err)
    }

    result := make(map[string][]byte)
    for i, cmd := range cmds {
        data, err := cmd.Bytes()
        if err == nil {
            result[keys[i]] = data
        }
    }

    return result, nil
}

// Increment atomically increments a counter
func (c *Cache) Increment(ctx context.Context, key string, value int64) (int64, error) {
    fullKey := c.buildKey(key)
    return c.redis.IncrBy(ctx, fullKey, value).Result()
}

// Decrement atomically decrements a counter
func (c *Cache) Decrement(ctx context.Context, key string, value int64) (int64, error) {
    fullKey := c.buildKey(key)
    return c.redis.DecrBy(ctx, fullKey, value).Result()
}

// Lock acquires a distributed lock
func (c *Cache) Lock(ctx context.Context, key string, expiration time.Duration) (bool, error) {
    fullKey := c.buildKey(fmt.Sprintf("lock:%s", key))
    return c.redis.SetNX(ctx, fullKey, "1", expiration).Result()
}

// Unlock releases a distributed lock
func (c *Cache) Unlock(ctx context.Context, key string) error {
    fullKey := c.buildKey(fmt.Sprintf("lock:%s", key))
    return c.redis.Del(ctx, fullKey).Err()
}

// Clear removes all keys with the cache prefix
func (c *Cache) Clear(ctx context.Context) error {
    pattern := c.buildKey("*")
    iter := c.redis.Scan(ctx, 0, pattern, 0).Iterator()

    var keys []string
    for iter.Next(ctx) {
        keys = append(keys, iter.Val())
        if len(keys) >= 1000 {
            if err := c.redis.Del(ctx, keys...).Err(); err != nil {
                return err
            }
            keys = keys[:0]
        }
    }

    if len(keys) > 0 {
        return c.redis.Del(ctx, keys...).Err()
    }

    return iter.Err()
}

// buildKey creates a full key with prefix
func (c *Cache) buildKey(key string) string {
    return fmt.Sprintf("%s:%s", c.prefix, key)
}

// Errors
var (
    ErrNotFound = fmt.Errorf("key not found in cache")
)

// Example usage:
//
// redis := redis.NewClient(&redis.Options{
//     Addr: "localhost:6379",
// })
//
// cache := NewCache(redis, Config{
//     Prefix:     "oauth2",
//     Expiration: 24 * time.Hour,
// })
//
// // Store a value
// user := &User{ID: "123", Name: "John"}
// err := cache.Set(ctx, "user:123", user)
//
// // Retrieve a value
// var storedUser User
// err = cache.Get(ctx, "user:123", &storedUser)
//
// // Store multiple values
// users := map[string]interface{}{
//     "user:123": user1,
//     "user:456": user2,
// }
// err = cache.SetMulti(ctx, users)
//
// // Use distributed lock
// locked, err := cache.Lock(ctx, "task:123", 30*time.Second)
// if locked {
//     defer cache.Unlock(ctx, "task:123")
//     // Do work
// }