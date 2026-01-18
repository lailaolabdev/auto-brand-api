package services

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// AIProvider defines the interface for AI text and image generation
// This interface allows swapping between Gemini API (development) and Vertex AI (production)
type AIProvider interface {
	// GenerateText generates text content from a prompt
	GenerateText(ctx context.Context, prompt string) (string, error)

	// GenerateImage generates an image from a prompt with optional reference images
	GenerateImage(ctx context.Context, prompt string, referenceURLs []string) (*GeneratedImage, error)

	// GetProviderName returns the name of the AI provider (for logging)
	GetProviderName() string

	// IsConfigured checks if the provider is properly configured
	IsConfigured() bool
}

// CaptionAnalysis contains extracted information from a generated caption
// Used to build a contextual image prompt
type CaptionAnalysis struct {
	// Core message type
	MessageType string // "promotion", "new_product", "educational", "lifestyle", "testimonial"

	// Detected themes/moods
	Themes []string // e.g., ["urgent", "luxury", "friendly", "professional"]

	// Visual elements to include
	VisualElements []string // e.g., ["discount badge", "price tag", "sparkles"]

	// Colors suggested by tone
	SuggestedColors []string // e.g., ["red", "gold"] for promotions

	// Text overlays needed
	TextOverlays []string // Lao text to include in image

	// Detected emotions
	Emotion string // "excited", "calm", "urgent", "happy"

	// Promotion details (if any)
	HasPromotion    bool
	DiscountPercent string
	Price           string
}

// AnalyzeCaption extracts meaningful context from a generated caption
// This context is then used to generate a matching image
func AnalyzeCaption(caption string) *CaptionAnalysis {
	analysis := &CaptionAnalysis{
		MessageType:     "general",
		Themes:          []string{},
		VisualElements:  []string{},
		SuggestedColors: []string{},
		TextOverlays:    []string{},
		Emotion:         "neutral",
	}

	captionLower := strings.ToLower(caption)

	// Detect message type and themes
	if containsAny(captionLower, []string{"ໂປຣໂມຊັນ", "ລົດລາຄາ", "ລົດ", "ຫຼຸດ", "promotion", "discount", "sale", "%"}) {
		analysis.MessageType = "promotion"
		analysis.Themes = append(analysis.Themes, "urgent", "exciting")
		analysis.SuggestedColors = []string{"red", "gold", "orange"}
		analysis.VisualElements = append(analysis.VisualElements, "discount_badge", "sale_banner")
		analysis.HasPromotion = true
		analysis.Emotion = "excited"
	} else if containsAny(captionLower, []string{"ໃໝ່", "ມາໃໝ່", "new", "ເປີດຕົວ", "launch"}) {
		analysis.MessageType = "new_product"
		analysis.Themes = append(analysis.Themes, "fresh", "modern")
		analysis.SuggestedColors = []string{"blue", "white", "silver"}
		analysis.VisualElements = append(analysis.VisualElements, "new_badge", "sparkles")
		analysis.Emotion = "excited"
	} else if containsAny(captionLower, []string{"ຄຸນນະພາບ", "ດີ", "quality", "premium", "ລະດັບ"}) {
		analysis.MessageType = "quality"
		analysis.Themes = append(analysis.Themes, "premium", "professional")
		analysis.SuggestedColors = []string{"gold", "black", "navy"}
		analysis.VisualElements = append(analysis.VisualElements, "quality_seal", "elegant_background")
		analysis.Emotion = "confident"
	} else if containsAny(captionLower, []string{"ວິທີ", "tips", "ແນະນຳ", "how to"}) {
		analysis.MessageType = "educational"
		analysis.Themes = append(analysis.Themes, "informative", "helpful")
		analysis.SuggestedColors = []string{"blue", "green", "white"}
		analysis.VisualElements = append(analysis.VisualElements, "step_numbers", "icons")
		analysis.Emotion = "helpful"
	}

	// Detect emojis and their meanings
	if strings.Contains(caption, "✨") || strings.Contains(caption, "💫") {
		analysis.VisualElements = append(analysis.VisualElements, "sparkle_effects")
	}
	if strings.Contains(caption, "🎉") || strings.Contains(caption, "🎊") {
		analysis.VisualElements = append(analysis.VisualElements, "celebration_elements")
	}
	if strings.Contains(caption, "💕") || strings.Contains(caption, "❤️") {
		analysis.VisualElements = append(analysis.VisualElements, "heart_shapes")
		analysis.Themes = append(analysis.Themes, "lovely", "warm")
	}
	if strings.Contains(caption, "🔥") {
		analysis.VisualElements = append(analysis.VisualElements, "hot_badge")
		analysis.Themes = append(analysis.Themes, "trending", "popular")
	}

	// Extract discount percentage if present
	percentRegex := regexp.MustCompile(`(\d+)\s*%`)
	if matches := percentRegex.FindStringSubmatch(caption); len(matches) > 1 {
		analysis.DiscountPercent = matches[1] + "%"
		analysis.TextOverlays = append(analysis.TextOverlays, matches[1]+"%")
	}

	// Extract price if present (Lao Kip format)
	priceRegex := regexp.MustCompile(`(\d{1,3}(?:,\d{3})*(?:\.\d+)?)\s*(?:ກີບ|LAK|₭)`)
	if matches := priceRegex.FindStringSubmatch(caption); len(matches) > 1 {
		analysis.Price = matches[1]
		analysis.TextOverlays = append(analysis.TextOverlays, matches[0])
	}

	// Extract key Lao phrases for text overlay
	laoKeyPhrases := []string{
		"ໂປຣໂມຊັນພິເສດ",
		"ລາຄາພິເສດ",
		"ສິນຄ້າໃໝ່",
		"ຄຸນນະພາບດີ",
		"ລາຄາຖືກ",
		"ຂາຍດີ",
		"ແນະນຳ",
	}
	for _, phrase := range laoKeyPhrases {
		if strings.Contains(caption, phrase) {
			analysis.TextOverlays = append(analysis.TextOverlays, phrase)
		}
	}

	// Set defaults if nothing detected
	if len(analysis.SuggestedColors) == 0 {
		analysis.SuggestedColors = []string{"blue", "white"}
	}
	if len(analysis.Themes) == 0 {
		analysis.Themes = []string{"professional", "clean"}
	}

	return analysis
}

