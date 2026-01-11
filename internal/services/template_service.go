package services

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TemplateService handles prompt template loading and filling
type TemplateService struct {
	db *gorm.DB
}

// NewTemplateService creates a new template service
func NewTemplateService(db *gorm.DB) *TemplateService {
	return &TemplateService{db: db}
}

// TemplateContext contains all the dynamic data to fill into templates
type TemplateContext struct {
	// Brand info
	BrandName   string
	BrandTone   string
	BrandLogoURL string
	Industry    string

	// Product info
	ProductName     string
	ProductPrice    string
	ProductDesc     string
	ProductImageURL string
	ProductCategory string

	// Host/Presenter info
	HostName     string
	HostImageURL string
	HostGender   string

	// Post context
	PromoText    string
	Goals        []string
	Theme        string
	Platform     string
	PostType     string

	// Lao-specific
	Language string
}

// FilledTemplate represents a template filled with dynamic data
type FilledTemplate struct {
	TextPrompt       string   // Ready-to-use text generation prompt
	ImagePrompt      string   // Ready-to-use image generation prompt
	NegativePrompts  []string // Negative prompts for image generation
	LaoExpressions   []string // Lao expressions to include
	ImageStyle       string
	Lighting         string
	Background       string
	IncludeHost      bool
	HostImageURL     string
	ProductImageURL  string
}

// GetTemplate finds the best matching template for the given criteria
func (s *TemplateService) GetTemplate(ctx context.Context, category, platform, postType, language string) (*models.PromptTemplate, error) {
	var template models.PromptTemplate

	// Try exact match first
	err := s.db.Where(
		"category = ? AND platform = ? AND post_type = ? AND language = ? AND is_active = true",
		category, platform, postType, language,
	).First(&template).Error

	if err == nil {
		return &template, nil
	}

	// Try category + platform match (any post type)
	err = s.db.Where(
		"category = ? AND platform = ? AND language = ? AND is_active = true AND is_default = true",
		category, platform, language,
	).First(&template).Error

	if err == nil {
		return &template, nil
	}

	// Try general category fallback
	err = s.db.Where(
		"category = 'general' AND platform = ? AND language = ? AND is_active = true",
		platform, language,
	).First(&template).Error

	if err == nil {
		return &template, nil
	}

	// Return nil if no template found (will use default prompts)
	log.Printf("⚠️ [TEMPLATE] No template found for category=%s, platform=%s, postType=%s, language=%s",
		category, platform, postType, language)
	return nil, nil
}

// FillTemplate fills a template with dynamic context data
func (s *TemplateService) FillTemplate(template *models.PromptTemplate, ctx *TemplateContext) *FilledTemplate {
	if template == nil {
		// Return default prompts if no template
		return s.getDefaultFilledTemplate(ctx)
	}

	// Fill text prompt
	textPrompt := s.fillPlaceholders(template.TextPromptTemplate, ctx)
	
	// Fill image prompt
	imagePrompt := s.fillPlaceholders(template.ImagePromptTemplate, ctx)

	// Get Lao expressions
	laoExpressions := template.GetLaoExpressions()
	
	// Determine if host should be included
	includeHost := strings.Contains(template.ImagePromptTemplate, "{host_") || 
		strings.Contains(template.PostType, "livestream")

	return &FilledTemplate{
		TextPrompt:      textPrompt,
		ImagePrompt:     imagePrompt,
		NegativePrompts: template.GetNegativePrompts(),
		LaoExpressions:  laoExpressions,
		ImageStyle:      template.ImageStyle,
		Lighting:        template.Lighting,
		Background:      template.Background,
		IncludeHost:     includeHost,
		HostImageURL:    ctx.HostImageURL,
		ProductImageURL: ctx.ProductImageURL,
	}
}

// fillPlaceholders replaces all placeholders in the template
func (s *TemplateService) fillPlaceholders(template string, ctx *TemplateContext) string {
	if template == "" {
		return ""
	}

	replacements := map[string]string{
		"{brand_name}":        ctx.BrandName,
		"{brand_tone}":        ctx.BrandTone,
		"{brand_logo_url}":    ctx.BrandLogoURL,
		"{industry}":          ctx.Industry,
		"{product_name}":      ctx.ProductName,
		"{product_price}":     ctx.ProductPrice,
		"{product_desc}":      ctx.ProductDesc,
		"{product_image_url}": ctx.ProductImageURL,
		"{product_category}":  ctx.ProductCategory,
		"{host_name}":         ctx.HostName,
		"{host_image_url}":    ctx.HostImageURL,
		"{host_gender}":       ctx.HostGender,
		"{promo_text}":        ctx.PromoText,
		"{theme}":             ctx.Theme,
		"{platform}":          ctx.Platform,
		"{post_type}":         ctx.PostType,
		"{language}":          ctx.Language,
	}

	result := template
	for placeholder, value := range replacements {
		if value != "" {
			result = strings.ReplaceAll(result, placeholder, value)
		} else {
			// Remove empty placeholders
			result = strings.ReplaceAll(result, placeholder, "")
		}
	}

	// Handle goals array
	if len(ctx.Goals) > 0 {
		goalsStr := strings.Join(ctx.Goals, ", ")
		result = strings.ReplaceAll(result, "{goals}", goalsStr)
	} else {
		result = strings.ReplaceAll(result, "{goals}", "")
	}

	// Clean up any remaining placeholders
	result = strings.TrimSpace(result)
	
	return result
}

