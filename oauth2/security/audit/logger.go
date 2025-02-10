package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/company/oauth2-module/oauth2/common"
	"github.com/company/oauth2-module/oauth2/storage/redis"
	"go.uber.org/zap"
)

// EventType represents different types of audit events
type EventType string

const (
	// Authentication events
	EventLogin           EventType = "auth.login"
	EventLogout          EventType = "auth.logout"
	EventTokenIssue      EventType = "auth.token.issue"
	EventTokenRevoke     EventType = "auth.token.revoke"
	EventTokenRefresh    EventType = "auth.token.refresh"
	EventLoginFailed     EventType = "auth.login.failed"
	EventMFAEnabled      EventType = "auth.mfa.enabled"
	EventMFADisabled     EventType = "auth.mfa.disabled"
	EventMFAVerified     EventType = "auth.mfa.verified"
	EventPasswordChange  EventType = "auth.password.change"
	EventPasswordReset   EventType = "auth.password.reset"

	// Authorization events
	EventScopeGrant      EventType = "authz.scope.grant"
	EventScopeRevoke     EventType = "authz.scope.revoke"
	EventAccessDenied    EventType = "authz.access.denied"
	EventRoleAssign      EventType = "authz.role.assign"
	EventRoleRevoke      EventType = "authz.role.revoke"

	// User management events
	EventUserCreate      EventType = "user.create"
	EventUserUpdate      EventType = "user.update"
	EventUserDelete      EventType = "user.delete"
	EventUserLock        EventType = "user.lock"
	EventUserUnlock      EventType = "user.unlock"

	// Client management events
	EventClientCreate    EventType = "client.create"
	EventClientUpdate    EventType = "client.update"
	EventClientDelete    EventType = "client.delete"
	EventClientSecret    EventType = "client.secret.rotate"

	// System events
	EventConfigChange    EventType = "system.config.change"
	EventKeyRotation     EventType = "system.key.rotation"
	EventBackupCreate    EventType = "system.backup.create"
	EventBackupRestore   EventType = "system.backup.restore"
	EventSystemStartup   EventType = "system.startup"
	EventSystemShutdown  EventType = "system.shutdown"
)

// Severity represents the severity level of an audit event
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityError    Severity = "error"
	SeverityCritical Severity = "critical"
)

// Event represents an audit event
type Event struct {
	ID          string                 `json:"id"`
	Type        EventType             `json:"type"`
	Timestamp   time.Time             `json:"timestamp"`
	UserID      string                `json:"user_id,omitempty"`
	ClientID    string                `json:"client_id,omitempty"`
	IP          string                `json:"ip,omitempty"`
	UserAgent   string                `json:"user_agent,omitempty"`
	RequestID   string                `json:"request_id,omitempty"`
	SessionID   string                `json:"session_id,omitempty"`
	Action      string                `json:"action"`
	Status      string                `json:"status"`
	Severity    Severity              `json:"severity"`
	Details     map[string]interface{} `json:"details,omitempty"`
	Error       string                `json:"error,omitempty"`
}

// Logger handles audit logging
type Logger struct {
	storage *redis.RedisStorage
	logger  *zap.Logger
}

// NewLogger creates a new audit logger
func NewLogger(storage *redis.RedisStorage, logger *zap.Logger) *Logger {
	return &Logger{
		storage: storage,
		logger:  logger,
	}
}

