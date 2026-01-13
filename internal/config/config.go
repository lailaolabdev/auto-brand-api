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

	// AI Provider Configuration
	// Set AI_PROVIDER to "gemini" (development) or "vertex" (production)
	AIProvider string // "gemini" or "vertex"

	// Google Gemini AI (Simple API Key approach - for development)
	GeminiAPIKey     string
	GeminiModel      string // Model name for text (e.g., "gemini-2.0-flash")
	GeminiImageModel string // Model name for image generation (e.g., "gemini-2.0-flash-exp")

	// Google Vertex AI (Service Account approach - for production)
	VertexProjectID  string // Google Cloud Project ID
	VertexLocation   string // Region (e.g., "us-central1", "asia-southeast1")
	VertexTextModel  string // Text model (e.g., "gemini-2.0-flash")
	VertexImageModel string // Image model (e.g., "imagen-3.0-generate-002")

	// Phapay Payment (Laos)
	Phapay PhapayConfig

	// SMS Provider
	SMSAPIKey string

	// Facebook/Meta Integration
	Facebook FacebookConfig

	// TikTok Integration
	TikTok TikTokConfig

	// Firebase Cloud Messaging (Push Notifications)
	FCM FCMConfig

	// Mobile App Deep Links
	MobileAppScheme string // e.g., "myapp" for myapp://oauth-callback

	// Security Settings
	Security SecurityConfig
}

// FacebookConfig holds Facebook/Meta API configuration
type FacebookConfig struct {
	AppID              string // Facebook App ID
	AppSecret          string // Facebook App Secret
	WebhookVerifyToken string // Token for webhook verification
	GraphAPIVersion    string // e.g., "v18.0"
	RedirectURI        string // OAuth callback URL (e.g., https://api.example.com/api/v1/oauth/facebook/callback)
	Scopes             string // OAuth scopes (e.g., pages_manage_posts,pages_read_engagement)
}

// TikTokConfig holds TikTok API configuration
type TikTokConfig struct {
	ClientKey    string // TikTok Client Key (App ID)
	ClientSecret string // TikTok Client Secret
	RedirectURI  string // OAuth callback URL
	Scopes       string // OAuth scopes (e.g., user.info.basic,video.upload)
}

// PhapayConfig holds Phapay payment gateway configuration (Laos)
type PhapayConfig struct {
	BaseURL       string // API base URL (e.g., "https://api.phajay.co/v1")
	MerchantID    string // Merchant ID from Phapay
	APIKey        string // API Key for authentication
	APISecret     string // API Secret for signing requests
	WebhookSecret string // Secret for verifying webhook signatures
	CallbackURL   string // URL for payment callbacks (your server)
	SuccessURL    string // URL to redirect after successful payment
	CancelURL     string // URL to redirect after cancelled payment
}

