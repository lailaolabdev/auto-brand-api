package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SocialConnection represents OAuth connections to social media platforms
type SocialConnection struct {
	ID                uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID           uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	Platform          string     `gorm:"not null" json:"platform"` // facebook, tiktok
	ProviderAccountID string     `gorm:"not null" json:"provider_account_id"`
	EncryptedToken    []byte     `gorm:"type:bytea;not null" json:"-"` // AES-GCM encrypted OAuth token
	TokenExpiry       *time.Time `json:"token_expiry"`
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

// Ensure unique constraint: (BrandID, Platform, ProviderAccountID)
// This will be defined in migration

