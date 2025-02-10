package main

import (
    "context"
    "crypto/rsa"
    "flag"
    "fmt"
    "log"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "github.com/company/oauth2-module/oauth2/config"
    "github.com/company/oauth2-module/oauth2/core"
    "github.com/company/oauth2-module/oauth2/middleware"
    "github.com/company/oauth2-module/oauth2/monitoring/metrics"
    "github.com/company/oauth2-module/oauth2/security/audit"
    "github.com/company/oauth2-module/oauth2/storage/redis"
    redisClient "github.com/redis/go-redis/v9"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
    // Parse command line flags
    configPath := flag.String("config", "config.yaml", "path to config file")
    flag.Parse()

    // Load configuration
    cfg, err := config.LoadConfig(*configPath)
    if err != nil {
        log.Fatalf("Failed to load config: %v", err)
    }

    // Initialize Redis client
    rdb := redisClient.NewClient(&redisClient.Options{
        Addr:     fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port),
        Password: cfg.Redis.Password,
        DB:       cfg.Redis.DB,
    })

    // Test Redis connection
    ctx := context.Background()
    if err := rdb.Ping(ctx).Err(); err != nil {
        log.Fatalf("Failed to connect to Redis: %v", err)
    }

    // Initialize storage
    storage := redis.NewRedisStorage(rdb)

    // Load RSA keys
    privateKey, publicKey, err := loadRSAKeys(cfg.JWT.PrivateKeyPath, cfg.JWT.PublicKeyPath)
    if err != nil {
        log.Fatalf("Failed to load RSA keys: %v", err)
    }

    // Initialize token generator
    tokenGen := core.NewTokenGenerator(privateKey, publicKey, core.TokenConfig{
        AccessTokenDuration:  cfg.JWT.AccessTokenExpiry,
        RefreshTokenDuration: cfg.JWT.RefreshTokenExpiry,
        Issuer:              cfg.JWT.Issuer,
    })

    // Initialize OAuth2 server
    oauth2Server := core.NewOAuth2Server(cfg, tokenGen, storage)

    // Initialize auth middleware
    authMiddleware := middleware.NewAuthMiddleware(tokenGen, storage)

    // Initialize rate limiter
    rateLimiter := middleware.NewRateLimiter(rdb, middleware.RateLimitConfig{
        MaxRequests: cfg.Security.RateLimit.MaxRequests,
        Window:     cfg.Security.RateLimit.Window,
    })

    // Initialize IP blocker
    ipBlocker := middleware.NewIPBlocker(rdb, middleware.IPBlockConfig{
        MaxAttempts:   cfg.Security.IPBlocking.MaxAttempts,
        BlockDuration: cfg.Security.IPBlocking.BlockDuration,
        AttemptWindow: cfg.Security.IPBlocking.AttemptWindow,
    })

    // Initialize audit logger
    auditLogger := audit.NewLogger(rdb, cfg.Security.AuditLog.StreamName)
    auditMiddleware := audit.NewAuditMiddleware(auditLogger)

    // Initialize metrics middleware
    metricsMiddleware := metrics.NewMetricsMiddleware()

    // Helper function to apply IP blocking
    applyIPBlocking := func(handler http.Handler) http.Handler {
        if !cfg.Security.IPBlocking.Enabled {
            return handler
        }
        return ipBlocker.BlockIP(handler)
    }

    // Helper function to apply audit logging
    applyAudit := func(handler http.Handler) http.Handler {
        if !cfg.Security.AuditLog.Enabled {
            return handler
        }
        return auditMiddleware.LogRequest(handler)
    }

    // Helper function to apply metrics collection
    applyMetrics := func(handler http.Handler) http.Handler {
        if !cfg.Security.Metrics.Enabled {
            return handler
        }
        return metricsMiddleware.Collect(handler)
    }

    // Set up HTTP server with rate limiting, IP blocking, and metrics
    mux := http.NewServeMux()

    // Helper function to apply rate limiting based on configuration
    applyRateLimit := func(handler http.Handler) http.Handler {
        if !cfg.Security.RateLimit.Enabled {
            return handler
        }
        
        h := handler
        if cfg.Security.RateLimit.ByIP {
            h = rateLimiter.RateLimit(h)
        }
        if cfg.Security.RateLimit.ByUserID {
            h = rateLimiter.RateLimitByKey("user")(h)
        }
        return h
    }

    // OAuth2 endpoints with rate limiting, IP blocking, audit logging, and metrics
    mux.Handle("/oauth2/authorize", applyMetrics(applyAudit(applyIPBlocking(applyRateLimit(
        http.HandlerFunc(handleAuthorize(oauth2Server, auditLogger)),
    )))))
    mux.Handle("/oauth2/token", applyMetrics(applyAudit(applyIPBlocking(applyRateLimit(
        http.HandlerFunc(handleToken(oauth2Server, auditLogger)),
    )))))

    // Device flow endpoints
    if cfg.OAuth.DeviceFlow.Enabled {
        mux.Handle("/oauth2/device/code", applyMetrics(applyAudit(applyIPBlocking(applyRateLimit(
            http.HandlerFunc(handleDeviceCode(oauth2Server, auditLogger)),
        )))))
        mux.Handle("/oauth2/device/verify", applyMetrics(applyAudit(applyIPBlocking(applyRateLimit(
            http.HandlerFunc(handleDeviceVerify(oauth2Server, auditLogger)),
        )))))
    }

    // Protected resource example
    protectedHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        userID, _ := middleware.GetUserID(r.Context())
        fmt.Fprintf(w, "Hello, %s! This is a protected resource.", userID)
    })

    // Apply middleware chain with rate limiting, IP blocking, audit logging, and metrics
    protected := applyMetrics(applyAudit(applyIPBlocking(applyRateLimit(
        authMiddleware.ValidateToken(
            authMiddleware.RequireScope("profile")(
                protectedHandler,
            ),
        ),
    ))))

    // Expose metrics endpoint (not rate limited or blocked)
    if cfg.Security.Metrics.Enabled {
        mux.Handle(cfg.Security.Metrics.Path, promhttp.Handler())
    }
    mux.Handle("/api/protected", protected)

    // Add health check endpoint (not rate limited)
    mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        fmt.Fprintf(w, `{"status":"healthy","timestamp":"%s"}`, time.Now().Format(time.RFC3339))
    })

    // Create HTTP server
    server := &http.Server{
        Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
        Handler:      mux,
        ReadTimeout:  cfg.Server.ReadTimeout,
        WriteTimeout: cfg.Server.WriteTimeout,
    }

    // Start server in a goroutine
    go func() {
        log.Printf("Starting server on port %d", cfg.Server.Port)
        if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatalf("Failed to start server: %v", err)
        }
    }()

    // Wait for interrupt signal
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit

    // Graceful shutdown
    log.Println("Shutting down server...")
    ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
    defer cancel()

    if err := server.Shutdown(ctx); err != nil {
        log.Fatalf("Server forced to shutdown: %v", err)
    }

    log.Println("Server stopped gracefully")
}

