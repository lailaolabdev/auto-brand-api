package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Post represents a social media post (draft, approved, or posted)
type Post struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID        uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	ScheduledTime  time.Time `gorm:"index" json:"scheduled_time"`
	Status         string    `gorm:"not null;default:'draft'" json:"status"` // draft, approved, posted, failed
	ImageURL       string    `json:"image_url"`
	Caption        string    `gorm:"type:text" json:"caption"`
	PlatformTarget string    `json:"platform_target"`  // facebook, tiktok, instagram
	ExternalPostID *string   `json:"external_post_id"` // ID from the social platform after posting
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
}

// BeforeCreate hook to generate UUID
func (p *Post) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

