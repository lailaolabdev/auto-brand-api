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
	
	// Discovery Flow Context (for persona-aware prompts)
	PersonaID       string // personal_brand, product_sales, content_creator, local_business
	UserIntro       string // User's self-description
	SuccessGoalID   string // brand_awareness, drive_sales, build_authority, business_growth
	ComfortLevelID  string // love_camera, sometimes, behind_scenes
	VisualStyleID   string // clean_professional, bold_colorful, etc.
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
// WORLD-STANDARD: Persona-first lookup ensures content matches user's content strategy
func (s *TemplateService) GetTemplate(ctx context.Context, category, platform, postType, language string) (*models.PromptTemplate, error) {
	// Legacy method - use GetTemplateWithPersona for persona-aware lookup
	return s.GetTemplateWithPersona(ctx, category, platform, postType, language, "")
}

// GetTemplateWithPersona finds the best matching template with PERSONA PRIORITY
// Query order (most specific to least specific):
// 1. Exact persona + category + platform + language match
// 2. Persona + general category match  
// 3. Non-persona category match (backward compatibility)
// 4. Return nil → use hardcoded persona-aware defaults
func (s *TemplateService) GetTemplateWithPersona(ctx context.Context, category, platform, postType, language, personaID string) (*models.PromptTemplate, error) {
	var template models.PromptTemplate

	// ============================================================
	// PRIORITY 1: Persona-specific template (HIGHEST PRIORITY)
	// This ensures personal_brand users get thought leadership prompts,
	// not product sales prompts
	// ============================================================
	if personaID != "" {
		log.Printf("🎭 [TEMPLATE] Looking for persona-specific template: persona=%s, platform=%s, language=%s", 
			personaID, platform, language)
		
		// Try exact persona + category match
		err := s.db.Where(
			"persona_id = ? AND category = ? AND platform = ? AND language = ? AND is_active = true",
			personaID, category, platform, language,
		).First(&template).Error
		
		if err == nil {
			log.Printf("✅ [TEMPLATE] Found persona-specific template: %s (persona=%s)", template.Name, personaID)
			return &template, nil
		}
		
		// Try persona + general category (any post type)
		err = s.db.Where(
			"persona_id = ? AND category = 'general' AND platform = ? AND language = ? AND is_active = true",
			personaID, platform, language,
		).First(&template).Error
		
		if err == nil {
			log.Printf("✅ [TEMPLATE] Found persona general template: %s (persona=%s)", template.Name, personaID)
			return &template, nil
		}
		
		// Try persona with any category (just match persona + platform + language)
		err = s.db.Where(
			"persona_id = ? AND platform = ? AND language = ? AND is_active = true",
			personaID, platform, language,
		).First(&template).Error
		
		if err == nil {
			log.Printf("✅ [TEMPLATE] Found persona template (any category): %s (persona=%s)", template.Name, personaID)
			return &template, nil
		}
		
		log.Printf("🎭 [TEMPLATE] No persona-specific template found for persona=%s, will use persona-aware defaults", personaID)
	}

	// ============================================================
	// PRIORITY 2: Non-persona templates (backward compatibility)
	// Only used when personaID is empty or no persona template exists
	// ============================================================
	
	// Try exact category + platform + postType match (no persona)
	err := s.db.Where(
		"(persona_id IS NULL OR persona_id = '') AND category = ? AND platform = ? AND post_type = ? AND language = ? AND is_active = true",
		category, platform, postType, language,
	).First(&template).Error

	if err == nil {
		log.Printf("📝 [TEMPLATE] Found non-persona template: %s", template.Name)
		return &template, nil
	}

	// Try category + platform match (any post type, no persona)
	err = s.db.Where(
		"(persona_id IS NULL OR persona_id = '') AND category = ? AND platform = ? AND language = ? AND is_active = true AND is_default = true",
		category, platform, language,
	).First(&template).Error

	if err == nil {
		log.Printf("📝 [TEMPLATE] Found non-persona default template: %s", template.Name)
		return &template, nil
	}

	// Try general category fallback (no persona)
	err = s.db.Where(
		"(persona_id IS NULL OR persona_id = '') AND category = 'general' AND platform = ? AND language = ? AND is_active = true",
		platform, language,
	).First(&template).Error

	if err == nil {
		log.Printf("📝 [TEMPLATE] Found general fallback template: %s", template.Name)
		return &template, nil
	}

	// ============================================================
	// PRIORITY 3: Return nil → FillTemplate will use persona-aware defaults
	// This is intentional: persona-aware defaults in getDefaultFilledTemplate()
	// are better than non-persona database templates
	// ============================================================
	log.Printf("⚠️ [TEMPLATE] No template found - will use persona-aware defaults (persona=%s, category=%s, platform=%s)",
		personaID, category, platform)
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
// PERSONA-AWARE: Different prompts for different content strategies
func (s *TemplateService) getDefaultFilledTemplate(ctx *TemplateContext) *FilledTemplate {
	var textPrompt, imagePrompt string
	var includeHost bool
	var imageStyle, background string

	log.Printf("🎭 [TEMPLATE_SERVICE] getDefaultFilledTemplate - PersonaID: '%s' (len: %d)", ctx.PersonaID, len(ctx.PersonaID))

	switch ctx.PersonaID {
	case "personal_brand":
		log.Printf("✅ [TEMPLATE_SERVICE] Using PERSONAL_BRAND prompts")
		textPrompt, imagePrompt, includeHost, imageStyle, background = s.getPersonalBrandPrompts(ctx)
	case "content_creator":
		log.Printf("✅ [TEMPLATE_SERVICE] Using CONTENT_CREATOR prompts")
		textPrompt, imagePrompt, includeHost, imageStyle, background = s.getContentCreatorPrompts(ctx)
	case "local_business":
		log.Printf("✅ [TEMPLATE_SERVICE] Using LOCAL_BUSINESS prompts")
		textPrompt, imagePrompt, includeHost, imageStyle, background = s.getLocalBusinessPrompts(ctx)
	case "product_sales":
		log.Printf("✅ [TEMPLATE_SERVICE] Using PRODUCT_SALES prompts")
		textPrompt, imagePrompt, includeHost, imageStyle, background = s.getProductSalesPrompts(ctx)
	default:
		// Fallback to product-focused for unknown personas
		log.Printf("⚠️ [TEMPLATE_SERVICE] Unknown persona '%s', falling back to PRODUCT_SALES prompts", ctx.PersonaID)
		textPrompt, imagePrompt, includeHost, imageStyle, background = s.getProductSalesPrompts(ctx)
	}

	return &FilledTemplate{
		TextPrompt:  textPrompt,
		ImagePrompt: imagePrompt,
		NegativePrompts: []string{
			"cartoon", "illustration", "CGI", "3D render",
			"artificial looking", "plastic texture", "blurry",
			"low quality", "watermark", "text overlay",
		},
		LaoExpressions: s.getLaoExpressionsForPersona(ctx.PersonaID),
		ImageStyle:     imageStyle,
		Lighting:       "professional lighting",
		Background:     background,
		IncludeHost:    includeHost,
		HostImageURL:   ctx.HostImageURL,
		ProductImageURL: ctx.ProductImageURL,
	}
}

// ============================================================
// PERSONA 1: PERSONAL BRAND (CEO, Founder, Expert)
// Focus: Thought leadership, expertise, personal journey
// ============================================================
func (s *TemplateService) getPersonalBrandPrompts(ctx *TemplateContext) (textPrompt, imagePrompt string, includeHost bool, imageStyle, background string) {
	userIntro := ctx.UserIntro
	if userIntro == "" {
		userIntro = fmt.Sprintf("ຜູ້ນຳໃນ %s", ctx.Industry)
	}

	textPrompt = fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາ Personal Branding ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

===== ຂໍ້ມູນບຸກຄົນ =====
- ຊື່/ແບຣນ: %s
- ອຸດສາຫະກຳ: %s
- ແນະນຳຕົວເອງ: %s
- ເປົ້າໝາຍ: ສ້າງ Personal Brand ໃຫ້ເປັນທີ່ຮູ້ຈັກ

===== ຫົວຂໍ້ເນື້ອຫາ: %s =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບ Personal Branding Post.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຄວາມຊ່ຽວຊານ ແລະ ປະສົບການ
2. ✅ ແບ່ງປັນຄວາມຮູ້ ແລະ ຄຳແນະນຳ
3. ✅ ເລົ່າເລື່ອງສ່ວນຕົວ ຫຼື ບົດຮຽນ
4. ✅ ສ້າງຄວາມໄວ້ວາງໃຈ ແລະ ຄວາມໜ້າເຊື່ອຖື
5. ❌ ບໍ່ຂາຍສິນຄ້າ ຫຼື ໂປໂມຊັ່ນ
6. ❌ ບໍ່ເອົາສິນຄ້າມາໂຄສະນາ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 2-3 ອັນ ທີ່ເໝາະສົມ
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ ກ່ຽວກັບ personal brand, ຄວາມຊ່ຽວຊານ
- ຂຽນໃຫ້ເປັນທຳມະຊາດ ຄືກັບຄົນເວົ້າ
- ສ້າງຄວາມຮູ້ສຶກເປັນຜູ້ນຳທີ່ໜ້າຕິດຕາມ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
		ctx.BrandName,
		ctx.Industry,
		userIntro,
		ctx.Theme,
	)

	// Image prompt for personal brand - focus on the person, not products
	imagePrompt = fmt.Sprintf(`Professional personal branding photography for social media in Laos.

===== SUBJECT =====
- A confident professional %s leader
- Industry: %s
- Mood: Authoritative, approachable, inspiring

===== SCENE =====
- Professional portrait or lifestyle shot
- The person is the focus (NOT products)
- Modern office, conference, or inspirational setting
- Body language shows confidence and expertise

===== STYLE =====
- High-end professional photography
- Clean, modern aesthetic
- Warm, inviting lighting
- Background: modern workspace or neutral gradient
- Colors: professional but approachable

===== TECHNICAL =====
- High resolution (1080x1080)
- Sharp focus on face/person
- Professional lighting
- Social media optimized

DO NOT include: products, price tags, promotional text, sales messaging`,
		ctx.HostGender,
		ctx.Industry,
	)

	includeHost = true
	imageStyle = "professional portrait photography"
	background = "modern workspace"
	return
}

