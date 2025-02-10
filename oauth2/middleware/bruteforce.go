package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

const (
	// Key prefixes for Redis
	failedAttemptsPrefix = "failed_attempts:"
	lockoutPrefix       = "lockout:"
	
	// Configuration constants
	maxFailedAttempts   = 5
	baseBackoffSeconds  = 2
	maxBackoffSeconds   = 3600 // 1 hour
	lockoutDuration     = time.Minute * 30
)

// BruteForceProtection implements protection against brute force attacks
type BruteForceProtection struct {
	storage *redis.RedisStorage
}

// NewBruteForceProtection creates a new brute force protection middleware
func NewBruteForceProtection(storage *redis.RedisStorage) *BruteForceProtection {
	return &BruteForceProtection{
		storage: storage,
	}
}

// getFailedAttemptsKey generates a Redis key for tracking failed attempts
func getFailedAttemptsKey(identifier string) string {
	return fmt.Sprintf("%s%s", failedAttemptsPrefix, identifier)
}

// getLockoutKey generates a Redis key for tracking lockouts
func getLockoutKey(identifier string) string {
	return fmt.Sprintf("%s%s", lockoutPrefix, identifier)
}

// calculateBackoff calculates exponential backoff duration
func calculateBackoff(attempts int) time.Duration {
	backoff := baseBackoffSeconds
	for i := 0; i < attempts-1; i++ {
		backoff *= 2
		if backoff > maxBackoffSeconds {
			backoff = maxBackoffSeconds
			break
		}
	}
	return time.Duration(backoff) * time.Second
}

// Protect middleware checks for brute force attempts and applies protections
func (b *BruteForceProtection) Protect(identifier string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			// Check if the identifier is locked out
			locked, err := b.storage.Get(ctx, getLockoutKey(identifier))
			if err == nil && locked != "" {
				http.Error(w, "Account temporarily locked due to too many failed attempts", http.StatusTooManyRequests)
				return
			}

			// Check failed attempts and backoff
			attemptsStr, err := b.storage.Get(ctx, getFailedAttemptsKey(identifier))
			if err == nil && attemptsStr != "" {
				attempts := 0
				fmt.Sscanf(attemptsStr, "%d", &attempts)
				
				if attempts >= maxFailedAttempts {
					// Lock the account
					err = b.storage.SetEX(ctx, getLockoutKey(identifier), "1", lockoutDuration)
					if err == nil {
						http.Error(w, "Account temporarily locked due to too many failed attempts", http.StatusTooManyRequests)
						return
					}
				}

				backoff := calculateBackoff(attempts)
				w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(backoff).Unix()))
			}

			// Create a wrapper response writer to track authentication status
			wrapper := &responseWrapper{ResponseWriter: w}
			next.ServeHTTP(wrapper, r)

			// If authentication failed, increment the counter
			if wrapper.status == http.StatusUnauthorized {
				attempts := 1
				attemptsStr, err := b.storage.Get(ctx, getFailedAttemptsKey(identifier))
				if err == nil && attemptsStr != "" {
					fmt.Sscanf(attemptsStr, "%d", &attempts)
					attempts++
				}

				backoff := calculateBackoff(attempts)
				b.storage.SetEX(ctx, getFailedAttemptsKey(identifier), fmt.Sprintf("%d", attempts), backoff)
			} else if wrapper.status == http.StatusOK {
				// On successful authentication, reset the counter
				b.storage.Del(ctx, getFailedAttemptsKey(identifier))
			}
		})
	}
}

// ResetLockout removes the lockout for a given identifier
func (b *BruteForceProtection) ResetLockout(ctx context.Context, identifier string) error {
	return b.storage.Del(ctx, getLockoutKey(identifier))
}

// responseWrapper helps track the response status
type responseWrapper struct {
	http.ResponseWriter
	status int
}

func (w *responseWrapper) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWrapper) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}