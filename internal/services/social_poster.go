package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"
)

// SocialPosterService handles posting to social media platforms
type SocialPosterService struct {
	httpClient *http.Client
}

// NewSocialPosterService creates a new social poster service
func NewSocialPosterService() *SocialPosterService {
	return &SocialPosterService{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// PostResult represents the result of a social media post
type PostResult struct {
	Success        bool
	ExternalPostID string
	Error          error
	Platform       string
}

// PostToFacebook posts content to a Facebook page
func (s *SocialPosterService) PostToFacebook(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	log.Printf("📘 [Facebook] Posting to page ID: %s", connection.ProviderAccountID)

	// Facebook Graph API endpoint
	url := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/feed", connection.ProviderAccountID)

	// Prepare post data
	postData := map[string]interface{}{
		"message":      post.Caption,
		"access_token": accessToken,
	}

	// If there's an image URL, use photo endpoint instead
	if post.ImageURL != "" {
		url = fmt.Sprintf("https://graph.facebook.com/v18.0/%s/photos", connection.ProviderAccountID)
		postData["url"] = post.ImageURL
		postData["caption"] = post.Caption
		delete(postData, "message")
	}

	// Make API call
	jsonData, err := json.Marshal(postData)
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to marshal post data: %w", err),
			Platform: "facebook",
		}, err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to create request: %w", err),
			Platform: "facebook",
		}, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to post to Facebook: %w", err),
			Platform: "facebook",
		}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	// Check response
	if resp.StatusCode != http.StatusOK {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("Facebook API error: %s - %s", resp.Status, string(body)),
			Platform: "facebook",
		}, fmt.Errorf("API error: %s", resp.Status)
	}

	// Parse response to get post ID
	var fbResponse struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}

	if err := json.Unmarshal(body, &fbResponse); err != nil {
		log.Printf("⚠️ Could not parse Facebook response: %v", err)
	}

	postID := fbResponse.ID
	if postID == "" {
		postID = fbResponse.PostID
	}

	log.Printf("✅ [Facebook] Successfully posted. Post ID: %s", postID)

	return &PostResult{
		Success:        true,
		ExternalPostID: postID,
		Error:          nil,
		Platform:       "facebook",
	}, nil
}

// PostToTikTok posts content to TikTok
func (s *SocialPosterService) PostToTikTok(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	log.Printf("🎵 [TikTok] Posting for user: %s", connection.ProviderAccountID)

	// TikTok API endpoint for video upload
	// Note: TikTok requires video files, not just images
	// This is a simplified version - actual implementation would need:
	// 1. Video creation from image + caption
	// 2. Upload to TikTok's upload endpoint
	// 3. Publish the video

	url := "https://open-api.tiktok.com/share/video/upload/"

	postData := map[string]interface{}{
		"access_token": accessToken,
		"open_id":      connection.ProviderAccountID,
		"video_url":    post.ImageURL, // Would need to be a video URL
		"description":  post.Caption,
	}

	jsonData, err := json.Marshal(postData)
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to marshal post data: %w", err),
			Platform: "tiktok",
		}, err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to create request: %w", err),
			Platform: "tiktok",
		}, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to post to TikTok: %w", err),
			Platform: "tiktok",
		}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("TikTok API error: %s - %s", resp.Status, string(body)),
			Platform: "tiktok",
		}, fmt.Errorf("API error: %s", resp.Status)
	}

	// Parse response
	var ttResponse struct {
		Data struct {
			ShareID string `json:"share_id"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &ttResponse); err != nil {
		log.Printf("⚠️ Could not parse TikTok response: %v", err)
	}

	log.Printf("✅ [TikTok] Successfully posted. Share ID: %s", ttResponse.Data.ShareID)

	return &PostResult{
		Success:        true,
		ExternalPostID: ttResponse.Data.ShareID,
		Error:          nil,
		Platform:       "tiktok",
	}, nil
}

// PostToInstagram posts content to Instagram (via Facebook Graph API)
func (s *SocialPosterService) PostToInstagram(connection *models.SocialConnection, post *models.Post, accessToken string) (*PostResult, error) {
	log.Printf("📷 [Instagram] Posting to account: %s", connection.ProviderAccountID)

	// Instagram posting is a two-step process:
	// 1. Create media container
	// 2. Publish the container

	// Step 1: Create container
	containerURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media", connection.ProviderAccountID)

	containerData := map[string]interface{}{
		"image_url":    post.ImageURL,
		"caption":      post.Caption,
		"access_token": accessToken,
	}

	jsonData, _ := json.Marshal(containerData)
	req, err := http.NewRequest("POST", containerURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to create container request: %w", err),
			Platform: "instagram",
		}, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to create Instagram container: %w", err),
			Platform: "instagram",
		}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("Instagram API error: %s - %s", resp.Status, string(body)),
			Platform: "instagram",
		}, fmt.Errorf("API error: %s", resp.Status)
	}

	// Parse container response
	var containerResp struct {
		ID string `json:"id"`
	}

	if err := json.Unmarshal(body, &containerResp); err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to parse container response: %w", err),
			Platform: "instagram",
		}, err
	}

	// Step 2: Publish the container
	publishURL := fmt.Sprintf("https://graph.facebook.com/v18.0/%s/media_publish", connection.ProviderAccountID)

	publishData := map[string]interface{}{
		"creation_id":  containerResp.ID,
		"access_token": accessToken,
	}

	jsonData, _ = json.Marshal(publishData)
	req, err = http.NewRequest("POST", publishURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to create publish request: %w", err),
			Platform: "instagram",
		}, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err = s.httpClient.Do(req)
	if err != nil {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("failed to publish Instagram post: %w", err),
			Platform: "instagram",
		}, err
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return &PostResult{
			Success:  false,
			Error:    fmt.Errorf("Instagram publish error: %s - %s", resp.Status, string(body)),
			Platform: "instagram",
		}, fmt.Errorf("API error: %s", resp.Status)
	}

	// Parse publish response
	var publishResp struct {
		ID string `json:"id"`
	}

	if err := json.Unmarshal(body, &publishResp); err != nil {
		log.Printf("⚠️ Could not parse Instagram response: %v", err)
	}

	log.Printf("✅ [Instagram] Successfully posted. Post ID: %s", publishResp.ID)

	return &PostResult{
		Success:        true,
		ExternalPostID: publishResp.ID,
		Error:          nil,
		Platform:       "instagram",
	}, nil
}

