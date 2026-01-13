package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"mime/multipart"
	"strings"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/generative-ai-go/genai"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InstantPostService handles instant post generation and publishing
type InstantPostService struct {
	db              *gorm.DB
	aiService       *AIService
	s3Service       *S3Service
	facebookService *FacebookService
	posterService   *SocialPosterService
	encryptionKey   string
}

// NewInstantPostService creates a new instant post service
func NewInstantPostService(
	db *gorm.DB,
	aiService *AIService,
	s3Service *S3Service,
	facebookService *FacebookService,
	encryptionKey string,
) *InstantPostService {
	posterService := NewSocialPosterService()
	posterService.SetFacebookService(facebookService)

	return &InstantPostService{
		db:              db,
		aiService:       aiService,
		s3Service:       s3Service,
		facebookService: facebookService,
		posterService:   posterService,
		encryptionKey:   encryptionKey,
	}
}

// UploadInstantPostImage uploads an image for instant post to S3
func (s *InstantPostService) UploadInstantPostImage(file *multipart.FileHeader, brandID uuid.UUID) (string, error) {
	if s.s3Service == nil {
		return "", fmt.Errorf("S3 service not configured")
	}

	// Generate a unique folder path: instant-posts/{brand_id}/{timestamp}
	folder := fmt.Sprintf("instant-posts/%s/%d", brandID.String(), time.Now().Unix())
	
	// Upload using S3 service - returns (key, url, error)
	_, url, err := s.s3Service.UploadFile(file, folder)
	if err != nil {
		return "", fmt.Errorf("failed to upload image to S3: %w", err)
	}

	log.Printf("✅ [INSTANT POST] Image uploaded to S3: %s", url)
	return url, nil
}

// GenerateContentRequest represents a request to generate instant post content
type GenerateContentRequest struct {
	BrandID        uuid.UUID
	UserID         uuid.UUID
	Platform       string
	Prompt         string
	UploadedImages []string // Optional: URLs of user-uploaded images (max 3, takes priority over AI-generated)
}

// GenerateContentResponse represents the response from content generation
type GenerateContentResponse struct {
	SessionID         uuid.UUID `json:"session_id"`
	GeneratedText     string    `json:"generated_text"`
	GeneratedHashtags []string  `json:"generated_hashtags"`
	ImageURL          string    `json:"image_url"`            // Primary image (backward compat)
	ImageURLs         []string  `json:"image_urls"`           // All image URLs
	ImageDescription  string    `json:"image_description"`
	Status            string    `json:"status"`
}

// InstantPostGeneratedContent represents AI-generated content for instant post
type InstantPostGeneratedContent struct {
	Caption          string   `json:"caption"`
	Hashtags         []string `json:"hashtags"`
	ImageDescription string   `json:"image_description"`
}

