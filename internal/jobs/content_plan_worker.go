package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ContentPlanWorker processes content plans in the background
type ContentPlanWorker struct {
	strategyService *services.ContentStrategyService
	aiService       *services.AIService
	db              *gorm.DB
	ticker          *time.Ticker
	stopChan        chan bool
}

// NewContentPlanWorker creates a new content plan worker
func NewContentPlanWorker(strategyService *services.ContentStrategyService, aiService *services.AIService) *ContentPlanWorker {
	return &ContentPlanWorker{
		strategyService: strategyService,
		aiService:       aiService,
		db:              database.GetDB(),
		ticker:          time.NewTicker(5 * time.Second), // Check for new jobs every 5 seconds
		stopChan:        make(chan bool),
	}
}

// Start starts the background worker
func (w *ContentPlanWorker) Start() {
	log.Println("🔄 [WORKER] Content plan worker started")
	log.Println("🔄 [WORKER] Checking for queued plans every 5 seconds...")

	go func() {
		for {
			select {
			case <-w.ticker.C:
				w.processNextQueuedPlan()
			case <-w.stopChan:
				log.Println("🛑 [WORKER] Content plan worker stopped")
				return
			}
		}
	}()
}

// Stop stops the background worker
func (w *ContentPlanWorker) Stop() {
	log.Println("🛑 [WORKER] Stopping content plan worker...")
	w.ticker.Stop()
	w.stopChan <- true
}

// processNextQueuedPlan finds and processes the next queued plan
func (w *ContentPlanWorker) processNextQueuedPlan() {
	// Find next queued plan with row locking to prevent race conditions
	var plan models.ContentPlan
	err := w.db.Where("status = ?", "queued").
		Order("created_at ASC").
		Limit(1).
		Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		First(&plan).Error

	if err != nil {
		if err != gorm.ErrRecordNotFound {
			log.Printf("⚠️ [WORKER] Error finding queued plan: %v", err)
		}
		// No queued plans or error - just return silently
		return
	}

	log.Printf("🔵 [WORKER] Processing plan: %s (%d posts)", plan.ID, plan.PostsCount)

	// Process the plan
	w.generatePlanPosts(&plan)
}

// generatePlanPosts generates all posts for a content plan
func (w *ContentPlanWorker) generatePlanPosts(plan *models.ContentPlan) {
	startTime := time.Now()
	startedAt := startTime
	generatingMsg := "Starting content generation..."

	// Mark as generating
	err := w.db.Model(plan).Updates(map[string]interface{}{
		"status":     "generating",
		"started_at": startedAt,
		"message":    generatingMsg,
	}).Error

	if err != nil {
		log.Printf("🔴 [WORKER] Failed to update plan status: %v", err)
		return
	}

	log.Printf("📊 [WORKER] Plan %s marked as generating", plan.ID)

	// Fetch brand and user
	var brand models.BrandProfile
	var user models.User

	if err := w.db.First(&brand, plan.BrandID).Error; err != nil {
		w.markPlanAsFailed(plan, fmt.Errorf("brand not found: %w", err), "DB_ERROR")
		return
	}

	if err := w.db.First(&user, plan.UserID).Error; err != nil {
		w.markPlanAsFailed(plan, fmt.Errorf("user not found: %w", err), "DB_ERROR")
		return
	}

	// Generate posts with progress updates
	posts, err := w.generatePostsWithProgress(plan, &brand, &user, startTime)

	if err != nil {
		// Check if should retry
		if plan.RetryCount < plan.MaxRetries {
			w.retryPlan(plan, err)
		} else {
			w.markPlanAsFailed(plan, err, "GENERATION_ERROR")
		}
		return
	}

	// Save all generated posts
	savedCount := 0
	for i := range posts {
		if err := w.db.Create(&posts[i]).Error; err != nil {
			log.Printf("⚠️ [WORKER] Failed to save post %d: %v", i+1, err)
			continue
		}
		savedCount++
	}

	// Calculate content mix
	contentMix := w.calculateContentMix(posts)
	contentMixJSON, _ := json.Marshal(contentMix)

	// Mark as completed
	duration := time.Since(startTime).Seconds()
	completedAt := time.Now()
	completedMsg := "Content plan completed successfully"

	w.db.Model(plan).Updates(map[string]interface{}{
		"status":                      "completed",
		"completed_at":                completedAt,
		"generation_duration_seconds": int(duration),
		"progress_percentage":         100,
		"posts_generated":             savedCount,
		"estimated_seconds_remaining": 0,
		"content_mix":                 datatypes.JSON(contentMixJSON),
		"message":                     completedMsg,
	})

	log.Printf("✅ [WORKER] Plan %s completed in %.0fs (%d posts saved)", plan.ID, duration, savedCount)
}

