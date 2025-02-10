package testutils

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTestContext(t *testing.T) {
	ctx, cancel := TestContext(t)
	defer cancel()

	select {
	case <-ctx.Done():
		t.Error("Context should not be done")
	default:
		// Context is still valid
	}
}

func TestTestLogger(t *testing.T) {
	logger := TestLogger(t)
	assert.NotNil(t, logger)
}

func TestRandomString(t *testing.T) {
	// Test different lengths
	lengths := []int{0, 1, 10, 100}
	for _, length := range lengths {
		result := RandomString(length)
		assert.Len(t, result, length)
	}

	// Test uniqueness
	s1 := RandomString(10)
	s2 := RandomString(10)
	assert.NotEqual(t, s1, s2)
}

func TestMockHTTPResponse(t *testing.T) {
	resp := MockHTTPResponse(http.StatusOK, "test body")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body := make([]byte, 9)
	n, err := resp.Body.Read(body)
	assert.NoError(t, err)
	assert.Equal(t, "test body", string(body[:n]))
}

func TestNewTestServer(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	server := NewTestServer(t, handler)
	assert.NotNil(t, server)

	resp, err := http.Get(server.URL)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestAssertPanic(t *testing.T) {
	// Should not fail when function panics
	AssertPanic(t, func() {
		panic("test panic")
	})

	// Create a new testing.T that we expect to fail
	mockT := &testing.T{}
	AssertPanic(mockT, func() {
		// Function that doesn't panic
	})
	assert.True(t, mockT.Failed())
}

func TestEdgeCases(t *testing.T) {
	t.Run("Strings", func(t *testing.T) {
		assert.NotEmpty(t, EdgeCases.Strings)
		for _, s := range EdgeCases.Strings {
			assert.NotNil(t, s)
		}
	})

	t.Run("Numbers", func(t *testing.T) {
		assert.NotEmpty(t, EdgeCases.Numbers)
		assert.Contains(t, EdgeCases.Numbers, int64(0))
		assert.Contains(t, EdgeCases.Numbers, int64(-1))
	})

	t.Run("Times", func(t *testing.T) {
		assert.NotEmpty(t, EdgeCases.Times)
		assert.Contains(t, EdgeCases.Times, time.Time{})
	})
}

func TestCommonErrorCases(t *testing.T) {
	cases := CommonErrorCases()
	assert.NotEmpty(t, cases)

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			err := tc.Setup()
			assert.Error(t, err)
			assert.Equal(t, tc.ExpectedErr.Error(), err.Error())
		})
	}
}

func TestCommonSecurityTests(t *testing.T) {
	cases := CommonSecurityTests()
	assert.NotEmpty(t, cases)

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.Setup != nil {
				err := tc.Setup()
				assert.NoError(t, err)
			}

			// Convert input to string for validation
			result := tc.Input.(string)
			tc.Validate(t, result)
		})
	}
}

func TestRunPerformanceTest(t *testing.T) {
	tc := PerformanceTestCase{
		Name:       "Fast Operation",
		Iterations: 100,
		Operation: func() error {
			time.Sleep(1 * time.Millisecond)
			return nil
		},
		ExpectedMaxMS: 10,
		ExpectedAvgMS: 5,
	}

	RunPerformanceTest(t, tc)

	// Test with setup and cleanup
	setupCalled := false
	cleanupCalled := false

	tc = PerformanceTestCase{
		Name:       "With Setup/Cleanup",
		Iterations: 10,
		Setup: func() error {
			setupCalled = true
			return nil
		},
		Cleanup: func() {
			cleanupCalled = true
		},
		Operation: func() error {
			return nil
		},
		ExpectedMaxMS: 10,
		ExpectedAvgMS: 5,
	}

	RunPerformanceTest(t, tc)
	assert.True(t, setupCalled)
	assert.True(t, cleanupCalled)
}

func TestMockBody(t *testing.T) {
	content := "test content"
	body := NewMockBody(content)

	// Test reading in chunks
	chunk := make([]byte, 4)
	n, err := body.Read(chunk)
	assert.NoError(t, err)
	assert.Equal(t, 4, n)
	assert.Equal(t, "test", string(chunk))

	// Test reading remaining content
	remaining := make([]byte, len(content))
	n, err = body.Read(remaining)
	assert.NoError(t, err)
	assert.Equal(t, len(content)-4, n)
	assert.Equal(t, " content", string(remaining[:n]))

	// Test reading past end
	n, err = body.Read(chunk)
	assert.NoError(t, err)
	assert.Equal(t, 0, n)

	// Test close
	err = body.Close()
	assert.NoError(t, err)
}

func TestAssertions(t *testing.T) {
	t.Run("AssertHTTPStatus", func(t *testing.T) {
		AssertHTTPStatus(t, http.StatusOK, http.StatusOK)
		mockT := &testing.T{}
		AssertHTTPStatus(mockT, http.StatusOK, http.StatusBadRequest)
		assert.True(t, mockT.Failed())
	})

	t.Run("AssertJSONResponse", func(t *testing.T) {
		expected := `{"key":"value"}`
		actual := `{"key":"value"}`
		AssertJSONResponse(t, expected, actual)

		mockT := &testing.T{}
		AssertJSONResponse(mockT, expected, `{"key":"different"}`)
		assert.True(t, mockT.Failed())
	})

	t.Run("AssertHeaderContains", func(t *testing.T) {
		headers := http.Header{}
		headers.Set("Content-Type", "application/json")
		AssertHeaderContains(t, headers, "Content-Type", "json")

		mockT := &testing.T{}
		AssertHeaderContains(mockT, headers, "Content-Type", "xml")
		assert.True(t, mockT.Failed())
	})

	t.Run("AssertTimeWithin", func(t *testing.T) {
		now := time.Now()
		AssertTimeWithin(t, now, now.Add(time.Second), 2*time.Second)

		mockT := &testing.T{}
		AssertTimeWithin(mockT, now, now.Add(3*time.Second), time.Second)
		assert.True(t, mockT.Failed())
	})

	t.Run("AssertError", func(t *testing.T) {
		expected := errors.New("test error")
		actual := errors.New("test error")
		AssertError(t, expected, actual)

		mockT := &testing.T{}
		AssertError(mockT, expected, errors.New("different error"))
		assert.True(t, mockT.Failed())
	})
}

func TestIntegrationExample(t *testing.T) {
	// Example of using multiple test utilities together
	ctx, cancel := TestContext(t)
	defer cancel()

	logger := TestLogger(t)

	// Create test server
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})
	server := NewTestServer(t, handler)

	// Make request
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL, nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	// Assert response
	AssertHTTPStatus(t, http.StatusOK, resp.StatusCode)
	AssertHeaderContains(t, resp.Header, "Content-Type", "application/json")

	// Log result
	logger.Info("Test completed successfully")
}