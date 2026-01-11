package services

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// RateLimiter helps prevent hitting API rate limits
type RateLimiter struct {
	mu              sync.Mutex
	lastRequestTime time.Time
	minInterval     time.Duration // Minimum time between requests
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(minIntervalSeconds int) *RateLimiter {
	return &RateLimiter{
		minInterval: time.Duration(minIntervalSeconds) * time.Second,
	}
}

// Wait ensures minimum interval between requests
func (r *RateLimiter) Wait() {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(r.lastRequestTime)

	if elapsed < r.minInterval {
		waitTime := r.minInterval - elapsed
		log.Printf("⏳ [RATE_LIMITER] Waiting %v before next API call...", waitTime)
		time.Sleep(waitTime)
	}

	r.lastRequestTime = time.Now()
}

// GeminiImageService handles image generation using Google AI
// Supports: Imagen 3, Gemini 2.0 Flash with native image generation
type GeminiImageService struct {
	apiKey      string
	textModel   string // For text generation (gemini-2.0-flash)
	imageModel  string // For image generation (gemini-2.0-flash-exp-image-generation)
	s3Service   *S3Service
	httpClient  *http.Client
	rateLimiter *RateLimiter // Prevents hitting rate limits
}

// Imagen3Request represents the request to Imagen 3 API
type Imagen3Request struct {
	Instances  []Imagen3Instance `json:"instances"`
	Parameters Imagen3Parameters `json:"parameters"`
}

// Imagen3Instance represents an instance in Imagen 3 request
type Imagen3Instance struct {
	Prompt string `json:"prompt"`
}

// Imagen3Parameters represents parameters for Imagen 3
type Imagen3Parameters struct {
	SampleCount      int    `json:"sampleCount"`
	AspectRatio      string `json:"aspectRatio,omitempty"`
	NegativePrompt   string `json:"negativePrompt,omitempty"`
	PersonGeneration string `json:"personGeneration,omitempty"` // "allow_adult" or "dont_allow"
	SafetySetting    string `json:"safetySetting,omitempty"`    // "block_some" or "block_few"
	AddWatermark     bool   `json:"addWatermark,omitempty"`
	IncludeRaiReason bool   `json:"includeRaiReason,omitempty"`
}

// Imagen3Response represents the response from Imagen 3 API
type Imagen3Response struct {
	Predictions []struct {
		BytesBase64Encoded string `json:"bytesBase64Encoded"`
		MimeType           string `json:"mimeType"`
	} `json:"predictions"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// GeminiImageRequest represents the request to Gemini API for image generation
type GeminiImageRequest struct {
	Contents         []GeminiContent        `json:"contents"`
	GenerationConfig GeminiGenerationConfig `json:"generationConfig"`
	SafetySettings   []GeminiSafetySetting  `json:"safetySettings,omitempty"`
}

// GeminiContent represents the content part of the request
type GeminiContent struct {
	Parts []GeminiPart `json:"parts"`
}

// GeminiPart represents a part (text or image)
type GeminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *GeminiInlineData `json:"inlineData,omitempty"`
}

// GeminiInlineData represents inline image data
type GeminiInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"` // Base64 encoded
}

// GeminiGenerationConfig configures the generation
type GeminiGenerationConfig struct {
	ResponseModalities []string `json:"responseModalities,omitempty"` // ["IMAGE"] or ["TEXT", "IMAGE"]
	Temperature        float64  `json:"temperature,omitempty"`
	MaxOutputTokens    int      `json:"maxOutputTokens,omitempty"`
}

// GeminiSafetySetting configures safety thresholds
type GeminiSafetySetting struct {
	Category  string `json:"category"`
	Threshold string `json:"threshold"`
}

// GeminiImageResponse represents the response from Gemini API
type GeminiImageResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text       string `json:"text,omitempty"`
				InlineData *struct {
					MimeType string `json:"mimeType"`
					Data     string `json:"data"` // Base64 encoded image
				} `json:"inlineData,omitempty"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason  string `json:"finishReason"`
		SafetyRatings []struct {
			Category    string `json:"category"`
			Probability string `json:"probability"`
		} `json:"safetyRatings"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// GeneratedImage represents the result of image generation
type GeneratedImage struct {
	ImageURL    string    `json:"image_url"`
	MimeType    string    `json:"mime_type"`
	Prompt      string    `json:"prompt"`
	GeneratedAt time.Time `json:"generated_at"`
}

// NewGeminiImageService creates a new Gemini image generation service
// Models should be configured via .env:
//   - GEMINI_MODEL: for text generation (e.g., "gemini-2.0-flash")
//   - GEMINI_IMAGE_MODEL: for image generation (e.g., "gemini-2.0-flash-exp-image-generation")
//
// Valid model names (as of 2026):
//
//	Text models: gemini-2.0-flash, gemini-1.5-flash, gemini-1.5-pro
//	Image models: gemini-2.0-flash-exp-image-generation, imagen-3.0-generate-002
func NewGeminiImageService(apiKey, textModel, imageModel string, s3Service *S3Service) *GeminiImageService {
	// Use defaults only if not configured in .env
	if textModel == "" {
		textModel = "gemini-2.0-flash"
		log.Printf("⚠️ [GEMINI_IMAGE] GEMINI_MODEL not set, using default: %s", textModel)
	}
	if imageModel == "" {
		imageModel = "gemini-2.0-flash-exp-image-generation" // Default for native image generation
		log.Printf("⚠️ [GEMINI_IMAGE] GEMINI_IMAGE_MODEL not set, using default: %s", imageModel)
	}

	service := &GeminiImageService{
		apiKey:      apiKey,
		textModel:   textModel,
		imageModel:  imageModel,
		s3Service:   s3Service,
		httpClient:  &http.Client{Timeout: 120 * time.Second},
		rateLimiter: NewRateLimiter(3), // 3 seconds between requests to stay under 15 RPM
	}

	if apiKey == "" {
		log.Println("⚠️ [GEMINI_IMAGE] GEMINI_API_KEY not configured - image generation will use fallback")
	} else {
		log.Printf("✅ [GEMINI_IMAGE] Service initialized")
		log.Printf("   📝 Text Model (GEMINI_MODEL): %s", textModel)
		log.Printf("   🎨 Image Model (GEMINI_IMAGE_MODEL): %s", imageModel)
		log.Printf("   ⏱️ Rate Limit: 3 seconds between API calls")
	}

	return service
}

// GenerateImage generates an image using the configured image model
func (s *GeminiImageService) GenerateImage(prompt string, referenceImageURLs []string) (*GeneratedImage, error) {
	log.Printf("🎨 [GEMINI_IMAGE] Starting image generation...")
	log.Printf("🎨 [GEMINI_IMAGE] Image Model: %s", s.imageModel)
	log.Printf("🎨 [GEMINI_IMAGE] Prompt: %s", truncateForLog(prompt, 100))

	if s.apiKey == "" {
		log.Println("⚠️ [GEMINI_IMAGE] No API key, using fallback")
		return s.generateFallbackImage(prompt)
	}

	// Rate limiting: wait before making request
	s.rateLimiter.Wait()

	// Route to appropriate generation method based on model
	if strings.HasPrefix(s.imageModel, "imagen") {
		return s.generateWithImagen3(prompt)
	}

	// Try Gemini native image generation
	return s.generateWithGemini(prompt, referenceImageURLs)
}

// generateWithImagen3 generates an image using Imagen 3 API
func (s *GeminiImageService) generateWithImagen3(prompt string) (*GeneratedImage, error) {
	log.Printf("🎨 [GEMINI_IMAGE] Using Imagen 3 API...")

	// Build the request
	req := &Imagen3Request{
		Instances: []Imagen3Instance{
			{Prompt: prompt},
		},
		Parameters: Imagen3Parameters{
			SampleCount:      1,
			AspectRatio:      "1:1", // Square for social media
			PersonGeneration: "allow_adult",
			SafetySetting:    "block_some",
			AddWatermark:     false,
		},
	}

	// Imagen 3 uses a different endpoint structure
	endpoint := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:predict?key=%s",
		s.imageModel, s.apiKey,
	)

	reqBody, err := json.Marshal(req)
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to marshal request: %v", err)
		return s.generateFallbackImage(prompt)
	}

	log.Printf("🎨 [GEMINI_IMAGE] Calling Imagen 3 API...")

	httpReq, err := http.NewRequest("POST", endpoint, bytes.NewReader(reqBody))
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to create request: %v", err)
		return s.generateFallbackImage(prompt)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] API call failed: %v", err)
		return s.generateFallbackImage(prompt)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	// Log response for debugging
	if resp.StatusCode != http.StatusOK {
		log.Printf("⚠️ [GEMINI_IMAGE] Imagen 3 returned status %d: %s", resp.StatusCode, string(body))

		// If Imagen 3 fails, try Gemini native image generation as fallback
		if strings.Contains(s.imageModel, "imagen") {
			log.Printf("🔄 [GEMINI_IMAGE] Trying Gemini native image generation as fallback...")
			return s.tryGeminiNativeImageGen(prompt)
		}

		return s.generateFallbackImage(prompt)
	}

	// Parse response
	var imagen3Resp Imagen3Response
	if err := json.Unmarshal(body, &imagen3Resp); err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to parse Imagen 3 response: %v", err)
		return s.generateFallbackImage(prompt)
	}

	// Check for API error
	if imagen3Resp.Error != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Imagen 3 error: %s (code: %d)", imagen3Resp.Error.Message, imagen3Resp.Error.Code)
		return s.generateFallbackImage(prompt)
	}

	// Extract image from response
	if len(imagen3Resp.Predictions) == 0 {
		log.Println("⚠️ [GEMINI_IMAGE] No predictions in Imagen 3 response")
		return s.generateFallbackImage(prompt)
	}

	prediction := imagen3Resp.Predictions[0]
	if prediction.BytesBase64Encoded == "" {
		log.Println("⚠️ [GEMINI_IMAGE] Empty image data in prediction")
		return s.generateFallbackImage(prompt)
	}

	log.Printf("✅ [GEMINI_IMAGE] Imagen 3 generated image successfully (mime: %s)", prediction.MimeType)

	// Decode base64 image
	imageBytes, err := base64.StdEncoding.DecodeString(prediction.BytesBase64Encoded)
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to decode base64: %v", err)
		return s.generateFallbackImage(prompt)
	}

	// Upload to S3
	mimeType := prediction.MimeType
	if mimeType == "" {
		mimeType = "image/png"
	}

	imageURL, err := s.uploadToS3(imageBytes, mimeType)
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] S3 upload failed: %v", err)
		return s.generateFallbackImage(prompt)
	}

	return &GeneratedImage{
		ImageURL:    imageURL,
		MimeType:    mimeType,
		Prompt:      prompt,
		GeneratedAt: time.Now(),
	}, nil
}

