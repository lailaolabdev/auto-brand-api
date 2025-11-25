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
	socialPoster  *services.SocialPosterService
	encryptionKey string
}

// NewSocialPostingJob creates a new social posting job
func NewSocialPostingJob(encryptionKey string) *SocialPostingJob {
	return &SocialPostingJob{
		socialPoster:  services.NewSocialPosterService(),
		encryptionKey: encryptionKey,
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
		db.Save(post)
		return fmt.Errorf("failed to decrypt access token: %w", err)
	}

	// Post to the platform
	var result *services.PostResult

	switch platform {
	case "facebook":
		result, err = j.socialPoster.PostToFacebook(&connection, post, accessToken)
	case "tiktok":
		result, err = j.socialPoster.PostToTikTok(&connection, post, accessToken)
	case "instagram":
		result, err = j.socialPoster.PostToInstagram(&connection, post, accessToken)
	default:
		return fmt.Errorf("unsupported platform: %s", platform)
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