// generatePostsWithProgress generates posts with real-time progress updates
func (w *ContentPlanWorker) generatePostsWithProgress(plan *models.ContentPlan, brand *models.BrandProfile, user *models.User, startTime time.Time) ([]models.Post, error) {
	ctx := context.Background()

	// Parse plan data
	var goals []string
	var themes []string
	var postingTimes []string

	json.Unmarshal(plan.Goals, &goals)
	json.Unmarshal(plan.ContentThemes, &themes)
	json.Unmarshal(plan.PostingTimes, &postingTimes)

	// Calculate content mix (how many posts per theme)
	contentMix := w.distributePostsAcrossThemes(themes, plan.PostsCount)

	// Generate schedule
	schedule := w.generateSchedule(plan, postingTimes)

	// Generate posts
	posts := []models.Post{}
	generatedCount := 0
	scheduleIndex := 0

	// Create theme queue (shuffled for variety)
	themeQueue := w.createThemeQueue(contentMix)

	for i := 0; i < plan.PostsCount && scheduleIndex < len(schedule); i++ {
		theme := themeQueue[i%len(themeQueue)]
		scheduledTime := schedule[scheduleIndex]
		scheduleIndex++

		// Update current theme and progress
		generatingMsg := fmt.Sprintf("Generating post %d of %d...", i+1, plan.PostsCount)
		w.updateProgress(plan, i, theme, generatingMsg, startTime)

		// Fetch products for this brand
		var products []models.Product
		w.db.Where("brand_id = ? AND status = ?", brand.ID, "active").
			Order("created_at DESC").
			Limit(10).
			Find(&products)

		// Generate single post with AI
		post, err := w.generateSinglePost(ctx, brand, plan, theme, goals, scheduledTime, products)
		if err != nil {
			log.Printf("🔴 [WORKER] Failed to generate post %d (theme: %s): %v", i+1, theme, err)
			return posts, fmt.Errorf("failed to generate post %d: %w", i+1, err)
		}

		posts = append(posts, *post)
		generatedCount++

		log.Printf("📝 [WORKER] Generated post %d/%d (theme: %s)", generatedCount, plan.PostsCount, theme)

		// Small delay to avoid rate limits
		time.Sleep(100 * time.Millisecond)
	}

	return posts, nil
}

// generateSinglePost generates a single post using AI
func (w *ContentPlanWorker) generateSinglePost(ctx context.Context, brand *models.BrandProfile, plan *models.ContentPlan, theme string, goals []string, scheduledTime time.Time, products []models.Product) (*models.Post, error) {
	// Build AI request
	aiReq := &services.ContentGenerationRequest{
		Brand:    brand,
		Assets:   []models.BrandAsset{}, // Could fetch brand assets here
		Products: products,
		Theme:    theme,
		Goals:    goals,
	}

	// Generate content with AI
	generatedContent, err := w.aiService.GenerateContent(ctx, aiReq)
	if err != nil {
		return nil, fmt.Errorf("AI generation failed: %w", err)
	}

	// Use brand logo or product image as post image
	imageURL := brand.LogoURL
	if imageURL == "" && len(products) > 0 && products[0].ImageURL != nil {
		imageURL = *products[0].ImageURL
	}
	if imageURL == "" {
		imageURL = "https://via.placeholder.com/1080x1080/4A90E2/FFFFFF?text=Generated+Post"
	}

	// Create post model
	post := &models.Post{
		ID:             uuid.New(),
		BrandID:        brand.ID,
		ContentPlanID:  &plan.ID,
		Theme:          theme, // Theme is string, not *string
		AutoGenerated:  true,
		ScheduledTime:  scheduledTime,
		Status:         "draft", // All generated posts start as draft
		ImageURL:       imageURL,
		Caption:        generatedContent.Caption,
		PlatformTarget: generatedContent.Platform,
	}

	return post, nil
}

