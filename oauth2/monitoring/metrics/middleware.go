package metrics

import (
    "net/http"
    "runtime"
    "strconv"
    "time"
)

// MetricsMiddleware handles metrics collection for HTTP requests
type MetricsMiddleware struct{}

// NewMetricsMiddleware creates a new metrics middleware
func NewMetricsMiddleware() *MetricsMiddleware {
    // Start system metrics collection
    go collectSystemMetrics()
    return &MetricsMiddleware{}
}

// Collect middleware collects request metrics
func (m *MetricsMiddleware) Collect(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        
        // Create response wrapper to capture status code
        rw := newResponseWriter(w)

        // Process request
        next.ServeHTTP(rw, r)

        // Record metrics
        duration := time.Since(start).Seconds()
        status := strconv.Itoa(rw.status)
        
        // Record request duration
        RecordRequestDuration(r.URL.Path, r.Method, status, duration)

        // Update active sessions for specific endpoints
        if r.URL.Path == "/oauth2/token" && rw.status == http.StatusOK {
            ActiveSessions.Inc()
        }
    })
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
    http.ResponseWriter
    status int
}

func newResponseWriter(w http.ResponseWriter) *responseWriter {
    return &responseWriter{
        ResponseWriter: w,
        status:        http.StatusOK, // Default status
    }
}

func (rw *responseWriter) WriteHeader(status int) {
    rw.status = status
    rw.ResponseWriter.WriteHeader(status)
}

// collectSystemMetrics periodically collects system metrics
func collectSystemMetrics() {
    ticker := time.NewTicker(15 * time.Second)
    defer ticker.Stop()

    for range ticker.C {
        // Update goroutine count
        UpdateGoroutineCount(float64(runtime.NumGoroutine()))

        // Update memory statistics
        var memStats runtime.MemStats
        runtime.ReadMemStats(&memStats)

        UpdateMemoryUsage("heap", float64(memStats.HeapAlloc))
        UpdateMemoryUsage("stack", float64(memStats.StackInuse))
        UpdateMemoryUsage("system", float64(memStats.Sys))
        UpdateMemoryUsage("gc_pause", float64(memStats.PauseTotalNs))
    }
}

// RecordTokenOperation records token-related operations
func RecordTokenOperation(operation string, tokenType string, success bool) {
    if success {
        RecordTokenIssued(tokenType)
    }
    status := "success"
    if !success {
        status = "failure"
    }
    RecordTokenValidation(status)
}

// RecordAuthOperation records authentication operations
func RecordAuthOperation(grantType string, success bool) {
    status := "success"
    if !success {
        status = "failure"
    }
    RecordAuthAttempt(status, grantType)
}

// RecordSecurityEvent records security-related events
func RecordSecurityEvent(eventType string, clientID string) {
    switch eventType {
    case "ip_block":
        RecordIPBlock("security_policy")
    case "rate_limit":
        RecordRateLimit("/oauth2/token")
    case "failed_login":
        RecordFailedLogin(clientID)
    }
}

// RecordCacheEvent records cache operations
func RecordCacheEvent(cacheType string, hit bool) {
    RecordCacheOperation(cacheType, hit)
}

// RecordDBOperation records database operations with timing
func RecordDBOperation(operation string, duration time.Duration, success bool) {
    status := "success"
    if !success {
        status = "failure"
    }
    RecordDatabaseOperation(operation, status)
    RecordDatabaseLatency(operation, duration.Seconds())
}