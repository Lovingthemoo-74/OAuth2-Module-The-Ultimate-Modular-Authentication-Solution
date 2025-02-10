package signing

import (
    "net/http"

    "github.com/company/oauth2-module/oauth2/security/audit"
)

// SigningMiddleware provides middleware for request signing
type SigningMiddleware struct {
    signer      *Signer
    auditLogger *audit.Logger
}

// NewSigningMiddleware creates a new signing middleware
func NewSigningMiddleware(config SigningConfig, auditLogger *audit.Logger) *SigningMiddleware {
    return &SigningMiddleware{
        signer:      NewSigner(config),
        auditLogger: auditLogger,
    }
}

// AddKey adds a signing key to the middleware
func (m *SigningMiddleware) AddKey(keyID string, secret []byte) {
    m.signer.AddKey(keyID, secret)
}

// RemoveKey removes a signing key from the middleware
func (m *SigningMiddleware) RemoveKey(keyID string) {
    m.signer.RemoveKey(keyID)
}

// Middleware returns the HTTP middleware handler
func (m *SigningMiddleware) Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Verify request signature
        if err := m.signer.VerifyRequest(r); err != nil {
            m.logSignatureError(r, err)
            http.Error(w, "Invalid request signature", http.StatusUnauthorized)
            return
        }

        // Log successful verification
        m.logSignatureVerification(r)

        // Call next handler
        next.ServeHTTP(w, r)
    })
}

// SignRequest signs an outgoing request
func (m *SigningMiddleware) SignRequest(keyID string, r *http.Request) error {
    return m.signer.SignRequest(keyID, r)
}

// logSignatureVerification logs successful signature verification
func (m *SigningMiddleware) logSignatureVerification(r *http.Request) {
    if m.auditLogger == nil {
        return
    }

    m.auditLogger.Log(r.Context(), audit.Event{
        Type:        audit.EventSignatureVerified,
        Severity:    audit.SeverityInfo,
        IPAddress:  r.RemoteAddr,
        Resource:   r.URL.Path,
        Action:     "signature_verification",
        Status:     "success",
        Description: "Request signature verified",
        Metadata: map[string]string{
            "method":      r.Method,
            "key_id":     r.Header.Get(HeaderKeyID),
            "timestamp":  r.Header.Get(HeaderTimestamp),
            "nonce":      r.Header.Get(HeaderNonce),
            "user_agent": r.UserAgent(),
        },
    })
}

// logSignatureError logs signature verification errors
func (m *SigningMiddleware) logSignatureError(r *http.Request, err error) {
    if m.auditLogger == nil {
        return
    }

    m.auditLogger.Log(r.Context(), audit.Event{
        Type:        audit.EventSignatureError,
        Severity:    audit.SeverityWarning,
        IPAddress:  r.RemoteAddr,
        Resource:   r.URL.Path,
        Action:     "signature_verification",
        Status:     "error",
        Description: err.Error(),
        Metadata: map[string]string{
            "method":      r.Method,
            "key_id":     r.Header.Get(HeaderKeyID),
            "timestamp":  r.Header.Get(HeaderTimestamp),
            "nonce":      r.Header.Get(HeaderNonce),
            "user_agent": r.UserAgent(),
        },
    })
}

// Client returns an HTTP client that automatically signs requests
func (m *SigningMiddleware) Client(keyID string) *http.Client {
    return &http.Client{
        Transport: &signingTransport{
            base:   http.DefaultTransport,
            signer: m.signer,
            keyID:  keyID,
        },
    }
}

type signingTransport struct {
    base   http.RoundTripper
    signer *Signer
    keyID  string
}

func (t *signingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
    // Clone request to avoid modifying the original
    req := r.Clone(r.Context())

    // Sign request
    if err := t.signer.SignRequest(t.keyID, req); err != nil {
        return nil, err
    }

    // Perform request
    return t.base.RoundTrip(req)
}