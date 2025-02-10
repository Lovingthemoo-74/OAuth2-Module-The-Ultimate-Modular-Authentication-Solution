package redis

import (
    "context"
    "fmt"
    "sync"
    "time"

    "github.com/redis/go-redis/v9"
)

// PoolConfig holds configuration for the connection pool
type PoolConfig struct {
    MinIdleConns    int
    MaxIdleConns    int
    MaxActiveConns  int
    IdleTimeout     time.Duration
    MaxConnLifetime time.Duration
    WaitTimeout     time.Duration
}

// DefaultPoolConfig returns default pool configuration
func DefaultPoolConfig() PoolConfig {
    return PoolConfig{
        MinIdleConns:    10,
        MaxIdleConns:    50,
        MaxActiveConns:  100,
        IdleTimeout:     5 * time.Minute,
        MaxConnLifetime: 30 * time.Minute,
        WaitTimeout:     3 * time.Second,
    }
}

// ConnectionPool manages a pool of Redis connections
type ConnectionPool struct {
    mu       sync.RWMutex
    config   PoolConfig
    clients  []*redis.Client
    active   map[*redis.Client]bool
    factory  func() (*redis.Client, error)
    shutdown bool
}

// NewConnectionPool creates a new connection pool
func NewConnectionPool(config PoolConfig, factory func() (*redis.Client, error)) (*ConnectionPool, error) {
    pool := &ConnectionPool{
        config:  config,
        clients: make([]*redis.Client, 0, config.MaxIdleConns),
        active:  make(map[*redis.Client]bool),
        factory: factory,
    }

    // Initialize minimum idle connections
    for i := 0; i < config.MinIdleConns; i++ {
        client, err := factory()
        if err != nil {
            pool.Close()
            return nil, fmt.Errorf("failed to initialize connection pool: %w", err)
        }
        pool.clients = append(pool.clients, client)
    }

    // Start maintenance routine
    go pool.maintain()

    return pool, nil
}

// Acquire gets a client from the pool
func (p *ConnectionPool) Acquire(ctx context.Context) (*redis.Client, error) {
    p.mu.Lock()
    defer p.mu.Unlock()

    if p.shutdown {
        return nil, fmt.Errorf("connection pool is shut down")
    }

    // Try to reuse an existing idle connection
    for i := len(p.clients) - 1; i >= 0; i-- {
        client := p.clients[i]
        if !p.active[client] {
            p.active[client] = true
            return client, nil
        }
    }

    // Create new connection if under max active limit
    if len(p.active) < p.config.MaxActiveConns {
        client, err := p.factory()
        if err != nil {
            return nil, fmt.Errorf("failed to create new connection: %w", err)
        }
        p.active[client] = true
        return client, nil
    }

    // Wait for an available connection
    timer := time.NewTimer(p.config.WaitTimeout)
    defer timer.Stop()

    for {
        p.mu.Unlock()
        select {
        case <-ctx.Done():
            p.mu.Lock()
            return nil, ctx.Err()
        case <-timer.C:
            p.mu.Lock()
            return nil, fmt.Errorf("connection pool timeout")
        case <-time.After(100 * time.Millisecond):
            p.mu.Lock()
            // Retry acquiring a connection
            for i := len(p.clients) - 1; i >= 0; i-- {
                client := p.clients[i]
                if !p.active[client] {
                    p.active[client] = true
                    return client, nil
                }
            }
            p.mu.Unlock()
            continue
        }
    }
}

// Release returns a client to the pool
func (p *ConnectionPool) Release(client *redis.Client) {
    p.mu.Lock()
    defer p.mu.Unlock()

    if !p.active[client] {
        return // Client was already released
    }

    delete(p.active, client)

    // Keep connection if we're under max idle limit
    if len(p.clients) < p.config.MaxIdleConns {
        p.clients = append(p.clients, client)
        return
    }

    // Otherwise close the connection
    client.Close()
}

// Close shuts down the connection pool
func (p *ConnectionPool) Close() error {
    p.mu.Lock()
    defer p.mu.Unlock()

    if p.shutdown {
        return nil
    }

    p.shutdown = true

    // Close all connections
    for _, client := range p.clients {
        client.Close()
    }
    for client := range p.active {
        client.Close()
    }

    p.clients = nil
    p.active = nil

    return nil
}

// maintain performs periodic maintenance on the connection pool
func (p *ConnectionPool) maintain() {
    ticker := time.NewTicker(time.Minute)
    defer ticker.Stop()

    for range ticker.C {
        p.mu.Lock()
        if p.shutdown {
            p.mu.Unlock()
            return
        }

        now := time.Now()
        var remaining []*redis.Client

        // Check idle connections
        for _, client := range p.clients {
            if !p.active[client] {
                // Close connection if it's been idle too long
                if p.config.IdleTimeout > 0 {
                    // In a real implementation, we would track last use time
                    // and close connections that have been idle too long
                    continue
                }
            }
            remaining = append(remaining, client)
        }

        // Ensure minimum idle connections
        for len(remaining) < p.config.MinIdleConns {
            client, err := p.factory()
            if err != nil {
                break
            }
            remaining = append(remaining, client)
        }

        p.clients = remaining
        p.mu.Unlock()
    }
}

// Stats returns current pool statistics
func (p *ConnectionPool) Stats() PoolStats {
    p.mu.RLock()
    defer p.mu.RUnlock()

    return PoolStats{
        ActiveConnections: len(p.active),
        IdleConnections:   len(p.clients) - len(p.active),
        TotalConnections:  len(p.clients),
    }
}

// PoolStats holds statistics about the connection pool
type PoolStats struct {
    ActiveConnections int
    IdleConnections   int
    TotalConnections  int
}