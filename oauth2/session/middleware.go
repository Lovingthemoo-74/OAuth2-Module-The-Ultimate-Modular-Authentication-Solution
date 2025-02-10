package session

import (
	"context"
	"net/http"
	"strings"
)

type contextKey string

const (
	SessionContextKey contextKey = "session"
	SessionIDHeader  string     = "X-Session-ID"
)

// SessionMiddleware handles session validation and activity tracking
type SessionMiddleware struct {
	manager *SessionManager
}

// NewSessionMiddleware creates a new session middleware
func NewSessionMiddleware(manager *SessionManager) *SessionMiddleware {
	return &SessionMiddleware{
		manager: manager,
	}
}

// ValidateSession middleware validates the session and updates activity
func (m *SessionMiddleware) ValidateSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sessionID := extractSessionID(r)
		if sessionID == "" {
			http.Error(w, "No session ID provided", http.StatusUnauthorized)
			return
		}

		// Get and validate session
		session, err := m.manager.GetSession(r.Context(), sessionID)
		if err != nil {
			switch err {
			case ErrSessionNotFound:
				http.Error(w, "Session not found", http.StatusUnauthorized)
			case ErrSessionExpired:
				http.Error(w, "Session expired", http.StatusUnauthorized)
			default:
				http.Error(w, "Invalid session", http.StatusUnauthorized)
			}
			return
		}

		// Update session activity
		if err := m.manager.UpdateActivity(r.Context(), sessionID); err != nil {
			http.Error(w, "Failed to update session", http.StatusInternalServerError)
			return
		}

		// Add session to context
		ctx := context.WithValue(r.Context(), SessionContextKey, session)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireSession middleware ensures a valid session exists
func (m *SessionMiddleware) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := GetSessionFromContext(r.Context())
		if !ok {
			http.Error(w, "No valid session", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireScope middleware ensures the session has the required scope
func (m *SessionMiddleware) RequireScope(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			session, ok := GetSessionFromContext(r.Context())
			if !ok {
				http.Error(w, "No valid session", http.StatusUnauthorized)
				return
			}

			if !hasScope(session.Scopes, scope) {
				http.Error(w, "Insufficient scope", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// GetSessionFromContext retrieves the session from the context
func GetSessionFromContext(ctx context.Context) (*Session, bool) {
	session, ok := ctx.Value(SessionContextKey).(*Session)
	return session, ok
}

// extractSessionID extracts the session ID from the request headers
func extractSessionID(r *http.Request) string {
	// Try X-Session-ID header first
	sessionID := r.Header.Get(SessionIDHeader)
	if sessionID != "" {
		return sessionID
	}

	// Try Authorization header with "Session" scheme
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Session ") {
		return auth[8:]
	}

	return ""
}

// hasScope checks if the given scopes include the required scope
func hasScope(scopes []string, requiredScope string) bool {
	for _, scope := range scopes {
		if scope == requiredScope {
			return true
		}
	}
	return false
}