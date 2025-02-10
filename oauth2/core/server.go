package core

import (
    "context"
    "crypto/sha256"
    "encoding/base64"
    "errors"
    "fmt"
    "time"

    "github.com/company/oauth2-module/oauth2/config"
    "github.com/company/oauth2-module/oauth2/storage/redis"
)

var (
    ErrInvalidClient     = errors.New("invalid client credentials")
    ErrInvalidGrant      = errors.New("invalid grant")
    ErrInvalidCode       = errors.New("invalid authorization code")
    ErrCodeExpired       = errors.New("authorization code expired")
    ErrInvalidCodeVerifier = errors.New("invalid code verifier")
    ErrPKCERequired      = errors.New("PKCE is required")
)

// AuthorizationRequest represents an OAuth2 authorization request
type AuthorizationRequest struct {
    ClientID     string
    RedirectURI  string
    Scope        []string
    State        string
    CodeChallenge       string
    CodeChallengeMethod string
}

// TokenRequest represents an OAuth2 token request
type TokenRequest struct {
    GrantType    string
    Code         string
    RedirectURI  string
    ClientID     string
    ClientSecret string
    CodeVerifier string
    RefreshToken string
}

// OAuth2Server handles OAuth2 flows and token management
type OAuth2Server struct {
    config         *config.Config
    tokenGenerator *TokenGenerator
    storage        *redis.RedisStorage
    sessionManager *session.SessionManager
}

// NewOAuth2Server creates a new OAuth2 server instance
func NewOAuth2Server(cfg *config.Config, tokenGen *TokenGenerator, storage *redis.RedisStorage) *OAuth2Server {
    return &OAuth2Server{
        config:         cfg,
        tokenGenerator: tokenGen,
        storage:        storage,
        sessionManager: session.NewSessionManager(storage),
    }
}

// CreateAuthorizationCode generates and stores an authorization code
func (s *OAuth2Server) CreateAuthorizationCode(ctx context.Context, req AuthorizationRequest, userID string) (string, error) {
    if s.config.OAuth.PKCERequired && req.CodeChallenge == "" {
        return "", ErrPKCERequired
    }

    // Generate a secure random code
    code, err := generateSecureRandomString(32)
    if err != nil {
        return "", fmt.Errorf("failed to generate code: %w", err)
    }

    // Store code details
    codeDetails := map[string]interface{}{
        "client_id":     req.ClientID,
        "redirect_uri":  req.RedirectURI,
        "scope":         req.Scope,
        "user_id":       userID,
        "expires_at":    time.Now().Add(10 * time.Minute).Unix(),
        "code_challenge": req.CodeChallenge,
        "code_challenge_method": req.CodeChallengeMethod,
    }

    // Store in Redis with 10-minute expiration
    if err := s.storage.StoreAuthCode(ctx, code, codeDetails, 10*time.Minute); err != nil {
        return "", fmt.Errorf("failed to store auth code: %w", err)
    }

    return code, nil
}

// ExchangeAuthorizationCode exchanges an authorization code for tokens
func (s *OAuth2Server) ExchangeAuthorizationCode(ctx context.Context, req TokenRequest) (*redis.TokenDetails, error) {
    // Retrieve and validate the stored authorization code
    codeDetails, err := s.storage.GetAuthCode(ctx, req.Code)
    if err != nil {
        return nil, ErrInvalidCode
    }

    // Validate client credentials
    if req.ClientID != codeDetails["client_id"].(string) {
        return nil, ErrInvalidClient
    }

    // Validate PKCE if enabled
    if s.config.OAuth.PKCERequired {
        if err := s.validatePKCE(ctx, req.CodeVerifier, codeDetails); err != nil {
            return nil, err
        }
    }

    // Generate tokens
    userID := codeDetails["user_id"].(string)
    scope := codeDetails["scope"].([]string)
    
    return s.generateTokens(ctx, userID, scope)
}

// ExchangeClientCredentials handles the client credentials grant type
func (s *OAuth2Server) ExchangeClientCredentials(ctx context.Context, req TokenRequest) (*redis.TokenDetails, error) {
    // Validate client credentials (implement your client validation logic)
    if !s.validateClientCredentials(req.ClientID, req.ClientSecret) {
        return nil, ErrInvalidClient
    }

    // Generate tokens with client-specific scope
    return s.generateTokens(ctx, req.ClientID, s.config.OAuth.DefaultScopes)
}

