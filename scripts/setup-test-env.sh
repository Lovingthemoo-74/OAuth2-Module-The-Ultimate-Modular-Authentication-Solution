#!/bin/bash

# Exit on any error
set -e

echo "Setting up OAuth2 Module test environment..."

# Install Go dependencies
echo "Installing Go dependencies..."
go mod download
go mod verify

# Install k6 for load testing
echo "Installing k6..."
if ! command -v k6 &> /dev/null; then
    if [[ "$OSTYPE" == "linux-gnu"* ]]; then
        sudo apt-key adv --keyserver hkp://keyserver.ubuntu.com:80 --recv-keys C5AD17C747E3415A3642D57D77C6C491D6AC1D69
        echo "deb https://dl.k6.io/deb stable main" | sudo tee /etc/apt/sources.list.d/k6.list
        sudo apt-get update
        sudo apt-get install k6
    elif [[ "$OSTYPE" == "darwin"* ]]; then
        brew install k6
    else
        echo "Please install k6 manually from https://k6.io/docs/getting-started/installation"
        exit 1
    fi
fi

# Install gosec for security scanning
echo "Installing gosec..."
go install github.com/securego/gosec/v2/cmd/gosec@latest

# Install golangci-lint
echo "Installing golangci-lint..."
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Install Redis for tests
echo "Installing Redis..."
if ! command -v redis-server &> /dev/null; then
    if [[ "$OSTYPE" == "linux-gnu"* ]]; then
        sudo apt-get install redis-server
        sudo systemctl start redis-server
    elif [[ "$OSTYPE" == "darwin"* ]]; then
        brew install redis
        brew services start redis
    else
        echo "Please install Redis manually"
        exit 1
    fi
fi

# Create test configuration
echo "Creating test configuration..."
cat > config.test.yaml << EOL
server:
  port: 8080
  host: localhost

redis:
  host: localhost
  port: 6379
  db: 1

security:
  key_size: 2048
  token_ttl: 3600
  refresh_ttl: 86400

logging:
  level: debug
  format: json
EOL

# Generate test keys
echo "Generating test keys..."
mkdir -p test/keys
openssl genpkey -algorithm RSA -out test/keys/private.pem -pkeyopt rsa_keygen_bits:2048
openssl rsa -pubout -in test/keys/private.pem -out test/keys/public.pem

# Set up test database
echo "Setting up test database..."
redis-cli -n 1 FLUSHDB

# Verify installation
echo "Verifying installation..."
go version
k6 version
gosec --version
golangci-lint --version
redis-cli ping

echo "Test environment setup complete!"