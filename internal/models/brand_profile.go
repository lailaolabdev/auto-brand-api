package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BrandProfile represents a brand's profile and subscription information
type BrandProfile struct {
	ID                 uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	UserID             uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	Name               string     `gorm:"not null" json:"name"`
	Description        string     `json:"description"`                                 // Brand description for personal branding
	Industry           string     `json:"industry"`
	Tone               string     `json:"tone"`
	LogoURL            string     `json:"logo_url"`
	SubscriptionStatus string     `gorm:"default:'trial'" json:"subscription_status"` // trial, active, expired
	SubscriptionExpiry *time.Time `json:"subscription_expiry"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`

	// Relationships
	User              User               `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
	SocialConnections []SocialConnection `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"social_connections,omitempty"`
	ContentPlans      []ContentPlan      `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"content_plans,omitempty"`
	Posts             []Post             `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"posts,omitempty"`
	PaymentTxs        []PaymentTx        `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"payment_txs,omitempty"`
}

// BeforeCreate hook to generate UUID
func (b *BrandProfile) BeforeCreate(tx *gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return nil
}