// tryGeminiNativeImageGen tries the configured Gemini model for native image generation
func (s *GeminiImageService) tryGeminiNativeImageGen(prompt string) (*GeneratedImage, error) {
	// Use the configured image model from .env (GEMINI_IMAGE_MODEL)
	log.Printf("🎨 [GEMINI_IMAGE] Trying configured model: %s", s.imageModel)
	result, err := s.generateWithGeminiModel(prompt, s.imageModel)
	if err == nil && result != nil {
		return result, nil
	}
	log.Printf("⚠️ [GEMINI_IMAGE] Model %s failed: %v", s.imageModel, err)

	return s.generateFallbackImage(prompt)
}

// QuotaType represents the type of quota error
type QuotaType string

const (
	QuotaTypeRateLimit  QuotaType = "rate_limit"  // Per-minute rate limit - should retry
	QuotaTypeDailyQuota QuotaType = "daily_quota" // Per-day quota - don't retry
	QuotaTypeUnknown    QuotaType = "unknown"
)

// parseQuotaError analyzes the error response to determine quota type and retry delay
// Returns: (quotaType, retryDelay, shouldRetry)
func (s *GeminiImageService) parseQuotaError(body []byte, headers http.Header) (QuotaType, time.Duration, bool) {
	// Default: short retry for rate limits
	defaultDelay := 15 * time.Second

	bodyStr := string(body)

	// ===== STEP 1: Detect quota type =====
	var quotaType QuotaType = QuotaTypeUnknown

	// Check for DAILY quota exhaustion (DON'T RETRY)
	if strings.Contains(bodyStr, "PerDay") ||
		strings.Contains(bodyStr, "per_day") ||
		strings.Contains(bodyStr, "PerDayPerProjectPerModel") {
		quotaType = QuotaTypeDailyQuota
		log.Printf("🚫 [QUOTA] Detected DAILY quota exhaustion - will NOT retry")
		return quotaType, 0, false // Don't retry for daily quota
	}

	// Check for PER-MINUTE rate limit (CAN RETRY)
	if strings.Contains(bodyStr, "PerMinute") ||
		strings.Contains(bodyStr, "per_minute") ||
		strings.Contains(bodyStr, "PerMinutePerProjectPerModel") {
		quotaType = QuotaTypeRateLimit
		log.Printf("⏱️ [QUOTA] Detected PER-MINUTE rate limit - will retry after delay")
	}

	// ===== STEP 2: Parse retry delay from API response =====
	var retryDelay time.Duration

	// Try to get retry delay from Retry-After header
	if retryAfter := headers.Get("Retry-After"); retryAfter != "" {
		if seconds, err := strconv.Atoi(retryAfter); err == nil {
			log.Printf("⏳ [RATE_LIMIT] Got Retry-After header: %d seconds", seconds)
			retryDelay = time.Duration(seconds) * time.Second
		}
	}

	// Try to parse from JSON response: "retryDelay": "14s" (Google's format)
	if retryDelay == 0 {
		// Pattern: "retryDelay": "14s" or "retryDelay": "14.056184861s"
		re := regexp.MustCompile(`"retryDelay":\s*"(\d+(?:\.\d+)?)\s*s?"`)
		if matches := re.FindStringSubmatch(bodyStr); len(matches) > 1 {
			if seconds, err := strconv.ParseFloat(matches[1], 64); err == nil {
				retryDelay = time.Duration(seconds * float64(time.Second))
				log.Printf("⏳ [RATE_LIMIT] Parsed retryDelay from JSON: %.1f seconds", seconds)
			}
		}
	}

	// Try to extract from error message (e.g., "Please retry in 14.056184861s")
	if retryDelay == 0 {
		re := regexp.MustCompile(`[Rr]etry\s+(?:in|after)\s+(\d+(?:\.\d+)?)\s*s`)
		if matches := re.FindStringSubmatch(bodyStr); len(matches) > 1 {
			if seconds, err := strconv.ParseFloat(matches[1], 64); err == nil {
				retryDelay = time.Duration(seconds * float64(time.Second))
				log.Printf("⏳ [RATE_LIMIT] Extracted retry delay from message: %.1f seconds", seconds)
			}
		}
	}

	// If still no delay, use default (but cap at 30 seconds max)
	if retryDelay == 0 {
		retryDelay = defaultDelay
		log.Printf("⏳ [RATE_LIMIT] Using default delay: %v", defaultDelay)
	} else if retryDelay > 30*time.Second {
		// Cap retry delay at 30 seconds - don't wait too long
		log.Printf("⏳ [RATE_LIMIT] Capping retry delay from %v to 30s", retryDelay)
		retryDelay = 30 * time.Second
	}

	// For daily quota, don't retry regardless of delay
	if quotaType == QuotaTypeDailyQuota {
		return quotaType, 0, false
	}

	return quotaType, retryDelay, true
}

