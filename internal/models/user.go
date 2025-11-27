package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User represents a user in the system (phone-based authentication)
type User struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	PhoneNumber    string     `gorm:"unique;not null" json:"phone_number"`
	CurrentBrandID *uuid.UUID `gorm:"type:uuid" json:"current_brand_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	// Relationships
	BrandProfiles []BrandProfile `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"brand_profiles,omitempty"`
	CurrentBrand  *BrandProfile  `gorm:"foreignKey:CurrentBrandID" json:"current_brand,omitempty"`
}

// BeforeCreate hook to generate UUID
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	return nil
}
