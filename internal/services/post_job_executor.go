package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PostJobExecutor handles execution of post-related jobs
type PostJobExecutor struct {
	db                 *gorm.DB
	jobService         *JobService
	aiService          *AIService
	geminiImageService *GeminiImageService
}

// NewPostJobExecutor creates a new post job executor
func NewPostJobExecutor(
	db *gorm.DB,
	jobService *JobService,
	aiService *AIService,
	geminiImageService *GeminiImageService,
) *PostJobExecutor {
	return &PostJobExecutor{
		db:                 db,
		jobService:         jobService,
		aiService:          aiService,
		geminiImageService: geminiImageService,
	}
}

// ExecutePostGenerationJob executes a post generation/regeneration job
func (e *PostJobExecutor) ExecutePostGenerationJob(ctx context.Context, job *models.Job) error {
	startTime := time.Now()
	log.Printf("🚀 [POST_JOB] Starting job %s", job.ID)

	// Mark job as started
	if err := e.jobService.StartJob(ctx, job.ID); err != nil {
		return fmt.Errorf("failed to start job: %w", err)
	}

	// Parse input data
	var input models.PostGenerationInput
	if err := json.Unmarshal(job.InputData, &input); err != nil {
		e.jobService.FailJob(ctx, job.ID, "Invalid input data", nil)
		return fmt.Errorf("failed to parse input: %w", err)
	}

	// Fetch the post
	var post models.Post
	if err := e.db.Preload("Brand").Where("id = ?", input.PostID).First(&post).Error; err != nil {
		e.jobService.FailJob(ctx, job.ID, "Post not found", nil)
		return fmt.Errorf("post not found: %w", err)
	}

	// ========================================================================
	// FETCH PERSONA CONTEXT FROM CONTENT PLAN & HOST IMAGE
	// This ensures async regeneration uses the same persona-aware prompts
	// ========================================================================
	personaID := ""
	userIntro := ""
	hostName := ""
	hostImageURL := ""
	
	if post.ContentPlanID != nil {
		var contentPlan models.ContentPlan
		if err := e.db.First(&contentPlan, post.ContentPlanID).Error; err == nil {
			personaID = contentPlan.PersonaID
			userIntro = contentPlan.UserIntro
			log.Printf("🎭 [POST_JOB] Persona context loaded: persona=%s", personaID)
		} else {
			log.Printf("⚠️ [POST_JOB] Could not load content plan for persona context: %v", err)
		}
	}
	
	// Fetch host image from brand (for personal branding / content creator personas)
	if personaID == "personal_brand" || personaID == "content_creator" {
		var hostImage models.HostImage
		if err := e.db.Where("brand_id = ? AND is_active = true", post.BrandID).
			Order("is_default DESC").First(&hostImage).Error; err == nil {
			hostName = hostImage.Name
			hostImageURL = hostImage.ImageURL
			log.Printf("👤 [POST_JOB] Host image loaded: %s", hostName)
		}
	}

	// Store previous content for history
	previousCaption := post.Caption
	previousImageURL := post.ImageURL
	newCaption := post.Caption
	newImageURL := post.ImageURL

	// Step 1: Generate caption (if requested) - NOW PERSONA-AWARE!
	if input.RegenerateText {
		e.jobService.UpdateProgress(ctx, job.ID, 10, 1, "ກຳລັງສ້າງຂໍ້ຄວາມ... (Generating caption...)")
		
		if e.aiService != nil {
			regeneratedCaption, err := e.aiService.RegenerateCaption(ctx, &RegenerateCaptionRequest{
				Brand:           &post.Brand,
				OriginalCaption: post.Caption,
				Feedback:        input.Feedback,
				Theme:           post.Theme,
				Platform:        post.PlatformTarget,
				// Persona context for persona-aware regeneration
				PersonaID: personaID,
				UserIntro: userIntro,
				HostName:  hostName,
			})
			if err != nil {
				log.Printf("⚠️ [POST_JOB] Caption generation failed: %v", err)
				// Continue with image generation, don't fail the whole job
			} else {
				newCaption = regeneratedCaption
				post.CaptionStatus = models.GenerationStatusSuccess
				log.Printf("✅ [POST_JOB] Caption generated successfully")
			}
		}
		
		e.jobService.UpdateProgress(ctx, job.ID, 25, 1, "✅ ສ້າງຂໍ້ຄວາມສຳເລັດ (Caption generated)")
	} else {
		e.jobService.UpdateProgress(ctx, job.ID, 25, 1, "ຂ້າມການສ້າງຂໍ້ຄວາມ (Skipping caption)")
	}

	// Step 2: Generate image (if requested) - NOW PERSONA-AWARE!
	if input.RegenerateImage {
		e.jobService.UpdateProgress(ctx, job.ID, 30, 2, "ກຳລັງສ້າງຮູບພາບ... (Generating image...)")
		
		if e.geminiImageService != nil {
			// Fetch product info for better image generation (only relevant for product_sales/local_business)
			productName := ""
			productPrice := ""
			productImageURL := ""
			var products []models.Product
			e.db.Where("brand_id = ? AND status = ?", post.BrandID, "active").
				Order("created_at DESC").
				Limit(1).
				Find(&products)
			if len(products) > 0 {
				productName = products[0].GetDisplayName()
				productPrice = products[0].GetFormattedPrice()
				if products[0].ImageURL != nil {
					productImageURL = *products[0].ImageURL
				}
			}

			// Build PERSONA-AWARE image prompt
			captionAnalysis := AnalyzeCaption(newCaption)
			baseImagePrompt := BuildPersonaAwareImagePrompt(
				newCaption,
				productName,
				productPrice,
				productImageURL,
				post.Brand.Name,
				hostName,      // Host name for personal branding
				hostImageURL,  // Host image URL for reference
				captionAnalysis,
				personaID,     // Persona context - CRITICAL for correct image style
			)

			// Persona-aware styling instruction
			var styleInstruction string
			switch personaID {
			case "personal_brand":
				styleInstruction = "IMPORTANT: This is PERSONAL BRANDING - focus on the person, NOT products. Professional portrait style."
			case "content_creator":
				styleInstruction = "IMPORTANT: This is CONTENT CREATOR style - dynamic, engaging, lifestyle focused."
			case "local_business":
				styleInstruction = "IMPORTANT: This is LOCAL BUSINESS - warm, inviting, community-focused atmosphere."
			default:
				styleInstruction = "IMPORTANT: Follow the user's request while maintaining professional e-commerce styling."
			}

			imagePrompt := fmt.Sprintf(`%s

User's specific request: %s

%s`,
				baseImagePrompt, input.Feedback, styleInstruction)

		var referenceURLs []string
		
		// PRIORITY 1: User-provided reference images from chat (MOST IMPORTANT)
		// These are explicitly chosen by the user for this regeneration
		if len(input.ReferenceImages) > 0 {
			log.Printf("📎 [POST_JOB] Adding %d user-provided reference images", len(input.ReferenceImages))
			referenceURLs = append(referenceURLs, input.ReferenceImages...)
		}
		
		// PRIORITY 2: Previous post image (for style continuity)
		if previousImageURL != "" {
			referenceURLs = append(referenceURLs, previousImageURL)
		}
		// PRIORITY 3: Host image as reference for personal branding
		if hostImageURL != "" && (personaID == "personal_brand" || personaID == "content_creator") {
			referenceURLs = append(referenceURLs, hostImageURL)
		}
		// PRIORITY 4: Product image as reference if available (for product_sales/local_business)
		if productImageURL != "" && (personaID == "product_sales" || personaID == "local_business" || personaID == "") {
			referenceURLs = append(referenceURLs, productImageURL)
		}
		
		log.Printf("📎 [POST_JOB] Total reference images for AI: %d", len(referenceURLs))
		for i, url := range referenceURLs {
			displayURL := url
			if len(displayURL) > 80 {
				displayURL = displayURL[:77] + "..."
			}
			log.Printf("📎 [POST_JOB]   Reference %d: %s", i+1, displayURL)
		}

		e.jobService.UpdateProgress(ctx, job.ID, 50, 2, "ກຳລັງວາດຮູບດ້ວຍ AI... (AI drawing image...)")
		
		log.Printf("🎨 [POST_JOB] Image prompt (user feedback): %s", input.Feedback)
		result, err := e.geminiImageService.RegenerateImage(imagePrompt, input.Feedback, referenceURLs)
			if err != nil {
				log.Printf("⚠️ [POST_JOB] Image generation failed: %v", err)
				post.ImageStatus = models.GenerationStatusFailed
				failReason := fmt.Sprintf("Image generation failed: %v", err)
				post.ImageFailReason = &failReason
			} else {
				newImageURL = result.ImageURL
				post.ImageStatus = models.GenerationStatusSuccess
				post.ImageSource = models.ImageSourceAIGenerated
				post.ImageFailReason = nil
				log.Printf("✅ [POST_JOB] Image generated and uploaded to S3")
			}
		}
		
		e.jobService.UpdateProgress(ctx, job.ID, 75, 2, "✅ ສ້າງຮູບພາບສຳເລັດ (Image generated)")
	} else {
		e.jobService.UpdateProgress(ctx, job.ID, 75, 2, "ຂ້າມການສ້າງຮູບ (Skipping image)")
	}

	// Step 3: Save to database
	e.jobService.UpdateProgress(ctx, job.ID, 80, 3, "ກຳລັງບັນທຶກ... (Saving...)")

	// Save conversation history
	processingMs := int(time.Since(startTime).Milliseconds())
	
	// Build AI response message
	var aiResponse string
	if input.RegenerateText && input.RegenerateImage {
		aiResponse = "✅ ອັບເດດຂໍ້ຄວາມ ແລະ ຮູບພາບແລ້ວ!"
	} else if input.RegenerateText {
		aiResponse = "✅ ອັບເດດຂໍ້ຄວາມແລ້ວ!"
	} else if input.RegenerateImage {
		if post.ImageStatus == models.GenerationStatusFailed {
			aiResponse = "⚠️ ການສ້າງຮູບໃໝ່ບໍ່ສຳເລັດ. ກະລຸນາລອງໃໝ່ ຫຼື ອັບໂຫຼດຮູບເອງ."
		} else {
			aiResponse = "✅ ສ້າງຮູບໃໝ່ແລ້ວ!"
		}
	}

	// Save AI response to conversation history
	convType := models.ConvTypeTextOnly
	if input.RegenerateText && input.RegenerateImage {
		convType = models.ConvTypeBoth
	} else if input.RegenerateImage {
		convType = models.ConvTypeImageOnly
	}

	assistantConv := models.PostConversation{
		PostID:            input.PostID,
		Role:              models.RoleAssistant,
		Message:           aiResponse,
		GeneratedCaption:  &newCaption,
		GeneratedImageURL: &newImageURL,
		ConversationType:  convType,
		ProcessingTimeMs:  processingMs,
	}
	e.db.Create(&assistantConv)

	// Save regeneration history
	if input.RegenerateText || input.RegenerateImage {
		regeneration := models.PostRegeneration{
			PostID:           post.ID,
			Feedback:         input.Feedback,
			PreviousCaption:  previousCaption,
			PreviousImageURL: previousImageURL,
			NewCaption:       newCaption,
			NewImageURL:      newImageURL,
			RegenerateText:   input.RegenerateText,
			RegenerateImage:  input.RegenerateImage,
		}
		e.db.Create(&regeneration)
	}

	// Update post
	post.Caption = newCaption
	post.ImageURL = newImageURL
	post.LastFeedback = &input.Feedback
	post.RegenerateCount++
	e.db.Save(&post)
	
	// ═══════════════════════════════════════════════════════════════════
	// CREATE POST VERSION (World Standard - keep all versions for user selection)
	// ═══════════════════════════════════════════════════════════════════
	// Unselect all previous versions
	e.db.Model(&models.PostVersion{}).
		Where("post_id = ?", post.ID).
		Update("is_selected", false)
	
	// Create new version with updated content
	newVersion := models.PostVersion{
		PostID:        post.ID,
		VersionNumber: post.RegenerateCount + 1, // +1 because original is version 1
		Caption:       newCaption,
		ImageURL:      newImageURL,
		IsSelected:    true, // Latest version is selected by default
		Feedback:      &input.Feedback,
	}
	if err := e.db.Create(&newVersion).Error; err != nil {
		log.Printf("⚠️ [POST_JOB] Failed to create post version: %v", err)
	} else {
		log.Printf("✅ [POST_JOB] Created version %d for post %s", newVersion.VersionNumber, post.ID)
	}

	e.jobService.UpdateProgress(ctx, job.ID, 95, 4, "ກຳລັງສຳເລັດ... (Finalizing...)")

	// Step 4: Complete job with result
	result := models.PostGenerationResult{
		PostID:           input.PostID,
		Caption:          newCaption,
		ImageURL:         newImageURL,
		CaptionStatus:    string(post.CaptionStatus),
		ImageStatus:      string(post.ImageStatus),
		ProcessingTimeMs: int64(processingMs),
	}

	if err := e.jobService.CompleteJob(ctx, job.ID, result); err != nil {
		return fmt.Errorf("failed to complete job: %w", err)
	}

	log.Printf("✅ [POST_JOB] Job %s completed in %dms", job.ID, processingMs)
	return nil
}