// BuildImagePromptFromCaption creates a detailed image generation prompt
// based on the generated caption and product context
// LEGACY: For backwards compatibility, calls persona-aware version with product_sales default
func BuildImagePromptFromCaption(caption string, productName, productPrice, productImageURL, brandName string, analysis *CaptionAnalysis) string {
	return BuildPersonaAwareImagePrompt(caption, productName, productPrice, productImageURL, brandName, "", "", analysis, "product_sales")
}

// BuildPersonaAwareImagePrompt creates persona-specific image prompts
// CRITICAL: Different personas need COMPLETELY different image styles
// - personal_brand: Professional portrait/thought leadership (NO product focus)
// - business_brand: Corporate brand imagery (company focus, NOT individual)
// - content_creator: Lifestyle/engagement focused (NO sales text)
// - product_sales: E-commerce product showcase (WITH prices/promos)
// - local_business: Warm business atmosphere (WITH local charm)
func BuildPersonaAwareImagePrompt(caption string, productName, productPrice, productImageURL, brandName, hostName, hostImageURL string, analysis *CaptionAnalysis, personaID string) string {
	switch personaID {
	case "personal_brand":
		return buildPersonalBrandImagePrompt(caption, brandName, hostName, analysis)
	case "business_brand": // NEW: B2B/Tech/Corporate brand
		return buildBusinessBrandImagePrompt(caption, brandName, analysis)
	case "content_creator":
		return buildContentCreatorImagePrompt(caption, brandName, hostName, analysis)
	case "local_business":
		return buildLocalBusinessImagePrompt(caption, productName, brandName, analysis)
	case "product_sales":
		return buildProductSalesImagePrompt(caption, productName, productPrice, brandName, analysis)
	default:
		// Default to product sales for backwards compatibility
		return buildProductSalesImagePrompt(caption, productName, productPrice, brandName, analysis)
	}
}

