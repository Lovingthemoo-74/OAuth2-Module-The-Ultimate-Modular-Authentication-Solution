package middleware

import (
    "context"
    "errors"
    "net/http"
    "strings"

    "github.com/company/oauth2-module/oauth2/core"
    "github.com/company/oauth2-module/oauth2/storage/redis"
)

type contextKey string

const (
    ClaimsContextKey contextKey = "claims"
    UserIDContextKey contextKey = "user_id"
)

var (
    ErrNoToken          = errors.New("no token provided")
    ErrInvalidToken     = errors.New("invalid token")
    ErrInsufficientRole = errors.New("insufficient role")
    ErrInsufficientScope = errors.New("insufficient scope")
)

// AuthMiddleware handles token validation and authentication
type AuthMiddleware struct {
    tokenGenerator *core.TokenGenerator
    storage       *redis.RedisStorage
    bruteForce    *BruteForceProtection
}

// NewAuthMiddleware creates a new authentication middleware
func NewAuthMiddleware(tokenGenerator *core.TokenGenerator, storage *redis.RedisStorage) *AuthMiddleware {
    return &AuthMiddleware{
        tokenGenerator: tokenGenerator,
        storage:       storage,
        bruteForce:    NewBruteForceProtection(storage),
    }
}

// ValidateToken middleware validates JWT tokens
func (m *AuthMiddleware) ValidateToken(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Get client IP for brute force protection
        clientIP := r.Header.Get("X-Real-IP")
        if clientIP == "" {
            clientIP = r.Header.Get("X-Forwarded-For")
        }
        if clientIP == "" {
            clientIP = r.RemoteAddr
        }

        // Extract token and potential identifiers
        token := extractToken(r)
        if token == "" {
            http.Error(w, ErrNoToken.Error(), http.StatusUnauthorized)
            return
        }

        // Apply brute force protection using client IP and any available identifiers
        bruteForceHandler := m.bruteForce.Protect(clientIP)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // Check if token is revoked
            revoked, err := m.storage.IsTokenRevoked(r.Context(), token)
            if err != nil || revoked {
                http.Error(w, ErrInvalidToken.Error(), http.StatusUnauthorized)
                return
            }

            // Validate token
            claims, err := m.tokenGenerator.ValidateToken(token)
            if err != nil {
                http.Error(w, err.Error(), http.StatusUnauthorized)
                return
            }

            // If we have claims with a user ID, also protect against brute force by user ID
            if claims != nil && claims.UserID != "" {
                userBruteForceHandler := m.bruteForce.Protect(claims.UserID)(next)
                ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
                ctx = context.WithValue(ctx, UserIDContextKey, claims.UserID)
                userBruteForceHandler.ServeHTTP(w, r.WithContext(ctx))
                return
            }

            // Store claims in context
            ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
            ctx = context.WithValue(ctx, UserIDContextKey, claims.UserID)
            next.ServeHTTP(w, r.WithContext(ctx))
        }))

        bruteForceHandler.ServeHTTP(w, r)
    })
}

// RequireRole middleware ensures the user has the required role
func (m *AuthMiddleware) RequireRole(role string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            claims, ok := r.Context().Value(ClaimsContextKey).(*core.Claims)
            if !ok {
                http.Error(w, ErrInvalidToken.Error(), http.StatusUnauthorized)
                return
            }

            if !claims.HasRole(role) {
                http.Error(w, ErrInsufficientRole.Error(), http.StatusForbidden)
                return
            }

            next.ServeHTTP(w, r)
        })
    }
}

// RequireScope middleware ensures the user has the required scope
func (m *AuthMiddleware) RequireScope(scope string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            claims, ok := r.Context().Value(ClaimsContextKey).(*core.Claims)
            if !ok {
                http.Error(w, ErrInvalidToken.Error(), http.StatusUnauthorized)
                return
            }

            if !claims.HasScope(scope) {
                http.Error(w, ErrInsufficientScope.Error(), http.StatusForbidden)
                return
            }

            next.ServeHTTP(w, r)
        })
    }
}

// RequireAttribute middleware implements ABAC (Attribute Based Access Control)
func (m *AuthMiddleware) RequireAttribute(attributeCheck func(*core.Claims) bool) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            claims, ok := r.Context().Value(ClaimsContextKey).(*core.Claims)
            if !ok {
                http.Error(w, ErrInvalidToken.Error(), http.StatusUnauthorized)
                return
            }

            if !attributeCheck(claims) {
                http.Error(w, "attribute check failed", http.StatusForbidden)
                return
            }

            next.ServeHTTP(w, r)
        })
    }
}

// extractToken extracts the token from the Authorization header
func extractToken(r *http.Request) string {
    bearerToken := r.Header.Get("Authorization")
    if len(bearerToken) > 7 && strings.ToUpper(bearerToken[0:7]) == "BEARER " {
        return bearerToken[7:]
    }
    return ""
}

// GetUserID retrieves the user ID from the context
func GetUserID(ctx context.Context) (string, bool) {
    userID, ok := ctx.Value(UserIDContextKey).(string)
    return userID, ok
}

// GetClaims retrieves the claims from the context
func GetClaims(ctx context.Context) (*core.Claims, bool) {
    claims, ok := ctx.Value(ClaimsContextKey).(*core.Claims)
    return claims, ok
}