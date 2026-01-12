package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/handlers"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
)

// SocialPostingJob handles automated posting to social media
type SocialPostingJob struct {
	socialPoster    *services.SocialPosterService
	facebookService *services.FacebookService
	tiktokService   *services.TikTokService
	encryptionKey   string
}

// NewSocialPostingJob creates a new social posting job
func NewSocialPostingJob(encryptionKey string, fbService *services.FacebookService, ttService *services.TikTokService) *SocialPostingJob {
	poster := services.NewSocialPosterService()
	poster.SetFacebookService(fbService)
	poster.SetTikTokService(ttService)
	
	return &SocialPostingJob{
		socialPoster:    poster,
		facebookService: fbService,
		tiktokService:   ttService,
		encryptionKey:   encryptionKey,
	}
}

// Run executes the social posting job
func (j *SocialPostingJob) Run() {
	log.Println("📤 [Posting Job] Starting social media posting job...")
	startTime := time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	// Find approved posts that are due to be posted
	posts := j.findDuePosts()
	if len(posts) == 0 {
		log.Println("ℹ️ [Posting Job] No posts ready to publish")
		return
	}

	log.Printf("📊 [Posting Job] Found %d posts ready to publish", len(posts))

	successCount := 0
	errorCount := 0

	// Post each due post
	for _, post := range posts {
		log.Printf("🎯 [Posting Job] Posting: ID=%s, Platform=%s", post.ID, post.PlatformTarget)

		if err := j.postToSocial(ctx, &post); err != nil {
			log.Printf("❌ [Posting Job] Failed to post %s: %v", post.ID, err)
			errorCount++
		} else {
			log.Printf("✅ [Posting Job] Successfully posted %s", post.ID)
			successCount++
		}

		// Add delay between posts to avoid rate limiting
		time.Sleep(2 * time.Second)
	}

	duration := time.Since(startTime)
	log.Printf("🏁 [Posting Job] Job completed in %v. Success: %d, Errors: %d", duration, successCount, errorCount)
}

// findDuePosts finds approved posts that are ready to be posted
func (j *SocialPostingJob) findDuePosts() []models.Post {
	db := database.GetDB()
	var posts []models.Post

	// Find posts that:
	// 1. Are approved
	// 2. Scheduled time is now or in the past
	// 3. Have not been posted yet

	if err := db.Where("status = ? AND scheduled_time <= ?", "approved", time.Now()).
		Preload("Brand").
		Order("scheduled_time ASC").
		Limit(50). // Process up to 50 posts per run
		Find(&posts).Error; err != nil {
		log.Printf("⚠️ [Posting Job] Failed to query posts: %v", err)
		return nil
	}

	return posts
}

// postToSocial posts content to the appropriate social media platform
func (j *SocialPostingJob) postToSocial(ctx context.Context, post *models.Post) error {
	db := database.GetDB()

	// Determine platform
	platform := post.PlatformTarget
	if platform == "" {
		platform = "facebook" // Default to Facebook
	}

	// Load social connection for this brand and platform
	var connection models.SocialConnection
	if err := db.Where("brand_id = ? AND platform = ?", post.BrandID, platform).
		First(&connection).Error; err != nil {
		// No connection found - mark as failed
		post.Status = "failed"
		db.Save(post)
		return fmt.Errorf("no %s connection found for brand", platform)
	}

	// Decrypt access token
	accessToken, err := j.decryptToken(connection.EncryptedToken)
	if err != nil {
		post.Status = "failed"
		errorMsg := "Failed to decrypt access token"
		post.ErrorMessage = &errorMsg
		db.Save(post)
		return fmt.Errorf("failed to decrypt access token: %w", err)
	}

	// Post to the platform with retry
	var result *services.PostResult

	result, err = j.socialPoster.PostWithRetry(ctx, &connection, post, accessToken, 2)

	// Check if error is due to expired token
	if err != nil && j.isTokenExpiredError(err, result) {
		log.Printf("🔄 [Posting Job] Token expired, attempting refresh for %s", platform)
		
		// Attempt to refresh token
		newToken, refreshErr := j.refreshToken(ctx, &connection)
		if refreshErr != nil {
			log.Printf("❌ [Posting Job] Token refresh failed: %v", refreshErr)
			post.Status = "failed"
			errorMsg := fmt.Sprintf("Token expired and refresh failed: %v", refreshErr)
			post.ErrorMessage = &errorMsg
			
			// Mark connection as expired
			connection.Status = "token_expired"
			db.Save(&connection)
			db.Save(post)
			return fmt.Errorf("token expired and refresh failed: %w", refreshErr)
		}

		log.Printf("✅ [Posting Job] Token refreshed successfully, retrying post")
		
		// Retry with new token
		result, err = j.socialPoster.PostWithRetry(ctx, &connection, post, newToken, 1)
	}

	// Update post status based on result
	if err != nil || !result.Success {
		post.Status = "failed"
		db.Save(post)
		return fmt.Errorf("posting failed: %w", err)
	}

	// Update post as successfully posted
	post.Status = "posted"
	externalID := result.ExternalPostID
	post.ExternalPostID = &externalID

	if err := db.Save(post).Error; err != nil {
		return fmt.Errorf("failed to update post status: %w", err)
	}

	log.Printf("🎉 [Posting Job] Post %s published successfully. External ID: %s", post.ID, externalID)

	return nil
}

