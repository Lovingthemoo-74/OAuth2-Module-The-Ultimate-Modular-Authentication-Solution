package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/company/oauth2-module/oauth2/storage/redis"
)

const (
	// Key prefixes for Redis
	sessionPrefix = "session:"
	userSessionsPrefix = "user_sessions:"
	
	// Default timeouts
	DefaultAbsoluteTimeout = 24 * time.Hour    // Sessions expire after 24 hours
	DefaultIdleTimeout     = 30 * time.Minute  // Sessions expire after 30 minutes of inactivity
	DefaultMaxSessions    = 5                  // Maximum concurrent sessions per user
)

var (
	ErrSessionNotFound   = errors.New("session not found")
	ErrSessionExpired    = errors.New("session expired")
	ErrTooManySessions   = errors.New("too many active sessions")
	ErrInvalidSession    = errors.New("invalid session")
)

// SessionMetadata contains additional session information
type SessionMetadata struct {
	UserAgent    string    `json:"user_agent"`
	IPAddress    string    `json:"ip_address"`
	DeviceInfo   string    `json:"device_info"`
	LastActivity time.Time `json:"last_activity"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Session represents an active user session
type Session struct {
	ID        string          `json:"id"`
	UserID    string          `json:"user_id"`
	TokenID   string          `json:"token_id"`
	Metadata  SessionMetadata `json:"metadata"`
	Scopes    []string        `json:"scopes"`
}

// SessionManager handles session operations
type SessionManager struct {
	storage         *redis.RedisStorage
	absoluteTimeout time.Duration
	idleTimeout     time.Duration
	maxSessions     int
}

// NewSessionManager creates a new session manager
func NewSessionManager(storage *redis.RedisStorage, opts ...Option) *SessionManager {
	sm := &SessionManager{
		storage:         storage,
		absoluteTimeout: DefaultAbsoluteTimeout,
		idleTimeout:     DefaultIdleTimeout,
		maxSessions:     DefaultMaxSessions,
	}

	for _, opt := range opts {
		opt(sm)
	}

	return sm
}

// Option configures SessionManager
type Option func(*SessionManager)

// WithAbsoluteTimeout sets the absolute session timeout
func WithAbsoluteTimeout(d time.Duration) Option {
	return func(sm *SessionManager) {
		sm.absoluteTimeout = d
	}
}

// WithIdleTimeout sets the idle session timeout
func WithIdleTimeout(d time.Duration) Option {
	return func(sm *SessionManager) {
		sm.idleTimeout = d
	}
}

// WithMaxSessions sets the maximum number of concurrent sessions
func WithMaxSessions(n int) Option {
	return func(sm *SessionManager) {
		sm.maxSessions = n
	}
}

// CreateSession creates a new session for a user
func (sm *SessionManager) CreateSession(ctx context.Context, userID, tokenID string, metadata SessionMetadata, scopes []string) (*Session, error) {
	// Check concurrent sessions limit
	sessions, err := sm.GetUserSessions(ctx, userID)
	if err == nil && len(sessions) >= sm.maxSessions {
		return nil, ErrTooManySessions
	}

	// Generate secure session ID
	sessionID, err := generateSecureID(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate session ID: %w", err)
	}

	// Create session
	session := &Session{
		ID:      sessionID,
		UserID:  userID,
		TokenID: tokenID,
		Metadata: SessionMetadata{
			UserAgent:    metadata.UserAgent,
			IPAddress:   metadata.IPAddress,
			DeviceInfo:  metadata.DeviceInfo,
			LastActivity: time.Now(),
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now().Add(sm.absoluteTimeout),
		},
		Scopes: scopes,
	}

	// Store session
	if err := sm.storeSession(ctx, session); err != nil {
		return nil, err
	}

	// Add to user's sessions list
	if err := sm.addToUserSessions(ctx, userID, sessionID); err != nil {
		return nil, err
	}

	return session, nil
}

// GetSession retrieves a session by ID
func (sm *SessionManager) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	data, err := sm.storage.Get(ctx, sessionPrefix+sessionID)
	if err != nil {
		return nil, ErrSessionNotFound
	}

	var session Session
	if err := json.Unmarshal([]byte(data), &session); err != nil {
		return nil, ErrInvalidSession
	}

	// Check absolute timeout
	if time.Now().After(session.Metadata.ExpiresAt) {
		sm.InvalidateSession(ctx, sessionID)
		return nil, ErrSessionExpired
	}

	// Check idle timeout
	if time.Since(session.Metadata.LastActivity) > sm.idleTimeout {
		sm.InvalidateSession(ctx, sessionID)
		return nil, ErrSessionExpired
	}

	return &session, nil
}

// UpdateActivity updates the last activity timestamp
func (sm *SessionManager) UpdateActivity(ctx context.Context, sessionID string) error {
	session, err := sm.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}

	session.Metadata.LastActivity = time.Now()
	return sm.storeSession(ctx, session)
}

// InvalidateSession removes a session
func (sm *SessionManager) InvalidateSession(ctx context.Context, sessionID string) error {
	session, err := sm.GetSession(ctx, sessionID)
	if err != nil && err != ErrSessionExpired {
		return err
	}

	// Remove from user's sessions list
	if session != nil {
		sm.removeFromUserSessions(ctx, session.UserID, sessionID)
	}

	// Delete session
	return sm.storage.Del(ctx, sessionPrefix+sessionID)
}

// InvalidateUserSessions removes all sessions for a user
func (sm *SessionManager) InvalidateUserSessions(ctx context.Context, userID string) error {
	sessions, err := sm.GetUserSessions(ctx, userID)
	if err != nil {
		return err
	}

	for _, session := range sessions {
		if err := sm.InvalidateSession(ctx, session.ID); err != nil {
			return err
		}
	}

	return sm.storage.Del(ctx, userSessionsPrefix+userID)
}

// GetUserSessions gets all active sessions for a user
func (sm *SessionManager) GetUserSessions(ctx context.Context, userID string) ([]*Session, error) {
	data, err := sm.storage.Get(ctx, userSessionsPrefix+userID)
	if err != nil {
		return nil, nil
	}

	var sessionIDs []string
	if err := json.Unmarshal([]byte(data), &sessionIDs); err != nil {
		return nil, err
	}

	var sessions []*Session
	for _, id := range sessionIDs {
		if session, err := sm.GetSession(ctx, id); err == nil {
			sessions = append(sessions, session)
		}
	}

	return sessions, nil
}

// Helper functions

func (sm *SessionManager) storeSession(ctx context.Context, session *Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	return sm.storage.SetEX(ctx, sessionPrefix+session.ID, string(data), sm.absoluteTimeout)
}

func (sm *SessionManager) addToUserSessions(ctx context.Context, userID, sessionID string) error {
	sessions, _ := sm.GetUserSessions(ctx, userID)
	
	// Add new session ID
	sessionIDs := make([]string, 0)
	for _, s := range sessions {
		sessionIDs = append(sessionIDs, s.ID)
	}
	sessionIDs = append(sessionIDs, sessionID)

	data, err := json.Marshal(sessionIDs)
	if err != nil {
		return err
	}

	return sm.storage.SetEX(ctx, userSessionsPrefix+userID, string(data), sm.absoluteTimeout)
}

func (sm *SessionManager) removeFromUserSessions(ctx context.Context, userID, sessionID string) error {
	sessions, _ := sm.GetUserSessions(ctx, userID)
	
	// Remove session ID
	sessionIDs := make([]string, 0)
	for _, s := range sessions {
		if s.ID != sessionID {
			sessionIDs = append(sessionIDs, s.ID)
		}
	}

	data, err := json.Marshal(sessionIDs)
	if err != nil {
		return err
	}

	return sm.storage.SetEX(ctx, userSessionsPrefix+userID, string(data), sm.absoluteTimeout)
}

// generateSecureID generates a cryptographically secure random ID
func generateSecureID(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}