// parseRetryDelay extracts retry delay from error response or headers (legacy compatibility)
func (s *GeminiImageService) parseRetryDelay(body []byte, headers http.Header) time.Duration {
	_, delay, _ := s.parseQuotaError(body, headers)
	if delay == 0 {
		return 15 * time.Second // Default for legacy callers
	}
	return delay
}

// generateWithGeminiModel generates an image using a specific Gemini model with retry on 429
// Uses smart retry logic: only retries for rate limits, not daily quota
func (s *GeminiImageService) generateWithGeminiModel(prompt, modelName string) (*GeneratedImage, error) {
	// Reduced from 2 to 1 retry (2 total attempts) to avoid long waits
	const maxRetries = 1

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			log.Printf("🔄 [GEMINI_IMAGE] Retry attempt %d/%d for model %s", attempt, maxRetries, modelName)
			// Small additional wait from rate limiter
			s.rateLimiter.Wait()
		}

		result, shouldRetry, retryDelay, err := s.doGeminiImageRequest(prompt, modelName)
		if err == nil {
			return result, nil
		}

		// Check if we should retry
		if !shouldRetry {
			log.Printf("⛔ [GEMINI_IMAGE] Not retrying: %v", err)
			return nil, err
		}

		// Don't retry if we're at max retries
		if attempt >= maxRetries {
			log.Printf("⛔ [GEMINI_IMAGE] Max retries reached, giving up")
			break
		}

		// Wait before retry (use API-specified delay)
		if retryDelay > 0 {
			log.Printf("⏳ [RATE_LIMIT] Waiting %v before retry...", retryDelay)
			time.Sleep(retryDelay)
		}
	}

	return nil, fmt.Errorf("image generation failed for model %s after retries", modelName)
}