// GenerateContent generates AI content for an instant post
func (s *InstantPostService) GenerateContent(ctx context.Context, req *GenerateContentRequest) (*GenerateContentResponse, error) {
	log.Printf("🚀 [INSTANT POST] Starting content generation for brand %s", req.BrandID)

	// Get brand details
	var brand models.BrandProfile
	if err := s.db.First(&brand, req.BrandID).Error; err != nil {
		return nil, fmt.Errorf("brand not found: %w", err)
	}

	// Get products for context
	var products []models.Product
	s.db.Where("brand_id = ? AND status = ?", req.BrandID, models.ProductStatusActive).
		Limit(5).
		Find(&products)

	// Create session record
	session := &models.InstantPostSession{
		BrandID:    req.BrandID,
		UserID:     req.UserID,
		Platform:   req.Platform,
		UserPrompt: req.Prompt,
		Status:     models.InstantPostStatusGenerating,
	}

	if err := s.db.Create(session).Error; err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	log.Printf("📝 [INSTANT POST] Session %s created, generating content...", session.ID)

	// Generate AI content
	content, err := s.generateAIContent(ctx, &brand, products, req.Prompt, req.Platform)
	if err != nil {
		// Check if it's a quota error - use mock content for testing
		errStr := err.Error()
		if strings.Contains(errStr, "429") || 
		   strings.Contains(errStr, "quota") || 
		   strings.Contains(errStr, "rate limit") ||
		   strings.Contains(errStr, "exceeded") {
			log.Printf("⚠️ [INSTANT POST] AI quota exceeded, using mock content for testing")
			content = s.generateMockContent(&brand, req.Prompt, req.Platform)
		} else {
			session.MarkAsFailed(err.Error())
			s.db.Save(session)
			return nil, fmt.Errorf("AI generation failed: %w", err)
		}
	}

	// Use uploaded images if provided, otherwise generate/use placeholder
	var imageURLs []string
	if len(req.UploadedImages) > 0 {
		// User provided images - use them directly
		imageURLs = req.UploadedImages
		log.Printf("📷 [INSTANT POST] Using %d user-uploaded images", len(imageURLs))
	} else {
		// Try to generate image with AI
		imageURL, err := s.aiService.GenerateImage(ctx, content.ImageDescription)
		if err != nil {
			log.Printf("⚠️ [INSTANT POST] Image generation failed: %v (using placeholder)", err)
			// Use a direct placeholder image URL that Facebook can access
			imageURL = "https://placehold.co/800x800/6366f1/white?text=Test+Post"
		}
		imageURLs = []string{imageURL}
	}

	// Update session with generated content
	hashtagsJSON, _ := json.Marshal(content.Hashtags)
	imageURLsJSON, _ := json.Marshal(imageURLs)
	session.GeneratedText = content.Caption
	session.GeneratedHashtags = string(hashtagsJSON)
	session.ImageDescription = content.ImageDescription
	session.ImageURLs = string(imageURLsJSON)
	// Also set primary ImageURL for backward compatibility
	if len(imageURLs) > 0 {
		session.ImageURL = &imageURLs[0]
	}
	session.MarkAsReady()

	if err := s.db.Save(session).Error; err != nil {
		return nil, fmt.Errorf("failed to update session: %w", err)
	}

	log.Printf("✅ [INSTANT POST] Content generated for session %s with %d images", session.ID, len(imageURLs))

	// Return primary image URL for backward compat
	primaryImageURL := ""
	if len(imageURLs) > 0 {
		primaryImageURL = imageURLs[0]
	}

	return &GenerateContentResponse{
		SessionID:         session.ID,
		GeneratedText:     content.Caption,
		GeneratedHashtags: content.Hashtags,
		ImageURL:          primaryImageURL,
		ImageURLs:         imageURLs,
		ImageDescription:  content.ImageDescription,
		Status:            string(session.Status),
	}, nil
}

// generateMockContent creates mock content for testing when AI quota is exceeded
func (s *InstantPostService) generateMockContent(brand *models.BrandProfile, userPrompt, platform string) *InstantPostGeneratedContent {
	brandName := "Your Brand"
	if brand != nil && brand.Name != "" {
		brandName = brand.Name
	}

	// Create engaging mock caption based on the user prompt
	caption := fmt.Sprintf("✨ %s\n\n%s brings you something special today! 🎉\n\nWe're excited to share this with our amazing community. Your support means everything to us!\n\n💬 What do you think? Let us know in the comments below!\n\n[MOCK CONTENT - AI quota exceeded, this is test content]",
		userPrompt,
		brandName,
	)

	hashtags := []string{
		"business",
		"socialmedia",
		"contentcreation",
		"marketing",
		"testpost",
	}

	imageDescription := fmt.Sprintf("A professional, eye-catching social media image for %s. Modern design with vibrant colors, clean typography, and engaging visuals that represent: %s",
		brandName,
		userPrompt,
	)

	log.Printf("🎭 [INSTANT POST] Generated mock content for testing")

	return &InstantPostGeneratedContent{
		Caption:          caption,
		Hashtags:         hashtags,
		ImageDescription: imageDescription,
	}
}

