package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

// AIService handles AI content generation using Google Gemini AI
type AIService struct {
	apiKey       string
	model        string // Configurable model name (e.g., "gemini-2.0-flash")
	geminiClient *genai.Client
	rateLimiter  *aiRateLimiter
}

// aiRateLimiter prevents hitting API rate limits for AI service
type aiRateLimiter struct {
	mu              sync.Mutex
	lastRequestTime time.Time
	minInterval     time.Duration
}

// wait ensures minimum interval between requests
func (r *aiRateLimiter) wait() {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(r.lastRequestTime)

	if elapsed < r.minInterval {
		waitTime := r.minInterval - elapsed
		log.Printf("⏳ [AI_RATE_LIMIT] Waiting %v before next API call...", waitTime)
		time.Sleep(waitTime)
	}

	r.lastRequestTime = time.Now()
}

// GetClient returns the underlying Gemini client (for use by other services)
func (s *AIService) GetClient() *genai.Client {
	return s.geminiClient
}

// GetModel returns the configured model name
func (s *AIService) GetModel() string {
	return s.model
}

// GetAPIKey returns the API key (for use by GeminiImageService)
func (s *AIService) GetAPIKey() string {
	return s.apiKey
}

// NewAIService creates a new AI service instance using Gemini API key
// IMPORTANT: Both apiKey and model must be provided - NO hardcoded defaults!
func NewAIService(apiKey, model string) (*AIService, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is required - cannot create AI service without API key")
	}

	if model == "" {
		return nil, fmt.Errorf("GEMINI_MODEL is required - NO hardcoded defaults allowed. Set GEMINI_MODEL in .env")
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	log.Printf("✅ AI service initialized with Gemini API (model: %s)", model)
	log.Printf("   ⏱️ Rate Limit: 3 seconds between API calls")

	return &AIService{
		apiKey:       apiKey,
		model:        model,
		geminiClient: client,
		rateLimiter:  &aiRateLimiter{minInterval: 3 * time.Second},
	}, nil
}

// GetGenerativeModel returns a GenerativeModel instance using the configured model
func (s *AIService) GetGenerativeModel() *genai.GenerativeModel {
	if s.geminiClient == nil {
		return nil
	}
	return s.geminiClient.GenerativeModel(s.model)
}

// ContentGenerationRequest represents a content generation request
type ContentGenerationRequest struct {
	Brand    *models.BrandProfile
	Products []models.Product // Product catalog for better content generation
	Theme    string           // e.g., "product_highlights", "brand_story"
	Goals    []string         // e.g., ["increase_awareness", "drive_sales"]
}

// GeneratedContent represents AI-generated content
type GeneratedContent struct {
	Caption          string   `json:"caption"`
	ImageDescription string   `json:"image_description"`
	HashTags         []string `json:"hash_tags"`
	Platform         string   `json:"platform"`
}

// GenerateContent generates social media content using Gemini Pro
func (s *AIService) GenerateContent(ctx context.Context, req *ContentGenerationRequest) (*GeneratedContent, error) {
	if s.geminiClient == nil {
		return nil, fmt.Errorf("AI service not configured - missing GEMINI_API_KEY")
	}

	// Build prompt with brand context (including products)
	prompt := s.buildPrompt(req)

	// Use configured Gemini model (e.g., gemini-2.0-flash for Nano Banana)
	model := s.geminiClient.GenerativeModel(s.model)

	// Configure model parameters
	model.SetTemperature(0.9)
	model.SetTopK(40)
	model.SetTopP(0.95)
	model.SetMaxOutputTokens(2048)

	// Configure for JSON response
	model.ResponseMIMEType = "application/json"
	model.ResponseSchema = &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"caption": {
				Type:        genai.TypeString,
				Description: "Engaging social media caption",
			},
			"image_description": {
				Type:        genai.TypeString,
				Description: "Detailed description for image generation",
			},
			"hash_tags": {
				Type: genai.TypeArray,
				Items: &genai.Schema{
					Type: genai.TypeString,
				},
				Description: "Relevant hashtags (3-5)",
			},
			"platform": {
				Type:        genai.TypeString,
				Description: "Target platform (facebook, instagram, tiktok)",
			},
		},
		Required: []string{"caption", "image_description", "hash_tags", "platform"},
	}

	// Generate content
	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("failed to generate content: %w", err)
	}

	// Parse response
	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("no content generated")
	}

	// Extract JSON response
	jsonStr := fmt.Sprintf("%v", resp.Candidates[0].Content.Parts[0])

	var content GeneratedContent
	if err := json.Unmarshal([]byte(jsonStr), &content); err != nil {
		return nil, fmt.Errorf("failed to parse generated content: %w", err)
	}

	log.Printf("✨ [AI] Generated content for brand: %s (platform: %s)", req.Brand.Name, content.Platform)

	return &content, nil
}

