package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"
)

// SocialPosterService handles posting to social media platforms
type SocialPosterService struct {
	httpClient     *http.Client
	facebookService *FacebookService
	tiktokService   *TikTokService
}

// NewSocialPosterService creates a new social poster service
func NewSocialPosterService() *SocialPosterService {
	return &SocialPosterService{
		httpClient: &http.Client{
			Timeout: 60 * time.Second, // Increased for video uploads
		},
	}
}

// SetFacebookService sets the Facebook service for token refresh
func (s *SocialPosterService) SetFacebookService(fbService *FacebookService) {
	s.facebookService = fbService
}

// SetTikTokService sets the TikTok service for token refresh
func (s *SocialPosterService) SetTikTokService(ttService *TikTokService) {
	s.tiktokService = ttService
}

// PostResult represents the result of a social media post
type PostResult struct {
	Success        bool
	ExternalPostID string
	Error          error
	ErrorMessage   string
	Platform       string
	RetryAfter     *time.Duration // Suggested retry delay if rate limited
}

// PostWithRetry posts content with exponential backoff retry
func (s *SocialPosterService) PostWithRetry(ctx context.Context, connection *models.SocialConnection, post *models.Post, accessToken string, maxRetries int) (*PostResult, error) {
	var result *PostResult
	var err error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 2^attempt seconds (2s, 4s, 8s)
			backoffDuration := time.Duration(math.Pow(2, float64(attempt))) * time.Second
			log.Printf("⏳ [Retry] Attempt %d after %v delay", attempt+1, backoffDuration)
			
			select {
			case <-time.After(backoffDuration):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		// Attempt to post
		switch connection.Platform {
		case "facebook":
			result, err = s.PostToFacebook(connection, post, accessToken)
		case "instagram":
			result, err = s.PostToInstagram(connection, post, accessToken)
		case "tiktok":
			result, err = s.PostToTikTok(connection, post, accessToken)
		default:
			return nil, fmt.Errorf("unsupported platform: %s", connection.Platform)
		}

		// Success - no retry needed
		if err == nil && result.Success {
			if attempt > 0 {
				log.Printf("✅ [Retry] Succeeded after %d attempt(s)", attempt+1)
			}
			return result, nil
		}

		// Check if error is retryable
		if !isRetryableError(err, result) {
			log.Printf("❌ [Retry] Non-retryable error, aborting: %v", err)
			return result, err
		}

		log.Printf("⚠️ [Retry] Attempt %d failed (retryable): %v", attempt+1, err)
	}

	log.Printf("❌ [Retry] Max retries (%d) exceeded", maxRetries)
	return result, err
}

// isRetryableError determines if an error can be retried
func isRetryableError(err error, result *PostResult) bool {
	if err == nil {
		return false
	}

	// Network errors are retryable
	errStr := err.Error()
	retryableErrors := []string{
		"timeout",
		"connection refused",
		"temporary failure",
		"rate limit",
		"429", // HTTP 429 Too Many Requests
		"500", // HTTP 500 Internal Server Error
		"502", // HTTP 502 Bad Gateway
		"503", // HTTP 503 Service Unavailable
	}

	for _, retryable := range retryableErrors {
		if contains(errStr, retryable) {
			return true
		}
	}

	return false
}

// PostToFacebook posts content to a Facebook page (supports single image, carousel/album)
func (s *SocialPosterService) PostToFacebook(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	log.Printf("📘 [Facebook] Posting to page ID: %s (Type: %s)", connection.ProviderAccountID, post.PostType)

	imageURLs := post.GetImageURLs()

	// Handle different post types
	switch post.PostType {
	case "video":
		return s.postFacebookVideo(connection, post, accessToken)
	case "carousel":
		if len(imageURLs) > 1 {
			return s.postFacebookAlbum(connection, post, accessToken, imageURLs)
		}
		// Fall through to single image if only one
		fallthrough
	case "single_image":
		fallthrough
	default:
		return s.postFacebookSingleImage(connection, post, accessToken, imageURLs)
	}
}

