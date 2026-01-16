package models

import (
	"fmt"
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
	Duration       string         `json:"duration"`                        // "3_days", "7_days", "1_month", "3_months", "6_months"
	PostsCount     int            `json:"posts_count"`
	StartDate      time.Time      `json:"start_date"`
	EndDate        time.Time      `json:"end_date"`
	ContentMix     datatypes.JSON `gorm:"type:jsonb" json:"content_mix,omitempty"` // {"product_highlights": 12, "tips": 8}
	
	// Discovery Flow Context (for persona-aware AI prompts)
	PersonaID        string `gorm:"column:persona_id" json:"persona_id,omitempty"`               // personal_brand, product_sales, content_creator, local_business
	UserIntro        string `gorm:"column:user_intro;type:text" json:"user_intro,omitempty"`     // User's self-description
	SuccessGoalID    string `gorm:"column:success_goal_id" json:"success_goal_id,omitempty"`     // brand_awareness, drive_sales, build_authority, business_growth
	ComfortLevelID   string `gorm:"column:comfort_level_id" json:"comfort_level_id,omitempty"`   // love_camera, sometimes, behind_scenes
	VisualStyleID    string `gorm:"column:visual_style_id" json:"visual_style_id,omitempty"`     // clean_professional, bold_colorful, etc.
	
	// Selected products for content generation
	SelectedProductIDs datatypes.JSON `gorm:"type:jsonb" json:"selected_product_ids,omitempty"` // Array of product UUIDs to feature
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`

	// Async Job Fields
	Status                    string     `gorm:"default:'queued';index" json:"status"`  // queued, generating, completed, failed, cancelled
	PostsGenerated            int        `gorm:"default:0" json:"posts_generated"`      // How many posts created so far
	ProgressPercentage        int        `gorm:"default:0" json:"progress_percentage"`  // 0-100%
	CurrentTheme              *string    `json:"current_theme,omitempty"`               // Which theme currently generating
	EstimatedSecondsRemaining *int       `json:"estimated_seconds_remaining,omitempty"` // ETA for completion
	StartedAt                 *time.Time `json:"started_at,omitempty"`                  // When generation started
	CompletedAt               *time.Time `json:"completed_at,omitempty"`                // When generation completed
	FailedAt                  *time.Time `json:"failed_at,omitempty"`                   // When generation failed
	GenerationDurationSeconds *int       `json:"generation_duration_seconds,omitempty"` // Total time taken
	ErrorMessage              *string    `json:"error_message,omitempty"`               // Error details if failed
	ErrorCode                 *string    `json:"error_code,omitempty"`                  // Error category (AI_SERVICE_ERROR, etc.)
	RetryCount                int        `gorm:"default:0" json:"retry_count"`          // How many times retried
	MaxRetries                int        `gorm:"default:3" json:"max_retries"`          // Maximum retry attempts
	Message                   *string    `json:"message,omitempty"`                     // User-friendly status message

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
	case "1_day":
		return 1
	case "3_days":
		return 3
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

// GetStatusMessage returns a user-friendly message based on status
func (cp *ContentPlan) GetStatusMessage() string {
	switch cp.Status {
	case "queued":
		return "Your plan is queued for generation"
	case "generating":
		if cp.PostsGenerated > 0 {
			return fmt.Sprintf("Generating post %d of %d...", cp.PostsGenerated, cp.PostsCount)
		}
		return "Starting content generation..."
	case "completed":
		return "Content plan completed successfully"
	case "failed":
		if cp.ErrorMessage != nil {
			return *cp.ErrorMessage
		}
		return "Content generation failed. Please try again."
	case "cancelled":
		return "Content plan generation was cancelled"
	default:
		return "Processing..."
	}
}

// EstimateDuration estimates generation time based on posts count
func (cp *ContentPlan) EstimateDuration() int {
	// Estimate ~4 seconds per post (can be adjusted based on actual metrics)
	avgSecondsPerPost := 4
	return cp.PostsCount * avgSecondsPerPost
}
