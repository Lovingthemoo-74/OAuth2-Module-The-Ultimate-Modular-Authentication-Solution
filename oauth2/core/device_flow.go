package core

import (
    "context"
    "crypto/rand"
    "encoding/base64"
    "errors"
    "fmt"
    "time"
)

var (
    ErrDeviceCodeExpired    = errors.New("device code expired")
    ErrDeviceCodePending    = errors.New("authorization pending")
    ErrDeviceCodeRateLimit = errors.New("slow down polling")
    ErrInvalidDeviceCode   = errors.New("invalid device code")
)

// DeviceAuthRequest represents a device authorization request
type DeviceAuthRequest struct {
    ClientID     string
    Scope        []string
    UserCode     string
    DeviceCode   string
    ExpiresIn    int
    Interval     int
    VerificationURI string
}

// DeviceCodeResponse represents the response to a device code request
type DeviceCodeResponse struct {
    DeviceCode      string `json:"device_code"`
    UserCode        string `json:"user_code"`
    VerificationURI string `json:"verification_uri"`
    ExpiresIn       int    `json:"expires_in"`
    Interval        int    `json:"interval"`
}

// DeviceFlowConfig holds configuration for the device flow
type DeviceFlowConfig struct {
    CodeLength      int
    UserCodeLength  int
    ExpiresIn       int
    Interval        int
    VerificationURI string
}

// DefaultDeviceFlowConfig returns default device flow configuration
func DefaultDeviceFlowConfig() DeviceFlowConfig {
    return DeviceFlowConfig{
        CodeLength:      40,
        UserCodeLength:  8,
        ExpiresIn:      1800,  // 30 minutes
        Interval:       5,     // 5 seconds
        VerificationURI: "https://example.com/device",
    }
}

// GenerateDeviceCode generates a new device authorization request
func (s *OAuth2Server) GenerateDeviceCode(ctx context.Context, clientID string, scope []string) (*DeviceCodeResponse, error) {
    // Generate device code and user code
    deviceCode, err := generateSecureCode(s.deviceConfig.CodeLength)
    if err != nil {
        return nil, fmt.Errorf("failed to generate device code: %w", err)
    }

    userCode, err := generateUserCode(s.deviceConfig.UserCodeLength)
    if err != nil {
        return nil, fmt.Errorf("failed to generate user code: %w", err)
    }

    // Create device authorization request
    req := &DeviceAuthRequest{
        ClientID:        clientID,
        Scope:          scope,
        UserCode:       userCode,
        DeviceCode:     deviceCode,
        ExpiresIn:      s.deviceConfig.ExpiresIn,
        Interval:       s.deviceConfig.Interval,
        VerificationURI: s.deviceConfig.VerificationURI,
    }

    // Store device code information
    err = s.storage.StoreDeviceCode(ctx, req, time.Duration(req.ExpiresIn)*time.Second)
    if err != nil {
        return nil, fmt.Errorf("failed to store device code: %w", err)
    }

    return &DeviceCodeResponse{
        DeviceCode:      deviceCode,
        UserCode:        userCode,
        VerificationURI: req.VerificationURI,
        ExpiresIn:       req.ExpiresIn,
        Interval:        req.Interval,
    }, nil
}

// VerifyUserCode verifies a user code and authorizes the device
func (s *OAuth2Server) VerifyUserCode(ctx context.Context, userCode string, userID string) error {
    // Get device code information
    req, err := s.storage.GetDeviceCodeByUserCode(ctx, userCode)
    if err != nil {
        return ErrInvalidDeviceCode
    }

    // Store authorization
    err = s.storage.AuthorizeDeviceCode(ctx, req.DeviceCode, userID)
    if err != nil {
        return fmt.Errorf("failed to authorize device code: %w", err)
    }

    return nil
}

// ExchangeDeviceCode exchanges a device code for tokens
func (s *OAuth2Server) ExchangeDeviceCode(ctx context.Context, deviceCode string) (*TokenDetails, error) {
    // Get device code information
    req, err := s.storage.GetDeviceCodeInfo(ctx, deviceCode)
    if err != nil {
        return nil, ErrInvalidDeviceCode
    }

    // Check if code is expired
    if time.Now().After(req.ExpiresAt) {
        return nil, ErrDeviceCodeExpired
    }

    // Check if device is authorized
    userID, authorized, err := s.storage.GetDeviceCodeAuthorization(ctx, deviceCode)
    if err != nil {
        return nil, fmt.Errorf("failed to get device code authorization: %w", err)
    }

    if !authorized {
        return nil, ErrDeviceCodePending
    }

    // Generate tokens
    return s.generateTokens(ctx, userID, req.Scope)
}

// Helper functions

func generateSecureCode(length int) (string, error) {
    bytes := make([]byte, length)
    if _, err := rand.Read(bytes); err != nil {
        return "", err
    }
    return base64.RawURLEncoding.EncodeToString(bytes)[:length], nil
}

func generateUserCode(length int) (string, error) {
    const charset = "BCDFGHJKLMNPQRSTVWXZ" // Easily readable characters
    bytes := make([]byte, length)
    if _, err := rand.Read(bytes); err != nil {
        return "", err
    }
    
    code := make([]byte, length)
    for i := range bytes {
        code[i] = charset[int(bytes[i])%len(charset)]
        if i > 0 && i%4 == 0 {
            code = append(code, '-')
        }
    }
    return string(code), nil
}