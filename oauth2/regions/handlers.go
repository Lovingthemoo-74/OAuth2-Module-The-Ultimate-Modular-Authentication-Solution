package regions

import (
    "context"
    "fmt"
    "sync"
    "time"

    "github.com/company/oauth2-module/oauth2/monitoring"
    "github.com/company/oauth2-module/oauth2/storage"
)

// SyncHandler handles data synchronization between regions
type SyncHandler struct {
    manager  *RegionManager
    store    storage.Storage
    monitor  monitoring.Monitor
    syncLock sync.Mutex
}

// NewSyncHandler creates a new sync handler
func NewSyncHandler(manager *RegionManager, store storage.Storage, monitor monitoring.Monitor) *SyncHandler {
    handler := &SyncHandler{
        manager: manager,
        store:   store,
        monitor: monitor,
    }

    // Register as region listener
    manager.AddListener(handler)

    return handler
}

// OnRegionStatusChange implements RegionListener.OnRegionStatusChange
func (h *SyncHandler) OnRegionStatusChange(region *Region) {
    if region.Status == "healthy" && time.Since(region.LastSync) > h.manager.config.MaxSyncDelay {
        // Trigger sync for recovered region
        go h.syncRegion(context.Background(), region)
    }
}

// OnRegionSyncComplete implements RegionListener.OnRegionSyncComplete
func (h *SyncHandler) OnRegionSyncComplete(region *Region) {
    h.monitor.Info("region-sync-complete", map[string]interface{}{
        "region_id":  region.ID,
        "timestamp": time.Now(),
    })
}

// syncRegion synchronizes data with a region
func (h *SyncHandler) syncRegion(ctx context.Context, region *Region) error {
    h.syncLock.Lock()
    defer h.syncLock.Unlock()

    h.monitor.Info("region-sync-start", map[string]interface{}{
        "region_id": region.ID,
    })

    // Sync tokens
    if err := h.syncTokens(ctx, region); err != nil {
        return fmt.Errorf("token sync failed: %w", err)
    }

    // Sync users
    if err := h.syncUsers(ctx, region); err != nil {
        return fmt.Errorf("user sync failed: %w", err)
    }

    // Sync clients
    if err := h.syncClients(ctx, region); err != nil {
        return fmt.Errorf("client sync failed: %w", err)
    }

    return nil
}

// syncTokens synchronizes tokens with a region
func (h *SyncHandler) syncTokens(ctx context.Context, region *Region) error {
    // Get tokens updated since last sync
    tokens, err := h.store.GetTokensUpdatedSince(ctx, region.LastSync)
    if err != nil {
        return err
    }

    // Sync each token
    for _, token := range tokens {
        if err := h.syncToken(ctx, region, token); err != nil {
            h.monitor.Error("token-sync-error", err, map[string]interface{}{
                "region_id": region.ID,
                "token_id": token.ID,
            })
        }
    }

    return nil
}

// syncUsers synchronizes users with a region
func (h *SyncHandler) syncUsers(ctx context.Context, region *Region) error {
    // Get users updated since last sync
    users, err := h.store.GetUsersUpdatedSince(ctx, region.LastSync)
    if err != nil {
        return err
    }

    // Sync each user
    for _, user := range users {
        if err := h.syncUser(ctx, region, user); err != nil {
            h.monitor.Error("user-sync-error", err, map[string]interface{}{
                "region_id": region.ID,
                "user_id":  user.ID,
            })
        }
    }

    return nil
}

// syncClients synchronizes clients with a region
func (h *SyncHandler) syncClients(ctx context.Context, region *Region) error {
    // Get clients updated since last sync
    clients, err := h.store.GetClientsUpdatedSince(ctx, region.LastSync)
    if err != nil {
        return err
    }

    // Sync each client
    for _, client := range clients {
        if err := h.syncClient(ctx, region, client); err != nil {
            h.monitor.Error("client-sync-error", err, map[string]interface{}{
                "region_id":  region.ID,
                "client_id": client.ID,
            })
        }
    }

    return nil
}

// RoutingHandler handles request routing between regions
type RoutingHandler struct {
    manager *RegionManager
    monitor monitoring.Monitor
    routes  map[string]string // Maps user/client IDs to regions
    mu      sync.RWMutex
}

// NewRoutingHandler creates a new routing handler
func NewRoutingHandler(manager *RegionManager, monitor monitoring.Monitor) *RoutingHandler {
    handler := &RoutingHandler{
        manager: manager,
        monitor: monitor,
        routes:  make(map[string]string),
    }

    // Register as region listener
    manager.AddListener(handler)

    return handler
}

// OnRegionStatusChange implements RegionListener.OnRegionStatusChange
func (h *RoutingHandler) OnRegionStatusChange(region *Region) {
    if region.Status != "healthy" {
        // Reroute traffic from unhealthy region
        h.rerouteTraffic(region)
    }
}

// OnRegionSyncComplete implements RegionListener.OnRegionSyncComplete
func (h *RoutingHandler) OnRegionSyncComplete(region *Region) {
    // Not used in routing handler
}

// GetRegion determines the appropriate region for a request
func (h *RoutingHandler) GetRegion(ctx context.Context, id string) (*Region, error) {
    h.mu.RLock()
    regionID, ok := h.routes[id]
    h.mu.RUnlock()

    if ok {
        return h.manager.GetRegion(regionID)
    }

    // Assign to nearest healthy region
    region := h.findNearestHealthyRegion()
    if region == nil {
        return nil, fmt.Errorf("no healthy regions available")
    }

    h.mu.Lock()
    h.routes[id] = region.ID
    h.mu.Unlock()

    return region, nil
}

// rerouteTraffic reroutes traffic from an unhealthy region
func (h *RoutingHandler) rerouteTraffic(unhealthyRegion *Region) {
    h.mu.Lock()
    defer h.mu.Unlock()

    // Find new region for affected routes
    newRegion := h.findNearestHealthyRegion()
    if newRegion == nil {
        h.monitor.Error("no-healthy-regions", fmt.Errorf("no healthy regions available for rerouting"))
        return
    }

    // Update routes
    for id, regionID := range h.routes {
        if regionID == unhealthyRegion.ID {
            h.routes[id] = newRegion.ID
        }
    }

    h.monitor.Info("traffic-rerouted", map[string]interface{}{
        "from_region": unhealthyRegion.ID,
        "to_region":   newRegion.ID,
    })
}

// findNearestHealthyRegion finds the nearest healthy region
func (h *RoutingHandler) findNearestHealthyRegion() *Region {
    var nearest *Region
    var minLatency int64 = -1

    for _, region := range h.manager.ListRegions() {
        if region.Status == "healthy" {
            if minLatency == -1 || region.Latency < minLatency {
                nearest = region
                minLatency = region.Latency
            }
        }
    }

    return nearest
}

// Example usage:
//
// manager := NewRegionManager(config, redisClient, monitor)
//
// // Create handlers
// sync := NewSyncHandler(manager, store, monitor)
// routing := NewRoutingHandler(manager, monitor)
//
// // Start region management
// if err := manager.Start(ctx); err != nil {
//     log.Fatal(err)
// }
// defer manager.Stop()
//
// // Get region for request
// region, err := routing.GetRegion(ctx, userID)
// if err != nil {
//     log.Fatal(err)
// }