func handleAuthorize(server *core.OAuth2Server, auditLogger *audit.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
            return
        }

        // Parse authorization request
        req := core.AuthorizationRequest{
            ClientID:     r.URL.Query().Get("client_id"),
            RedirectURI:  r.URL.Query().Get("redirect_uri"),
            Scope:        []string(r.URL.Query()["scope"]),
            State:        r.URL.Query().Get("state"),
            CodeChallenge: r.URL.Query().Get("code_challenge"),
            CodeChallengeMethod: r.URL.Query().Get("code_challenge_method"),
        }

        // In a real implementation, you would:
        // 1. Authenticate the user (show login page if not authenticated)
        // 2. Get user consent
        // 3. Generate and store authorization code
        // 4. Redirect to redirect_uri with code and state

        // This is a simplified example
        code, err := server.CreateAuthorizationCode(r.Context(), req, "example_user_id")
        if err != nil {
            // Log failed authorization
            auditLogger.Log(r.Context(), audit.Event{
                Type:        audit.EventAccessDenied,
                Severity:    audit.SeverityWarning,
                UserID:     "example_user_id",
                IPAddress:  middleware.GetClientIP(r),
                Resource:   r.URL.Path,
                Action:     "authorize",
                Status:     "failed",
                Description: err.Error(),
                Metadata: map[string]string{
                    "client_id":    req.ClientID,
                    "redirect_uri": req.RedirectURI,
                    "scope":       strings.Join(req.Scope, " "),
                },
            })

            http.Error(w, err.Error(), http.StatusBadRequest)
            return
        }

        // Log successful authorization
        auditLogger.Log(r.Context(), audit.Event{
            Type:        audit.EventPermissionGranted,
            Severity:    audit.SeverityInfo,
            UserID:     "example_user_id",
            IPAddress:  middleware.GetClientIP(r),
            Resource:   r.URL.Path,
            Action:     "authorize",
            Status:     "success",
            Description: "Authorization code generated",
            Metadata: map[string]string{
                "client_id":    req.ClientID,
                "redirect_uri": req.RedirectURI,
                "scope":       strings.Join(req.Scope, " "),
            },
        })

        // Redirect back to client
        redirectURL := fmt.Sprintf("%s?code=%s&state=%s", 
            req.RedirectURI, code, req.State)
        http.Redirect(w, r, redirectURL, http.StatusFound)
    }
}

