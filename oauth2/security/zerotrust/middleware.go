package zerotrust

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "time"

    "github.com/company/oauth2-module/oauth2/monitoring"
)

// Middleware provides zero-trust security for requests
type Middleware struct {
    manager *TrustManager
    monitor monitoring.Monitor
}

// Config represents middleware configuration
type Config struct {
    RequiredLevel   TrustLevel
    ScoreThreshold  float64
    EnforcementMode string
    CacheTimeout    time.Duration
}

// NewMiddleware creates a new zero-trust middleware
func NewMiddleware(manager *TrustManager, monitor monitoring.Monitor, config Config) *Middleware {
    return &Middleware{
        manager: manager,
        monitor: monitor,
    }
}

// Handler wraps an HTTP handler with zero-trust security
func (m *Middleware) Handler(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Extract request context
        ctx := r.Context()
        userID := r.Header.Get("X-User-ID")
        clientID := r.Header.Get("X-Client-ID")

        // Create security request
        req := &Request{
            ID:        r.Header.Get("X-Request-ID"),
            UserID:    userID,
            ClientID:  clientID,
            Resource:  r.URL.Path,
            Action:    r.Method,
            Timestamp: time.Now(),
            Context:   extractRequestContext(r),
        }

        // Evaluate request
        decision, err := m.manager.EvaluateRequest(ctx, req)
        if err != nil {
            m.handleError(w, r, "trust-evaluation-failed", err)
            return
        }

        // Check decision
        if !decision.Allowed {
            m.handleDenied(w, r, decision)
            return
        }

        // Add trust context to request
        ctx = context.WithValue(ctx, "trust_level", decision.Level)
        ctx = context.WithValue(ctx, "trust_score", decision.Score)
        r = r.WithContext(ctx)

        // Add trust headers
        w.Header().Set("X-Trust-Level", fmt.Sprintf("%d", decision.Level))
        w.Header().Set("X-Trust-Score", fmt.Sprintf("%.2f", decision.Score))

        // Process request
        next.ServeHTTP(w, r)
    })
}

// extractRequestContext extracts context from request
func extractRequestContext(r *http.Request) map[string]interface{} {
    context := make(map[string]interface{})

    // Add request metadata
    context["ip"] = r.RemoteAddr
    context["user_agent"] = r.UserAgent()
    context["referer"] = r.Referer()
    context["protocol"] = r.Proto

    // Add request headers
    headers := make(map[string]string)
    for name, values := range r.Header {
        if len(values) > 0 {
            headers[name] = values[0]
        }
    }
    context["headers"] = headers

    // Add TLS information if available
    if r.TLS != nil {
        context["tls_version"] = r.TLS.Version
        context["cipher_suite"] = r.TLS.CipherSuite
    }

    return context
}

// handleError handles middleware errors
func (m *Middleware) handleError(w http.ResponseWriter, r *http.Request, code string, err error) {
    m.monitor.Error(code, err, map[string]interface{}{
        "path":   r.URL.Path,
        "method": r.Method,
    })

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusInternalServerError)
    json.NewEncoder(w).Encode(map[string]interface{}{
        "error":   code,
        "message": err.Error(),
    })
}

// handleDenied handles denied requests
func (m *Middleware) handleDenied(w http.ResponseWriter, r *http.Request, decision *Decision) {
    m.monitor.Warning("request-denied", map[string]interface{}{
        "path":     r.URL.Path,
        "method":   r.Method,
        "level":    decision.Level,
        "score":    decision.Score,
        "reason":   decision.Reason,
    })

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusForbidden)
    json.NewEncoder(w).Encode(map[string]interface{}{
        "error":   "access_denied",
        "message": decision.Reason,
        "level":   decision.Level,
        "score":   decision.Score,
    })
}

// PolicyBuilder helps build zero-trust policies
type PolicyBuilder struct {
    policy *Policy
}

// NewPolicyBuilder creates a new policy builder
func NewPolicyBuilder(id string) *PolicyBuilder {
    return &PolicyBuilder{
        policy: &Policy{
            ID:       id,
            Factors:  make([]string, 0),
        },
    }
}

// WithName sets the policy name
func (b *PolicyBuilder) WithName(name string) *PolicyBuilder {
    b.policy.Name = name
    return b
}

// WithLevel sets the required trust level
func (b *PolicyBuilder) WithLevel(level TrustLevel) *PolicyBuilder {
    b.policy.RequiredLevel = level
    return b
}

// WithThreshold sets the score threshold
func (b *PolicyBuilder) WithThreshold(threshold float64) *PolicyBuilder {
    b.policy.ScoreThreshold = threshold
    return b
}

// WithFactor adds a trust factor
func (b *PolicyBuilder) WithFactor(factor string) *PolicyBuilder {
    b.policy.Factors = append(b.policy.Factors, factor)
    return b
}

// WithValidator sets the validation function
func (b *PolicyBuilder) WithValidator(fn ValidateFunc) *PolicyBuilder {
    b.policy.ValidateFunc = fn
    return b
}

// Build creates the policy
func (b *PolicyBuilder) Build() *Policy {
    return b.policy
}

// Example usage:
//
// manager := NewTrustManager(monitor, logger)
// middleware := NewMiddleware(manager, monitor, Config{
//     RequiredLevel:   TrustLevelMedium,
//     ScoreThreshold:  0.7,
//     EnforcementMode: "strict",
//     CacheTimeout:    5 * time.Minute,
// })
//
// // Create policy
// policy := NewPolicyBuilder("api-access").
//     WithName("API Access Policy").
//     WithLevel(TrustLevelMedium).
//     WithThreshold(0.7).
//     WithFactor("authentication").
//     WithFactor("device_trust").
//     WithValidator(func(ctx context.Context, req *Request) (*Decision, error) {
//         // Implement validation logic
//         return &Decision{
//             Allowed: true,
//             Level:   TrustLevelHigh,
//             Score:   0.9,
//             Reason:  "all checks passed",
//         }, nil
//     }).
//     Build()
//
// // Add policy
// manager.AddPolicy(policy)
//
// // Use middleware
// http.Handle("/api/", middleware.Handler(apiHandler))