// GenerateText generates text content from a simple prompt (for content plans)
// Production-ready with detailed error logging for debugging
func (s *AIService) GenerateText(ctx context.Context, prompt string) (string, error) {
	if s.geminiClient == nil {
		log.Printf("🔴 [AI_TEXT] ERROR: Gemini client not initialized - missing GEMINI_API_KEY")
		return "", fmt.Errorf("AI service not configured - missing GEMINI_API_KEY")
	}

	log.Printf("📝 [AI_TEXT] Starting text generation with model: %s", s.model)
	log.Printf("📝 [AI_TEXT] Prompt length: %d chars", len(prompt))

	// Rate limiting: wait before making request
	if s.rateLimiter != nil {
		s.rateLimiter.wait()
	}

	// Use configured Gemini model (e.g., gemini-2.0-flash for Nano Banana)
	model := s.geminiClient.GenerativeModel(s.model)

	// Configure for creative content
	// NOTE: NOT setting SetMaxOutputTokens - let model use default
	// This matches RegenerateCaption() which works correctly
	// Setting explicit limits can cause issues with some preview/experimental models
	model.SetTemperature(0.9)
	model.SetTopK(40)
	model.SetTopP(0.95)

	// Generate content with smart retry logic
	log.Printf("🚀 [AI_TEXT] Calling Gemini API...")
	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		errStr := strings.ToLower(err.Error())
		log.Printf("🔴 [AI_TEXT] API Error: %v", err)

		// Check for quota/rate limit errors
		if strings.Contains(errStr, "429") || strings.Contains(errStr, "quota") || strings.Contains(errStr, "rate") {
			// Check if it's a DAILY quota (don't retry - won't help)
			if strings.Contains(errStr, "perday") || strings.Contains(errStr, "per_day") || strings.Contains(errStr, "daily") {
				log.Printf("🚫 [AI_TEXT] Daily quota exhausted - not retrying")
				return "", fmt.Errorf("QUOTA_EXHAUSTED: Daily AI quota reached. Please try again tomorrow or upgrade your plan")
			}

			// Per-minute rate limit - wait and retry
			retryDelay := s.parseRetryDelay(err.Error())
			log.Printf("⏳ [AI_TEXT] Rate limit hit, waiting %v before retry...", retryDelay)
			time.Sleep(retryDelay)

			// Retry once after waiting
			log.Printf("🔄 [AI_TEXT] Retrying API call after rate limit...")
			resp, err = model.GenerateContent(ctx, genai.Text(prompt))
			if err != nil {
				log.Printf("🔴 [AI_TEXT] Retry failed: %v", err)
				return "", fmt.Errorf("GENERATION_FAILED: Text generation failed after retry: %w", err)
			}
		} else if strings.Contains(errStr, "safety") || strings.Contains(errStr, "blocked") {
			log.Printf("🚫 [AI_TEXT] Content blocked by safety filter")
			return "", fmt.Errorf("SAFETY_BLOCKED: Content was blocked by AI safety filters. Please modify your product/brand details")
		} else {
			return "", fmt.Errorf("GENERATION_FAILED: %w", err)
		}
	}

	// Detailed response logging for debugging
	if resp == nil {
		log.Printf("🔴 [AI_TEXT] Response is nil!")
		return "", fmt.Errorf("EMPTY_RESPONSE: AI returned null response")
	}

	log.Printf("📊 [AI_TEXT] Response received - Candidates: %d", len(resp.Candidates))

	// Check for empty candidates
	if len(resp.Candidates) == 0 {
		log.Printf("🔴 [AI_TEXT] No candidates in response")
		// Check prompt feedback for why it was blocked
		if resp.PromptFeedback != nil {
			log.Printf("🔴 [AI_TEXT] Prompt Feedback BlockReason: %v", resp.PromptFeedback.BlockReason)
			if len(resp.PromptFeedback.SafetyRatings) > 0 {
				for _, rating := range resp.PromptFeedback.SafetyRatings {
					log.Printf("🔴 [AI_TEXT] Safety Rating: %s = %s", rating.Category, rating.Probability)
				}
			}
			return "", fmt.Errorf("PROMPT_BLOCKED: Your content was blocked by AI safety filters (reason: %v). Please modify product/brand details", resp.PromptFeedback.BlockReason)
		}
		return "", fmt.Errorf("NO_CANDIDATES: AI returned empty response with no candidates")
	}

	// Check first candidate
	candidate := resp.Candidates[0]
	log.Printf("📊 [AI_TEXT] Candidate[0] FinishReason: %v", candidate.FinishReason)

	// Check for safety blocking
	if candidate.FinishReason == genai.FinishReasonSafety {
		log.Printf("🚫 [AI_TEXT] Response blocked due to safety")
		if len(candidate.SafetyRatings) > 0 {
			for _, rating := range candidate.SafetyRatings {
				log.Printf("🔴 [AI_TEXT] Safety Rating: %s = %s", rating.Category, rating.Probability)
			}
		}
		return "", fmt.Errorf("SAFETY_BLOCKED: AI response was blocked due to safety concerns")
	}

	// Check for recitation (copyright issues)
	if candidate.FinishReason == genai.FinishReasonRecitation {
		log.Printf("🚫 [AI_TEXT] Response blocked due to recitation (copyright)")
		return "", fmt.Errorf("COPYRIGHT_BLOCKED: Content too similar to copyrighted material")
	}

	// Check for other finish reasons
	if candidate.FinishReason != genai.FinishReasonStop && candidate.FinishReason != genai.FinishReasonMaxTokens {
		log.Printf("⚠️ [AI_TEXT] Unexpected FinishReason: %v", candidate.FinishReason)
	}

	// Check content parts
	if candidate.Content == nil {
		log.Printf("🔴 [AI_TEXT] Candidate content is nil")
		return "", fmt.Errorf("NO_CONTENT: AI candidate has no content")
	}

	if len(candidate.Content.Parts) == 0 {
		log.Printf("🔴 [AI_TEXT] Candidate has no parts")
		return "", fmt.Errorf("NO_PARTS: AI response has no content parts")
	}

	// Extract text response
	text := fmt.Sprintf("%v", candidate.Content.Parts[0])

	// Validate the generated text
	text = strings.TrimSpace(text)
	if text == "" {
		log.Printf("🔴 [AI_TEXT] Generated text is empty after trimming")
		return "", fmt.Errorf("EMPTY_TEXT: AI generated empty text")
	}

	log.Printf("✅ [AI_TEXT] Text generated successfully (%d chars)", len(text))
	log.Printf("📝 [AI_TEXT] Preview: %s", truncateTextForLog(text, 100))

	return text, nil
}

