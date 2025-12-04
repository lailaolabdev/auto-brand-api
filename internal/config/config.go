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

	// Google Gemini AI (Simple API Key approach)
	GeminiAPIKey string

	// Phajay Payment
	PhajayAPIKey        string
	PhajayAPISecret     string
	PhajayWebhookSecret string

	// SMS Provider
	SMSAPIKey string

	// Facebook/Meta Integration
	Facebook FacebookConfig

	// Security Settings
	Security SecurityConfig
}

// FacebookConfig holds Facebook/Meta API configuration
type FacebookConfig struct {
	AppID              string // Facebook App ID
	AppSecret          string // Facebook App Secret
	WebhookVerifyToken string // Token for webhook verification
	GraphAPIVersion    string // e.g., "v18.0"
}

// SecurityConfig holds security-related configuration
type SecurityConfig struct {
	// OTP Settings
	OTPLength         int // Default: 6
	OTPExpiryMinutes  int // Default: 5
	OTPMaxAttempts    int // Default: 3
	OTPRateLimitCount int // Default: 5 requests
	OTPRateLimitHours int // Default: 1 hour

	// Rate limiting
	EnableRateLimiting bool // Default: true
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

		GeminiAPIKey: getEnv("GEMINI_API_KEY", ""),

		PhajayAPIKey:        getEnv("PHAJAY_API_KEY", ""),
		PhajayAPISecret:     getEnv("PHAJAY_API_SECRET", ""),
		PhajayWebhookSecret: getEnv("PHAJAY_WEBHOOK_SECRET", ""),

		SMSAPIKey: getEnv("SMS_API_KEY", ""),

		Facebook: FacebookConfig{
			AppID:              getEnv("FACEBOOK_APP_ID", ""),
			AppSecret:          getEnv("FACEBOOK_APP_SECRET", ""),
			WebhookVerifyToken: getEnv("FACEBOOK_WEBHOOK_VERIFY_TOKEN", ""),
			GraphAPIVersion:    getEnv("FACEBOOK_GRAPH_API_VERSION", "v18.0"),
		},

		Security: SecurityConfig{
			OTPLength:          getEnvAsInt("OTP_LENGTH", 6),
			OTPExpiryMinutes:   getEnvAsInt("OTP_EXPIRY_MINUTES", 5),
			OTPMaxAttempts:     getEnvAsInt("OTP_MAX_ATTEMPTS", 3),
			OTPRateLimitCount:  getEnvAsInt("OTP_RATE_LIMIT_COUNT", 5),
			OTPRateLimitHours:  getEnvAsInt("OTP_RATE_LIMIT_HOURS", 1),
			EnableRateLimiting: getEnvAsBool("ENABLE_RATE_LIMITING", true),
		},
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

// getEnvAsBool reads an environment variable as boolean or returns a default value
func getEnvAsBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return defaultValue
}
