package session

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionMiddleware(t *testing.T) {
	storage := newMockRedisStorage()
	manager := NewSessionManager(storage)
	middleware := NewSessionMiddleware(manager)

	// Helper function to create a test session
	createTestSession := func() (*Session, error) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}
		return manager.CreateSession(context.Background(), "user123", "token123", metadata, []string{"read", "write"})
	}

	// Helper function to create a test request
	makeRequest := func(sessionID string) (*http.Request, *httptest.ResponseRecorder) {
		req := httptest.NewRequest("GET", "/test", nil)
		if sessionID != "" {
			req.Header.Set(SessionIDHeader, sessionID)
		}
		return req, httptest.NewRecorder()
	}

	t.Run("ValidateSession - No Session ID", func(t *testing.T) {
		req, rec := makeRequest("")
		handler := middleware.ValidateSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("Handler should not be called")
		}))

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("Expected status code %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})

	t.Run("ValidateSession - Valid Session", func(t *testing.T) {
		session, err := createTestSession()
		if err != nil {
			t.Fatalf("Failed to create test session: %v", err)
		}

		req, rec := makeRequest(session.ID)
		handlerCalled := false
		handler := middleware.ValidateSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			// Check if session is in context
			s, ok := GetSessionFromContext(r.Context())
			if !ok {
				t.Error("Session not found in context")
			}
			if s.ID != session.ID {
				t.Errorf("Expected session ID %s, got %s", session.ID, s.ID)
			}
		}))

		handler.ServeHTTP(rec, req)

		if !handlerCalled {
			t.Error("Handler was not called")
		}
		if rec.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, rec.Code)
		}
	})

	t.Run("ValidateSession - Expired Session", func(t *testing.T) {
		// Create manager with short timeouts
		shortManager := NewSessionManager(storage,
			WithAbsoluteTimeout(time.Millisecond*50),
			WithIdleTimeout(time.Millisecond*25))
		shortMiddleware := NewSessionMiddleware(shortManager)

		session, err := shortManager.CreateSession(
			context.Background(),
			"user123",
			"token123",
			SessionMetadata{
				UserAgent:  "test-agent",
				IPAddress: "127.0.0.1",
				DeviceInfo: "test-device",
			},
			[]string{"read"},
		)
		if err != nil {
			t.Fatalf("Failed to create test session: %v", err)
		}

		time.Sleep(time.Millisecond * 60) // Wait for session to expire

		req, rec := makeRequest(session.ID)
		handler := shortMiddleware.ValidateSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("Handler should not be called")
		}))

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("Expected status code %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})

	t.Run("RequireSession - No Session", func(t *testing.T) {
		req, rec := makeRequest("")
		handler := middleware.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("Handler should not be called")
		}))

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("Expected status code %d, got %d", http.StatusUnauthorized, rec.Code)
		}
	})

	t.Run("RequireScope - Missing Required Scope", func(t *testing.T) {
		session, err := manager.CreateSession(
			context.Background(),
			"user123",
			"token123",
			SessionMetadata{
				UserAgent:  "test-agent",
				IPAddress: "127.0.0.1",
				DeviceInfo: "test-device",
			},
			[]string{"read"},
		)
		if err != nil {
			t.Fatalf("Failed to create test session: %v", err)
		}

		req, rec := makeRequest(session.ID)
		handler := middleware.ValidateSession(
			middleware.RequireScope("write")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("Handler should not be called")
			})),
		)

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("Expected status code %d, got %d", http.StatusForbidden, rec.Code)
		}
	})

	t.Run("RequireScope - Has Required Scope", func(t *testing.T) {
		session, err := manager.CreateSession(
			context.Background(),
			"user123",
			"token123",
			SessionMetadata{
				UserAgent:  "test-agent",
				IPAddress: "127.0.0.1",
				DeviceInfo: "test-device",
			},
			[]string{"read", "write"},
		)
		if err != nil {
			t.Fatalf("Failed to create test session: %v", err)
		}

		req, rec := makeRequest(session.ID)
		handlerCalled := false
		handler := middleware.ValidateSession(
			middleware.RequireScope("write")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handlerCalled = true
			})),
		)

		handler.ServeHTTP(rec, req)

		if !handlerCalled {
			t.Error("Handler was not called")
		}
		if rec.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, rec.Code)
		}
	})

	t.Run("Session Activity Tracking", func(t *testing.T) {
		session, err := createTestSession()
		if err != nil {
			t.Fatalf("Failed to create test session: %v", err)
		}

		initialActivity := session.Metadata.LastActivity

		time.Sleep(time.Millisecond * 10) // Ensure time difference

		req, rec := makeRequest(session.ID)
		handler := middleware.ValidateSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s, ok := GetSessionFromContext(r.Context())
			if !ok {
				t.Error("Session not found in context")
				return
			}
			if !s.Metadata.LastActivity.After(initialActivity) {
				t.Error("LastActivity was not updated")
			}
		}))

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, rec.Code)
		}
	})
}