// StartPostGenerationJob creates and starts a post generation job
func (e *PostJobExecutor) StartPostGenerationJob(
	ctx context.Context,
	userID uuid.UUID,
	brandID uuid.UUID,
	postID uuid.UUID,
	feedback string,
	quickAction string,
	regenerateText bool,
	regenerateImage bool,
) (*models.Job, error) {
	// Create input data
	input := models.PostGenerationInput{
		PostID:          postID,
		BrandID:         brandID,
		Feedback:        feedback,
		QuickAction:     quickAction,
		RegenerateText:  regenerateText,
		RegenerateImage: regenerateImage,
	}

	inputData, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal input: %w", err)
	}

	// Determine job type
	jobType := models.JobTypePostRegeneration
	refType := "post"

	// Create job
	job, err := e.jobService.CreateJob(ctx, userID, models.CreateJobRequest{
		JobType:       jobType,
		BrandID:       &brandID,
		ReferenceID:   &postID,
		ReferenceType: &refType,
		InputData:     inputData,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}

	// Execute job in background goroutine
	go func() {
		bgCtx := context.Background()
		if err := e.ExecutePostGenerationJob(bgCtx, job); err != nil {
			log.Printf("❌ [POST_JOB] Job %s failed: %v", job.ID, err)
		}
	}()

	return job, nil
}