// ============================================================
// PERSONA 2: PRODUCT SALES (Shop Owner, E-commerce)
// Focus: Products, features, benefits, promotions
// ============================================================
func (s *TemplateService) getProductSalesPrompts(ctx *TemplateContext) (textPrompt, imagePrompt string, includeHost bool, imageStyle, background string) {
	textPrompt = fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາຂາຍສິນຄ້າມືອາຊີບສຳລັບຕະຫຼາດລາວ.

===== ຂໍ້ມູນແບຣນ =====
- ຊື່ແບຣນ: %s
- ອຸດສາຫະກຳ: %s

===== ຂໍ້ມູນສິນຄ້າ =====
- ຊື່ສິນຄ້າ: %s
- ລາຄາ: %s
- ລາຍລະອຽດ: %s
- ໝວດໝູ່: %s

===== ຫົວຂໍ້ເນື້ອຫາ: %s =====
===== ເປົ້າໝາຍ: %s =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວເພື່ອຂາຍສິນຄ້າ.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຈຸດເດັ່ນ ແລະ ປະໂຫຍດຂອງສິນຄ້າ
2. ✅ ໃສ່ລາຄາ ແລະ ໂປໂມຊັ່ນ (ຖ້າມີ)
3. ✅ ບອກວິທີການສັ່ງຊື້ ຫຼື ຕິດຕໍ່
4. ✅ ສ້າງຄວາມຮູ້ສຶກຢາກຊື້
5. ✅ ໃຊ້ຄຳທີ່ດຶງດູດຄວາມສົນໃຈ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 3-4 ອັນ ທີ່ກ່ຽວກັບສິນຄ້າ ແລະ ການຂາຍ
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ ກ່ຽວກັບສິນຄ້າ
- ຂຽນໃຫ້ດຶງດູດ ແລະ ກະຕຸ້ນໃຫ້ຊື້

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
		ctx.BrandName,
		ctx.Industry,
		ctx.ProductName,
		ctx.ProductPrice,
		ctx.ProductDesc,
		ctx.ProductCategory,
		ctx.Theme,
		strings.Join(ctx.Goals, ", "),
	)

	imagePrompt = fmt.Sprintf(`Professional product photography for e-commerce/sales in Laos.

===== PRODUCT =====
- Product: %s
- Brand: %s
- Price: %s

===== SCENE =====
- Hero product shot
- Product is the main focus
- Clean, professional backdrop
- Props that enhance the product appeal

===== STYLE =====
- Commercial product photography
- Eye-catching, sales-focused
- Vibrant, attractive colors
- Professional studio lighting
- May include price badge or promo text

===== TECHNICAL =====
- High resolution (1080x1080)
- Sharp focus on product
- Professional lighting
- E-commerce optimized`,
		ctx.ProductName,
		ctx.BrandName,
		ctx.ProductPrice,
	)

	includeHost = false
	imageStyle = "product photography"
	background = "clean studio"
	return
}