// doGeminiImageRequest performs a single image generation request
// Returns: (result, shouldRetry, retryDelay, error)
func (s *GeminiImageService) doGeminiImageRequest(prompt, modelName string) (*GeneratedImage, bool, time.Duration, error) {
	req := &GeminiImageRequest{
		Contents: []GeminiContent{
			{Parts: []GeminiPart{{Text: prompt}}},
		},
		GenerationConfig: GeminiGenerationConfig{
			ResponseModalities: []string{"IMAGE"}, // Request image output
		},
		SafetySettings: []GeminiSafetySetting{
			{Category: "HARM_CATEGORY_HARASSMENT", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_HATE_SPEECH", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_SEXUALLY_EXPLICIT", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_DANGEROUS_CONTENT", Threshold: "BLOCK_ONLY_HIGH"},
		},
	}

	endpoint := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		modelName, s.apiKey,
	)

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return nil, false, 0, fmt.Errorf("API call failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	// Handle rate limiting (429)
	if resp.StatusCode == http.StatusTooManyRequests {
		quotaType, retryDelay, shouldRetry := s.parseQuotaError(body, resp.Header)
		log.Printf("⚠️ [RATE_LIMIT] Got 429 Too Many Requests for model %s", modelName)
		log.Printf("⚠️ [RATE_LIMIT] Quota type: %s, Retry delay: %v, Should retry: %v", quotaType, retryDelay, shouldRetry)

		if quotaType == QuotaTypeDailyQuota {
			// Daily quota exhausted - don't retry, use fallback immediately
			return nil, false, 0, fmt.Errorf("daily quota exhausted - please enable billing or wait 24 hours")
		}

		return nil, shouldRetry, retryDelay, fmt.Errorf("rate limited (429)")
	}

	// Handle other non-OK responses
	if resp.StatusCode != http.StatusOK {
		// Check if it's a 400 "model doesn't support image" error - don't retry
		if resp.StatusCode == http.StatusBadRequest {
			if strings.Contains(string(body), "does not support") ||
				strings.Contains(string(body), "not supported") ||
				strings.Contains(string(body), "invalid model") {
				log.Printf("❌ [GEMINI_IMAGE] Model %s doesn't support image generation", modelName)
				return nil, false, 0, fmt.Errorf("model %s doesn't support image generation", modelName)
			}
		}

		// Other errors - don't retry
		return nil, false, 0, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	var geminiResp GeminiImageResponse
	if err := json.Unmarshal(body, &geminiResp); err != nil {
		return nil, false, 0, fmt.Errorf("failed to parse response: %w", err)
	}

	if geminiResp.Error != nil {
		// Check if error indicates rate limiting or quota
		errMsg := strings.ToLower(geminiResp.Error.Message)
		if geminiResp.Error.Code == 429 || strings.Contains(errMsg, "quota") || strings.Contains(errMsg, "rate") {
			// Parse the error to determine quota type
			quotaType, retryDelay, shouldRetry := s.parseQuotaError(body, resp.Header)

			if quotaType == QuotaTypeDailyQuota {
				log.Printf("🚫 [QUOTA] Daily quota exhausted, using fallback")
				return nil, false, 0, fmt.Errorf("daily quota exhausted: %s", geminiResp.Error.Message)
			}

			return nil, shouldRetry, retryDelay, fmt.Errorf("quota exceeded: %s", geminiResp.Error.Message)
		}
		return nil, false, 0, fmt.Errorf("API error: %s", geminiResp.Error.Message)
	}

	if len(geminiResp.Candidates) == 0 {
		return nil, false, 0, fmt.Errorf("no candidates in response")
	}

	// Extract image from response
	for _, part := range geminiResp.Candidates[0].Content.Parts {
		if part.InlineData != nil && part.InlineData.Data != "" {
			imageBytes, err := base64.StdEncoding.DecodeString(part.InlineData.Data)
			if err != nil {
				return nil, false, 0, fmt.Errorf("failed to decode base64: %w", err)
			}

			imageURL, err := s.uploadToS3(imageBytes, part.InlineData.MimeType)
			if err != nil {
				return nil, false, 0, fmt.Errorf("S3 upload failed: %w", err)
			}

			return &GeneratedImage{
				ImageURL:    imageURL,
				MimeType:    part.InlineData.MimeType,
				Prompt:      prompt,
				GeneratedAt: time.Now(),
			}, false, 0, nil
		}
	}

	return nil, false, 0, fmt.Errorf("no image data in response")
}

// generateWithGemini generates an image using Gemini native image generation
func (s *GeminiImageService) generateWithGemini(prompt string, referenceImageURLs []string) (*GeneratedImage, error) {
	log.Printf("🎨 [GEMINI_IMAGE] Using Gemini native image generation...")

	parts := []GeminiPart{
		{Text: prompt},
	}

	// Add reference images if provided
	for _, url := range referenceImageURLs {
		if url == "" {
			continue
		}
		imageData, mimeType, err := s.downloadImage(url)
		if err != nil {
			log.Printf("⚠️ [GEMINI_IMAGE] Failed to download reference image: %v", err)
			continue
		}
		parts = append(parts, GeminiPart{
			InlineData: &GeminiInlineData{
				MimeType: mimeType,
				Data:     base64.StdEncoding.EncodeToString(imageData),
			},
		})
	}

	req := &GeminiImageRequest{
		Contents: []GeminiContent{
			{Parts: parts},
		},
		GenerationConfig: GeminiGenerationConfig{
			ResponseModalities: []string{"IMAGE"},
		},
		SafetySettings: []GeminiSafetySetting{
			{Category: "HARM_CATEGORY_HARASSMENT", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_HATE_SPEECH", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_SEXUALLY_EXPLICIT", Threshold: "BLOCK_ONLY_HIGH"},
			{Category: "HARM_CATEGORY_DANGEROUS_CONTENT", Threshold: "BLOCK_ONLY_HIGH"},
		},
	}

	endpoint := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		s.imageModel, s.apiKey,
	)

	reqBody, err := json.Marshal(req)
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to marshal request: %v", err)
		return s.generateFallbackImage(prompt)
	}

	log.Printf("🎨 [GEMINI_IMAGE] Calling Gemini API...")

	httpReq, err := http.NewRequest("POST", endpoint, bytes.NewReader(reqBody))
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to create request: %v", err)
		return s.generateFallbackImage(prompt)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] API call failed: %v", err)
		return s.generateFallbackImage(prompt)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("⚠️ [GEMINI_IMAGE] API returned status %d: %s", resp.StatusCode, string(body))

		// Try native image generation models as fallback
		return s.tryGeminiNativeImageGen(prompt)
	}

	var geminiResp GeminiImageResponse
	if err := json.Unmarshal(body, &geminiResp); err != nil {
		log.Printf("🔴 [GEMINI_IMAGE] Failed to parse response: %v", err)
		return s.generateFallbackImage(prompt)
	}

	if geminiResp.Error != nil {
		log.Printf("🔴 [GEMINI_IMAGE] API error: %s (code: %d)", geminiResp.Error.Message, geminiResp.Error.Code)
		return s.generateFallbackImage(prompt)
	}

	if len(geminiResp.Candidates) > 0 && geminiResp.Candidates[0].FinishReason == "SAFETY" {
		log.Printf("⚠️ [GEMINI_IMAGE] Content blocked by safety filter")
		return s.generateFallbackImage(prompt)
	}

	if len(geminiResp.Candidates) == 0 {
		log.Println("⚠️ [GEMINI_IMAGE] No candidates in response")
		return s.generateFallbackImage(prompt)
	}

	for _, part := range geminiResp.Candidates[0].Content.Parts {
		if part.InlineData != nil && part.InlineData.Data != "" {
			log.Printf("✅ [GEMINI_IMAGE] Image generated successfully (mime: %s)", part.InlineData.MimeType)

			imageBytes, err := base64.StdEncoding.DecodeString(part.InlineData.Data)
			if err != nil {
				log.Printf("🔴 [GEMINI_IMAGE] Failed to decode base64: %v", err)
				return s.generateFallbackImage(prompt)
			}

			imageURL, err := s.uploadToS3(imageBytes, part.InlineData.MimeType)
			if err != nil {
				log.Printf("🔴 [GEMINI_IMAGE] S3 upload failed: %v", err)
				return s.generateFallbackImage(prompt)
			}

			return &GeneratedImage{
				ImageURL:    imageURL,
				MimeType:    part.InlineData.MimeType,
				Prompt:      prompt,
				GeneratedAt: time.Now(),
			}, nil
		}
	}

	log.Println("⚠️ [GEMINI_IMAGE] No image data in response")
	return s.generateFallbackImage(prompt)
}

