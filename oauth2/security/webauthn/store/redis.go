package store

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/go-webauthn/webauthn/webauthn"
    "github.com/redis/go-redis/v9"
)

const (
    credentialPrefix = "webauthn:credential:"
    userPrefix      = "webauthn:user:"
)

// RedisCredentialStore implements CredentialStore using Redis
type RedisCredentialStore struct {
    client *redis.Client
}

// NewRedisCredentialStore creates a new Redis-backed credential store
func NewRedisCredentialStore(client *redis.Client) *RedisCredentialStore {
    return &RedisCredentialStore{client: client}
}

// StoreCredential stores a WebAuthn credential for a user
func (s *RedisCredentialStore) StoreCredential(userID string, credential *webauthn.Credential) error {
    // Marshal credential
    data, err := json.Marshal(credential)
    if err != nil {
        return fmt.Errorf("failed to marshal credential: %w", err)
    }

    ctx := context.Background()
    pipe := s.client.Pipeline()

    // Store credential by ID
    credKey := fmt.Sprintf("%s%s", credentialPrefix, credential.ID)
    pipe.Set(ctx, credKey, data, 0)

    // Add credential ID to user's set of credentials
    userKey := fmt.Sprintf("%s%s", userPrefix, userID)
    pipe.SAdd(ctx, userKey, credential.ID)

    // Execute pipeline
    _, err = pipe.Exec(ctx)
    if err != nil {
        return fmt.Errorf("failed to store credential: %w", err)
    }

    return nil
}

// GetCredential retrieves a WebAuthn credential by ID
func (s *RedisCredentialStore) GetCredential(credentialID []byte) (*webauthn.Credential, error) {
    ctx := context.Background()
    credKey := fmt.Sprintf("%s%s", credentialPrefix, credentialID)

    data, err := s.client.Get(ctx, credKey).Bytes()
    if err != nil {
        if err == redis.Nil {
            return nil, nil
        }
        return nil, fmt.Errorf("failed to get credential: %w", err)
    }

    var credential webauthn.Credential
    if err := json.Unmarshal(data, &credential); err != nil {
        return nil, fmt.Errorf("failed to unmarshal credential: %w", err)
    }

    return &credential, nil
}

// GetCredentials retrieves all WebAuthn credentials for a user
func (s *RedisCredentialStore) GetCredentials(userID string) ([]webauthn.Credential, error) {
    ctx := context.Background()
    userKey := fmt.Sprintf("%s%s", userPrefix, userID)

    // Get all credential IDs for user
    credentialIDs, err := s.client.SMembers(ctx, userKey).Result()
    if err != nil {
        return nil, fmt.Errorf("failed to get credential IDs: %w", err)
    }

    if len(credentialIDs) == 0 {
        return []webauthn.Credential{}, nil
    }

    // Get all credentials in parallel using pipeline
    pipe := s.client.Pipeline()
    gets := make(map[string]*redis.StringCmd)

    for _, id := range credentialIDs {
        credKey := fmt.Sprintf("%s%s", credentialPrefix, id)
        gets[id] = pipe.Get(ctx, credKey)
    }

    _, err = pipe.Exec(ctx)
    if err != nil {
        return nil, fmt.Errorf("failed to get credentials: %w", err)
    }

    // Unmarshal credentials
    credentials := make([]webauthn.Credential, 0, len(credentialIDs))
    for _, id := range credentialIDs {
        data, err := gets[id].Bytes()
        if err != nil {
            if err == redis.Nil {
                continue
            }
            return nil, fmt.Errorf("failed to get credential data: %w", err)
        }

        var credential webauthn.Credential
        if err := json.Unmarshal(data, &credential); err != nil {
            return nil, fmt.Errorf("failed to unmarshal credential: %w", err)
        }

        credentials = append(credentials, credential)
    }

    return credentials, nil
}

// DeleteCredential removes a WebAuthn credential
func (s *RedisCredentialStore) DeleteCredential(credentialID []byte) error {
    ctx := context.Background()
    credKey := fmt.Sprintf("%s%s", credentialPrefix, credentialID)

    // Get credential to find user ID
    data, err := s.client.Get(ctx, credKey).Bytes()
    if err != nil {
        if err == redis.Nil {
            return nil
        }
        return fmt.Errorf("failed to get credential: %w", err)
    }

    var credential webauthn.Credential
    if err := json.Unmarshal(data, &credential); err != nil {
        return fmt.Errorf("failed to unmarshal credential: %w", err)
    }

    // Remove credential from user's set and delete credential
    pipe := s.client.Pipeline()
    userKey := fmt.Sprintf("%s%s", userPrefix, credential.User.ID)
    pipe.SRem(ctx, userKey, credentialID)
    pipe.Del(ctx, credKey)

    _, err = pipe.Exec(ctx)
    if err != nil {
        return fmt.Errorf("failed to delete credential: %w", err)
    }

    return nil
}

// CleanupExpiredCredentials removes expired credentials
func (s *RedisCredentialStore) CleanupExpiredCredentials(ctx context.Context) error {
    // Get all credential keys
    pattern := fmt.Sprintf("%s*", credentialPrefix)
    iter := s.client.Scan(ctx, 0, pattern, 0).Iterator()

    pipe := s.client.Pipeline()
    for iter.Next(ctx) {
        credKey := iter.Val()
        
        // Get credential
        data, err := s.client.Get(ctx, credKey).Bytes()
        if err != nil {
            if err == redis.Nil {
                continue
            }
            return fmt.Errorf("failed to get credential: %w", err)
        }

        var credential webauthn.Credential
        if err := json.Unmarshal(data, &credential); err != nil {
            return fmt.Errorf("failed to unmarshal credential: %w", err)
        }

        // Check if credential is expired
        if time.Now().After(credential.Expires) {
            userKey := fmt.Sprintf("%s%s", userPrefix, credential.User.ID)
            pipe.SRem(ctx, userKey, credential.ID)
            pipe.Del(ctx, credKey)
        }
    }

    if err := iter.Err(); err != nil {
        return fmt.Errorf("failed to iterate credentials: %w", err)
    }

    // Execute cleanup
    _, err := pipe.Exec(ctx)
    if err != nil {
        return fmt.Errorf("failed to cleanup credentials: %w", err)
    }

    return nil
}