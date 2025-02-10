package graphql

import (
    "context"
    "time"

    "github.com/99designs/gqlgen/graphql"
    "github.com/company/oauth2-module/oauth2/storage"
)

// Resolver is the base resolver for all GraphQL operations
type Resolver struct {
    store storage.Storage
}

// NewResolver creates a new resolver instance
func NewResolver(store storage.Storage) *Resolver {
    return &Resolver{store: store}
}

// Query resolvers
type queryResolver struct{ *Resolver }

func (r *Resolver) Query() QueryResolver { return &queryResolver{r} }

func (r *queryResolver) Token(ctx context.Context, id string) (*Token, error) {
    token, err := r.store.GetToken(ctx, id)
    if err != nil {
        return nil, err
    }
    return mapTokenToGraphQL(token), nil
}

func (r *queryResolver) Tokens(ctx context.Context, userID string, filter *TokenFilter) ([]*Token, error) {
    tokens, err := r.store.ListTokens(ctx, userID)
    if err != nil {
        return nil, err
    }

    var result []*Token
    for _, t := range tokens {
        if matchesTokenFilter(t, filter) {
            result = append(result, mapTokenToGraphQL(t))
        }
    }
    return result, nil
}

func (r *queryResolver) Client(ctx context.Context, id string) (*Client, error) {
    client, err := r.store.GetClient(ctx, id)
    if err != nil {
        return nil, err
    }
    return mapClientToGraphQL(client), nil
}

func (r *queryResolver) Clients(ctx context.Context, filter *ClientFilter) ([]*Client, error) {
    clients, err := r.store.ListClients(ctx)
    if err != nil {
        return nil, err
    }

    var result []*Client
    for _, c := range clients {
        if matchesClientFilter(c, filter) {
            result = append(result, mapClientToGraphQL(c))
        }
    }
    return result, nil
}

// Mutation resolvers
type mutationResolver struct{ *Resolver }

func (r *Resolver) Mutation() MutationResolver { return &mutationResolver{r} }

func (r *mutationResolver) CreateToken(ctx context.Context, input CreateTokenInput) (*TokenPayload, error) {
    token := &storage.Token{
        UserID:     input.UserID,
        ClientID:   input.ClientID,
        Type:       string(input.Type),
        Scope:      input.Scope,
        DeviceCode: input.DeviceCode,
        UserCode:   input.UserCode,
        IssuedAt:   time.Now(),
        ExpiresAt:  time.Now().Add(24 * time.Hour), // TODO: Make configurable
    }

    if err := r.store.SaveToken(ctx, token); err != nil {
        return &TokenPayload{
            Errors: []*Error{{
                Code:    "SAVE_FAILED",
                Message: err.Error(),
            }},
        }, nil
    }

    return &TokenPayload{
        Token: mapTokenToGraphQL(token),
    }, nil
}

func (r *mutationResolver) RevokeToken(ctx context.Context, id string) (*TokenPayload, error) {
    if err := r.store.RevokeToken(ctx, id); err != nil {
        return &TokenPayload{
            Errors: []*Error{{
                Code:    "REVOKE_FAILED",
                Message: err.Error(),
            }},
        }, nil
    }

    token, err := r.store.GetToken(ctx, id)
    if err != nil {
        return &TokenPayload{
            Errors: []*Error{{
                Code:    "NOT_FOUND",
                Message: err.Error(),
            }},
        }, nil
    }

    return &TokenPayload{
        Token: mapTokenToGraphQL(token),
    }, nil
}

// Helper functions for mapping between storage and GraphQL types
func mapTokenToGraphQL(t *storage.Token) *Token {
    return &Token{
        ID:           t.ID,
        UserID:       t.UserID,
        ClientID:     t.ClientID,
        Type:         TokenType(t.Type),
        Scope:        t.Scope,
        AccessToken:  t.AccessToken,
        RefreshToken: &t.RefreshToken,
        ExpiresAt:    t.ExpiresAt,
        IssuedAt:     t.IssuedAt,
        RevokedAt:    t.RevokedAt,
        DeviceCode:   &t.DeviceCode,
        UserCode:     &t.UserCode,
    }
}

func mapClientToGraphQL(c *storage.Client) *Client {
    return &Client{
        ID:            c.ID,
        Secret:        c.Secret,
        Name:          c.Name,
        RedirectURIs:  c.RedirectURIs,
        GrantTypes:    mapGrantTypes(c.GrantTypes),
        Scopes:        c.Scopes,
        CreatedAt:     c.CreatedAt,
        UpdatedAt:     c.UpdatedAt,
        IsConfidential: c.IsConfidential,
    }
}

func mapGrantTypes(types []string) []GrantType {
    var result []GrantType
    for _, t := range types {
        result = append(result, GrantType(t))
    }
    return result
}

// Filter matching functions
func matchesTokenFilter(token *storage.Token, filter *TokenFilter) bool {
    if filter == nil {
        return true
    }

    if filter.UserID != nil && token.UserID != *filter.UserID {
        return false
    }

    if filter.ClientID != nil && token.ClientID != *filter.ClientID {
        return false
    }

    if filter.Type != nil && string(*filter.Type) != token.Type {
        return false
    }

    if filter.IsRevoked != nil {
        isRevoked := token.RevokedAt != nil
        if *filter.IsRevoked != isRevoked {
            return false
        }
    }

    if filter.StartDate != nil && token.IssuedAt.Before(*filter.StartDate) {
        return false
    }

    if filter.EndDate != nil && token.IssuedAt.After(*filter.EndDate) {
        return false
    }

    return true
}

func matchesClientFilter(client *storage.Client, filter *ClientFilter) bool {
    if filter == nil {
        return true
    }

    if filter.Name != nil && client.Name != *filter.Name {
        return false
    }

    if filter.GrantType != nil {
        found := false
        for _, gt := range client.GrantTypes {
            if string(*filter.GrantType) == gt {
                found = true
                break
            }
        }
        if !found {
            return false
        }
    }

    if filter.Scope != nil {
        found := false
        for _, s := range client.Scopes {
            if *filter.Scope == s {
                found = true
                break
            }
        }
        if !found {
            return false
        }
    }

    if filter.IsConfidential != nil && client.IsConfidential != *filter.IsConfidential {
        return false
    }

    return true
}

// Scalar implementations
func MarshalDateTime(t time.Time) graphql.Marshaler {
    return graphql.MarshalTime(t)
}

func UnmarshalDateTime(v interface{}) (time.Time, error) {
    return graphql.UnmarshalTime(v)
}

func MarshalJSON(v interface{}) graphql.Marshaler {
    return graphql.MarshalAny(v)
}

func UnmarshalJSON(v interface{}) (interface{}, error) {
    return v, nil
}