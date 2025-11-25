package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds all configuration for the application
type Config struct {
	// Server
	ServerPort string
	Env        string

	// Database
	DatabaseURL string

	// Redis
	RedisURL string

	// JWT
	JWTSecret     string
	JWTExpiry     int // minutes
	RefreshExpiry int // hours

	// AWS S3
	S3AccessKey string
	S3SecretKey string
	S3Bucket    string
	S3Region    string

	// Google Cloud (Vertex AI)
	GCPProjectID   string
	GCPCredentials string // path to credentials file

	// Phajay Payment
	PhajayAPIKey        string
	PhajayAPISecret     string
	PhajayWebhookSecret string

	// SMS Provider
	SMSAPIKey string
}

// Load reads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if it exists (for local development)
	_ = godotenv.Load()

	cfg := &Config{
		ServerPort: getEnv("SERVER_PORT", "8080"),
		Env:        getEnv("ENV", "development"),

		DatabaseURL: getEnv("DATABASE_URL", ""),
		RedisURL:    getEnv("REDIS_URL", "redis://localhost:6379/0"),

		JWTSecret:     getEnv("JWT_SECRET", ""),
		JWTExpiry:     getEnvAsInt("JWT_EXPIRY", 60),
		RefreshExpiry: getEnvAsInt("REFRESH_EXPIRY", 720),

		S3AccessKey: getEnv("S3_ACCESS_KEY", ""),
		S3SecretKey: getEnv("S3_SECRET_KEY", ""),
		S3Bucket:    getEnv("S3_BUCKET", ""),
		S3Region:    getEnv("S3_REGION", "us-east-1"),

		GCPProjectID:   getEnv("GCP_PROJECT_ID", ""),
		GCPCredentials: getEnv("GCP_CREDENTIALS", ""),

		PhajayAPIKey:        getEnv("PHAJAY_API_KEY", ""),
		PhajayAPISecret:     getEnv("PHAJAY_API_SECRET", ""),
		PhajayWebhookSecret: getEnv("PHAJAY_WEBHOOK_SECRET", ""),

		SMSAPIKey: getEnv("SMS_API_KEY", ""),
	}

	// Validate required fields
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate checks if required configuration values are set
func (c *Config) Validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	return nil
}

// getEnv reads an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsInt reads an environment variable as integer or returns a default value
func getEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}