// updateProgress updates the plan's progress in the database
func (w *ContentPlanWorker) updateProgress(plan *models.ContentPlan, completedIndex int, currentTheme, message string, startTime time.Time) {
	generatedCount := completedIndex + 1
	progressPct := (generatedCount * 100) / plan.PostsCount
	estimatedRemaining := w.estimateTimeRemaining(startTime, generatedCount, plan.PostsCount)

	w.db.Model(plan).Updates(map[string]interface{}{
		"posts_generated":             generatedCount,
		"progress_percentage":         progressPct,
		"current_theme":               currentTheme,
		"estimated_seconds_remaining": estimatedRemaining,
		"message":                     message,
	})
}

// estimateTimeRemaining calculates ETA based on avg time per post
func (w *ContentPlanWorker) estimateTimeRemaining(startTime time.Time, completed, total int) int {
	if completed == 0 {
		return 0
	}
	elapsed := time.Since(startTime).Seconds()
	avgPerPost := elapsed / float64(completed)
	remaining := total - completed
	return int(avgPerPost * float64(remaining))
}

// distributePostsAcrossThemes distributes posts evenly across themes
func (w *ContentPlanWorker) distributePostsAcrossThemes(themes []string, totalPosts int) map[string]int {
	mix := make(map[string]int)
	if len(themes) == 0 {
		return mix
	}

	base := totalPosts / len(themes)
	remainder := totalPosts % len(themes)

	for _, theme := range themes {
		mix[theme] = base
	}

	// Distribute remainder
	for i := 0; i < remainder; i++ {
		mix[themes[i%len(themes)]]++
	}

	return mix
}

// createThemeQueue creates a queue of themes based on content mix
func (w *ContentPlanWorker) createThemeQueue(contentMix map[string]int) []string {
	queue := []string{}
	for theme, count := range contentMix {
		for i := 0; i < count; i++ {
			queue = append(queue, theme)
		}
	}
	return queue
}

// generateSchedule creates posting schedule based on plan
func (w *ContentPlanWorker) generateSchedule(plan *models.ContentPlan, postingTimes []string) []time.Time {
	schedule := []time.Time{}
	currentDate := plan.StartDate
	totalDays := plan.DurationToDays()
	postsScheduled := 0

	for day := 0; day < totalDays && postsScheduled < plan.PostsCount; day++ {
		for _, timeStr := range postingTimes {
			if postsScheduled >= plan.PostsCount {
				break
			}

			hour, minute := 10, 0 // default
			fmt.Sscanf(timeStr, "%d:%d", &hour, &minute)

			scheduledTime := time.Date(
				currentDate.Year(),
				currentDate.Month(),
				currentDate.Day(),
				hour, minute, 0, 0,
				time.UTC,
			)

			schedule = append(schedule, scheduledTime)
			postsScheduled++
		}
		currentDate = currentDate.AddDate(0, 0, 1)
	}

	return schedule
}

// calculateContentMix calculates the content mix from generated posts
func (w *ContentPlanWorker) calculateContentMix(posts []models.Post) map[string]int {
	mix := make(map[string]int)
	for _, post := range posts {
		if post.Theme != "" {
			mix[post.Theme]++
		}
	}
	return mix
}

// markPlanAsFailed marks a plan as failed
func (w *ContentPlanWorker) markPlanAsFailed(plan *models.ContentPlan, err error, errorCode string) {
	failedAt := time.Now()
	errorMsg := err.Error()
	failedMsg := "Content generation failed. Please try again."

	w.db.Model(plan).Updates(map[string]interface{}{
		"status":        "failed",
		"failed_at":     failedAt,
		"error_message": errorMsg,
		"error_code":    errorCode,
		"message":       failedMsg,
	})

	log.Printf("🔴 [WORKER] Plan %s failed: %v (code: %s)", plan.ID, err, errorCode)
}

// retryPlan re-queues a failed plan for retry
func (w *ContentPlanWorker) retryPlan(plan *models.ContentPlan, err error) {
	retryCount := plan.RetryCount + 1
	retryMsg := fmt.Sprintf("Retrying... (attempt %d/%d)", retryCount, plan.MaxRetries)

	w.db.Model(plan).Updates(map[string]interface{}{
		"status":        "queued",
		"retry_count":   retryCount,
		"error_message": err.Error(),
		"message":       retryMsg,
	})

	log.Printf("🔄 [WORKER] Plan %s re-queued for retry (attempt %d/%d): %v", plan.ID, retryCount, plan.MaxRetries, err)
}
