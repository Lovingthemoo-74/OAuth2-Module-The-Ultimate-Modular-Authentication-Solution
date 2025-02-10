package password

import (
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/nbutton23/zxcvbn-go"
)

var (
	ErrPasswordTooShort     = errors.New("password is too short")
	ErrMissingUppercase     = errors.New("password must contain at least one uppercase letter")
	ErrMissingLowercase     = errors.New("password must contain at least one lowercase letter")
	ErrMissingNumber        = errors.New("password must contain at least one number")
	ErrMissingSpecial       = errors.New("password must contain at least one special character")
	ErrContainsUsername     = errors.New("password must not contain the username")
	ErrCommonPassword       = errors.New("password is too common")
	ErrSequentialChars      = errors.New("password contains sequential characters")
	ErrRepeatedChars       = errors.New("password contains too many repeated characters")
	ErrContainsPersonalInfo = errors.New("password contains personal information")
	ErrKeyboardPattern     = errors.New("password contains keyboard pattern")
	ErrInsufficientEntropy = errors.New("password has insufficient entropy")
	ErrWeakPassword        = errors.New("password is too weak")
)

// Common keyboard patterns
var keyboardPatterns = []string{
	"qwerty", "asdfgh", "zxcvbn", "qwertz", "azerty",
	"!@#$%^", "123qwe", "1qaz2wsx",
}

