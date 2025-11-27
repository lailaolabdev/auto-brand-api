package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ContentPlan represents an AI-generated content strategy and plan
type ContentPlan struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID        uuid.UUID      `gorm:"type:uuid;not null" json:"brand_id"`
	UserID         uuid.UUID      `gorm:"type:uuid;not null" json:"user_id"`
	Goals          datatypes.JSON `gorm:"type:jsonb" json:"goals"`          // ["increase_awareness", "drive_sales"]
	ContentThemes  datatypes.JSON `gorm:"type:jsonb" json:"content_themes"` // ["product_highlights", "brand_story"]
	TargetAudience string         `json:"target_audience"`
	PostingTimes   datatypes.JSON `gorm:"type:jsonb" json:"posting_times"` // ["10:00", "15:00"]
	Duration       string         `json:"duration"`                        // "7_days", "1_month", "3_months", "6_months"
	PostsCount     int            `json:"posts_count"`
	StartDate      time.Time      `json:"start_date"`
	EndDate        time.Time      `json:"end_date"`
	Status         string         `gorm:"default:'pending'" json:"status"`         // pending, generating, completed, failed
	ContentMix     datatypes.JSON `gorm:"type:jsonb" json:"content_mix,omitempty"` // {"product_highlights": 12, "tips": 8}
	ErrorMessage   string         `json:"error_message,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	User  User         `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Posts []Post       `gorm:"foreignKey:ContentPlanID" json:"posts,omitempty"`
}

// BeforeCreate hook to set UUID
func (cp *ContentPlan) BeforeCreate(tx *gorm.DB) error {
	if cp.ID == uuid.Nil {
		cp.ID = uuid.New()
	}
	return nil
}

// DurationToDays converts duration string to number of days
func (cp *ContentPlan) DurationToDays() int {
	switch cp.Duration {
	case "7_days":
		return 7
	case "1_month":
		return 30
	case "3_months":
		return 90
	case "6_months":
		return 180
	default:
		return 30
	}
}

// CalculateEndDate calculates end date based on duration
func (cp *ContentPlan) CalculateEndDate() time.Time {
	days := cp.DurationToDays()
	return cp.StartDate.AddDate(0, 0, days-1) // -1 because start date is day 1
}
