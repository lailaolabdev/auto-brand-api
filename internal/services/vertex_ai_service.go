package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2/google"
)

// VertexAIService provides production-grade AI services via Google Cloud Vertex AI
// Use this for production deployments instead of the simple Gemini API
//
// Benefits over Gemini API:
// - Service account authentication (more secure, no API key exposure)
// - Higher rate limits and better scalability
// - SLA guarantees (99.9%+ uptime)
// - Access to Imagen 3 (best image generation model)
// - Data residency controls and VPC support
// - Better monitoring and logging integration
type VertexAIService struct {
	projectID   string
	location    string // e.g., "us-central1", "asia-southeast1"
	textModel   string // e.g., "gemini-2.0-flash"
	imageModel  string // e.g., "imagen-3.0-generate-002"
	s3Service   *S3Service
	httpClient  *http.Client
	tokenSource *google.Credentials
	rateLimiter *RateLimiter
}

// VertexAIConfig contains configuration for Vertex AI service
type VertexAIConfig struct {
	ProjectID             string
	Location              string
	TextModel             string
	ImageModel            string
	ServiceAccountKeyPath string // Path to service account JSON key file
}

// Vertex AI request/response structures
type vertexTextRequest struct {
	Contents         []vertexContent         `json:"contents"`
	GenerationConfig *vertexGenerationConfig `json:"generationConfig,omitempty"`
	SafetySettings   []vertexSafetySetting   `json:"safetySettings,omitempty"`
}

type vertexContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []vertexPart `json:"parts"`
}

type vertexPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *vertexInlineData `json:"inlineData,omitempty"`
}

type vertexInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type vertexGenerationConfig struct {
	Temperature        float64  `json:"temperature,omitempty"`
	TopK               int      `json:"topK,omitempty"`
	TopP               float64  `json:"topP,omitempty"`
	MaxOutputTokens    int      `json:"maxOutputTokens,omitempty"`
	ResponseModalities []string `json:"responseModalities,omitempty"`
}

type vertexSafetySetting struct {
	Category  string `json:"category"`
	Threshold string `json:"threshold"`
}

type vertexTextResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text       string `json:"text,omitempty"`
				InlineData *struct {
					MimeType string `json:"mimeType"`
					Data     string `json:"data"`
				} `json:"inlineData,omitempty"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Imagen 3 request structure for Vertex AI
type imagen3Request struct {
	Instances  []imagen3Instance `json:"instances"`
	Parameters imagen3Parameters `json:"parameters"`
}

type imagen3Instance struct {
	Prompt string `json:"prompt"`
}

type imagen3Parameters struct {
	SampleCount      int    `json:"sampleCount"`
	AspectRatio      string `json:"aspectRatio,omitempty"`
	NegativePrompt   string `json:"negativePrompt,omitempty"`
	PersonGeneration string `json:"personGeneration,omitempty"`
	SafetySetting    string `json:"safetySetting,omitempty"`
	AddWatermark     bool   `json:"addWatermark"`
}

type imagen3Response struct {
	Predictions []struct {
		BytesBase64Encoded string `json:"bytesBase64Encoded"`
		MimeType           string `json:"mimeType"`
	} `json:"predictions"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// NewVertexAIService creates a new Vertex AI service for production use