// downloadImage downloads an image from URL and returns bytes and mime type
func (s *GeminiImageService) downloadImage(url string) ([]byte, string, error) {
	resp, err := s.httpClient.Get(url)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("failed to download image: status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}

	mimeType := resp.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "image/jpeg"
	}

	return data, mimeType, nil
}

// uploadToS3 uploads the generated image to S3
func (s *GeminiImageService) uploadToS3(imageBytes []byte, mimeType string) (string, error) {
	if s.s3Service == nil {
		return "", fmt.Errorf("S3 service not configured")
	}

	ext := "png"
	if strings.Contains(mimeType, "jpeg") || strings.Contains(mimeType, "jpg") {
		ext = "jpg"
	} else if strings.Contains(mimeType, "webp") {
		ext = "webp"
	}

	filename := fmt.Sprintf("gemini-generated-%s.%s", uuid.New().String(), ext)
	folder := "ai-generated"
	key := folder + "/" + filename

	reader := bytes.NewReader(imageBytes)
	url, err := s.s3Service.UploadFromReader(reader, int64(len(imageBytes)), key, mimeType)
	if err != nil {
		return "", err
	}

	log.Printf("✅ [GEMINI_IMAGE] Image uploaded to S3: %s", url)
	return url, nil
}

// ErrImageGenerationFailed is returned when AI image generation fails and a fallback is used
var ErrImageGenerationFailed = fmt.Errorf("AI image generation failed")