// generateAIContent uses Gemini to generate content for instant post
func (s *InstantPostService) generateAIContent(ctx context.Context, brand *models.BrandProfile, products []models.Product, userPrompt, platform string) (*InstantPostGeneratedContent, error) {
	if s.aiService == nil || s.aiService.geminiClient == nil {
		return nil, fmt.Errorf("AI service not configured")
	}

	// Build context for AI
	productContext := ""
	if len(products) > 0 {
		productContext = "\n\nAvailable products:\n"
		for _, p := range products {
			name := p.GetDisplayName()
			price := p.GetFormattedPrice()
			if price != "" {
				productContext += fmt.Sprintf("- %s (%s)\n", name, price)
			} else {
				productContext += fmt.Sprintf("- %s\n", name)
			}
		}
	}

	prompt := fmt.Sprintf(`You are a professional social media content creator.

BRAND: %s
INDUSTRY: %s  
TONE: %s
PLATFORM: %s%s

USER REQUEST: %s

Create engaging social media content based on the user's request. Generate:
1. A captivating caption (appropriate length for %s - keep it engaging)
2. 3-5 relevant hashtags (without # symbol)
3. A detailed image description for AI image generation (describe visuals, mood, colors, composition)

The content should:
- Match the brand's tone (%s)
- Be optimized for %s platform
- Be engaging and authentic
- Include relevant emojis where appropriate`,
		brand.Name,
		brand.Industry,
		brand.Tone,
		platform,
		productContext,
		userPrompt,
		platform,
		brand.Tone,
		platform,
	)

	// Use Gemini to generate content - NO hardcoded model! Use configured model from AIService
	model := s.aiService.GetGenerativeModel()
	if model == nil {
		return nil, fmt.Errorf("AI service not properly initialized - GEMINI_MODEL must be configured in .env")
	}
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
			"hashtags": {
				Type: genai.TypeArray,
				Items: &genai.Schema{
					Type: genai.TypeString,
				},
				Description: "Relevant hashtags without # symbol",
			},
			"image_description": {
				Type:        genai.TypeString,
				Description: "Detailed description for image generation",
			},
		},
		Required: []string{"caption", "hashtags", "image_description"},
	}

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("AI generation failed: %w", err)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("no content generated")
	}

	// Parse response
	jsonStr := fmt.Sprintf("%v", resp.Candidates[0].Content.Parts[0])

	var content InstantPostGeneratedContent
	if err := json.Unmarshal([]byte(jsonStr), &content); err != nil {
		return nil, fmt.Errorf("failed to parse AI response: %w", err)
	}

	log.Printf("✨ [INSTANT POST] AI generated: caption=%d chars, hashtags=%d, image_desc=%d chars",
		len(content.Caption), len(content.Hashtags), len(content.ImageDescription))

	return &content, nil
}

// RegenerateText regenerates only the text content
func (s *InstantPostService) RegenerateText(ctx context.Context, sessionID uuid.UUID) (*GenerateContentResponse, error) {
	var session models.InstantPostSession
	if err := s.db.Preload("Brand").First(&session, sessionID).Error; err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}

	if !session.IsEditable() {
		return nil, fmt.Errorf("session is not editable (status: %s)", session.Status)
	}

	// Get products for context
	var products []models.Product
	s.db.Where("brand_id = ? AND status = ?", session.BrandID, models.ProductStatusActive).
		Limit(5).
		Find(&products)

	// Regenerate content
	content, err := s.generateAIContent(ctx, &session.Brand, products, session.UserPrompt, session.Platform)
	if err != nil {
		return nil, fmt.Errorf("failed to regenerate content: %w", err)
	}

	// Update session
	hashtagsJSON, _ := json.Marshal(content.Hashtags)
	session.GeneratedText = content.Caption
	session.GeneratedHashtags = string(hashtagsJSON)
	session.ImageDescription = content.ImageDescription

	if err := s.db.Save(&session).Error; err != nil {
		return nil, fmt.Errorf("failed to update session: %w", err)
	}

	imageURL := ""
	if session.ImageURL != nil {
		imageURL = *session.ImageURL
	}

	log.Printf("✅ [INSTANT POST] Text regenerated for session %s", session.ID)

	return &GenerateContentResponse{
		SessionID:        session.ID,
		GeneratedText:    content.Caption,
		GeneratedHashtags: content.Hashtags,
		ImageURL:         imageURL,
		ImageDescription: content.ImageDescription,
		Status:           string(session.Status),
	}, nil
}