// decryptToken decrypts an encrypted OAuth token
func (j *SocialPostingJob) decryptToken(encryptedToken []byte) (string, error) {
	// Use the same decryption logic as in social_handler.go
	// For now, this is a simplified version

	// In production, use actual AES-GCM decryption
	// This would call the decryptToken function from handlers.SocialHandler

	// Placeholder: return a dummy token
	// TODO: Implement actual decryption using the encryptionKey

	if len(encryptedToken) == 0 {
		return "", fmt.Errorf("empty encrypted token")
	}

	// For now, treat it as a base64-encoded string and decode
	token, err := handlers.DecodeToken(string(encryptedToken))
	if err != nil {
		// If decoding fails, assume it's already decrypted (for testing)
		return string(encryptedToken), nil
	}

	// In production, decrypt the token bytes here
	// For now, return as string
	return string(token), nil
}

// GetSchedule returns the cron schedule for this job
func (j *SocialPostingJob) GetSchedule() string {
	// Run every 10 minutes (with seconds field for cron/v3)
	return "0 */10 * * * *"
}

// GetName returns the job name
func (j *SocialPostingJob) GetName() string {
	return "Social Media Posting"
}

// isTokenExpiredError checks if error is due to expired token
func (j *SocialPostingJob) isTokenExpiredError(err error, result *services.PostResult) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	expiredIndicators := []string{
		"token expired",
		"token is expired",
		"invalid oauth access token",
		"OAuthException",
		"Error validating access token",
		"access token has expired",
	}

	for _, indicator := range expiredIndicators {
		if contains(errStr, indicator) {
			return true
		}
	}

	// Check result error message
	if result != nil && result.ErrorMessage != "" {
		for _, indicator := range expiredIndicators {
			if contains(result.ErrorMessage, indicator) {
				return true
			}
		}
	}

	return false
}

// refreshToken refreshes an expired OAuth token
func (j *SocialPostingJob) refreshToken(ctx context.Context, connection *models.SocialConnection) (string, error) {
	db := database.GetDB()

	switch connection.Platform {
	case "facebook", "instagram":
		// Facebook/Instagram use long-lived tokens that don't have refresh tokens
		// Need to re-authenticate via OAuth
		return "", fmt.Errorf("Facebook tokens require re-authentication via OAuth")

	case "tiktok":
		// TikTok has refresh tokens
		if j.tiktokService == nil {
			return "", fmt.Errorf("TikTok service not available")
		}

		// Decrypt refresh token
		refreshToken, err := j.decryptToken(connection.RefreshToken)
		if err != nil {
			return "", fmt.Errorf("failed to decrypt refresh token: %w", err)
		}

		// Refresh with TikTok
		tokenResp, err := j.tiktokService.RefreshToken(ctx, refreshToken)
		if err != nil {
			return "", fmt.Errorf("TikTok token refresh failed: %w", err)
		}

		// Encrypt and save new tokens
		encryptedAccessToken, err := j.encryptToken(tokenResp.AccessToken)
		if err != nil {
			return "", fmt.Errorf("failed to encrypt new access token: %w", err)
		}

		encryptedRefreshToken, err := j.encryptToken(tokenResp.RefreshToken)
		if err != nil {
			return "", fmt.Errorf("failed to encrypt new refresh token: %w", err)
		}

		// Update connection with new tokens
		connection.EncryptedToken = encryptedAccessToken
		connection.RefreshToken = encryptedRefreshToken
		newExpiry := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
		connection.TokenExpiry = &newExpiry
		connection.Status = models.ConnectionStatusConnected // Fixed: was "active", now uses correct constant

		if err := db.Save(connection).Error; err != nil {
			return "", fmt.Errorf("failed to save refreshed token: %w", err)
		}

		log.Printf("✅ [Token Refresh] Successfully refreshed %s token", connection.Platform)
		return tokenResp.AccessToken, nil

	default:
		return "", fmt.Errorf("token refresh not supported for platform: %s", connection.Platform)
	}
}

// encryptToken encrypts a token (placeholder - should use actual encryption)
func (j *SocialPostingJob) encryptToken(token string) ([]byte, error) {
	// TODO: Implement actual encryption using j.encryptionKey
	// For now, return as bytes (this matches current implementation)
	return []byte(token), nil
}

// contains checks if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	// Simple case-insensitive contains
	sLower := toLower(s)
	substrLower := toLower(substr)
	return len(sLower) >= len(substrLower) && findSubstr(sLower, substrLower)
}

func toLower(s string) string {
	result := ""
	for _, char := range s {
		if char >= 'A' && char <= 'Z' {
			result += string(char + 32)
		} else {
			result += string(char)
		}
	}
	return result
}

func findSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