// ============================================================
// PERSONA 3: CONTENT CREATOR (Influencer, Blogger)
// Focus: Engagement, entertainment, trending, audience growth
// ============================================================
func (s *TemplateService) getContentCreatorPrompts(ctx *TemplateContext) (textPrompt, imagePrompt string, includeHost bool, imageStyle, background string) {
	userIntro := ctx.UserIntro
	if userIntro == "" {
		userIntro = "ນັກສ້າງເນື້ອຫາ"
	}

	textPrompt = fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາໂຊຊຽວມີເດຍ (Content Creator) ສຳລັບຕະຫຼາດລາວ.

===== ຂໍ້ມູນ Creator =====
- ຊື່/ແບຣນ: %s
- ແນະນຳຕົວເອງ: %s
- ເປົ້າໝາຍ: ສ້າງ Followers ແລະ Engagement

===== ຫົວຂໍ້ເນື້ອຫາ: %s =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວແບບ Content Creator ທີ່ດຶງດູດ.

ຄຳແນະນຳ:
1. ✅ ຂຽນແບບເປັນກັນເອງ ສະໜິດສະໜົມ
2. ✅ ໃຊ້ພາສາທັນສະໄໝ ແລະ trending
3. ✅ ຕັ້ງຄຳຖາມໃຫ້ຄົນ comment
4. ✅ ສ້າງເນື້ອຫາທີ່ share ໄດ້ງ່າຍ
5. ✅ ໃຊ້ humor ຫຼື ເລື່ອງທີ່ relatable
6. ❌ ບໍ່ຂາຍສິນຄ້າໂດຍກົງ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji ຫຼາຍ (4-6 ອັນ) ແບບ trendy
- ໃສ່ hashtag trending 5-7 ອັນ
- ຂຽນໃຫ້ມ່ວນ, ດຶງດູດ, ຢາກ engage

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
		ctx.BrandName,
		userIntro,
		ctx.Theme,
	)

	imagePrompt = fmt.Sprintf(`Creative content creator photography for social media in Laos.

===== SUBJECT =====
- Content creator / influencer style
- Personality: Fun, engaging, relatable
- Industry/Niche: %s

===== SCENE =====
- Lifestyle or creative setting
- Dynamic, eye-catching composition
- Trending aesthetic
- May include creator in frame

===== STYLE =====
- Instagram/TikTok aesthetic
- Vibrant, trendy colors
- Creative angles
- Good lighting (natural or ring light)
- Background: lifestyle setting or aesthetic backdrop

===== TECHNICAL =====
- High resolution (1080x1080)
- Social media optimized
- Scroll-stopping visual

DO NOT include: boring corporate style, product focus, sales messaging`,
		ctx.Industry,
	)

	includeHost = true
	imageStyle = "lifestyle photography"
	background = "aesthetic lifestyle"
	return
}