// RegenerateImage regenerates only the image
func (s *InstantPostService) RegenerateImage(ctx context.Context, sessionID uuid.UUID) (*GenerateContentResponse, error) {
	var session models.InstantPostSession
	if err := s.db.First(&session, sessionID).Error; err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}

	if !session.IsEditable() {
		return nil, fmt.Errorf("session is not editable (status: %s)", session.Status)
	}

	// Generate new image using existing description
	imageURL, err := s.aiService.GenerateImage(ctx, session.ImageDescription)
	if err != nil {
		return nil, fmt.Errorf("failed to regenerate image: %w", err)
	}

	// Update session
	session.ImageURL = &imageURL
	if err := s.db.Save(&session).Error; err != nil {
		return nil, fmt.Errorf("failed to update session: %w", err)
	}

	var hashtags []string
	if session.GeneratedHashtags != "" {
		json.Unmarshal([]byte(session.GeneratedHashtags), &hashtags)
	}

	log.Printf("✅ [INSTANT POST] Image regenerated for session %s", session.ID)

	return &GenerateContentResponse{
		SessionID:        session.ID,
		GeneratedText:    session.GeneratedText,
		GeneratedHashtags: hashtags,
		ImageURL:         imageURL,
		ImageDescription: session.ImageDescription,
		Status:           string(session.Status),
	}, nil
}

// PublishRequest represents a request to publish an instant post
type PublishRequest struct {
	SessionID          uuid.UUID
	FinalText          string
	SocialConnectionID uuid.UUID
}

// PublishResponse represents the response from publishing
type PublishResponse struct {
	Success        bool   `json:"success"`
	ExternalPostID string `json:"external_post_id,omitempty"`
	PostURL        string `json:"post_url,omitempty"`
	ErrorMessage   string `json:"error_message,omitempty"`
}

// Publish publishes the instant post to social media
func (s *InstantPostService) Publish(ctx context.Context, req *PublishRequest) (*PublishResponse, error) {
	log.Printf("📤 [INSTANT POST] Publishing session %s to social media", req.SessionID)

	var session models.InstantPostSession
	if err := s.db.First(&session, req.SessionID).Error; err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}

	if !session.IsPublishable() {
		return &PublishResponse{
			Success:      false,
			ErrorMessage: fmt.Sprintf("Session is not publishable (status: %s)", session.Status),
		}, nil
	}

	// Get social connection
	var connection models.SocialConnection
	if err := s.db.First(&connection, req.SocialConnectionID).Error; err != nil {
		return &PublishResponse{
			Success:      false,
			ErrorMessage: "Social connection not found",
		}, nil
	}

	// Update session with final text and connection
	if req.FinalText != "" {
		session.FinalText = req.FinalText
	}
	session.SocialConnectionID = &req.SocialConnectionID
	session.MarkAsPublishing()
	s.db.Save(&session)

	// Decrypt access token
	accessToken, err := connection.DecryptToken(s.encryptionKey)
	if err != nil {
		session.MarkAsFailed("Failed to decrypt access token")
		s.db.Save(&session)
		return &PublishResponse{
			Success:      false,
			ErrorMessage: "Failed to decrypt access token",
		}, nil
	}

	// Get image URLs from session
	imageURLs := session.GetImageURLs()
	
	// Fix problematic image URLs (redirects don't work with Facebook)
	for i, url := range imageURLs {
		if strings.Contains(url, "picsum.photos") {
			log.Printf("⚠️ [INSTANT POST] Detected picsum URL (uses redirects), replacing with direct placeholder")
			imageURLs[i] = "https://placehold.co/800x800/6366f1/white?text=Test+Post"
		}
	}
	
	// Create a temporary Post model for the poster service
	tempPost := &models.Post{
		Caption:        session.GetFinalText(),
		PlatformTarget: session.Platform,
	}
	
	// Set post type and images based on count
	if len(imageURLs) > 1 {
		tempPost.PostType = "carousel"
		// For carousel posts, we need to set the Images JSON field
		// Convert imageURLs to JSON format: [{"url": "..."}, {"url": "..."}, ...]
		var imagesData []map[string]interface{}
		for _, url := range imageURLs {
			imagesData = append(imagesData, map[string]interface{}{"url": url})
		}
		imagesJSON, _ := json.Marshal(imagesData)
		tempPost.Images = imagesJSON
		// Also set primary image URL for backward compatibility
		tempPost.ImageURL = imageURLs[0]
	} else if len(imageURLs) == 1 {
		tempPost.PostType = "single_image"
		tempPost.ImageURL = imageURLs[0]
	} else {
		tempPost.PostType = "text_only"
		tempPost.ImageURL = ""
	}

	// Log what we're about to post
	log.Printf("📤 [INSTANT POST] Posting to Facebook:")
	log.Printf("   Page ID: %s", connection.ProviderAccountID)
	log.Printf("   Caption: %d chars", len(tempPost.Caption))
	log.Printf("   Post Type: %s", tempPost.PostType)
	log.Printf("   Image URLs: %d images", len(imageURLs))
	log.Printf("   Access Token: %s...%s", accessToken[:10], accessToken[len(accessToken)-5:])

	// Post to social media
	result, err := s.posterService.PostToFacebook(&connection, tempPost, accessToken)
	
	// If image posting fails, try text-only post
	if (err != nil || !result.Success) && len(imageURLs) > 0 {
		log.Printf("⚠️ [INSTANT POST] Image post failed, trying text-only post...")
		tempPost.ImageURL = ""
		tempPost.PostType = "text_only"
		result, err = s.posterService.PostToFacebook(&connection, tempPost, accessToken)
	}
	
	if err != nil || !result.Success {
		errorMsg := "Failed to post to Facebook"
		if err != nil {
			errorMsg = err.Error()
		} else if result.ErrorMessage != "" {
			errorMsg = result.ErrorMessage
		}

		log.Printf("🔴 [INSTANT POST] Facebook posting failed: %s", errorMsg)
		session.MarkAsFailed(errorMsg)
		s.db.Save(&session)

		return &PublishResponse{
			Success:      false,
			ErrorMessage: errorMsg,
		}, nil
	}

	// Build post URL
	postURL := fmt.Sprintf("https://facebook.com/%s", result.ExternalPostID)

	// Update session as published
	session.MarkAsPublished(result.ExternalPostID, postURL)
	s.db.Save(&session)

	log.Printf("✅ [INSTANT POST] Session %s published successfully (post ID: %s)", session.ID, result.ExternalPostID)

	return &PublishResponse{
		Success:        true,
		ExternalPostID: result.ExternalPostID,
		PostURL:        postURL,
	}, nil
}

