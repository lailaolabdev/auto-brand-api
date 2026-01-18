package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PostType constants for different types of social media posts
const (
	PostTypeProductShowcase   = "product_showcase"
	PostTypePromotion         = "promotion"
	PostTypeLivestreamPreview = "livestream_preview"
	PostTypeLifestyle         = "lifestyle"
	PostTypeBeforeAfter       = "before_after"
	PostTypeTips              = "tips"
	PostTypeNewArrival        = "new_arrival"
)

// ProductCategory constants
const (
	CategoryBeauty      = "beauty"
	CategorySkincare    = "skincare"
	CategoryFashion     = "fashion"
	CategoryFood        = "food"
	CategoryElectronics = "electronics"
	CategoryHealth      = "health"
	CategoryHome        = "home"
	CategoryGeneral     = "general"
)

// Platform constants (defined in conversation.go: PlatformFacebook, PlatformInstagram, PlatformMessenger)
// Adding TikTok here as it's not defined elsewhere
const (
	PlatformTiktok = "tiktok"
)

// Language constants
const (
	LanguageLao     = "lao"
	LanguageThai    = "thai"
	LanguageEnglish = "english"
)

// Persona constants - Different content strategies
const (
	PersonaPersonalBrand  = "personal_brand"   // CEO, Founder, Expert - thought leadership
	PersonaProductSales   = "product_sales"    // Shop Owner, E-commerce - sell products
	PersonaContentCreator = "content_creator"  // Influencer - entertainment, tutorials
	PersonaLocalBusiness  = "local_business"   // Local shop/restaurant - community focus
	PersonaBusinessBrand  = "business_brand"   // B2B, Tech Company, Corporate - business identity (not personal face)
)

// PromptTemplate stores detailed templates for AI content generation
type PromptTemplate struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Name        string    `gorm:"not null" json:"name"`                 // Human-readable template name
	Description string    `json:"description"`                          // Template description
	Category    string    `gorm:"not null;index" json:"category"`       // beauty, skincare, fashion, food, etc.
	Platform    string    `gorm:"not null;index" json:"platform"`       // facebook, instagram, tiktok
	PostType    string    `gorm:"not null;index" json:"post_type"`      // product_showcase, promotion, livestream, etc.
	Language    string    `gorm:"not null;default:'lao'" json:"language"` // lao, thai, english
	
	// Persona-specific targeting (NEW: for persona-aware content generation)
	PersonaID   string    `gorm:"index" json:"persona_id"`              // personal_brand, product_sales, content_creator, local_business

	// Text Generation Template
	TextPromptTemplate string `gorm:"type:text" json:"text_prompt_template"` // Template for generating caption text
	TextTone           string `json:"text_tone"`                             // friendly, professional, luxurious
	TextStyle          string `json:"text_style"`                            // storytelling, benefits-focused, lifestyle
	
	// Image Generation Template
	ImagePromptTemplate string         `gorm:"type:text" json:"image_prompt_template"` // Template for generating image
	ImageStyle          string         `json:"image_style"`                            // product-shot, lifestyle, flat-lay
	Lighting            string         `json:"lighting"`                               // soft natural, studio, golden hour
	Background          string         `json:"background"`                             // minimal white, lifestyle scene
	Composition         string         `json:"composition"`                            // centered, rule-of-thirds
	NegativePrompts     datatypes.JSON `gorm:"type:jsonb" json:"negative_prompts"`     // Things to avoid in generation

	// Platform-specific UI elements (for livestream mockups, etc.)
	UIOverlayElements datatypes.JSON `gorm:"type:jsonb" json:"ui_overlay_elements"` // Platform UI elements to include

	// Lao-specific settings
	LaoExpressions  datatypes.JSON `gorm:"type:jsonb" json:"lao_expressions"`   // Common Lao phrases to include
	AvoidPatterns   datatypes.JSON `gorm:"type:jsonb" json:"avoid_patterns"`    // AI-sounding patterns to avoid
	
	// Template metadata
	IsActive   bool `gorm:"default:true" json:"is_active"`
	IsDefault  bool `gorm:"default:false" json:"is_default"` // Default template for category
	SortOrder  int  `gorm:"default:0" json:"sort_order"`
	UsageCount int  `gorm:"default:0" json:"usage_count"`    // Track template popularity
	
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BeforeCreate hook to generate UUID
func (p *PromptTemplate) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

