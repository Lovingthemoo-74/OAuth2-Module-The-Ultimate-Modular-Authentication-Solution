package ha

import (
    "context"
    "encoding/json"
    "fmt"
    "sync"
    "time"

    "github.com/go-redis/redis/v8"
    "github.com/company/oauth2-module/oauth2/config"
    "github.com/company/oauth2-module/oauth2/monitoring"
)

// ServiceStatus represents service health status
type ServiceStatus struct {
    ID          string            `json:"id"`
    Role        string            `json:"role"`
    Status      string            `json:"status"`
    LastUpdate  time.Time         `json:"last_update"`
    Metrics     map[string]int64  `json:"metrics"`
    Health      map[string]bool   `json:"health"`
}

// HAManager manages high availability and failover
type HAManager struct {
    config     *config.HAConfig
    redis      *redis.Client
    monitor    monitoring.Monitor
    status     *ServiceStatus
    isLeader   bool
    mu         sync.RWMutex
    stopCh     chan struct{}
    listeners  []StatusListener
}

// StatusListener receives status updates
type StatusListener interface {
    OnStatusChange(old, new *ServiceStatus)
    OnRoleChange(oldRole, newRole string)
}

// NewHAManager creates a new HA manager
func NewHAManager(config *config.HAConfig, redis *redis.Client, monitor monitoring.Monitor) *HAManager {
    return &HAManager{
        config:    config,
        redis:     redis,
        monitor:   monitor,
        status:    &ServiceStatus{ID: config.ServiceID},
        stopCh:    make(chan struct{}),
        listeners: make([]StatusListener, 0),
    }
}

// Start begins HA management
func (m *HAManager) Start(ctx context.Context) error {
    // Initialize status
    m.status = &ServiceStatus{
        ID:         m.config.ServiceID,
        Role:       "follower",
        Status:     "starting",
        LastUpdate: time.Now(),
        Metrics:    make(map[string]int64),
        Health:     make(map[string]bool),
    }

    // Start background tasks
    go m.healthCheck(ctx)
    go m.leaderElection(ctx)
    go m.statusUpdate(ctx)

    return nil
}

// Stop stops HA management
func (m *HAManager) Stop() {
    close(m.stopCh)
}

// AddListener adds a status listener
func (m *HAManager) AddListener(listener StatusListener) {
    m.mu.Lock()
    defer m.mu.Unlock()
    m.listeners = append(m.listeners, listener)
}

// IsLeader returns whether this instance is the leader
func (m *HAManager) IsLeader() bool {
    m.mu.RLock()
    defer m.mu.RUnlock()
    return m.isLeader
}

// healthCheck performs periodic health checks
func (m *HAManager) healthCheck(ctx context.Context) {
    ticker := time.NewTicker(m.config.HealthCheckInterval)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-m.stopCh:
            return
        case <-ticker.C:
            health := m.checkHealth()
            m.updateHealth(health)
        }
    }
}

// leaderElection manages leader election
func (m *HAManager) leaderElection(ctx context.Context) {
    ticker := time.NewTicker(m.config.LeaderCheckInterval)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-m.stopCh:
            return
        case <-ticker.C:
            m.performLeaderElection(ctx)
        }
    }
}

// statusUpdate updates service status
func (m *HAManager) statusUpdate(ctx context.Context) {
    ticker := time.NewTicker(m.config.StatusUpdateInterval)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-m.stopCh:
            return
        case <-ticker.C:
            m.updateStatus(ctx)
        }
    }
}

// checkHealth performs health checks
func (m *HAManager) checkHealth() map[string]bool {
    health := make(map[string]bool)

    // Check Redis connection
    health["redis"] = m.checkRedisHealth()

    // Check metrics
    health["metrics"] = m.checkMetricsHealth()

    // Check system resources
    health["system"] = m.checkSystemHealth()

    return health
}

// updateHealth updates health status
func (m *HAManager) updateHealth(health map[string]bool) {
    m.mu.Lock()
    defer m.mu.Unlock()

    oldStatus := *m.status
    m.status.Health = health
    m.status.LastUpdate = time.Now()

    // Determine overall status
    healthy := true
    for _, ok := range health {
        if !ok {
            healthy = false
            break
        }
    }

    if healthy {
        m.status.Status = "healthy"
    } else {
        m.status.Status = "degraded"
    }

    // Notify listeners
    m.notifyListeners(&oldStatus, m.status)
}