// IMPORTANT: All model names are REQUIRED - NO hardcoded defaults!
// Requires Google Cloud service account credentials
func NewVertexAIService(config *VertexAIConfig, s3Service *S3Service) (*VertexAIService, error) {
	if config.ProjectID == "" {
		return nil, fmt.Errorf("VERTEX_PROJECT_ID is required")
	}

	// Default location (this is okay to default)
	if config.Location == "" {
		config.Location = "us-central1"
	}

	// STRICT validation - NO defaults for models!
	if config.TextModel == "" {
		return nil, fmt.Errorf("VERTEX_TEXT_MODEL is required - NO hardcoded defaults allowed. Set VERTEX_TEXT_MODEL in .env")
	}
	if config.ImageModel == "" {
		return nil, fmt.Errorf("VERTEX_IMAGE_MODEL is required - NO hardcoded defaults allowed. Set VERTEX_IMAGE_MODEL in .env")
	}

	// Get default credentials (from GOOGLE_APPLICATION_CREDENTIALS env var or service account)
	ctx := context.Background()
	creds, err := google.FindDefaultCredentials(ctx,
		"https://www.googleapis.com/auth/cloud-platform",
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get Google Cloud credentials: %w", err)
	}

	service := &VertexAIService{
		projectID:   config.ProjectID,
		location:    config.Location,
		textModel:   config.TextModel,
		imageModel:  config.ImageModel,
		s3Service:   s3Service,
		httpClient:  &http.Client{Timeout: 120 * time.Second},
		tokenSource: creds,
		rateLimiter: NewRateLimiter(2), // 2 seconds between requests (more headroom for production)
	}

	log.Printf("✅ [VERTEX_AI] Service initialized for production")
	log.Printf("   📍 Project: %s", config.ProjectID)
	log.Printf("   🌍 Location: %s", config.Location)
	log.Printf("   📝 Text Model: %s", config.TextModel)
	log.Printf("   🎨 Image Model: %s", config.ImageModel)

	return service, nil
}

// GetProviderName returns the provider name for logging
func (s *VertexAIService) GetProviderName() string {
	return "Vertex AI (Production)"
}

// IsConfigured checks if the service is properly configured
func (s *VertexAIService) IsConfigured() bool {
	return s.projectID != "" && s.tokenSource != nil
}

// getAccessToken gets a valid access token for API calls
func (s *VertexAIService) getAccessToken(ctx context.Context) (string, error) {
	token, err := s.tokenSource.TokenSource.Token()
	if err != nil {
		return "", fmt.Errorf("failed to get access token: %w", err)
	}
	return token.AccessToken, nil
}

// GenerateText generates text using Vertex AI Gemini
func (s *VertexAIService) GenerateText(ctx context.Context, prompt string) (string, error) {
	if !s.IsConfigured() {
		return "", fmt.Errorf("Vertex AI not configured")
	}

	// Rate limiting
	s.rateLimiter.Wait()

	log.Printf("📝 [VERTEX_AI] Generating text with %s...", s.textModel)

	// Build request
	req := &vertexTextRequest{
		Contents: []vertexContent{
			{Parts: []vertexPart{{Text: prompt}}},
		},
		GenerationConfig: &vertexGenerationConfig{
			Temperature:     0.9,
			TopK:            40,
			TopP:            0.95,
			MaxOutputTokens: 500,
		},
		SafetySettings: []vertexSafetySetting{
			{Category: "HARM_CATEGORY_HARASSMENT", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_HATE_SPEECH", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_SEXUALLY_EXPLICIT", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_DANGEROUS_CONTENT", Threshold: "BLOCK_ONLY_HIGH"},
		},
	}

	// Build endpoint URL
	endpoint := fmt.Sprintf(
		"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent",
		s.location, s.projectID, s.location, s.textModel,
	)

	// Make request
	respBody, err := s.makeRequest(ctx, endpoint, req)
	if err != nil {
		return "", err
	}

	// Parse response
	var resp vertexTextResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if resp.Error != nil {
		return "", fmt.Errorf("API error: %s", resp.Error.Message)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("no content generated")
	}

	text := resp.Candidates[0].Content.Parts[0].Text
	log.Printf("✅ [VERTEX_AI] Text generated successfully")
	return text, nil
}

// GenerateImage generates an image using Vertex AI Imagen 3
func (s *VertexAIService) GenerateImage(ctx context.Context, prompt string, referenceURLs []string) (*GeneratedImage, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("Vertex AI not configured")
	}

	// Rate limiting
	s.rateLimiter.Wait()

	log.Printf("🎨 [VERTEX_AI] Generating image with %s...", s.imageModel)
	log.Printf("🎨 [VERTEX_AI] Prompt: %s", vertexTruncateForLog(prompt, 100))

	// Build Imagen 3 request
	req := &imagen3Request{
		Instances: []imagen3Instance{
			{Prompt: prompt},
		},
		Parameters: imagen3Parameters{
			SampleCount:      1,
			AspectRatio:      "1:1", // Square for social media
			PersonGeneration: "allow_adult",
			SafetySetting:    "block_some",
			AddWatermark:     false,
		},
	}

	// Build endpoint URL for Imagen 3
	endpoint := fmt.Sprintf(
		"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/google/models/%s:predict",
		s.location, s.projectID, s.location, s.imageModel,
	)

	// Make request
	respBody, err := s.makeRequest(ctx, endpoint, req)
	if err != nil {
		log.Printf("⚠️ [VERTEX_AI] Image generation failed: %v", err)
		return s.generateFallbackImage(prompt)
	}

	// Parse response
	var resp imagen3Response
	if err := json.Unmarshal(respBody, &resp); err != nil {
		log.Printf("⚠️ [VERTEX_AI] Failed to parse response: %v", err)
		return s.generateFallbackImage(prompt)
	}

	if resp.Error != nil {
		log.Printf("⚠️ [VERTEX_AI] API error: %s", resp.Error.Message)
		return s.generateFallbackImage(prompt)
	}

	if len(resp.Predictions) == 0 || resp.Predictions[0].BytesBase64Encoded == "" {
		log.Printf("⚠️ [VERTEX_AI] No image in response")
		return s.generateFallbackImage(prompt)
	}

	// Decode and upload to S3
	imageBytes, err := base64.StdEncoding.DecodeString(resp.Predictions[0].BytesBase64Encoded)
	if err != nil {
		log.Printf("⚠️ [VERTEX_AI] Failed to decode image: %v", err)
		return s.generateFallbackImage(prompt)
	}

	mimeType := resp.Predictions[0].MimeType
	if mimeType == "" {
		mimeType = "image/png"
	}

	imageURL, err := s.uploadToS3(imageBytes, mimeType)
	if err != nil {
		log.Printf("⚠️ [VERTEX_AI] S3 upload failed: %v", err)
		return s.generateFallbackImage(prompt)
	}

	log.Printf("✅ [VERTEX_AI] Image generated and uploaded successfully")
	return &GeneratedImage{
		ImageURL:    imageURL,
		MimeType:    mimeType,
		Prompt:      prompt,
		GeneratedAt: time.Now(),
	}, nil
}

