package jwk

import (
    "encoding/json"
    "net/http"
    "sync/atomic"
    "time"

    "github.com/company/oauth2-module/oauth2/security/audit"
)

// HandlerConfig holds configuration for the JWKS handler
type HandlerConfig struct {
    Path           string
    CacheControl   string
    MaxAge         time.Duration
    StaleWhileRevalidate time.Duration
}

// DefaultHandlerConfig returns default handler configuration
func DefaultHandlerConfig() HandlerConfig {
    return HandlerConfig{
        Path:                 "/.well-known/jwks.json",
        CacheControl:        "public",
        MaxAge:             1 * time.Hour,
        StaleWhileRevalidate: 5 * time.Minute,
    }
}

// Handler provides HTTP handlers for JWK operations
type Handler struct {
    rotator     *KeyRotator
    config      HandlerConfig
    auditLogger *audit.Logger
    requestCount int64
}

// NewHandler creates a new JWK handler
func NewHandler(rotator *KeyRotator, config HandlerConfig, auditLogger *audit.Logger) *Handler {
    if config.Path == "" {
        config = DefaultHandlerConfig()
    }

    return &Handler{
        rotator:     rotator,
        config:      config,
        auditLogger: auditLogger,
    }
}

// ServeHTTP serves the JWKS endpoint
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    // Increment request counter
    atomic.AddInt64(&h.requestCount, 1)

    // Get JWKS
    jwks := h.rotator.GetJWKS()

    // Set headers
    w.Header().Set("Content-Type", "application/json")
    w.Header().Set("Cache-Control", h.getCacheControlHeader())

    // Log access
    h.logAccess(r, http.StatusOK)

    // Write response
    if err := json.NewEncoder(w).Encode(jwks); err != nil {
        h.logError(r, err)
        http.Error(w, "Internal server error", http.StatusInternalServerError)
        return
    }
}

// getCacheControlHeader builds the Cache-Control header
func (h *Handler) getCacheControlHeader() string {
    maxAge := int(h.config.MaxAge.Seconds())
    stale := int(h.config.StaleWhileRevalidate.Seconds())
    return fmt.Sprintf("%s, max-age=%d, stale-while-revalidate=%d", 
        h.config.CacheControl, maxAge, stale)
}

// logAccess logs successful JWKS access
func (h *Handler) logAccess(r *http.Request, status int) {
    if h.auditLogger == nil {
        return
    }

    h.auditLogger.Log(r.Context(), audit.Event{
        Type:        audit.EventJWKSAccess,
        Severity:    audit.SeverityInfo,
        IPAddress:  r.RemoteAddr,
        Resource:   r.URL.Path,
        Action:     "jwks_access",
        Status:     "success",
        StatusCode: status,
        Metadata: map[string]string{
            "method":        r.Method,
            "user_agent":   r.UserAgent(),
            "request_count": fmt.Sprintf("%d", atomic.LoadInt64(&h.requestCount)),
        },
    })
}

// logError logs JWKS access errors
func (h *Handler) logError(r *http.Request, err error) {
    if h.auditLogger == nil {
        return
    }

    h.auditLogger.Log(r.Context(), audit.Event{
        Type:        audit.EventJWKSError,
        Severity:    audit.SeverityError,
        IPAddress:  r.RemoteAddr,
        Resource:   r.URL.Path,
        Action:     "jwks_access",
        Status:     "error",
        Description: err.Error(),
        Metadata: map[string]string{
            "method":      r.Method,
            "user_agent": r.UserAgent(),
        },
    })
}

// GetRequestCount returns the total number of JWKS requests
func (h *Handler) GetRequestCount() int64 {
    return atomic.LoadInt64(&h.requestCount)
}

// Middleware wraps an http.Handler with JWK validation
func (h *Handler) Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Check if request is for JWKS endpoint
        if r.URL.Path == h.config.Path {
            h.ServeHTTP(w, r)
            return
        }

        // Pass through to next handler
        next.ServeHTTP(w, r)
    })
}