// performLeaderElection performs leader election
func (m *HAManager) performLeaderElection(ctx context.Context) {
    m.mu.Lock()
    defer m.mu.Unlock()

    key := fmt.Sprintf("%s:leader", m.config.ServicePrefix)
    value := m.status.ID

    // Try to acquire leadership
    success, err := m.redis.SetNX(ctx, key, value, m.config.LeaderTTL).Result()
    if err != nil {
        m.monitor.Error("leader-election-error", err)
        return
    }

    // Check if we're already leader
    if success {
        if !m.isLeader {
            oldRole := m.status.Role
            m.isLeader = true
            m.status.Role = "leader"
            m.notifyRoleChange(oldRole, "leader")
        }
        return
    }

    // Check if we're still leader
    currentLeader, err := m.redis.Get(ctx, key).Result()
    if err != nil {
        m.monitor.Error("leader-check-error", err)
        return
    }

    if currentLeader == value {
        // Refresh leadership
        if err := m.redis.Expire(ctx, key, m.config.LeaderTTL).Err(); err != nil {
            m.monitor.Error("leader-refresh-error", err)
            return
        }
    } else if m.isLeader {
        // Lost leadership
        oldRole := m.status.Role
        m.isLeader = false
        m.status.Role = "follower"
        m.notifyRoleChange(oldRole, "follower")
    }
}

// updateStatus updates service status in Redis
func (m *HAManager) updateStatus(ctx context.Context) {
    m.mu.Lock()
    defer m.mu.Unlock()

    // Update metrics
    m.status.Metrics = m.monitor.GetMetrics()
    m.status.LastUpdate = time.Now()

    // Save status
    data, err := json.Marshal(m.status)
    if err != nil {
        m.monitor.Error("status-marshal-error", err)
        return
    }

    key := fmt.Sprintf("%s:status:%s", m.config.ServicePrefix, m.status.ID)
    if err := m.redis.Set(ctx, key, data, m.config.StatusTTL).Err(); err != nil {
        m.monitor.Error("status-update-error", err)
    }
}

// notifyListeners notifies status listeners
func (m *HAManager) notifyListeners(old, new *ServiceStatus) {
    for _, listener := range m.listeners {
        go listener.OnStatusChange(old, new)
    }
}

// notifyRoleChange notifies role change
func (m *HAManager) notifyRoleChange(oldRole, newRole string) {
    for _, listener := range m.listeners {
        go listener.OnRoleChange(oldRole, newRole)
    }
}

// Health check implementations
func (m *HAManager) checkRedisHealth() bool {
    ctx := context.Background()
    return m.redis.Ping(ctx).Err() == nil
}

func (m *HAManager) checkMetricsHealth() bool {
    metrics := m.monitor.GetMetrics()
    errorRate := metrics["error_rate"]
    return errorRate < m.config.MaxErrorRate
}

func (m *HAManager) checkSystemHealth() bool {
    metrics := m.monitor.GetMetrics()
    cpuUsage := metrics["cpu_usage"]
    memoryUsage := metrics["memory_usage"]
    return cpuUsage < m.config.MaxCPUUsage && memoryUsage < m.config.MaxMemoryUsage
}

// Example usage:
//
// config := &config.HAConfig{
//     ServiceID:            "oauth2-1",
//     ServicePrefix:        "oauth2",
//     HealthCheckInterval:  5 * time.Second,
//     LeaderCheckInterval: 3 * time.Second,
//     StatusUpdateInterval: 10 * time.Second,
//     LeaderTTL:           30 * time.Second,
//     StatusTTL:           1 * time.Hour,
//     MaxErrorRate:        0.01,
//     MaxCPUUsage:         80,
//     MaxMemoryUsage:      90,
// }
//
// ha := NewHAManager(config, redisClient, monitor)
//
// // Add status listener
// ha.AddListener(&StatusHandler{})
//
// // Start HA management
// if err := ha.Start(ctx); err != nil {
//     log.Fatal(err)
// }
// defer ha.Stop()