#!/bin/bash

# Exit on any error
set -e

echo "Starting OAuth2 Module Test Suite..."

# Setup test environment
echo "Setting up test environment..."
./scripts/setup-test-env.sh

# Function to print section header
print_header() {
    echo ""
    echo "================================================"
    echo "$1"
    echo "================================================"
    echo ""
}

# Function to run tests with timeout
run_with_timeout() {
    timeout "${1}" "${@:2}" || {
        local status=$?
        if [ $status -eq 124 ]; then
            echo "Test timed out after ${1}"
            return 1
        fi
        return $status
    }
}

# Create test results directory
RESULTS_DIR="test-results"
mkdir -p "$RESULTS_DIR"

# 1. Unit Tests
print_header "Running Unit Tests"
go test -v -cover ./oauth2/... -coverprofile="$RESULTS_DIR/coverage.out" 2>&1 | tee "$RESULTS_DIR/unit-tests.log"
go tool cover -html="$RESULTS_DIR/coverage.out" -o "$RESULTS_DIR/coverage.html"

# 2. Integration Tests
print_header "Running Integration Tests"
go test -v -tags=integration ./oauth2/tests/integration/... 2>&1 | tee "$RESULTS_DIR/integration-tests.log"

# 3. Security Tests
print_header "Running Security Tests"
go test -v -tags=security ./oauth2/tests/security/... 2>&1 | tee "$RESULTS_DIR/security-tests.log"

# Run security scanning
print_header "Running Security Scans"
gosec -quiet ./... 2>&1 | tee "$RESULTS_DIR/security-scan.log"

# 4. Performance Tests
print_header "Running Performance Tests"
go test -v -bench=. ./oauth2/tests/benchmarks/... -benchmem 2>&1 | tee "$RESULTS_DIR/performance-tests.log"

# 5. Load Tests
print_header "Running Load Tests"
# Start the server in test mode
go run cmd/main.go --test &
SERVER_PID=$!

# Wait for server to start
sleep 5

# Run k6 tests
k6 run oauth2/tests/load/k6_load_test.js --out json="$RESULTS_DIR/k6-results.json" 2>&1 | tee "$RESULTS_DIR/load-tests.log"

# Stop the server
kill $SERVER_PID

# 6. Edge Case Tests
print_header "Running Edge Case Tests"
go test -v ./oauth2/tests/edge/... 2>&1 | tee "$RESULTS_DIR/edge-tests.log"

# 7. Fuzzing Tests
print_header "Running Fuzzing Tests"
go test -v -fuzz=. -fuzztime=1m ./oauth2/tests/fuzz/... 2>&1 | tee "$RESULTS_DIR/fuzz-tests.log"

# 8. Static Analysis
print_header "Running Static Analysis"
golangci-lint run --out-format=json > "$RESULTS_DIR/lint-results.json"

# Generate test report
print_header "Generating Test Report"
cat << EOF > "$RESULTS_DIR/test-report.md"
# OAuth2 Module Test Report

## Test Summary
- Date: $(date)
- Go Version: $(go version)
- OS: $(uname -a)

## Coverage Summary
$(go tool cover -func="$RESULTS_DIR/coverage.out")

## Test Results
$(for f in "$RESULTS_DIR"/*.log; do
    echo "### $(basename "$f" .log)"
    echo "\`\`\`"
    cat "$f"
    echo "\`\`\`"
    echo
done)

## Security Scan Results
\`\`\`
$(cat "$RESULTS_DIR/security-scan.log")
\`\`\`

## Load Test Results
\`\`\`
$(cat "$RESULTS_DIR/k6-results.json")
\`\`\`

## Static Analysis Results
\`\`\`
$(cat "$RESULTS_DIR/lint-results.json")
\`\`\`
EOF

print_header "Test Suite Completed"
echo "Test results and reports are available in the $RESULTS_DIR directory"
echo "Open $RESULTS_DIR/test-report.md for the complete test report"

# Check for any test failures
if grep -q "FAIL" "$RESULTS_DIR"/*.log; then
    echo "❌ Some tests failed. Please check the test report for details."
    exit 1
else
    echo "✅ All tests passed successfully!"
fi