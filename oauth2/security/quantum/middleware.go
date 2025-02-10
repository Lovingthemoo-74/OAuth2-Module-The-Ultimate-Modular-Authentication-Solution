package quantum

import (
    "context"
    "encoding/base64"
    "fmt"
    "net/http"
    "strings"
    "time"

    "github.com/company/oauth2-module/oauth2/monitoring"
)

// Middleware provides quantum-resistant cryptography for requests
type Middleware struct {
    manager  *KeyManager
    monitor  monitoring.Monitor
    encap    *Encapsulator
    signer   *Signer
}

// Config represents middleware configuration
type Config struct {
    SignatureHeader    string
    EncapsulationMode  string
    KeyRotationPeriod  time.Duration
    StrictMode         bool
}

// NewMiddleware creates a new quantum crypto middleware
func NewMiddleware(manager *KeyManager, monitor monitoring.Monitor, config Config) *Middleware {
    return &Middleware{
        manager:  manager,
        monitor:  monitor,
        encap:    NewEncapsulator(manager),
        signer:   NewSigner(manager),
    }
}

// Handler wraps an HTTP handler with quantum cryptography
func (m *Middleware) Handler(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Skip quantum protection for certain paths
        if shouldSkip(r.URL.Path) {
            next.ServeHTTP(w, r)
            return
        }

        // Verify quantum signature if present
        if err := m.verifySignature(r); err != nil {
            m.handleError(w, r, "signature-verification-failed", err)
            return
        }

        // Handle quantum encapsulation
        if err := m.handleEncapsulation(w, r); err != nil {
            m.handleError(w, r, "encapsulation-failed", err)
            return
        }

        // Create response wrapper to handle quantum protection
        wrapper := &responseWrapper{
            ResponseWriter: w,
            middleware:    m,
            request:       r,
        }

        // Process request
        next.ServeHTTP(wrapper, r)
    })
}

// verifySignature verifies quantum signature
func (m *Middleware) verifySignature(r *http.Request) error {
    signature := r.Header.Get("X-Quantum-Signature")
    if signature == "" {
        return nil // No signature to verify
    }

    keyID, sig, err := parseSignature(signature)
    if err != nil {
        return fmt.Errorf("invalid signature format: %w", err)
    }

    // Get request data to verify
    data, err := getRequestData(r)
    if err != nil {
        return fmt.Errorf("failed to get request data: %w", err)
    }

    // Verify signature
    if err := m.signer.Verify(r.Context(), keyID, data, sig); err != nil {
        return fmt.Errorf("signature verification failed: %w", err)
    }

    return nil
}

// handleEncapsulation handles quantum encapsulation
func (m *Middleware) handleEncapsulation(w http.ResponseWriter, r *http.Request) error {
    encap := r.Header.Get("X-Quantum-Encap")
    if encap == "" {
        return nil // No encapsulation requested
    }

    keyID, ciphertext, err := parseEncapsulation(encap)
    if err != nil {
        return fmt.Errorf("invalid encapsulation format: %w", err)
    }

    // Get request data
    data, err := getRequestData(r)
    if err != nil {
        return fmt.Errorf("failed to get request data: %w", err)
    }

    // Decapsulate data
    decrypted, err := m.encap.Decapsulate(r.Context(), keyID, ciphertext, data)
    if err != nil {
        return fmt.Errorf("decapsulation failed: %w", err)
    }

    // Replace request body with decrypted data
    r.Body = newBodyReader(decrypted)

    return nil
}

// handleError handles middleware errors
func (m *Middleware) handleError(w http.ResponseWriter, r *http.Request, code string, err error) {
    m.monitor.Error(code, err, map[string]interface{}{
        "path":   r.URL.Path,
        "method": r.Method,
    })

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusBadRequest)
    w.Write([]byte(fmt.Sprintf(`{"error":"%s","message":"%s"}`, code, err.Error())))
}

// responseWrapper wraps http.ResponseWriter to add quantum protection
type responseWrapper struct {
    http.ResponseWriter
    middleware *Middleware
    request    *http.Request
    body      []byte
}

