package audit

import (
	"context"
	"net/http"
	"time"

	"github.com/company/oauth2-module/oauth2/common"
	"go.uber.org/zap"
)

// ContextKey type for context values
type ContextKey string

const (
	// Context keys
	RequestIDKey  ContextKey = "request_id"
	SessionIDKey  ContextKey = "session_id"
	UserIDKey     ContextKey = "user_id"
	ClientIDKey   ContextKey = "client_id"
)

// Middleware provides audit logging middleware
type Middleware struct {
	logger *Logger
	zap    *zap.Logger
}

// NewMiddleware creates a new audit middleware
func NewMiddleware(logger *Logger, zap *zap.Logger) *Middleware {
	return &Middleware{
		logger: logger,
		zap:    zap,
	}
}

// Handler returns the audit logging middleware handler
func (m *Middleware) Handler() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			startTime := time.Now()

			// Create response wrapper to capture status code
			rw := newResponseWriter(w)

			// Extract context values
			requestID := r.Context().Value(RequestIDKey).(string)
			sessionID := getContextString(r.Context(), SessionIDKey)
			userID := getContextString(r.Context(), UserIDKey)
			clientID := getContextString(r.Context(), ClientIDKey)

			// Create audit event
			event := Event{
				Type:      getEventType(r),
				UserID:    userID,
				ClientID:  clientID,
				IP:        common.GetClientIP(r.Header),
				UserAgent: r.UserAgent(),
				RequestID: requestID,
				SessionID: sessionID,
				Action:    r.Method + " " + r.URL.Path,
				Severity:  SeverityInfo,
				Details: map[string]interface{}{
					"method":      r.Method,
					"path":        r.URL.Path,
					"query":       r.URL.RawQuery,
					"host":        r.Host,
					"protocol":    r.Proto,
					"remote_addr": r.RemoteAddr,
					"headers":     sanitizeHeaders(r.Header),
				},
			}

			// Call next handler
			next.ServeHTTP(rw, r)

			// Update event with response details
			event.Status = getStatus(rw.status)
			event.Details["status_code"] = rw.status
			event.Details["duration_ms"] = time.Since(startTime).Milliseconds()

			// Set severity based on status code
			if rw.status >= 500 {
				event.Severity = SeverityError
			} else if rw.status >= 400 {
				event.Severity = SeverityWarning
			}

			// Log audit event
			if err := m.logger.Log(r.Context(), event); err != nil {
				m.zap.Error("Failed to log audit event",
					zap.Error(err),
					zap.String("request_id", requestID))
			}
		})
	}
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	status int
}

func newResponseWriter(w http.ResponseWriter) *responseWriter {
	return &responseWriter{
		ResponseWriter: w,
		status:        http.StatusOK,
	}
}

func (rw *responseWriter) WriteHeader(status int) {
	rw.status = status
	rw.ResponseWriter.WriteHeader(status)
}

// Helper functions

func getContextString(ctx context.Context, key ContextKey) string {
	if v := ctx.Value(key); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getEventType(r *http.Request) EventType {
	path := r.URL.Path

	// Map paths to event types
	switch {
	case path == "/oauth/token":
		return EventTokenIssue
	case path == "/oauth/revoke":
		return EventTokenRevoke
	case path == "/oauth/login":
		return EventLogin
	case path == "/oauth/logout":
		return EventLogout
	case path == "/oauth/mfa/enable":
		return EventMFAEnabled
	case path == "/oauth/mfa/disable":
		return EventMFADisabled
	case path == "/oauth/password/change":
		return EventPasswordChange
	case path == "/oauth/password/reset":
		return EventPasswordReset
	default:
		return EventType("http." + r.Method)
	}
}

func getStatus(code int) string {
	switch {
	case code >= 500:
		return "error"
	case code >= 400:
		return "failed"
	case code >= 300:
		return "redirect"
	case code >= 200:
		return "success"
	default:
		return "unknown"
	}
}

func sanitizeHeaders(headers http.Header) map[string]string {
	// Copy headers to map, excluding sensitive ones
	sanitized := make(map[string]string)
	for k, v := range headers {
		switch k {
		case "Authorization", "Cookie", "Set-Cookie", "X-Api-Key":
			sanitized[k] = "[REDACTED]"
		default:
			if len(v) > 0 {
				sanitized[k] = v[0]
			}
		}
	}
	return sanitized
}

// Middleware helpers for setting context values

// WithRequestID adds a request ID to the context
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = common.GenerateUUID()
		}
		ctx := context.WithValue(r.Context(), RequestIDKey, requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// WithSessionID adds a session ID to the context
func WithSessionID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sessionID := r.Header.Get("X-Session-ID")
		if sessionID != "" {
			ctx := context.WithValue(r.Context(), SessionIDKey, sessionID)
			next.ServeHTTP(w, r.WithContext(ctx))
		} else {
			next.ServeHTTP(w, r)
		}
	})
}

// WithUserID adds a user ID to the context
func WithUserID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := r.Header.Get("X-User-ID")
		if userID != "" {
			ctx := context.WithValue(r.Context(), UserIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		} else {
			next.ServeHTTP(w, r)
		}
	})
}

// WithClientID adds a client ID to the context
func WithClientID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientID := r.Header.Get("X-Client-ID")
		if clientID != "" {
			ctx := context.WithValue(r.Context(), ClientIDKey, clientID)
			next.ServeHTTP(w, r.WithContext(ctx))
		} else {
			next.ServeHTTP(w, r)
		}
	})
}