// getDefaultFilledTemplate returns default prompts when no template exists
func (s *TemplateService) getDefaultFilledTemplate(ctx *TemplateContext) *FilledTemplate {
	// Build default Lao text prompt
	textPrompt := fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາໂຊຊຽວມີເດຍມືອາຊີບສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນແບຣນ:
- ຊື່ແບຣນ: %s
- ອຸດສາຫະກຳ: %s
- ນ້ຳສຽງ: %s

ສິນຄ້າ:
- ຊື່ສິນຄ້າ: %s
- ລາຄາ: %s
- ລາຍລະອຽດ: %s

ຫົວຂໍ້ເນື້ອຫາ: %s
ເປົ້າໝາຍ: %s
ແພລດຟອມ: %s

ໜ້າວຽກ:
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບໂພສໂຊຊຽວມີເດຍ.
- ຂຽນເປັນພາສາລາວແທ້ໆ ເປັນທຳມະຊາດ
- ໃສ່ emoji 2-3 ອັນ ທີ່ກ່ຽວຂ້ອງ
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ
- ຫຼີກເວັ້ນການຂຽນທີ່ເບິ່ງຄື AI
- ຂຽນໃຫ້ດຶງດູດ ແລະ ເໝາະກັບຄົນລາວ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
		ctx.BrandName,
		ctx.Industry,
		ctx.BrandTone,
		ctx.ProductName,
		ctx.ProductPrice,
		ctx.ProductDesc,
		ctx.Theme,
		strings.Join(ctx.Goals, ", "),
		ctx.Platform,
	)

	// Build default image prompt
	imagePrompt := fmt.Sprintf(`Professional product photography for social media marketing in Laos.

Product: %s
Brand: %s
Style: Clean, modern, professional
Platform: %s

Scene description:
- High-quality product shot
- Clean background with subtle gradient
- Professional studio lighting
- Product placed prominently in frame
- Modern, appealing composition
- Suitable for Lao market

Technical specifications:
- High resolution (1080x1080)
- Sharp focus on product
- Vibrant but natural colors
- Professional commercial photography style`,
		ctx.ProductName,
		ctx.BrandName,
		ctx.Platform,
	)

	return &FilledTemplate{
		TextPrompt:  textPrompt,
		ImagePrompt: imagePrompt,
		NegativePrompts: []string{
			"cartoon", "illustration", "CGI", "3D render",
			"artificial looking", "plastic texture", "blurry",
			"low quality", "watermark", "text overlay",
		},
		LaoExpressions: []string{
			"ງາມຫຼາຍ", "ຄຸນນະພາບດີ", "ລາຄາພິເສດ", "ຂາຍດີ",
		},
		ImageStyle:      "product photography",
		Lighting:        "studio lighting",
		Background:      "clean gradient",
		IncludeHost:     false,
		ProductImageURL: ctx.ProductImageURL,
	}
}

// GetDefaultHostImage gets the default host image for a brand
func (s *TemplateService) GetDefaultHostImage(ctx context.Context, brandID uuid.UUID) (*models.HostImage, error) {
	var hostImage models.HostImage
	err := s.db.Where("brand_id = ? AND is_default = true AND is_active = true", brandID).First(&hostImage).Error
	if err != nil {
		// Try any active host image
		err = s.db.Where("brand_id = ? AND is_active = true", brandID).First(&hostImage).Error
		if err != nil {
			return nil, err
		}
	}
	return &hostImage, nil
}

// ListTemplates lists all available templates with optional filtering
func (s *TemplateService) ListTemplates(ctx context.Context, category, platform, language string) ([]models.PromptTemplate, error) {
	var templates []models.PromptTemplate
	
	query := s.db.Where("is_active = true")
	
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if platform != "" {
		query = query.Where("platform = ?", platform)
	}
	if language != "" {
		query = query.Where("language = ?", language)
	}

	err := query.Order("sort_order ASC, category ASC, platform ASC").Find(&templates).Error
	return templates, err
}

// IncrementUsageCount increments the usage count for a template
func (s *TemplateService) IncrementUsageCount(templateID uuid.UUID) {
	s.db.Model(&models.PromptTemplate{}).Where("id = ?", templateID).
		Update("usage_count", gorm.Expr("usage_count + 1"))
}

// DetectCategoryFromProducts detects the best category from a list of products
func (s *TemplateService) DetectCategoryFromProducts(products []models.Product, industry string) string {
	categoryCount := make(map[string]int)

	for _, product := range products {
		if product.Category != nil && *product.Category != "" {
			cat := models.DetectCategory("", *product.Category)
			categoryCount[cat]++
		}
	}

	// Find most common category
	maxCount := 0
	bestCategory := models.CategoryGeneral
	for cat, count := range categoryCount {
		if count > maxCount {
			maxCount = count
			bestCategory = cat
		}
	}

	// If no product categories, try industry
	if bestCategory == models.CategoryGeneral && industry != "" {
		bestCategory = models.DetectCategory(industry, "")
	}

	return bestCategory
}

