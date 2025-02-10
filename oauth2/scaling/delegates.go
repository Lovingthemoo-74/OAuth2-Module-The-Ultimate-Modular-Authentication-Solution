package scaling

import (
    "encoding/json"
    "fmt"
    "sync"
    "time"

    "github.com/company/oauth2-module/oauth2/storage"
)

// TokenState represents token synchronization state
type TokenState struct {
    Tokens     map[string]*storage.Token `json:"tokens"`
    LastUpdate time.Time                 `json:"last_update"`
}

// UserState represents user synchronization state
type UserState struct {
    Users      map[string]*storage.User `json:"users"`
    LastUpdate time.Time                `json:"last_update"`
}

// TokenStateDelegate handles token state synchronization
type TokenStateDelegate struct {
    store storage.Storage
    cache map[string]*storage.Token
    mu    sync.RWMutex
}

// NewTokenStateDelegate creates a new token state delegate
func NewTokenStateDelegate(store storage.Storage) *TokenStateDelegate {
    return &TokenStateDelegate{
        store: store,
        cache: make(map[string]*storage.Token),
    }
}

// GetState implements StateDelegate.GetState
func (d *TokenStateDelegate) GetState() ([]byte, error) {
    d.mu.RLock()
    defer d.mu.RUnlock()

    state := TokenState{
        Tokens:     d.cache,
        LastUpdate: time.Now(),
    }

    return json.Marshal(state)
}

// UpdateState implements StateDelegate.UpdateState
func (d *TokenStateDelegate) UpdateState(data []byte) error {
    var state TokenState
    if err := json.Unmarshal(data, &state); err != nil {
        return fmt.Errorf("failed to unmarshal token state: %w", err)
    }

    d.mu.Lock()
    defer d.mu.Unlock()

    // Update cache
    for id, token := range state.Tokens {
        d.cache[id] = token
    }

    // Persist to storage
    for _, token := range state.Tokens {
        if err := d.store.SaveToken(context.Background(), token); err != nil {
            return fmt.Errorf("failed to save token: %w", err)
        }
    }

    return nil
}

// MergeState implements StateDelegate.MergeState
func (d *TokenStateDelegate) MergeState(states [][]byte) ([]byte, error) {
    merged := make(map[string]*storage.Token)
    var latestUpdate time.Time

    // Process each state
    for _, data := range states {
        var state TokenState
        if err := json.Unmarshal(data, &state); err != nil {
            continue // Skip invalid states
        }

        // Update latest timestamp
        if state.LastUpdate.After(latestUpdate) {
            latestUpdate = state.LastUpdate
        }

        // Merge tokens, newer versions take precedence
        for id, token := range state.Tokens {
            if existing, ok := merged[id]; !ok || token.IssuedAt.After(existing.IssuedAt) {
                merged[id] = token
            }
        }
    }

    // Create merged state
    mergedState := TokenState{
        Tokens:     merged,
        LastUpdate: latestUpdate,
    }

    return json.Marshal(mergedState)
}

// UserStateDelegate handles user state synchronization
type UserStateDelegate struct {
    store storage.Storage
    cache map[string]*storage.User
    mu    sync.RWMutex
}

// NewUserStateDelegate creates a new user state delegate
func NewUserStateDelegate(store storage.Storage) *UserStateDelegate {
    return &UserStateDelegate{
        store: store,
        cache: make(map[string]*storage.User),
    }
}

// GetState implements StateDelegate.GetState
func (d *UserStateDelegate) GetState() ([]byte, error) {
    d.mu.RLock()
    defer d.mu.RUnlock()

    state := UserState{
        Users:      d.cache,
        LastUpdate: time.Now(),
    }

    return json.Marshal(state)
}

// UpdateState implements StateDelegate.UpdateState
func (d *UserStateDelegate) UpdateState(data []byte) error {
    var state UserState
    if err := json.Unmarshal(data, &state); err != nil {
        return fmt.Errorf("failed to unmarshal user state: %w", err)
    }

    d.mu.Lock()
    defer d.mu.Unlock()

    // Update cache
    for id, user := range state.Users {
        d.cache[id] = user
    }

    // Persist to storage
    for _, user := range state.Users {
        if err := d.store.SaveUser(context.Background(), user); err != nil {
            return fmt.Errorf("failed to save user: %w", err)
        }
    }

    return nil
}

// MergeState implements StateDelegate.MergeState
func (d *UserStateDelegate) MergeState(states [][]byte) ([]byte, error) {
    merged := make(map[string]*storage.User)
    var latestUpdate time.Time

    // Process each state
    for _, data := range states {
        var state UserState
        if err := json.Unmarshal(data, &state); err != nil {
            continue // Skip invalid states
        }

        // Update latest timestamp
        if state.LastUpdate.After(latestUpdate) {
            latestUpdate = state.LastUpdate
        }

        // Merge users, newer versions take precedence
        for id, user := range state.Users {
            if existing, ok := merged[id]; !ok || user.UpdatedAt.After(existing.UpdatedAt) {
                merged[id] = user
            }
        }
    }

    // Create merged state
    mergedState := UserState{
        Users:      merged,
        LastUpdate: latestUpdate,
    }

    return json.Marshal(mergedState)
}

// Example usage:
//
// store := storage.NewStorage()
// cluster := scaling.NewCluster(cfg, redisClient)
//
// // Register delegates
// tokenDelegate := scaling.NewTokenStateDelegate(store)
// userDelegate := scaling.NewUserStateDelegate(store)
//
// cluster.RegisterDelegate("tokens", tokenDelegate)
// cluster.RegisterDelegate("users", userDelegate)
//
// // State will be automatically synchronized based on cluster configuration