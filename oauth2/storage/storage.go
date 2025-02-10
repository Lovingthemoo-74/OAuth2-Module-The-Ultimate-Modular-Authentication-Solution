package storage

import (
    "context"
    "time"
)

// Storage defines the interface for storage backends
type Storage interface {
    // Token operations
    SaveToken(ctx context.Context, token *Token) error
    GetToken(ctx context.Context, tokenID string) (*Token, error)
    RevokeToken(ctx context.Context, tokenID string) error
    ListTokens(ctx context.Context, userID string) ([]*Token, error)

    // Client operations
    SaveClient(ctx context.Context, client *Client) error
    GetClient(ctx context.Context, clientID string) (*Client, error)
    DeleteClient(ctx context.Context, clientID string) error
    ListClients(ctx context.Context) ([]*Client, error)

    // User operations
    SaveUser(ctx context.Context, user *User) error
    GetUser(ctx context.Context, userID string) (*User, error)
    DeleteUser(ctx context.Context, userID string) error
    ListUsers(ctx context.Context) ([]*User, error)

    // Session operations
    SaveSession(ctx context.Context, session *Session) error
    GetSession(ctx context.Context, sessionID string) (*Session, error)
    DeleteSession(ctx context.Context, sessionID string) error
    CleanExpiredSessions(ctx context.Context) error

    // Audit operations
    SaveAuditLog(ctx context.Context, log *AuditLog) error
    GetAuditLogs(ctx context.Context, filter *AuditFilter) ([]*AuditLog, error)

    // Health check
    Ping(ctx context.Context) error
    Close() error
}

// Token represents an OAuth2 token
type Token struct {
    ID            string    `json:"id"`
    UserID        string    `json:"user_id"`
    ClientID      string    `json:"client_id"`
    Type          string    `json:"type"`
    Scope         string    `json:"scope"`
    AccessToken   string    `json:"access_token"`
    RefreshToken  string    `json:"refresh_token,omitempty"`
    ExpiresAt     time.Time `json:"expires_at"`
    IssuedAt      time.Time `json:"issued_at"`
    RevokedAt     *time.Time `json:"revoked_at,omitempty"`
    DeviceCode    string    `json:"device_code,omitempty"`
    UserCode      string    `json:"user_code,omitempty"`
}

// Client represents an OAuth2 client
type Client struct {
    ID            string    `json:"id"`
    Secret        string    `json:"secret"`
    Name          string    `json:"name"`
    RedirectURIs  []string  `json:"redirect_uris"`
    GrantTypes    []string  `json:"grant_types"`
    Scopes        []string  `json:"scopes"`
    CreatedAt     time.Time `json:"created_at"`
    UpdatedAt     time.Time `json:"updated_at"`
    IsConfidential bool     `json:"is_confidential"`
}

// User represents a user in the system
type User struct {
    ID            string    `json:"id"`
    Username      string    `json:"username"`
    Email         string    `json:"email"`
    PasswordHash  string    `json:"password_hash"`
    IsActive      bool      `json:"is_active"`
    CreatedAt     time.Time `json:"created_at"`
    UpdatedAt     time.Time `json:"updated_at"`
    LastLoginAt   *time.Time `json:"last_login_at,omitempty"`
    MFAEnabled    bool      `json:"mfa_enabled"`
    MFASecret     string    `json:"mfa_secret,omitempty"`
}

// Session represents a user session
type Session struct {
    ID            string    `json:"id"`
    UserID        string    `json:"user_id"`
    ClientID      string    `json:"client_id"`
    IP            string    `json:"ip"`
    UserAgent     string    `json:"user_agent"`
    CreatedAt     time.Time `json:"created_at"`
    ExpiresAt     time.Time `json:"expires_at"`
    LastAccessAt  time.Time `json:"last_access_at"`
}

// AuditLog represents an audit log entry
type AuditLog struct {
    ID            string    `json:"id"`
    UserID        string    `json:"user_id,omitempty"`
    ClientID      string    `json:"client_id,omitempty"`
    Action        string    `json:"action"`
    Resource      string    `json:"resource"`
    ResourceID    string    `json:"resource_id"`
    Status        string    `json:"status"`
    IP            string    `json:"ip"`
    UserAgent     string    `json:"user_agent"`
    Details       map[string]interface{} `json:"details,omitempty"`
    CreatedAt     time.Time `json:"created_at"`
}

// AuditFilter represents audit log filter criteria
type AuditFilter struct {
    UserID        string
    ClientID      string
    Action        string
    Resource      string
    Status        string
    StartTime     time.Time
    EndTime       time.Time
    Limit         int
    Offset        int
}

// Config represents storage configuration
type Config struct {
    Type          string                 `json:"type"`
    Options       map[string]interface{} `json:"options"`
    MaxRetries    int                    `json:"max_retries"`
    RetryInterval time.Duration          `json:"retry_interval"`
    Timeout       time.Duration          `json:"timeout"`
}

// Factory creates storage instances
type Factory interface {
    Create(config *Config) (Storage, error)
}

// RegisterFactory registers a storage factory
func RegisterFactory(name string, factory Factory) {
    factories[name] = factory
}

// GetFactory returns a storage factory
func GetFactory(name string) (Factory, bool) {
    factory, ok := factories[name]
    return factory, ok
}

// factories holds registered storage factories
var factories = make(map[string]Factory)

// Error types
var (
    ErrNotFound          = StorageError{Code: "not_found", Message: "Resource not found"}
    ErrAlreadyExists     = StorageError{Code: "already_exists", Message: "Resource already exists"}
    ErrInvalidData       = StorageError{Code: "invalid_data", Message: "Invalid data"}
    ErrConnectionFailed  = StorageError{Code: "connection_failed", Message: "Connection failed"}
    ErrOperationFailed   = StorageError{Code: "operation_failed", Message: "Operation failed"}
)

// StorageError represents a storage error
type StorageError struct {
    Code    string
    Message string
    Cause   error
}

func (e StorageError) Error() string {
    if e.Cause != nil {
        return e.Message + ": " + e.Cause.Error()
    }
    return e.Message
}

// WithCause adds a cause to the error
func (e StorageError) WithCause(cause error) StorageError {
    e.Cause = cause
    return e
}