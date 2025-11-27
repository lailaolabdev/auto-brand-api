package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BrandAsset represents uploaded brand assets (logos, product photos)
type BrandAsset struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID   uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	S3Key     string    `gorm:"not null" json:"s3_key"`
	URL       string    `gorm:"not null" json:"url"`
	Type      string    `gorm:"not null" json:"type"` // logo, product
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
}

// BeforeCreate hook to generate UUID
func (b *BrandAsset) BeforeCreate(tx *gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return nil
}

