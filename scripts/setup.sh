#!/bin/bash

# OAuth2 Module Development Environment Setup Script

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

echo -e "${GREEN}Setting up OAuth2 Module development environment...${NC}"

# Check system requirements
echo -e "\n${YELLOW}Checking system requirements...${NC}"

# Check Go installation
if ! command -v go &> /dev/null; then
    echo -e "${RED}Go is not installed. Please install Go 1.19 or later.${NC}"
    exit 1
fi

GO_VERSION=$(go version | awk '{print $3}')
echo -e "✓ Go version: ${GREEN}${GO_VERSION}${NC}"

# Check Docker installation
if ! command -v docker &> /dev/null; then
    echo -e "${RED}Docker is not installed. Please install Docker.${NC}"
    exit 1
fi

DOCKER_VERSION=$(docker --version | awk '{print $3}')
echo -e "✓ Docker version: ${GREEN}${DOCKER_VERSION}${NC}"

# Check Docker Compose installation
if ! command -v docker-compose &> /dev/null; then
    echo -e "${RED}Docker Compose is not installed. Please install Docker Compose.${NC}"
    exit 1
fi

COMPOSE_VERSION=$(docker-compose --version | awk '{print $3}')
echo -e "✓ Docker Compose version: ${GREEN}${COMPOSE_VERSION}${NC}"

# Check Redis installation
if ! command -v redis-cli &> /dev/null; then
    echo -e "${YELLOW}Redis CLI not found. Will use Docker container.${NC}"
fi

# Create development directories
echo -e "\n${YELLOW}Creating development directories...${NC}"
mkdir -p .dev/redis
mkdir -p .dev/certs
mkdir -p .dev/logs
echo -e "✓ Development directories created"

# Generate development certificates
echo -e "\n${YELLOW}Generating development certificates...${NC}"
openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
    -keyout .dev/certs/dev.key -out .dev/certs/dev.crt \
    -subj "/C=US/ST=State/L=City/O=Dev/CN=localhost"
echo -e "✓ Development certificates generated"

# Set up environment
echo -e "\n${YELLOW}Setting up environment...${NC}"
if [ ! -f .env ]; then
    cp .env.example .env
    echo -e "✓ Created .env from template"
else
    echo -e "✓ .env file already exists"
fi

# Install development tools
echo -e "\n${YELLOW}Installing development tools...${NC}"
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
go install github.com/golang/mock/mockgen@latest
go install github.com/swaggo/swag/cmd/swag@latest
echo -e "✓ Development tools installed"

# Install dependencies
echo -e "\n${YELLOW}Installing dependencies...${NC}"
go mod download
go mod verify
echo -e "✓ Dependencies installed"

# Start development services
echo -e "\n${YELLOW}Starting development services...${NC}"
docker-compose -f docker-compose.dev.yml up -d
echo -e "✓ Development services started"

# Run initial tests
echo -e "\n${YELLOW}Running tests...${NC}"
go test ./... -v
echo -e "✓ Tests completed"

# Generate documentation
echo -e "\n${YELLOW}Generating documentation...${NC}"
swag init -g cmd/main.go
echo -e "✓ API documentation generated"

# Set up git hooks
echo -e "\n${YELLOW}Setting up git hooks...${NC}"
cp scripts/hooks/* .git/hooks/
chmod +x .git/hooks/*
echo -e "✓ Git hooks installed"

# Final setup steps
echo -e "\n${YELLOW}Performing final setup steps...${NC}"

# Create development database
echo "CREATE DATABASE oauth2_dev;" | docker exec -i oauth2-db psql -U postgres
echo -e "✓ Development database created"

# Run migrations
go run cmd/migrate/main.go up
echo -e "✓ Database migrations completed"

echo -e "\n${GREEN}Development environment setup complete!${NC}"
echo -e "\nNext steps:"
echo -e "1. Review the .env file and update any necessary values"
echo -e "2. Start the development server: go run cmd/main.go"
echo -e "3. Visit http://localhost:8080/swagger/index.html for API documentation"
echo -e "4. Run tests with: go test ./..."
echo -e "\nHappy coding! 🚀"