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

func TestRateLimiter(t *testing.T) {
	logger := zaptest.NewLogger(t)

	t.Run("Basic Rate Limiting", func(t *testing.T) {
		config := RateLimitConfig{
			Rate:       2,
			BucketSize: 1,
			KeyFunc:    DefaultKeyFunc,
		}
		limiter := NewRateLimiter(config, logger)

		handler := limiter.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// First request should succeed
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)

		// Second request should be rate limited
		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusTooManyRequests, rr.Code)
		assert.NotEmpty(t, rr.Header().Get("Retry-After"))
	})

	t.Run("Exempt IPs", func(t *testing.T) {
		config := RateLimitConfig{
			Rate:       1,
			BucketSize: 1,
			ExemptIPs:  []string{"1.2.3.4"},
			KeyFunc:    DefaultKeyFunc,
		}
		limiter := NewRateLimiter(config, logger)

		handler := limiter.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Exempt IP should not be rate limited
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")

		for i := 0; i < 5; i++ {
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			assert.Equal(t, http.StatusOK, rr.Code)
		}

		// Non-exempt IP should be rate limited
		req.Header.Set("X-Real-IP", "5.6.7.8")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)

		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusTooManyRequests, rr.Code)
	})

	t.Run("Exempt Paths", func(t *testing.T) {
		config := RateLimitConfig{
			Rate:        1,
			BucketSize:  1,
			ExemptPaths: []string{"/health"},
			KeyFunc:     DefaultKeyFunc,
		}
		limiter := NewRateLimiter(config, logger)

		handler := limiter.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Exempt path should not be rate limited
		req := httptest.NewRequest("GET", "/health", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")

		for i := 0; i < 5; i++ {
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			assert.Equal(t, http.StatusOK, rr.Code)
		}

		// Non-exempt path should be rate limited
		req = httptest.NewRequest("GET", "/api", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)

		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusTooManyRequests, rr.Code)
	})

	t.Run("Different Key Functions", func(t *testing.T) {
		testCases := []struct {
			name    string
			keyFunc func(*http.Request) string
			setup   func(*http.Request)
		}{
			{
				name:    "Per Route",
				keyFunc: PerRouteKeyFunc,
				setup: func(r *http.Request) {
					r.Header.Set("X-Real-IP", "1.2.3.4")
				},
			},
			{
				name:    "Per User",
				keyFunc: PerUserKeyFunc,
				setup: func(r *http.Request) {
					r.Header.Set("X-Real-IP", "1.2.3.4")
					r.Header.Set("X-User-ID", "user123")
				},
			},
			{
				name:    "Per Method",
				keyFunc: PerMethodKeyFunc,
				setup: func(r *http.Request) {
					r.Header.Set("X-Real-IP", "1.2.3.4")
				},
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				config := RateLimitConfig{
					Rate:       1,
					BucketSize: 1,
					KeyFunc:    tc.keyFunc,
				}
				limiter := NewRateLimiter(config, logger)

				handler := limiter.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				}))

				req := httptest.NewRequest("GET", "/test", nil)
				tc.setup(req)

				// First request should succeed
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, req)
				assert.Equal(t, http.StatusOK, rr.Code)

				// Second request should be rate limited
				rr = httptest.NewRecorder()
				handler.ServeHTTP(rr, req)
				assert.Equal(t, http.StatusTooManyRequests, rr.Code)
			})
		}
	})

	t.Run("Rate Limit Group", func(t *testing.T) {
		configs := []RateLimitConfig{
			{
				Rate:       2,
				BucketSize: 1,
				KeyFunc:    DefaultKeyFunc,
			},
			{
				Rate:       1,
				BucketSize: 1,
				KeyFunc:    PerRouteKeyFunc,
			},
		}
		group := NewRateLimitGroup(configs, logger)

		handler := group.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")

		// First request should succeed
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)

		// Second request should be rate limited by the stricter limit
		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusTooManyRequests, rr.Code)
	})

	t.Run("Token Replenishment", func(t *testing.T) {
		config := RateLimitConfig{
			Rate:       2,    // 2 requests per second
			BucketSize: 1,
			KeyFunc:    DefaultKeyFunc,
		}
		limiter := NewRateLimiter(config, logger)

		handler := limiter.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")

		// First request succeeds
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)

		// Second request is rate limited
		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusTooManyRequests, rr.Code)

		// Wait for token replenishment
		time.Sleep(600 * time.Millisecond)

		// Request should succeed after token replenishment
		rr = httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)
	})
}