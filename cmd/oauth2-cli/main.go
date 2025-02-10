package main

import (
    "fmt"
    "log"
    "os"

    "github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
    Use:   "oauth2-cli",
    Short: "OAuth2 Module CLI Tool",
    Long: `A command-line interface for managing and testing the OAuth2 module.
Complete documentation is available at https://github.com/company/oauth2-module`,
}

func init() {
    // Add commands
    rootCmd.AddCommand(initCmd)
    rootCmd.AddCommand(tokenCmd)
    rootCmd.AddCommand(configCmd)
    rootCmd.AddCommand(testCmd)
    rootCmd.AddCommand(debugCmd)
}

var initCmd = &cobra.Command{
    Use:   "init",
    Short: "Initialize OAuth2 configuration",
    Run: func(cmd *cobra.Command, args []string) {
        fmt.Println("Initializing OAuth2 configuration...")
        // Implementation in init.go
    },
}

var tokenCmd = &cobra.Command{
    Use:   "token",
    Short: "Token management commands",
}

var configCmd = &cobra.Command{
    Use:   "config",
    Short: "Configuration management commands",
}

var testCmd = &cobra.Command{
    Use:   "test",
    Short: "Test OAuth2 flows",
}

var debugCmd = &cobra.Command{
    Use:   "debug",
    Short: "Debug OAuth2 operations",
}

func main() {
    if err := rootCmd.Execute(); err != nil {
        log.Fatal(err)
        os.Exit(1)
    }
}