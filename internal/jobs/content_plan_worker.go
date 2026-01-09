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
)

// ContentPlanWorker processes content plans from Redis queue
// Industry-standard pattern: Redis queue + WebSocket progress + Push notifications
type ContentPlanWorker struct {
	strategyService     *services.ContentStrategyService
	aiService           *services.AIService
	notificationService *services.NotificationService
	queueService        *services.ContentPlanQueueService
	wsHub               *services.WebSocketHub
	db                  *gorm.DB
	stopChan            chan bool
	workerID            string
	concurrency         int
}

// NewContentPlanWorker creates a new content plan worker
func NewContentPlanWorker(
	strategyService *services.ContentStrategyService,
	aiService *services.AIService,
	notificationService *services.NotificationService,
) *ContentPlanWorker {
	return &ContentPlanWorker{
		strategyService:     strategyService,
		aiService:           aiService,
		notificationService: notificationService,
		queueService:        services.NewContentPlanQueueService(),
		wsHub:               services.GetWebSocketHub(),
		db:                  database.GetDB(),
		stopChan:            make(chan bool),
		workerID:            fmt.Sprintf("worker-%d", time.Now().UnixNano()%10000),
		concurrency:         1, // Process 1 job at a time per worker instance
	}
}

// Start starts the background worker listening to Redis queue
func (w *ContentPlanWorker) Start() {
	log.Printf("🔄 [CONTENT_PLAN_WORKER] %s started", w.workerID)
	log.Println("🔄 [CONTENT_PLAN_WORKER] Listening for jobs on Redis queue...")

	go w.run()
	go w.statsReporter()
}

// run is the main worker loop
func (w *ContentPlanWorker) run() {
	ctx := context.Background()

	for {
		select {
		case <-w.stopChan:
			log.Printf("🛑 [CONTENT_PLAN_WORKER] %s stopped", w.workerID)
			return
		default:
			// Block waiting for next job (30 second timeout)
			job, err := w.queueService.Dequeue(ctx, 30*time.Second)
			if err != nil {
				log.Printf("⚠️ [CONTENT_PLAN_WORKER] Dequeue error: %v", err)
				time.Sleep(5 * time.Second)
				continue
			}

			if job == nil {
				// No jobs available, continue listening
				continue
			}

			// Process the job
			log.Printf("🔵 [CONTENT_PLAN_WORKER] %s picked up job %s (plan: %s)", w.workerID, job.ID, job.PlanID)
			w.processJob(ctx, job)
		}
	}
}

// statsReporter periodically logs queue stats
func (w *ContentPlanWorker) statsReporter() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopChan:
			return
		case <-ticker.C:
			ctx := context.Background()
			stats := w.queueService.GetQueueStats(ctx)
			log.Printf("📊 [CONTENT_PLAN_WORKER] Queue stats: pending=%d, processing=%d, dead_letter=%d",
				stats["pending"], stats["processing"], stats["dead_letter"])
		}
	}
}

// Stop stops the background worker
func (w *ContentPlanWorker) Stop() {
	log.Println("🛑 [CONTENT_PLAN_WORKER] Stopping...")
	close(w.stopChan)
}

