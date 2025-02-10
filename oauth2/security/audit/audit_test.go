package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

type mockRedisStorage struct {
	data    map[string]string
	sets    map[string][]string
}

func newMockRedisStorage() *mockRedisStorage {
	return &mockRedisStorage{
		data: make(map[string]string),
		sets: make(map[string][]string),
	}
}

func (m *mockRedisStorage) Set(ctx context.Context, key string, value string) error {
	m.data[key] = value
	return nil
}

func (m *mockRedisStorage) Get(ctx context.Context, key string) (string, error) {
	if value, ok := m.data[key]; ok {
		return value, nil
	}
	return "", nil
}

func (m *mockRedisStorage) SAdd(ctx context.Context, key string, member string) error {
	if _, ok := m.sets[key]; !ok {
		m.sets[key] = make([]string, 0)
	}
	m.sets[key] = append(m.sets[key], member)
	return nil
}

func (m *mockRedisStorage) SMembers(ctx context.Context, key string) ([]string, error) {
	if members, ok := m.sets[key]; ok {
		return members, nil
	}
	return []string{}, nil
}

func TestAuditLogger(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)
	storage := newMockRedisStorage()
	auditLogger := NewLogger(storage, logger)

	t.Run("Log Event", func(t *testing.T) {
		event := Event{
			Type:      EventLogin,
			UserID:    "user123",
			ClientID:  "client456",
			IP:        "1.2.3.4",
			Action:    "login",
			Status:    "success",
			Severity:  SeverityInfo,
			Details: map[string]interface{}{
				"method": "password",
			},
		}

		err := auditLogger.Log(ctx, event)
		require.NoError(t, err)

		// Verify event was stored
		var found bool
		for key, value := range storage.data {
			if key[:6] == "audit:" {
				var stored Event
				err := json.Unmarshal([]byte(value), &stored)
				require.NoError(t, err)
				if stored.UserID == event.UserID {
					found = true
					assert.Equal(t, event.Type, stored.Type)
					assert.Equal(t, event.Action, stored.Action)
					assert.Equal(t, event.Status, stored.Status)
					break
				}
			}
		}
		assert.True(t, found, "Event not found in storage")
	})

	t.Run("Query Events", func(t *testing.T) {
		// Add test events
		events := []Event{
			{
				Type:     EventLogin,
				UserID:   "user1",
				Action:   "login",
				Status:   "success",
				Severity: SeverityInfo,
			},
			{
				Type:     EventTokenIssue,
				UserID:   "user1",
				Action:   "issue_token",
				Status:   "success",
				Severity: SeverityInfo,
			},
			{
				Type:     EventLogin,
				UserID:   "user2",
				Action:   "login",
				Status:   "failed",
				Severity: SeverityWarning,
			},
		}

		for _, event := range events {
			err := auditLogger.Log(ctx, event)
			require.NoError(t, err)
		}

		// Query by user
		results, err := auditLogger.Query(ctx, QueryParams{
			UserID: "user1",
		})
		require.NoError(t, err)
		assert.Len(t, results, 2)

		// Query by type
		results, err = auditLogger.Query(ctx, QueryParams{
			Type: EventLogin,
		})
		require.NoError(t, err)
		assert.Len(t, results, 2)

		// Query by severity
		results, err = auditLogger.Query(ctx, QueryParams{
			Severity: SeverityWarning,
		})
		require.NoError(t, err)
		assert.Len(t, results, 1)
	})
}

func TestAuditMiddleware(t *testing.T) {
	logger := zaptest.NewLogger(t)
	storage := newMockRedisStorage()
	auditLogger := NewLogger(storage, logger)
	middleware := NewMiddleware(auditLogger, logger)

	t.Run("Basic Request Logging", func(t *testing.T) {
		handler := middleware.Handler()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")
		req.Header.Set("User-Agent", "test-agent")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		// Verify audit event was logged
		var found bool
		for _, value := range storage.data {
			var event Event
			if err := json.Unmarshal([]byte(value), &event); err == nil {
				if event.Action == "GET /test" {
					found = true
					assert.Equal(t, "1.2.3.4", event.IP)
					assert.Equal(t, "test-agent", event.UserAgent)
					assert.Equal(t, "success", event.Status)
					assert.Equal(t, SeverityInfo, event.Severity)
					break
				}
			}
		}
		assert.True(t, found, "Audit event not found")
	})

	t.Run("Error Response Logging", func(t *testing.T) {
		handler := middleware.Handler()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))

		req := httptest.NewRequest("POST", "/test", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		// Verify error was logged with correct severity
		var found bool
		for _, value := range storage.data {
			var event Event
			if err := json.Unmarshal([]byte(value), &event); err == nil {
				if event.Action == "POST /test" {
					found = true
					assert.Equal(t, "error", event.Status)
					assert.Equal(t, SeverityError, event.Severity)
					break
				}
			}
		}
		assert.True(t, found, "Error audit event not found")
	})

	t.Run("Context Values", func(t *testing.T) {
		handler := WithRequestID(
			WithUserID(
				WithClientID(
					WithSessionID(
						middleware.Handler()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							w.WriteHeader(http.StatusOK)
						})),
					),
				),
			),
		)

		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("X-Request-ID", "req123")
		req.Header.Set("X-User-ID", "user123")
		req.Header.Set("X-Client-ID", "client123")
		req.Header.Set("X-Session-ID", "sess123")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		// Verify context values were logged
		var found bool
		for _, value := range storage.data {
			var event Event
			if err := json.Unmarshal([]byte(value), &event); err == nil {
				if event.Action == "GET /test" {
					found = true
					assert.Equal(t, "req123", event.RequestID)
					assert.Equal(t, "user123", event.UserID)
					assert.Equal(t, "client123", event.ClientID)
					assert.Equal(t, "sess123", event.SessionID)
					break
				}
			}
		}
		assert.True(t, found, "Audit event with context values not found")
	})

	t.Run("Header Sanitization", func(t *testing.T) {
		handler := middleware.Handler()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Authorization", "Bearer secret-token")
		req.Header.Set("X-Api-Key", "secret-key")
		req.Header.Set("User-Agent", "test-agent")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		// Verify sensitive headers were redacted
		var found bool
		for _, value := range storage.data {
			var event Event
			if err := json.Unmarshal([]byte(value), &event); err == nil {
				if event.Action == "GET /test" {
					found = true
					headers := event.Details["headers"].(map[string]interface{})
					assert.Equal(t, "[REDACTED]", headers["Authorization"])
					assert.Equal(t, "[REDACTED]", headers["X-Api-Key"])
					assert.Equal(t, "test-agent", headers["User-Agent"])
					break
				}
			}
		}
		assert.True(t, found, "Audit event with headers not found")
	})
}