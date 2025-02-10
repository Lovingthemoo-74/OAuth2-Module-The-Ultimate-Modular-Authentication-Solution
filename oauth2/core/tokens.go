package core

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

var (
	ErrInvalidToken      = errors.New("invalid token")
	ErrTokenExpired      = errors.New("token expired")
	ErrMissingClaim      = errors.New("missing required claim")
	ErrTokenRevoked      = errors.New("token has been revoked")
	ErrInvalidSignature  = errors.New("invalid token signature")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
)

// TokenManager handles token operations
type TokenManager struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	store      TokenStore
}

// TokenStore defines the interface for token storage
type TokenStore interface {
	Store(ctx context.Context, token string, claims map[string]interface{}) error
	Get(ctx context.Context, token string) (map[string]interface{}, error)
	Delete(ctx context.Context, token string) error
	IsRevoked(ctx context.Context, token string) (bool, error)
}

// NewTokenManager creates a new token manager
func NewTokenManager(privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey, store TokenStore) *TokenManager {
	return &TokenManager{
		privateKey: privateKey,
		publicKey:  publicKey,
		store:      store,
	}
}

// GenerateToken creates a new JWT token with the provided claims
func (tm *TokenManager) GenerateToken(claims map[string]interface{}) (string, error) {
	// Validate required claims
	if err := validateRequiredClaims(claims); err != nil {
		return "", err
	}

	// Create token
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(claims))

	// Sign token
	signedToken, err := token.SignedString(tm.privateKey)
	if err != nil {
		return "", err
	}

	// Store token
	ctx := context.Background()
	if err := tm.store.Store(ctx, signedToken, claims); err != nil {
		return "", err
	}

	return signedToken, nil
}

// VerifyToken validates and returns the claims from a token
func (tm *TokenManager) VerifyToken(tokenString string) (map[string]interface{}, error) {
	// Parse token
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, ErrInvalidSignature
		}
		return tm.publicKey, nil
	})

	if err != nil {
		return nil, err
	}

	// Check if token is valid
	if !token.Valid {
		return nil, ErrInvalidToken
	}

	// Get claims
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrInvalidToken
	}

	// Check expiration
	if exp, ok := claims["exp"].(float64); ok {
		if time.Unix(int64(exp), 0).Before(time.Now()) {
			return nil, ErrTokenExpired
		}
	}

	// Check if token is revoked
	ctx := context.Background()
	if revoked, err := tm.store.IsRevoked(ctx, tokenString); err != nil {
		return nil, err
	} else if revoked {
		return nil, ErrTokenRevoked
	}

	return claims, nil
}

// RevokeToken invalidates a token
func (tm *TokenManager) RevokeToken(ctx context.Context, token string) error {
	return tm.store.Delete(ctx, token)
}

// RefreshToken generates a new access token using a refresh token
func (tm *TokenManager) RefreshToken(ctx context.Context, refreshToken string) (string, error) {
	// Verify refresh token
	claims, err := tm.VerifyToken(refreshToken)
	if err != nil {
		return "", ErrInvalidRefreshToken
	}

	// Ensure it's a refresh token
	if tokenType, ok := claims["type"].(string); !ok || tokenType != "refresh" {
		return "", ErrInvalidRefreshToken
	}

	// Generate new access token
	newClaims := make(map[string]interface{})
	for k, v := range claims {
		if k != "exp" && k != "iat" && k != "type" {
			newClaims[k] = v
		}
	}

	newClaims["exp"] = time.Now().Add(time.Hour).Unix()
	newClaims["iat"] = time.Now().Unix()
	newClaims["type"] = "access"

	return tm.GenerateToken(newClaims)
}

// VerifySignature checks if a token's signature is valid
func (tm *TokenManager) VerifySignature(tokenString string) (bool, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, ErrInvalidSignature
		}
		return tm.publicKey, nil
	})

	if err != nil {
		return false, err
	}

	return token.Valid, nil
}

// IsTokenRevoked checks if a token has been revoked
func (tm *TokenManager) IsTokenRevoked(ctx context.Context, token string) (bool, error) {
	return tm.store.IsRevoked(ctx, token)
}

// validateRequiredClaims checks if all required claims are present
func validateRequiredClaims(claims map[string]interface{}) error {
	required := []string{"sub", "aud", "exp"}
	for _, claim := range required {
		if _, ok := claims[claim]; !ok {
			return ErrMissingClaim
		}
	}
	return nil
}

// Helper function to convert claims to JSON
func claimsToJSON(claims map[string]interface{}) ([]byte, error) {
	return json.Marshal(claims)
}

// Helper function to parse claims from JSON
func claimsFromJSON(data []byte) (map[string]interface{}, error) {
	var claims map[string]interface{}
	if err := json.Unmarshal(data, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}