// makeRequest makes an authenticated request to Vertex AI
func (s *VertexAIService) makeRequest(ctx context.Context, endpoint string, body interface{}) ([]byte, error) {
	// Get access token
	token, err := s.getAccessToken(ctx)
	if err != nil {
		return nil, err
	}

	// Marshal request body
	reqBody, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	// Execute request
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	// Check status
	if resp.StatusCode != http.StatusOK {
		// Check for rate limiting
		if resp.StatusCode == http.StatusTooManyRequests {
			log.Printf("⚠️ [VERTEX_AI] Rate limited (429), response: %s", string(respBody))
			return nil, fmt.Errorf("rate limited (429)")
		}
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// uploadToS3 uploads image bytes to S3
func (s *VertexAIService) uploadToS3(imageBytes []byte, mimeType string) (string, error) {
	if s.s3Service == nil {
		return "", fmt.Errorf("S3 service not configured")
	}

	// Determine file extension
	ext := ".png"
	if strings.Contains(mimeType, "jpeg") || strings.Contains(mimeType, "jpg") {
		ext = ".jpg"
	} else if strings.Contains(mimeType, "webp") {
		ext = ".webp"
	}

	// Generate unique filename
	filename := fmt.Sprintf("vertex-ai/%s%s", uuid.New().String(), ext)

	// Upload to S3
	reader := bytes.NewReader(imageBytes)
	url, err := s.s3Service.UploadFromReader(reader, int64(len(imageBytes)), filename, mimeType)
	if err != nil {
		return "", err
	}

	return url, nil
}

// generateFallbackImage returns a fallback placeholder image
func (s *VertexAIService) generateFallbackImage(prompt string) (*GeneratedImage, error) {
	log.Printf("🔄 [VERTEX_AI] Using fallback placeholder image")

	// Generate a placeholder URL
	placeholderURL := "https://placehold.co/1080x1080/4A90E2/FFFFFF?text=AI+Generated"

	return &GeneratedImage{
		ImageURL:    placeholderURL,
		MimeType:    "image/png",
		Prompt:      prompt,
		GeneratedAt: time.Now(),
	}, nil
}

// vertexTruncateForLog is a helper function for logging (named to avoid conflict)
func vertexTruncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
