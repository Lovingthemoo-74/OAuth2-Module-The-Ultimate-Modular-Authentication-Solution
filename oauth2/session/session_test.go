package session

import (
	"context"
	"testing"
	"time"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

type mockRedisStorage struct {
	data map[string]string
}

func newMockRedisStorage() *mockRedisStorage {
	return &mockRedisStorage{
		data: make(map[string]string),
	}
}

func (m *mockRedisStorage) Get(ctx context.Context, key string) (string, error) {
	if val, ok := m.data[key]; ok {
		return val, nil
	}
	return "", redis.ErrKeyNotFound
}

func (m *mockRedisStorage) SetEX(ctx context.Context, key string, value string, expiration time.Duration) error {
	m.data[key] = value
	return nil
}

func (m *mockRedisStorage) Del(ctx context.Context, key string) error {
	delete(m.data, key)
	return nil
}

func TestSessionManager(t *testing.T) {
	ctx := context.Background()
	storage := newMockRedisStorage()
	manager := NewSessionManager(storage)

	t.Run("Create Session", func(t *testing.T) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		session, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read", "write"})
		if err != nil {
			t.Fatalf("Failed to create session: %v", err)
		}

		if session.UserID != "user123" {
			t.Errorf("Expected UserID 'user123', got '%s'", session.UserID)
		}

		if session.TokenID != "token123" {
			t.Errorf("Expected TokenID 'token123', got '%s'", session.TokenID)
		}

		if len(session.Scopes) != 2 {
			t.Errorf("Expected 2 scopes, got %d", len(session.Scopes))
		}
	})

	t.Run("Get Session", func(t *testing.T) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		created, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
		if err != nil {
			t.Fatalf("Failed to create session: %v", err)
		}

		session, err := manager.GetSession(ctx, created.ID)
		if err != nil {
			t.Fatalf("Failed to get session: %v", err)
		}

		if session.ID != created.ID {
			t.Errorf("Expected session ID '%s', got '%s'", created.ID, session.ID)
		}
	})

	t.Run("Update Activity", func(t *testing.T) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		session, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
		if err != nil {
			t.Fatalf("Failed to create session: %v", err)
		}

		time.Sleep(time.Millisecond) // Ensure time difference
		err = manager.UpdateActivity(ctx, session.ID)
		if err != nil {
			t.Fatalf("Failed to update activity: %v", err)
		}

		updated, err := manager.GetSession(ctx, session.ID)
		if err != nil {
			t.Fatalf("Failed to get updated session: %v", err)
		}

		if !updated.Metadata.LastActivity.After(session.Metadata.LastActivity) {
			t.Error("Expected LastActivity to be updated")
		}
	})

	t.Run("Concurrent Session Limit", func(t *testing.T) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		// Create maximum allowed sessions
		for i := 0; i < DefaultMaxSessions; i++ {
			_, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
			if err != nil {
				t.Fatalf("Failed to create session %d: %v", i+1, err)
			}
		}

		// Attempt to create one more session
		_, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
		if err != ErrTooManySessions {
			t.Errorf("Expected ErrTooManySessions, got %v", err)
		}
	})

	t.Run("Session Expiration", func(t *testing.T) {
		// Create manager with short timeouts
		shortManager := NewSessionManager(storage,
			WithAbsoluteTimeout(time.Millisecond*100),
			WithIdleTimeout(time.Millisecond*50))

		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		session, err := shortManager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
		if err != nil {
			t.Fatalf("Failed to create session: %v", err)
		}

		// Test idle timeout
		time.Sleep(time.Millisecond * 60)
		_, err = shortManager.GetSession(ctx, session.ID)
		if err != ErrSessionExpired {
			t.Errorf("Expected ErrSessionExpired for idle timeout, got %v", err)
		}

		// Test absolute timeout
		session, err = shortManager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
		if err != nil {
			t.Fatalf("Failed to create session: %v", err)
		}

		time.Sleep(time.Millisecond * 110)
		_, err = shortManager.GetSession(ctx, session.ID)
		if err != ErrSessionExpired {
			t.Errorf("Expected ErrSessionExpired for absolute timeout, got %v", err)
		}
	})

	t.Run("Invalidate Session", func(t *testing.T) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		session, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
		if err != nil {
			t.Fatalf("Failed to create session: %v", err)
		}

		err = manager.InvalidateSession(ctx, session.ID)
		if err != nil {
			t.Fatalf("Failed to invalidate session: %v", err)
		}

		_, err = manager.GetSession(ctx, session.ID)
		if err != ErrSessionNotFound {
			t.Errorf("Expected ErrSessionNotFound, got %v", err)
		}
	})

	t.Run("Invalidate User Sessions", func(t *testing.T) {
		metadata := SessionMetadata{
			UserAgent:  "test-agent",
			IPAddress: "127.0.0.1",
			DeviceInfo: "test-device",
		}

		// Create multiple sessions for user
		for i := 0; i < 3; i++ {
			_, err := manager.CreateSession(ctx, "user123", "token123", metadata, []string{"read"})
			if err != nil {
				t.Fatalf("Failed to create session %d: %v", i+1, err)
			}
		}

		err := manager.InvalidateUserSessions(ctx, "user123")
		if err != nil {
			t.Fatalf("Failed to invalidate user sessions: %v", err)
		}

		sessions, err := manager.GetUserSessions(ctx, "user123")
		if err != nil {
			t.Fatalf("Failed to get user sessions: %v", err)
		}

		if len(sessions) != 0 {
			t.Errorf("Expected 0 sessions after invalidation, got %d", len(sessions))
		}
	})
}