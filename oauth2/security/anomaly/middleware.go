package anomaly

import (
    "context"
    "encoding/json"
    "net/http"
    "time"

    "github.com/company/oauth2-module/oauth2/audit"
)

// Middleware provides anomaly detection for authentication requests
type Middleware struct {
    detector *Detector
    logger   audit.Logger
}

// Config represents middleware configuration
type Config struct {
    Thresholds Thresholds `json:"thresholds"`
    Actions    Actions    `json:"actions"`
}

// Actions defines actions to take on anomaly detection
type Actions struct {
    BlockScore     float64 `json:"block_score"`     // Score threshold for blocking
    MFAScore       float64 `json:"mfa_score"`       // Score threshold for requiring MFA
    NotifyScore    float64 `json:"notify_score"`    // Score threshold for notifications
    MaxRetries     int     `json:"max_retries"`     // Maximum retries before blocking
    BlockDuration  string  `json:"block_duration"`  // Duration to block suspicious IPs
}

// NewMiddleware creates a new anomaly detection middleware
func NewMiddleware(detector *Detector, logger audit.Logger) *Middleware {
    return &Middleware{
        detector: detector,
        logger:   logger,
    }
}

// Handler wraps an HTTP handler with anomaly detection
func (m *Middleware) Handler(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Extract authentication event details
        event := &Event{
            UserID:    r.Header.Get("X-User-ID"),     // Set by auth middleware
            ClientID:  r.Header.Get("X-Client-ID"),   // Set by auth middleware
            IP:        r.RemoteAddr,
            UserAgent: r.UserAgent(),
            Timestamp: time.Now(),
        }

        // Skip anomaly detection for certain paths
        if shouldSkip(r.URL.Path) {
            next.ServeHTTP(w, r)
            return
        }

        // Process event through anomaly detector
        isAnomalous, score, err := m.detector.ProcessEvent(r.Context(), event)
        if err != nil {
            m.logError(r.Context(), "Anomaly detection failed", err, event)
            // Continue processing but log the error
            next.ServeHTTP(w, r)
            return
        }

        // Take action based on anomaly score
        if action := m.determineAction(score); action != nil {
            m.handleAnomaly(w, r, event, score, action)
            return
        }

        // Continue normal processing
        next.ServeHTTP(w, r)

        // Update event success status after processing
        event.Success = w.Header().Get("X-Auth-Success") == "true"
        m.logEvent(r.Context(), event, score, isAnomalous)
    })
}

// determineAction determines what action to take based on anomaly score
func (m *Middleware) determineAction(score float64) *Action {
    config := m.getConfig()

    switch {
    case score >= config.Actions.BlockScore:
        return &Action{
            Type:     ActionBlock,
            Duration: parseDuration(config.Actions.BlockDuration, 24*time.Hour),
            Reason:   "Suspicious activity detected",
        }
    case score >= config.Actions.MFAScore:
        return &Action{
            Type:   ActionRequireMFA,
            Reason: "Additional verification required",
        }
    case score >= config.Actions.NotifyScore:
        return &Action{
            Type:   ActionNotify,
            Reason: "Unusual activity detected",
        }
    default:
        return nil
    }
}

// handleAnomaly handles detected anomalies
func (m *Middleware) handleAnomaly(w http.ResponseWriter, r *http.Request, event *Event, score float64, action *Action) {
    ctx := r.Context()

    switch action.Type {
    case ActionBlock:
        // Block the request
        m.blockRequest(w, r, event, score, action)

    case ActionRequireMFA:
        // Require MFA
        m.requireMFA(w, r, event, score, action)

    case ActionNotify:
        // Send notification but allow request
        m.notify(ctx, event, score, action)
        w.Header().Set("X-Security-Alert", "unusual-activity")
    }

    // Log the action
    m.logAction(ctx, event, score, action)
}

// blockRequest handles blocking suspicious requests
func (m *Middleware) blockRequest(w http.ResponseWriter, r *http.Request, event *Event, score float64, action *Action) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusForbidden)

    response := map[string]interface{}{
        "error":             "access_denied",
        "error_description": action.Reason,
        "block_duration":    action.Duration.String(),
    }

    json.NewEncoder(w).Encode(response)
}

// requireMFA handles requiring additional authentication
func (m *Middleware) requireMFA(w http.ResponseWriter, r *http.Request, event *Event, score float64, action *Action) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusUnauthorized)

    response := map[string]interface{}{
        "error":             "mfa_required",
        "error_description": action.Reason,
    }

    json.NewEncoder(w).Encode(response)
}

// notify sends notifications about suspicious activity
func (m *Middleware) notify(ctx context.Context, event *Event, score float64, action *Action) {
    notification := map[string]interface{}{
        "type":      "security_alert",
        "user_id":   event.UserID,
        "client_id": event.ClientID,
        "ip":        event.IP,
        "score":     score,
        "reason":    action.Reason,
        "time":      event.Timestamp,
    }

    if err := m.sendNotification(ctx, notification); err != nil {
        m.logError(ctx, "Failed to send notification", err, event)
    }
}

// Helper functions

func (m *Middleware) logEvent(ctx context.Context, event *Event, score float64, isAnomalous bool) {
    m.logger.Log(ctx, &audit.Event{
        Type:      "anomaly_detection",
        UserID:    event.UserID,
        ClientID:  event.ClientID,
        IP:        event.IP,
        Success:   event.Success,
        Timestamp: event.Timestamp,
        Details: map[string]interface{}{
            "score":        score,
            "is_anomalous": isAnomalous,
            "user_agent":   event.UserAgent,
        },
    })
}

func (m *Middleware) logAction(ctx context.Context, event *Event, score float64, action *Action) {
    m.logger.Log(ctx, &audit.Event{
        Type:      "security_action",
        UserID:    event.UserID,
        ClientID:  event.ClientID,
        IP:        event.IP,
        Success:   true,
        Timestamp: event.Timestamp,
        Details: map[string]interface{}{
            "action_type": action.Type,
            "reason":      action.Reason,
            "score":       score,
            "duration":    action.Duration,
        },
    })
}

func (m *Middleware) logError(ctx context.Context, message string, err error, event *Event) {
    m.logger.Log(ctx, &audit.Event{
        Type:      "anomaly_error",
        UserID:    event.UserID,
        ClientID:  event.ClientID,
        IP:        event.IP,
        Success:   false,
        Timestamp: event.Timestamp,
        Details: map[string]interface{}{
            "error":   err.Error(),
            "message": message,
        },
    })
}

func shouldSkip(path string) bool {
    // Skip health checks, metrics, etc.
    switch path {
    case "/health", "/metrics", "/ready":
        return true
    default:
        return false
    }
}

func parseDuration(s string, defaultDuration time.Duration) time.Duration {
    duration, err := time.ParseDuration(s)
    if err != nil {
        return defaultDuration
    }
    return duration
}

// Action types
const (
    ActionBlock      = "block"
    ActionRequireMFA = "require_mfa"
    ActionNotify     = "notify"
)

// Action represents a security action
type Action struct {
    Type     string
    Duration time.Duration
    Reason   string
}