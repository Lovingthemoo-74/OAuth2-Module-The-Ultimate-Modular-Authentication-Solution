// Package shared provides common patterns and utilities used across the OAuth2 module.
package shared

import (
	"context"
	"sync"
	"time"

	"github.com/company/oauth2-module/oauth2/errors"
	"go.uber.org/zap"
)

// RetryConfig defines retry behavior configuration
type RetryConfig struct {
	MaxAttempts     int
	InitialInterval time.Duration
	MaxInterval     time.Duration
	Multiplier      float64
	RandomFactor    float64
}

// DefaultRetryConfig provides sensible default retry settings
var DefaultRetryConfig = RetryConfig{
	MaxAttempts:     3,
	InitialInterval: 100 * time.Millisecond,
	MaxInterval:     10 * time.Second,
	Multiplier:      2.0,
	RandomFactor:    0.1,
}

// RetryableFunc represents a function that can be retried
type RetryableFunc func(context.Context) error

// WithRetry executes a function with retry logic
func WithRetry(ctx context.Context, fn RetryableFunc, cfg RetryConfig, logger *zap.Logger) error {
	var lastErr error
	interval := cfg.InitialInterval

	for attempt := 1; attempt <= cfg.MaxAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			if err := fn(ctx); err == nil {
				return nil
			} else {
				lastErr = err
				logger.Warn("Operation failed, retrying",
					zap.Int("attempt", attempt),
					zap.Duration("interval", interval),
					zap.Error(err))

				if attempt < cfg.MaxAttempts {
					time.Sleep(interval)
					interval = calculateNextInterval(interval, cfg)
				}
			}
		}
	}

	return errors.ErrOperationFailed.WithError(lastErr)
}

// calculateNextInterval calculates the next retry interval
func calculateNextInterval(current time.Duration, cfg RetryConfig) time.Duration {
	next := time.Duration(float64(current) * cfg.Multiplier)
	if next > cfg.MaxInterval {
		next = cfg.MaxInterval
	}
	return next
}

// BatchProcessor handles batch processing with configurable size and interval
type BatchProcessor struct {
	size     int
	interval time.Duration
	process  func([]interface{}) error
	items    []interface{}
	mu       sync.Mutex
	timer    *time.Timer
	logger   *zap.Logger
}

// NewBatchProcessor creates a new batch processor
func NewBatchProcessor(size int, interval time.Duration, process func([]interface{}) error, logger *zap.Logger) *BatchProcessor {
	bp := &BatchProcessor{
		size:     size,
		interval: interval,
		process:  process,
		items:    make([]interface{}, 0, size),
		logger:   logger,
	}
	bp.timer = time.NewTimer(interval)
	go bp.timeoutLoop()
	return bp
}

// Add adds an item to the batch
func (bp *BatchProcessor) Add(item interface{}) error {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	bp.items = append(bp.items, item)
	if len(bp.items) >= bp.size {
		return bp.flush()
	}
	return nil
}

// flush processes the current batch
func (bp *BatchProcessor) flush() error {
	if len(bp.items) == 0 {
		return nil
	}

	items := make([]interface{}, len(bp.items))
	copy(items, bp.items)
	bp.items = bp.items[:0]

	if err := bp.process(items); err != nil {
		bp.logger.Error("Batch processing failed",
			zap.Int("items", len(items)),
			zap.Error(err))
		return err
	}

	bp.timer.Reset(bp.interval)
	return nil
}

// timeoutLoop handles time-based batch processing
func (bp *BatchProcessor) timeoutLoop() {
	for range bp.timer.C {
		bp.mu.Lock()
		bp.flush()
		bp.mu.Unlock()
	}
}

// Close flushes remaining items and stops the processor
func (bp *BatchProcessor) Close() error {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	bp.timer.Stop()
	return bp.flush()
}

// RateLimiter implements a token bucket rate limiter
type RateLimiter struct {
	rate       float64
	bucketSize int
	tokens     float64
	lastRefill time.Time
	mu         sync.Mutex
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(rate float64, bucketSize int) *RateLimiter {
	return &RateLimiter{
		rate:       rate,
		bucketSize: bucketSize,
		tokens:     float64(bucketSize),
		lastRefill: time.Now(),
	}
}

// Allow checks if an action should be allowed
func (rl *RateLimiter) Allow() bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(rl.lastRefill).Seconds()
	rl.tokens = min(float64(rl.bucketSize), rl.tokens+elapsed*rl.rate)
	rl.lastRefill = now

	if rl.tokens >= 1 {
		rl.tokens--
		return true
	}
	return false
}

// min returns the minimum of two float64 values
func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// CircuitBreaker implements the circuit breaker pattern
type CircuitBreaker struct {
	failureThreshold int
	resetTimeout     time.Duration
	failures         int
	lastFailure      time.Time
	state           State
	mu              sync.RWMutex
	logger          *zap.Logger
}

// State represents circuit breaker states
type State int

const (
	StateClosed State = iota
	StateOpen
	StateHalfOpen
)

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(failureThreshold int, resetTimeout time.Duration, logger *zap.Logger) *CircuitBreaker {
	return &CircuitBreaker{
		failureThreshold: failureThreshold,
		resetTimeout:     resetTimeout,
		state:           StateClosed,
		logger:          logger,
	}
}

// Execute attempts to execute a function with circuit breaker protection
func (cb *CircuitBreaker) Execute(fn func() error) error {
	if !cb.shouldExecute() {
		return errors.ErrCircuitOpen
	}

	err := fn()
	cb.recordResult(err)
	return err
}

// shouldExecute checks if execution should be allowed
func (cb *CircuitBreaker) shouldExecute() bool {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	switch cb.state {
	case StateClosed:
		return true
	case StateOpen:
		if time.Since(cb.lastFailure) > cb.resetTimeout {
			cb.mu.RUnlock()
			cb.mu.Lock()
			cb.state = StateHalfOpen
			cb.mu.Unlock()
			cb.mu.RLock()
			return true
		}
		return false
	case StateHalfOpen:
		return true
	default:
		return false
	}
}

// recordResult records the result of an execution
func (cb *CircuitBreaker) recordResult(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.failures++
		cb.lastFailure = time.Now()

		if cb.failures >= cb.failureThreshold {
			cb.state = StateOpen
			cb.logger.Warn("Circuit breaker opened",
				zap.Int("failures", cb.failures),
				zap.Time("lastFailure", cb.lastFailure))
		}
	} else {
		cb.failures = 0
		cb.state = StateClosed
	}
}

// GetState returns the current circuit breaker state
func (cb *CircuitBreaker) GetState() State {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// Reset resets the circuit breaker to its initial state
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures = 0
	cb.state = StateClosed
	cb.logger.Info("Circuit breaker reset")
}