package devmode

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "net/http/httputil"
    "os"
    "path/filepath"
    "runtime"
    "sync"
    "time"

    "github.com/company/oauth2-module/oauth2/debug"
    "github.com/company/oauth2-module/oauth2/errors"
)

// DevMode provides enhanced development features
type DevMode struct {
    mu           sync.RWMutex
    enabled      bool
    debugger     *debug.Debugger
    logFile      *os.File
    requestCount int64
    config       Config
}

// Config holds development mode configuration
type Config struct {
    LogDirectory     string
    EnableProfiling  bool
    VerboseErrors    bool
    RequestLogging   bool
    SQLLogging      bool
    CacheLogging    bool
    MetricsEnabled  bool
}

// DefaultConfig returns default development configuration
func DefaultConfig() Config {
    return Config{
        LogDirectory:    ".dev/logs",
        EnableProfiling: true,
        VerboseErrors:   true,
        RequestLogging:  true,
        SQLLogging:     true,
        CacheLogging:   true,
        MetricsEnabled: true,
    }
}

// New creates a new development mode instance
func New(config Config) (*DevMode, error) {
    // Create log directory
    if err := os.MkdirAll(config.LogDirectory, 0755); err != nil {
        return nil, fmt.Errorf("failed to create log directory: %w", err)
    }

    // Open log file
    logPath := filepath.Join(config.LogDirectory, "dev.log")
    logFile, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
    if err != nil {
        return nil, fmt.Errorf("failed to open log file: %w", err)
    }

    // Initialize debugger
    debugger := debug.New(debug.Options{
        Enabled: true,
        Level:   debug.LevelDebug,
        Handlers: []debug.Handler{
            debug.NewConsoleHandler(),
            debug.NewFileHandler(logPath),
        },
    })

    return &DevMode{
        enabled:  true,
        debugger: debugger,
        logFile:  logFile,
        config:   config,
    }, nil
}

// Enable enables development mode
func (d *DevMode) Enable() {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.enabled = true
    d.debugger.Enable()
}

// Disable disables development mode
func (d *DevMode) Disable() {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.enabled = false
    d.debugger.Disable()
}

// Close closes development mode resources
func (d *DevMode) Close() error {
    return d.logFile.Close()
}

// Middleware provides development mode middleware
func (d *DevMode) Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if !d.isEnabled() {
            next.ServeHTTP(w, r)
            return
        }

        start := time.Now()

        // Log request details
        if d.config.RequestLogging {
            d.logRequest(r)
        }

        // Create response writer wrapper
        dw := &devResponseWriter{
            ResponseWriter: w,
            status:        http.StatusOK,
        }

        // Process request
        next.ServeHTTP(dw, r)

        // Log response details
        if d.config.RequestLogging {
            d.logResponse(r, dw, time.Since(start))
        }
    })
}

// ErrorHandler provides development error handling
func (d *DevMode) ErrorHandler(err error, w http.ResponseWriter, r *http.Request) {
    if !d.isEnabled() {
        // Use production error handler
        errors.ErrorResponse(w, err)
        return
    }

    // Create detailed error response
    response := map[string]interface{}{
        "error": map[string]interface{}{
            "message": err.Error(),
            "type":    fmt.Sprintf("%T", err),
        },
    }

    // Add stack trace for OAuth2 errors
    if oauth2Err, ok := err.(*errors.OAuth2Error); ok {
        response["error"].(map[string]interface{})["code"] = oauth2Err.Code
        response["error"].(map[string]interface{})["details"] = oauth2Err.Details
        if d.config.VerboseErrors {
            response["error"].(map[string]interface{})["stack"] = oauth2Err.Stack
        }
    }

    // Add runtime information
    if d.config.VerboseErrors {
        var memStats runtime.MemStats
        runtime.ReadMemStats(&memStats)
        response["runtime"] = map[string]interface{}{
            "goroutines": runtime.NumGoroutine(),
            "memory":     memStats.Alloc,
            "heap":       memStats.HeapAlloc,
        }
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusInternalServerError)
    json.NewEncoder(w).Encode(response)
}

// LogSQL logs SQL queries in development mode
func (d *DevMode) LogSQL(query string, args []interface{}, duration time.Duration) {
    if !d.isEnabled() || !d.config.SQLLogging {
        return
    }

    d.debugger.Log(debug.LevelDebug, "SQL Query", map[string]interface{}{
        "query":    query,
        "args":     args,
        "duration": duration.String(),
    })
}

// LogCache logs cache operations in development mode
func (d *DevMode) LogCache(operation string, key string, hit bool, duration time.Duration) {
    if !d.isEnabled() || !d.config.CacheLogging {
        return
    }

    d.debugger.Log(debug.LevelDebug, "Cache Operation", map[string]interface{}{
        "operation": operation,
        "key":      key,
        "hit":      hit,
        "duration": duration.String(),
    })
}

// Helper methods

func (d *DevMode) isEnabled() bool {
    d.mu.RLock()
    defer d.mu.RUnlock()
    return d.enabled
}

func (d *DevMode) logRequest(r *http.Request) {
    dump, _ := httputil.DumpRequest(r, true)
    d.debugger.Log(debug.LevelDebug, "HTTP Request", map[string]interface{}{
        "raw": string(dump),
    })
}

func (d *DevMode) logResponse(r *http.Request, w *devResponseWriter, duration time.Duration) {
    d.debugger.Log(debug.LevelDebug, "HTTP Response", map[string]interface{}{
        "method":   r.Method,
        "path":     r.URL.Path,
        "status":   w.status,
        "duration": duration.String(),
        "size":     w.size,
    })
}

// Helper types

type devResponseWriter struct {
    http.ResponseWriter
    status int
    size   int64
}

func (w *devResponseWriter) WriteHeader(status int) {
    w.status = status
    w.ResponseWriter.WriteHeader(status)
}

func (w *devResponseWriter) Write(b []byte) (int, error) {
    n, err := w.ResponseWriter.Write(b)
    w.size += int64(n)
    return n, err
}