// PostJobWorker is a worker that processes post generation jobs from the queue
type PostJobWorker struct {
	executor *PostJobExecutor
	running  bool
}

// NewPostJobWorker creates a new post job worker
func NewPostJobWorker(executor *PostJobExecutor) *PostJobWorker {
	return &PostJobWorker{
		executor: executor,
	}
}

// Start starts the worker
func (w *PostJobWorker) Start(ctx context.Context) {
	w.running = true
	log.Printf("🏃 [POST_JOB_WORKER] Started")

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for w.running {
		select {
		case <-ctx.Done():
			w.running = false
			return
		case <-ticker.C:
			w.processQueuedJobs(ctx)
		}
	}
}

// Stop stops the worker
func (w *PostJobWorker) Stop() {
	w.running = false
	log.Printf("🛑 [POST_JOB_WORKER] Stopped")
}

func (w *PostJobWorker) processQueuedJobs(ctx context.Context) {
	db := database.GetDB()

	// Find queued jobs
	var jobs []models.Job
	err := db.Where("status = ?", models.JobStatusQueued).
		Where("job_type IN ?", []models.JobType{
			models.JobTypePostGeneration,
			models.JobTypePostRegeneration,
		}).
		Order("created_at ASC").
		Limit(5).
		Find(&jobs).Error

	if err != nil {
		log.Printf("❌ [POST_JOB_WORKER] Failed to fetch jobs: %v", err)
		return
	}

	for _, job := range jobs {
		// Execute each job
		if err := w.executor.ExecutePostGenerationJob(ctx, &job); err != nil {
			log.Printf("❌ [POST_JOB_WORKER] Job %s failed: %v", job.ID, err)
		}
	}
}
