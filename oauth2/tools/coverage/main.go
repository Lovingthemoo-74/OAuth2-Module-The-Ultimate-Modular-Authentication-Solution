// Package main provides a test coverage analysis tool for the OAuth2 module.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/ioutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Coverage struct {
	Package    string  `json:"package"`
	File       string  `json:"file"`
	Coverage   float64 `json:"coverage"`
	Lines      int     `json:"lines"`
	Tested     int     `json:"tested"`
	Complexity int     `json:"complexity"`
	Priority   string  `json:"priority"`
}

type Config struct {
	MinCoverage float64            `json:"min_coverage"`
	Priorities  map[string]float64 `json:"priorities"`
	Exclude     []string          `json:"exclude"`
}

var (
	configFile = flag.String("config", "coverage.json", "coverage configuration file")
	outputFile = flag.String("output", "coverage_report.json", "output report file")
	srcDir     = flag.String("src", ".", "source directory to analyze")
)

func main() {
	flag.Parse()

	// Load configuration
	config, err := loadConfig(*configFile)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	// Analyze coverage
	coverage, err := analyzeCoverage(*srcDir, config)
	if err != nil {
		fmt.Printf("Error analyzing coverage: %v\n", err)
		os.Exit(1)
	}

	// Sort by priority and coverage
	sort.Slice(coverage, func(i, j int) bool {
		if coverage[i].Priority != coverage[j].Priority {
			return coverage[i].Priority > coverage[j].Priority
		}
		return coverage[i].Coverage < coverage[j].Coverage
	})

	// Generate report
	report := generateReport(coverage, config)

	// Write report
	if err := writeReport(report, *outputFile); err != nil {
		fmt.Printf("Error writing report: %v\n", err)
		os.Exit(1)
	}

	// Print summary
	printSummary(coverage, config)
}

func loadConfig(file string) (*Config, error) {
	data, err := ioutil.ReadFile(file)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	// Set defaults if not specified
	if config.MinCoverage == 0 {
		config.MinCoverage = 80.0
	}
	if config.Priorities == nil {
		config.Priorities = map[string]float64{
			"security": 95.0,
			"core":     90.0,
			"api":      85.0,
			"util":     80.0,
		}
	}

	return &config, nil
}

func analyzeCoverage(dir string, config *Config) ([]Coverage, error) {
	var coverage []Coverage

	// Walk through source files
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip excluded paths
		for _, exclude := range config.Exclude {
			if strings.Contains(path, exclude) {
				return nil
			}
		}

		// Only process Go files
		if !info.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			cov, err := analyzeFile(path, config)
			if err != nil {
				return err
			}
			coverage = append(coverage, cov)
		}

		return nil
	})

	return coverage, err
}

func analyzeFile(file string, config *Config) (Coverage, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if err != nil {
		return Coverage{}, err
	}

	// Calculate complexity and determine priority
	complexity := calculateComplexity(node)
	priority := determinePriority(file, complexity, config)

	// Parse coverage data from test file
	testFile := strings.TrimSuffix(file, ".go") + "_test.go"
	tested := countTestedFunctions(testFile)
	total := countTotalFunctions(node)

	coverage := 0.0
	if total > 0 {
		coverage = float64(tested) / float64(total) * 100
	}

	return Coverage{
		Package:    node.Name.Name,
		File:       file,
		Coverage:   coverage,
		Lines:      countLines(node),
		Tested:     tested,
		Complexity: complexity,
		Priority:   priority,
	}, nil
}

func calculateComplexity(node *ast.File) int {
	complexity := 0
	ast.Inspect(node, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.SelectStmt:
			complexity++
		}
		return true
	})
	return complexity
}

func determinePriority(file string, complexity int, config *Config) string {
	// Determine priority based on path and complexity
	switch {
	case strings.Contains(file, "security"):
		return "security"
	case strings.Contains(file, "core"):
		return "core"
	case strings.Contains(file, "api"):
		return "api"
	default:
		return "util"
	}
}

func countTestedFunctions(file string) int {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if err != nil {
		return 0
	}

	count := 0
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			if strings.HasPrefix(fn.Name.Name, "Test") {
				count++
			}
		}
		return true
	})
	return count
}

func countTotalFunctions(node *ast.File) int {
	count := 0
	ast.Inspect(node, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncDecl); ok {
			count++
		}
		return true
	})
	return count
}

func countLines(node *ast.File) int {
	fset := token.NewFileSet()
	return fset.Position(node.End()).Line
}

func generateReport(coverage []Coverage, config *Config) map[string]interface{} {
	report := map[string]interface{}{
		"summary": map[string]interface{}{
			"total_files":     len(coverage),
			"avg_coverage":    calculateAverageCoverage(coverage),
			"min_coverage":    config.MinCoverage,
			"priority_stats": calculatePriorityStats(coverage),
		},
		"files": coverage,
	}

	return report
}

func calculateAverageCoverage(coverage []Coverage) float64 {
	if len(coverage) == 0 {
		return 0
	}

	total := 0.0
	for _, c := range coverage {
		total += c.Coverage
	}
	return total / float64(len(coverage))
}

func calculatePriorityStats(coverage []Coverage) map[string]interface{} {
	stats := make(map[string]interface{})
	priorities := make(map[string]struct{})

	// Get unique priorities
	for _, c := range coverage {
		priorities[c.Priority] = struct{}{}
	}

	// Calculate stats for each priority
	for priority := range priorities {
		var priorityCoverage []Coverage
		for _, c := range coverage {
			if c.Priority == priority {
				priorityCoverage = append(priorityCoverage, c)
			}
		}

		stats[priority] = map[string]interface{}{
			"files":        len(priorityCoverage),
			"avg_coverage": calculateAverageCoverage(priorityCoverage),
		}
	}

	return stats
}

func writeReport(report map[string]interface{}, file string) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(file, data, 0644)
}

func printSummary(coverage []Coverage, config *Config) {
	fmt.Printf("\nCoverage Analysis Summary:\n")
	fmt.Printf("-------------------------\n")
	fmt.Printf("Total files analyzed: %d\n", len(coverage))
	fmt.Printf("Average coverage: %.2f%%\n", calculateAverageCoverage(coverage))
	fmt.Printf("Minimum required coverage: %.2f%%\n\n", config.MinCoverage)

	fmt.Printf("Files needing attention:\n")
	for _, c := range coverage {
		if c.Coverage < config.Priorities[c.Priority] {
			fmt.Printf("- %s (%.2f%% coverage, %s priority)\n", c.File, c.Coverage, c.Priority)
		}
	}
}