// postFacebookSingleImage posts a single image or text-only post
func (s *SocialPosterService) postFacebookSingleImage(connection *models.SocialConnection, post *models.Post, accessToken string, imageURLs []string) (*PostResult, error) {
	pageID := connection.ProviderAccountID

	// Text-only post
	if len(imageURLs) == 0 {
		url := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/feed", pageID)
		postData := map[string]interface{}{
			"message":      post.Caption,
			"access_token": accessToken,
		}

		return s.makeGraphAPIRequest(url, postData, "facebook")
	}

	// Single image post - Facebook fetches from public URL
	imageURL := imageURLs[0]
	log.Printf("📷 [Facebook] Posting image from URL: %s", imageURL)

	url := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/photos", pageID)
	postData := map[string]interface{}{
		"url":          imageURL,
		"caption":      post.Caption,
		"access_token": accessToken,
	}

	return s.makeGraphAPIRequest(url, postData, "facebook")
}

// postFacebookAlbum posts multiple images as an album
func (s *SocialPosterService) postFacebookAlbum(connection *models.SocialConnection, post *models.Post, accessToken string, imageURLs []string) (*PostResult, error) {
	pageID := connection.ProviderAccountID
	
	log.Printf("📘 [Facebook] Creating album with %d photos", len(imageURLs))

	// Step 1: Upload each photo and get their IDs (without publishing)
	photoIDs := make([]string, 0, len(imageURLs))
	
	for i, imageURL := range imageURLs {
		photoURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/photos", pageID)
		photoData := map[string]interface{}{
			"url":          imageURL,
			"published":    "false", // Don't publish yet
			"access_token": accessToken,
		}

		result, err := s.makeGraphAPIRequest(photoURL, photoData, "facebook")
		if err != nil || !result.Success {
			log.Printf("⚠️ [Facebook] Failed to upload photo %d: %v", i+1, err)
			return result, fmt.Errorf("failed to upload photo %d: %w", i+1, err)
		}

		photoIDs = append(photoIDs, result.ExternalPostID)
		log.Printf("✅ [Facebook] Uploaded photo %d/%d (ID: %s)", i+1, len(imageURLs), result.ExternalPostID)

		// Small delay between uploads to avoid rate limiting
		time.Sleep(500 * time.Millisecond)
	}

	// Step 2: Create album post with all photos
	feedURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/feed", pageID)
	
	// Build attached_media array
	attachedMedia := make([]map[string]string, len(photoIDs))
	for i, photoID := range photoIDs {
		attachedMedia[i] = map[string]string{"media_fbid": photoID}
	}

	feedData := map[string]interface{}{
		"message":        post.Caption,
		"attached_media": attachedMedia,
		"access_token":   accessToken,
	}

	log.Printf("📘 [Facebook] Publishing album with %d photos", len(photoIDs))
	return s.makeGraphAPIRequest(feedURL, feedData, "facebook")
}

// postFacebookVideo posts a video
func (s *SocialPosterService) postFacebookVideo(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	if post.VideoURL == nil || *post.VideoURL == "" {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("video URL is required for video posts"),
			ErrorMessage: "No video URL provided",
			Platform:     "facebook",
		}, fmt.Errorf("no video URL")
	}

	url := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/videos", connection.ProviderAccountID)
	postData := map[string]interface{}{
		"file_url":     *post.VideoURL,
		"description":  post.Caption,
		"access_token": accessToken,
	}

	return s.makeGraphAPIRequest(url, postData, "facebook")
}

// PostToInstagram posts content to Instagram (supports single image and carousel)
func (s *SocialPosterService) PostToInstagram(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	log.Printf("📷 [Instagram] Posting to account: %s (Type: %s)", connection.ProviderAccountID, post.PostType)

	imageURLs := post.GetImageURLs()

	switch post.PostType {
	case "carousel":
		if len(imageURLs) > 1 {
			return s.postInstagramCarousel(connection, post, accessToken, imageURLs)
		}
		// Fall through to single if only one image
		fallthrough
	case "single_image":
		fallthrough
	default:
		if len(imageURLs) == 0 {
		return &PostResult{
				Success:      false,
				Error:        fmt.Errorf("Instagram requires at least one image"),
				ErrorMessage: "No image provided",
				Platform:     "instagram",
			}, fmt.Errorf("no image")
		}
		return s.postInstagramSingle(connection, post, accessToken, imageURLs[0])
	}
}

