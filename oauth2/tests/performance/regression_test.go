package performance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/company/oauth2-module/oauth2/tests/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Benchmark represents a performance benchmark result
type Benchmark struct {
	Name           string    `json:"name"`
	Version        string    `json:"version"`
	Timestamp      time.Time `json:"timestamp"`
	Operations     int       `json:"operations"`
	Duration       float64   `json:"duration_ms"`
	AllocatedBytes int64     `json:"allocated_bytes"`
	AllocObjects   int64     `json:"alloc_objects"`
	CPU           float64    `json:"cpu_percent"`
	Memory        float64    `json:"memory_mb"`
}

// BenchmarkHistory stores historical benchmark data
type BenchmarkHistory struct {
	Benchmarks []Benchmark `json:"benchmarks"`
}

// RegressionConfig defines thresholds for regression detection
type RegressionConfig struct {
	MaxDurationIncrease  float64 `json:"max_duration_increase"`
	MaxMemoryIncrease    float64 `json:"max_memory_increase"`
	MaxAllocationIncrease float64 `json:"max_allocation_increase"`
	MinOperations        int     `json:"min_operations"`
	Iterations           int     `json:"iterations"`
	WarmupIterations     int     `json:"warmup_iterations"`
}

var defaultConfig = RegressionConfig{
	MaxDurationIncrease:   10.0, // 10% increase in duration
	MaxMemoryIncrease:     15.0, // 15% increase in memory
	MaxAllocationIncrease: 20.0, // 20% increase in allocations
	MinOperations:         1000,
	Iterations:           5,
	WarmupIterations:     2,
}

// Performance test cases
func TestTokenGenerationPerformance(t *testing.T) {
	config := loadConfig(t)
	history := loadHistory(t)

	benchmark := runBenchmark(t, "TokenGeneration", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			token := testutils.RandomString(32)
			require.Len(t, token, 32)
		}
	})

	assertNoRegression(t, benchmark, history.Benchmarks, config)
	saveResult(t, benchmark, history)
}

func TestTokenValidationPerformance(t *testing.T) {
	config := loadConfig(t)
	history := loadHistory(t)

	tokens := make([]string, 1000)
	for i := range tokens {
		tokens[i] = testutils.RandomString(32)
	}

	benchmark := runBenchmark(t, "TokenValidation", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			token := tokens[i%len(tokens)]
			err := validateToken(token)
			require.NoError(t, err)
		}
	})

	assertNoRegression(t, benchmark, history.Benchmarks, config)
	saveResult(t, benchmark, history)
}

func TestConcurrentRequestsPerformance(t *testing.T) {
	config := loadConfig(t)
	history := loadHistory(t)

	benchmark := runBenchmark(t, "ConcurrentRequests", func(b *testing.B) {
		ctx := context.Background()
		tc := testutils.PerformanceTestCase{
			Name:           "Concurrent Token Operations",
			Iterations:     b.N,
			Concurrent:     100,
			ExpectedMaxMS:  100,
			ExpectedAvgMS:  50,
			Operation: func() error {
				token := testutils.RandomString(32)
				return validateToken(token)
			},
		}
		testutils.RunPerformanceTest(t, tc)
	})

	assertNoRegression(t, benchmark, history.Benchmarks, config)
	saveResult(t, benchmark, history)
}

func TestDatabaseOperationsPerformance(t *testing.T) {
	config := loadConfig(t)
	history := loadHistory(t)

	benchmark := runBenchmark(t, "DatabaseOperations", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			// Simulate database operations
			time.Sleep(time.Millisecond)
		}
	})

	assertNoRegression(t, benchmark, history.Benchmarks, config)
	saveResult(t, benchmark, history)
}

// Helper functions

func runBenchmark(t *testing.T, name string, fn func(b *testing.B)) Benchmark {
	var result Benchmark
	result.Name = name
	result.Version = getVersion()
	result.Timestamp = time.Now()

	// Run benchmark
	b := testing.B{
		N: defaultConfig.MinOperations,
	}
	
	// Warmup
	for i := 0; i < defaultConfig.WarmupIterations; i++ {
		fn(&b)
	}

	// Actual benchmark
	start := time.Now()
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	startAlloc := memStats.TotalAlloc

	for i := 0; i < defaultConfig.Iterations; i++ {
		fn(&b)
	}

	runtime.ReadMemStats(&memStats)
	result.Duration = float64(time.Since(start).Milliseconds()) / float64(defaultConfig.Iterations)
	result.AllocatedBytes = int64(memStats.TotalAlloc-startAlloc) / int64(defaultConfig.Iterations)
	result.AllocObjects = int64(memStats.Mallocs-memStats.Frees) / int64(defaultConfig.Iterations)
	result.Operations = b.N

	// Get CPU and memory usage
	var rusage syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &rusage)
	result.CPU = float64(rusage.Utime.Sec+rusage.Stime.Sec) * 100 / float64(defaultConfig.Iterations)
	result.Memory = float64(rusage.Maxrss) / 1024 // Convert to MB

	return result
}