// truncateTextForLog truncates a string for logging purposes (AI service specific)
func truncateTextForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// GenerateImage generates an image using AI (placeholder for now)
func (s *AIService) GenerateImage(ctx context.Context, description string) (string, error) {
	if s.apiKey == "" {
		return "", fmt.Errorf("AI service not configured - missing GEMINI_API_KEY")
	}

	// TODO: Implement actual image generation
	// Options:
	// 1. Use Google Imagen API (requires separate setup)
	// 2. Use DALL-E via OpenAI
	// 3. Use Stable Diffusion
	// 4. Use Midjourney API
	//
	// For now, return a placeholder URL
	// In production, this would:
	// 1. Call image generation API with the description
	// 2. Get the generated image bytes
	// 3. Upload to S3
	// 4. Return the S3 URL

	log.Printf("🎨 [AI] Would generate image with description: %s", description)

	// Placeholder implementation
	placeholderURL := fmt.Sprintf("https://via.placeholder.com/1080x1080.png?text=Generated+Image+%d", time.Now().Unix())

	return placeholderURL, nil
}

// buildPrompt constructs a detailed prompt for Gemini with product integration
func (s *AIService) buildPrompt(req *ContentGenerationRequest) string {
	brand := req.Brand
	products := req.Products

	// Brand logo info
	hasLogo := brand.LogoURL != ""
	logoInfo := "no logo"
	if hasLogo {
		logoInfo = "brand logo available"
	}

	// Build product catalog information
	productInfo := "No products in catalog"
	if len(products) > 0 {
		productInfo = fmt.Sprintf("%d products in catalog:\n", len(products))
		for i, product := range products {
			if i >= 5 {
				productInfo += fmt.Sprintf("  ... and %d more products\n", len(products)-5)
				break
			}
			name := product.GetDisplayName()
			price := product.GetFormattedPrice()
			desc := ""
			if product.Description != nil && *product.Description != "" {
				desc = *product.Description
				if len(desc) > 60 {
					desc = desc[:60] + "..."
				}
			}

			if price != "" {
				productInfo += fmt.Sprintf("  • %s - %s", name, price)
			} else {
				productInfo += fmt.Sprintf("  • %s", name)
			}
			if desc != "" {
				productInfo += fmt.Sprintf(" (%s)", desc)
			}
			productInfo += "\n"
		}
	}

	// Build theme/goal context
	themeContext := ""
	if req.Theme != "" {
		themeContext = fmt.Sprintf("\n- Content Theme: %s", req.Theme)
	}
	if len(req.Goals) > 0 {
		goalsStr := ""
		for i, goal := range req.Goals {
			if i > 0 {
				goalsStr += ", "
			}
			goalsStr += goal
		}
		themeContext += fmt.Sprintf("\n- Marketing Goals: %s", goalsStr)
	}

	prompt := fmt.Sprintf(`You are a professional social media content creator for small businesses.

BRAND INFORMATION:
- Brand Name: %s
- Industry: %s
- Brand Tone: %s
- Visual Assets: %s
- %s%s

TASK:
Create engaging social media content for this brand. Generate:
1. A captivating caption (50-150 characters) that matches the brand tone
2. If products exist, naturally incorporate product details (name, price) into the caption
3. A detailed image description for AI image generation (describe visual elements, colors, mood, composition)
4. 3-5 relevant hashtags
5. Choose the best platform (facebook, instagram, or tiktok) based on the content type

GUIDELINES:
- Caption should be engaging, authentic, and match the %s tone
- If this is "product_highlights" theme and products exist, focus on showcasing a specific product
- If products have prices, consider mentioning them in promotional contexts
- Image description should be detailed enough for image generation AI
- Include emojis where appropriate for the platform
- Hashtags should be relevant to %s industry
- Make it engaging, on-brand, and optimized for social media engagement
- Match the specified content theme and marketing goals

Generate creative, on-brand content that will engage the target audience.`,
		brand.Name,
		brand.Industry,
		brand.Tone,
		logoInfo,
		productInfo,
		themeContext,
		brand.Tone,
		brand.Industry,
	)

	return prompt
}

