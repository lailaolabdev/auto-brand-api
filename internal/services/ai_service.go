package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"cloud.google.com/go/vertexai/genai"
	"github.com/digital-artisan/auto-brand-api/internal/models"
)

// AIService handles AI content generation using Google Vertex AI
type AIService struct {
	projectID    string
	location     string
	geminiClient *genai.Client
}

// NewAIService creates a new AI service instance
func NewAIService(projectID, location string) (*AIService, error) {
	if projectID == "" {
		log.Println("⚠️ GCP_PROJECT_ID not configured. AI generation will not work.")
		return &AIService{projectID: projectID, location: location}, nil
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, projectID, location)
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	log.Println("✅ AI service initialized")

	return &AIService{
		projectID:    projectID,
		location:     location,
		geminiClient: client,
	}, nil
}

// ContentGenerationRequest represents a content generation request
type ContentGenerationRequest struct {
	Brand  *models.BrandProfile
	Assets []models.BrandAsset
}

// GeneratedContent represents AI-generated content
type GeneratedContent struct {
	Caption          string   `json:"caption"`
	ImageDescription string   `json:"image_description"`
	HashTags         []string `json:"hash_tags"`
	Platform         string   `json:"platform"`
}

// GenerateContent generates social media content using Gemini Pro Vision
func (s *AIService) GenerateContent(ctx context.Context, req *ContentGenerationRequest) (*GeneratedContent, error) {
	if s.geminiClient == nil {
		return nil, fmt.Errorf("AI service not configured")
	}

	// Build prompt with brand context
	prompt := s.buildPrompt(req.Brand, req.Assets)

	// Call Gemini Pro Vision
	model := s.geminiClient.GenerativeModel("gemini-1.5-pro")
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

	return &content, nil
}

// GenerateImage generates an image using Imagen (placeholder for now)
func (s *AIService) GenerateImage(ctx context.Context, description string) (string, error) {
	if s.projectID == "" {
		return "", fmt.Errorf("AI service not configured")
	}

	// TODO: Implement actual Imagen API call
	// For now, return a placeholder URL
	// In production, this would:
	// 1. Call Imagen API with the description
	// 2. Get the generated image bytes
	// 3. Upload to S3
	// 4. Return the S3 URL

	log.Printf("🎨 [AI] Would generate image with description: %s", description)

	// Placeholder implementation
	placeholderURL := fmt.Sprintf("https://placeholder.com/generated-image-%d.jpg", time.Now().Unix())

	return placeholderURL, nil
}

// buildPrompt constructs a detailed prompt for Gemini
func (s *AIService) buildPrompt(brand *models.BrandProfile, assets []models.BrandAsset) string {
	assetCount := len(assets)
	assetTypes := "no assets"
	if assetCount > 0 {
		assetTypes = fmt.Sprintf("%d assets", assetCount)
		// Could analyze asset types here
	}

	prompt := fmt.Sprintf(`You are a professional social media content creator for small businesses.

BRAND INFORMATION:
- Brand Name: %s
- Industry: %s
- Brand Tone: %s
- Available Assets: %s

TASK:
Create engaging social media content for this brand. Generate:
1. A captivating caption (50-150 characters) that matches the brand tone
2. A detailed image description for AI image generation (describe visual elements, colors, mood, composition)
3. 3-5 relevant hashtags
4. Select the best platform (facebook, instagram, or tiktok) for this content

GUIDELINES:
- Caption should be engaging, authentic, and match the %s tone
- Image description should be detailed enough for image generation AI
- Include emojis where appropriate for the platform
- Hashtags should be relevant to %s industry
- Consider current trends and best practices

Generate creative, on-brand content that will engage the target audience.`,
		brand.Name,
		brand.Industry,
		brand.Tone,
		assetTypes,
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

// GenerateMultipleContent generates content for multiple platforms
func (s *AIService) GenerateMultipleContent(ctx context.Context, req *ContentGenerationRequest, count int) ([]*GeneratedContent, error) {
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

	return contents, nil
}
