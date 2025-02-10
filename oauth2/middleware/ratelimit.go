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

// RateLimitConfig defines rate limiting configuration
type RateLimitConfig struct {
	// Rate defines requests per second
	Rate float64

	// BucketSize defines the maximum burst size
	BucketSize int

	// ExemptIPs defines IP addresses exempt from rate limiting
	ExemptIPs []string

	// ExemptPaths defines paths exempt from rate limiting
	ExemptPaths []string

	// KeyFunc defines how to generate rate limit keys
	KeyFunc func(*http.Request) string
}

// DefaultRateLimitConfig provides default rate limit settings
var DefaultRateLimitConfig = RateLimitConfig{
	Rate:       100,
	BucketSize: 50,
	KeyFunc:    DefaultKeyFunc,
}

// RateLimiter implements rate limiting middleware
type RateLimiter struct {
	config    RateLimitConfig
	limiters  sync.Map
	logger    *zap.Logger
	exemptIPs map[string]bool
}

// NewRateLimiter creates a new rate limiter middleware
func NewRateLimiter(config RateLimitConfig, logger *zap.Logger) *RateLimiter {
	// Build exempt IP map for O(1) lookup
	exemptIPs := make(map[string]bool)
	for _, ip := range config.ExemptIPs {
		exemptIPs[ip] = true
	}

	return &RateLimiter{
		config:    config,
		logger:    logger,
		exemptIPs: exemptIPs,
	}
}

// Middleware returns the rate limiting middleware handler
func (rl *RateLimiter) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Check exemptions
			if rl.isExempt(r) {
				next.ServeHTTP(w, r)
				return
			}

			// Get or create limiter for this key
			key := rl.config.KeyFunc(r)
			limiter := rl.getLimiter(key)

			// Check rate limit
			if !limiter.Allow() {
				rl.logger.Warn("Rate limit exceeded",
					zap.String("key", key),
					zap.String("ip", common.GetClientIP(r.Header)),
					zap.String("path", r.URL.Path))

				err := errors.ErrRateLimit.WithDetails(map[string]interface{}{
					"retryAfter": time.Now().Add(time.Second).Unix(),
				})

				w.Header().Set("Retry-After", "1")
				errors.WriteJSON(w, err)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// getLimiter gets or creates a rate limiter for a key
func (rl *RateLimiter) getLimiter(key string) *shared.RateLimiter {
	value, ok := rl.limiters.Load(key)
	if !ok {
		value, _ = rl.limiters.LoadOrStore(
			key,
			shared.NewRateLimiter(rl.config.Rate, rl.config.BucketSize),
		)
	}
	return value.(*shared.RateLimiter)
}

// isExempt checks if a request is exempt from rate limiting
func (rl *RateLimiter) isExempt(r *http.Request) bool {
	// Check exempt IPs
	clientIP := common.GetClientIP(r.Header)
	if rl.exemptIPs[clientIP] {
		return true
	}

	// Check exempt paths
	for _, path := range rl.config.ExemptPaths {
		if r.URL.Path == path {
			return true
		}
	}

	return false
}

// DefaultKeyFunc generates a rate limit key from a request
func DefaultKeyFunc(r *http.Request) string {
	return common.GetClientIP(r.Header)
}

// PerRouteKeyFunc generates a rate limit key including the route
func PerRouteKeyFunc(r *http.Request) string {
	return common.GetClientIP(r.Header) + ":" + r.URL.Path
}

// PerUserKeyFunc generates a rate limit key including the user ID
func PerUserKeyFunc(r *http.Request) string {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		return DefaultKeyFunc(r)
	}
	return userID
}

// PerMethodKeyFunc generates a rate limit key including the HTTP method
func PerMethodKeyFunc(r *http.Request) string {
	return common.GetClientIP(r.Header) + ":" + r.Method
}

// RateLimitGroup defines a group of rate limits
type RateLimitGroup struct {
	limiters []*RateLimiter
	logger   *zap.Logger
}

// NewRateLimitGroup creates a new rate limit group
func NewRateLimitGroup(configs []RateLimitConfig, logger *zap.Logger) *RateLimitGroup {
	limiters := make([]*RateLimiter, len(configs))
	for i, config := range configs {
		limiters[i] = NewRateLimiter(config, logger)
	}
	return &RateLimitGroup{
		limiters: limiters,
		logger:   logger,
	}
}

// Middleware returns the combined rate limiting middleware
func (g *RateLimitGroup) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Apply all rate limiters in sequence
			handler := next
			for i := len(g.limiters) - 1; i >= 0; i-- {
				handler = g.limiters[i].Middleware()(handler)
			}
			handler.ServeHTTP(w, r)
		})
	}
}