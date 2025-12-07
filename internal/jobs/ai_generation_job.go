package jobs

import (
	"context"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
)

// AIGenerationJob handles automated content generation
type AIGenerationJob struct {
	aiService *services.AIService
	s3Service *services.S3Service
}

// NewAIGenerationJob creates a new AI generation job
func NewAIGenerationJob(aiService *services.AIService, s3Service *services.S3Service) *AIGenerationJob {
	return &AIGenerationJob{
		aiService: aiService,
		s3Service: s3Service,
	}
}

// Run executes the AI generation job
func (j *AIGenerationJob) Run() {
	log.Println("🤖 [AI Gen Job] Starting AI content generation job...")
	startTime := time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	// Find active brands that need content
	brands := j.findBrandsNeedingContent()
	if len(brands) == 0 {
		log.Println("ℹ️ [AI Gen Job] No brands need content generation")
		return
	}

	log.Printf("📊 [AI Gen Job] Found %d brands needing content", len(brands))

	successCount := 0
	errorCount := 0

	// Generate content for each brand
	for _, brand := range brands {
		log.Printf("🎯 [AI Gen Job] Generating content for brand: %s (ID: %s)", brand.Name, brand.ID)

		if err := j.generateContentForBrand(ctx, &brand); err != nil {
			log.Printf("❌ [AI Gen Job] Failed to generate content for %s: %v", brand.Name, err)
			errorCount++
		} else {
			log.Printf("✅ [AI Gen Job] Successfully generated content for %s", brand.Name)
			successCount++
		}

		// Add delay between brands to avoid rate limiting
		time.Sleep(5 * time.Second)
	}

	duration := time.Since(startTime)
	log.Printf("🏁 [AI Gen Job] Job completed in %v. Success: %d, Errors: %d", duration, successCount, errorCount)
}

// findBrandsNeedingContent finds brands that need new content
func (j *AIGenerationJob) findBrandsNeedingContent() []models.BrandProfile {
	db := database.GetDB()
	var brands []models.BrandProfile

	// Criteria for brands needing content:
	// 1. Active subscription (not trial or expired)
	// 2. Less than 7 draft/approved posts scheduled for the next 7 days

	sevenDaysFromNow := time.Now().AddDate(0, 0, 7)

	// First, get all active brands
	// Note: Assets relation removed - logos stored directly as logo_url
	if err := db.Where("subscription_status = ?", "active").
		Find(&brands).Error; err != nil {
		log.Printf("⚠️ [AI Gen Job] Failed to query brands: %v", err)
		return nil
	}

	// Filter brands based on post count
	var needsContent []models.BrandProfile
	for _, brand := range brands {
		var postCount int64
		db.Model(&models.Post{}).
			Where("brand_id = ? AND status IN (?, ?) AND scheduled_time BETWEEN ? AND ?",
				brand.ID, "draft", "approved", time.Now(), sevenDaysFromNow).
			Count(&postCount)

		// If brand has less than 7 posts scheduled, it needs more content
		if postCount < 7 {
			needsContent = append(needsContent, brand)
		}
	}

	return needsContent
}

// generateContentForBrand generates AI content for a specific brand
func (j *AIGenerationJob) generateContentForBrand(ctx context.Context, brand *models.BrandProfile) error {
	db := database.GetDB()

	// Load brand products for content context
	var products []models.Product
	if err := db.Where("brand_id = ? AND status = 'active'", brand.ID).Limit(10).Find(&products).Error; err != nil {
		log.Printf("⚠️ [AI Gen Job] Could not load products (continuing without): %v", err)
	}

	// Generate 3 pieces of content
	postsToGenerate := 3
	log.Printf("📝 [AI Gen Job] Generating %d posts for %s", postsToGenerate, brand.Name)

	for i := 0; i < postsToGenerate; i++ {
		// Generate content using AI
		generatedContent, err := j.aiService.GenerateContent(ctx, &services.ContentGenerationRequest{
			Brand:    brand,
			Products: products,
		})

		if err != nil {
			log.Printf("⚠️ [AI Gen Job] Failed to generate content piece #%d: %v", i+1, err)
			continue
		}

		log.Printf("📄 [AI Gen Job] Generated caption: %s", generatedContent.Caption)

		// Generate image
		imageURL, err := j.aiService.GenerateImage(ctx, generatedContent.ImageDescription)
		if err != nil {
			log.Printf("⚠️ [AI Gen Job] Failed to generate image: %v", err)
			// Continue without image - we'll use placeholder
		}

		// Create caption with hashtags
		caption := generatedContent.Caption
		if len(generatedContent.HashTags) > 0 {
			caption += "\n\n"
			for _, tag := range generatedContent.HashTags {
				if tag[0] != '#' {
					tag = "#" + tag
				}
				caption += tag + " "
			}
		}

		// Schedule post for future (spread over next 7 days)
		scheduledTime := time.Now().AddDate(0, 0, i+1).
			Add(time.Hour * time.Duration(9+i*3)). // Spread throughout business hours
			Truncate(time.Minute)

		// Determine platform
		platform := generatedContent.Platform
		if platform == "" {
			platform = "facebook" // Default
		}

		// Create draft post
		post := models.Post{
			BrandID:        brand.ID,
			ScheduledTime:  scheduledTime,
			Status:         "draft",
			ImageURL:       imageURL,
			Caption:        caption,
			PlatformTarget: platform,
		}

		if err := db.Create(&post).Error; err != nil {
			log.Printf("⚠️ [AI Gen Job] Failed to save post: %v", err)
			continue
		}

		log.Printf("✅ [AI Gen Job] Created draft post ID: %s, scheduled for: %s", post.ID, scheduledTime.Format(time.RFC3339))

		// Add delay between generations
		if i < postsToGenerate-1 {
			time.Sleep(3 * time.Second)
		}
	}

	return nil
}

// GetSchedule returns the cron schedule for this job
func (j *AIGenerationJob) GetSchedule() string {
	// Run daily at 2 AM (with seconds field for cron/v3)
	return "0 0 2 * * *"
}

// GetName returns the job name
func (j *AIGenerationJob) GetName() string {
	return "AI Content Generation"
}
