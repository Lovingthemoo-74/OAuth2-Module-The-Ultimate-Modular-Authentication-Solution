package postgres

import (
    "context"
    "database/sql"
    "encoding/json"
    "time"

    "github.com/lib/pq"
    _ "github.com/lib/pq"

    "github.com/company/oauth2-module/oauth2/storage"
)

// PostgresStorage implements the Storage interface using PostgreSQL
type PostgresStorage struct {
    db      *sql.DB
    timeout time.Duration
}

// PostgresConfig represents PostgreSQL configuration
type PostgresConfig struct {
    Host     string        `json:"host"`
    Port     int          `json:"port"`
    User     string        `json:"user"`
    Password string        `json:"password"`
    Database string        `json:"database"`
    SSLMode  string        `json:"ssl_mode"`
    Timeout  time.Duration `json:"timeout"`
}

// NewPostgresStorage creates a new PostgreSQL storage instance
func NewPostgresStorage(config *PostgresConfig) (*PostgresStorage, error) {
    connStr := buildConnectionString(config)
    db, err := sql.Open("postgres", connStr)
    if err != nil {
        return nil, storage.StorageError{
            Code:    "connection_failed",
            Message: "Failed to connect to PostgreSQL",
            Cause:   err,
        }
    }

    // Test connection
    ctx, cancel := context.WithTimeout(context.Background(), config.Timeout)
    defer cancel()

    if err := db.PingContext(ctx); err != nil {
        return nil, storage.StorageError{
            Code:    "connection_failed",
            Message: "Failed to ping PostgreSQL",
            Cause:   err,
        }
    }

    return &PostgresStorage{
        db:      db,
        timeout: config.Timeout,
    }, nil
}

// SaveToken saves a token
func (s *PostgresStorage) SaveToken(ctx context.Context, token *storage.Token) error {
    query := `
        INSERT INTO tokens (
            id, user_id, client_id, type, scope, access_token,
            refresh_token, expires_at, issued_at, revoked_at,
            device_code, user_code
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
        ON CONFLICT (id) DO UPDATE SET
            user_id = EXCLUDED.user_id,
            client_id = EXCLUDED.client_id,
            type = EXCLUDED.type,
            scope = EXCLUDED.scope,
            access_token = EXCLUDED.access_token,
            refresh_token = EXCLUDED.refresh_token,
            expires_at = EXCLUDED.expires_at,
            issued_at = EXCLUDED.issued_at,
            revoked_at = EXCLUDED.revoked_at,
            device_code = EXCLUDED.device_code,
            user_code = EXCLUDED.user_code
    `

    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    _, err := s.db.ExecContext(ctx, query,
        token.ID, token.UserID, token.ClientID, token.Type,
        token.Scope, token.AccessToken, token.RefreshToken,
        token.ExpiresAt, token.IssuedAt, token.RevokedAt,
        token.DeviceCode, token.UserCode,
    )
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to save token",
            Cause:   err,
        }
    }

    return nil
}

// GetToken retrieves a token
func (s *PostgresStorage) GetToken(ctx context.Context, tokenID string) (*storage.Token, error) {
    query := `
        SELECT id, user_id, client_id, type, scope, access_token,
               refresh_token, expires_at, issued_at, revoked_at,
               device_code, user_code
        FROM tokens
        WHERE id = $1
    `

    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    token := &storage.Token{}
    err := s.db.QueryRowContext(ctx, query, tokenID).Scan(
        &token.ID, &token.UserID, &token.ClientID, &token.Type,
        &token.Scope, &token.AccessToken, &token.RefreshToken,
        &token.ExpiresAt, &token.IssuedAt, &token.RevokedAt,
        &token.DeviceCode, &token.UserCode,
    )

    if err == sql.ErrNoRows {
        return nil, storage.ErrNotFound
    }
    if err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to get token",
            Cause:   err,
        }
    }

    return token, nil
}

// RevokeToken revokes a token
func (s *PostgresStorage) RevokeToken(ctx context.Context, tokenID string) error {
    query := `
        UPDATE tokens
        SET revoked_at = $1
        WHERE id = $2
    `

    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    result, err := s.db.ExecContext(ctx, query, time.Now(), tokenID)
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to revoke token",
            Cause:   err,
        }
    }

    rows, err := result.RowsAffected()
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to get affected rows",
            Cause:   err,
        }
    }

    if rows == 0 {
        return storage.ErrNotFound
    }

    return nil
}

// SaveClient saves a client
func (s *PostgresStorage) SaveClient(ctx context.Context, client *storage.Client) error {
    query := `
        INSERT INTO clients (
            id, secret, name, redirect_uris, grant_types,
            scopes, created_at, updated_at, is_confidential
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
        ON CONFLICT (id) DO UPDATE SET
            secret = EXCLUDED.secret,
            name = EXCLUDED.name,
            redirect_uris = EXCLUDED.redirect_uris,
            grant_types = EXCLUDED.grant_types,
            scopes = EXCLUDED.scopes,
            updated_at = EXCLUDED.updated_at,
            is_confidential = EXCLUDED.is_confidential
    `

    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    _, err := s.db.ExecContext(ctx, query,
        client.ID, client.Secret, client.Name,
        pq.Array(client.RedirectURIs), pq.Array(client.GrantTypes),
        pq.Array(client.Scopes), client.CreatedAt, client.UpdatedAt,
        client.IsConfidential,
    )
    if err != nil {
        return storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to save client",
            Cause:   err,
        }
    }

    return nil
}

// GetClient retrieves a client
func (s *PostgresStorage) GetClient(ctx context.Context, clientID string) (*storage.Client, error) {
    query := `
        SELECT id, secret, name, redirect_uris, grant_types,
               scopes, created_at, updated_at, is_confidential
        FROM clients
        WHERE id = $1
    `

    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    client := &storage.Client{}
    err := s.db.QueryRowContext(ctx, query, clientID).Scan(
        &client.ID, &client.Secret, &client.Name,
        pq.Array(&client.RedirectURIs), pq.Array(&client.GrantTypes),
        pq.Array(&client.Scopes), &client.CreatedAt, &client.UpdatedAt,
        &client.IsConfidential,
    )

    if err == sql.ErrNoRows {
        return nil, storage.ErrNotFound
    }
    if err != nil {
        return nil, storage.StorageError{
            Code:    "operation_failed",
            Message: "Failed to get client",
            Cause:   err,
        }
    }

    return client, nil
}

// Ping checks the connection
func (s *PostgresStorage) Ping(ctx context.Context) error {
    ctx, cancel := context.WithTimeout(ctx, s.timeout)
    defer cancel()

    return s.db.PingContext(ctx)
}

// Close closes the connection
func (s *PostgresStorage) Close() error {
    return s.db.Close()
}

// Factory creates PostgreSQL storage instances
type Factory struct{}

// Create implements storage.Factory
func (f *Factory) Create(config *storage.Config) (storage.Storage, error) {
    var pgConfig PostgresConfig
    if err := mapConfig(config.Options, &pgConfig); err != nil {
        return nil, err
    }
    return NewPostgresStorage(&pgConfig)
}

func init() {
    storage.RegisterFactory("postgres", &Factory{})
}

// Helper functions

func buildConnectionString(config *PostgresConfig) string {
    return fmt.Sprintf(
        "host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
        config.Host, config.Port, config.User, config.Password,
        config.Database, config.SSLMode,
    )
}

func mapConfig(src map[string]interface{}, dst interface{}) error {
    data, err := json.Marshal(src)
    if err != nil {
        return err
    }
    return json.Unmarshal(data, dst)
}