// processJob processes a single content plan job
func (w *ContentPlanWorker) processJob(ctx context.Context, job *services.ContentPlanJob) {
	startTime := time.Now()
	planID, _ := uuid.Parse(job.PlanID)
	userID, _ := uuid.Parse(job.UserID)
	brandID, _ := uuid.Parse(job.BrandID)

	// Get the plan from DB
	var plan models.ContentPlan
	if err := w.db.First(&plan, planID).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN_WORKER] Plan not found: %v", err)
		w.queueService.MarkComplete(ctx, job)
		return
	}

	// Update status to generating
	w.updatePlanStatus(&plan, "generating", "Starting content generation...", 0, startTime)
	w.sendProgressUpdate(ctx, userID, job.PlanID, "generating", 0, job.PostsCount, "Starting content generation...")

	// Fetch brand and user
	var brand models.BrandProfile
	var user models.User

	if err := w.db.First(&brand, brandID).Error; err != nil {
		w.handleError(ctx, job, &plan, fmt.Errorf("brand not found: %w", err), "DB_ERROR", userID)
		return
	}

	if err := w.db.First(&user, userID).Error; err != nil {
		w.handleError(ctx, job, &plan, fmt.Errorf("user not found: %w", err), "DB_ERROR", userID)
		return
	}

	// Generate posts with progress updates
	posts, err := w.generatePostsWithProgress(ctx, &plan, &brand, &user, startTime, userID)
	if err != nil {
		// Check if should retry
		if job.Retries < job.MaxRetries {
			w.queueService.RequeueWithRetry(ctx, job)
			w.updatePlanStatus(&plan, "queued", fmt.Sprintf("Retrying... (attempt %d/%d)", job.Retries+1, job.MaxRetries), plan.ProgressPercentage, startTime)
		} else {
			w.handleError(ctx, job, &plan, err, "GENERATION_ERROR", userID)
		}
		return
	}

	// Save all generated posts
	savedCount := 0
	for i := range posts {
		if err := w.db.Create(&posts[i]).Error; err != nil {
			log.Printf("⚠️ [CONTENT_PLAN_WORKER] Failed to save post %d: %v", i+1, err)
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

	w.db.Model(&plan).Updates(map[string]interface{}{
		"status":                      "completed",
		"completed_at":                completedAt,
		"generation_duration_seconds": int(duration),
		"progress_percentage":         100,
		"posts_generated":             savedCount,
		"estimated_seconds_remaining": 0,
		"content_mix":                 datatypes.JSON(contentMixJSON),
		"message":                     "Content plan completed successfully!",
	})

	// Mark job as complete
	w.queueService.MarkComplete(ctx, job)

	// Send final WebSocket update
	w.sendProgressUpdate(ctx, userID, job.PlanID, "completed", savedCount, job.PostsCount, "Content plan completed successfully!")

	// Send push notification 🔔
	if w.notificationService != nil {
		if err := w.notificationService.NotifyContentPlanComplete(ctx, userID, brandID, planID, savedCount); err != nil {
			log.Printf("⚠️ [CONTENT_PLAN_WORKER] Failed to send push notification: %v", err)
		} else {
			log.Printf("🔔 [CONTENT_PLAN_WORKER] Push notification sent to user %s", userID)
		}
	}

	log.Printf("✅ [CONTENT_PLAN_WORKER] Plan %s completed in %.0fs (%d posts)", planID, duration, savedCount)
}

// generatePostsWithProgress generates posts with real-time progress updates
func (w *ContentPlanWorker) generatePostsWithProgress(ctx context.Context, plan *models.ContentPlan, brand *models.BrandProfile, user *models.User, startTime time.Time, userID uuid.UUID) ([]models.Post, error) {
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

		// Update progress message
		progressMsg := fmt.Sprintf("Generating post %d of %d (%s)...", i+1, plan.PostsCount, theme)
		progressPct := (i * 100) / plan.PostsCount

		// Update DB progress
		w.updateProgress(plan, i, theme, progressMsg, startTime)

		// Send WebSocket progress update
		w.sendProgressUpdate(ctx, userID, plan.ID.String(), "generating", i, plan.PostsCount, progressMsg)

		// Fetch products for this brand
		var products []models.Product
		w.db.Where("brand_id = ? AND status = ?", brand.ID, "active").
			Order("created_at DESC").
			Limit(10).
			Find(&products)

		// Generate single post with AI
		post, err := w.generateSinglePost(ctx, brand, plan, theme, goals, scheduledTime, products)
		if err != nil {
			log.Printf("🔴 [CONTENT_PLAN_WORKER] Failed to generate post %d (theme: %s): %v", i+1, theme, err)
			return posts, fmt.Errorf("failed to generate post %d: %w", i+1, err)
		}

		posts = append(posts, *post)
		generatedCount++

		log.Printf("📝 [CONTENT_PLAN_WORKER] Generated post %d/%d (theme: %s)", generatedCount, plan.PostsCount, theme)

		// Send progress update after each post
		progressPct = (generatedCount * 100) / plan.PostsCount
		w.sendProgressUpdate(ctx, userID, plan.ID.String(), "generating", generatedCount, plan.PostsCount, progressMsg)

		// Update progress in Redis for polling
		w.queueService.SetProgress(ctx, plan.ID.String(), &services.ContentPlanProgress{
			PlanID:               plan.ID.String(),
			Status:               "generating",
			PostsGenerated:       generatedCount,
			PostsTotal:           plan.PostsCount,
			ProgressPercentage:   progressPct,
			CurrentTheme:         theme,
			Message:              progressMsg,
			EstimatedSecondsLeft: w.estimateTimeRemaining(startTime, generatedCount, plan.PostsCount),
		})

		// Small delay to avoid AI rate limits
		time.Sleep(500 * time.Millisecond)
	}

	return posts, nil
}