// Log records an audit event
func (l *Logger) Log(ctx context.Context, event Event) error {
	// Set timestamp if not set
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}

	// Generate ID if not set
	if event.ID == "" {
		event.ID = common.GenerateUUID()
	}

	// Validate event
	if err := l.validateEvent(event); err != nil {
		return fmt.Errorf("invalid audit event: %w", err)
	}

	// Convert event to JSON
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal audit event: %w", err)
	}

	// Store event in Redis
	key := fmt.Sprintf("audit:%s", event.ID)
	if err := l.storage.Set(ctx, key, string(data)); err != nil {
		return fmt.Errorf("failed to store audit event: %w", err)
	}

	// Add to time-based index
	timeKey := fmt.Sprintf("audit:time:%s", event.Timestamp.Format("2006-01-02"))
	if err := l.storage.SAdd(ctx, timeKey, event.ID); err != nil {
		l.logger.Error("Failed to add audit event to time index",
			zap.Error(err),
			zap.String("event_id", event.ID))
	}

	// Add to type-based index
	typeKey := fmt.Sprintf("audit:type:%s", event.Type)
	if err := l.storage.SAdd(ctx, typeKey, event.ID); err != nil {
		l.logger.Error("Failed to add audit event to type index",
			zap.Error(err),
			zap.String("event_id", event.ID))
	}

	// Add to user-based index if applicable
	if event.UserID != "" {
		userKey := fmt.Sprintf("audit:user:%s", event.UserID)
		if err := l.storage.SAdd(ctx, userKey, event.ID); err != nil {
			l.logger.Error("Failed to add audit event to user index",
				zap.Error(err),
				zap.String("event_id", event.ID))
		}
	}

	// Log to application logger
	l.logger.Info("Audit event recorded",
		zap.String("event_id", event.ID),
		zap.String("type", string(event.Type)),
		zap.String("severity", string(event.Severity)),
		zap.String("status", event.Status))

	return nil
}

// Query retrieves audit events based on criteria
func (l *Logger) Query(ctx context.Context, params QueryParams) ([]Event, error) {
	var eventIDs []string
	var err error

	// Query by time range
	if !params.StartTime.IsZero() && !params.EndTime.IsZero() {
		eventIDs, err = l.queryByTimeRange(ctx, params.StartTime, params.EndTime)
	} else if params.UserID != "" {
		// Query by user
		eventIDs, err = l.storage.SMembers(ctx, fmt.Sprintf("audit:user:%s", params.UserID))
	} else if params.Type != "" {
		// Query by type
		eventIDs, err = l.storage.SMembers(ctx, fmt.Sprintf("audit:type:%s", params.Type))
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query audit events: %w", err)
	}

	// Retrieve events
	events := make([]Event, 0, len(eventIDs))
	for _, id := range eventIDs {
		data, err := l.storage.Get(ctx, fmt.Sprintf("audit:%s", id))
		if err != nil {
			l.logger.Error("Failed to retrieve audit event",
				zap.Error(err),
				zap.String("event_id", id))
			continue
		}

		var event Event
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			l.logger.Error("Failed to unmarshal audit event",
				zap.Error(err),
				zap.String("event_id", id))
			continue
		}

		// Apply filters
		if l.matchesFilters(event, params) {
			events = append(events, event)
		}
	}

	return events, nil
}

// QueryParams defines parameters for querying audit events
type QueryParams struct {
	StartTime  time.Time
	EndTime    time.Time
	UserID     string
	ClientID   string
	Type       EventType
	Severity   Severity
	Status     string
}

// Helper functions

func (l *Logger) validateEvent(event Event) error {
	if event.Type == "" {
		return fmt.Errorf("event type is required")
	}
	if event.Action == "" {
		return fmt.Errorf("event action is required")
	}
	if event.Status == "" {
		return fmt.Errorf("event status is required")
	}
	if event.Severity == "" {
		return fmt.Errorf("event severity is required")
	}
	return nil
}

func (l *Logger) queryByTimeRange(ctx context.Context, start, end time.Time) ([]string, error) {
	var eventIDs []string
	current := start

	for !current.After(end) {
		key := fmt.Sprintf("audit:time:%s", current.Format("2006-01-02"))
		ids, err := l.storage.SMembers(ctx, key)
		if err != nil {
			return nil, err
		}
		eventIDs = append(eventIDs, ids...)
		current = current.AddDate(0, 0, 1)
	}

	return eventIDs, nil
}

func (l *Logger) matchesFilters(event Event, params QueryParams) bool {
	if params.UserID != "" && event.UserID != params.UserID {
		return false
	}
	if params.ClientID != "" && event.ClientID != params.ClientID {
		return false
	}
	if params.Type != "" && event.Type != params.Type {
		return false
	}
	if params.Severity != "" && event.Severity != params.Severity {
		return false
	}
	if params.Status != "" && event.Status != params.Status {
		return false
	}
	return true
}