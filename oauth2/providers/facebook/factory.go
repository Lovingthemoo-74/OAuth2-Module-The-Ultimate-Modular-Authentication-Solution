package facebook

import (
    "github.com/company/oauth2-module/oauth2/providers"
)

// NewFacebookProvider creates a new Facebook provider instance
func NewFacebookProvider(config providers.ProviderConfig) (providers.Provider, error) {
    return NewProvider(Config{
        ClientID:     config.ClientID,
        ClientSecret: config.ClientSecret,
        RedirectURI:  config.RedirectURI,
        Scopes:       config.Scopes,
    }), nil
}

// RegisterFacebookProvider registers the Facebook provider with the registry
func RegisterFacebookProvider(registry *providers.ProviderRegistry) {
    registry.RegisterProvider("facebook", NewFacebookProvider)
}