// Package testutils provides utilities for testing the OAuth2 module.
package testutils

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

// TestContext creates a context with timeout for tests
func TestContext(t *testing.T) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// TestLogger creates a test logger
func TestLogger(t *testing.T) *zap.Logger {
	return zaptest.NewLogger(t)
}

// RandomString generates a random string of specified length
func RandomString(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)[:length]
}

// MockHTTPResponse creates a mock HTTP response for testing
func MockHTTPResponse(code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Body:       NewMockBody(body),
	}
}

// NewTestServer creates a test HTTP server
func NewTestServer(t *testing.T, handler http.Handler) *httptest.Server {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

// AssertPanic asserts that a function panics
func AssertPanic(t *testing.T, f func()) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic but got none")
		}
	}()
	f()
}

// EdgeCases provides common edge cases for testing
var EdgeCases = struct {
	Strings []string
	Numbers []int64
	Times   []time.Time
}{
	Strings: []string{
		"",                    // Empty string
		" ",                   // Single space
		"  ",                  // Multiple spaces
		"\t",                  // Tab
		"\n",                  // Newline
		"\r\n",               // Windows newline
		"null",               // null string
		"undefined",          // undefined string
		"<script>",           // XSS attempt
		"'; DROP TABLE--",    // SQL injection attempt
		"../../../etc/passwd", // Path traversal attempt
		string([]byte{0}),    // Null byte
		RandomString(1024),   // Long string
		"αβγδε",              // Unicode
		"🔒🔑📱",              // Emojis
	},
	Numbers: []int64{
		0,                    // Zero
		-1,                   // Negative
		1,                    // Positive
		-9223372036854775808, // Min int64
		9223372036854775807,  // Max int64
		42,                   // Common number
	},
	Times: []time.Time{
		time.Time{},                // Zero time
		time.Now(),                 // Current time
		time.Now().Add(24 * time.Hour), // Future
		time.Now().Add(-24 * time.Hour), // Past
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), // Unix epoch
		time.Date(2038, 1, 19, 3, 14, 7, 0, time.UTC), // Y2K38
	},
}

// ErrorCases provides common error scenarios for testing
type ErrorCase struct {
	Name        string
	Setup       func() error
	ExpectedErr error
}

// CommonErrorCases returns common error scenarios
func CommonErrorCases() []ErrorCase {
	return []ErrorCase{
		{
			Name: "Context Cancelled",
			Setup: func() error {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				<-ctx.Done()
				return ctx.Err()
			},
			ExpectedErr: context.Canceled,
		},
		{
			Name: "Context Timeout",
			Setup: func() error {
				ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
				defer cancel()
				<-ctx.Done()
				return ctx.Err()
			},
			ExpectedErr: context.DeadlineExceeded,
		},
		{
			Name: "Network Error",
			Setup: func() error {
				return fmt.Errorf("connection refused")
			},
			ExpectedErr: fmt.Errorf("connection refused"),
		},
	}
}

// SecurityTestCases provides security-focused test cases
type SecurityTestCase struct {
	Name     string
	Input    interface{}
	Setup    func() error
	Validate func(t *testing.T, result interface{})
}

// CommonSecurityTests returns common security test scenarios
func CommonSecurityTests() []SecurityTestCase {
	return []SecurityTestCase{
		{
			Name:  "SQL Injection Attempt",
			Input: "'; DROP TABLE users; --",
			Validate: func(t *testing.T, result interface{}) {
				require.NotContains(t, result, "DROP TABLE")
			},
		},
		{
			Name:  "XSS Attempt",
			Input: "<script>alert('xss')</script>",
			Validate: func(t *testing.T, result interface{}) {
				require.NotContains(t, result, "<script>")
			},
		},
		{
			Name:  "Path Traversal Attempt",
			Input: "../../../etc/passwd",
			Validate: func(t *testing.T, result interface{}) {
				require.NotContains(t, result, "/etc/passwd")
			},
		},
	}
}

// PerformanceTestCase defines a performance test scenario
type PerformanceTestCase struct {
	Name           string
	Iterations     int
	Concurrent     int
	Setup          func() error
	Cleanup        func()
	Operation      func() error
	ExpectedMaxMS  int64
	ExpectedAvgMS  int64
}

// RunPerformanceTest executes a performance test case
func RunPerformanceTest(t *testing.T, tc PerformanceTestCase) {
	if tc.Setup != nil {
		err := tc.Setup()
		require.NoError(t, err)
	}

	if tc.Cleanup != nil {
		defer tc.Cleanup()
	}

	results := make([]int64, tc.Iterations)
	for i := 0; i < tc.Iterations; i++ {
		start := time.Now()
		err := tc.Operation()
		require.NoError(t, err)
		results[i] = time.Since(start).Milliseconds()
	}

	var total int64
	var max int64
	for _, ms := range results {
		total += ms
		if ms > max {
			max = ms
		}
	}
	avg := total / int64(tc.Iterations)

	require.LessOrEqual(t, max, tc.ExpectedMaxMS,
		"Maximum execution time %dms exceeds expected %dms", max, tc.ExpectedMaxMS)
	require.LessOrEqual(t, avg, tc.ExpectedAvgMS,
		"Average execution time %dms exceeds expected %dms", avg, tc.ExpectedAvgMS)
}

// MockBody implements io.ReadCloser for testing
type MockBody struct {
	content string
	index   int
}

func NewMockBody(content string) *MockBody {
	return &MockBody{content: content}
}

func (m *MockBody) Read(p []byte) (n int, err error) {
	if m.index >= len(m.content) {
		return 0, nil
	}
	n = copy(p, m.content[m.index:])
	m.index += n
	return
}

func (m *MockBody) Close() error {
	return nil
}

// AssertHTTPStatus checks the HTTP status code
func AssertHTTPStatus(t *testing.T, expected, actual int) {
	require.Equal(t, expected, actual,
		"Expected status code %d but got %d", expected, actual)
}

// AssertJSONResponse checks JSON response body
func AssertJSONResponse(t *testing.T, expected, actual string) {
	require.JSONEq(t, expected, actual)
}

// AssertHeaderContains checks if header contains expected value
func AssertHeaderContains(t *testing.T, headers http.Header, key, expected string) {
	actual := headers.Get(key)
	require.Contains(t, actual, expected,
		"Expected header %s to contain %s but got %s", key, expected, actual)
}

// AssertTimeWithin checks if a time is within expected range
func AssertTimeWithin(t *testing.T, expected, actual time.Time, delta time.Duration) {
	require.WithinDuration(t, expected, actual, delta)
}

// AssertNoError checks if error is nil
func AssertNoError(t *testing.T, err error) {
	require.NoError(t, err)
}

// AssertError checks if error matches expected
func AssertError(t *testing.T, expected, actual error) {
	require.Error(t, actual)
	require.Equal(t, expected.Error(), actual.Error())
}