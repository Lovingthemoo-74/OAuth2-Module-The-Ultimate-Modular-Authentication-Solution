# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Install build dependencies
RUN apk add --no-cache git

# Copy go mod files
COPY go.mod ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -o /oauth2-server ./cmd/main.go

# Final stage
FROM alpine:3.18

WORKDIR /app

# Install CA certificates for HTTPS
RUN apk add --no-cache ca-certificates

# Copy the binary from builder
COPY --from=builder /oauth2-server .
# Copy config file
COPY config.example.yaml /app/config.yaml

# Create volume for keys
VOLUME ["/app/keys"]

# Expose the application port
EXPOSE 8080

# Run the application
ENTRYPOINT ["/app/oauth2-server"]
CMD ["--config", "/app/config.yaml"]