func handleToken(server *core.OAuth2Server, auditLogger *audit.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
            return
        }

        r.ParseForm()
        req := core.TokenRequest{
            GrantType:    r.Form.Get("grant_type"),
            Code:        r.Form.Get("code"),
            RedirectURI: r.Form.Get("redirect_uri"),
            ClientID:    r.Form.Get("client_id"),
            ClientSecret: r.Form.Get("client_secret"),
            CodeVerifier: r.Form.Get("code_verifier"),
            RefreshToken: r.Form.Get("refresh_token"),
        }

        var (
            tokens *redis.TokenDetails
            err    error
        )

        switch req.GrantType {
        case "authorization_code":
            tokens, err = server.ExchangeAuthorizationCode(r.Context(), req)
        case "client_credentials":
            tokens, err = server.ExchangeClientCredentials(r.Context(), req)
        case "refresh_token":
            tokens, err = server.RefreshAccessToken(r.Context(), req.RefreshToken)
        default:
            http.Error(w, "unsupported grant type", http.StatusBadRequest)
            return
        }

        if err != nil {
            // Record failed authentication attempt
            if err := ipBlocker.RecordFailedAttempt(r.Context(), middleware.GetClientIP(r)); err != nil {
                log.Printf("Failed to record failed attempt: %v", err)
            }

            // Log failed authentication
            auditLogger.Log(r.Context(), audit.Event{
                Type:        audit.EventLoginFailed,
                Severity:    audit.SeverityWarning,
                UserID:     req.ClientID,
                IPAddress:  middleware.GetClientIP(r),
                Resource:   r.URL.Path,
                Action:     "token_request",
                Status:     "failed",
                Description: err.Error(),
                Metadata: map[string]string{
                    "grant_type": req.GrantType,
                    "client_id":  req.ClientID,
                },
            })

            http.Error(w, err.Error(), http.StatusBadRequest)
            return
        }

        // Log successful authentication
        auditLogger.Log(r.Context(), audit.Event{
            Type:        audit.EventTokenIssued,
            Severity:    audit.SeverityInfo,
            UserID:     tokens.UserID,
            IPAddress:  middleware.GetClientIP(r),
            Resource:   r.URL.Path,
            Action:     "token_request",
            Status:     "success",
            Description: fmt.Sprintf("Token issued for grant type: %s", req.GrantType),
            Metadata: map[string]string{
                "grant_type": req.GrantType,
                "client_id":  req.ClientID,
            },
        })

        // Return tokens as JSON
        w.Header().Set("Content-Type", "application/json")
        fmt.Fprintf(w, `{
            "access_token": "%s",
            "refresh_token": "%s",
            "token_type": "Bearer",
            "expires_in": %d
        }`, tokens.AccessToken, tokens.RefreshToken, 
            int(time.Until(tokens.ExpiresAt).Seconds()))
    }
}

func handleDeviceCode(server *core.OAuth2Server, auditLogger *audit.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
            return
        }

        r.ParseForm()
        clientID := r.Form.Get("client_id")
        scope := r.Form["scope"]

        // Generate device code
        resp, err := server.GenerateDeviceCode(r.Context(), clientID, scope)
        if err != nil {
            auditLogger.Log(r.Context(), audit.Event{
                Type:        audit.EventAccessDenied,
                Severity:    audit.SeverityWarning,
                UserID:     clientID,
                IPAddress:  middleware.GetClientIP(r),
                Resource:   r.URL.Path,
                Action:     "device_code",
                Status:     "failed",
                Description: err.Error(),
            })
            http.Error(w, err.Error(), http.StatusBadRequest)
            return
        }

        // Log successful device code generation
        auditLogger.Log(r.Context(), audit.Event{
            Type:        audit.EventTokenIssued,
            Severity:    audit.SeverityInfo,
            UserID:     clientID,
            IPAddress:  middleware.GetClientIP(r),
            Resource:   r.URL.Path,
            Action:     "device_code",
            Status:     "success",
            Description: "Device code generated",
        })

        // Return response as JSON
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(resp)
    }
}

func handleDeviceVerify(server *core.OAuth2Server, auditLogger *audit.Logger) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
            return
        }

        r.ParseForm()
        userCode := r.Form.Get("user_code")
        userID := r.Form.Get("user_id") // In a real implementation, get from session

        // Verify user code
        err := server.VerifyUserCode(r.Context(), userCode, userID)
        if err != nil {
            auditLogger.Log(r.Context(), audit.Event{
                Type:        audit.EventAccessDenied,
                Severity:    audit.SeverityWarning,
                UserID:     userID,
                IPAddress:  middleware.GetClientIP(r),
                Resource:   r.URL.Path,
                Action:     "device_verify",
                Status:     "failed",
                Description: err.Error(),
            })
            http.Error(w, err.Error(), http.StatusBadRequest)
            return
        }

        // Log successful verification
        auditLogger.Log(r.Context(), audit.Event{
            Type:        audit.EventPermissionGranted,
            Severity:    audit.SeverityInfo,
            UserID:     userID,
            IPAddress:  middleware.GetClientIP(r),
            Resource:   r.URL.Path,
            Action:     "device_verify",
            Status:     "success",
            Description: "Device code verified",
        })

        w.WriteHeader(http.StatusOK)
    }
}

func loadRSAKeys(privateKeyPath, publicKeyPath string) (*rsa.PrivateKey, *rsa.PublicKey, error) {
    // In a real implementation, load keys from files
    // This is a placeholder that would error in production
    return nil, nil, fmt.Errorf("implement RSA key loading")
}