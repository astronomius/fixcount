package config

import (
	"os"
)

// Config holds all application configuration
// These values are typically loaded from environment variables
type Config struct {
	Port        string
	Environment string
	DatabaseURL string
	LogLevel    string
}

// Load reads configuration from environment variables
// with sensible defaults for development
func Load() *Config {
	return &Config{
		// Server port - defaults to 8080 for local development
		Port: getEnv("PORT", "8080"),

		// Environment name - useful for conditional behavior
		Environment: getEnv("ENVIRONMENT", "development"),

		// Database connection string
		DatabaseURL: getEnv("DATABASE_URL", "postgres://localhost:5432/myapp"),

		// Logging verbosity level
		LogLevel: getEnv("LOG_LEVEL", "debug"),
	}
}

// getEnv retrieves an environment variable or returns a default value
// This pattern makes configuration flexible and testable
func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
