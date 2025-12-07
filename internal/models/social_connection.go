package models

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Connection status constants
const (
	ConnectionStatusConnected    = "connected"
	ConnectionStatusTokenExpired = "token_expired"
	ConnectionStatusAppMismatch  = "app_mismatch" // Token from different Facebook App
	ConnectionStatusError        = "error"
	ConnectionStatusDisconnected = "disconnected"
)

// Environment constants
const (
	EnvironmentDevelopment = "development"
	EnvironmentStaging     = "staging"
	EnvironmentProduction  = "production"
)

// SocialConnection represents OAuth connections to social media platforms
type SocialConnection struct {
	ID                uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID           uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	Platform          string    `gorm:"not null" json:"platform"`            // facebook, instagram, tiktok
	ProviderAccountID string    `gorm:"not null" json:"provider_account_id"` // Page ID or User ID
	AccountName       string    `json:"account_name"`                        // Display name (Page name or User name)
	PictureURL        string    `json:"picture_url"`                         // Profile picture URL
	Category          string    `json:"category,omitempty"`                  // Page category

	// For Instagram linked to Facebook Page
	LinkedFacebookConnectionID *uuid.UUID `gorm:"type:uuid;index" json:"linked_facebook_connection_id,omitempty"`

	// Facebook App Environment Tracking (for multi-environment support)
	FacebookAppID string `gorm:"type:varchar(50);index" json:"facebook_app_id,omitempty"` // The FB App ID that generated this token
	Environment   string `gorm:"type:varchar(20);default:production" json:"environment"`  // development, staging, production

	// Token management
	EncryptedToken []byte     `gorm:"type:bytea;not null" json:"-"` // AES-GCM encrypted OAuth token
	RefreshToken   []byte     `gorm:"type:bytea" json:"-"`          // Encrypted refresh token (TikTok)
	TokenExpiry    *time.Time `json:"token_expires_at,omitempty"`   // When the token expires

	// Settings (default ON)
	AIEnabled       bool `gorm:"default:true" json:"ai_enabled"`
	AutoPostEnabled bool `gorm:"default:true" json:"auto_post_enabled"`

	// Status
	Status                string `gorm:"default:connected" json:"status"` // connected, token_expired, error
	WebhookSubscriptionID string `json:"webhook_subscription_id,omitempty"`

	// Metrics
	FollowersCount int `json:"followers_count,omitempty"`

	// Timestamps
	CreatedAt      time.Time  `json:"connected_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	LastActivityAt *time.Time `json:"last_activity_at,omitempty"`

	// Relationships
	Brand                    BrandProfile      `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"-"`
	LinkedFacebookConnection *SocialConnection `gorm:"foreignKey:LinkedFacebookConnectionID" json:"linked_facebook,omitempty"`
}

// BeforeCreate hook to generate UUID
func (s *SocialConnection) BeforeCreate(tx *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}

// TableName overrides table name
func (SocialConnection) TableName() string {
	return "social_connections"
}

// DecryptToken decrypts the stored OAuth token using the provided encryption key
func (s *SocialConnection) DecryptToken(encryptionKey string) (string, error) {
	if len(s.EncryptedToken) == 0 {
		return "", fmt.Errorf("no encrypted token found")
	}

	key := []byte(encryptionKey)
	if len(key) > 32 {
		key = key[:32]
	} else if len(key) < 32 {
		paddedKey := make([]byte, 32)
		copy(paddedKey, key)
		key = paddedKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(s.EncryptedToken) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := s.EncryptedToken[:nonceSize], s.EncryptedToken[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// IsTokenExpired checks if the token is expired
func (s *SocialConnection) IsTokenExpired() bool {
	if s.TokenExpiry == nil {
		return false
	}
	return s.TokenExpiry.Before(time.Now())
}

// MatchesAppID checks if this connection was made with the given Facebook App ID
func (s *SocialConnection) MatchesAppID(currentAppID string) bool {
	// If no app ID stored (legacy connections), assume it matches
	if s.FacebookAppID == "" {
		return true
	}
	return s.FacebookAppID == currentAppID
}

// GetStatus returns the current connection status
func (s *SocialConnection) GetStatus() string {
	if s.IsTokenExpired() {
		return ConnectionStatusTokenExpired
	}
	return s.Status
}

// GetStatusWithAppCheck returns status considering app ID mismatch
func (s *SocialConnection) GetStatusWithAppCheck(currentAppID string) string {
	if !s.MatchesAppID(currentAppID) {
		return ConnectionStatusAppMismatch
	}
	if s.IsTokenExpired() {
		return ConnectionStatusTokenExpired
	}
	return s.Status
}

// ValidateForUse checks if this connection can be used with the current Facebook App
// Returns an error if the connection was made with a different app
func (s *SocialConnection) ValidateForUse(currentAppID string) error {
	if !s.MatchesAppID(currentAppID) {
		return fmt.Errorf("TOKEN_APP_MISMATCH: This connection was made with Facebook App %s but current app is %s. Please disconnect and reconnect", s.FacebookAppID, currentAppID)
	}
	if s.IsTokenExpired() {
		return fmt.Errorf("TOKEN_EXPIRED: The access token has expired. Please reconnect")
	}
	return nil
}

// SocialConnectionStats holds activity statistics for a connection
type SocialConnectionStats struct {
	MessagesToday  int `json:"messages_today"`
	PostsScheduled int `json:"posts_scheduled"`
	OrdersFromChat int `json:"orders_from_chat"`
	TotalMessages  int `json:"total_messages,omitempty"`
	TotalPosts     int `json:"total_posts,omitempty"`
	TotalOrders    int `json:"total_orders,omitempty"`
	AIResponses    int `json:"ai_responses,omitempty"`
	HumanTakeovers int `json:"human_takeovers,omitempty"`
}

// SocialConnectionResponse is the API response format for a connection
type SocialConnectionResponse struct {
	ConnectionID         uuid.UUID              `json:"connection_id"`
	Platform             string                 `json:"platform"`
	PageID               string                 `json:"page_id"`
	PageName             string                 `json:"page_name"`
	PictureURL           string                 `json:"picture_url,omitempty"`
	Category             string                 `json:"category,omitempty"`
	FollowersCount       int                    `json:"followers_count,omitempty"`
	LinkedFacebookPageID string                 `json:"linked_facebook_page_id,omitempty"`
	Status               string                 `json:"status"`
	AIEnabled            bool                   `json:"ai_enabled"`
	AutoPostEnabled      bool                   `json:"auto_post_enabled"`
	TokenExpiresAt       *time.Time             `json:"token_expires_at,omitempty"`
	ConnectedAt          time.Time              `json:"connected_at"`
	UpdatedAt            time.Time              `json:"updated_at,omitempty"`
	LastActivityAt       *time.Time             `json:"last_activity_at,omitempty"`
	Stats                *SocialConnectionStats `json:"stats,omitempty"`

	// Environment info (for multi-FB-App support)
	FacebookAppID string `json:"facebook_app_id,omitempty"`
	Environment   string `json:"environment,omitempty"`
	AppIDMatch    bool   `json:"app_id_match"`      // True if token matches current FB App
	Message       string `json:"message,omitempty"` // Warning message if mismatch
}

// ToResponse converts SocialConnection to API response format
// Note: Use ToResponseWithAppCheck for proper app ID mismatch detection
func (s *SocialConnection) ToResponse() SocialConnectionResponse {
	resp := SocialConnectionResponse{
		ConnectionID:    s.ID,
		Platform:        s.Platform,
		PageID:          s.ProviderAccountID,
		PageName:        s.AccountName,
		PictureURL:      s.PictureURL,
		Category:        s.Category,
		FollowersCount:  s.FollowersCount,
		Status:          s.GetStatus(),
		AIEnabled:       s.AIEnabled,
		AutoPostEnabled: s.AutoPostEnabled,
		TokenExpiresAt:  s.TokenExpiry,
		ConnectedAt:     s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
		LastActivityAt:  s.LastActivityAt,
		FacebookAppID:   s.FacebookAppID,
		Environment:     s.Environment,
		AppIDMatch:      true, // Default to true when not checking
	}

	// If this is Instagram linked to Facebook, include the FB page ID
	if s.LinkedFacebookConnection != nil {
		resp.LinkedFacebookPageID = s.LinkedFacebookConnection.ProviderAccountID
	}

	return resp
}

// ToResponseWithAppCheck converts SocialConnection to API response with app ID validation
func (s *SocialConnection) ToResponseWithAppCheck(currentAppID string) SocialConnectionResponse {
	resp := s.ToResponse()

	// Check if app ID matches
	resp.AppIDMatch = s.MatchesAppID(currentAppID)

	if !resp.AppIDMatch {
		resp.Status = ConnectionStatusAppMismatch
		resp.Message = "Connected with different Facebook App. Please reconnect."
	}

	return resp
}

// AvailablePage represents a Facebook/Instagram page available for connection
type AvailablePage struct {
	PageID           string                     `json:"page_id"`
	Name             string                     `json:"name"`
	Category         string                     `json:"category"`
	PictureURL       string                     `json:"picture_url"`
	FollowersCount   int                        `json:"followers_count"`
	IsConnected      bool                       `json:"is_connected"`
	InstagramAccount *AvailableInstagramAccount `json:"instagram_account"`
}

// AvailableInstagramAccount represents an Instagram account linked to a Facebook page
type AvailableInstagramAccount struct {
	InstagramID       string `json:"instagram_id"`
	Username          string `json:"username"`
	ProfilePictureURL string `json:"profile_picture_url"`
	FollowersCount    int    `json:"followers_count"`
	IsConnected       bool   `json:"is_connected"`
}

// ConnectPageRequest represents a request to connect a specific page
type ConnectPageRequest struct {
	PageID           string `json:"page_id"`
	ConnectInstagram bool   `json:"connect_instagram"`
}

// Ensure unique constraint: (BrandID, Platform, ProviderAccountID)
// This will be defined in migration