func assertNoRegression(t *testing.T, current Benchmark, history []Benchmark, config RegressionConfig) {
	if len(history) == 0 {
		return // No history to compare against
	}

	// Get the most recent benchmark for comparison
	var previous Benchmark
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Name == current.Name {
			previous = history[i]
			break
		}
	}

	if previous.Name == "" {
		return // No previous benchmark found
	}

	// Check for regressions
	durationIncrease := (current.Duration - previous.Duration) / previous.Duration * 100
	memoryIncrease := (current.Memory - previous.Memory) / previous.Memory * 100
	allocIncrease := float64(current.AllocatedBytes-previous.AllocatedBytes) / float64(previous.AllocatedBytes) * 100

	if durationIncrease > config.MaxDurationIncrease {
		t.Errorf("Performance regression detected in %s: Duration increased by %.2f%% (max allowed: %.2f%%)",
			current.Name, durationIncrease, config.MaxDurationIncrease)
	}

	if memoryIncrease > config.MaxMemoryIncrease {
		t.Errorf("Performance regression detected in %s: Memory usage increased by %.2f%% (max allowed: %.2f%%)",
			current.Name, memoryIncrease, config.MaxMemoryIncrease)
	}

	if allocIncrease > config.MaxAllocationIncrease {
		t.Errorf("Performance regression detected in %s: Allocations increased by %.2f%% (max allowed: %.2f%%)",
			current.Name, allocIncrease, config.MaxAllocationIncrease)
	}
}

func loadConfig(t *testing.T) RegressionConfig {
	data, err := os.ReadFile("regression_config.json")
	if err != nil {
		return defaultConfig
	}

	var config RegressionConfig
	err = json.Unmarshal(data, &config)
	if err != nil {
		t.Logf("Error loading config: %v, using defaults", err)
		return defaultConfig
	}

	return config
}

func loadHistory(t *testing.T) BenchmarkHistory {
	data, err := os.ReadFile("benchmark_history.json")
	if err != nil {
		return BenchmarkHistory{
			Benchmarks: make([]Benchmark, 0),
		}
	}

	var history BenchmarkHistory
	err = json.Unmarshal(data, &history)
	if err != nil {
		t.Logf("Error loading history: %v", err)
		return BenchmarkHistory{
			Benchmarks: make([]Benchmark, 0),
		}
	}

	return history
}

func saveResult(t *testing.T, benchmark Benchmark, history BenchmarkHistory) {
	history.Benchmarks = append(history.Benchmarks, benchmark)

	// Keep only last 100 results per benchmark
	filtered := make([]Benchmark, 0)
	counts := make(map[string]int)
	for i := len(history.Benchmarks) - 1; i >= 0; i-- {
		b := history.Benchmarks[i]
		if counts[b.Name] < 100 {
			filtered = append(filtered, b)
			counts[b.Name]++
		}
	}

	// Reverse to maintain chronological order
	for i := 0; i < len(filtered)/2; i++ {
		j := len(filtered) - 1 - i
		filtered[i], filtered[j] = filtered[j], filtered[i]
	}

	history.Benchmarks = filtered

	data, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		t.Logf("Error marshaling history: %v", err)
		return
	}

	err = os.WriteFile("benchmark_history.json", data, 0644)
	if err != nil {
		t.Logf("Error saving history: %v", err)
	}
}

func getVersion() string {
	// Try to get version from git
	if version, err := exec.Command("git", "describe", "--tags").Output(); err == nil {
		return string(version)
	}

	// Fallback to reading version file
	if version, err := os.ReadFile("VERSION"); err == nil {
		return string(version)
	}

	return "unknown"
}

// Helper function to validate token (placeholder)
func validateToken(token string) error {
	if len(token) != 32 {
		return fmt.Errorf("invalid token length")
	}
	return nil
}