// sendProgressUpdate sends real-time progress via WebSocket
func (w *ContentPlanWorker) sendProgressUpdate(ctx context.Context, userID uuid.UUID, planID, status string, generated, total int, message string) {
	progress := (generated * 100) / total

	wsMessage := &services.WebSocketMessage{
		Type: "content_plan_progress",
		Data: map[string]interface{}{
			"plan_id":             planID,
			"status":              status,
			"posts_generated":     generated,
			"posts_total":         total,
			"progress_percentage": progress,
			"message":             message,
		},
	}

	// Broadcast to user (all their connected devices)
	w.wsHub.BroadcastToUser(userID, wsMessage)
}

// handleError handles job errors with proper cleanup
func (w *ContentPlanWorker) handleError(ctx context.Context, job *services.ContentPlanJob, plan *models.ContentPlan, err error, errorCode string, userID uuid.UUID) {
	failedAt := time.Now()
	errorMsg := err.Error()

	w.db.Model(plan).Updates(map[string]interface{}{
		"status":        "failed",
		"failed_at":     failedAt,
		"error_message": errorMsg,
		"error_code":    errorCode,
		"message":       "Content generation failed. Please try again.",
	})

	w.queueService.MarkComplete(ctx, job)

	// Send WebSocket error notification
	w.sendProgressUpdate(ctx, userID, job.PlanID, "failed", 0, job.PostsCount, "Content generation failed. Please try again.")

	// Update Redis progress
	w.queueService.SetProgress(ctx, job.PlanID, &services.ContentPlanProgress{
		PlanID:             job.PlanID,
		Status:             "failed",
		Message:            errorMsg,
		ProgressPercentage: 0,
	})

	log.Printf("🔴 [CONTENT_PLAN_WORKER] Plan %s failed: %v (code: %s)", job.PlanID, err, errorCode)
}

// updatePlanStatus updates plan status in DB
func (w *ContentPlanWorker) updatePlanStatus(plan *models.ContentPlan, status, message string, progress int, startTime time.Time) {
	updates := map[string]interface{}{
		"status":              status,
		"message":             message,
		"progress_percentage": progress,
	}

	if status == "generating" {
		updates["started_at"] = startTime
	}

	w.db.Model(plan).Updates(updates)
}

// generateSinglePost generates a single post using AI
func (w *ContentPlanWorker) generateSinglePost(ctx context.Context, brand *models.BrandProfile, plan *models.ContentPlan, theme string, goals []string, scheduledTime time.Time, products []models.Product) (*models.Post, error) {
	// Build AI request
	aiReq := &services.ContentGenerationRequest{
		Brand:    brand,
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
		Theme:          theme,
		AutoGenerated:  true,
		ScheduledTime:  scheduledTime,
		Status:         "draft",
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
		return 60 * total // Estimate 60 seconds per post initially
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
