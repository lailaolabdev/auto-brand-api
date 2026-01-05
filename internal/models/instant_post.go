package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InstantPostStatus represents the status of an instant post session
type InstantPostStatus string

const (
	InstantPostStatusGenerating InstantPostStatus = "generating"
	InstantPostStatusReady      InstantPostStatus = "ready"
	InstantPostStatusPublishing InstantPostStatus = "publishing"
	InstantPostStatusPublished  InstantPostStatus = "published"
	InstantPostStatusFailed     InstantPostStatus = "failed"
)

// InstantPostSession represents a quick/instant post session
// This allows users to test AI content generation and post immediately
type InstantPostSession struct {
	ID      uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	UserID  uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"`

	// User's original prompt/request
	UserPrompt string `gorm:"type:text;not null" json:"user_prompt"`

	// Target platform (facebook, instagram, tiktok)
	Platform string `gorm:"type:varchar(30);not null" json:"platform"`

	// AI Generated Content
	GeneratedText     string  `gorm:"type:text" json:"generated_text"`
	GeneratedHashtags string  `gorm:"type:text" json:"generated_hashtags"` // JSON array of hashtags
	ImageDescription  string  `gorm:"type:text" json:"image_description"`  // Description used for image generation
	ImageURL          *string `gorm:"type:varchar(500)" json:"image_url"`  // Primary image URL (for backward compat)
	ImageURLs         string  `gorm:"type:text" json:"image_urls"`         // JSON array of image URLs (max 3)

	// Final content (after user edits)
	FinalText string `gorm:"type:text" json:"final_text"`

	// Status tracking
	Status InstantPostStatus `gorm:"type:varchar(30);default:'generating';index" json:"status"`

	// Social connection used for posting
	SocialConnectionID *uuid.UUID `gorm:"type:uuid;index" json:"social_connection_id,omitempty"`

	// Publishing details
	ExternalPostID *string    `gorm:"type:varchar(255)" json:"external_post_id,omitempty"`
	PostURL        *string    `gorm:"type:varchar(500)" json:"post_url,omitempty"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`

	// Error tracking
	ErrorMessage *string `gorm:"type:text" json:"error_message,omitempty"`

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand            BrandProfile      `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
	User             User              `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
	SocialConnection *SocialConnection `gorm:"foreignKey:SocialConnectionID" json:"social_connection,omitempty"`
}

// TableName specifies the table name
func (InstantPostSession) TableName() string {
	return "instant_post_sessions"
}

// BeforeCreate hook to generate UUID
func (s *InstantPostSession) BeforeCreate(tx *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}

// IsEditable returns true if the session can still be edited
func (s *InstantPostSession) IsEditable() bool {
	return s.Status == InstantPostStatusReady
}

// IsPublishable returns true if the session can be published
func (s *InstantPostSession) IsPublishable() bool {
	hasImages := (s.ImageURL != nil && *s.ImageURL != "") || (s.ImageURLs != "" && s.ImageURLs != "[]")
	return s.Status == InstantPostStatusReady && hasImages
}

// GetImageURLs returns the list of image URLs
func (s *InstantPostSession) GetImageURLs() []string {
	if s.ImageURLs != "" && s.ImageURLs != "[]" {
		// Parse JSON array
		var urls []string
		if err := json.Unmarshal([]byte(s.ImageURLs), &urls); err == nil {
			return urls
		}
	}
	// Fallback to single image URL
	if s.ImageURL != nil && *s.ImageURL != "" {
		return []string{*s.ImageURL}
	}
	return []string{}
}

// MarkAsReady marks the session as ready for review
func (s *InstantPostSession) MarkAsReady() {
	s.Status = InstantPostStatusReady
}

// MarkAsPublishing marks the session as currently publishing
func (s *InstantPostSession) MarkAsPublishing() {
	s.Status = InstantPostStatusPublishing
}

// MarkAsPublished marks the session as published
func (s *InstantPostSession) MarkAsPublished(externalPostID, postURL string) {
	s.Status = InstantPostStatusPublished
	s.ExternalPostID = &externalPostID
	s.PostURL = &postURL
	now := time.Now()
	s.PublishedAt = &now
}

// MarkAsFailed marks the session as failed
func (s *InstantPostSession) MarkAsFailed(errorMessage string) {
	s.Status = InstantPostStatusFailed
	s.ErrorMessage = &errorMessage
}

// GetFinalText returns the final text (user edited) or generated text
func (s *InstantPostSession) GetFinalText() string {
	if s.FinalText != "" {
		return s.FinalText
	}
	return s.GeneratedText
}
