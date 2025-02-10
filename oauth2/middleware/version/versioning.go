package version

import (
    "encoding/json"
    "fmt"
    "net/http"
    "regexp"
    "strconv"
    "strings"
    "sync"

    "github.com/company/oauth2-module/oauth2/security/audit"
)

// Version represents an API version
type Version struct {
    Major int
    Minor int
    Patch int
}

// String returns the string representation of a version
func (v Version) String() string {
    return fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare compares two versions
func (v Version) Compare(other Version) int {
    if v.Major != other.Major {
        return v.Major - other.Major
    }
    if v.Minor != other.Minor {
        return v.Minor - other.Minor
    }
    return v.Patch - other.Patch
}

// ParseVersion parses a version string
func ParseVersion(s string) (Version, error) {
    re := regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)
    matches := re.FindStringSubmatch(s)
    if matches == nil {
        return Version{}, fmt.Errorf("invalid version format: %s", s)
    }

    major, _ := strconv.Atoi(matches[1])
    minor, _ := strconv.Atoi(matches[2])
    patch, _ := strconv.Atoi(matches[3])

    return Version{Major: major, Minor: minor, Patch: patch}, nil
}

// VersionConfig holds configuration for version management
type VersionConfig struct {
    CurrentVersion Version
    MinVersion    Version
    HeaderName    string
    PathPrefix    bool
    StrictMode    bool
}

// DefaultConfig returns default version configuration
func DefaultConfig() VersionConfig {
    return VersionConfig{
        CurrentVersion: Version{Major: 1, Minor: 0, Patch: 0},
        MinVersion:    Version{Major: 1, Minor: 0, Patch: 0},
        HeaderName:    "X-API-Version",
        PathPrefix:    true,
        StrictMode:    false,
    }
}

// VersionHandler manages API versioning
type VersionHandler struct {
    config      VersionConfig
    handlers    map[Version]http.Handler
    mu          sync.RWMutex
    auditLogger *audit.Logger
}

// NewVersionHandler creates a new version handler
func NewVersionHandler(config VersionConfig, auditLogger *audit.Logger) *VersionHandler {
    if config.HeaderName == "" {
        config = DefaultConfig()
    }

    return &VersionHandler{
        config:      config,
        handlers:    make(map[Version]http.Handler),
        auditLogger: auditLogger,
    }
}

// RegisterVersion registers a handler for a specific version
func (vh *VersionHandler) RegisterVersion(version Version, handler http.Handler) {
    vh.mu.Lock()
    defer vh.mu.Unlock()
    vh.handlers[version] = handler
}

// Middleware returns the versioning middleware
func (vh *VersionHandler) Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        version, err := vh.getRequestVersion(r)
        if err != nil {
            vh.handleVersionError(w, r, err)
            return
        }

        // Check minimum version requirement
        if version.Compare(vh.config.MinVersion) < 0 {
            vh.handleVersionError(w, r, fmt.Errorf("version %s is no longer supported", version))
            return
        }

        // Find appropriate handler
        handler := vh.findHandler(version)
        if handler == nil {
            vh.handleVersionError(w, r, fmt.Errorf("unsupported version: %s", version))
            return
        }

        // Add version to response header
        w.Header().Set(vh.config.HeaderName, version.String())

        // Log version access
        vh.logVersionAccess(r, version)

        // Handle request
        handler.ServeHTTP(w, r)
    })
}

// getRequestVersion extracts version from request
func (vh *VersionHandler) getRequestVersion(r *http.Request) (Version, error) {
    // Try header first
    if version := r.Header.Get(vh.config.HeaderName); version != "" {
        return ParseVersion(version)
    }

    // Try path prefix if enabled
    if vh.config.PathPrefix {
        parts := strings.SplitN(strings.Trim(r.URL.Path, "/"), "/", 2)
        if len(parts) > 0 && strings.HasPrefix(parts[0], "v") {
            version, err := ParseVersion(parts[0])
            if err == nil {
                // Remove version from path
                if len(parts) > 1 {
                    r.URL.Path = "/" + parts[1]
                } else {
                    r.URL.Path = "/"
                }
                return version, nil
            }
        }
    }

    // Return current version if not strict mode
    if !vh.config.StrictMode {
        return vh.config.CurrentVersion, nil
    }

    return Version{}, fmt.Errorf("version not specified")
}

// findHandler finds the appropriate handler for a version
func (vh *VersionHandler) findHandler(version Version) http.Handler {
    vh.mu.RLock()
    defer vh.mu.RUnlock()

    // Try exact match
    if handler, ok := vh.handlers[version]; ok {
        return handler
    }

    // Find highest compatible version
    var bestMatch Version
    var bestHandler http.Handler
    for v, h := range vh.handlers {
        if v.Major == version.Major && v.Compare(version) <= 0 {
            if bestHandler == nil || v.Compare(bestMatch) > 0 {
                bestMatch = v
                bestHandler = h
            }
        }
    }

    return bestHandler
}

// handleVersionError handles version-related errors
func (vh *VersionHandler) handleVersionError(w http.ResponseWriter, r *http.Request, err error) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusBadRequest)

    response := map[string]interface{}{
        "error":             "Invalid API Version",
        "message":           err.Error(),
        "current_version":   vh.config.CurrentVersion.String(),
        "minimum_version":   vh.config.MinVersion.String(),
        "supported_versions": vh.getSupportedVersions(),
    }

    // Log error
    vh.logVersionError(r, err)

    json.NewEncoder(w).Encode(response)
}

// getSupportedVersions returns list of supported versions
func (vh *VersionHandler) getSupportedVersions() []string {
    vh.mu.RLock()
    defer vh.mu.RUnlock()

    versions := make([]string, 0, len(vh.handlers))
    for v := range vh.handlers {
        versions = append(versions, v.String())
    }
    return versions
}

// logVersionAccess logs version access
func (vh *VersionHandler) logVersionAccess(r *http.Request, version Version) {
    if vh.auditLogger == nil {
        return
    }

    vh.auditLogger.Log(r.Context(), audit.Event{
        Type:        audit.EventAPIAccess,
        Severity:    audit.SeverityInfo,
        IPAddress:  r.RemoteAddr,
        Resource:   r.URL.Path,
        Action:     "api_access",
        Status:     "success",
        Description: fmt.Sprintf("API access with version %s", version),
        Metadata: map[string]string{
            "version":     version.String(),
            "method":     r.Method,
            "user_agent": r.UserAgent(),
        },
    })
}

// logVersionError logs version errors
func (vh *VersionHandler) logVersionError(r *http.Request, err error) {
    if vh.auditLogger == nil {
        return
    }

    vh.auditLogger.Log(r.Context(), audit.Event{
        Type:        audit.EventAPIError,
        Severity:    audit.SeverityWarning,
        IPAddress:  r.RemoteAddr,
        Resource:   r.URL.Path,
        Action:     "api_access",
        Status:     "error",
        Description: err.Error(),
        Metadata: map[string]string{
            "method":     r.Method,
            "user_agent": r.UserAgent(),
        },
    })
}