// Close closes the AI service clients
func (s *AIService) Close() error {
	if s.geminiClient != nil {
		return s.geminiClient.Close()
	}
	return nil
}

// parseRetryDelay extracts retry delay from error message
// Returns a sensible default if parsing fails
func (s *AIService) parseRetryDelay(errMsg string) time.Duration {
	// Default: 15 seconds (much shorter than previous 60s)
	defaultDelay := 15 * time.Second

	// Try to parse from error message: "retry in 14s" or "retry after 14.5 seconds"
	re := regexp.MustCompile(`retry\s+(?:in|after)\s+(\d+(?:\.\d+)?)\s*s`)
	if matches := re.FindStringSubmatch(strings.ToLower(errMsg)); len(matches) > 1 {
		if seconds, err := strconv.ParseFloat(matches[1], 64); err == nil {
			delay := time.Duration(seconds * float64(time.Second))
			// Cap at 30 seconds max
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			return delay
		}
	}

	// Also try: "retryDelay": "14s" format
	re2 := regexp.MustCompile(`"retryDelay":\s*"(\d+(?:\.\d+)?)\s*s?"`)
	if matches := re2.FindStringSubmatch(errMsg); len(matches) > 1 {
		if seconds, err := strconv.ParseFloat(matches[1], 64); err == nil {
			delay := time.Duration(seconds * float64(time.Second))
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			return delay
		}
	}

	return defaultDelay
}

// GenerateMultipleContent generates content for multiple platforms
func (s *AIService) GenerateMultipleContent(ctx context.Context, req *ContentGenerationRequest, count int) ([]*GeneratedContent, error) {
	if s.geminiClient == nil {
		return nil, fmt.Errorf("AI service not configured - missing GEMINI_API_KEY")
	}

	contents := make([]*GeneratedContent, 0, count)

	for i := 0; i < count; i++ {
		content, err := s.GenerateContent(ctx, req)
		if err != nil {
			log.Printf("⚠️ Failed to generate content #%d: %v", i+1, err)
			continue
		}
		contents = append(contents, content)

		// Add delay to avoid rate limiting
		if i < count-1 {
			time.Sleep(2 * time.Second)
		}
	}

	if len(contents) == 0 {
		return nil, fmt.Errorf("failed to generate any content")
	}

	log.Printf("✨ [AI] Generated %d pieces of content successfully", len(contents))

	return contents, nil
}

// RegenerateCaptionRequest contains the data needed to regenerate a caption
type RegenerateCaptionRequest struct {
	Brand           *models.BrandProfile
	OriginalCaption string
	Feedback        string
	Theme           string
	Platform        string
	// Persona context for persona-aware regeneration
	PersonaID string // "personal_brand", "product_sales", "content_creator", "local_business"
	UserIntro string // User's self-introduction from discovery flow
	HostName  string // Host/presenter name for personal branding
}

