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
	ConnectionStatusError        = "error"
	ConnectionStatusDisconnected = "disconnected"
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

// GetStatus returns the current connection status
func (s *SocialConnection) GetStatus() string {
	if s.IsTokenExpired() {
		return ConnectionStatusTokenExpired
	}
	return s.Status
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
}

// ToResponse converts SocialConnection to API response format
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
	}

	// If this is Instagram linked to Facebook, include the FB page ID
	if s.LinkedFacebookConnection != nil {
		resp.LinkedFacebookPageID = s.LinkedFacebookConnection.ProviderAccountID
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
