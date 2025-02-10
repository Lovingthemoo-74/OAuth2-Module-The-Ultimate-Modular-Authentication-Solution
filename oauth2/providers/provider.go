package providers

import (
    "context"
    "errors"
)

var (
    ErrInvalidState     = errors.New("invalid state parameter")
    ErrCodeExchange     = errors.New("failed to exchange code")
    ErrUserInfo        = errors.New("failed to get user info")
    ErrInvalidProvider = errors.New("invalid provider")
)

// Provider defines the interface for OAuth2 identity providers
type Provider interface {
    // GetAuthURL returns the authorization URL for the provider
    GetAuthURL(state string) string

    // ExchangeCode exchanges an authorization code for an access token
    ExchangeCode(ctx context.Context, code string) (string, error)

    // GetUserInfo retrieves user information using the access token
    GetUserInfo(ctx context.Context, accessToken string) (map[string]interface{}, error)

    // ValidateState validates the state parameter
    ValidateState(state string, expectedState string) bool

    // GetProviderName returns the provider name
    GetProviderName() string

    // GetDefaultScopes returns the default scopes for the provider
    GetDefaultScopes() []string
}

// ProviderConfig holds common configuration for providers
type ProviderConfig struct {
    ClientID     string   `json:"client_id"`
    ClientSecret string   `json:"client_secret"`
    RedirectURI  string   `json:"redirect_uri"`
    Scopes       []string `json:"scopes"`
}

// ProviderFactory creates a new provider instance
type ProviderFactory func(config ProviderConfig) (Provider, error)

// ProviderRegistry manages available identity providers
type ProviderRegistry struct {
    providers map[string]ProviderFactory
}

// NewProviderRegistry creates a new provider registry
func NewProviderRegistry() *ProviderRegistry {
    return &ProviderRegistry{
        providers: make(map[string]ProviderFactory),
    }
}

// RegisterProvider registers a new provider factory
func (r *ProviderRegistry) RegisterProvider(name string, factory ProviderFactory) {
    r.providers[name] = factory
}

// GetProvider returns a provider instance by name
func (r *ProviderRegistry) GetProvider(name string, config ProviderConfig) (Provider, error) {
    factory, exists := r.providers[name]
    if !exists {
        return nil, ErrInvalidProvider
    }

    return factory(config)
}

// GetAvailableProviders returns a list of registered provider names
func (r *ProviderRegistry) GetAvailableProviders() []string {
    providers := make([]string, 0, len(r.providers))
    for name := range r.providers {
        providers = append(providers, name)
    }
    return providers
}

// UserInfo represents common user information across providers
type UserInfo struct {
    ID            string                 `json:"id"`
    Email         string                 `json:"email"`
    Name          string                 `json:"name"`
    FirstName     string                 `json:"first_name"`
    LastName      string                 `json:"last_name"`
    PictureURL    string                 `json:"picture_url"`
    Provider      string                 `json:"provider"`
    ProviderID    string                 `json:"provider_id"`
    RawAttributes map[string]interface{} `json:"raw_attributes"`
}

// ProviderManager manages OAuth2 provider operations
type ProviderManager struct {
    registry *ProviderRegistry
}

// NewProviderManager creates a new provider manager
func NewProviderManager(registry *ProviderRegistry) *ProviderManager {
    return &ProviderManager{
        registry: registry,
    }
}

// InitiateAuth starts the OAuth2 flow for a provider
func (m *ProviderManager) InitiateAuth(providerName string, config ProviderConfig, state string) (string, error) {
    provider, err := m.registry.GetProvider(providerName, config)
    if err != nil {
        return "", err
    }

    return provider.GetAuthURL(state), nil
}

// CompleteAuth completes the OAuth2 flow and returns user information
func (m *ProviderManager) CompleteAuth(ctx context.Context, providerName string, config ProviderConfig, code string, state string, expectedState string) (*UserInfo, error) {
    provider, err := m.registry.GetProvider(providerName, config)
    if err != nil {
        return nil, err
    }

    if !provider.ValidateState(state, expectedState) {
        return nil, ErrInvalidState
    }

    accessToken, err := provider.ExchangeCode(ctx, code)
    if err != nil {
        return nil, ErrCodeExchange
    }

    userData, err := provider.GetUserInfo(ctx, accessToken)
    if err != nil {
        return nil, ErrUserInfo
    }

    return mapToUserInfo(userData, providerName), nil
}

// Helper function to map provider data to common UserInfo structure
func mapToUserInfo(data map[string]interface{}, provider string) *UserInfo {
    userInfo := &UserInfo{
        Provider:      provider,
        RawAttributes: data,
    }

    // Map common fields
    if id, ok := data["provider_id"].(string); ok {
        userInfo.ProviderID = id
    }
    if email, ok := data["email"].(string); ok {
        userInfo.Email = email
    }
    if name, ok := data["name"].(string); ok {
        userInfo.Name = name
    }
    if firstName, ok := data["first_name"].(string); ok {
        userInfo.FirstName = firstName
    }
    if lastName, ok := data["last_name"].(string); ok {
        userInfo.LastName = lastName
    }
    if pictureURL, ok := data["picture_url"].(string); ok {
        userInfo.PictureURL = pictureURL
    }

    return userInfo
}