// FCMConfig holds Firebase Cloud Messaging configuration for push notifications
type FCMConfig struct {
	ServerKey          string // Legacy FCM Server Key (simpler approach)
	ProjectID          string // Firebase Project ID (for v1 API)
	ServiceAccountPath string // Path to service account JSON file (for v1 API)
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

		// AI Provider: "gemini" (development) or "vertex" (production)
		AIProvider: getEnv("AI_PROVIDER", "gemini"), // Default to Gemini API for development

		// Gemini API (Development) - NO DEFAULTS! Must be set in .env
		GeminiAPIKey:     getEnv("GEMINI_API_KEY", ""),
		GeminiModel:      getEnv("GEMINI_MODEL", ""),       // REQUIRED: e.g., "gemini-2.0-flash"
		GeminiImageModel: getEnv("GEMINI_IMAGE_MODEL", ""), // REQUIRED: e.g., "gemini-2.0-flash-exp-image-generation"

		// Vertex AI (Production) - NO DEFAULTS! Must be set in .env
		VertexProjectID:  getEnv("VERTEX_PROJECT_ID", ""),
		VertexLocation:   getEnv("VERTEX_LOCATION", "us-central1"),
		VertexTextModel:  getEnv("VERTEX_TEXT_MODEL", ""),  // REQUIRED if using Vertex
		VertexImageModel: getEnv("VERTEX_IMAGE_MODEL", ""), // REQUIRED if using Vertex

		Phapay: PhapayConfig{
			BaseURL:       getEnv("PHAPAY_BASE_URL", "https://api.phajay.co/v1"),
			MerchantID:    getEnv("PHAPAY_MERCHANT_ID", ""),
			APIKey:        getEnv("PHAPAY_API_KEY", ""),
			APISecret:     getEnv("PHAPAY_API_SECRET", ""),
			WebhookSecret: getEnv("PHAPAY_WEBHOOK_SECRET", ""),
			CallbackURL:   getEnv("PHAPAY_CALLBACK_URL", ""),
			SuccessURL:    getEnv("PHAPAY_SUCCESS_URL", ""),
			CancelURL:     getEnv("PHAPAY_CANCEL_URL", ""),
		},

		SMSAPIKey: getEnv("SMS_API_KEY", ""),

		Facebook: FacebookConfig{
			AppID:              getEnv("FACEBOOK_APP_ID", ""),
			AppSecret:          getEnv("FACEBOOK_APP_SECRET", ""),
			WebhookVerifyToken: getEnv("FACEBOOK_WEBHOOK_VERIFY_TOKEN", ""),
			GraphAPIVersion:    getEnv("FACEBOOK_GRAPH_API_VERSION", "v24.0"),
			RedirectURI:        getEnv("FACEBOOK_REDIRECT_URI", ""),
			Scopes:             getEnv("FACEBOOK_SCOPES", "pages_manage_posts,pages_read_engagement,pages_show_list,business_management"),
		},

		TikTok: TikTokConfig{
			ClientKey:    getEnv("TIKTOK_CLIENT_KEY", ""),
			ClientSecret: getEnv("TIKTOK_CLIENT_SECRET", ""),
			RedirectURI:  getEnv("TIKTOK_REDIRECT_URI", ""),
			Scopes:       getEnv("TIKTOK_SCOPES", "user.info.basic,video.upload,video.publish"),
		},

		MobileAppScheme: getEnv("MOBILE_APP_SCHEME", "autobrand"),

		FCM: FCMConfig{
			ServerKey:          getEnv("FCM_SERVER_KEY", ""),
			ProjectID:          getEnv("FCM_PROJECT_ID", ""),
			ServiceAccountPath: getEnv("FCM_SERVICE_ACCOUNT_PATH", ""),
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

	// Validate AI model configuration based on provider
	if c.AIProvider == "gemini" {
		if c.GeminiAPIKey == "" {
			return fmt.Errorf("GEMINI_API_KEY is required when AI_PROVIDER=gemini")
		}
		if c.GeminiModel == "" {
			return fmt.Errorf("GEMINI_MODEL is required (e.g., 'gemini-2.0-flash'). NO hardcoded defaults allowed")
		}
		if c.GeminiImageModel == "" {
			return fmt.Errorf("GEMINI_IMAGE_MODEL is required (e.g., 'gemini-2.0-flash-exp-image-generation'). NO hardcoded defaults allowed")
		}
	} else if c.AIProvider == "vertex" {
		if c.VertexProjectID == "" {
			return fmt.Errorf("VERTEX_PROJECT_ID is required when AI_PROVIDER=vertex")
		}
		if c.VertexTextModel == "" {
			return fmt.Errorf("VERTEX_TEXT_MODEL is required when AI_PROVIDER=vertex. NO hardcoded defaults allowed")
		}
		if c.VertexImageModel == "" {
			return fmt.Errorf("VERTEX_IMAGE_MODEL is required when AI_PROVIDER=vertex. NO hardcoded defaults allowed")
		}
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
