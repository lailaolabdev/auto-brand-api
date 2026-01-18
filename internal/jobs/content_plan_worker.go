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
	strategyService      *services.ContentStrategyService
	aiService            *services.AIService
	geminiImageService   *services.GeminiImageService // Gemini 2.0 Flash (Nano Banana) for image generation
	templateService      *services.TemplateService
	notificationService  *services.NotificationService
	queueService         *services.ContentPlanQueueService
	wsHub                *services.WebSocketHub
	db                   *gorm.DB
	stopChan             chan bool
	workerID             string
	concurrency          int
}

// NewContentPlanWorker creates a new content plan worker
func NewContentPlanWorker(
	strategyService *services.ContentStrategyService,
	aiService *services.AIService,
	geminiImageService *services.GeminiImageService,
	notificationService *services.NotificationService,
	s3Service *services.S3Service,
) *ContentPlanWorker {
	db := database.GetDB()
	return &ContentPlanWorker{
		strategyService:      strategyService,
		aiService:            aiService,
		geminiImageService:   geminiImageService, // Use Gemini 2.0 Flash for image generation
		templateService:      services.NewTemplateService(db),
		notificationService:  notificationService,
		queueService:         services.NewContentPlanQueueService(),
		wsHub:                services.GetWebSocketHub(),
		db:                   db,
		stopChan:             make(chan bool),
		workerID:             fmt.Sprintf("worker-%d", time.Now().UnixNano()%10000),
		concurrency:          1, // Process 1 job at a time per worker instance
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
	
	// DEBUG: Log the loaded plan's persona info
	log.Printf("📋 [CONTENT_PLAN_WORKER] Plan loaded - PersonaID: '%s', UserIntro: '%s', SuccessGoalID: '%s'",
		plan.PersonaID, truncateString(plan.UserIntro, 50), plan.SuccessGoalID)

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

	// Save all generated posts + create initial PostVersion (Original)
	savedCount := 0
	for i := range posts {
		if err := w.db.Create(&posts[i]).Error; err != nil {
			log.Printf("⚠️ [CONTENT_PLAN_WORKER] Failed to save post %d: %v", i+1, err)
			continue
		}
		savedCount++
		
		// Create initial version (Version 1 - Original)
		// This allows users to see all versions including the original
		initialVersion := models.PostVersion{
			PostID:        posts[i].ID,
			VersionNumber: 1,
			Caption:       posts[i].Caption,
			ImageURL:      posts[i].ImageURL,
			IsSelected:    true, // Original is selected by default
			Feedback:      nil,  // No feedback for original
		}
		if err := w.db.Create(&initialVersion).Error; err != nil {
			log.Printf("⚠️ [CONTENT_PLAN_WORKER] Failed to create initial version for post %d: %v", i+1, err)
		}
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
	var plannedMix map[string]int // Percentage-based mix from frontend

	json.Unmarshal(plan.Goals, &goals)
	json.Unmarshal(plan.ContentThemes, &themes)
	json.Unmarshal(plan.PostingTimes, &postingTimes)
	
	// Check if we have a planned content mix (percentage-based)
	if plan.ContentMix != nil && len(plan.ContentMix) > 0 {
		json.Unmarshal(plan.ContentMix, &plannedMix)
		log.Printf("📊 [CONTENT_PLAN_WORKER] Using percentage-based content mix: %v", plannedMix)
	}

	// Calculate content mix (how many posts per theme)
	// Use percentage-based distribution if available, otherwise even distribution
	var contentMix map[string]int
	if len(plannedMix) > 0 {
		contentMix = w.distributePostsByPercentage(themes, plannedMix, plan.PostsCount)
		log.Printf("📊 [CONTENT_PLAN_WORKER] Percentage-based distribution: %v", contentMix)
	} else {
		contentMix = w.distributePostsAcrossThemes(themes, plan.PostsCount)
		log.Printf("📊 [CONTENT_PLAN_WORKER] Even distribution: %v", contentMix)
	}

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

		// Generate single post with AI (persona-aware)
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

		// Wait between posts to avoid API rate limits (Free tier: 15 RPM)
		// Each post requires ~2 API calls (text + image), so we need 6+ seconds between posts
		if i < plan.PostsCount-1 { // Don't wait after the last post
			waitTime := 6 * time.Second
			log.Printf("⏳ [RATE_LIMIT] Waiting %v before next post to respect API rate limits...", waitTime)
			time.Sleep(waitTime)
		}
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

// generateSinglePost generates a single post using AI with TEXT-FIRST approach
// Industry Standard Flow: Generate text first → Analyze text → Generate matching image
// Now PERSONA-AWARE: Different prompts for different content strategies
func (w *ContentPlanWorker) generateSinglePost(ctx context.Context, brand *models.BrandProfile, plan *models.ContentPlan, theme string, goals []string, scheduledTime time.Time, products []models.Product) (*models.Post, error) {
	log.Printf("🎨 [CONTENT_PLAN_WORKER] Generating post for brand: %s, theme: %s", brand.Name, theme)
	log.Printf("🎭 [CONTENT_PLAN_WORKER] Persona: %s (TEXT-FIRST approach)", plan.PersonaID)

	// Detect product category for template selection
	category := w.templateService.DetectCategoryFromProducts(products, brand.Industry)
	log.Printf("📂 [CONTENT_PLAN_WORKER] Detected category: %s", category)

	// Build template context (now includes persona context) - BEFORE template lookup
	templateCtx := w.buildTemplateContext(brand, plan, products, theme, goals)
	log.Printf("🔍 [DEBUG] TemplateContext.PersonaID = '%s'", templateCtx.PersonaID)

	// Get the appropriate template WITH PERSONA (world-standard persona-first lookup)
	// This ensures personal_brand users get thought leadership prompts, NOT product sales prompts
	template, err := w.templateService.GetTemplateWithPersona(
		ctx, 
		category, 
		"facebook", 
		models.PostTypeProductShowcase, 
		models.LanguageLao,
		plan.PersonaID, // CRITICAL: Pass persona for persona-aware template selection
	)
	if err != nil {
		log.Printf("⚠️ [CONTENT_PLAN_WORKER] Template lookup error: %v, using persona-aware defaults", err)
	}

	// Fill the template (for text generation prompt)
	filledTemplate := w.templateService.FillTemplate(template, templateCtx)
	log.Printf("📝 [DEBUG] Text prompt (first 200 chars): %s", truncateString(filledTemplate.TextPrompt, 200))

	// ============================================================
	// PARTIAL SUCCESS TRACKING (Industry Standard - Production Ready)
	// ============================================================
	var captionStatus = models.GenerationStatusPending
	var imageStatus = models.GenerationStatusPending
	var imageSource = ""
	var imageFailReason *string

	// ============================================================
	// STEP 1: Generate text caption FIRST (Text-First Approach)
	// PRODUCTION MODE: Fail fast on text generation failure
	// Text is critical - without good text, image will also be poor
	// ============================================================
	log.Printf("📝 [STEP 1] Generating text caption first (PRODUCTION MODE)...")
	caption, err := w.generateLaoCaption(ctx, filledTemplate.TextPrompt)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN_WORKER] Caption generation FAILED: %v", err)
		
		// In PRODUCTION MODE: Don't use fallback - fail the post so user can regenerate
		// This ensures quality and allows user to understand what happened
		captionStatus = models.GenerationStatusFailed
		failReason := fmt.Sprintf("Text generation failed: %v", err)
		
		// Create a failed post for user to see and regenerate
		post := &models.Post{
			ID:              uuid.New(),
			BrandID:         brand.ID,
			ContentPlanID:   &plan.ID,
			Theme:           theme,
			AutoGenerated:   true,
			ScheduledTime:   scheduledTime,
			Status:          "failed", // Mark as failed
			Caption:         "⚠️ ການສ້າງເນື້ອຫາບໍ່ສຳເລັດ - ກະລຸນາກົດ Regenerate ເພື່ອລອງໃໝ່", // "Content generation failed - Please click Regenerate to try again"
			CaptionStatus:   models.GenerationStatusFailed,
			ImageStatus:     models.GenerationStatusPending, // Not attempted
			ImageSource:     "",
			ImageFailReason: nil,
			ImageURL:        w.getPlaceholderFailedImage(), // Show a clear "failed" placeholder
			PlatformTarget:  "facebook",
			ErrorMessage:    &failReason,
		}
		
		log.Printf("🔴 [STEP 1] Caption status: FAILED - Post marked as failed for user regeneration")
		log.Printf("🔴 [STEP 1] Error: %s", failReason)
		log.Printf("🔴 [STEP 1] Skipping image generation - text is required first")
		
		return post, nil // Return the failed post (not an error, so it gets saved)
	}
	
	captionStatus = models.GenerationStatusSuccess
	log.Printf("✅ [STEP 1] Caption status: SUCCESS")
	log.Printf("📝 [STEP 1] Caption: %s", truncateString(caption, 80))

	// ============================================================
	// STEP 2: Analyze the generated caption for image context
	// ============================================================
	log.Printf("🔍 [STEP 2] Analyzing caption to extract image context...")
	captionAnalysis := services.AnalyzeCaption(caption)
	log.Printf("📊 [STEP 2] Analysis - Type: %s, Themes: %v, Emotion: %s",
		captionAnalysis.MessageType,
		captionAnalysis.Themes,
		captionAnalysis.Emotion,
	)

	// ============================================================
	// STEP 3: Build image prompt FROM the generated caption
	// ============================================================
	productName := ""
	productPrice := ""
	productImageURL := ""
	if len(products) > 0 {
		productName = products[0].GetDisplayName()
		productPrice = products[0].GetFormattedPrice()
		if products[0].ImageURL != nil {
			productImageURL = *products[0].ImageURL
		}
	}

	// Build dynamic image prompt based on caption analysis
	// NOW PERSONA-AWARE: Different image styles for different personas
	personaID := ""
	if plan.PersonaID != "" {
		personaID = plan.PersonaID
	}
	
	// Get host info for personal brand and content creator
	hostName := templateCtx.HostName
	hostImageURL := templateCtx.HostImageURL
	
	dynamicImagePrompt := services.BuildPersonaAwareImagePrompt(
		caption,
		productName,
		productPrice,
		productImageURL,
		brand.Name,
		hostName,
		hostImageURL,
		captionAnalysis,
		personaID,
	)
	log.Printf("🎨 [STEP 3] Persona-aware image prompt built (persona: %s)", personaID)
	log.Printf("🎨 [STEP 3] Image prompt: %s", truncateString(dynamicImagePrompt, 200))

	// Wait before image generation to respect API rate limits
	log.Printf("⏳ [RATE_LIMIT] Waiting 4 seconds before image generation...")
	time.Sleep(4 * time.Second)

	// ============================================================
	// STEP 4: Generate image using the caption-derived prompt
	// ============================================================
	log.Printf("🖼️ [STEP 4] Generating image that matches the caption...")

	// Build reference images list (for style reference)
	var referenceURLs []string
	if templateCtx.ProductImageURL != "" {
		referenceURLs = append(referenceURLs, templateCtx.ProductImageURL)
	}
	if filledTemplate.HostImageURL != "" {
		referenceURLs = append(referenceURLs, filledTemplate.HostImageURL)
	}

	// Generate image using the DYNAMIC prompt (not the static template prompt)
	var imageURL string
	if w.geminiImageService != nil {
		result, imgErr := w.geminiImageService.GenerateImage(dynamicImagePrompt, referenceURLs)
		if imgErr != nil {
			// Image generation failed - use fallback but track the failure
			log.Printf("⚠️ [CONTENT_PLAN_WORKER] Image generation failed: %v", imgErr)
			
			// Determine fallback source and URL
			fallbackURL, fallbackSource := w.getFallbackImageWithSource(brand, products)
			imageURL = fallbackURL
			imageSource = fallbackSource
			imageStatus = models.GenerationStatusFailed
			failReason := fmt.Sprintf("AI image generation failed: %v", imgErr)
			imageFailReason = &failReason
			
			log.Printf("🖼️ [STEP 4] Image status: FAILED (using %s as fallback)", imageSource)
		} else {
			imageURL = result.ImageURL
			imageSource = models.ImageSourceAIGenerated
			imageStatus = models.GenerationStatusSuccess
			log.Printf("✅ [STEP 4] Image status: SUCCESS (AI generated)")
			log.Printf("✅ [STEP 4] Image URL: %s", truncateString(imageURL, 60))
		}
	} else {
		// No image service available
		log.Printf("⚠️ [CONTENT_PLAN_WORKER] Image service not available")
		fallbackURL, fallbackSource := w.getFallbackImageWithSource(brand, products)
		imageURL = fallbackURL
		imageSource = fallbackSource
		imageStatus = models.GenerationStatusFailed
		failReason := "Image generation service not available"
		imageFailReason = &failReason
		log.Printf("🖼️ [STEP 4] Image status: FAILED (using %s as fallback)", imageSource)
	}

	// ============================================================
	// Log Partial Success Summary
	// ============================================================
	log.Printf("📊 [PARTIAL_SUCCESS] Caption: %s, Image: %s (source: %s)", 
		captionStatus, imageStatus, imageSource)

	// Increment template usage count if template was used
	if template != nil {
		w.templateService.IncrementUsageCount(template.ID)
	}

	// Create post model with partial success tracking
	post := &models.Post{
		ID:             uuid.New(),
		BrandID:        brand.ID,
		
		// Partial Success Status (Industry Standard)
		CaptionStatus:   captionStatus,
		ImageStatus:     imageStatus,
		ImageSource:     imageSource,
		ImageFailReason: imageFailReason,
		ContentPlanID:  &plan.ID,
		Theme:          theme,
		AutoGenerated:  true,
		ScheduledTime:  scheduledTime,
		Status:         "draft",
		ImageURL:       imageURL,
		Caption:        caption,
		PlatformTarget: "facebook", // Phase 1: Facebook only
	}

	log.Printf("✅ [CONTENT_PLAN_WORKER] Post generated successfully with TEXT-FIRST approach")
	log.Printf("   📝 Caption matches image context: %s → %s", captionAnalysis.MessageType, captionAnalysis.Emotion)
	return post, nil
}

// truncateString truncates a string to maxLen characters
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// buildTemplateContext creates the context for template filling
// Now includes persona context for persona-aware AI prompts
func (w *ContentPlanWorker) buildTemplateContext(brand *models.BrandProfile, plan *models.ContentPlan, products []models.Product, theme string, goals []string) *services.TemplateContext {
	ctx := &services.TemplateContext{
		BrandName:    brand.Name,
		BrandTone:    brand.Tone,
		BrandLogoURL: brand.LogoURL,
		Industry:     brand.Industry,
		Theme:        theme,
		Goals:        goals,
		Platform:     "facebook",
		PostType:     models.PostTypeProductShowcase,
		Language:     models.LanguageLao,
		
		// Discovery Flow Context (for persona-aware prompts)
		PersonaID:      plan.PersonaID,
		UserIntro:      plan.UserIntro,
		SuccessGoalID:  plan.SuccessGoalID,
		ComfortLevelID: plan.ComfortLevelID,
		VisualStyleID:  plan.VisualStyleID,
	}

	// Log persona context for debugging
	log.Printf("🎭 [TEMPLATE_CONTEXT] PersonaID: %s, UserIntro: %s", plan.PersonaID, truncateString(plan.UserIntro, 50))

	// Add product info if available (mainly for product_sales and local_business personas)
	if len(products) > 0 {
		product := products[0]
		ctx.ProductName = product.GetDisplayName()
		ctx.ProductPrice = product.GetFormattedPrice()
		if product.Description != nil {
			ctx.ProductDesc = *product.Description
		}
		if product.ImageURL != nil {
			ctx.ProductImageURL = *product.ImageURL
		}
		if product.Category != nil {
			ctx.ProductCategory = *product.Category
		}
	} else if plan.PersonaID == "personal_brand" || plan.PersonaID == "content_creator" || plan.PersonaID == "business_brand" {
		// For personal brand, content creator, and business brand - set placeholders (no product focus)
		ctx.ProductName = ""
		ctx.ProductPrice = ""
		ctx.ProductDesc = ""
	}

	// Get host image if available (mainly for personal_brand and content_creator personas)
	// Note: business_brand does NOT need host images (company focus, not individual)
	hostImage, err := w.templateService.GetDefaultHostImage(context.Background(), brand.ID)
	if err == nil && hostImage != nil {
		ctx.HostName = hostImage.Name
		ctx.HostImageURL = hostImage.ImageURL
		ctx.HostGender = hostImage.Gender
		log.Printf("👤 [TEMPLATE_CONTEXT] Host image found: %s (%s)", hostImage.Name, hostImage.Gender)
	} else if plan.PersonaID == "personal_brand" || plan.PersonaID == "content_creator" {
		// Only warn for personal brand and content creator (they benefit from host images)
		// business_brand doesn't need host images
		log.Printf("⚠️ [TEMPLATE_CONTEXT] No host image for personal brand/creator - AI will generate generic person")
	}

	return ctx
}

// generateLaoCaption generates a Lao caption using the filled text prompt
func (w *ContentPlanWorker) generateLaoCaption(ctx context.Context, textPrompt string) (string, error) {
	if w.aiService == nil {
		return "", fmt.Errorf("AI service not available")
	}

	caption, err := w.aiService.GenerateText(ctx, textPrompt)
	if err != nil {
		return "", err
	}

	// Clean up the caption
	caption = cleanCaption(caption)
	return caption, nil
}

// generatePostImage generates an image using Gemini 2.0 Flash (Nano Banana)
func (w *ContentPlanWorker) generatePostImage(ctx context.Context, filledTemplate *services.FilledTemplate, templateCtx *services.TemplateContext) (string, error) {
	if w.geminiImageService == nil {
		return "", fmt.Errorf("Gemini image service not available")
	}

	// Build reference images list (for style reference)
	var referenceURLs []string
	if templateCtx.ProductImageURL != "" {
		referenceURLs = append(referenceURLs, templateCtx.ProductImageURL)
	}
	if filledTemplate.HostImageURL != "" {
		referenceURLs = append(referenceURLs, filledTemplate.HostImageURL)
	}

	// Generate image using Gemini 2.0 Flash (Nano Banana)
	result, err := w.geminiImageService.GenerateImage(filledTemplate.ImagePrompt, referenceURLs)
	if err != nil {
		return "", err
	}

	return result.ImageURL, nil
}

// getFallbackCaption returns a fallback Lao caption
func (w *ContentPlanWorker) getFallbackCaption(brand *models.BrandProfile, products []models.Product) string {
	productName := "ສິນຄ້າ"
	if len(products) > 0 {
		productName = products[0].GetDisplayName()
	}

	// Simple Lao fallback captions
	captions := []string{
		fmt.Sprintf("✨ ພົບກັບ %s ຈາກ %s! ຄຸນນະພາບດີ ລາຄາຄຸ້ມຄ່າ 💯 #ສິນຄ້າລາວ", productName, brand.Name),
		fmt.Sprintf("🎉 ສິນຄ້າໃໝ່! %s ພ້ອມໃຫ້ບໍລິການແລ້ວ ✨ #%s", productName, brand.Name),
		fmt.Sprintf("💕 %s - ເລືອກຄຸນນະພາບ ເລືອກ %s #ຂາຍດີ", productName, brand.Name),
	}

	// Select based on hash for consistency
	index := len(brand.Name) % len(captions)
	return captions[index]
}

// getFallbackImageURL returns a fallback image URL
func (w *ContentPlanWorker) getFallbackImageURL(brand *models.BrandProfile, products []models.Product) string {
	url, _ := w.getFallbackImageWithSource(brand, products)
	return url
}

// getFallbackImageWithSource returns a fallback image URL and its source type
// This is used for partial success tracking - we know exactly where the image came from
func (w *ContentPlanWorker) getFallbackImageWithSource(brand *models.BrandProfile, products []models.Product) (string, string) {
	// Priority 1: Use product image if available (most relevant)
	if len(products) > 0 && products[0].ImageURL != nil && *products[0].ImageURL != "" {
		return *products[0].ImageURL, models.ImageSourceProductImage
	}

	// Priority 2: Use brand logo
	if brand.LogoURL != "" {
		return brand.LogoURL, models.ImageSourceBrandLogo
	}

	// Priority 3: Fallback to placeholder
	return "https://placehold.co/1080x1080/4A90E2/FFFFFF?text=AI+Generated", models.ImageSourceFallback
}

// getPlaceholderFailedImage returns a placeholder image for failed generation
// This makes it clear to the user that generation failed and they need to regenerate
func (w *ContentPlanWorker) getPlaceholderFailedImage() string {
	return "https://placehold.co/1080x1080/E74C3C/FFFFFF?text=%E2%9A%A0%EF%B8%8F+Generation+Failed%0AClick+Regenerate"
}

// cleanCaption cleans up the generated caption
func cleanCaption(caption string) string {
	// Remove common AI prefixes
	prefixes := []string{
		"Here is a caption:",
		"Caption:",
		"Here's the caption:",
		"Generated caption:",
		"\"",
	}
	
	result := caption
	for _, prefix := range prefixes {
		if len(result) > len(prefix) && result[:len(prefix)] == prefix {
			result = result[len(prefix):]
		}
	}

	// Remove trailing quotes
	if len(result) > 0 && result[len(result)-1] == '"' {
		result = result[:len(result)-1]
	}

	// Trim whitespace
	return result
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

// distributePostsAcrossThemes distributes posts evenly across themes (fallback)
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

// distributePostsByPercentage distributes posts based on percentage mix (from AI strategy)
// This is the WORLD-STANDARD approach used by professional content planning systems
// Example: plannedMix = {"thought_leadership": 35, "behind_scenes": 25, ...} (percentages)
func (w *ContentPlanWorker) distributePostsByPercentage(themes []string, plannedMix map[string]int, totalPosts int) map[string]int {
	mix := make(map[string]int)
	if len(themes) == 0 || len(plannedMix) == 0 {
		return w.distributePostsAcrossThemes(themes, totalPosts) // Fallback to even distribution
	}

	// Calculate total percentage (should sum to 100, but handle edge cases)
	totalPercentage := 0
	for _, pct := range plannedMix {
		totalPercentage += pct
	}
	if totalPercentage == 0 {
		totalPercentage = 100 // Avoid division by zero
	}

	// Calculate posts per theme based on percentage
	allocated := 0
	for theme, pct := range plannedMix {
		// Only include themes that are in the selected themes list
		isValidTheme := false
		for _, t := range themes {
			if t == theme {
				isValidTheme = true
				break
			}
		}
		if !isValidTheme {
			continue
		}
		
		// Calculate posts: (percentage / totalPercentage) * totalPosts
		posts := (pct * totalPosts) / totalPercentage
		if posts < 1 && pct > 0 {
			posts = 1 // Ensure at least 1 post for non-zero percentage
		}
		mix[theme] = posts
		allocated += posts
	}

	// Handle remainder (distribute extra posts to highest percentage themes)
	remainder := totalPosts - allocated
	if remainder > 0 {
		// Sort themes by percentage (highest first)
		type themePct struct {
			theme string
			pct   int
		}
		var sortedThemes []themePct
		for theme, pct := range plannedMix {
			if _, exists := mix[theme]; exists {
				sortedThemes = append(sortedThemes, themePct{theme, pct})
			}
		}
		// Simple bubble sort (small list)
		for i := 0; i < len(sortedThemes); i++ {
			for j := i + 1; j < len(sortedThemes); j++ {
				if sortedThemes[j].pct > sortedThemes[i].pct {
					sortedThemes[i], sortedThemes[j] = sortedThemes[j], sortedThemes[i]
				}
			}
		}
		// Distribute remainder
		for i := 0; i < remainder && i < len(sortedThemes); i++ {
			mix[sortedThemes[i].theme]++
		}
	}

	// Handle over-allocation (rare edge case)
	overAllocated := allocated - totalPosts
	if overAllocated > 0 {
		for theme := range mix {
			if overAllocated <= 0 {
				break
			}
			if mix[theme] > 1 {
				mix[theme]--
				overAllocated--
			}
		}
	}

	log.Printf("📊 [CONTENT_MIX] Percentage distribution result: %v (total: %d)", mix, totalPosts)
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
