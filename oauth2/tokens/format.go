package tokens

import (
    "encoding/json"
    "fmt"
    "time"

    "github.com/company/oauth2-module/oauth2/storage"
)

// TokenFormatter defines the interface for custom token formats
type TokenFormatter interface {
    // Format converts a token into its string representation
    Format(*storage.Token) (string, error)

    // Parse extracts token information from its string representation
    Parse(string) (*storage.Token, error)

    // Validate checks if a token string is valid
    Validate(string) error
}

// TokenFormat represents a token format configuration
type TokenFormat struct {
    Name      string          `json:"name"`
    Template  string          `json:"template"`
    Claims    []string        `json:"claims"`
    Encoding  string          `json:"encoding"`
    Signature SignatureConfig `json:"signature"`
}

// SignatureConfig represents signature configuration
type SignatureConfig struct {
    Algorithm string            `json:"algorithm"`
    Keys      map[string]string `json:"keys"`
    Headers   []string          `json:"headers"`
}

// CustomTokenFormatter implements TokenFormatter for custom formats
type CustomTokenFormatter struct {
    format TokenFormat
}

// NewCustomTokenFormatter creates a new custom token formatter
func NewCustomTokenFormatter(format TokenFormat) (*CustomTokenFormatter, error) {
    if err := validateFormat(format); err != nil {
        return nil, err
    }
    return &CustomTokenFormatter{format: format}, nil
}

// Format implements TokenFormatter.Format
func (f *CustomTokenFormatter) Format(token *storage.Token) (string, error) {
    // Build claims map
    claims := make(map[string]interface{})
    for _, claim := range f.format.Claims {
        value, err := f.extractClaim(token, claim)
        if err != nil {
            return "", fmt.Errorf("failed to extract claim %s: %w", claim, err)
        }
        claims[claim] = value
    }

    // Add standard claims
    claims["iat"] = token.IssuedAt.Unix()
    claims["exp"] = token.ExpiresAt.Unix()
    claims["jti"] = token.ID

    // Encode payload
    payload, err := json.Marshal(claims)
    if err != nil {
        return "", fmt.Errorf("failed to marshal claims: %w", err)
    }

    // Apply custom encoding
    encoded, err := f.encode(payload)
    if err != nil {
        return "", fmt.Errorf("failed to encode payload: %w", err)
    }

    // Sign the token
    signed, err := f.sign(encoded)
    if err != nil {
        return "", fmt.Errorf("failed to sign token: %w", err)
    }

    return signed, nil
}

// Parse implements TokenFormatter.Parse
func (f *CustomTokenFormatter) Parse(tokenString string) (*storage.Token, error) {
    // Verify signature
    payload, err := f.verify(tokenString)
    if err != nil {
        return "", fmt.Errorf("failed to verify token: %w", err)
    }

    // Decode payload
    decoded, err := f.decode(payload)
    if err != nil {
        return "", fmt.Errorf("failed to decode payload: %w", err)
    }

    // Parse claims
    var claims map[string]interface{}
    if err := json.Unmarshal(decoded, &claims); err != nil {
        return nil, fmt.Errorf("failed to unmarshal claims: %w", err)
    }

    // Build token
    token := &storage.Token{
        ID:        claims["jti"].(string),
        IssuedAt:  time.Unix(int64(claims["iat"].(float64)), 0),
        ExpiresAt: time.Unix(int64(claims["exp"].(float64)), 0),
    }

    // Extract custom claims
    for _, claim := range f.format.Claims {
        if err := f.setClaim(token, claim, claims[claim]); err != nil {
            return nil, fmt.Errorf("failed to set claim %s: %w", claim, err)
        }
    }

    return token, nil
}

// Validate implements TokenFormatter.Validate
func (f *CustomTokenFormatter) Validate(tokenString string) error {
    // Verify signature
    if _, err := f.verify(tokenString); err != nil {
        return err
    }

    // Parse token to validate format and claims
    token, err := f.Parse(tokenString)
    if err != nil {
        return err
    }

    // Check expiration
    if time.Now().After(token.ExpiresAt) {
        return fmt.Errorf("token expired")
    }

    return nil
}