// FallbackImageResult represents a fallback image with its source
type FallbackImageResult struct {
	ImageURL string
	MimeType string
	Source   string // "placeholder", "product_image", "brand_logo"
	Reason   string
}

// GetFallbackImage returns a fallback placeholder image URL (for caller to use)
func (s *GeminiImageService) GetFallbackImage(prompt string) *FallbackImageResult {
	promptHash := hashString(prompt)
	colors := []string{"4A90E2", "E24A90", "90E24A", "E2904A", "904AE2", "4AE290", "E2E24A", "4AE2E2"}
	color := colors[promptHash%len(colors)]

	placeholderURL := fmt.Sprintf(
		"https://placehold.co/1080x1080/%s/FFFFFF?text=AI+Generated",
		color,
	)

	return &FallbackImageResult{
		ImageURL: placeholderURL,
		MimeType: "image/png",
		Source:   "placeholder",
		Reason:   "AI quota exceeded or service unavailable",
	}
}

// generateFallbackImage is DEPRECATED - now returns an error instead of silently succeeding
// This ensures callers properly handle the fallback case
func (s *GeminiImageService) generateFallbackImage(prompt string) (*GeneratedImage, error) {
	log.Println("🔄 [GEMINI_IMAGE] Image generation failed - returning error for proper handling")
	return nil, ErrImageGenerationFailed
}

// RegenerateImage regenerates an image with feedback
func (s *GeminiImageService) RegenerateImage(originalPrompt, feedback string, referenceImageURLs []string) (*GeneratedImage, error) {
	newPrompt := fmt.Sprintf(`Original request: %s

User feedback: %s

Please generate an improved image addressing the feedback while maintaining the original intent.`, originalPrompt, feedback)

	return s.GenerateImage(newPrompt, referenceImageURLs)
}

// hashString creates a simple hash of a string for color selection
func hashString(s string) int {
	hash := 0
	for _, c := range s {
		hash = (hash*31 + int(c)) % 1000000
	}
	if hash < 0 {
		hash = -hash
	}
	return hash
}

// truncateForLog truncates a string for logging
func truncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
