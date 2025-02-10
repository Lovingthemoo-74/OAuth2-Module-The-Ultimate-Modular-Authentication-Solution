package webhooks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

type mockRedisStorage struct {
	data    map[string]string
	keyList []string
}

func newMockRedisStorage() *mockRedisStorage {
	return &mockRedisStorage{
		data:    make(map[string]string),
		keyList: make([]string, 0),
	}
}

func (m *mockRedisStorage) Set(ctx context.Context, key string, value string) error {
	m.data[key] = value
	m.keyList = append(m.keyList, key)
	return nil
}

func (m *mockRedisStorage) Get(ctx context.Context, key string) (string, error) {
	if value, ok := m.data[key]; ok {
		return value, nil
	}
	return "", redis.ErrKeyNotFound
}

func (m *mockRedisStorage) Del(ctx context.Context, key string) error {
	delete(m.data, key)
	return nil
}

func (m *mockRedisStorage) Keys(ctx context.Context, pattern string) ([]string, error) {
	return m.keyList, nil
}

func TestWebhookManager(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)
	storage := newMockRedisStorage()

	t.Run("Subscribe and Get Webhook", func(t *testing.T) {
		manager := NewWebhookManager(storage, logger)

		config := WebhookConfig{
			ID:         uuid.New().String(),
			URL:        "https://example.com/webhook",
			Secret:     "test-secret",
			EventTypes: []string{"user.created", "user.updated"},
		}

		err := manager.Subscribe(ctx, config)
		require.NoError(t, err)

		retrieved, err := manager.GetWebhook(ctx, config.ID)
		require.NoError(t, err)
		assert.Equal(t, config.URL, retrieved.URL)
		assert.Equal(t, config.Secret, retrieved.Secret)
		assert.Equal(t, config.EventTypes, retrieved.EventTypes)
		assert.True(t, retrieved.Active)
	})

	t.Run("List Webhooks", func(t *testing.T) {
		manager := NewWebhookManager(storage, logger)

		// Create multiple webhooks
		configs := []WebhookConfig{
			{
				ID:         uuid.New().String(),
				URL:        "https://example1.com/webhook",
				Secret:     "secret1",
				EventTypes: []string{"event1"},
			},
			{
				ID:         uuid.New().String(),
				URL:        "https://example2.com/webhook",
				Secret:     "secret2",
				EventTypes: []string{"event2"},
			},
		}

		for _, config := range configs {
			err := manager.Subscribe(ctx, config)
			require.NoError(t, err)
		}

		listed, err := manager.ListWebhooks(ctx)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(listed), len(configs))
	})

	t.Run("Unsubscribe", func(t *testing.T) {
		manager := NewWebhookManager(storage, logger)

		config := WebhookConfig{
			ID:         uuid.New().String(),
			URL:        "https://example.com/webhook",
			Secret:     "test-secret",
			EventTypes: []string{"test.event"},
		}

		err := manager.Subscribe(ctx, config)
		require.NoError(t, err)

		err = manager.Unsubscribe(ctx, config.ID)
		require.NoError(t, err)

		_, err = manager.GetWebhook(ctx, config.ID)
		assert.Error(t, err)
	})

	t.Run("Webhook Delivery", func(t *testing.T) {
		// Create test server
		deliveredPayloads := make([]WebhookPayload, 0)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload WebhookPayload
			err := json.NewDecoder(r.Body).Decode(&payload)
			require.NoError(t, err)
			deliveredPayloads = append(deliveredPayloads, payload)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		manager := NewWebhookManager(storage, logger)

		config := WebhookConfig{
			ID:         uuid.New().String(),
			URL:        server.URL,
			Secret:     "test-secret",
			EventTypes: []string{"test.event"},
		}

		err := manager.Subscribe(ctx, config)
		require.NoError(t, err)

		// Send event
		eventData := json.RawMessage(`{"test": "data"}`)
		err = manager.Notify(ctx, "test.event", eventData)
		require.NoError(t, err)

		// Wait for delivery
		time.Sleep(100 * time.Millisecond)

		assert.Len(t, deliveredPayloads, 1)
		assert.Equal(t, "test.event", deliveredPayloads[0].Type)
		assert.Equal(t, eventData, deliveredPayloads[0].Data)
	})

	t.Run("Signature Validation", func(t *testing.T) {
		manager := NewWebhookManager(storage, logger)

		payload := WebhookPayload{
			ID:        uuid.New().String(),
			Type:      "test.event",
			Data:      json.RawMessage(`{"test": "data"}`),
			Timestamp: time.Now(),
		}

		secret := "test-secret"
		signature := manager.generateSignature(secret, payload)
		assert.NotEmpty(t, signature)

		// Verify signature with different secret
		differentSignature := manager.generateSignature("different-secret", payload)
		assert.NotEqual(t, signature, differentSignature)
	})

	t.Run("Circuit Breaker", func(t *testing.T) {
		failureCount := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			failureCount++
			if failureCount <= 3 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		manager := NewWebhookManager(storage, logger)

		config := WebhookConfig{
			ID:         uuid.New().String(),
			URL:        server.URL,
			Secret:     "test-secret",
			EventTypes: []string{"test.event"},
		}

		err := manager.Subscribe(ctx, config)
		require.NoError(t, err)

		// Send events that will trigger circuit breaker
		for i := 0; i < 5; i++ {
			eventData := json.RawMessage(`{"test": "data"}`)
			err = manager.Notify(ctx, "test.event", eventData)
			require.NoError(t, err)
			time.Sleep(50 * time.Millisecond)
		}

		// Verify webhook was deactivated
		webhook, err := manager.GetWebhook(ctx, config.ID)
		require.NoError(t, err)
		assert.False(t, webhook.Active)
	})

	t.Run("Validation", func(t *testing.T) {
		manager := NewWebhookManager(storage, logger)

		testCases := []struct {
			name        string
			config      WebhookConfig
			expectError bool
		}{
			{
				name: "Valid Config",
				config: WebhookConfig{
					ID:         uuid.New().String(),
					URL:        "https://example.com/webhook",
					Secret:     "test-secret",
					EventTypes: []string{"test.event"},
				},
				expectError: false,
			},
			{
				name: "Missing ID",
				config: WebhookConfig{
					URL:        "https://example.com/webhook",
					Secret:     "test-secret",
					EventTypes: []string{"test.event"},
				},
				expectError: true,
			},
			{
				name: "Missing URL",
				config: WebhookConfig{
					ID:         uuid.New().String(),
					Secret:     "test-secret",
					EventTypes: []string{"test.event"},
				},
				expectError: true,
			},
			{
				name: "Missing Secret",
				config: WebhookConfig{
					ID:         uuid.New().String(),
					URL:        "https://example.com/webhook",
					EventTypes: []string{"test.event"},
				},
				expectError: true,
			},
			{
				name: "No Event Types",
				config: WebhookConfig{
					ID:         uuid.New().String(),
					URL:        "https://example.com/webhook",
					Secret:     "test-secret",
					EventTypes: []string{},
				},
				expectError: true,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				err := manager.Subscribe(ctx, tc.config)
				if tc.expectError {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})
}