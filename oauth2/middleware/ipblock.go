// Package middleware provides HTTP middleware components for the OAuth2 server.
package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/company/oauth2-module/oauth2/common"
	"github.com/company/oauth2-module/oauth2/errors"
	"go.uber.org/zap"
)

// BlockConfig defines IP blocking configuration
type BlockConfig struct {
	// BlockDuration is how long an IP remains blocked
	BlockDuration time.Duration

	// MaxFailures is the number of failures before blocking
	MaxFailures int

	// FailureWindow is the time window for counting failures
	FailureWindow time.Duration

	// WhitelistedIPs are IPs that cannot be blocked
	WhitelistedIPs []string

	// BlockedIPs are permanently blocked IPs
	BlockedIPs []string
}

// DefaultBlockConfig provides default IP blocking settings
var DefaultBlockConfig = BlockConfig{
	BlockDuration:  24 * time.Hour,
	MaxFailures:    10,
	FailureWindow:  time.Hour,
	WhitelistedIPs: []string{"127.0.0.1"},
}

// IPBlocker implements IP blocking middleware
type IPBlocker struct {
	config     BlockConfig
	failures   sync.Map // map[string][]time.Time
	blocked    sync.Map // map[string]time.Time
	whitelist  map[string]bool
	blacklist  map[string]bool
	logger     *zap.Logger
}

// NewIPBlocker creates a new IP blocker middleware
func NewIPBlocker(config BlockConfig, logger *zap.Logger) *IPBlocker {
	// Build whitelist and blacklist maps for O(1) lookup
	whitelist := make(map[string]bool)
	for _, ip := range config.WhitelistedIPs {
		whitelist[ip] = true
	}

	blacklist := make(map[string]bool)
	for _, ip := range config.BlockedIPs {
		blacklist[ip] = true
	}

	return &IPBlocker{
		config:    config,
		whitelist: whitelist,
		blacklist: blacklist,
		logger:    logger,
	}
}

// Middleware returns the IP blocking middleware handler
func (b *IPBlocker) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := common.GetClientIP(r.Header)

			// Check whitelist
			if b.whitelist[ip] {
				next.ServeHTTP(w, r)
				return
			}

			// Check blacklist and temporary blocks
			if b.isBlocked(ip) {
				b.logger.Warn("Blocked IP attempt",
					zap.String("ip", ip),
					zap.String("path", r.URL.Path))

				err := errors.ErrForbidden.WithDetails(map[string]interface{}{
					"reason": "IP blocked",
					"ip":     ip,
				})
				errors.WriteJSON(w, err)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RecordFailure records an authentication failure for an IP
func (b *IPBlocker) RecordFailure(ip string) {
	if b.whitelist[ip] {
		return
	}

	now := time.Now()
	value, _ := b.failures.LoadOrStore(ip, make([]time.Time, 0))
	failures := value.([]time.Time)

	// Remove old failures outside the window
	windowStart := now.Add(-b.config.FailureWindow)
	newFailures := make([]time.Time, 0)
	for _, t := range failures {
		if t.After(windowStart) {
			newFailures = append(newFailures, t)
		}
	}

	// Add new failure
	newFailures = append(newFailures, now)
	b.failures.Store(ip, newFailures)

	// Check if IP should be blocked
	if len(newFailures) >= b.config.MaxFailures {
		b.BlockIP(ip, b.config.BlockDuration)
		b.logger.Warn("IP blocked due to failures",
			zap.String("ip", ip),
			zap.Int("failures", len(newFailures)),
			zap.Duration("duration", b.config.BlockDuration))
	}
}

// BlockIP blocks an IP for a specified duration
func (b *IPBlocker) BlockIP(ip string, duration time.Duration) {
	if b.whitelist[ip] {
		return
	}

	b.blocked.Store(ip, time.Now().Add(duration))
}

// UnblockIP removes an IP block
func (b *IPBlocker) UnblockIP(ip string) {
	b.blocked.Delete(ip)
}

// isBlocked checks if an IP is blocked
func (b *IPBlocker) isBlocked(ip string) bool {
	// Check permanent blacklist
	if b.blacklist[ip] {
		return true
	}

	// Check temporary blocks
	if value, ok := b.blocked.Load(ip); ok {
		expiry := value.(time.Time)
		if time.Now().Before(expiry) {
			return true
		}
		// Block expired, remove it
		b.blocked.Delete(ip)
	}

	return false
}

// GetBlockedIPs returns all currently blocked IPs
func (b *IPBlocker) GetBlockedIPs() map[string]time.Time {
	blocked := make(map[string]time.Time)

	// Add permanent blacklist
	for ip := range b.blacklist {
		blocked[ip] = time.Time{}
	}

	// Add temporary blocks
	b.blocked.Range(func(key, value interface{}) bool {
		ip := key.(string)
		expiry := value.(time.Time)
		if time.Now().Before(expiry) {
			blocked[ip] = expiry
		}
		return true
	})

	return blocked
}

// GetFailures returns failure counts for an IP
func (b *IPBlocker) GetFailures(ip string) int {
	value, ok := b.failures.Load(ip)
	if !ok {
		return 0
	}

	failures := value.([]time.Time)
	windowStart := time.Now().Add(-b.config.FailureWindow)
	count := 0

	for _, t := range failures {
		if t.After(windowStart) {
			count++
		}
	}

	return count
}

// ClearFailures clears failure history for an IP
func (b *IPBlocker) ClearFailures(ip string) {
	b.failures.Delete(ip)
}