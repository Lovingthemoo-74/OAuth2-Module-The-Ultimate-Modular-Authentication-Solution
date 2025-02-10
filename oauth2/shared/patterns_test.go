package shared

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func TestRetry(t *testing.T) {
	logger := zaptest.NewLogger(t)
	ctx := context.Background()

	t.Run("Successful Operation", func(t *testing.T) {
		attempts := 0
		err := WithRetry(ctx, func(ctx context.Context) error {
			attempts++
			return nil
		}, DefaultRetryConfig, logger)

		assert.NoError(t, err)
		assert.Equal(t, 1, attempts)
	})

	t.Run("Retry Until Success", func(t *testing.T) {
		attempts := 0
		err := WithRetry(ctx, func(ctx context.Context) error {
			attempts++
			if attempts < 3 {
				return errors.New("temporary error")
			}
			return nil
		}, DefaultRetryConfig, logger)

		assert.NoError(t, err)
		assert.Equal(t, 3, attempts)
	})

	t.Run("Max Retries Exceeded", func(t *testing.T) {
		attempts := 0
		err := WithRetry(ctx, func(ctx context.Context) error {
			attempts++
			return errors.New("persistent error")
		}, DefaultRetryConfig, logger)

		assert.Error(t, err)
		assert.Equal(t, DefaultRetryConfig.MaxAttempts, attempts)
	})

	t.Run("Context Cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		attempts := 0

		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()

		err := WithRetry(ctx, func(ctx context.Context) error {
			attempts++
			time.Sleep(100 * time.Millisecond)
			return errors.New("error")
		}, DefaultRetryConfig, logger)

		assert.Error(t, err)
		assert.True(t, errors.Is(err, context.Canceled))
	})
}

func TestBatchProcessor(t *testing.T) {
	logger := zaptest.NewLogger(t)

	t.Run("Process Full Batch", func(t *testing.T) {
		processed := make([]interface{}, 0)
		bp := NewBatchProcessor(3, time.Second, func(items []interface{}) error {
			processed = append(processed, items...)
			return nil
		}, logger)
		defer bp.Close()

		for i := 0; i < 3; i++ {
			err := bp.Add(i)
			require.NoError(t, err)
		}

		time.Sleep(100 * time.Millisecond) // Allow processing
		assert.Len(t, processed, 3)
	})

	t.Run("Process On Interval", func(t *testing.T) {
		processed := make([]interface{}, 0)
		bp := NewBatchProcessor(5, 100*time.Millisecond, func(items []interface{}) error {
			processed = append(processed, items...)
			return nil
		}, logger)
		defer bp.Close()

		bp.Add(1)
		bp.Add(2)
		time.Sleep(200 * time.Millisecond) // Wait for interval

		assert.Len(t, processed, 2)
	})

	t.Run("Process Error", func(t *testing.T) {
		bp := NewBatchProcessor(2, time.Second, func(items []interface{}) error {
			return errors.New("processing error")
		}, logger)
		defer bp.Close()

		err := bp.Add(1)
		assert.NoError(t, err)
		err = bp.Add(2)
		assert.Error(t, err)
	})
}

func TestRateLimiter(t *testing.T) {
	t.Run("Allow Within Rate", func(t *testing.T) {
		rl := NewRateLimiter(10, 1)
		assert.True(t, rl.Allow())
	})

	t.Run("Deny Above Rate", func(t *testing.T) {
		rl := NewRateLimiter(10, 1)
		rl.Allow() // Use token
		assert.False(t, rl.Allow())
	})

	t.Run("Token Replenishment", func(t *testing.T) {
		rl := NewRateLimiter(10, 1)
		rl.Allow() // Use token
		time.Sleep(200 * time.Millisecond)
		assert.True(t, rl.Allow()) // Token should be replenished
	})
}

func TestCircuitBreaker(t *testing.T) {
	logger := zaptest.NewLogger(t)

	t.Run("Success Case", func(t *testing.T) {
		cb := NewCircuitBreaker(3, time.Second, logger)
		err := cb.Execute(func() error {
			return nil
		})
		assert.NoError(t, err)
		assert.Equal(t, StateClosed, cb.GetState())
	})

	t.Run("Open After Failures", func(t *testing.T) {
		cb := NewCircuitBreaker(2, time.Second, logger)
		
		// First failure
		err := cb.Execute(func() error {
			return errors.New("error")
		})
		assert.Error(t, err)
		assert.Equal(t, StateClosed, cb.GetState())

		// Second failure
		err = cb.Execute(func() error {
			return errors.New("error")
		})
		assert.Error(t, err)
		assert.Equal(t, StateOpen, cb.GetState())

		// Circuit is open
		err = cb.Execute(func() error {
			return nil
		})
		assert.Error(t, err)
		assert.Equal(t, StateOpen, cb.GetState())
	})

	t.Run("Half Open After Timeout", func(t *testing.T) {
		cb := NewCircuitBreaker(2, 100*time.Millisecond, logger)
		
		// Open the circuit
		for i := 0; i < 2; i++ {
			cb.Execute(func() error {
				return errors.New("error")
			})
		}
		assert.Equal(t, StateOpen, cb.GetState())

		// Wait for timeout
		time.Sleep(200 * time.Millisecond)

		// Should be half open and allow one request
		err := cb.Execute(func() error {
			return nil
		})
		assert.NoError(t, err)
		assert.Equal(t, StateClosed, cb.GetState())
	})

	t.Run("Reset", func(t *testing.T) {
		cb := NewCircuitBreaker(2, time.Second, logger)
		
		// Open the circuit
		for i := 0; i < 2; i++ {
			cb.Execute(func() error {
				return errors.New("error")
			})
		}
		assert.Equal(t, StateOpen, cb.GetState())

		// Reset
		cb.Reset()
		assert.Equal(t, StateClosed, cb.GetState())

		// Should allow new requests
		err := cb.Execute(func() error {
			return nil
		})
		assert.NoError(t, err)
	})
}