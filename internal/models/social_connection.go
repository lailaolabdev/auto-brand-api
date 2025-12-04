package models

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SocialConnection represents OAuth connections to social media platforms
type SocialConnection struct {
	ID                uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID           uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	Platform          string     `gorm:"not null" json:"platform"`            // facebook, instagram, tiktok
	ProviderAccountID string     `gorm:"not null" json:"provider_account_id"` // Page ID or User ID
	AccountName       string     `json:"account_name"`                        // Display name (Page name or User name)
	EncryptedToken    []byte     `gorm:"type:bytea;not null" json:"-"`        // AES-GCM encrypted OAuth token
	TokenExpiry       *time.Time `json:"token_expiry"`                        // When the token expires
	RefreshToken      []byte     `gorm:"type:bytea" json:"-"`                 // Encrypted refresh token (TikTok)
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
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

// Ensure unique constraint: (BrandID, Platform, ProviderAccountID)
// This will be defined in migration