// ============================================================
// PERSONAL BRAND: Professional Portrait / Thought Leadership
// NO product prices, NO sales text, Focus on the PERSON
// ============================================================
func buildPersonalBrandImagePrompt(caption, brandName, hostName string, analysis *CaptionAnalysis) string {
	var promptParts []string

	// Base instruction - Professional portrait photography
	promptParts = append(promptParts,
		"Create a professional personal branding portrait photo for Facebook/Instagram",
		"Style: Executive/thought leader portrait - modern, confident, approachable",
		"This is NOT a product advertisement - it's a professional profile image",
	)

	// Subject focus - the person
	if hostName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Subject: Professional %s looking confident and approachable", hostName))
	} else {
		promptParts = append(promptParts, "Subject: A confident professional Asian business person")
	}

	// Scene based on caption analysis
	switch analysis.MessageType {
	case "educational":
		promptParts = append(promptParts,
			"Scene: Person presenting/speaking at a modern office or conference",
			"Body language: Engaged, explaining, pointing or gesturing",
			"Props: May include laptop, whiteboard, or presentation",
		)
	case "quality":
		promptParts = append(promptParts,
			"Scene: Executive portrait in premium office setting",
			"Body language: Confident, composed, leadership presence",
			"Background: Modern office with city view or elegant interior",
		)
	default:
		promptParts = append(promptParts,
			"Scene: Professional in modern workspace or urban setting",
			"Body language: Natural, confident, approachable smile",
			"Background: Clean modern office or subtle gradient",
		)
	}

	// Visual style
	promptParts = append(promptParts,
		"",
		"Visual style:",
		"- High-end professional photography aesthetic",
		"- Warm, natural lighting (like LinkedIn profile photos)",
		"- Sharp focus on face, slight background blur",
		"- Color palette: Professional blues, grays, earth tones",
		"- NO promotional text overlays",
		"- NO price tags or sale badges",
		"- NO product focus",
	)

	// Brand name only (subtle)
	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Optional: Subtle '%s' logo watermark in corner (small, non-intrusive)", brandName))
	}

	// Technical specs
	promptParts = append(promptParts,
		"",
		"Technical specs:",
		"- Square format 1:1 (1080x1080px)",
		"- High resolution portrait photography",
		"- Professional lighting setup",
		"- Clean, uncluttered composition",
	)

	// Negative guidance - CRITICAL for personal brand
	promptParts = append(promptParts,
		"",
		"CRITICAL - DO NOT INCLUDE:",
		"- Price tags or pricing information",
		"- Sale/discount badges",
		"- 'ລາຄາພິເສດ' or 'ສົ່ງຟຣີ' text",
		"- Product promotional elements",
		"- E-commerce style design",
		"- Cartoon or illustration style",
	)

	return strings.Join(promptParts, ". ")
}

// ============================================================
// BUSINESS BRAND: Corporate Brand Imagery
// Focus on COMPANY identity, NOT individual person
// ============================================================
func buildBusinessBrandImagePrompt(caption, brandName string, analysis *CaptionAnalysis) string {
	var promptParts []string

	// Base instruction - Corporate brand imagery
	promptParts = append(promptParts,
		"Create professional corporate brand imagery for Facebook/Instagram",
		"Style: Modern B2B/corporate brand visual - professional, trustworthy, innovative",
		"This is BUSINESS BRAND imagery - focus on the COMPANY, not a specific individual",
	)

	// Company/brand focus
	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Brand: %s - Corporate/B2B company imagery", brandName))
	}

	// Scene based on caption analysis
	switch analysis.MessageType {
	case "educational":
		promptParts = append(promptParts,
			"Scene: Data visualization, infographic style, or knowledge sharing visual",
			"Elements: Charts, graphs, modern data presentation",
			"Focus: Industry insights and expertise",
		)
	case "quality":
		promptParts = append(promptParts,
			"Scene: Premium corporate imagery showing quality and excellence",
			"Elements: Modern office, technology, professional environment",
			"Focus: Trust, reliability, premium service",
		)
	case "brand":
		promptParts = append(promptParts,
			"Scene: Brand identity showcase with logo integration",
			"Elements: Brand colors, logo placement, company culture",
			"Focus: Brand recognition and identity",
		)
	default:
		promptParts = append(promptParts,
			"Scene: Modern corporate environment or abstract business concept",
			"Elements: Technology, teamwork, innovation symbols",
			"Focus: Company values and professional service",
		)
	}

	// Visual style
	promptParts = append(promptParts,
		"",
		"Visual style:",
		"- Modern corporate photography/graphic design",
		"- Clean, professional, trustworthy aesthetic",
		"- Company logo prominently featured (natural integration)",
		"- Brand colors incorporated throughout",
		"- May show team/office (but NOT individual person focus)",
		"- Infographic elements welcome",
		"- NO individual selfie or personal brand style",
		"- NO product sales text or prices",
	)

	// Brand name prominence (important for business brand)
	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("IMPORTANT: Include '%s' logo/name prominently - this is brand building imagery", brandName))
	}

	// Technical specs
	promptParts = append(promptParts,
		"",
		"Technical specs:",
		"- Square format 1:1 (1080x1080px)",
		"- High resolution corporate imagery",
		"- Professional studio or modern office lighting",
		"- Clean, uncluttered composition",
	)

	// Negative guidance - CRITICAL for business brand
	promptParts = append(promptParts,
		"",
		"CRITICAL - DO NOT INCLUDE:",
		"- Individual person as main focus (this is NOT personal brand)",
		"- Selfie or personal portrait style",
		"- Price tags or promotional pricing",
		"- E-commerce product showcase style",
		"- Sales messaging or CTAs",
		"- Cartoon or illustration style",
	)

	return strings.Join(promptParts, ". ")
}

