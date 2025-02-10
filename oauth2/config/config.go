package config

import (
    "fmt"
    "time"

    "github.com/spf13/viper"
)

// Config holds all configuration for the OAuth2 module
type Config struct {
    Server     ServerConfig     `mapstructure:"server"`
    JWT        JWTConfig       `mapstructure:"jwt"`
    Redis      RedisConfig     `mapstructure:"redis"`
    OAuth      OAuth2Config    `mapstructure:"oauth"`
    Security   SecurityConfig  `mapstructure:"security"`
    Providers  ProvidersConfig `mapstructure:"providers"`
}

type ServerConfig struct {
    Port            int           `mapstructure:"port"`
    ReadTimeout     time.Duration `mapstructure:"read_timeout"`
    WriteTimeout    time.Duration `mapstructure:"write_timeout"`
    ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

type JWTConfig struct {
    PrivateKeyPath      string        `mapstructure:"private_key_path"`
    PublicKeyPath       string        `mapstructure:"public_key_path"`
    AccessTokenExpiry   time.Duration `mapstructure:"access_token_expiry"`
    RefreshTokenExpiry  time.Duration `mapstructure:"refresh_token_expiry"`
    Issuer             string        `mapstructure:"issuer"`
}

type RedisConfig struct {
    Host     string `mapstructure:"host"`
    Port     int    `mapstructure:"port"`
    Password string `mapstructure:"password"`
    DB       int    `mapstructure:"db"`
}

type OAuth2Config struct {
    AuthorizationEndpoint string   `mapstructure:"authorization_endpoint"`
    TokenEndpoint        string   `mapstructure:"token_endpoint"`
    UserInfoEndpoint     string   `mapstructure:"userinfo_endpoint"`
    DefaultScopes        []string `mapstructure:"default_scopes"`
    PKCERequired        bool     `mapstructure:"pkce_required"`
    DeviceFlow         DeviceFlowConfig `mapstructure:"device_flow"`
}

type DeviceFlowConfig struct {
    Enabled          bool          `mapstructure:"enabled"`
    CodeLength       int           `mapstructure:"code_length"`
    UserCodeLength   int           `mapstructure:"user_code_length"`
    ExpiresIn        int           `mapstructure:"expires_in"`
    Interval         int           `mapstructure:"interval"`
    VerificationURI  string        `mapstructure:"verification_uri"`
}

type SecurityConfig struct {
    EnableMFA           bool          `mapstructure:"enable_mfa"`
    MFAIssuer          string        `mapstructure:"mfa_issuer"`
    SessionTimeout     time.Duration `mapstructure:"session_timeout"`
    MaxLoginAttempts   int           `mapstructure:"max_login_attempts"`
    LockoutDuration    time.Duration `mapstructure:"lockout_duration"`
    PasswordPolicy     PasswordPolicy `mapstructure:"password_policy"`
    RateLimit         RateLimitConfig `mapstructure:"rate_limit"`
    IPBlocking       IPBlockConfig   `mapstructure:"ip_blocking"`
    AuditLog         AuditConfig    `mapstructure:"audit_log"`
    Metrics          MetricsConfig  `mapstructure:"metrics"`
    WebAuthn         WebAuthnConfig `mapstructure:"webauthn"`
}

type WebAuthnConfig struct {
    Enabled       bool     `mapstructure:"enabled"`
    RPDisplayName string   `mapstructure:"rp_display_name"`
    RPID         string   `mapstructure:"rp_id"`
    RPOrigins    []string `mapstructure:"rp_origins"`
    UserVerification bool `mapstructure:"user_verification"`
    Timeout      time.Duration `mapstructure:"timeout"`
}

type MetricsConfig struct {
    Enabled           bool   `mapstructure:"enabled"`
    Path             string `mapstructure:"path"`
    CollectInterval  time.Duration `mapstructure:"collect_interval"`
    RetentionPeriod  time.Duration `mapstructure:"retention_period"`
    EnableGoroutines bool   `mapstructure:"enable_goroutines"`
    EnableMemory     bool   `mapstructure:"enable_memory"`
    EnableDatabase   bool   `mapstructure:"enable_database"`
    EnableCache      bool   `mapstructure:"enable_cache"`
}

type AuditConfig struct {
    Enabled        bool   `mapstructure:"enabled"`
    StreamName     string `mapstructure:"stream_name"`
    RetentionDays  int    `mapstructure:"retention_days"`
    LogRequests    bool   `mapstructure:"log_requests"`
    LogAuth        bool   `mapstructure:"log_auth"`
    LogAdmin       bool   `mapstructure:"log_admin"`
}

type IPBlockConfig struct {
    Enabled        bool          `mapstructure:"enabled"`
    MaxAttempts    int           `mapstructure:"max_attempts"`
    BlockDuration  time.Duration `mapstructure:"block_duration"`
    AttemptWindow  time.Duration `mapstructure:"attempt_window"`
}

type RateLimitConfig struct {
    Enabled      bool          `mapstructure:"enabled"`
    MaxRequests  int           `mapstructure:"max_requests"`
    Window       time.Duration `mapstructure:"window"`
    ByIP        bool          `mapstructure:"by_ip"`
    ByUserID    bool          `mapstructure:"by_user_id"`
}

type PasswordPolicy struct {
    MinLength        int  `mapstructure:"min_length"`
    RequireUppercase bool `mapstructure:"require_uppercase"`
    RequireLowercase bool `mapstructure:"require_lowercase"`
    RequireNumbers   bool `mapstructure:"require_numbers"`
    RequireSpecial   bool `mapstructure:"require_special"`
}

type ProvidersConfig struct {
    Google   ProviderConfig `mapstructure:"google"`
    Microsoft ProviderConfig `mapstructure:"microsoft"`
    Okta     ProviderConfig `mapstructure:"okta"`
}

type ProviderConfig struct {
    Enabled      bool     `mapstructure:"enabled"`
    ClientID     string   `mapstructure:"client_id"`
    ClientSecret string   `mapstructure:"client_secret"`
    RedirectURL  string   `mapstructure:"redirect_url"`
    Scopes       []string `mapstructure:"scopes"`
}

// LoadConfig loads configuration from file and environment variables
func LoadConfig(configPath string) (*Config, error) {
    v := viper.New()

    // Set default values
    setDefaults(v)

    // Read config file
    v.SetConfigFile(configPath)
    if err := v.ReadInConfig(); err != nil {
        return nil, fmt.Errorf("failed to read config file: %w", err)
    }

    // Override with environment variables
    v.AutomaticEnv()
    v.SetEnvPrefix("OAUTH2")

    var config Config
    if err := v.Unmarshal(&config); err != nil {
        return nil, fmt.Errorf("failed to unmarshal config: %w", err)
    }

    return &config, nil
}

// setDefaults sets default configuration values
func setDefaults(v *viper.Viper) {
    v.SetDefault("server.port", 8080)
    v.SetDefault("server.read_timeout", "15s")
    v.SetDefault("server.write_timeout", "15s")
    v.SetDefault("server.shutdown_timeout", "5s")

    v.SetDefault("jwt.access_token_expiry", "15m")
    v.SetDefault("jwt.refresh_token_expiry", "7d")
    v.SetDefault("jwt.issuer", "oauth2-module")

    v.SetDefault("redis.host", "localhost")
    v.SetDefault("redis.port", 6379)
    v.SetDefault("redis.db", 0)

    v.SetDefault("oauth.pkce_required", true)
    v.SetDefault("oauth.default_scopes", []string{"profile", "email"})

    // Device flow defaults
    v.SetDefault("oauth.device_flow.enabled", true)
    v.SetDefault("oauth.device_flow.code_length", 40)
    v.SetDefault("oauth.device_flow.user_code_length", 8)
    v.SetDefault("oauth.device_flow.expires_in", 1800)
    v.SetDefault("oauth.device_flow.interval", 5)
    v.SetDefault("oauth.device_flow.verification_uri", "https://example.com/device")

    v.SetDefault("security.enable_mfa", false)
    v.SetDefault("security.max_login_attempts", 5)
    v.SetDefault("security.lockout_duration", "15m")
    v.SetDefault("security.session_timeout", "12h")

    v.SetDefault("security.password_policy.min_length", 12)
    v.SetDefault("security.password_policy.require_uppercase", true)
    v.SetDefault("security.password_policy.require_lowercase", true)
    v.SetDefault("security.password_policy.require_numbers", true)
    v.SetDefault("security.password_policy.require_special", true)

    // Rate limiting defaults
    v.SetDefault("security.rate_limit.enabled", true)
    v.SetDefault("security.rate_limit.max_requests", 100)
    v.SetDefault("security.rate_limit.window", "1m")
    v.SetDefault("security.rate_limit.by_ip", true)
    v.SetDefault("security.rate_limit.by_user_id", true)

    // IP blocking defaults
    v.SetDefault("security.ip_blocking.enabled", true)
    v.SetDefault("security.ip_blocking.max_attempts", 5)
    v.SetDefault("security.ip_blocking.block_duration", "24h")
    v.SetDefault("security.ip_blocking.attempt_window", "15m")

    // Audit logging defaults
    v.SetDefault("security.audit_log.enabled", true)
    v.SetDefault("security.audit_log.stream_name", "oauth2_audit_log")
    v.SetDefault("security.audit_log.retention_days", 90)
    v.SetDefault("security.audit_log.log_requests", true)
    v.SetDefault("security.audit_log.log_auth", true)
    v.SetDefault("security.audit_log.log_admin", true)

    // Metrics defaults
    v.SetDefault("security.metrics.enabled", true)
    v.SetDefault("security.metrics.path", "/metrics")
    v.SetDefault("security.metrics.collect_interval", "15s")
    v.SetDefault("security.metrics.retention_period", "24h")
    v.SetDefault("security.metrics.enable_goroutines", true)
    v.SetDefault("security.metrics.enable_memory", true)
    v.SetDefault("security.metrics.enable_database", true)
    v.SetDefault("security.metrics.enable_cache", true)

    // WebAuthn defaults
    v.SetDefault("security.webauthn.enabled", true)
    v.SetDefault("security.webauthn.rp_display_name", "OAuth2 Service")
    v.SetDefault("security.webauthn.rp_id", "localhost")
    v.SetDefault("security.webauthn.rp_origins", []string{"http://localhost:8080"})
    v.SetDefault("security.webauthn.user_verification", true)
    v.SetDefault("security.webauthn.timeout", "1m")
}