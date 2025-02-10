package certpin

import (
    "crypto/sha256"
    "crypto/tls"
    "crypto/x509"
    "encoding/base64"
    "fmt"
    "net/http"
    "strings"
    "sync"
)

// PinSet represents a set of certificate pins
type PinSet struct {
    mu    sync.RWMutex
    pins  map[string][]string // hostname -> []pin
    backup map[string][]string // backup pins
}

// Pin represents a certificate pin in the format "sha256/base64-encoded-hash"
type Pin struct {
    Hash     []byte
    HashFunc string
}

// NewPinSet creates a new certificate pin set
func NewPinSet() *PinSet {
    return &PinSet{
        pins:   make(map[string][]string),
        backup: make(map[string][]string),
    }
}

// Add adds a pin for a hostname
func (ps *PinSet) Add(hostname string, pin string, isBackup bool) error {
    if !strings.HasPrefix(pin, "sha256/") {
        return fmt.Errorf("unsupported pin format: %s", pin)
    }

    ps.mu.Lock()
    defer ps.mu.Unlock()

    if isBackup {
        ps.backup[hostname] = append(ps.backup[hostname], pin)
    } else {
        ps.pins[hostname] = append(ps.pins[hostname], pin)
    }

    return nil
}

// Remove removes a pin for a hostname
func (ps *PinSet) Remove(hostname, pin string) {
    ps.mu.Lock()
    defer ps.mu.Unlock()

    // Remove from primary pins
    if pins, ok := ps.pins[hostname]; ok {
        for i, p := range pins {
            if p == pin {
                ps.pins[hostname] = append(pins[:i], pins[i+1:]...)
                break
            }
        }
    }

    // Remove from backup pins
    if pins, ok := ps.backup[hostname]; ok {
        for i, p := range pins {
            if p == pin {
                ps.backup[hostname] = append(pins[:i], pins[i+1:]...)
                break
            }
        }
    }
}

// Clear removes all pins for a hostname
func (ps *PinSet) Clear(hostname string) {
    ps.mu.Lock()
    defer ps.mu.Unlock()

    delete(ps.pins, hostname)
    delete(ps.backup, hostname)
}

// Verify checks if a certificate chain matches any of the pins for a hostname
func (ps *PinSet) Verify(hostname string, chain [][]*x509.Certificate) error {
    ps.mu.RLock()
    pins := ps.pins[hostname]
    backupPins := ps.backup[hostname]
    ps.mu.RUnlock()

    if len(pins) == 0 {
        return nil // No pins for this hostname
    }

    // Check each certificate in the chain
    for _, certs := range chain {
        for _, cert := range certs {
            if ps.matchesAnyPin(cert, pins) {
                return nil // Found a match
            }
            if len(backupPins) > 0 && ps.matchesAnyPin(cert, backupPins) {
                return nil // Found a backup match
            }
        }
    }

    return fmt.Errorf("certificate validation failed: no matching pins for %s", hostname)
}

// matchesAnyPin checks if a certificate matches any of the provided pins
func (ps *PinSet) matchesAnyPin(cert *x509.Certificate, pins []string) bool {
    certHash := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
    certPin := fmt.Sprintf("sha256/%s", base64.StdEncoding.EncodeToString(certHash[:]))

    for _, pin := range pins {
        if pin == certPin {
            return true
        }
    }

    return false
}

// Transport returns an http.Transport that verifies certificate pins
func (ps *PinSet) Transport() *http.Transport {
    return &http.Transport{
        TLSClientConfig: &tls.Config{
            VerifyPeerCertificate: func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
                if len(verifiedChains) == 0 {
                    return fmt.Errorf("no verified certificate chains")
                }

                // Get hostname from the first certificate
                hostname := verifiedChains[0][0].Subject.CommonName
                return ps.Verify(hostname, verifiedChains)
            },
        },
    }
}

// Client returns an http.Client that verifies certificate pins
func (ps *PinSet) Client() *http.Client {
    return &http.Client{
        Transport: ps.Transport(),
    }
}

// PinGenerator helps generate pins from certificates
type PinGenerator struct{}

// GeneratePin generates a pin from a certificate
func (pg *PinGenerator) GeneratePin(cert *x509.Certificate) string {
    hash := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
    return fmt.Sprintf("sha256/%s", base64.StdEncoding.EncodeToString(hash[:]))
}

// GeneratePinsFromChain generates pins for all certificates in a chain
func (pg *PinGenerator) GeneratePinsFromChain(chain []*x509.Certificate) []string {
    var pins []string
    for _, cert := range chain {
        pins = append(pins, pg.GeneratePin(cert))
    }
    return pins
}

// GeneratePinsFromPEM generates pins from PEM-encoded certificates
func (pg *PinGenerator) GeneratePinsFromPEM(pemData []byte) ([]string, error) {
    var pins []string
    var block *x509.Certificate
    var err error

    for len(pemData) > 0 {
        block, err = x509.ParseCertificate(pemData)
        if err != nil {
            return nil, fmt.Errorf("failed to parse certificate: %w", err)
        }

        pins = append(pins, pg.GeneratePin(block))
        pemData = pemData[len(block.Raw):]
    }

    return pins, nil
}