// Personal info patterns
var personalInfoPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\d{4}`),                          // Years
	regexp.MustCompile(`(?:19|20)\d{2}`),                // Full years
	regexp.MustCompile(`\d{2}[-/]\d{2}[-/]\d{2,4}`),     // Dates
	regexp.MustCompile(`\d{3}[-.]?\d{3}[-.]?\d{4}`),     // Phone numbers
	regexp.MustCompile(`\d{5}[-]?\d{4}`),                // ZIP+4
}

// PasswordPolicy defines the requirements for password validation
type PasswordPolicy struct {
	MinLength            int
	RequireUppercase     bool
	RequireLowercase     bool
	RequireNumbers       bool
	RequireSpecial       bool
	MaxRepeated         int
	PreventSequential   bool
	CheckCommonPasswords bool
	MinEntropy          float64
	MinStrengthScore    int
	PreventPersonalInfo bool
	PreventKeyboardPatterns bool
}

// DefaultPolicy returns a recommended password policy
func DefaultPolicy() PasswordPolicy {
	return PasswordPolicy{
		MinLength:              12,
		RequireUppercase:       true,
		RequireLowercase:       true,
		RequireNumbers:         true,
		RequireSpecial:         true,
		MaxRepeated:           3,
		PreventSequential:     true,
		CheckCommonPasswords:   true,
		MinEntropy:            60.0,
		MinStrengthScore:      3,
		PreventPersonalInfo:   true,
		PreventKeyboardPatterns: true,
	}
}

// Validator handles password validation
type Validator struct {
	policy         PasswordPolicy
	commonPasswords map[string]struct{}
}

// NewValidator creates a new password validator
func NewValidator(policy PasswordPolicy) *Validator {
	return &Validator{
		policy:         policy,
		commonPasswords: loadCommonPasswords(),
	}
}

// ValidatePassword checks if a password meets the policy requirements
func (v *Validator) ValidatePassword(password, username string, userInfo map[string]string) error {
	// Basic length check
	if len(password) < v.policy.MinLength {
		return fmt.Errorf("%w: minimum length is %d", ErrPasswordTooShort, v.policy.MinLength)
	}

	// Character requirements
	if err := v.checkCharacterRequirements(password); err != nil {
		return err
	}

	// Check for username in password
	if len(username) > 0 && containsInsensitive(password, username) {
		return ErrContainsUsername
	}

	// Check for common passwords
	if v.policy.CheckCommonPasswords && v.isCommonPassword(password) {
		return ErrCommonPassword
	}

	// Check for sequential characters
	if v.policy.PreventSequential && hasSequentialChars(password) {
		return ErrSequentialChars
	}

	// Check for repeated characters
	if v.policy.MaxRepeated > 0 && hasRepeatedChars(password, v.policy.MaxRepeated) {
		return ErrRepeatedChars
	}

	// Check for keyboard patterns
	if v.policy.PreventKeyboardPatterns && hasKeyboardPattern(password) {
		return ErrKeyboardPattern
	}

	// Check for personal information
	if v.policy.PreventPersonalInfo && v.containsPersonalInfo(password, userInfo) {
		return ErrContainsPersonalInfo
	}

	// Check password entropy
	if v.policy.MinEntropy > 0 {
		entropy := calculateEntropy(password)
		if entropy < v.policy.MinEntropy {
			return fmt.Errorf("%w: entropy %.2f is below minimum %.2f", ErrInsufficientEntropy, entropy, v.policy.MinEntropy)
		}
	}

	// Check password strength using zxcvbn
	if v.policy.MinStrengthScore > 0 {
		strength := zxcvbn.PasswordStrength(password, []string{username})
		if strength.Score < v.policy.MinStrengthScore {
			return fmt.Errorf("%w: score %d is below minimum %d", ErrWeakPassword, strength.Score, v.policy.MinStrengthScore)
		}
	}

	return nil
}

// checkCharacterRequirements checks for required character types
func (v *Validator) checkCharacterRequirements(password string) error {
	var hasUpper, hasLower, hasNumber, hasSpecial bool

	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		}
	}

	if v.policy.RequireUppercase && !hasUpper {
		return ErrMissingUppercase
	}
	if v.policy.RequireLowercase && !hasLower {
		return ErrMissingLowercase
	}
	if v.policy.RequireNumbers && !hasNumber {
		return ErrMissingNumber
	}
	if v.policy.RequireSpecial && !hasSpecial {
		return ErrMissingSpecial
	}

	return nil
}

// containsPersonalInfo checks if password contains personal information
func (v *Validator) containsPersonalInfo(password string, userInfo map[string]string) bool {
	// Check against provided user info
	for _, info := range userInfo {
		if len(info) > 3 && containsInsensitive(password, info) {
			return true
		}
	}

	// Check against common patterns
	for _, pattern := range personalInfoPatterns {
		if pattern.MatchString(password) {
			return true
		}
	}

	return false
}

// calculateEntropy calculates password entropy
func calculateEntropy(password string) float64 {
	if len(password) == 0 {
		return 0
	}

	// Count character frequencies
	freqs := make(map[rune]int)
	for _, char := range password {
		freqs[char]++
	}

	// Calculate entropy using Shannon's formula
	var entropy float64
	length := float64(len(password))
	for _, count := range freqs {
		prob := float64(count) / length
		entropy -= prob * math.Log2(prob)
	}

	// Adjust for password length
	return entropy * length
}

// hasKeyboardPattern checks for common keyboard patterns
func hasKeyboardPattern(password string) bool {
	lower := strings.ToLower(password)
	for _, pattern := range keyboardPatterns {
		if strings.Contains(lower, pattern) || strings.Contains(lower, reverse(pattern)) {
			return true
		}
	}
	return false
}

// Helper functions (existing ones remain unchanged)
func containsInsensitive(s, substr string) bool {
	s, substr = toLower(s), toLower(substr)
	return len(substr) > 0 && len(s) >= len(substr) && contains(s, substr)
}

func toLower(s string) string {
	lower := make([]rune, len(s))
	for i, r := range s {
		lower[i] = unicode.ToLower(r)
	}
	return string(lower)
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func hasSequentialChars(s string) bool {
	if len(s) < 3 {
		return false
	}

	for i := 0; i < len(s)-2; i++ {
		if s[i+1] == s[i]+1 && s[i+2] == s[i]+2 {
			return true
		}
		if s[i+1] == s[i]-1 && s[i+2] == s[i]-2 {
			return true
		}
	}
	return false
}

func hasRepeatedChars(s string, max int) bool {
	count := 1
	for i := 1; i < len(s); i++ {
		if s[i] == s[i-1] {
			count++
			if count > max {
				return true
			}
		} else {
			count = 1
		}
	}
	return false
}

func reverse(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

// loadCommonPasswords loads a list of common passwords from file
func loadCommonPasswords() map[string]struct{} {
	common := make(map[string]struct{})
	
	data, err := os.ReadFile("oauth2/security/password/common_passwords.txt")
	if err != nil {
		log.Printf("Warning: Could not load common passwords file: %v", err)
		return common
	}

	passwords := strings.Split(string(data), "\n")
	for _, pass := range passwords {
		pass = strings.TrimSpace(pass)
		if pass != "" {
			common[toLower(pass)] = struct{}{}
		}
	}

	return common
}

func (v *Validator) isCommonPassword(password string) bool {
	_, exists := v.commonPasswords[toLower(password)]
	return exists
}

// GenerateRequirements returns a list of password requirements
func (v *Validator) GenerateRequirements() []string {
	var reqs []string

	reqs = append(reqs, fmt.Sprintf("- Minimum length: %d characters", v.policy.MinLength))
	if v.policy.RequireUppercase {
		reqs = append(reqs, "- At least one uppercase letter")
	}
	if v.policy.RequireLowercase {
		reqs = append(reqs, "- At least one lowercase letter")
	}
	if v.policy.RequireNumbers {
		reqs = append(reqs, "- At least one number")
	}
	if v.policy.RequireSpecial {
		reqs = append(reqs, "- At least one special character")
	}
	if v.policy.PreventSequential {
		reqs = append(reqs, "- No sequential characters")
	}
	if v.policy.MaxRepeated > 0 {
		reqs = append(reqs, fmt.Sprintf("- No more than %d repeated characters", v.policy.MaxRepeated))
	}
	if v.policy.PreventKeyboardPatterns {
		reqs = append(reqs, "- No keyboard patterns (e.g., qwerty)")
	}
	if v.policy.PreventPersonalInfo {
		reqs = append(reqs, "- No personal information")
	}
	if v.policy.MinEntropy > 0 {
		reqs = append(reqs, fmt.Sprintf("- Minimum entropy: %.1f bits", v.policy.MinEntropy))
	}
	if v.policy.MinStrengthScore > 0 {
		reqs = append(reqs, fmt.Sprintf("- Minimum strength score: %d/4", v.policy.MinStrengthScore))
	}
	reqs = append(reqs, "- Must not contain username")
	if v.policy.CheckCommonPasswords {
		reqs = append(reqs, "- Must not be a commonly used password")
	}

	return reqs
}