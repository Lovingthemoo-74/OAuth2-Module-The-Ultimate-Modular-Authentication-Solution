package facebook

import (
    "context"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "net/url"
    "strings"
)

const (
    authEndpoint     = "https://www.facebook.com/v18.0/dialog/oauth"
    tokenEndpoint    = "https://graph.facebook.com/v18.0/oauth/access_token"
    userInfoEndpoint = "https://graph.facebook.com/v18.0/me"
)

// Config holds Facebook OAuth2 configuration
type Config struct {
    ClientID     string
    ClientSecret string
    RedirectURI  string
    Scopes       []string
}

// Provider implements Facebook OAuth2 provider
type Provider struct {
    config Config
    client *http.Client
}

// UserInfo represents Facebook user information
type UserInfo struct {
    ID        string `json:"id"`
    Email     string `json:"email"`
    Name      string `json:"name"`
    FirstName string `json:"first_name"`
    LastName  string `json:"last_name"`
    Picture   struct {
        Data struct {
            URL string `json:"url"`
        } `json:"data"`
    } `json:"picture"`
}

// NewProvider creates a new Facebook OAuth2 provider
func NewProvider(config Config) *Provider {
    if len(config.Scopes) == 0 {
        config.Scopes = []string{"email", "public_profile"}
    }

    return &Provider{
        config: config,
        client: &http.Client{},
    }
}

// GetAuthURL returns the Facebook authorization URL
func (p *Provider) GetAuthURL(state string) string {
    params := url.Values{
        "client_id":     {p.config.ClientID},
        "redirect_uri":  {p.config.RedirectURI},
        "response_type": {"code"},
        "scope":        {strings.Join(p.config.Scopes, ",")},
        "state":        {state},
    }

    return fmt.Sprintf("%s?%s", authEndpoint, params.Encode())
}

// ExchangeCode exchanges an authorization code for access token
func (p *Provider) ExchangeCode(ctx context.Context, code string) (string, error) {
    params := url.Values{
        "client_id":     {p.config.ClientID},
        "client_secret": {p.config.ClientSecret},
        "redirect_uri":  {p.config.RedirectURI},
        "code":         {code},
    }

    req, err := http.NewRequestWithContext(ctx, "POST", tokenEndpoint, strings.NewReader(params.Encode()))
    if err != nil {
        return "", fmt.Errorf("failed to create token request: %w", err)
    }

    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

    resp, err := p.client.Do(req)
    if err != nil {
        return "", fmt.Errorf("failed to exchange code: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        body, _ := io.ReadAll(resp.Body)
        return "", fmt.Errorf("token exchange failed: %s", body)
    }

    var result struct {
        AccessToken string `json:"access_token"`
        TokenType   string `json:"token_type"`
        ExpiresIn   int    `json:"expires_in"`
    }

    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return "", fmt.Errorf("failed to decode token response: %w", err)
    }

    return result.AccessToken, nil
}

// GetUserInfo retrieves user information using the access token
func (p *Provider) GetUserInfo(ctx context.Context, accessToken string) (map[string]interface{}, error) {
    params := url.Values{
        "fields": {"id,email,name,first_name,last_name,picture"},
        "access_token": {accessToken},
    }

    req, err := http.NewRequestWithContext(ctx, "GET", 
        fmt.Sprintf("%s?%s", userInfoEndpoint, params.Encode()), nil)
    if err != nil {
        return nil, fmt.Errorf("failed to create user info request: %w", err)
    }

    resp, err := p.client.Do(req)
    if err != nil {
        return nil, fmt.Errorf("failed to get user info: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        body, _ := io.ReadAll(resp.Body)
        return nil, fmt.Errorf("user info request failed: %s", body)
    }

    var fbUser struct {
        ID        string `json:"id"`
        Email     string `json:"email"`
        Name      string `json:"name"`
        FirstName string `json:"first_name"`
        LastName  string `json:"last_name"`
        Picture   struct {
            Data struct {
                URL string `json:"url"`
            } `json:"data"`
        } `json:"picture"`
    }

    if err := json.NewDecoder(resp.Body).Decode(&fbUser); err != nil {
        return nil, fmt.Errorf("failed to decode user info: %w", err)
    }

    return map[string]interface{}{
        "provider_id":   fbUser.ID,
        "provider":      "facebook",
        "email":        fbUser.Email,
        "name":         fbUser.Name,
        "first_name":   fbUser.FirstName,
        "last_name":    fbUser.LastName,
        "picture_url":  fbUser.Picture.Data.URL,
    }, nil
}

// ValidateState validates the state parameter
func (p *Provider) ValidateState(state string, expectedState string) bool {
    return state == expectedState
}

// GetProviderName returns the provider name
func (p *Provider) GetProviderName() string {
    return "facebook"
}

// GetDefaultScopes returns the default scopes
func (p *Provider) GetDefaultScopes() []string {
    return []string{"email", "public_profile"}
}