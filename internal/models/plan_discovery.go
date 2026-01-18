package models

import (
	"time"

	"github.com/lib/pq"
	"gorm.io/datatypes"
)

// PlanPersona represents "Who are you?" options
// Supports 2-step selection: Top-level (Personal/Business) -> Specific sub-persona
type PlanPersona struct {
	ID           string         `json:"id" gorm:"primaryKey"`
	Emoji        string         `json:"emoji"`
	Title        string         `json:"title"`
	Subtitle     string         `json:"subtitle"`
	Description  string         `json:"description,omitempty"`
	ExampleIntro string         `json:"example_intro,omitempty" gorm:"column:example_intro"`
	ContentFocus pq.StringArray `json:"content_focus,omitempty" gorm:"type:text[]"`
	SortOrder    int            `json:"sort_order" gorm:"default:0"`
	IsActive     bool           `json:"is_active" gorm:"default:true"`
	// New fields for 2-step selection
	PersonaType  string         `json:"persona_type,omitempty" gorm:"column:persona_type;default:business"` // "personal" or "business"
	IsTopLevel   bool           `json:"is_top_level" gorm:"column:is_top_level;default:false"`              // true for Personal/Business top categories
	ParentID     *string        `json:"parent_id,omitempty" gorm:"column:parent_id"`                        // parent persona id (null for top-level)
	IconURL      *string        `json:"icon_url,omitempty" gorm:"column:icon_url"`                          // optional icon URL
	// Sub-personas (populated when fetching hierarchically)
	SubPersonas  []PlanPersona  `json:"sub_personas,omitempty" gorm:"-"`                                    // not in DB, populated by query
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

func (PlanPersona) TableName() string {
	return "plan_personas"
}

// PlanSuccessGoal represents "What would success look like?" options
type PlanSuccessGoal struct {
	ID                    string         `json:"id" gorm:"primaryKey"`
	Emoji                 string         `json:"emoji"`
	Title                 string         `json:"title"`
	Subtitle              string         `json:"subtitle"`
	Description           string         `json:"description,omitempty"`
	RecommendedFrequency  string         `json:"recommended_frequency,omitempty" gorm:"column:recommended_frequency"`
	RecommendedContentMix datatypes.JSON `json:"recommended_content_mix,omitempty" gorm:"column:recommended_content_mix"`
	SortOrder             int            `json:"sort_order" gorm:"default:0"`
	IsActive              bool           `json:"is_active" gorm:"default:true"`
	CreatedAt             time.Time      `json:"created_at"`
	UpdatedAt             time.Time      `json:"updated_at"`
}

func (PlanSuccessGoal) TableName() string {
	return "plan_success_goals"
}

// PlanComfortLevel represents camera comfort level options
type PlanComfortLevel struct {
	ID               string    `json:"id" gorm:"primaryKey"`
	Emoji            string    `json:"emoji"`
	Title            string    `json:"title"`
	Subtitle         string    `json:"subtitle"`
	ImageStyleHint   string    `json:"image_style_hint,omitempty" gorm:"column:image_style_hint"`
	ContentStyleHint string    `json:"content_style_hint,omitempty" gorm:"column:content_style_hint"`
	SortOrder        int       `json:"sort_order" gorm:"default:0"`
	IsActive         bool      `json:"is_active" gorm:"default:true"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (PlanComfortLevel) TableName() string {
	return "plan_comfort_levels"
}

// PlanVisualStyle represents visual style preference options
type PlanVisualStyle struct {
	ID              string         `json:"id" gorm:"primaryKey"`
	Emoji           string         `json:"emoji"`
	Title           string         `json:"title"`
	Subtitle        string         `json:"subtitle"`
	PreviewImageURL string         `json:"preview_image_url,omitempty" gorm:"column:preview_image_url"`
	ColorPalette    pq.StringArray `json:"color_palette,omitempty" gorm:"type:text[]"`
	ImagePromptHints string        `json:"image_prompt_hints,omitempty" gorm:"column:image_prompt_hints"`
	FontStyle       string         `json:"font_style,omitempty" gorm:"column:font_style"`
	SortOrder       int            `json:"sort_order" gorm:"default:0"`
	IsActive        bool           `json:"is_active" gorm:"default:true"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

func (PlanVisualStyle) TableName() string {
	return "plan_visual_styles"
}

// PlanPostingSchedule represents posting frequency options
type PlanPostingSchedule struct {
	ID          string         `json:"id" gorm:"primaryKey"`
	Title       string         `json:"title"`
	PostsPerDay int            `json:"posts_per_day" gorm:"column:posts_per_day"`
	PostingTimes pq.StringArray `json:"posting_times" gorm:"type:text[]"`
	BestFor     pq.StringArray `json:"best_for,omitempty" gorm:"type:text[]"`
	Description string         `json:"description,omitempty"`
	SortOrder   int            `json:"sort_order" gorm:"default:0"`
	IsActive    bool           `json:"is_active" gorm:"default:true"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

func (PlanPostingSchedule) TableName() string {
	return "plan_posting_schedules"
}

// PlanDiscoveryOptions bundles all options for the discovery flow
type PlanDiscoveryOptions struct {
	// 2-step persona selection: top-level categories with sub-personas
	TopLevelPersonas []PlanPersona         `json:"top_level_personas"` // Personal, Business (with sub_personas populated)
	Personas         []PlanPersona         `json:"personas"`           // All personas flat list (for backward compatibility)
	SuccessGoals     []PlanSuccessGoal     `json:"success_goals"`
	ComfortLevels    []PlanComfortLevel    `json:"comfort_levels"`
	VisualStyles     []PlanVisualStyle     `json:"visual_styles"`
	PostingSchedules []PlanPostingSchedule `json:"posting_schedules"`
	Industries       []Industry            `json:"industries"`
	BrandTones       []BrandTone           `json:"brand_tones"`
}

// PlanDiscoveryInput represents user's discovery flow input (basic)
type PlanDiscoveryInput struct {
	PersonaID      string `json:"persona_id"`
	UserIntro      string `json:"user_intro"`
	SuccessGoalID  string `json:"success_goal_id"`
	ComfortLevelID string `json:"comfort_level_id"`
	VisualStyleID  string `json:"visual_style_id"`
}

// PlanDiscoveryInputFull extends PlanDiscoveryInput with full asset context
// This allows AI to generate smarter strategies based on available assets
type PlanDiscoveryInputFull struct {
	// Basic discovery inputs
	PersonaID      string `json:"persona_id"`
	UserIntro      string `json:"user_intro"`
	SuccessGoalID  string `json:"success_goal_id"`
	ComfortLevelID string `json:"comfort_level_id"`
	VisualStyleID  string `json:"visual_style_id"`
	
	// Asset context - what the user has available
	HasProducts        bool          `json:"has_products"`
	ProductCount       int           `json:"product_count"`
	SelectedProductIDs []string      `json:"selected_product_ids,omitempty"`
	HasHostImages      bool          `json:"has_host_images"`
	HostImageCount     int           `json:"host_image_count"`
	HasLogo            bool          `json:"has_logo"`
	
	// Product details for AI context
	Products []ProductContextInfo `json:"products,omitempty"`
}

// ProductContextInfo provides product details for AI context
type ProductContextInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	ImageURL    string   `json:"image_url,omitempty"`
	Price       float64  `json:"price,omitempty"`
	Category    string   `json:"category,omitempty"`
}

// AssetContext provides information about available brand assets
// Used by AI to generate context-aware strategies and prompts
type AssetContext struct {
	HasProducts        bool                 `json:"has_products"`
	ProductCount       int                  `json:"product_count"`
	HasHostImages      bool                 `json:"has_host_images"`
	HostImageCount     int                  `json:"host_image_count"`
	HasLogo            bool                 `json:"has_logo"`
	Products           []ProductContextInfo `json:"products,omitempty"`
}

// AIGeneratedStrategy represents the AI-generated strategy
type AIGeneratedStrategy struct {
	ContentFocus    string            `json:"content_focus"`
	ContentMix      map[string]int    `json:"content_mix"`
	VisualStyle     string            `json:"visual_style"`
	PostingSchedule string            `json:"posting_schedule"`
	PostingTimes    []string          `json:"posting_times"`
	ToneOfVoice     string            `json:"tone_of_voice"`
	SampleTopics    []string          `json:"sample_topics"`
	ImageStyle      string            `json:"image_style"`
	Recommendations []string          `json:"recommendations"`
}
