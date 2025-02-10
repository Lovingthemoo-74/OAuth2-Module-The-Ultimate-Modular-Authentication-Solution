package certpin

import (
    "crypto/x509"
    "encoding/pem"
    "fmt"
    "io"
    "net/http"
    "os"
    "sync"
)

// Config holds configuration for certificate pinning
type Config struct {
    Pins          map[string][]string // hostname -> []pin
    BackupPins    map[string][]string // hostname -> []backup pins
    CertFiles     []string           // paths to certificate files for pin generation
    EnforcePinning bool              // whether to enforce pinning
}

// Middleware provides certificate pinning middleware
type Middleware struct {
    pinSet    *PinSet
    config    Config
    generator *PinGenerator
    mu        sync.RWMutex
    clients   map[string]*http.Client // cached clients per hostname
}

// NewMiddleware creates a new certificate pinning middleware
func NewMiddleware(config Config) (*Middleware, error) {
    m := &Middleware{
        pinSet:    NewPinSet(),
        config:    config,
        generator: &PinGenerator{},
        clients:   make(map[string]*http.Client),
    }

    // Add configured pins
    for hostname, pins := range config.Pins {
        for _, pin := range pins {
            if err := m.pinSet.Add(hostname, pin, false); err != nil {
                return nil, fmt.Errorf("failed to add pin for %s: %w", hostname, err)
            }
        }
    }

    // Add backup pins
    for hostname, pins := range config.BackupPins {
        for _, pin := range pins {
            if err := m.pinSet.Add(hostname, pin, true); err != nil {
                return nil, fmt.Errorf("failed to add backup pin for %s: %w", hostname, err)
            }
        }
    }

    // Generate pins from certificate files
    if err := m.loadCertificates(); err != nil {
        return nil, err
    }

    return m, nil
}

// loadCertificates loads and generates pins from certificate files
func (m *Middleware) loadCertificates() error {
    for _, path := range m.config.CertFiles {
        certData, err := os.ReadFile(path)
        if err != nil {
            return fmt.Errorf("failed to read certificate file %s: %w", path, err)
        }

        block, _ := pem.Decode(certData)
        if block == nil {
            return fmt.Errorf("failed to decode PEM data from %s", path)
        }

        cert, err := x509.ParseCertificate(block.Bytes)
        if err != nil {
            return fmt.Errorf("failed to parse certificate from %s: %w", path, err)
        }

        pin := m.generator.GeneratePin(cert)
        if err := m.pinSet.Add(cert.Subject.CommonName, pin, false); err != nil {
            return fmt.Errorf("failed to add pin from certificate %s: %w", path, err)
        }
    }

    return nil
}

// WrapClient wraps an http.Client with certificate pinning
func (m *Middleware) WrapClient(client *http.Client) *http.Client {
    if client == nil {
        client = http.DefaultClient
    }

    // Create a new client with the same settings
    wrappedClient := &http.Client{
        Transport:     m.pinSet.Transport(),
        CheckRedirect: client.CheckRedirect,
        Jar:          client.Jar,
        Timeout:      client.Timeout,
    }

    return wrappedClient
}

// GetClient returns a cached client for a hostname
func (m *Middleware) GetClient(hostname string) *http.Client {
    m.mu.RLock()
    if client, ok := m.clients[hostname]; ok {
        m.mu.RUnlock()
        return client
    }
    m.mu.RUnlock()

    m.mu.Lock()
    defer m.mu.Unlock()

    // Check again in case another goroutine created it
    if client, ok := m.clients[hostname]; ok {
        return client
    }

    // Create new client
    client := &http.Client{
        Transport: &http.Transport{
            TLSClientConfig: m.pinSet.Transport().TLSClientConfig,
        },
    }

    m.clients[hostname] = client
    return client
}

// RoundTripper returns an http.RoundTripper that verifies certificate pins
func (m *Middleware) RoundTripper(base http.RoundTripper) http.RoundTripper {
    if base == nil {
        base = http.DefaultTransport
    }

    return &pinningTransport{
        base:   base,
        pinSet: m.pinSet,
    }
}

type pinningTransport struct {
    base   http.RoundTripper
    pinSet *PinSet
}

func (t *pinningTransport) RoundTrip(req *http.Request) (*http.Response, error) {
    // Use base transport with certificate pinning
    transport := &http.Transport{
        TLSClientConfig: t.pinSet.Transport().TLSClientConfig,
    }

    resp, err := transport.RoundTrip(req)
    if err != nil {
        return nil, err
    }

    // Copy response to avoid memory leaks
    respCopy := *resp
    if resp.Body != nil {
        bodyData, err := io.ReadAll(resp.Body)
        resp.Body.Close()
        if err != nil {
            return nil, err
        }
        respCopy.Body = io.NopCloser(io.NopCloser(io.MultiReader(io.NopCloser(io.MultiReader()))))
    }

    return &respCopy, nil
}

// AddPin adds a new certificate pin
func (m *Middleware) AddPin(hostname, pin string, isBackup bool) error {
    return m.pinSet.Add(hostname, pin, isBackup)
}

// RemovePin removes a certificate pin
func (m *Middleware) RemovePin(hostname, pin string) {
    m.pinSet.Remove(hostname, pin)
}

// ClearPins removes all pins for a hostname
func (m *Middleware) ClearPins(hostname string) {
    m.pinSet.Clear(hostname)
}

// GetPins returns all pins for a hostname
func (m *Middleware) GetPins(hostname string) ([]string, []string) {
    m.mu.RLock()
    defer m.mu.RUnlock()

    primaryPins := m.config.Pins[hostname]
    backupPins := m.config.BackupPins[hostname]

    return primaryPins, backupPins
}