// ============================================================
// PERSONA 4: LOCAL BUSINESS (Restaurant, Cafe, Salon)
// Focus: Local community, location, special offers
// ============================================================
func (s *TemplateService) getLocalBusinessPrompts(ctx *TemplateContext) (textPrompt, imagePrompt string, includeHost bool, imageStyle, background string) {
	textPrompt = fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາສຳລັບທຸລະກິດທ້ອງຖິ່ນໃນລາວ.

===== ຂໍ້ມູນທຸລະກິດ =====
- ຊື່ທຸລະກິດ: %s
- ປະເພດ: %s

===== ສິນຄ້າ/ບໍລິການ =====
- ຊື່: %s
- ລາຄາ: %s
- ລາຍລະອຽດ: %s

===== ຫົວຂໍ້ເນື້ອຫາ: %s =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບທຸລະກິດທ້ອງຖິ່ນ.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຄວາມເປັນທ້ອງຖິ່ນ ແລະ ຊຸມຊົນ
2. ✅ ບອກທີ່ຢູ່ ຫຼື ເວລາເປີດປິດ (ຖ້າກ່ຽວຂ້ອງ)
3. ✅ ໂປໂມທເມນູ ຫຼື ບໍລິການພິເສດ
4. ✅ ສ້າງຄວາມຮູ້ສຶກອົບອຸ່ນ ເປັນກັນເອງ
5. ✅ ເຊີນຊວນໃຫ້ມາຢ້ຽມຢາມ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 3-4 ອັນ ທີ່ກ່ຽວກັບທຸລະກິດ
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ + #ລາວ #ວຽງຈັນ
- ຂຽນແບບເປັນກັນເອງ ອົບອຸ່ນ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
		ctx.BrandName,
		ctx.Industry,
		ctx.ProductName,
		ctx.ProductPrice,
		ctx.ProductDesc,
		ctx.Theme,
	)

	imagePrompt = fmt.Sprintf(`Local business photography for social media in Laos.

===== BUSINESS =====
- Business: %s
- Type: %s
- Product/Service: %s

===== SCENE =====
- Warm, inviting atmosphere
- Show the actual business/location
- Local Lao aesthetic
- May include staff or customers

===== STYLE =====
- Authentic, not overly polished
- Warm, welcoming colors
- Natural lighting preferred
- Background: actual business interior/exterior

===== TECHNICAL =====
- High resolution (1080x1080)
- Social media optimized
- Shows the experience, not just products

Emphasize: Local charm, community feel, welcoming atmosphere`,
		ctx.BrandName,
		ctx.Industry,
		ctx.ProductName,
	)

	includeHost = false
	imageStyle = "local business photography"
	background = "business interior"
	return
}

