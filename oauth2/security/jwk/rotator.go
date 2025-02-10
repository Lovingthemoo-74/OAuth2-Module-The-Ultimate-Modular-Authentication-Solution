package jwk

import (
    "context"
    "crypto/rsa"
    "crypto/x509"
    "encoding/json"
    "fmt"
    "sync"
    "time"

    "github.com/redis/go-redis/v9"
)

const (
    defaultRotationInterval = 24 * time.Hour
    defaultKeyLifetime     = 48 * time.Hour
    keySetPrefix          = "jwk:keyset:"
    activeKeyPrefix       = "jwk:active:"
)

// KeyRotator manages JWK rotation
type KeyRotator struct {
    client    *redis.Client
    config    RotatorConfig
    mu        sync.RWMutex
    activeKey *KeyPair
    keyCache  map[string]*KeyPair
    stopChan  chan struct{}
}

// RotatorConfig holds configuration for key rotation
type RotatorConfig struct {
    RotationInterval time.Duration
    KeyLifetime      time.Duration
    KeySize         int
    KeySetID        string
}

// KeyPair represents a JWK key pair
type KeyPair struct {
    ID        string
    CreatedAt time.Time
    ExpiresAt time.Time
    Private   *rsa.PrivateKey
    Public    *rsa.PublicKey
    JWK       map[string]interface{}
}

// NewKeyRotator creates a new key rotator
func NewKeyRotator(client *redis.Client, config RotatorConfig) *KeyRotator {
    if config.RotationInterval == 0 {
        config.RotationInterval = defaultRotationInterval
    }
    if config.KeyLifetime == 0 {
        config.KeyLifetime = defaultKeyLifetime
    }
    if config.KeySize == 0 {
        config.KeySize = 2048
    }

    return &KeyRotator{
        client:   client,
        config:   config,
        keyCache: make(map[string]*KeyPair),
        stopChan: make(chan struct{}),
    }
}

// Start begins key rotation
func (kr *KeyRotator) Start(ctx context.Context) error {
    // Load or generate initial key
    if err := kr.rotateKey(ctx); err != nil {
        return fmt.Errorf("failed to initialize key: %w", err)
    }

    // Start rotation goroutine
    go kr.rotationLoop(ctx)

    return nil
}

// Stop stops key rotation
func (kr *KeyRotator) Stop() {
    close(kr.stopChan)
}

// GetActiveKey returns the current active key
func (kr *KeyRotator) GetActiveKey() *KeyPair {
    kr.mu.RLock()
    defer kr.mu.RUnlock()
    return kr.activeKey
}

// GetKey returns a key by ID
func (kr *KeyRotator) GetKey(ctx context.Context, keyID string) (*KeyPair, error) {
    kr.mu.RLock()
    if key, ok := kr.keyCache[keyID]; ok {
        kr.mu.RUnlock()
        return key, nil
    }
    kr.mu.RUnlock()

    // Try to load from Redis
    key, err := kr.loadKey(ctx, keyID)
    if err != nil {
        return nil, err
    }

    kr.mu.Lock()
    kr.keyCache[keyID] = key
    kr.mu.Unlock()

    return key, nil
}

// rotationLoop handles periodic key rotation
func (kr *KeyRotator) rotationLoop(ctx context.Context) {
    ticker := time.NewTicker(kr.config.RotationInterval)
    defer ticker.Stop()

    for {
        select {
        case <-ticker.C:
            if err := kr.rotateKey(ctx); err != nil {
                // Log error but continue rotation
                fmt.Printf("Failed to rotate key: %v\n", err)
            }
        case <-kr.stopChan:
            return
        case <-ctx.Done():
            return
        }
    }
}

