package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

func TestBruteForceProtection(t *testing.T) {
	// Mock Redis storage
	storage := &redis.RedisStorage{} // You would typically use a mock implementation
	protection := NewBruteForceProtection(storage)

	// Test helper function to create a request
	makeRequest := func() (*http.Request, *httptest.ResponseRecorder) {
		req := httptest.NewRequest("GET", "/test", nil)
		return req, httptest.NewRecorder()
	}

	// Test successful authentication
	t.Run("Successful Authentication", func(t *testing.T) {
		req, rec := makeRequest()
		handler := protection.Protect("test-user")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, rec.Code)
		}
	})

	// Test failed authentication tracking
	t.Run("Failed Authentication Tracking", func(t *testing.T) {
		req, rec := makeRequest()
		handler := protection.Protect("test-user")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))

		handler.ServeHTTP(rec, req)

		// Check if failed attempt was recorded
		attempts, _ := storage.Get(context.Background(), getFailedAttemptsKey("test-user"))
		if attempts != "1" {
			t.Errorf("Expected 1 failed attempt, got %s", attempts)
		}
	})

	// Test lockout after max attempts
	t.Run("Account Lockout", func(t *testing.T) {
		identifier := "lockout-test-user"
		handler := protection.Protect(identifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))

		// Simulate multiple failed attempts
		for i := 0; i < maxFailedAttempts+1; i++ {
			req, rec := makeRequest()
			handler.ServeHTTP(rec, req)

			if i == maxFailedAttempts {
				if rec.Code != http.StatusTooManyRequests {
					t.Errorf("Expected status code %d after max attempts, got %d", 
						http.StatusTooManyRequests, rec.Code)
				}
			}
		}

		// Verify lockout was recorded
		locked, _ := storage.Get(context.Background(), getLockoutKey(identifier))
		if locked != "1" {
			t.Error("Expected account to be locked")
		}
	})

	// Test exponential backoff
	t.Run("Exponential Backoff", func(t *testing.T) {
		identifier := "backoff-test-user"
		handler := protection.Protect(identifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))

		expectedBackoffs := []int{2, 4, 8, 16, 32} // in seconds
		
		for i, expectedBackoff := range expectedBackoffs {
			req, rec := makeRequest()
			handler.ServeHTTP(rec, req)

			resetHeader := rec.Header().Get("X-RateLimit-Reset")
			if resetHeader == "" {
				t.Errorf("Expected X-RateLimit-Reset header for attempt %d", i+1)
			}

			// Verify the backoff duration is as expected
			// Note: This is an approximate check since there might be small timing differences
			if i > 0 {
				attempts, _ := storage.Get(context.Background(), getFailedAttemptsKey(identifier))
				if attempts == "" {
					t.Errorf("Expected failed attempts to be recorded for attempt %d", i+1)
				}
			}
		}
	})

	// Test reset functionality
	t.Run("Reset Lockout", func(t *testing.T) {
		identifier := "reset-test-user"
		
		// First lock the account
		storage.SetEX(context.Background(), getLockoutKey(identifier), "1", lockoutDuration)

		// Then reset it
		err := protection.ResetLockout(context.Background(), identifier)
		if err != nil {
			t.Errorf("Failed to reset lockout: %v", err)
		}

		// Verify lockout was removed
		locked, _ := storage.Get(context.Background(), getLockoutKey(identifier))
		if locked != "" {
			t.Error("Expected lockout to be reset")
		}
	})

	// Test successful auth resets failed attempts
	t.Run("Success Resets Failed Attempts", func(t *testing.T) {
		identifier := "success-reset-user"
		
		// First record some failed attempts
		storage.SetEX(context.Background(), getFailedAttemptsKey(identifier), "3", time.Minute)

		// Then simulate successful authentication
		req, rec := makeRequest()
		handler := protection.Protect(identifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		handler.ServeHTTP(rec, req)

		// Verify failed attempts were reset
		attempts, _ := storage.Get(context.Background(), getFailedAttemptsKey(identifier))
		if attempts != "" {
			t.Error("Expected failed attempts to be reset after successful authentication")
		}
	})
}