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
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ImagenService handles AI image generation using Google Imagen via Vertex AI
type ImagenService struct {
	projectID      string
	location       string
	modelName      string
	accessToken    string
	tokenExpiry    time.Time
	s3Service      *S3Service
	httpClient     *http.Client
}

// ImagenRequest represents the request structure for Imagen API
type ImagenRequest struct {
	Instances  []ImagenInstance `json:"instances"`
	Parameters ImagenParams     `json:"parameters"`
}

// ImagenInstance represents an instance in the Imagen request
type ImagenInstance struct {
	Prompt          string          `json:"prompt"`
	ReferenceImages []ReferenceImage `json:"referenceImages,omitempty"`
}

// ReferenceImage represents a reference image for style/content guidance
type ReferenceImage struct {
	ReferenceType  int    `json:"referenceType"` // 1=style, 2=subject
	ReferenceID    int    `json:"referenceId"`
	ReferenceImage struct {
		BytesBase64Encoded string `json:"bytesBase64Encoded,omitempty"`
		GcsUri             string `json:"gcsUri,omitempty"`
	} `json:"referenceImage"`
}

// ImagenParams represents parameters for image generation
type ImagenParams struct {
	SampleCount          int      `json:"sampleCount"`
	AspectRatio          string   `json:"aspectRatio,omitempty"`
	NegativePrompt       string   `json:"negativePrompt,omitempty"`
	SafetyFilterLevel    string   `json:"safetyFilterLevel,omitempty"`
	PersonGeneration     string   `json:"personGeneration,omitempty"` // "allow_adult" for hosts
	IncludeSafetyAttributes bool  `json:"includeSafetyAttributes,omitempty"`
}

