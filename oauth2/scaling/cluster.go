package scaling

import (
    "context"
    "encoding/json"
    "fmt"
    "sync"
    "time"

    "github.com/go-redis/redis/v8"
    "github.com/hashicorp/memberlist"
    "github.com/company/oauth2-module/oauth2/config"
)

// Node represents a cluster node
type Node struct {
    ID        string            `json:"id"`
    Host      string            `json:"host"`
    Port      int              `json:"port"`
    Meta      map[string]string `json:"meta"`
    StartTime time.Time         `json:"start_time"`
    LastSeen  time.Time        `json:"last_seen"`
}

// Cluster manages node coordination and state distribution
type Cluster struct {
    node       *Node
    memberlist *memberlist.Memberlist
    redis      *redis.Client
    delegates  map[string]StateDelegate
    mu         sync.RWMutex
    config     *config.ClusterConfig
}

// StateDelegate handles state synchronization
type StateDelegate interface {
    // GetState returns the current state for synchronization
    GetState() ([]byte, error)
    
    // UpdateState processes state updates from other nodes
    UpdateState([]byte) error
    
    // MergeState merges states from multiple nodes
    MergeState([][]byte) ([]byte, error)
}

// NewCluster creates a new cluster instance
func NewCluster(cfg *config.ClusterConfig, redis *redis.Client) (*Cluster, error) {
    node := &Node{
        ID:        cfg.NodeID,
        Host:      cfg.Host,
        Port:      cfg.Port,
        Meta:      cfg.Meta,
        StartTime: time.Now(),
        LastSeen:  time.Now(),
    }

    mlConfig := memberlist.DefaultLANConfig()
    mlConfig.Name = node.ID
    mlConfig.BindAddr = node.Host
    mlConfig.BindPort = node.Port

    ml, err := memberlist.Create(mlConfig)
    if err != nil {
        return nil, fmt.Errorf("failed to create memberlist: %w", err)
    }

    c := &Cluster{
        node:       node,
        memberlist: ml,
        redis:      redis,
        delegates:  make(map[string]StateDelegate),
        config:     cfg,
    }

    // Join cluster if seed nodes are provided
    if len(cfg.SeedNodes) > 0 {
        _, err := ml.Join(cfg.SeedNodes)
        if err != nil {
            return nil, fmt.Errorf("failed to join cluster: %w", err)
        }
    }

    // Start background tasks
    go c.heartbeat()
    go c.stateSynchronization()

    return c, nil
}

// RegisterDelegate registers a state delegate for a specific type
func (c *Cluster) RegisterDelegate(stateType string, delegate StateDelegate) {
    c.mu.Lock()
    defer c.mu.Unlock()
    c.delegates[stateType] = delegate
}

// BroadcastState broadcasts state to all nodes
func (c *Cluster) BroadcastState(ctx context.Context, stateType string) error {
    c.mu.RLock()
    delegate, ok := c.delegates[stateType]
    c.mu.RUnlock()
    if !ok {
        return fmt.Errorf("no delegate registered for state type: %s", stateType)
    }

    state, err := delegate.GetState()
    if err != nil {
        return fmt.Errorf("failed to get state: %w", err)
    }

    msg := StateMessage{
        Type:      stateType,
        NodeID:    c.node.ID,
        Timestamp: time.Now(),
        State:     state,
    }

    data, err := json.Marshal(msg)
    if err != nil {
        return fmt.Errorf("failed to marshal state message: %w", err)
    }

    return c.memberlist.SendReliable(c.memberlist.Members(), data)
}

// heartbeat updates node status
func (c *Cluster) heartbeat() {
    ticker := time.NewTicker(c.config.HeartbeatInterval)
    defer ticker.Stop()

    for range ticker.C {
        c.node.LastSeen = time.Now()
        if err := c.updateNodeStatus(); err != nil {
            // Log error but continue
            fmt.Printf("Failed to update node status: %v\n", err)
        }
    }
}

// stateSynchronization periodically synchronizes state
func (c *Cluster) stateSynchronization() {
    ticker := time.NewTicker(c.config.SyncInterval)
    defer ticker.Stop()

    for range ticker.C {
        for stateType := range c.delegates {
            if err := c.synchronizeState(stateType); err != nil {
                // Log error but continue
                fmt.Printf("Failed to synchronize state %s: %v\n", stateType, err)
            }
        }
    }
}

// synchronizeState synchronizes state with other nodes
func (c *Cluster) synchronizeState(stateType string) error {
    c.mu.RLock()
    delegate := c.delegates[stateType]
    c.mu.RUnlock()

    // Collect states from all nodes
    var states [][]byte
    for _, member := range c.memberlist.Members() {
        if member.Name == c.node.ID {
            continue
        }

        state, err := c.getNodeState(member.Name, stateType)
        if err != nil {
            continue // Skip failed nodes
        }
        states = append(states, state)
    }

    // Get local state
    localState, err := delegate.GetState()
    if err != nil {
        return fmt.Errorf("failed to get local state: %w", err)
    }
    states = append(states, localState)

    // Merge states
    mergedState, err := delegate.MergeState(states)
    if err != nil {
        return fmt.Errorf("failed to merge states: %w", err)
    }

    // Update local state
    return delegate.UpdateState(mergedState)
}

// updateNodeStatus updates node status in Redis
func (c *Cluster) updateNodeStatus() error {
    key := fmt.Sprintf("cluster:nodes:%s", c.node.ID)
    data, err := json.Marshal(c.node)
    if err != nil {
        return err
    }

    return c.redis.Set(context.Background(), key, data, c.config.NodeTTL).Err()
}

// getNodeState gets state from a specific node
func (c *Cluster) getNodeState(nodeID, stateType string) ([]byte, error) {
    key := fmt.Sprintf("cluster:state:%s:%s", nodeID, stateType)
    data, err := c.redis.Get(context.Background(), key).Bytes()
    if err != nil {
        return nil, err
    }
    return data, nil
}

// StateMessage represents a state synchronization message
type StateMessage struct {
    Type      string    `json:"type"`
    NodeID    string    `json:"node_id"`
    Timestamp time.Time `json:"timestamp"`
    State     []byte    `json:"state"`
}

// Example usage:
//
// cfg := &config.ClusterConfig{
//     NodeID:            "node1",
//     Host:             "localhost",
//     Port:             7946,
//     SeedNodes:        []string{"10.0.0.1", "10.0.0.2"},
//     HeartbeatInterval: 5 * time.Second,
//     SyncInterval:     30 * time.Second,
//     NodeTTL:          1 * time.Hour,
// }
//
// cluster, err := NewCluster(cfg, redisClient)
// if err != nil {
//     log.Fatal(err)
// }
//
// // Register state delegates
// cluster.RegisterDelegate("tokens", &TokenStateDelegate{})
// cluster.RegisterDelegate("users", &UserStateDelegate{})
//
// // Broadcast state changes
// if err := cluster.BroadcastState(ctx, "tokens"); err != nil {
//     log.Printf("Failed to broadcast token state: %v", err)
// }