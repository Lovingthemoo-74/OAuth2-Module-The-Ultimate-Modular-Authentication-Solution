package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/google/uuid"
	"github.com/sony/gobreaker"
	"go.uber.org/zap"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

const (
	webhookPrefix = "webhook:"
	maxRetries    = 5
)

// WebhookConfig represents a webhook subscription configuration
type WebhookConfig struct {
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Secret      string   `json:"secret"`
	EventTypes  []string `json:"event_types"`
	RetryCount  int      `json:"retry_count"`
	CreatedAt   time.Time `json:"created_at"`
	LastSuccess time.Time `json:"last_success,omitempty"`
	LastFailure time.Time `json:"last_failure,omitempty"`
	Active      bool     `json:"active"`
}

// WebhookPayload represents the payload sent to webhook endpoints
type WebhookPayload struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Data      json.RawMessage `json:"data"`
	Timestamp time.Time       `json:"timestamp"`
	Signature string          `json:"signature"`
}

// WebhookManager handles webhook subscriptions and delivery
type WebhookManager struct {
	storage    *redis.RedisStorage
	httpClient *http.Client
	breaker    *gobreaker.CircuitBreaker
	logger     *zap.Logger
	mu         sync.RWMutex
}

// NewWebhookManager creates a new webhook manager
func NewWebhookManager(storage *redis.RedisStorage, logger *zap.Logger) *WebhookManager {
	// Configure transport with modern defaults
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	// Configure circuit breaker
	breakerSettings := gobreaker.Settings{
		Name:    "webhook-delivery",
		Timeout: 60 * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
			return counts.Requests >= 3 && failureRatio >= 0.6
		},
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			logger.Info("Circuit breaker state changed",
				zap.String("name", name),
				zap.String("from", from.String()),
				zap.String("to", to.String()))
		},
	}

	return &WebhookManager{
		storage: storage,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   30 * time.Second,
		},
		breaker: gobreaker.NewCircuitBreaker(breakerSettings),
		logger:  logger,
	}
}

// Subscribe creates a new webhook subscription
func (m *WebhookManager) Subscribe(ctx context.Context, config WebhookConfig) error {
	if err := m.validateConfig(config); err != nil {
		return fmt.Errorf("invalid webhook config: %w", err)
	}

	config.CreatedAt = time.Now()
	config.Active = true

	data, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	key := fmt.Sprintf("%s%s", webhookPrefix, config.ID)
	if err := m.storage.Set(ctx, key, string(data)); err != nil {
		return fmt.Errorf("failed to store webhook config: %w", err)
	}

	m.logger.Info("Webhook subscribed",
		zap.String("id", config.ID),
		zap.String("url", config.URL),
		zap.Strings("event_types", config.EventTypes))

	return nil
}

// Unsubscribe removes a webhook subscription
func (m *WebhookManager) Unsubscribe(ctx context.Context, id string) error {
	key := fmt.Sprintf("%s%s", webhookPrefix, id)
	if err := m.storage.Del(ctx, key); err != nil {
		return fmt.Errorf("failed to delete webhook: %w", err)
	}

	m.logger.Info("Webhook unsubscribed", zap.String("id", id))
	return nil
}