// ============================================================
// CONTENT CREATOR: Lifestyle / Engagement Focused
// NO hard sales, focus on personality and engagement
// ============================================================
func buildContentCreatorImagePrompt(caption, brandName, hostName string, analysis *CaptionAnalysis) string {
	var promptParts []string

	// Base instruction - Lifestyle content creator style
	promptParts = append(promptParts,
		"Create an engaging lifestyle content creator photo for Instagram/TikTok",
		"Style: Trendy, authentic, Instagram-worthy aesthetic",
		"This is content creator lifestyle - NOT a product advertisement",
	)

	// Subject focus
	if hostName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Subject: %s in authentic, relatable moment", hostName))
	} else {
		promptParts = append(promptParts, "Subject: Engaging content creator in lifestyle setting")
	}

	// Scene based on analysis
	switch analysis.Emotion {
	case "excited":
		promptParts = append(promptParts,
			"Scene: Energetic, dynamic setting with vibrant colors",
			"Expression: Genuine excitement, big smile, engaging with camera",
		)
	case "helpful":
		promptParts = append(promptParts,
			"Scene: Tutorial or sharing moment",
			"Expression: Friendly, approachable, teaching pose",
		)
	default:
		promptParts = append(promptParts,
			"Scene: Casual lifestyle setting (cafe, home, outdoor)",
			"Expression: Natural, relatable, authentic moment",
		)
	}

	// Visual style
	promptParts = append(promptParts,
		"",
		"Visual style:",
		"- Instagram influencer aesthetic",
		"- Bright, airy lighting",
		"- Trendy color palette",
		"- Candid, authentic feel",
		"- May include lifestyle props (coffee, phone, plants)",
		"- NO sales text or promotional overlays",
		"- NO price tags",
	)

	// Technical specs
	promptParts = append(promptParts,
		"",
		"Technical specs:",
		"- Square format 1:1 (1080x1080px)",
		"- High resolution lifestyle photography",
		"- Natural or soft lighting",
		"- Scroll-stopping composition",
	)

	// Negative guidance
	promptParts = append(promptParts,
		"",
		"DO NOT INCLUDE:",
		"- E-commerce promotional style",
		"- Price tags or shipping info",
		"- Hard sales messaging",
		"- Corporate stiff poses",
	)

	return strings.Join(promptParts, ". ")
}

// ============================================================
// LOCAL BUSINESS: Warm, Community-Focused
// Showcases the business atmosphere and local charm
// ============================================================
func buildLocalBusinessImagePrompt(caption, productName, brandName string, analysis *CaptionAnalysis) string {
	var promptParts []string

	// Base instruction
	promptParts = append(promptParts,
		"Create a warm, inviting local business photo for Facebook",
		"Style: Authentic local business charm - welcoming and community-focused",
	)

	// Business focus
	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Business: %s - local Lao business", brandName))
	}

	// Product/service if available
	if productName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Featured: %s", productName))
	}

	// Scene
	promptParts = append(promptParts,
		"Scene: Interior/exterior of welcoming local business",
		"Atmosphere: Warm, friendly, inviting",
		"May include: Staff smiling, customers enjoying, product displays",
	)

	// Visual style
	promptParts = append(promptParts,
		"",
		"Visual style:",
		"- Authentic, not overly polished",
		"- Warm lighting and colors",
		"- Shows real business environment",
		"- Local Lao aesthetic elements",
	)

	// Text overlays (appropriate for local business)
	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Include: '%s' business name in friendly font", brandName))
	}

	// Technical specs
	promptParts = append(promptParts,
		"",
		"Technical specs:",
		"- Square format 1:1 (1080x1080px)",
		"- High resolution",
		"- Natural, warm lighting",
	)

	return strings.Join(promptParts, ". ")
}