// RefreshAccessToken handles token refresh
func (s *OAuth2Server) RefreshAccessToken(ctx context.Context, refreshToken string) (*redis.TokenDetails, error) {
    // Validate refresh token
    details, err := s.storage.GetTokenDetails(ctx, refreshToken)
    if err != nil {
        return nil, ErrInvalidGrant
    }

    // Check if token is revoked
    revoked, err := s.storage.IsTokenRevoked(ctx, refreshToken)
    if err != nil || revoked {
        return nil, ErrInvalidGrant
    }

    // Revoke old refresh token
    if err := s.storage.RevokeToken(ctx, refreshToken); err != nil {
        return nil, fmt.Errorf("failed to revoke old refresh token: %w", err)
    }

    // Generate new tokens
    return s.generateTokens(ctx, details.UserID, details.Scopes)
}

// RevokeToken revokes a token
func (s *OAuth2Server) RevokeToken(ctx context.Context, token string) error {
    return s.storage.RevokeToken(ctx, token)
}

// validatePKCE validates the PKCE code verifier against the stored code challenge
func (s *OAuth2Server) validatePKCE(ctx context.Context, verifier string, codeDetails map[string]interface{}) error {
    challenge := codeDetails["code_challenge"].(string)
    method := codeDetails["code_challenge_method"].(string)

    var computedChallenge string
    switch method {
    case "S256":
        h := sha256.New()
        h.Write([]byte(verifier))
        computedChallenge = base64.RawURLEncoding.EncodeToString(h.Sum(nil))
    case "plain":
        computedChallenge = verifier
    default:
        return errors.New("unsupported code challenge method")
    }

    if computedChallenge != challenge {
        return ErrInvalidCodeVerifier
    }

    return nil
}

// generateTokens generates new access and refresh tokens and creates a session
func (s *OAuth2Server) generateTokens(ctx context.Context, userID string, scopes []string) (*redis.TokenDetails, error) {
    // Generate access token
    accessToken, err := s.tokenGenerator.GenerateAccessToken(userID, nil, scopes)
    if err != nil {
        return nil, fmt.Errorf("failed to generate access token: %w", err)
    }

    // Generate refresh token
    refreshToken, err := s.tokenGenerator.GenerateRefreshToken(userID)
    if err != nil {
        return nil, fmt.Errorf("failed to generate refresh token: %w", err)
    }

    // Create token details
    details := &redis.TokenDetails{
        AccessToken:  accessToken,
        RefreshToken: refreshToken,
        UserID:       userID,
        Scopes:       scopes,
        ExpiresAt:    time.Now().Add(s.config.JWT.AccessTokenExpiry),
        CreatedAt:    time.Now(),
    }

    // Store tokens
    if err := s.storage.StoreTokens(ctx, *details); err != nil {
        return nil, fmt.Errorf("failed to store tokens: %w", err)
    }

    // Create session with metadata from context
    metadata := s.extractSessionMetadata(ctx)
    _, err = s.sessionManager.CreateSession(ctx, userID, accessToken, metadata, scopes)
    if err != nil {
        // Log error but don't fail token generation
        fmt.Printf("Failed to create session: %v\n", err)
    }

    return details, nil
}

// extractSessionMetadata extracts session metadata from the request context
func (s *OAuth2Server) extractSessionMetadata(ctx context.Context) session.SessionMetadata {
    var metadata session.SessionMetadata
    if req, ok := ctx.Value("http_request").(*http.Request); ok {
        metadata.UserAgent = req.UserAgent()
        metadata.IPAddress = req.RemoteAddr
        metadata.DeviceInfo = req.Header.Get("X-Device-Info")
    }
    return metadata
}

// validateClientCredentials validates client credentials
func (s *OAuth2Server) validateClientCredentials(clientID, clientSecret string) bool {
    // Implement your client validation logic here
    // This could involve checking against a database of registered clients
    return true // Placeholder implementation
}

// Helper function to generate secure random strings
func generateSecureRandomString(length int) (string, error) {
    // Implement secure random string generation
    // This is a placeholder - implement proper crypto/rand based generation
    return "random_string", nil
}