// RegenerateCaption regenerates a caption based on user feedback
func (s *AIService) RegenerateCaption(ctx context.Context, req *RegenerateCaptionRequest) (string, error) {
	if s.geminiClient == nil {
		return "", fmt.Errorf("AI service not configured - missing GEMINI_API_KEY")
	}

	log.Printf("🔄 [AI] Regenerating caption with feedback: %s", req.Feedback)

	// Build regeneration prompt
	prompt := s.buildRegenerationPrompt(req)

	// Use configured Gemini model (defaults to gemini-2.0-flash)
	model := s.geminiClient.GenerativeModel(s.model)
	model.SetTemperature(0.8)
	model.SetTopK(40)
	model.SetTopP(0.95)

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		log.Printf("🔴 [AI] Regeneration error: %v", err)
		return "", fmt.Errorf("AI regeneration failed: %w", err)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("AI returned empty response")
	}

	// Extract the regenerated caption
	newCaption := ""
	for _, part := range resp.Candidates[0].Content.Parts {
		if text, ok := part.(genai.Text); ok {
			newCaption += string(text)
		}
	}

	// Clean up the caption
	newCaption = strings.TrimSpace(newCaption)
	newCaption = strings.Trim(newCaption, "\"")

	log.Printf("✨ [AI] Regenerated caption successfully")

	return newCaption, nil
}

// buildRegenerationPrompt builds the prompt for caption regeneration
// UPDATED: Now persona-aware - different prompts for personal_brand vs product_sales
func (s *AIService) buildRegenerationPrompt(req *RegenerateCaptionRequest) string {
	// Route to persona-specific prompt builder
	switch req.PersonaID {
	case "personal_brand":
		return s.buildPersonalBrandRegenerationPrompt(req)
	case "business_brand": // NEW: B2B/Tech/Corporate brand
		return s.buildBusinessBrandRegenerationPrompt(req)
	case "content_creator":
		return s.buildContentCreatorRegenerationPrompt(req)
	case "local_business":
		return s.buildLocalBusinessRegenerationPrompt(req)
	case "product_sales":
		return s.buildProductSalesRegenerationPrompt(req)
	default:
		// Legacy fallback - use product sales for backwards compatibility
		return s.buildProductSalesRegenerationPrompt(req)
	}
}

