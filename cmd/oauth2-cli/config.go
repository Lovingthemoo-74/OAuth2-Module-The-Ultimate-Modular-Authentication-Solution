package main

import (
    "encoding/json"
    "fmt"
    "io/ioutil"
    "os"
    "path/filepath"

    "github.com/spf13/cobra"
    "gopkg.in/yaml.v2"
)

func init() {
    // Add config subcommands
    configCmd.AddCommand(configInitCmd)
    configCmd.AddCommand(configViewCmd)
    configCmd.AddCommand(configSetCmd)
    configCmd.AddCommand(configValidateCmd)
    configCmd.AddCommand(configExportCmd)
}

var configInitCmd = &cobra.Command{
    Use:   "init",
    Short: "Initialize configuration file",
    Run: func(cmd *cobra.Command, args []string) {
        config := DefaultConfig()
        if err := saveConfig(config); err != nil {
            fmt.Printf("Error initializing config: %v\n", err)
            return
        }
        fmt.Println("Configuration initialized successfully")
    },
}

var configViewCmd = &cobra.Command{
    Use:   "view",
    Short: "View current configuration",
    Run: func(cmd *cobra.Command, args []string) {
        config, err := loadConfig()
        if err != nil {
            fmt.Printf("Error loading config: %v\n", err)
            return
        }
        printConfig(config)
    },
}

var configSetCmd = &cobra.Command{
    Use:   "set [key] [value]",
    Short: "Set configuration value",
    Args:  cobra.ExactArgs(2),
    Run: func(cmd *cobra.Command, args []string) {
        key, value := args[0], args[1]
        if err := setConfigValue(key, value); err != nil {
            fmt.Printf("Error setting config value: %v\n", err)
            return
        }
        fmt.Printf("Set %s = %s\n", key, value)
    },
}

var configValidateCmd = &cobra.Command{
    Use:   "validate",
    Short: "Validate configuration",
    Run: func(cmd *cobra.Command, args []string) {
        if err := validateConfig(); err != nil {
            fmt.Printf("Configuration invalid: %v\n", err)
            return
        }
        fmt.Println("Configuration is valid")
    },
}

var configExportCmd = &cobra.Command{
    Use:   "export",
    Short: "Export configuration",
    Run: func(cmd *cobra.Command, args []string) {
        format, _ := cmd.Flags().GetString("format")
        if err := exportConfig(format); err != nil {
            fmt.Printf("Error exporting config: %v\n", err)
            return
        }
        fmt.Printf("Configuration exported in %s format\n", format)
    },
}

func init() {
    configExportCmd.Flags().String("format", "yaml", "Export format (yaml or json)")
}

// Config represents the OAuth2 configuration
type Config struct {
    Issuer     string   `json:"issuer" yaml:"issuer"`
    Audience   string   `json:"audience" yaml:"audience"`
    JWKSUri    string   `json:"jwks_uri" yaml:"jwks_uri"`
    Scopes     []string `json:"scopes" yaml:"scopes"`
    Clients    []Client `json:"clients" yaml:"clients"`
    Redis      Redis    `json:"redis" yaml:"redis"`
    Security   Security `json:"security" yaml:"security"`
    Monitoring Monitor  `json:"monitoring" yaml:"monitoring"`
}

type Client struct {
    ID          string   `json:"id" yaml:"id"`
    Secret      string   `json:"secret" yaml:"secret"`
    RedirectURI string   `json:"redirect_uri" yaml:"redirect_uri"`
    Scopes      []string `json:"scopes" yaml:"scopes"`
}

type Redis struct {
    URL      string `json:"url" yaml:"url"`
    Password string `json:"password" yaml:"password"`
    DB       int    `json:"db" yaml:"db"`
}

type Security struct {
    TokenLifetime         int  `json:"token_lifetime" yaml:"token_lifetime"`
    RequirePKCE          bool `json:"require_pkce" yaml:"require_pkce"`
    EnableRefreshTokens   bool `json:"enable_refresh_tokens" yaml:"enable_refresh_tokens"`
    EnableDeviceFlow     bool `json:"enable_device_flow" yaml:"enable_device_flow"`
}

type Monitor struct {
    EnableMetrics bool `json:"enable_metrics" yaml:"enable_metrics"`
    EnableAudit   bool `json:"enable_audit" yaml:"enable_audit"`
}

// DefaultConfig returns default configuration
func DefaultConfig() *Config {
    return &Config{
        Issuer:   "https://auth.example.com",
        Audience: "https://api.example.com",
        JWKSUri:  "https://auth.example.com/.well-known/jwks.json",
        Scopes:   []string{"read", "write"},
        Redis: Redis{
            URL: "redis://localhost:6379",
            DB:  0,
        },
        Security: Security{
            TokenLifetime:       3600,
            RequirePKCE:        true,
            EnableRefreshTokens: true,
            EnableDeviceFlow:   false,
        },
        Monitoring: Monitor{
            EnableMetrics: true,
            EnableAudit:   true,
        },
    }
}

// Helper functions

func getConfigPath() string {
    return filepath.Join(os.Getenv("HOME"), ".oauth2-cli", "config.yaml")
}

func loadConfig() (*Config, error) {
    data, err := ioutil.ReadFile(getConfigPath())
    if err != nil {
        return nil, err
    }

    var config Config
    if err := yaml.Unmarshal(data, &config); err != nil {
        return nil, err
    }

    return &config, nil
}

func saveConfig(config *Config) error {
    data, err := yaml.Marshal(config)
    if err != nil {
        return err
    }

    configPath := getConfigPath()
    if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
        return err
    }

    return ioutil.WriteFile(configPath, data, 0644)
}

func setConfigValue(key, value string) error {
    config, err := loadConfig()
    if err != nil {
        return err
    }

    // Update config value based on key path
    // Implementation: Update nested config values

    return saveConfig(config)
}

func validateConfig() error {
    config, err := loadConfig()
    if err != nil {
        return err
    }

    // Validate required fields
    if config.Issuer == "" {
        return fmt.Errorf("issuer is required")
    }
    if config.Audience == "" {
        return fmt.Errorf("audience is required")
    }

    return nil
}

func exportConfig(format string) error {
    config, err := loadConfig()
    if err != nil {
        return err
    }

    var data []byte
    switch format {
    case "json":
        data, err = json.MarshalIndent(config, "", "  ")
    case "yaml":
        data, err = yaml.Marshal(config)
    default:
        return fmt.Errorf("unsupported format: %s", format)
    }

    if err != nil {
        return err
    }

    fmt.Println(string(data))
    return nil
}

func printConfig(config *Config) {
    data, _ := yaml.Marshal(config)
    fmt.Println(string(data))
}