// getLaoExpressionsForPersona returns appropriate Lao expressions based on persona
func (s *TemplateService) getLaoExpressionsForPersona(personaID string) []string {
	switch personaID {
	case "personal_brand":
		return []string{
			"ແບ່ງປັນປະສົບການ", "ບົດຮຽນທີ່ໄດ້", "ຄຳແນະນຳ", "ຄວາມສຳເລັດ",
		}
	case "content_creator":
		return []string{
			"ມ່ວນບໍ່", "ແຊຣ໌ໃຫ້ໝູ່", "ຕິດຕາມນຳ", "ຄອມເມັ້ນມາເດີ",
		}
	case "local_business":
		return []string{
			"ຍິນດີຕ້ອນຮັບ", "ມາຢ້ຽມຢາມ", "ລໍຖ້າຢູ່ເດີ", "ພິເສດມື້ນີ້",
		}
	case "product_sales":
		return []string{
			"ງາມຫຼາຍ", "ຄຸນນະພາບດີ", "ລາຄາພິເສດ", "ຂາຍດີ", "ສັ່ງເລີຍ",
		}
	default:
		return []string{
			"ງາມຫຼາຍ", "ຄຸນນະພາບດີ", "ລາຄາພິເສດ", "ຂາຍດີ",
		}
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

