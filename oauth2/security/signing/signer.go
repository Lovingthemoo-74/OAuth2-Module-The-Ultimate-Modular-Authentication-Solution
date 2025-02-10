package signing

import (
    "bytes"
    "crypto/hmac"
    "crypto/sha256"
    "encoding/base64"
    "encoding/hex"
    "fmt"
    "io"
    "net/http"
    "sort"
    "strings"
    "time"
)

const (
    // Header names
    HeaderSignature     = "X-Signature"
    HeaderTimestamp     = "X-Timestamp"
    HeaderNonce        = "X-Nonce"
    HeaderKeyID        = "X-Key-ID"
    HeaderSignedHeaders = "X-Signed-Headers"

    // Time window for request validity
    DefaultTimeWindow = 5 * time.Minute
)

// SigningConfig holds configuration for request signing
type SigningConfig struct {
    TimeWindow    time.Duration
    RequireNonce  bool
    SignedHeaders []string
    SkipPaths    []string
}

// DefaultConfig returns default signing configuration
func DefaultConfig() SigningConfig {
    return SigningConfig{
        TimeWindow:    DefaultTimeWindow,
        RequireNonce:  true,
        SignedHeaders: []string{"Content-Type", "Accept"},
        SkipPaths:    []string{"/health", "/metrics"},
    }
}

// Signer handles request signing
type Signer struct {
    config SigningConfig
    keys   map[string][]byte // keyID -> secret
}

// NewSigner creates a new request signer
func NewSigner(config SigningConfig) *Signer {
    if config.TimeWindow == 0 {
        config = DefaultConfig()
    }

    return &Signer{
        config: config,
        keys:   make(map[string][]byte),
    }
}

// AddKey adds a signing key
func (s *Signer) AddKey(keyID string, secret []byte) {
    s.keys[keyID] = secret
}

// RemoveKey removes a signing key
func (s *Signer) RemoveKey(keyID string) {
    delete(s.keys, keyID)
}

// SignRequest signs an HTTP request
func (s *Signer) SignRequest(keyID string, r *http.Request) error {
    secret, ok := s.keys[keyID]
    if !ok {
        return fmt.Errorf("unknown key ID: %s", keyID)
    }

    // Add timestamp
    timestamp := fmt.Sprintf("%d", time.Now().Unix())
    r.Header.Set(HeaderTimestamp, timestamp)

    // Add nonce if required
    if s.config.RequireNonce {
        nonce := generateNonce()
        r.Header.Set(HeaderNonce, nonce)
    }

    // Add key ID
    r.Header.Set(HeaderKeyID, keyID)

    // Calculate signature
    signature, err := s.calculateSignature(r, secret)
    if err != nil {
        return fmt.Errorf("failed to calculate signature: %w", err)
    }

    // Add signature headers
    r.Header.Set(HeaderSignature, signature)
    r.Header.Set(HeaderSignedHeaders, strings.Join(s.getSignedHeaders(r), ";"))

    return nil
}

// VerifyRequest verifies a signed request
func (s *Signer) VerifyRequest(r *http.Request) error {
    // Check if path should be skipped
    for _, path := range s.config.SkipPaths {
        if strings.HasPrefix(r.URL.Path, path) {
            return nil
        }
    }

    // Get key ID
    keyID := r.Header.Get(HeaderKeyID)
    if keyID == "" {
        return fmt.Errorf("missing key ID")
    }

    secret, ok := s.keys[keyID]
    if !ok {
        return fmt.Errorf("unknown key ID: %s", keyID)
    }

    // Verify timestamp
    if err := s.verifyTimestamp(r); err != nil {
        return err
    }

    // Verify nonce if required
    if s.config.RequireNonce && r.Header.Get(HeaderNonce) == "" {
        return fmt.Errorf("missing nonce")
    }

    // Get provided signature
    providedSignature := r.Header.Get(HeaderSignature)
    if providedSignature == "" {
        return fmt.Errorf("missing signature")
    }

    // Calculate expected signature
    expectedSignature, err := s.calculateSignature(r, secret)
    if err != nil {
        return fmt.Errorf("failed to calculate signature: %w", err)
    }

    // Compare signatures
    if !hmac.Equal([]byte(providedSignature), []byte(expectedSignature)) {
        return fmt.Errorf("invalid signature")
    }

    return nil
}

// calculateSignature calculates the request signature
func (s *Signer) calculateSignature(r *http.Request, secret []byte) (string, error) {
    var buf bytes.Buffer

    // Add method
    buf.WriteString(r.Method)
    buf.WriteByte('\n')

    // Add path
    buf.WriteString(r.URL.Path)
    buf.WriteByte('\n')

    // Add query parameters
    query := r.URL.Query()
    if len(query) > 0 {
        keys := make([]string, 0, len(query))
        for k := range query {
            keys = append(keys, k)
        }
        sort.Strings(keys)

        for _, k := range keys {
            values := query[k]
            sort.Strings(values)
            for _, v := range values {
                buf.WriteString(k)
                buf.WriteByte('=')
                buf.WriteString(v)
                buf.WriteByte('\n')
            }
        }
    }

    // Add headers
    signedHeaders := s.getSignedHeaders(r)
    for _, header := range signedHeaders {
        values := r.Header[http.CanonicalHeaderKey(header)]
        sort.Strings(values)
        for _, v := range values {
            buf.WriteString(strings.ToLower(header))
            buf.WriteByte(':')
            buf.WriteString(strings.TrimSpace(v))
            buf.WriteByte('\n')
        }
    }

    // Add body if present
    if r.Body != nil {
        body, err := io.ReadAll(r.Body)
        if err != nil {
            return "", fmt.Errorf("failed to read body: %w", err)
        }
        // Restore body for later use
        r.Body = io.NopCloser(bytes.NewBuffer(body))
        
        if len(body) > 0 {
            hash := sha256.Sum256(body)
            buf.Write(hash[:])
        }
    }

    // Calculate HMAC
    h := hmac.New(sha256.New, secret)
    h.Write(buf.Bytes())
    signature := hex.EncodeToString(h.Sum(nil))

    return signature, nil
}

// verifyTimestamp verifies the request timestamp
func (s *Signer) verifyTimestamp(r *http.Request) error {
    ts := r.Header.Get(HeaderTimestamp)
    if ts == "" {
        return fmt.Errorf("missing timestamp")
    }

    timestamp, err := time.Parse(time.RFC3339, ts)
    if err != nil {
        return fmt.Errorf("invalid timestamp format")
    }

    now := time.Now()
    window := s.config.TimeWindow / 2

    if timestamp.Before(now.Add(-window)) || timestamp.After(now.Add(window)) {
        return fmt.Errorf("timestamp outside acceptable window")
    }

    return nil
}

// getSignedHeaders returns the list of headers to sign
func (s *Signer) getSignedHeaders(r *http.Request) []string {
    headers := make([]string, 0, len(s.config.SignedHeaders))
    for _, header := range s.config.SignedHeaders {
        if r.Header.Get(header) != "" {
            headers = append(headers, header)
        }
    }
    return headers
}

// generateNonce generates a random nonce
func generateNonce() string {
    b := make([]byte, 16)
    // In a real implementation, use crypto/rand
    return base64.URLEncoding.EncodeToString(b)
}