// Write implements http.ResponseWriter
func (w *responseWrapper) Write(data []byte) (int, error) {
    // Store body for quantum protection
    w.body = append(w.body, data...)
    return len(data), nil
}

// WriteHeader implements http.ResponseWriter
func (w *responseWrapper) WriteHeader(code int) {
    // Add quantum signature
    if err := w.addSignature(); err != nil {
        w.middleware.monitor.Error("response-signature-failed", err)
    }

    // Add quantum encapsulation if needed
    if err := w.addEncapsulation(); err != nil {
        w.middleware.monitor.Error("response-encapsulation-failed", err)
    }

    w.ResponseWriter.WriteHeader(code)

    // Write stored body
    if len(w.body) > 0 {
        w.ResponseWriter.Write(w.body)
    }
}

// addSignature adds quantum signature to response
func (w *responseWrapper) addSignature() error {
    // Generate signature
    signature, err := w.middleware.signer.Sign(
        w.request.Context(),
        "default",
        w.body,
    )
    if err != nil {
        return err
    }

    // Add signature header
    sig := fmt.Sprintf("default.%s", base64.URLEncoding.EncodeToString(signature))
    w.ResponseWriter.Header().Set("X-Quantum-Signature", sig)

    return nil
}

// addEncapsulation adds quantum encapsulation to response
func (w *responseWrapper) addEncapsulation() error {
    // Check if encapsulation is requested
    if w.request.Header.Get("X-Quantum-Encap") == "" {
        return nil
    }

    // Encapsulate response
    encrypted, ciphertext, err := w.middleware.encap.Encapsulate(
        w.request.Context(),
        "default",
        w.body,
    )
    if err != nil {
        return err
    }

    // Add encapsulation header
    encap := fmt.Sprintf("default.%s", base64.URLEncoding.EncodeToString(ciphertext))
    w.ResponseWriter.Header().Set("X-Quantum-Encap", encap)

    // Replace body with encrypted data
    w.body = encrypted

    return nil
}

// Helper functions

func shouldSkip(path string) bool {
    // Skip health checks, metrics, etc.
    switch path {
    case "/health", "/metrics", "/ready":
        return true
    default:
        return false
    }
}

func parseSignature(signature string) (string, []byte, error) {
    parts := strings.Split(signature, ".")
    if len(parts) != 2 {
        return "", nil, fmt.Errorf("invalid signature format")
    }

    sig, err := base64.URLEncoding.DecodeString(parts[1])
    if err != nil {
        return "", nil, fmt.Errorf("invalid signature encoding: %w", err)
    }

    return parts[0], sig, nil
}

func parseEncapsulation(encap string) (string, []byte, error) {
    parts := strings.Split(encap, ".")
    if len(parts) != 2 {
        return "", nil, fmt.Errorf("invalid encapsulation format")
    }

    ciphertext, err := base64.URLEncoding.DecodeString(parts[1])
    if err != nil {
        return "", nil, fmt.Errorf("invalid ciphertext encoding: %w", err)
    }

    return parts[0], ciphertext, nil
}

func getRequestData(r *http.Request) ([]byte, error) {
    // Read request body
    if r.Body != nil {
        data, err := io.ReadAll(r.Body)
        r.Body.Close()
        if err != nil {
            return nil, err
        }
        r.Body = newBodyReader(data)
        return data, nil
    }
    return nil, nil
}

func newBodyReader(data []byte) io.ReadCloser {
    return io.NopCloser(bytes.NewReader(data))
}

// Example usage:
//
// manager := NewKeyManager(monitor)
// middleware := NewMiddleware(manager, monitor, Config{
//     SignatureHeader:    "X-Quantum-Signature",
//     EncapsulationMode: "optional",
//     KeyRotationPeriod: 24 * time.Hour,
//     StrictMode:        false,
// })
//
// // Use middleware
// http.Handle("/api/", middleware.Handler(apiHandler))