package webauthn

import (
    "bytes"
    "crypto/sha256"
    "encoding/base64"
    "encoding/json"
    "errors"
    "fmt"
    "net/http"
    "time"

    "github.com/go-webauthn/webauthn/protocol"
    "github.com/go-webauthn/webauthn/webauthn"
)

var (
    ErrInvalidChallenge = errors.New("invalid challenge")
    ErrInvalidOrigin    = errors.New("invalid origin")
    ErrUserNotFound     = errors.New("user not found")
    ErrCredentialExists = errors.New("credential already exists")
)

// WebAuthnConfig holds configuration for WebAuthn
type WebAuthnConfig struct {
    RPDisplayName string   // Relying Party display name
    RPID         string   // Relying Party ID (domain name)
    RPOrigins    []string // Allowed origins
}

// WebAuthnHandler handles WebAuthn operations
type WebAuthnHandler struct {
    webauthn *webauthn.WebAuthn
    config   WebAuthnConfig
    store    CredentialStore
}

// CredentialStore defines the interface for storing WebAuthn credentials
type CredentialStore interface {
    // StoreCredential stores a WebAuthn credential for a user
    StoreCredential(userID string, credential *webauthn.Credential) error
    
    // GetCredential retrieves a WebAuthn credential by ID
    GetCredential(credentialID []byte) (*webauthn.Credential, error)
    
    // GetCredentials retrieves all WebAuthn credentials for a user
    GetCredentials(userID string) ([]webauthn.Credential, error)
    
    // DeleteCredential removes a WebAuthn credential
    DeleteCredential(credentialID []byte) error
}

// WebAuthnUser represents a user in the WebAuthn system
type WebAuthnUser struct {
    ID          []byte
    Name        string
    DisplayName string
    Credentials []webauthn.Credential
}

// Implementation of webauthn.User interface
func (u *WebAuthnUser) WebAuthnID() []byte                 { return u.ID }
func (u *WebAuthnUser) WebAuthnName() string              { return u.Name }
func (u *WebAuthnUser) WebAuthnDisplayName() string       { return u.DisplayName }
func (u *WebAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.Credentials }
func (u *WebAuthnUser) WebAuthnIcon() string              { return "" }

// NewWebAuthnHandler creates a new WebAuthn handler
func NewWebAuthnHandler(config WebAuthnConfig, store CredentialStore) (*WebAuthnHandler, error) {
    wconfig := &webauthn.Config{
        RPDisplayName: config.RPDisplayName,
        RPID:         config.RPID,
        RPOrigin:     config.RPOrigins[0], // Primary origin
    }

    w, err := webauthn.New(wconfig)
    if err != nil {
        return nil, fmt.Errorf("failed to create WebAuthn: %w", err)
    }

    return &WebAuthnHandler{
        webauthn: w,
        config:   config,
        store:    store,
    }, nil
}

// BeginRegistration starts the credential registration process
func (h *WebAuthnHandler) BeginRegistration(user *WebAuthnUser) (*protocol.CredentialCreation, error) {
    // Get existing credentials
    credentials, err := h.store.GetCredentials(string(user.ID))
    if err != nil {
        return nil, fmt.Errorf("failed to get credentials: %w", err)
    }
    user.Credentials = credentials

    // Create credential creation options
    options, sessionData, err := h.webauthn.BeginRegistration(
        user,
        webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
            RequireResidentKey: protocol.Ptr(true),
            UserVerification:  protocol.VerificationRequired,
        }),
    )
    if err != nil {
        return nil, fmt.Errorf("failed to begin registration: %w", err)
    }

    // Store session data (implement this based on your session management)
    // sessionStore.Save(user.ID, sessionData)

    return options, nil
}

// FinishRegistration completes the credential registration process
func (h *WebAuthnHandler) FinishRegistration(user *WebAuthnUser, response *protocol.ParsedCredentialCreationData) error {
    // Get session data (implement this based on your session management)
    // sessionData := sessionStore.Get(user.ID)

    // Verify and create credential
    credential, err := h.webauthn.CreateCredential(user, webauthn.SessionData{}, response)
    if err != nil {
        return fmt.Errorf("failed to create credential: %w", err)
    }

    // Store the credential
    if err := h.store.StoreCredential(string(user.ID), credential); err != nil {
        return fmt.Errorf("failed to store credential: %w", err)
    }

    return nil
}

// BeginAuthentication starts the authentication process
func (h *WebAuthnHandler) BeginAuthentication(user *WebAuthnUser) (*protocol.CredentialAssertion, error) {
    // Get existing credentials
    credentials, err := h.store.GetCredentials(string(user.ID))
    if err != nil {
        return nil, fmt.Errorf("failed to get credentials: %w", err)
    }
    user.Credentials = credentials

    // Create assertion options
    options, sessionData, err := h.webauthn.BeginLogin(user)
    if err != nil {
        return nil, fmt.Errorf("failed to begin authentication: %w", err)
    }

    // Store session data (implement this based on your session management)
    // sessionStore.Save(user.ID, sessionData)

    return options, nil
}

// FinishAuthentication completes the authentication process
func (h *WebAuthnHandler) FinishAuthentication(user *WebAuthnUser, response *protocol.ParsedCredentialAssertionData) error {
    // Get session data (implement this based on your session management)
    // sessionData := sessionStore.Get(user.ID)

    // Get existing credentials
    credentials, err := h.store.GetCredentials(string(user.ID))
    if err != nil {
        return fmt.Errorf("failed to get credentials: %w", err)
    }
    user.Credentials = credentials

    // Verify the assertion
    _, err = h.webauthn.ValidateLogin(user, webauthn.SessionData{}, response)
    if err != nil {
        return fmt.Errorf("failed to validate login: %w", err)
    }

    return nil
}

// ValidateOrigin checks if the origin is allowed
func (h *WebAuthnHandler) ValidateOrigin(origin string) bool {
    for _, allowed := range h.config.RPOrigins {
        if origin == allowed {
            return true
        }
    }
    return false
}

// GenerateUserID generates a deterministic user ID for WebAuthn
func GenerateUserID(username string) []byte {
    hash := sha256.Sum256([]byte(username))
    return hash[:]
}

// CreateWebAuthnUser creates a new WebAuthn user
func CreateWebAuthnUser(username, displayName string) *WebAuthnUser {
    return &WebAuthnUser{
        ID:          GenerateUserID(username),
        Name:        username,
        DisplayName: displayName,
        Credentials: []webauthn.Credential{},
    }
}