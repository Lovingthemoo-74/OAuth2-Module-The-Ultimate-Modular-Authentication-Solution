package common

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"
)

func TestRandomGeneration(t *testing.T) {
	t.Run("GenerateRandomBytes", func(t *testing.T) {
		bytes, err := GenerateRandomBytes(32)
		require.NoError(t, err)
		assert.Len(t, bytes, 32)

		// Generate another to ensure randomness
		bytes2, err := GenerateRandomBytes(32)
		require.NoError(t, err)
		assert.NotEqual(t, bytes, bytes2)
	})

	t.Run("GenerateRandomString", func(t *testing.T) {
		str, err := GenerateRandomString(32)
		require.NoError(t, err)
		assert.Len(t, str, 32)

		// Verify URL-safe characters
		_, err = url.Parse("https://example.com/" + str)
		assert.NoError(t, err)
	})

	t.Run("GenerateHexString", func(t *testing.T) {
		str, err := GenerateHexString(32)
		require.NoError(t, err)
		assert.Len(t, str, 32)

		// Verify hex format
		_, err = hex.DecodeString(str)
		assert.NoError(t, err)
	})
}

func TestStringValidation(t *testing.T) {
	t.Run("SanitizeString", func(t *testing.T) {
		tests := []struct {
			name      string
			input     string
			maxLength int
			wantErr   bool
		}{
			{
				name:      "Valid string",
				input:     "test string",
				maxLength: 20,
				wantErr:   false,
			},
			{
				name:      "Too long",
				input:     "very long string that exceeds max length",
				maxLength: 10,
				wantErr:   true,
			},
			{
				name:      "Empty string",
				input:     "",
				maxLength: 10,
				wantErr:   false,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				result, err := SanitizeString(tt.input, tt.maxLength)
				if tt.wantErr {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
					assert.LessOrEqual(t, len(result), tt.maxLength)
				}
			})
		}
	})

	t.Run("ValidateURL", func(t *testing.T) {
		tests := []struct {
			name    string
			url     string
			wantErr bool
		}{
			{
				name:    "Valid HTTPS URL",
				url:     "https://example.com/path",
				wantErr: false,
			},
			{
				name:    "Valid HTTP URL",
				url:     "http://example.com",
				wantErr: false,
			},
			{
				name:    "Invalid scheme",
				url:     "ftp://example.com",
				wantErr: true,
			},
			{
				name:    "Relative URL",
				url:     "/path/to/resource",
				wantErr: true,
			},
			{
				name:    "Invalid URL",
				url:     "not a url",
				wantErr: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := ValidateURL(tt.url)
				if tt.wantErr {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("ValidateEmail", func(t *testing.T) {
		tests := []struct {
			name    string
			email   string
			wantErr bool
		}{
			{
				name:    "Valid email",
				email:   "test@example.com",
				wantErr: false,
			},
			{
				name:    "Invalid format",
				email:   "not an email",
				wantErr: true,
			},
			{
				name:    "Missing domain",
				email:   "test@",
				wantErr: true,
			},
			{
				name:    "Missing local part",
				email:   "@example.com",
				wantErr: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := ValidateEmail(tt.email)
				if tt.wantErr {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})
}

func TestLanguageHandling(t *testing.T) {
	t.Run("ParseLanguageTag", func(t *testing.T) {
		tests := []struct {
			name      string
			tag       string
			wantTag   language.Tag
			wantError bool
		}{
			{
				name:      "Valid English",
				tag:       "en",
				wantTag:   language.English,
				wantError: false,
			},
			{
				name:      "Valid Spanish",
				tag:       "es",
				wantTag:   language.Spanish,
				wantError: false,
			},
			{
				name:      "Unsupported language",
				tag:       "xx",
				wantTag:   language.Und,
				wantError: true,
			},
			{
				name:      "Invalid tag",
				tag:       "invalid",
				wantTag:   language.Und,
				wantError: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				tag, err := ParseLanguageTag(tt.tag)
				if tt.wantError {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
					assert.Equal(t, tt.wantTag, tag)
				}
			})
		}
	})
}

func TestStringOperations(t *testing.T) {
	t.Run("TruncateString", func(t *testing.T) {
		tests := []struct {
			name      string
			input     string
			maxLength int
			want      string
		}{
			{
				name:      "No truncation needed",
				input:     "short string",
				maxLength: 20,
				want:     "short string",
			},
			{
				name:      "Truncate with ellipsis",
				input:     "this is a very long string",
				maxLength: 10,
				want:     "this is...",
			},
			{
				name:      "Exact length",
				input:     "test",
				maxLength: 4,
				want:     "test",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				result := TruncateString(tt.input, tt.maxLength)
				assert.Equal(t, tt.want, result)
				assert.LessOrEqual(t, len(result), tt.maxLength)
			})
		}
	})

	t.Run("SplitTrimString", func(t *testing.T) {
		tests := []struct {
			name  string
			input string
			sep   string
			want  []string
		}{
			{
				name:  "Simple split",
				input: "a,b,c",
				sep:   ",",
				want:  []string{"a", "b", "c"},
			},
			{
				name:  "With whitespace",
				input: "  a  ,  b  ,  c  ",
				sep:   ",",
				want:  []string{"a", "b", "c"},
			},
			{
				name:  "Empty parts",
				input: "a,,c",
				sep:   ",",
				want:  []string{"a", "c"},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				result := SplitTrimString(tt.input, tt.sep)
				assert.Equal(t, tt.want, result)
			})
		}
	})
}

func TestDurationParsing(t *testing.T) {
	t.Run("ParseDuration", func(t *testing.T) {
		tests := []struct {
			name    string
			input   string
			want    time.Duration
			wantErr bool
		}{
			{
				name:    "Valid hours",
				input:   "2h",
				want:    2 * time.Hour,
				wantErr: false,
			},
			{
				name:    "Valid days",
				input:   "2d",
				want:    48 * time.Hour,
				wantErr: false,
			},
			{
				name:    "Invalid format",
				input:   "invalid",
				want:    0,
				wantErr: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := ParseDuration(tt.input)
				if tt.wantErr {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
					assert.Equal(t, tt.want, got)
				}
			})
		}
	})
}

func TestClientIP(t *testing.T) {
	t.Run("GetClientIP", func(t *testing.T) {
		tests := []struct {
			name    string
			headers map[string][]string
			want    string
		}{
			{
				name: "X-Real-IP",
				headers: map[string][]string{
					HeaderRealIP: {"1.2.3.4"},
				},
				want: "1.2.3.4",
			},
			{
				name: "X-Forwarded-For",
				headers: map[string][]string{
					HeaderForwardedFor: {"1.2.3.4, 10.0.0.1"},
				},
				want: "1.2.3.4",
			},
			{
				name: "X-Client-IP",
				headers: map[string][]string{
					HeaderClientIP: {"1.2.3.4"},
				},
				want: "1.2.3.4",
			},
			{
				name: "Private IP in X-Forwarded-For",
				headers: map[string][]string{
					HeaderForwardedFor: {"192.168.1.1, 1.2.3.4"},
				},
				want: "1.2.3.4",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got := GetClientIP(tt.headers)
				assert.Equal(t, tt.want, got)
			})
		}
	})
}