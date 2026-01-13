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
// ENHANCED: Includes Lao text overlays for professional e-commerce style
func BuildImagePromptFromCaption(caption string, productName, productPrice, productImageURL, brandName string, analysis *CaptionAnalysis) string {
	var promptParts []string

	// Base instruction - emphasize Lao/Thai e-commerce style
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
	case "educational":
		promptParts = append(promptParts,
			"Design style: Informative product feature highlight",
			"Clear, easy to read layout",
			"Helpful visual cues and icons",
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

	// ============================================================
	// CRITICAL: Lao Text Overlays for Professional E-commerce
	// ============================================================
	promptParts = append(promptParts,
		"",
		"IMPORTANT - Include Lao language text overlays on the image:",
	)

	// Product name as text overlay
	if productName != "" {
		promptParts = append(promptParts, fmt.Sprintf("1. Product name: '%s' in elegant font at top", productName))
	}

	// Brand name
	if brandName != "" {
		promptParts = append(promptParts, fmt.Sprintf("2. Brand name: '%s' in professional placement", brandName))
	}

	// Price tag from caption analysis
	if len(analysis.TextOverlays) > 0 {
		for i, overlay := range analysis.TextOverlays {
			if i >= 2 {
				break // Limit to 2 additional overlays
			}
			promptParts = append(promptParts, fmt.Sprintf("%d. Text: '%s'", i+3, overlay))
		}
	}

	// Add price banner instruction with actual price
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

	// Technical specifications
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