// ============================================================
// PRODUCT SALES: E-commerce Product Showcase
// Full promotional style with prices, badges, CTAs
// ============================================================
func buildProductSalesImagePrompt(caption, productName, productPrice, brandName string, analysis *CaptionAnalysis) string {
	var promptParts []string

	// Base instruction - E-commerce style
	promptParts = append(promptParts,
		"Create a professional Thai/Lao e-commerce promotional image for Facebook/Instagram",
		"Style: Professional online shop aesthetic with text overlays",
	)

	// Product focus
	if productName != "" {
		promptParts = append(promptParts, fmt.Sprintf("Main subject: %s product prominently displayed", productName))
	}

	// Style based on message type
	switch analysis.MessageType {
	case "promotion":
		promptParts = append(promptParts,
			"Design style: Vibrant promotional sale banner",
			"Eye-catching sale/discount design with urgency feel",
			"Bold red/yellow promotional colors",
		)
		if analysis.DiscountPercent != "" {
			promptParts = append(promptParts,
				fmt.Sprintf("CRITICAL: Include large '%s OFF' sale badge in red/gold", analysis.DiscountPercent),
			)
		}
	case "new_product":
		promptParts = append(promptParts,
			"Design style: Fresh product launch announcement",
			"Include 'NEW' or 'ໃໝ່' badge/banner",
			"Clean, modern, minimalist layout",
		)
	case "quality":
		promptParts = append(promptParts,
			"Design style: Premium luxury product showcase",
			"Elegant composition with high-end feel",
			"Professional photography aesthetic",
		)
	default:
		promptParts = append(promptParts,
			"Design style: Professional product showcase",
			"Clean, appealing composition",
		)
	}

	// Color scheme
	if len(analysis.SuggestedColors) > 0 {
		colorStr := strings.Join(analysis.SuggestedColors, ", ")
		promptParts = append(promptParts, fmt.Sprintf("Color scheme: %s tones", colorStr))
	}

	// Visual elements
	for _, element := range analysis.VisualElements {
		switch element {
		case "sparkle_effects":
			promptParts = append(promptParts, "Add sparkle/shine effects around product")
		case "celebration_elements":
			promptParts = append(promptParts, "Include celebration elements like confetti, stars")
		case "discount_badge":
			promptParts = append(promptParts, "Include prominent discount/sale badge")
		case "new_badge":
			promptParts = append(promptParts, "Include 'NEW' / 'ໃໝ່' badge")
		case "quality_seal":
			promptParts = append(promptParts, "Include quality/100% authentic seal")
		}
	}

	// Lao Text Overlays for E-commerce
	promptParts = append(promptParts,
		"",
		"IMPORTANT - Include Lao language text overlays on the image:",
	)

	if productName != "" {
		promptParts = append(promptParts, fmt.Sprintf("1. Product name: '%s' in elegant font at top", productName))
	}

	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("2. Brand name: '%s' in professional placement", brandName))
	}

	// Price banner
	if productPrice != "" && productPrice != "ລາຄາພິເສດ" {
		promptParts = append(promptParts,
			fmt.Sprintf("Include price banner: '💰 ລາຄາ %s ກີບ' in red/gold eye-catching style", productPrice),
		)
	} else {
		promptParts = append(promptParts,
			"Include price banner: '💰 ລາຄາພິເສດ' (Special Price) in red/gold eye-catching style",
		)
	}
	promptParts = append(promptParts,
		"Include CTA text: '📦 ສົ່ງຟຣີທົ່ວລາວ' (Free shipping)",
	)

	// Technical specs
	promptParts = append(promptParts,
		"",
		"Technical specs:",
		"- Square format 1:1 (1080x1080px) for Instagram/Facebook",
		"- High resolution, sharp details",
		"- Professional studio lighting",
		"- Clean gradient background that complements product",
		"- Text must be clearly readable",
	)

	// Negative guidance
	promptParts = append(promptParts,
		"",
		"AVOID: blurry images, low quality, watermarks, misspelled text, cluttered design, cartoon style",
	)

	return strings.Join(promptParts, ". ")
}

// helper function
func containsAny(s string, substrs []string) bool {
	for _, substr := range substrs {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

