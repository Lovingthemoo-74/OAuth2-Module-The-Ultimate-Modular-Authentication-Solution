package ha

import (
    "context"
    "fmt"
    "sync"
    "time"

    "github.com/company/oauth2-module/oauth2/monitoring"
)

// FailoverHandler handles service failover
type FailoverHandler struct {
    manager    *HAManager
    monitor    monitoring.Monitor
    services   map[string]*ServiceStatus
    mu         sync.RWMutex
    onFailover []FailoverCallback
}

// FailoverCallback is called during failover events
type FailoverCallback func(ctx context.Context, oldLeader, newLeader string) error

// NewFailoverHandler creates a new failover handler
func NewFailoverHandler(manager *HAManager, monitor monitoring.Monitor) *FailoverHandler {
    handler := &FailoverHandler{
        manager:    manager,
        monitor:    monitor,
        services:   make(map[string]*ServiceStatus),
        onFailover: make([]FailoverCallback, 0),
    }

    // Register as status listener
    manager.AddListener(handler)

    return handler
}

// OnStatusChange implements StatusListener.OnStatusChange
func (h *FailoverHandler) OnStatusChange(old, new *ServiceStatus) {
    h.mu.Lock()
    defer h.mu.Unlock()

    // Update service status
    h.services[new.ID] = new

    // Check for degraded services
    if new.Status == "degraded" {
        h.monitor.Warning("service-degraded", map[string]interface{}{
            "service_id": new.ID,
            "health":    new.Health,
        })
    }

    // Clean up old services
    h.cleanupOldServices()
}

// OnRoleChange implements StatusListener.OnRoleChange
func (h *FailoverHandler) OnRoleChange(oldRole, newRole string) {
    if oldRole == "follower" && newRole == "leader" {
        h.handlePromotionToLeader()
    } else if oldRole == "leader" && newRole == "follower" {
        h.handleDemotionToFollower()
    }
}

// AddFailoverCallback adds a failover callback
func (h *FailoverHandler) AddFailoverCallback(callback FailoverCallback) {
    h.mu.Lock()
    defer h.mu.Unlock()
    h.onFailover = append(h.onFailover, callback)
}

// handlePromotionToLeader handles promotion to leader
func (h *FailoverHandler) handlePromotionToLeader() {
    ctx := context.Background()

    h.monitor.Info("promoted-to-leader", map[string]interface{}{
        "service_id": h.manager.status.ID,
        "timestamp": time.Now(),
    })

    // Execute failover callbacks
    for _, callback := range h.onFailover {
        if err := callback(ctx, "", h.manager.status.ID); err != nil {
            h.monitor.Error("failover-callback-error", err)
        }
    }
}

// handleDemotionToFollower handles demotion to follower
func (h *FailoverHandler) handleDemotionToFollower() {
    h.monitor.Info("demoted-to-follower", map[string]interface{}{
        "service_id": h.manager.status.ID,
        "timestamp": time.Now(),
    })
}

// cleanupOldServices removes stale service statuses
func (h *FailoverHandler) cleanupOldServices() {
    now := time.Now()
    for id, status := range h.services {
        if now.Sub(status.LastUpdate) > h.manager.config.StatusTTL {
            delete(h.services, id)
        }
    }
}

// StatusHandler handles service status updates
type StatusHandler struct {
    monitor    monitoring.Monitor
    thresholds Thresholds
    mu         sync.RWMutex
    metrics    map[string][]MetricPoint
}

// Thresholds defines monitoring thresholds
type Thresholds struct {
    ErrorRate    float64
    CPUUsage     int64
    MemoryUsage  int64
    ResponseTime int64
}

// MetricPoint represents a metric data point
type MetricPoint struct {
    Value     float64
    Timestamp time.Time
}

// NewStatusHandler creates a new status handler
func NewStatusHandler(monitor monitoring.Monitor, thresholds Thresholds) *StatusHandler {
    return &StatusHandler{
        monitor:    monitor,
        thresholds: thresholds,
        metrics:    make(map[string][]MetricPoint),
    }
}

// OnStatusChange implements StatusListener.OnStatusChange
func (h *StatusHandler) OnStatusChange(old, new *ServiceStatus) {
    h.mu.Lock()
    defer h.mu.Unlock()

    // Track metrics
    h.trackMetrics(new)

    // Check thresholds
    h.checkThresholds(new)
}

// OnRoleChange implements StatusListener.OnRoleChange
func (h *StatusHandler) OnRoleChange(oldRole, newRole string) {
    // Not used in status handler
}

// trackMetrics tracks service metrics
func (h *StatusHandler) trackMetrics(status *ServiceStatus) {
    now := time.Now()

    // Add new metrics
    for name, value := range status.Metrics {
        point := MetricPoint{
            Value:     float64(value),
            Timestamp: now,
        }

        if _, ok := h.metrics[name]; !ok {
            h.metrics[name] = make([]MetricPoint, 0)
        }
        h.metrics[name] = append(h.metrics[name], point)
    }

    // Cleanup old metrics
    h.cleanupOldMetrics()
}

// checkThresholds checks metric thresholds
func (h *StatusHandler) checkThresholds(status *ServiceStatus) {
    // Check error rate
    if errorRate := float64(status.Metrics["error_rate"]); errorRate > h.thresholds.ErrorRate {
        h.monitor.Alert("high-error-rate", map[string]interface{}{
            "service_id":  status.ID,
            "error_rate": errorRate,
            "threshold":  h.thresholds.ErrorRate,
        })
    }

    // Check CPU usage
    if cpuUsage := status.Metrics["cpu_usage"]; cpuUsage > h.thresholds.CPUUsage {
        h.monitor.Alert("high-cpu-usage", map[string]interface{}{
            "service_id": status.ID,
            "cpu_usage": cpuUsage,
            "threshold": h.thresholds.CPUUsage,
        })
    }

    // Check memory usage
    if memUsage := status.Metrics["memory_usage"]; memUsage > h.thresholds.MemoryUsage {
        h.monitor.Alert("high-memory-usage", map[string]interface{}{
            "service_id":    status.ID,
            "memory_usage": memUsage,
            "threshold":    h.thresholds.MemoryUsage,
        })
    }

    // Check response time
    if respTime := status.Metrics["response_time"]; respTime > h.thresholds.ResponseTime {
        h.monitor.Alert("high-response-time", map[string]interface{}{
            "service_id":     status.ID,
            "response_time": respTime,
            "threshold":     h.thresholds.ResponseTime,
        })
    }
}

// cleanupOldMetrics removes old metric points
func (h *StatusHandler) cleanupOldMetrics() {
    now := time.Now()
    retention := 24 * time.Hour

    for name, points := range h.metrics {
        var newPoints []MetricPoint
        for _, point := range points {
            if now.Sub(point.Timestamp) <= retention {
                newPoints = append(newPoints, point)
            }
        }
        h.metrics[name] = newPoints
    }
}

// Example usage:
//
// ha := NewHAManager(config, redisClient, monitor)
//
// // Create handlers
// failover := NewFailoverHandler(ha, monitor)
// status := NewStatusHandler(monitor, Thresholds{
//     ErrorRate:    0.01,
//     CPUUsage:     80,
//     MemoryUsage:  90,
//     ResponseTime: 500,
// })
//
// // Add failover callback
// failover.AddFailoverCallback(func(ctx context.Context, oldLeader, newLeader string) error {
//     // Handle failover
//     return nil
// })
//
// // Start HA management
// if err := ha.Start(ctx); err != nil {
//     log.Fatal(err)
// }
// defer ha.Stop()