// Helper functions

func validateFormat(format TokenFormat) error {
    if format.Name == "" {
        return fmt.Errorf("format name is required")
    }
    if format.Template == "" {
        return fmt.Errorf("format template is required")
    }
    if len(format.Claims) == 0 {
        return fmt.Errorf("at least one claim is required")
    }
    if format.Encoding == "" {
        return fmt.Errorf("encoding is required")
    }
    if format.Signature.Algorithm == "" {
        return fmt.Errorf("signature algorithm is required")
    }
    if len(format.Signature.Keys) == 0 {
        return fmt.Errorf("at least one signature key is required")
    }
    return nil
}

func (f *CustomTokenFormatter) extractClaim(token *storage.Token, claim string) (interface{}, error) {
    switch claim {
    case "sub":
        return token.UserID, nil
    case "client_id":
        return token.ClientID, nil
    case "scope":
        return token.Scope, nil
    case "type":
        return token.Type, nil
    default:
        return nil, fmt.Errorf("unknown claim: %s", claim)
    }
}

func (f *CustomTokenFormatter) setClaim(token *storage.Token, claim string, value interface{}) error {
    switch claim {
    case "sub":
        token.UserID = value.(string)
    case "client_id":
        token.ClientID = value.(string)
    case "scope":
        token.Scope = value.(string)
    case "type":
        token.Type = value.(string)
    default:
        return fmt.Errorf("unknown claim: %s", claim)
    }
    return nil
}

func (f *CustomTokenFormatter) encode(payload []byte) (string, error) {
    switch f.format.Encoding {
    case "base64":
        return base64.StdEncoding.EncodeToString(payload), nil
    case "base64url":
        return base64.URLEncoding.EncodeToString(payload), nil
    default:
        return "", fmt.Errorf("unsupported encoding: %s", f.format.Encoding)
    }
}

func (f *CustomTokenFormatter) decode(encoded string) ([]byte, error) {
    switch f.format.Encoding {
    case "base64":
        return base64.StdEncoding.DecodeString(encoded)
    case "base64url":
        return base64.URLEncoding.DecodeString(encoded)
    default:
        return nil, fmt.Errorf("unsupported encoding: %s", f.format.Encoding)
    }
}

func (f *CustomTokenFormatter) sign(payload string) (string, error) {
    switch f.format.Signature.Algorithm {
    case "HS256", "HS384", "HS512":
        return f.signHMAC(payload)
    case "RS256", "RS384", "RS512":
        return f.signRSA(payload)
    case "ES256", "ES384", "ES512":
        return f.signECDSA(payload)
    default:
        return "", fmt.Errorf("unsupported algorithm: %s", f.format.Signature.Algorithm)
    }
}

func (f *CustomTokenFormatter) verify(tokenString string) (string, error) {
    switch f.format.Signature.Algorithm {
    case "HS256", "HS384", "HS512":
        return f.verifyHMAC(tokenString)
    case "RS256", "RS384", "RS512":
        return f.verifyRSA(tokenString)
    case "ES256", "ES384", "ES512":
        return f.verifyECDSA(tokenString)
    default:
        return "", fmt.Errorf("unsupported algorithm: %s", f.format.Signature.Algorithm)
    }
}

// Example usage:
//
// format := TokenFormat{
//     Name: "custom-jwt",
//     Template: "{{header}}.{{payload}}.{{signature}}",
//     Claims: []string{"sub", "client_id", "scope"},
//     Encoding: "base64url",
//     Signature: SignatureConfig{
//         Algorithm: "RS256",
//         Keys: map[string]string{
//             "private": "...",
//             "public": "...",
//         },
//         Headers: []string{"kid", "alg"},
//     },
// }
//
// formatter, err := NewCustomTokenFormatter(format)
// if err != nil {
//     log.Fatal(err)
// }
//
// token := &storage.Token{...}
// tokenString, err := formatter.Format(token)
// if err != nil {
//     log.Fatal(err)
// }