// buildPersonalBrandRegenerationPrompt builds prompt for personal branding content
// Focus: Thought leadership, expertise sharing, NO sales, NO prices
func (s *AIService) buildPersonalBrandRegenerationPrompt(req *RegenerateCaptionRequest) string {
	brandContext := ""
	if req.Brand != nil {
		brandContext = fmt.Sprintf(`
===== ຂໍ້ມູນບຸກຄົນ =====
- ຊື່/ແບຣນ: %s
- ອຸດສາຫະກຳ: %s
- ແນະນຳຕົວເອງ: %s
- ເປົ້າໝາຍ: ສ້າງ Personal Brand ໃຫ້ເປັນທີ່ຮູ້ຈັກ
`, req.Brand.Name, req.Brand.Industry, req.UserIntro)
	}

	hostInfo := ""
	if req.HostName != "" {
		hostInfo = fmt.Sprintf("- ຊື່ Host/Presenter: %s\n", req.HostName)
	}

	formatTemplate := `
===== ຮູບແບບ Personal Branding (ບໍ່ແມ່ນຂາຍເຄື່ອງ!) =====

ແຖວ 1: ✨ [ຫົວຂໍ້ທີ່ດຶງດູດ] ✨ (ເລົ່າເລື່ອງ, ຖາມຄຳຖາມ, ແບ່ງປັນຄວາມຮູ້)
ແຖວ 2-4: ເນື້ອຫາຫຼັກ - ແບ່ງປັນປະສົບການ, ຄວາມຮູ້, ບົດຮຽນ, ຄຳແນະນຳ
ແຖວ 5: Call-to-action ແບບ personal (ຄິດແນວໃດ? ເຄີຍມີປະສົບການແບບນີ້ບໍ່? ແຊຣ໌ຄວາມຄິດເຫັນ!)
ແຖວ 6-7: 5-7 hashtag ກ່ຽວກັບ personal brand, expertise, industry

ສຳຄັນຫຼາຍ:
✅ ເນັ້ນຄວາມຊ່ຽວຊານ ແລະ ປະສົບການ
✅ ເລົ່າເລື່ອງສ່ວນຕົວ, ບົດຮຽນທີ່ໄດ້ຮຽນຮູ້
✅ ສ້າງຄວາມໄວ້ວາງໃຈ ແລະ ຄວາມໜ້າເຊື່ອຖື
✅ ກະຕຸ້ນໃຫ້ຄົນຄອມເມັ້ນ, ແຊຣ໌ຄວາມຄິດເຫັນ
❌ ບໍ່ຂາຍສິນຄ້າ, ບໍ່ໃສ່ລາຄາ
❌ ບໍ່ເວົ້າກ່ຽວກັບໂປໂມຊັ່ນ, ສ່ວນຫຼຸດ
❌ ບໍ່ມີ call-to-action ແບບຂາຍເຄື່ອງ`

	prompt := fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາ Personal Branding ມືອາຊີບສຳລັບຕະຫຼາດລາວ.
ນີ້ແມ່ນ PERSONAL BRANDING ບໍ່ແມ່ນຂາຍສິນຄ້າ!

%s%s

ຫົວຂໍ້ເນື້ອຫາ: %s
Platform: %s

ຄຳບັນຍາຍເກົ່າ:
"%s"

ຄຳຕິຊົມຈາກຜູ້ໃຊ້ (ສິ່ງທີ່ຕ້ອງການປ່ຽນແປງ):
"%s"

%s

ໂດຍອີງໃສ່ຄຳຕິຊົມຂອງຜູ້ໃຊ້, ສ້າງຄຳບັນຍາຍໃໝ່:
- ຕອບສະໜອງຕາມຄຳຕິຊົມຂອງຜູ້ໃຊ້
- ຮັກສາແນວຄິດ personal branding (ບໍ່ແມ່ນຂາຍເຄື່ອງ)
- ໃຊ້ນ້ຳສຽງມືອາຊີບແຕ່ເປັນກັນເອງ

ສຳຄັນ: ສົ່ງຄືນພຽງຄຳບັນຍາຍໃໝ່ເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.
`, brandContext, hostInfo, req.Theme, req.Platform, req.OriginalCaption, req.Feedback, formatTemplate)

	return prompt
}

// buildContentCreatorRegenerationPrompt builds prompt for content creators
// Focus: Engagement, entertainment, audience growth, NO direct sales
func (s *AIService) buildContentCreatorRegenerationPrompt(req *RegenerateCaptionRequest) string {
	brandContext := ""
	if req.Brand != nil {
		brandContext = fmt.Sprintf(`
===== ຂໍ້ມູນ Creator =====
- ຊື່/ແບຣນ: %s
- Niche: %s
- ແນະນຳຕົວເອງ: %s
- ເປົ້າໝາຍ: ສ້າງ Content ແລະ ຂະຫຍາຍຖານຜູ້ຕິດຕາມ
`, req.Brand.Name, req.Brand.Industry, req.UserIntro)
	}

	formatTemplate := `
===== ຮູບແບບ Content Creator =====

ແຖວ 1: 🎬 [ຫົວຂໍ້ດຶງດູດ/hook] 🎬
ແຖວ 2-4: ເນື້ອຫາຫຼັກ - ບັນເທີງ, ໃຫ້ຄວາມຮູ້, ເລົ່າເລື່ອງ
ແຖວ 5: CTA ແບບ engagement (ກົດໄລຄ໌ຖ້າເຫັນດີ! ບອກໃນຄອມເມັ້ນ! Tag ໝູ່ທີ່ຕ້ອງເຫັນ!)
ແຖວ 6-7: 5-8 hashtag trending + niche-specific

ສຳຄັນ:
✅ ສ້າງ hook ທີ່ດຶງດູດໃນແຖວທຳອິດ
✅ ເນື້ອຫາບັນເທີງ, ໜ້າສົນໃຈ, ຢາກແຊຣ໌
✅ ກະຕຸ້ນ engagement (like, comment, share)
✅ ໃຊ້ emoji ຫຼາຍ, ສ້າງສັນ
❌ ບໍ່ຂາຍສິນຄ້າໂດຍກົງ
❌ ບໍ່ເນັ້ນໂປໂມຊັ່ນ`

	prompt := fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາ Content Creator ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

%s

ຫົວຂໍ້ເນື້ອຫາ: %s
Platform: %s

ຄຳບັນຍາຍເກົ່າ:
"%s"

ຄຳຕິຊົມຈາກຜູ້ໃຊ້:
"%s"

%s

ສ້າງຄຳບັນຍາຍໃໝ່ຕາມຄຳຕິຊົມ:
- ຮັກສາ vibe ຂອງ content creator
- ເນັ້ນ engagement ບໍ່ແມ່ນຂາຍເຄື່ອງ

ສຳຄັນ: ສົ່ງຄືນພຽງຄຳບັນຍາຍໃໝ່ເທົ່ານັ້ນ.
`, brandContext, req.Theme, req.Platform, req.OriginalCaption, req.Feedback, formatTemplate)

	return prompt
}