// GetSession retrieves a session by ID
func (s *InstantPostService) GetSession(sessionID uuid.UUID) (*models.InstantPostSession, error) {
	var session models.InstantPostSession
	if err := s.db.First(&session, sessionID).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// GetSessionHistory retrieves instant post history for a brand
func (s *InstantPostService) GetSessionHistory(brandID uuid.UUID, limit int) ([]models.InstantPostSession, error) {
	var sessions []models.InstantPostSession
	query := s.db.Where("brand_id = ?", brandID).Order("created_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if err := query.Find(&sessions).Error; err != nil {
		return nil, err
	}
	return sessions, nil
}

// UpdateSessionText updates the text in a session
func (s *InstantPostService) UpdateSessionText(sessionID uuid.UUID, newText string) error {
	var session models.InstantPostSession
	if err := s.db.First(&session, sessionID).Error; err != nil {
		return fmt.Errorf("session not found: %w", err)
	}

	if !session.IsEditable() {
		return fmt.Errorf("session is not editable")
	}

	session.FinalText = newText
	return s.db.Save(&session).Error
}

// HasConnectedSocialAccount checks if brand has a connected Facebook page
func (s *InstantPostService) HasConnectedSocialAccount(brandID uuid.UUID, platform string) (*models.SocialConnection, error) {
	var connection models.SocialConnection
	query := s.db.Where("brand_id = ? AND platform = ?", brandID, platform)
	
	// For facebook, also check for facebook_page connections
	if strings.ToLower(platform) == "facebook" {
		query = s.db.Where("brand_id = ? AND (platform = ? OR platform = ?)", brandID, "facebook", "facebook_page")
	}
	
	if err := query.First(&connection).Error; err != nil {
		return nil, err
	}
	return &connection, nil
}