// ImagenResponse represents the response from Imagen API
type ImagenResponse struct {
	Predictions []struct {
		BytesBase64Encoded string `json:"bytesBase64Encoded"`
		MimeType           string `json:"mimeType"`
	} `json:"predictions"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// ImageGenerationRequest represents a request to generate an image
type ImageGenerationRequest struct {
	Prompt              string   `json:"prompt"`
	NegativePrompts     []string `json:"negative_prompts"`
	ReferenceImageURLs  []string `json:"reference_image_urls"`  // Product images for reference
	HostImageURL        string   `json:"host_image_url"`        // Host/presenter image for reference
	AspectRatio         string   `json:"aspect_ratio"`          // "1:1", "16:9", "9:16"
	Style               string   `json:"style"`                 // photorealistic, artistic
	IncludeHost         bool     `json:"include_host"`          // Whether to include a host/presenter
}

// ImageGenerationResult represents the result of image generation
type ImageGenerationResult struct {
	ImageURL    string `json:"image_url"`     // S3 URL of generated image
	ImageBytes  []byte `json:"-"`             // Raw image bytes (not serialized)
	MimeType    string `json:"mime_type"`
	Prompt      string `json:"prompt"`        // The prompt used
	GeneratedAt time.Time `json:"generated_at"`
}

// NewImagenService creates a new Imagen service
func NewImagenService(s3Service *S3Service) *ImagenService {
	projectID := os.Getenv("GOOGLE_CLOUD_PROJECT")
	if projectID == "" {
		projectID = os.Getenv("GCP_PROJECT_ID")
	}
	
	location := os.Getenv("VERTEX_AI_LOCATION")
	if location == "" {
		location = "us-central1"
	}

	modelName := os.Getenv("IMAGEN_MODEL")
	if modelName == "" {
		modelName = "imagegeneration@006" // Latest Imagen model
	}

	service := &ImagenService{
		projectID:   projectID,
		location:    location,
		modelName:   modelName,
		s3Service:   s3Service,
		httpClient:  &http.Client{Timeout: 120 * time.Second},
	}

	if projectID == "" {
		log.Println("⚠️ [IMAGEN] GOOGLE_CLOUD_PROJECT not set - image generation will use fallback")
	} else {
		log.Printf("✅ [IMAGEN] Service initialized (project: %s, location: %s, model: %s)", projectID, location, modelName)
	}

	return service
}

// getAccessToken gets a valid access token for Vertex AI
func (s *ImagenService) getAccessToken(ctx context.Context) (string, error) {
	// Check if we have a valid cached token
	if s.accessToken != "" && time.Now().Before(s.tokenExpiry) {
		return s.accessToken, nil
	}

	// Try to get token from gcloud (for local development)
	// In production, use service account credentials or workload identity
	
	// Option 1: Use GOOGLE_APPLICATION_CREDENTIALS (service account JSON)
	credFile := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")
	if credFile != "" {
		token, err := s.getTokenFromServiceAccount(ctx, credFile)
		if err == nil {
			s.accessToken = token
			s.tokenExpiry = time.Now().Add(50 * time.Minute) // Token valid for ~1hr
			return token, nil
		}
		log.Printf("⚠️ [IMAGEN] Service account auth failed: %v", err)
	}

	// Option 2: Use metadata server (for GCP environment)
	token, err := s.getTokenFromMetadata(ctx)
	if err == nil {
		s.accessToken = token
		s.tokenExpiry = time.Now().Add(50 * time.Minute)
		return token, nil
	}

	// Option 3: Use API key directly (if available)
	apiKey := os.Getenv("VERTEX_AI_API_KEY")
	if apiKey != "" {
		return apiKey, nil
	}

	return "", fmt.Errorf("no valid authentication method available for Vertex AI")
}

// getTokenFromMetadata gets token from GCP metadata server
func (s *ImagenService) getTokenFromMetadata(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", 
		"http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Metadata-Flavor", "Google")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("metadata server returned status %d", resp.StatusCode)
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", err
	}

	return tokenResp.AccessToken, nil
}

// getTokenFromServiceAccount gets token using service account JSON
func (s *ImagenService) getTokenFromServiceAccount(ctx context.Context, credFile string) (string, error) {
	// Read service account JSON
	data, err := os.ReadFile(credFile)
	if err != nil {
		return "", fmt.Errorf("failed to read credentials file: %w", err)
	}

	var creds struct {
		Type         string `json:"type"`
		ClientEmail  string `json:"client_email"`
		PrivateKey   string `json:"private_key"`
		TokenURI     string `json:"token_uri"`
	}
	if err := json.Unmarshal(data, &creds); err != nil {
		return "", fmt.Errorf("failed to parse credentials: %w", err)
	}

	// For simplicity, we'll use the gcloud CLI token if available
	// In production, implement proper JWT signing
	return "", fmt.Errorf("service account JWT signing not implemented - use gcloud auth")
}

// GenerateImage generates an image using Google Imagen
func (s *ImagenService) GenerateImage(ctx context.Context, req *ImageGenerationRequest) (*ImageGenerationResult, error) {
	log.Printf("🎨 [IMAGEN] Starting image generation...")
	log.Printf("🎨 [IMAGEN] Prompt: %s", truncatePrompt(req.Prompt, 100))

	// Check if Imagen is configured
	if s.projectID == "" {
		log.Println("⚠️ [IMAGEN] Not configured, using fallback placeholder")
		return s.generateFallbackImage(ctx, req)
	}

	// Get access token
	token, err := s.getAccessToken(ctx)
	if err != nil {
		log.Printf("⚠️ [IMAGEN] Auth failed, using fallback: %v", err)
		return s.generateFallbackImage(ctx, req)
	}

	// Build the Imagen API request
	imagenReq := s.buildImagenRequest(req)

	// Call Imagen API
	endpoint := fmt.Sprintf(
		"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/google/models/%s:predict",
		s.location, s.projectID, s.location, s.modelName,
	)

	reqBody, err := json.Marshal(imagenReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	log.Printf("🎨 [IMAGEN] Calling Vertex AI endpoint...")
	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("⚠️ [IMAGEN] API call failed, using fallback: %v", err)
		return s.generateFallbackImage(ctx, req)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("⚠️ [IMAGEN] API returned %d: %s, using fallback", resp.StatusCode, string(body))
		return s.generateFallbackImage(ctx, req)
	}

	// Parse response
	var imagenResp ImagenResponse
	if err := json.Unmarshal(body, &imagenResp); err != nil {
		log.Printf("⚠️ [IMAGEN] Failed to parse response, using fallback: %v", err)
		return s.generateFallbackImage(ctx, req)
	}

	if imagenResp.Error != nil {
		log.Printf("⚠️ [IMAGEN] API error: %s, using fallback", imagenResp.Error.Message)
		return s.generateFallbackImage(ctx, req)
	}

	if len(imagenResp.Predictions) == 0 {
		log.Println("⚠️ [IMAGEN] No predictions returned, using fallback")
		return s.generateFallbackImage(ctx, req)
	}

	// Decode the base64 image
	imageBytes, err := base64.StdEncoding.DecodeString(imagenResp.Predictions[0].BytesBase64Encoded)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	log.Printf("✅ [IMAGEN] Image generated successfully (%d bytes)", len(imageBytes))

	// Upload to S3
	imageURL, err := s.uploadToS3(ctx, imageBytes, imagenResp.Predictions[0].MimeType)
	if err != nil {
		return nil, fmt.Errorf("failed to upload to S3: %w", err)
	}

	return &ImageGenerationResult{
		ImageURL:    imageURL,
		ImageBytes:  imageBytes,
		MimeType:    imagenResp.Predictions[0].MimeType,
		Prompt:      req.Prompt,
		GeneratedAt: time.Now(),
	}, nil
}

// buildImagenRequest builds the request body for Imagen API
func (s *ImagenService) buildImagenRequest(req *ImageGenerationRequest) *ImagenRequest {
	// Build negative prompt string
	negativePrompt := strings.Join(req.NegativePrompts, ", ")
	if negativePrompt == "" {
		negativePrompt = "cartoon, illustration, CGI, 3D render, artificial looking, blurry, low quality, watermark"
	}

	// Determine aspect ratio
	aspectRatio := req.AspectRatio
	if aspectRatio == "" {
		aspectRatio = "1:1" // Square for social media
	}

	instance := ImagenInstance{
		Prompt: req.Prompt,
	}

	// Add reference images if provided
	// Note: Reference image support depends on the specific Imagen model version
	// Imagen 3 supports style and subject references

	return &ImagenRequest{
		Instances: []ImagenInstance{instance},
		Parameters: ImagenParams{
			SampleCount:       1,
			AspectRatio:       aspectRatio,
			NegativePrompt:    negativePrompt,
			SafetyFilterLevel: "block_some",
			PersonGeneration:  "allow_adult", // Allow adult person generation for hosts
		},
	}
}

// generateFallbackImage generates a fallback placeholder image
func (s *ImagenService) generateFallbackImage(ctx context.Context, req *ImageGenerationRequest) (*ImageGenerationResult, error) {
	log.Println("🔄 [IMAGEN] Using fallback image generation...")

	// Create a more descriptive placeholder URL based on the prompt
	// Using placehold.co which supports text and colors
	promptHash := hashPrompt(req.Prompt)
	colors := []string{"4A90E2", "E24A90", "90E24A", "E2904A", "904AE2", "4AE290"}
	color := colors[promptHash%len(colors)]
	
	placeholderURL := fmt.Sprintf(
		"https://placehold.co/1080x1080/%s/FFFFFF?text=AI+Generated",
		color,
	)

	return &ImageGenerationResult{
		ImageURL:    placeholderURL,
		MimeType:    "image/png",
		Prompt:      req.Prompt,
		GeneratedAt: time.Now(),
	}, nil
}

// uploadToS3 uploads the generated image to S3
func (s *ImagenService) uploadToS3(ctx context.Context, imageBytes []byte, mimeType string) (string, error) {
	if s.s3Service == nil {
		return "", fmt.Errorf("S3 service not configured")
	}

	// Determine file extension
	ext := "png"
	if strings.Contains(mimeType, "jpeg") || strings.Contains(mimeType, "jpg") {
		ext = "jpg"
	}

	// Generate unique filename
	filename := fmt.Sprintf("generated-%s.%s", uuid.New().String(), ext)
	folder := "ai-generated"

	// Create a reader from bytes
	reader := bytes.NewReader(imageBytes)

	// Upload to S3 using UploadFromReader
	url, err := s.s3Service.UploadFromReader(reader, int64(len(imageBytes)), folder+"/"+filename, mimeType)
	if err != nil {
		return "", fmt.Errorf("S3 upload failed: %w", err)
	}

	log.Printf("✅ [IMAGEN] Image uploaded to S3: %s", url)
	return url, nil
}

// hashPrompt creates a simple hash of the prompt for color selection
func hashPrompt(prompt string) int {
	hash := 0
	for _, c := range prompt {
		hash = (hash*31 + int(c)) % 1000000
	}
	if hash < 0 {
		hash = -hash
	}
	return hash
}

// truncatePrompt truncates a string to the specified length (for logging)
func truncatePrompt(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// RegenerateImage regenerates an image with updated prompt/feedback
func (s *ImagenService) RegenerateImage(ctx context.Context, originalPrompt, feedback string, referenceURLs []string) (*ImageGenerationResult, error) {
	// Build new prompt incorporating feedback
	newPrompt := fmt.Sprintf(`%s

Based on feedback: %s

Generate an improved image following the original style but addressing the feedback.`, originalPrompt, feedback)

	req := &ImageGenerationRequest{
		Prompt:             newPrompt,
		ReferenceImageURLs: referenceURLs,
		AspectRatio:        "1:1",
	}

	return s.GenerateImage(ctx, req)
}

// Close closes the service (cleanup if needed)
func (s *ImagenService) Close() error {
	return nil
}

