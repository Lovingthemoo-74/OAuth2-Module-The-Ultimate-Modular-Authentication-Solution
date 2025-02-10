package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func TestIPBlocker(t *testing.T) {
	logger := zaptest.NewLogger(t)

	t.Run("Basic Blocking", func(t *testing.T) {
		config := BlockConfig{
			BlockDuration:  time.Hour,
			MaxFailures:    3,
			FailureWindow: time.Minute,
		}
		blocker := NewIPBlocker(config, logger)

		handler := blocker.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Record failures
		ip := "1.2.3.4"
		for i := 0; i < config.MaxFailures; i++ {
			blocker.RecordFailure(ip)
		}

		// Request should be blocked
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", ip)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusForbidden, rr.Code)
	})

	t.Run("Whitelisted IPs", func(t *testing.T) {
		config := BlockConfig{
			BlockDuration:  time.Hour,
			MaxFailures:    3,
			FailureWindow: time.Minute,
			WhitelistedIPs: []string{"1.2.3.4"},
		}
		blocker := NewIPBlocker(config, logger)

		handler := blocker.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Try to block whitelisted IP
		ip := "1.2.3.4"
		for i := 0; i < config.MaxFailures*2; i++ {
			blocker.RecordFailure(ip)
		}

		// Request should still succeed
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", ip)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("Blacklisted IPs", func(t *testing.T) {
		config := BlockConfig{
			BlockDuration:  time.Hour,
			MaxFailures:    3,
			FailureWindow: time.Minute,
			BlockedIPs:    []string{"5.6.7.8"},
		}
		blocker := NewIPBlocker(config, logger)

		handler := blocker.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Request from blacklisted IP should be blocked
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", "5.6.7.8")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusForbidden, rr.Code)
	})

	t.Run("Failure Window", func(t *testing.T) {
		config := BlockConfig{
			BlockDuration:  time.Hour,
			MaxFailures:    3,
			FailureWindow: 100 * time.Millisecond,
		}
		blocker := NewIPBlocker(config, logger)

		ip := "1.2.3.4"

		// Record two failures
		blocker.RecordFailure(ip)
		blocker.RecordFailure(ip)

		// Wait for window to expire
		time.Sleep(200 * time.Millisecond)

		// Record one more failure
		blocker.RecordFailure(ip)

		// Should not be blocked as earlier failures expired
		assert.False(t, blocker.isBlocked(ip))
		assert.Equal(t, 1, blocker.GetFailures(ip))
	})

	t.Run("Block Duration", func(t *testing.T) {
		config := BlockConfig{
			BlockDuration:  100 * time.Millisecond,
			MaxFailures:    3,
			FailureWindow: time.Minute,
		}
		blocker := NewIPBlocker(config, logger)

		handler := blocker.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		ip := "1.2.3.4"

		// Block IP
		blocker.BlockIP(ip, config.BlockDuration)

		// Request should be blocked
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", ip)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusForbidden, rr.Code)

		// Wait for block to expire
		time.Sleep(200 * time.Millisecond)

		// Request should succeed
		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("Manual Block/Unblock", func(t *testing.T) {
		blocker := NewIPBlocker(DefaultBlockConfig, logger)
		ip := "1.2.3.4"

		// Block IP
		blocker.BlockIP(ip, time.Hour)
		assert.True(t, blocker.isBlocked(ip))

		// Unblock IP
		blocker.UnblockIP(ip)
		assert.False(t, blocker.isBlocked(ip))
	})

	t.Run("Get Blocked IPs", func(t *testing.T) {
		config := BlockConfig{
			BlockDuration:  time.Hour,
			MaxFailures:    3,
			FailureWindow: time.Minute,
			BlockedIPs:    []string{"1.1.1.1"},
		}
		blocker := NewIPBlocker(config, logger)

		// Add temporary block
		blocker.BlockIP("2.2.2.2", time.Hour)

		// Get blocked IPs
		blocked := blocker.GetBlockedIPs()
		require.Len(t, blocked, 2)
		assert.Contains(t, blocked, "1.1.1.1")
		assert.Contains(t, blocked, "2.2.2.2")
	})

	t.Run("Clear Failures", func(t *testing.T) {
		blocker := NewIPBlocker(DefaultBlockConfig, logger)
		ip := "1.2.3.4"

		// Record failures
		blocker.RecordFailure(ip)
		blocker.RecordFailure(ip)
		assert.Equal(t, 2, blocker.GetFailures(ip))

		// Clear failures
		blocker.ClearFailures(ip)
		assert.Equal(t, 0, blocker.GetFailures(ip))
	})
}