// postInstagramSingle posts a single image
func (s *SocialPosterService) postInstagramSingle(connection *models.SocialConnection, post *models.Post, accessToken string, imageURL string) (*PostResult, error) {
	igUserID := connection.ProviderAccountID

	// Step 1: Create media container
	containerURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media", igUserID)
	containerData := map[string]interface{}{
		"image_url":    imageURL,
		"caption":      post.Caption,
		"access_token": accessToken,
	}

	containerResult, err := s.makeGraphAPIRequest(containerURL, containerData, "instagram")
	if err != nil || !containerResult.Success {
		return containerResult, fmt.Errorf("failed to create container: %w", err)
	}

	containerID := containerResult.ExternalPostID
	log.Printf("📷 [Instagram] Container created: %s", containerID)

	// Step 2: Publish the container
	publishURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media_publish", igUserID)
	publishData := map[string]interface{}{
		"creation_id":  containerID,
		"access_token": accessToken,
	}

	// Wait for container to be ready (Instagram requirement)
	time.Sleep(2 * time.Second)

	return s.makeGraphAPIRequest(publishURL, publishData, "instagram")
}

// postInstagramCarousel posts multiple images as a carousel
func (s *SocialPosterService) postInstagramCarousel(connection *models.SocialConnection, post *models.Post, accessToken string, imageURLs []string) (*PostResult, error) {
	if len(imageURLs) > 10 {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("Instagram carousel supports max 10 images"),
			ErrorMessage: "Too many images (max 10)",
			Platform:     "instagram",
		}, fmt.Errorf("too many images")
	}

	igUserID := connection.ProviderAccountID
	log.Printf("📷 [Instagram] Creating carousel with %d images", len(imageURLs))

	// Step 1: Create container for each image
	childContainers := make([]string, 0, len(imageURLs))

	for i, imageURL := range imageURLs {
		containerURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media", igUserID)
		containerData := map[string]interface{}{
			"image_url":      imageURL,
			"is_carousel_item": true,
			"access_token":   accessToken,
		}

		result, err := s.makeGraphAPIRequest(containerURL, containerData, "instagram")
		if err != nil || !result.Success {
			log.Printf("⚠️ [Instagram] Failed to create container %d: %v", i+1, err)
			return result, fmt.Errorf("failed to create container %d: %w", i+1, err)
		}

		childContainers = append(childContainers, result.ExternalPostID)
		log.Printf("✅ [Instagram] Created child container %d/%d (ID: %s)", i+1, len(imageURLs), result.ExternalPostID)

		time.Sleep(500 * time.Millisecond)
	}

	// Step 2: Create carousel container
	carouselURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media", igUserID)
	carouselData := map[string]interface{}{
		"media_type":   "CAROUSEL",
		"children":     childContainers,
		"caption":      post.Caption,
		"access_token": accessToken,
	}

	carouselResult, err := s.makeGraphAPIRequest(carouselURL, carouselData, "instagram")
	if err != nil || !carouselResult.Success {
		return carouselResult, fmt.Errorf("failed to create carousel: %w", err)
	}

	carouselID := carouselResult.ExternalPostID
	log.Printf("📷 [Instagram] Carousel container created: %s", carouselID)

	// Step 3: Publish the carousel
	publishURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media_publish", igUserID)
	publishData := map[string]interface{}{
		"creation_id":  carouselID,
		"access_token": accessToken,
	}

	// Wait for carousel to be ready
	time.Sleep(3 * time.Second)

	return s.makeGraphAPIRequest(publishURL, publishData, "instagram")
}

