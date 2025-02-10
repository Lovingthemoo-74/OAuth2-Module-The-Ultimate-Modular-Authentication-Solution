// Package common provides shared utilities and types used across the OAuth2 module.
package common

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/secure/precis"
)

// Common constants used across the application
const (
	// Time formats
	ISO8601Format = "2006-01-02T15:04:05Z07:00"
	
	// Default limits
	DefaultPageSize    = 20
	MaxPageSize       = 100
	MaxStringLength   = 4096
	MaxArrayLength    = 1000
	
	// Common headers
	HeaderRequestID     = "X-Request-ID"
	HeaderCorrelationID = "X-Correlation-ID"
	HeaderClientIP      = "X-Client-IP"
	HeaderRealIP        = "X-Real-IP"
	HeaderForwardedFor  = "X-Forwarded-For"
)

var (
	// Common regular expressions
	EmailRegex    = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	URLRegex      = regexp.MustCompile(`^https?://[^\s/$.?#].[^\s]*$`)
	UsernameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{2,29}$`)
	
	// Supported languages
	SupportedLanguages = []language.Tag{
		language.English,
		language.Spanish,
		language.French,
		language.German,
		language.Chinese,
	}
)

// GenerateRandomBytes generates cryptographically secure random bytes
func GenerateRandomBytes(length int) ([]byte, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return nil, err
	}
	return bytes, nil
}

// GenerateRandomString generates a URL-safe random string
func GenerateRandomString(length int) (string, error) {
	bytes, err := GenerateRandomBytes(length)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes)[:length], nil
}

// GenerateHexString generates a random hex string
func GenerateHexString(length int) (string, error) {
	bytes, err := GenerateRandomBytes((length + 1) / 2)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes)[:length], nil
}

// SanitizeString normalizes and validates a string using PRECIS framework
func SanitizeString(s string, maxLength int) (string, error) {
	if len(s) > maxLength {
		return "", ErrStringTooLong
	}

	profile := precis.NewIdentifier()
	return profile.String(s)
}

// ValidateURL validates a URL string
func ValidateURL(rawURL string) (*url.URL, error) {
	if !URLRegex.MatchString(rawURL) {
		return nil, ErrInvalidURL
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}

	if !parsedURL.IsAbs() {
		return nil, ErrRelativeURL
	}

	return parsedURL, nil
}

// ValidateEmail validates an email address
func ValidateEmail(email string) error {
	if !EmailRegex.MatchString(email) {
		return ErrInvalidEmail
	}
	return nil
}

// ValidateUsername validates a username
func ValidateUsername(username string) error {
	if !UsernameRegex.MatchString(username) {
		return ErrInvalidUsername
	}
	return nil
}

// ParseLanguageTag parses and validates a language tag
func ParseLanguageTag(tag string) (language.Tag, error) {
	parsed, err := language.Parse(tag)
	if err != nil {
		return language.Und, err
	}

	matcher := language.NewMatcher(SupportedLanguages)
	_, idx, conf := matcher.Match(parsed)
	
	if conf < 0.5 {
		return language.Und, ErrUnsupportedLanguage
	}

	return SupportedLanguages[idx], nil
}

// TruncateString truncates a string to the specified length
func TruncateString(s string, maxLength int) string {
	if len(s) <= maxLength {
		return s
	}
	return s[:maxLength-3] + "..."
}

// SplitTrimString splits a string and trims whitespace
func SplitTrimString(s string, sep string) []string {
	parts := strings.Split(s, sep)
	result := make([]string, 0, len(parts))
	
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	
	return result
}

// ParseDuration parses a duration string with support for days
func ParseDuration(s string) (time.Duration, error) {
	// Handle days first
	if strings.HasSuffix(s, "d") {
		days, err := time.ParseDuration(strings.TrimSuffix(s, "d") + "h")
		if err != nil {
			return 0, err
		}
		return days * 24, nil
	}

	return time.ParseDuration(s)
}

// GetClientIP extracts the client IP from request headers
func GetClientIP(headers map[string][]string) string {
	// Try X-Real-IP first
	if realIP := headers[HeaderRealIP]; len(realIP) > 0 {
		return realIP[0]
	}

	// Try X-Forwarded-For
	if forwardedFor := headers[HeaderForwardedFor]; len(forwardedFor) > 0 {
		// Get the first non-private IP
		ips := SplitTrimString(forwardedFor[0], ",")
		for _, ip := range ips {
			if !isPrivateIP(ip) {
				return ip
			}
		}
	}

	// Fallback to X-Client-IP
	if clientIP := headers[HeaderClientIP]; len(clientIP) > 0 {
		return clientIP[0]
	}

	return ""
}

// isPrivateIP checks if an IP address is private
func isPrivateIP(ip string) bool {
	// Simple check for private IP ranges
	return strings.HasPrefix(ip, "10.") ||
		strings.HasPrefix(ip, "172.16.") ||
		strings.HasPrefix(ip, "192.168.") ||
		ip == "127.0.0.1"
}