# OAuth2 Module Development Environment Setup Script for Windows

# Enable error handling
$ErrorActionPreference = "Stop"

# Output formatting
function Write-ColorOutput($ForegroundColor) {
    $fc = $host.UI.RawUI.ForegroundColor
    $host.UI.RawUI.ForegroundColor = $ForegroundColor
    if ($args) {
        Write-Output $args
    }
    $host.UI.RawUI.ForegroundColor = $fc
}

Write-ColorOutput Green "Setting up OAuth2 Module development environment..."

# Check system requirements
Write-ColorOutput Yellow "`nChecking system requirements..."

# Check Go installation
try {
    $goVersion = (go version) | Out-String
    Write-ColorOutput Green "✓ Go version: $goVersion"
}
catch {
    Write-ColorOutput Red "Go is not installed. Please install Go 1.19 or later."
    exit 1
}

# Check Docker installation
try {
    $dockerVersion = (docker --version) | Out-String
    Write-ColorOutput Green "✓ Docker version: $dockerVersion"
}
catch {
    Write-ColorOutput Red "Docker is not installed. Please install Docker Desktop for Windows."
    exit 1
}

# Check Docker Compose installation
try {
    $composeVersion = (docker-compose --version) | Out-String
    Write-ColorOutput Green "✓ Docker Compose version: $composeVersion"
}
catch {
    Write-ColorOutput Red "Docker Compose is not installed. Please install Docker Desktop for Windows."
    exit 1
}

# Create development directories
Write-ColorOutput Yellow "`nCreating development directories..."
New-Item -ItemType Directory -Force -Path .dev\redis | Out-Null
New-Item -ItemType Directory -Force -Path .dev\certs | Out-Null
New-Item -ItemType Directory -Force -Path .dev\logs | Out-Null
Write-ColorOutput Green "✓ Development directories created"

# Generate development certificates
Write-ColorOutput Yellow "`nGenerating development certificates..."
$cert = New-SelfSignedCertificate -DnsName "localhost" -CertStoreLocation "Cert:\LocalMachine\My"
$certPath = "Cert:\LocalMachine\My\$($cert.Thumbprint)"
$pfxPassword = ConvertTo-SecureString -String "development" -Force -AsPlainText
Export-PfxCertificate -Cert $certPath -FilePath ".dev\certs\dev.pfx" -Password $pfxPassword | Out-Null
Export-Certificate -Cert $certPath -FilePath ".dev\certs\dev.crt" | Out-Null
Write-ColorOutput Green "✓ Development certificates generated"

# Set up environment
Write-ColorOutput Yellow "`nSetting up environment..."
if (-not (Test-Path .env)) {
    Copy-Item .env.example .env
    Write-ColorOutput Green "✓ Created .env from template"
}
else {
    Write-ColorOutput Green "✓ .env file already exists"
}

# Install development tools
Write-ColorOutput Yellow "`nInstalling development tools..."
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
go install github.com/golang/mock/mockgen@latest
go install github.com/swaggo/swag/cmd/swag@latest
Write-ColorOutput Green "✓ Development tools installed"

# Install dependencies
Write-ColorOutput Yellow "`nInstalling dependencies..."
go mod download
go mod verify
Write-ColorOutput Green "✓ Dependencies installed"

# Start development services
Write-ColorOutput Yellow "`nStarting development services..."
docker-compose -f docker-compose.dev.yml up -d
Write-ColorOutput Green "✓ Development services started"

# Run initial tests
Write-ColorOutput Yellow "`nRunning tests..."
go test ./... -v
Write-ColorOutput Green "✓ Tests completed"

# Generate documentation
Write-ColorOutput Yellow "`nGenerating documentation..."
swag init -g cmd/main.go
Write-ColorOutput Green "✓ API documentation generated"

# Set up git hooks
Write-ColorOutput Yellow "`nSetting up git hooks..."
Copy-Item scripts\hooks\* .git\hooks\
Write-ColorOutput Green "✓ Git hooks installed"

# Final setup steps
Write-ColorOutput Yellow "`nPerforming final setup steps..."

# Create development database
docker exec oauth2-db psql -U postgres -c "CREATE DATABASE oauth2_dev;"
Write-ColorOutput Green "✓ Development database created"

# Run migrations
go run cmd/migrate/main.go up
Write-ColorOutput Green "✓ Database migrations completed"

Write-ColorOutput Green "`nDevelopment environment setup complete!"
Write-Output "`nNext steps:"
Write-Output "1. Review the .env file and update any necessary values"
Write-Output "2. Start the development server: go run cmd/main.go"
Write-Output "3. Visit http://localhost:8080/swagger/index.html for API documentation"
Write-Output "4. Run tests with: go test ./..."
Write-Output "`nHappy coding! 🚀"