// GetWebhook retrieves a webhook configuration
func (m *WebhookManager) GetWebhook(ctx context.Context, id string) (*WebhookConfig, error) {
	key := fmt.Sprintf("%s%s", webhookPrefix, id)
	data, err := m.storage.Get(ctx, key)
	if err != nil {
		if err == redis.ErrKeyNotFound {
			return nil, fmt.Errorf("webhook not found: %s", id)
		}
		return nil, fmt.Errorf("failed to get webhook: %w", err)
	}

	var config WebhookConfig
	if err := json.Unmarshal([]byte(data), &config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &config, nil
}

// ListWebhooks retrieves all webhook configurations
func (m *WebhookManager) ListWebhooks(ctx context.Context) ([]WebhookConfig, error) {
	pattern := fmt.Sprintf("%s*", webhookPrefix)
	keys, err := m.storage.Keys(ctx, pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to list webhooks: %w", err)
	}

	var configs []WebhookConfig
	for _, key := range keys {
		data, err := m.storage.Get(ctx, key)
		if err != nil {
			m.logger.Warn("Failed to get webhook config",
				zap.String("key", key),
				zap.Error(err))
			continue
		}

		var config WebhookConfig
		if err := json.Unmarshal([]byte(data), &config); err != nil {
			m.logger.Warn("Failed to unmarshal webhook config",
				zap.String("key", key),
				zap.Error(err))
			continue
		}

		configs = append(configs, config)
	}

	return configs, nil
}

// Notify sends an event to all subscribed webhooks
func (m *WebhookManager) Notify(ctx context.Context, eventType string, data json.RawMessage) error {
	webhooks, err := m.ListWebhooks(ctx)
	if err != nil {
		return fmt.Errorf("failed to list webhooks: %w", err)
	}

	var wg sync.WaitGroup
	for _, webhook := range webhooks {
		if !webhook.Active {
			continue
		}

		if !containsString(webhook.EventTypes, eventType) {
			continue
		}

		wg.Add(1)
		go func(w WebhookConfig) {
			defer wg.Done()
			m.deliverWebhook(ctx, w, eventType, data)
		}(webhook)
	}

	wg.Wait()
	return nil
}

// deliverWebhook sends an event to a specific webhook with retries and circuit breaking
func (m *WebhookManager) deliverWebhook(ctx context.Context, webhook WebhookConfig, eventType string, data json.RawMessage) {
	payload := WebhookPayload{
		ID:        uuid.New().String(),
		Type:      eventType,
		Data:      data,
		Timestamp: time.Now(),
	}

	// Generate signature
	signature := m.generateSignature(webhook.Secret, payload)
	payload.Signature = signature

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		m.logger.Error("Failed to marshal webhook payload",
			zap.String("webhook_id", webhook.ID),
			zap.Error(err))
		m.updateWebhookStatus(ctx, webhook.ID, false, err)
		return
	}

	// Create exponential backoff
	expBackoff := backoff.NewExponentialBackOff()
	expBackoff.MaxElapsedTime = 5 * time.Minute

	// Delivery function
	operation := func() error {
		return m.breaker.Execute(func() error {
			req, err := http.NewRequestWithContext(ctx, "POST", webhook.URL, bytes.NewBuffer(payloadBytes))
			if err != nil {
				return backoff.Permanent(err)
			}

			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Webhook-ID", webhook.ID)
			req.Header.Set("X-Webhook-Signature", signature)
			req.Header.Set("User-Agent", "OAuth2-Webhook/1.0")

			resp, err := m.httpClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}

			return fmt.Errorf("webhook delivery failed with status: %d", resp.StatusCode)
		})
	}

	// Attempt delivery with backoff
	err = backoff.Retry(operation, expBackoff)
	if err != nil {
		m.logger.Error("Webhook delivery failed after retries",
			zap.String("webhook_id", webhook.ID),
			zap.Error(err))
		m.updateWebhookStatus(ctx, webhook.ID, false, err)
		return
	}

	m.logger.Info("Webhook delivered successfully",
		zap.String("webhook_id", webhook.ID),
		zap.String("event_type", eventType))
	m.updateWebhookStatus(ctx, webhook.ID, true, nil)
}

// updateWebhookStatus updates the webhook's status after delivery
func (m *WebhookManager) updateWebhookStatus(ctx context.Context, id string, success bool, err error) {
	webhook, getErr := m.GetWebhook(ctx, id)
	if getErr != nil {
		m.logger.Error("Failed to get webhook for status update",
			zap.String("webhook_id", id),
			zap.Error(getErr))
		return
	}

	if success {
		webhook.LastSuccess = time.Now()
		webhook.RetryCount = 0
	} else {
		webhook.LastFailure = time.Now()
		webhook.RetryCount++
		if webhook.RetryCount >= maxRetries {
			webhook.Active = false
			m.logger.Warn("Webhook deactivated due to too many failures",
				zap.String("webhook_id", id))
		}
	}

	data, marshalErr := json.Marshal(webhook)
	if marshalErr != nil {
		m.logger.Error("Failed to marshal webhook config",
			zap.String("webhook_id", id),
			zap.Error(marshalErr))
		return
	}

	key := fmt.Sprintf("%s%s", webhookPrefix, id)
	if err := m.storage.Set(ctx, key, string(data)); err != nil {
		m.logger.Error("Failed to update webhook status",
			zap.String("webhook_id", id),
			zap.Error(err))
	}
}

// generateSignature creates an HMAC signature for the payload
func (m *WebhookManager) generateSignature(secret string, payload WebhookPayload) string {
	// Create a copy of payload without the signature field
	signPayload := WebhookPayload{
		ID:        payload.ID,
		Type:      payload.Type,
		Data:      payload.Data,
		Timestamp: payload.Timestamp,
	}

	data, err := json.Marshal(signPayload)
	if err != nil {
		m.logger.Error("Failed to marshal payload for signature",
			zap.Error(err))
		return ""
	}

	h := hmac.New(sha256.New, []byte(secret))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// validateConfig validates webhook configuration
func (m *WebhookManager) validateConfig(config WebhookConfig) error {
	if config.ID == "" {
		return fmt.Errorf("webhook ID is required")
	}
	if config.URL == "" {
		return fmt.Errorf("webhook URL is required")
	}
	if config.Secret == "" {
		return fmt.Errorf("webhook secret is required")
	}
	if len(config.EventTypes) == 0 {
		return fmt.Errorf("at least one event type is required")
	}
	return nil
}

// containsString checks if a string slice contains a specific string
func containsString(slice []string, str string) bool {
	for _, s := range slice {
		if s == str {
			return true
		}
	}
	return false
}