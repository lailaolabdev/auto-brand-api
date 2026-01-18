package models

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StringArray is a custom type for storing string arrays in JSONB
type StringArray []string

// Value implements the driver.Valuer interface for database writes
func (s StringArray) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

// Scan implements the sql.Scanner interface for database reads
func (s *StringArray) Scan(value interface{}) error {
	if value == nil {
		*s = nil
		return nil
	}
	return json.Unmarshal(value.([]byte), s)
}

// ConversationRole constants
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleSystem    = "system"
)

// ConversationType constants for what was generated/requested
const (
	ConvTypeTextOnly  = "text_only"
	ConvTypeImageOnly = "image_only"
	ConvTypeBoth      = "both"
)

// PostConversation stores the chat history for post regeneration
// This enables a conversational AI experience for content refinement
type PostConversation struct {
	ID     uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	PostID uuid.UUID `gorm:"type:uuid;not null;index" json:"post_id"`

	// Message content
	Role    string `gorm:"not null" json:"role"` // user, assistant, system
	Message string `gorm:"type:text;not null" json:"message"`

	// Reference images (for user messages) - URLs of images provided as visual guidance
	ReferenceImages StringArray `gorm:"type:jsonb" json:"reference_images,omitempty"`

	// What was requested/generated
	ConversationType string `gorm:"default:'text_only'" json:"conversation_type"` // text_only, image_only, both

	// Generated content (for assistant messages)
	GeneratedCaption  *string `gorm:"type:text" json:"generated_caption,omitempty"`
	GeneratedImageURL *string `json:"generated_image_url,omitempty"`

	// Quick action used (if any)
	QuickAction *string `json:"quick_action,omitempty"` // e.g., "add_price", "more_hashtags", "make_professional"

	// Metadata
	ProcessingTimeMs int       `json:"processing_time_ms,omitempty"` // How long AI took to respond
	CreatedAt        time.Time `json:"created_at"`

	// Relationships
	Post Post `gorm:"foreignKey:PostID;constraint:OnDelete:CASCADE" json:"post,omitempty"`
}

// BeforeCreate hook to generate UUID
func (pc *PostConversation) BeforeCreate(tx *gorm.DB) error {
	if pc.ID == uuid.Nil {
		pc.ID = uuid.New()
	}
	return nil
}

// QuickActionSuggestion represents a quick action button in the chat UI
type QuickActionSuggestion struct {
	ID          string `json:"id"`           // e.g., "add_price"
	Label       string `json:"label"`        // Display text
	LabelLao    string `json:"label_lao"`    // Lao translation
	Icon        string `json:"icon"`         // Emoji or icon name
	PromptHint  string `json:"prompt_hint"`  // What to send to AI
	AffectsText bool   `json:"affects_text"` // Will regenerate text
	AffectsImage bool  `json:"affects_image"` // Will regenerate image
}

// GetQuickActionSuggestions returns the default quick action suggestions
func GetQuickActionSuggestions() []QuickActionSuggestion {
	return []QuickActionSuggestion{
		{
			ID:          "add_price",
			Label:       "Add price",
			LabelLao:    "ເພີ່ມລາຄາ",
			Icon:        "💰",
			PromptHint:  "Please add the product price to the caption and image",
			AffectsText: true,
			AffectsImage: true,
		},
		{
			ID:          "more_hashtags",
			Label:       "More hashtags",
			LabelLao:    "ເພີ່ມ #hashtag",
			Icon:        "#️⃣",
			PromptHint:  "Add more relevant Lao hashtags",
			AffectsText: true,
			AffectsImage: false,
		},
		{
			ID:          "make_longer",
			Label:       "Make it longer",
			LabelLao:    "ເຮັດໃຫ້ຍາວຂຶ້ນ",
			Icon:        "📝",
			PromptHint:  "Make the caption longer with more details about the product benefits",
			AffectsText: true,
			AffectsImage: false,
		},
		{
			ID:          "add_promo",
			Label:       "Add promotion",
			LabelLao:    "ເພີ່ມໂປຣໂມຊັນ",
			Icon:        "🎁",
			PromptHint:  "Add a promotional message like free shipping or discount",
			AffectsText: true,
			AffectsImage: true,
		},
		{
			ID:          "make_professional",
			Label:       "More professional",
			LabelLao:    "ເປັນທາງການກວ່າ",
			Icon:        "💼",
			PromptHint:  "Make the content more professional and formal",
			AffectsText: true,
			AffectsImage: false,
		},
		{
			ID:          "add_cta",
			Label:       "Add call-to-action",
			LabelLao:    "ເພີ່ມຂໍ້ຄວາມເຊີນຊວນ",
			Icon:        "📣",
			PromptHint:  "Add a strong call-to-action to encourage customers to buy",
			AffectsText: true,
			AffectsImage: false,
		},
		{
			ID:          "change_style",
			Label:       "Change image style",
			LabelLao:    "ປ່ຽນແບບຮູບ",
			Icon:        "🎨",
			PromptHint:  "Generate a new image with different style or composition",
			AffectsText: false,
			AffectsImage: true,
		},
		{
			ID:          "add_text_overlay",
			Label:       "Add text to image",
			LabelLao:    "ເພີ່ມຂໍ້ຄວາມໃສ່ຮູບ",
			Icon:        "🔤",
			PromptHint:  "Add product name and price text overlay on the image",
			AffectsText: false,
			AffectsImage: true,
		},
	}
}