// PostToTikTok posts content to TikTok (video required)
func (s *SocialPosterService) PostToTikTok(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	log.Printf("🎵 [TikTok] Posting for user: %s", connection.ProviderAccountID)

	// TikTok requires video
	if post.VideoURL == nil || *post.VideoURL == "" {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("TikTok requires video URL"),
			ErrorMessage: "No video URL provided (TikTok only supports videos)",
			Platform:     "tiktok",
		}, fmt.Errorf("no video URL")
	}

	// TikTok Content Posting API v2
	// Step 1: Initialize upload
	initURL := "https://open.tiktokapis.com/v2/post/publish/video/init/"
	
	initData := map[string]interface{}{
		"post_info": map[string]interface{}{
			"title":             post.Caption,
			"privacy_level":     "PUBLIC_TO_EVERYONE",
			"disable_duet":      false,
			"disable_comment":   false,
			"disable_stitch":    false,
			"video_cover_timestamp_ms": 1000,
		},
		"source_info": map[string]interface{}{
			"source":    "PULL_FROM_URL",
			"video_url": *post.VideoURL,
		},
	}

	jsonData, err := json.Marshal(initData)
	if err != nil {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("failed to marshal data: %w", err),
			ErrorMessage: "Failed to prepare request",
			Platform:     "tiktok",
		}, err
	}

	req, err := http.NewRequest("POST", initURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("failed to create request: %w", err),
			ErrorMessage: "Failed to create request",
			Platform:     "tiktok",
		}, err
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", accessToken))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("failed to post to TikTok: %w", err),
			ErrorMessage: "Network error",
			Platform:     "tiktok",
		}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("TikTok API error: %s - %s", resp.Status, string(body)),
			ErrorMessage: string(body),
			Platform:     "tiktok",
		}, fmt.Errorf("API error: %s", resp.Status)
	}

	// Parse response
	var ttResponse struct {
		Data struct {
			PublishID string `json:"publish_id"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &ttResponse); err != nil {
		log.Printf("⚠️ Could not parse TikTok response: %v", err)
	}

	if ttResponse.Error.Code != "" {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("TikTok error: %s", ttResponse.Error.Message),
			ErrorMessage: ttResponse.Error.Message,
			Platform:     "tiktok",
		}, fmt.Errorf("TikTok error: %s", ttResponse.Error.Message)
	}

	publishID := ttResponse.Data.PublishID
	log.Printf("✅ [TikTok] Successfully posted. Publish ID: %s", publishID)

	return &PostResult{
		Success:        true,
		ExternalPostID: publishID,
		Error:          nil,
		Platform:       "tiktok",
	}, nil
}

// makeGraphAPIRequest makes a request to Facebook Graph API
func (s *SocialPosterService) makeGraphAPIRequest(url string, data map[string]interface{}, platform string) (*PostResult, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("failed to marshal data: %w", err),
			ErrorMessage: "Failed to prepare request",
			Platform:     platform,
		}, err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("failed to create request: %w", err),
			ErrorMessage: "Failed to create request",
			Platform:     platform,
		}, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("failed to send request: %w", err),
			ErrorMessage: "Network error",
			Platform:     platform,
		}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	// Check for rate limiting
	if resp.StatusCode == 429 {
		retryAfter := 60 * time.Second
		if retryHeader := resp.Header.Get("Retry-After"); retryHeader != "" {
			// Parse retry-after header if present
			if seconds, err := time.ParseDuration(retryHeader + "s"); err == nil {
				retryAfter = seconds
			}
		}

		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("rate limited"),
			ErrorMessage: "Rate limit exceeded",
			Platform:     platform,
			RetryAfter:   &retryAfter,
		}, fmt.Errorf("rate limited")
	}

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [%s] API Error %d: %s", platform, resp.StatusCode, string(body))
		
		// Try to parse Facebook error for better message
		var fbError struct {
			Error struct {
				Message   string `json:"message"`
				Type      string `json:"type"`
				Code      int    `json:"code"`
				FBTraceID string `json:"fbtrace_id"`
			} `json:"error"`
		}
		errorMsg := string(body)
		if json.Unmarshal(body, &fbError) == nil && fbError.Error.Message != "" {
			errorMsg = fbError.Error.Message
			log.Printf("🔴 [%s] Facebook Error: %s (code: %d, type: %s)", platform, fbError.Error.Message, fbError.Error.Code, fbError.Error.Type)
		}
		
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("API error: %s - %s", resp.Status, errorMsg),
			ErrorMessage: errorMsg,
			Platform:     platform,
		}, fmt.Errorf("API error: %s", resp.Status)
	}

	// Parse response to get post ID
	var apiResponse struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
		Error  struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    int    `json:"code"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &apiResponse); err != nil {
		log.Printf("⚠️ Could not parse API response: %v", err)
	}

	// Check for API-level errors
	if apiResponse.Error.Message != "" {
		return &PostResult{
			Success:      false,
			Error:        fmt.Errorf("API error: %s", apiResponse.Error.Message),
			ErrorMessage: apiResponse.Error.Message,
			Platform:     platform,
		}, fmt.Errorf("API error: %s", apiResponse.Error.Message)
	}

	postID := apiResponse.ID
	if postID == "" {
		postID = apiResponse.PostID
	}

	log.Printf("✅ [%s] Successfully posted. Post ID: %s", platform, postID)

	return &PostResult{
		Success:        true,
		ExternalPostID: postID,
		Error:          nil,
		Platform:       platform,
	}, nil
}

// contains checks if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && 
		(s[:len(substr)] == substr || s[len(s)-len(substr):] == substr || 
		findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
