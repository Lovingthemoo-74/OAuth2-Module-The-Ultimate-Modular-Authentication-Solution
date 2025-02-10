package metrics

import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

var (
    // Authentication metrics
    AuthAttempts = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_auth_attempts_total",
            Help: "Total number of authentication attempts",
        },
        []string{"status", "grant_type"},
    )

    TokensIssued = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_tokens_issued_total",
            Help: "Total number of tokens issued",
        },
        []string{"type"}, // access_token, refresh_token
    )

    TokenValidations = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_token_validations_total",
            Help: "Total number of token validations",
        },
        []string{"status"},
    )

    // Request metrics
    RequestDuration = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "oauth2_request_duration_seconds",
            Help:    "Duration of HTTP requests",
            Buckets: prometheus.DefBuckets,
        },
        []string{"path", "method", "status"},
    )

    ActiveSessions = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "oauth2_active_sessions",
            Help: "Number of active sessions",
        },
    )

    // Rate limiting metrics
    RateLimitHits = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_rate_limit_hits_total",
            Help: "Total number of rate limit hits",
        },
        []string{"path"},
    )

    // Security metrics
    IPBlockEvents = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_ip_blocks_total",
            Help: "Total number of IP blocking events",
        },
        []string{"reason"},
    )

    FailedLogins = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_failed_logins_total",
            Help: "Total number of failed login attempts",
        },
        []string{"client_id"},
    )

    // Cache metrics
    CacheHits = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_cache_hits_total",
            Help: "Total number of cache hits",
        },
        []string{"cache_type"},
    )

    CacheMisses = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_cache_misses_total",
            Help: "Total number of cache misses",
        },
        []string{"cache_type"},
    )

    // Database metrics
    DatabaseOperations = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "oauth2_database_operations_total",
            Help: "Total number of database operations",
        },
        []string{"operation", "status"},
    )

    DatabaseLatency = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "oauth2_database_operation_duration_seconds",
            Help:    "Duration of database operations",
            Buckets: prometheus.DefBuckets,
        },
        []string{"operation"},
    )

    // System metrics
    GoroutineCount = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "oauth2_goroutines",
            Help: "Number of goroutines",
        },
    )

    MemoryUsage = promauto.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "oauth2_memory_bytes",
            Help: "Memory usage statistics",
        },
        []string{"type"}, // heap, stack, etc.
    )
)

// RecordAuthAttempt records an authentication attempt
func RecordAuthAttempt(status, grantType string) {
    AuthAttempts.WithLabelValues(status, grantType).Inc()
}

// RecordTokenIssued records a token issuance
func RecordTokenIssued(tokenType string) {
    TokensIssued.WithLabelValues(tokenType).Inc()
}

// RecordTokenValidation records a token validation
func RecordTokenValidation(status string) {
    TokenValidations.WithLabelValues(status).Inc()
}

// RecordRequestDuration records the duration of an HTTP request
func RecordRequestDuration(path, method, status string, duration float64) {
    RequestDuration.WithLabelValues(path, method, status).Observe(duration)
}

// RecordRateLimit records a rate limit hit
func RecordRateLimit(path string) {
    RateLimitHits.WithLabelValues(path).Inc()
}

// RecordIPBlock records an IP blocking event
func RecordIPBlock(reason string) {
    IPBlockEvents.WithLabelValues(reason).Inc()
}

// RecordFailedLogin records a failed login attempt
func RecordFailedLogin(clientID string) {
    FailedLogins.WithLabelValues(clientID).Inc()
}

// RecordCacheOperation records cache hits and misses
func RecordCacheOperation(cacheType string, hit bool) {
    if hit {
        CacheHits.WithLabelValues(cacheType).Inc()
    } else {
        CacheMisses.WithLabelValues(cacheType).Inc()
    }
}

// RecordDatabaseOperation records a database operation
func RecordDatabaseOperation(operation, status string) {
    DatabaseOperations.WithLabelValues(operation, status).Inc()
}

// RecordDatabaseLatency records the duration of a database operation
func RecordDatabaseLatency(operation string, duration float64) {
    DatabaseLatency.WithLabelValues(operation).Observe(duration)
}

// UpdateGoroutineCount updates the number of goroutines
func UpdateGoroutineCount(count float64) {
    GoroutineCount.Set(count)
}

// UpdateMemoryUsage updates memory usage statistics
func UpdateMemoryUsage(memoryType string, bytes float64) {
    MemoryUsage.WithLabelValues(memoryType).Set(bytes)
}