// GetNegativePrompts returns the negative prompts as a string slice
func (p *PromptTemplate) GetNegativePrompts() []string {
	var prompts []string
	if p.NegativePrompts != nil {
		_ = p.NegativePrompts.Scan(&prompts)
	}
	if len(prompts) == 0 {
		// Default negative prompts
		return []string{
			"cartoon", "illustration", "CGI", "3D render",
			"artificial looking", "plastic texture", "distorted",
			"blurry", "low quality", "watermark", "text overlay",
		}
	}
	return prompts
}

// GetLaoExpressions returns Lao expressions as a string slice
func (p *PromptTemplate) GetLaoExpressions() []string {
	var expressions []string
	if p.LaoExpressions != nil {
		_ = p.LaoExpressions.Scan(&expressions)
	}
	return expressions
}

// GetUIOverlayElements returns UI overlay elements as a map
func (p *PromptTemplate) GetUIOverlayElements() map[string]interface{} {
	var elements map[string]interface{}
	if p.UIOverlayElements != nil {
		_ = p.UIOverlayElements.Scan(&elements)
	}
	return elements
}

// HostImage represents a presenter/host image for a brand
type HostImage struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID     uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	Name        string    `json:"name"`               // Host/presenter name
	ImageURL    string    `gorm:"not null" json:"image_url"` // S3 URL of the image
	ImageType   string    `gorm:"default:'presenter'" json:"image_type"` // presenter, model, influencer
	Description string    `json:"description"`        // Description of the person
	Gender      string    `json:"gender"`             // male, female, other
	AgeRange    string    `json:"age_range"`          // young, adult, middle-aged
	IsDefault   bool      `gorm:"default:false" json:"is_default"` // Default host for the brand
	IsActive    bool      `gorm:"default:true" json:"is_active"`
	
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
}

// BeforeCreate hook to generate UUID
func (h *HostImage) BeforeCreate(tx *gorm.DB) error {
	if h.ID == uuid.Nil {
		h.ID = uuid.New()
	}
	return nil
}

// CategoryMapping maps product categories to template categories
var CategoryMapping = map[string]string{
	// Beauty related
	"cosmetics":    CategoryBeauty,
	"makeup":       CategoryBeauty,
	"lipstick":     CategoryBeauty,
	"foundation":   CategoryBeauty,
	"nail_polish":  CategoryBeauty,
	"perfume":      CategoryBeauty,
	
	// Skincare related
	"skincare":     CategorySkincare,
	"moisturizer":  CategorySkincare,
	"serum":        CategorySkincare,
	"sunscreen":    CategorySkincare,
	"cleanser":     CategorySkincare,
	"toner":        CategorySkincare,
	"cream":        CategorySkincare,
	
	// Fashion related
	"fashion":      CategoryFashion,
	"clothing":     CategoryFashion,
	"shirt":        CategoryFashion,
	"dress":        CategoryFashion,
	"pants":        CategoryFashion,
	"shoes":        CategoryFashion,
	"bags":         CategoryFashion,
	"accessories":  CategoryFashion,
	"jewelry":      CategoryFashion,
	
	// Food related
	"food":         CategoryFood,
	"restaurant":   CategoryFood,
	"cafe":         CategoryFood,
	"bakery":       CategoryFood,
	"beverage":     CategoryFood,
	"snacks":       CategoryFood,
	
	// Electronics
	"electronics":  CategoryElectronics,
	"phone":        CategoryElectronics,
	"gadgets":      CategoryElectronics,
	"computers":    CategoryElectronics,
	
	// Health
	"health":       CategoryHealth,
	"supplements":  CategoryHealth,
	"vitamins":     CategoryHealth,
	"medical":      CategoryHealth,
	
	// Home
	"home":         CategoryHome,
	"furniture":    CategoryHome,
	"decor":        CategoryHome,
	"appliances":   CategoryHome,
}

// DetectCategory detects the template category from product/brand info
func DetectCategory(industry, productCategory string) string {
	// Check product category first
	if productCategory != "" {
		if cat, ok := CategoryMapping[productCategory]; ok {
			return cat
		}
	}
	
	// Check industry
	if industry != "" {
		if cat, ok := CategoryMapping[industry]; ok {
			return cat
		}
	}
	
	return CategoryGeneral
}