// buildLocalBusinessRegenerationPrompt builds prompt for local businesses
// Focus: Community, local charm, visit us, with some promotion
func (s *AIService) buildLocalBusinessRegenerationPrompt(req *RegenerateCaptionRequest) string {
	brandContext := ""
	if req.Brand != nil {
		brandContext = fmt.Sprintf(`
===== ຂໍ້ມູນທຸລະກິດທ້ອງຖິ່ນ =====
- ຊື່ທຸລະກິດ: %s
- ອຸດສາຫະກຳ: %s
- ແນະນຳທຸລະກິດ: %s
- ເປົ້າໝາຍ: ດຶງດູດລູກຄ້າໃນທ້ອງຖິ່ນ
`, req.Brand.Name, req.Brand.Industry, req.UserIntro)
	}

	formatTemplate := `
===== ຮູບແບບ Local Business =====

ແຖວ 1: 🏪 [ຊື່ຮ້ານ/ຫົວຂໍ້ດຶງດູດ] 🏪
ແຖວ 2-3: ອະທິບາຍບັນຍາກາດ, ບໍລິການ, ຈຸດເດັ່ນ
ແຖວ 4: ໂປໂມຊັ່ນພິເສດ ຫຼື ລາຄາ (ຖ້າມີ)
ແຖວ 5: CTA (ມາແວ່ໄດ້ເລີຍ! ເປີດທຸກມື້! ຈອງໂຕະໄດ້ທີ່...)
ແຖວ 6-7: 5-7 hashtag ທ້ອງຖິ່ນ + ຊື່ເມືອງ

ສຳຄັນ:
✅ ເນັ້ນຄວາມເປັນທ້ອງຖິ່ນ ແລະ ຊຸມຊົນ
✅ ສະແດງບັນຍາກາດອົບອຸ່ນ, ເຊື້ອເຊີນ
✅ ກະຕຸ້ນໃຫ້ມາຢ້ຽມຢາມ
✅ ໃສ່ hashtag ຊື່ເມືອງ/ແຂວງ`

	prompt := fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາ Local Business ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

%s

ຫົວຂໍ້ເນື້ອຫາ: %s
Platform: %s

ຄຳບັນຍາຍເກົ່າ:
"%s"

ຄຳຕິຊົມຈາກຜູ້ໃຊ້:
"%s"

%s

ສ້າງຄຳບັນຍາຍໃໝ່ຕາມຄຳຕິຊົມ:
- ຮັກສາຄວາມເປັນທຸລະກິດທ້ອງຖິ່ນ
- ເນັ້ນຄວາມອົບອຸ່ນ, ເຊື້ອເຊີນ

ສຳຄັນ: ສົ່ງຄືນພຽງຄຳບັນຍາຍໃໝ່ເທົ່ານັ້ນ.
`, brandContext, req.Theme, req.Platform, req.OriginalCaption, req.Feedback, formatTemplate)

	return prompt
}

// buildBusinessBrandRegenerationPrompt builds prompt for B2B/Tech/Corporate brands
// Focus: Brand awareness, company culture, customer stories, NOT individual person
func (s *AIService) buildBusinessBrandRegenerationPrompt(req *RegenerateCaptionRequest) string {
	brandContext := ""
	if req.Brand != nil {
		brandContext = fmt.Sprintf(`
===== ຂໍ້ມູນບໍລິສັດ =====
- ຊື່ບໍລິສັດ/ແບຣນ: %s
- ອຸດສາຫະກຳ: %s
- ຄຳອະທິບາຍ: %s
- ເປົ້າໝາຍ: ສ້າງ Brand Awareness ແລະ ຄວາມໜ້າເຊື່ອຖື
`, req.Brand.Name, req.Brand.Industry, req.UserIntro)
	}

	formatTemplate := `
===== ຮູບແບບ Business Brand (ເນັ້ນບໍລິສັດ ບໍ່ແມ່ນຄົນໃດຄົນໜຶ່ງ) =====

ແຖວ 1: 🚀 [ຫົວຂໍ້ກ່ຽວກັບບໍລິສັດ/ແບຣນ] 🚀
ແຖວ 2-4: ເນື້ອຫາຫຼັກ - ເລື່ອງບໍລິສັດ, ພາລະກິດ, ລູກຄ້າ, ຄຸນຄ່າ
ແຖວ 5: Call-to-action ແບບ brand (ຕິດຕາມ, ຮຽນຮູ້ເພີ່ມ, ຮ່ວມງານກັບພວກເຮົາ)
ແຖວ 6-7: 4-6 hashtag ກ່ຽວກັບ brand, ອຸດສາຫະກຳ

ສຳຄັນຫຼາຍ:
✅ ໃຊ້ "ພວກເຮົາ" ບໍ່ແມ່ນ "ຂ້ອຍ" (ເວົ້າໃນນາມບໍລິສັດ)
✅ ເນັ້ນເລື່ອງບໍລິສັດ, ພາລະກິດ, ຄຸນຄ່າ
✅ ແບ່ງປັນເລື່ອງລູກຄ້າ, case studies, ຄວາມສຳເລັດ
✅ ສະແດງວັດທະນະທຳບໍລິສັດ, ທີມງານ
✅ ສ້າງຄວາມໜ້າເຊື່ອຖື ແລະ ຄວາມເປັນມືອາຊີບ
❌ ບໍ່ເນັ້ນຄົນໃດຄົນໜຶ່ງເປັນພິເສດ (ນີ້ບໍ່ແມ່ນ personal brand)
❌ ບໍ່ຂາຍສິນຄ້າໂດຍກົງ, ບໍ່ໃສ່ລາຄາ
❌ ບໍ່ເວົ້າກ່ຽວກັບໂປໂມຊັ່ນ (ນີ້ແມ່ນ brand building)`

	prompt := fmt.Sprintf(`ທ່ານເປັນນັກສ້າງເນື້ອຫາ Business Brand Building ມືອາຊີບສຳລັບຕະຫຼາດລາວ.
ນີ້ແມ່ນ BUSINESS BRAND - ເນັ້ນບໍລິສັດ ບໍ່ແມ່ນ personal brand ຫຼື ຂາຍສິນຄ້າ!

%s

ຫົວຂໍ້ເນື້ອຫາ: %s
Platform: %s

ຄຳບັນຍາຍເກົ່າ:
"%s"

ຄຳຕິຊົມຈາກຜູ້ໃຊ້ (ສິ່ງທີ່ຕ້ອງການປ່ຽນແປງ):
"%s"

%s

ໂດຍອີງໃສ່ຄຳຕິຊົມຂອງຜູ້ໃຊ້, ສ້າງຄຳບັນຍາຍໃໝ່:
- ຕອບສະໜອງຕາມຄຳຕິຊົມຂອງຜູ້ໃຊ້
- ຮັກສາແນວຄິດ business brand (ໃນນາມບໍລິສັດ)
- ໃຊ້ນ້ຳສຽງມືອາຊີບ, ໜ້າເຊື່ອຖື

ສຳຄັນ: ສົ່ງຄືນພຽງຄຳບັນຍາຍໃໝ່ເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.
`, brandContext, req.Theme, req.Platform, req.OriginalCaption, req.Feedback, formatTemplate)

	return prompt
}

// buildProductSalesRegenerationPrompt builds prompt for product sales/e-commerce
// Focus: Sales, prices, promotions, CTAs to buy
func (s *AIService) buildProductSalesRegenerationPrompt(req *RegenerateCaptionRequest) string {
	brandContext := ""
	if req.Brand != nil {
		brandContext = fmt.Sprintf(`
===== ຂໍ້ມູນແບຣນ =====
- ຊື່ແບຣນ: %s
- ອຸດສາຫະກຳ: %s
- Tone: %s
`, req.Brand.Name, req.Brand.Industry, req.Brand.Tone)
	}

	formatTemplate := `
===== ຮູບແບບຂາຍສິນຄ້າ (E-commerce Style) =====

ແຖວ 1: ✨ [ຊື່ສິນຄ້າ/ແບຣນ] ✨ (ພ້ອມ emoji ດຶງດູດ)
ແຖວ 2-3: ອະທິບາຍຜົນປະໂຫຍດ/ຄຸນສົມບັດຫຼັກ 2-3 ຂໍ້
ແຖວ 4: 💰 ລາຄາ: [ລາຄາ] ກີບ (ຖ້າມີໂປຣໂມຊັ່ນໃຫ້ບອກ)
ແຖວ 5: 📦 Call-to-action (ສັ່ງຊື້ດຽວນີ້, inbox ມາເລີຍ, ສົ່ງຟຣີ!)
ແຖວ 6-7: 6-8 hashtag ພາສາລາວທີ່ກ່ຽວຂ້ອງ

ສຳຄັນ:
✅ ເນັ້ນຈຸດເດັ່ນ ແລະ ປະໂຫຍດຂອງສິນຄ້າ
✅ ໃສ່ລາຄາ ແລະ ໂປໂມຊັ່ນ
✅ ມີ call-to-action ທີ່ຊັດເຈນ
✅ ໃຊ້ emoji 4-6 ອັນ
✅ ຂຽນແບບຄົນລາວຂາຍເຄື່ອງໃນ Facebook`

	prompt := fmt.Sprintf(`ທ່ານເປັນນັກການຕະຫຼາດຂາຍສິນຄ້າມືອາຊີບສຳລັບຕະຫຼາດລາວ.

%s

ຫົວຂໍ້ເນື້ອຫາ: %s
Platform: %s

ຄຳບັນຍາຍເກົ່າ:
"%s"

ຄຳຕິຊົມຈາກຜູ້ໃຊ້:
"%s"

%s

ສ້າງຄຳບັນຍາຍໃໝ່ຕາມຄຳຕິຊົມ:
- ຮັກສາຫົວຂໍ້ ແລະ ຂໍ້ຄວາມຫຼັກ
- ຕ້ອງເປັນ 4-5 ແຖວ + hashtag

ສຳຄັນ: ສົ່ງຄືນພຽງຄຳບັນຍາຍໃໝ່ເທົ່ານັ້ນ.
`, brandContext, req.Theme, req.Platform, req.OriginalCaption, req.Feedback, formatTemplate)

	return prompt
}