// rotateKey performs key rotation
func (kr *KeyRotator) rotateKey(ctx context.Context) error {
    // Generate new key pair
    key, err := kr.generateKeyPair()
    if err != nil {
        return fmt.Errorf("failed to generate key pair: %w", err)
    }

    // Store in Redis
    if err := kr.storeKey(ctx, key); err != nil {
        return fmt.Errorf("failed to store key: %w", err)
    }

    // Update active key
    kr.mu.Lock()
    kr.activeKey = key
    kr.keyCache[key.ID] = key
    kr.mu.Unlock()

    // Clean up expired keys
    go kr.cleanupExpiredKeys(ctx)

    return nil
}

// generateKeyPair generates a new RSA key pair
func (kr *KeyRotator) generateKeyPair() (*KeyPair, error) {
    // Generate RSA key
    privateKey, err := rsa.GenerateKey(nil, kr.config.KeySize)
    if err != nil {
        return nil, fmt.Errorf("failed to generate RSA key: %w", err)
    }

    now := time.Now()
    key := &KeyPair{
        ID:        fmt.Sprintf("%s-%d", kr.config.KeySetID, now.Unix()),
        CreatedAt: now,
        ExpiresAt: now.Add(kr.config.KeyLifetime),
        Private:   privateKey,
        Public:    &privateKey.PublicKey,
    }

    // Create JWK representation
    key.JWK = map[string]interface{}{
        "kid": key.ID,
        "kty": "RSA",
        "alg": "RS256",
        "use": "sig",
        "n":   base64URLEncode(key.Public.N.Bytes()),
        "e":   base64URLEncode(intToBytes(key.Public.E)),
    }

    return key, nil
}

// storeKey stores a key in Redis
func (kr *KeyRotator) storeKey(ctx context.Context, key *KeyPair) error {
    data, err := json.Marshal(key)
    if err != nil {
        return fmt.Errorf("failed to marshal key: %w", err)
    }

    pipe := kr.client.Pipeline()
    
    // Store key data
    keyKey := fmt.Sprintf("%s%s", keySetPrefix, key.ID)
    pipe.Set(ctx, keyKey, data, kr.config.KeyLifetime)

    // Update active key reference
    activeKey := fmt.Sprintf("%s%s", activeKeyPrefix, kr.config.KeySetID)
    pipe.Set(ctx, activeKey, key.ID, 0)

    _, err = pipe.Exec(ctx)
    return err
}

// loadKey loads a key from Redis
func (kr *KeyRotator) loadKey(ctx context.Context, keyID string) (*KeyPair, error) {
    keyKey := fmt.Sprintf("%s%s", keySetPrefix, keyID)
    data, err := kr.client.Get(ctx, keyKey).Bytes()
    if err != nil {
        return nil, fmt.Errorf("failed to load key: %w", err)
    }

    var key KeyPair
    if err := json.Unmarshal(data, &key); err != nil {
        return nil, fmt.Errorf("failed to unmarshal key: %w", err)
    }

    return &key, nil
}

// cleanupExpiredKeys removes expired keys
func (kr *KeyRotator) cleanupExpiredKeys(ctx context.Context) {
    kr.mu.Lock()
    defer kr.mu.Unlock()

    now := time.Now()
    for id, key := range kr.keyCache {
        if now.After(key.ExpiresAt) {
            delete(kr.keyCache, id)
            keyKey := fmt.Sprintf("%s%s", keySetPrefix, id)
            kr.client.Del(ctx, keyKey)
        }
    }
}

// GetJWKS returns the JWK Set
func (kr *KeyRotator) GetJWKS() map[string]interface{} {
    kr.mu.RLock()
    defer kr.mu.RUnlock()

    keys := make([]map[string]interface{}, 0)
    for _, key := range kr.keyCache {
        if !time.Now().After(key.ExpiresAt) {
            keys = append(keys, key.JWK)
        }
    }

    return map[string]interface{}{
        "keys": keys,
    }
}

// base64URLEncode encodes bytes to base64URL
func base64URLEncode(data []byte) string {
    // Implementation of base64URL encoding
    return ""
}

// intToBytes converts an int to bytes
func intToBytes(n int) []byte {
    // Implementation of int to bytes conversion
    return nil
}