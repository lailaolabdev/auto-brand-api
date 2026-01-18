package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// ContentPlanHandler handles content plan operations
type ContentPlanHandler struct {
	strategyService *services.ContentStrategyService
	queueService    *services.ContentPlanQueueService
}

// NewContentPlanHandler creates a new content plan handler
func NewContentPlanHandler(strategyService *services.ContentStrategyService) *ContentPlanHandler {
	return &ContentPlanHandler{
		strategyService: strategyService,
		queueService:    services.NewContentPlanQueueService(),
	}
}

// CreateContentPlanRequest represents the request to create a content plan
type CreateContentPlanRequest struct {
	Goals          []string       `json:"goals" validate:"required"`
	ContentThemes  []string       `json:"content_themes" validate:"required"`
	TargetAudience string         `json:"target_audience" validate:"required"`
	PostingTimes   []string       `json:"posting_times" validate:"required"`
	Duration       string         `json:"duration" validate:"required"` // "3_days", "7_days", "1_month", "3_months", "6_months"
	PostsCount     int            `json:"posts_count" validate:"required,min=1,max=200"`
	
	// Content Mix Strategy (percentage-based distribution)
	// e.g., {"thought_leadership": 35, "behind_scenes": 25, "industry_insights": 25, "personal_journey": 15}
	// If not provided, posts will be distributed evenly across themes
	ContentMix     map[string]int `json:"content_mix,omitempty"`
	
	// Discovery Flow Context (for persona-aware AI prompts)
	PersonaID       string `json:"persona_id"`        // personal_brand, product_sales, content_creator, local_business
	UserIntro       string `json:"user_intro"`        // User's self-description
	SuccessGoalID   string `json:"success_goal_id"`   // brand_awareness, drive_sales, build_authority, business_growth
	ComfortLevelID  string `json:"comfort_level_id"`  // love_camera, sometimes, behind_scenes
	VisualStyleID   string `json:"visual_style_id"`   // clean_professional, bold_colorful, etc.
}

// CreateContentPlan generates an AI-powered content plan
func (h *ContentPlanHandler) CreateContentPlan(c *fiber.Ctx) error {
	log.Printf("🎨 [CONTENT_PLAN] CreateContentPlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	log.Printf("🔵 [CONTENT_PLAN] CreateContentPlan - Brand ID: %s, User ID: %s", brandIDParam, userID)

	// Resolve brand ID (supports "current")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Failed to resolve brand ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Brand not found")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Parse request
	var req CreateContentPlanRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate duration
	validDurations := map[string]bool{
		"1_day": true, "3_days": true, "7_days": true, "1_month": true, "3_months": true, "6_months": true,
	}
	if !validDurations[req.Duration] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid duration. Must be one of: 1_day, 3_days, 7_days, 1_month, 3_months, 6_months",
		})
	}

	// Validate posts count
	if req.PostsCount < 1 || req.PostsCount > 200 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Posts count must be between 1 and 200",
		})
	}

	log.Printf("🔵 [CONTENT_PLAN] CreateContentPlan - Goals: %v, Themes: %v, Duration: %s, Posts: %d",
		req.Goals, req.ContentThemes, req.Duration, req.PostsCount)
	log.Printf("🎭 [CONTENT_PLAN] CreateContentPlan - Persona: %s, Goal: %s, Comfort: %s, Style: %s",
		req.PersonaID, req.SuccessGoalID, req.ComfortLevelID, req.VisualStyleID)

	// Convert arrays to JSON
	goalsJSON, _ := json.Marshal(req.Goals)
	themesJSON, _ := json.Marshal(req.ContentThemes)
	timesJSON, _ := json.Marshal(req.PostingTimes)
	
	// Convert content mix to JSON (percentage-based distribution)
	var contentMixJSON datatypes.JSON
	if len(req.ContentMix) > 0 {
		contentMixJSON, _ = json.Marshal(req.ContentMix)
		log.Printf("📊 [CONTENT_PLAN] CreateContentPlan - Content mix percentages: %v", req.ContentMix)
	} else {
		log.Printf("📊 [CONTENT_PLAN] CreateContentPlan - No content mix provided, will use even distribution")
	}

	// Create content plan with status="queued" (async pattern)
	startDate := time.Now().UTC()
	message := "Content plan queued for generation. Poll status endpoint for updates."

	plan := models.ContentPlan{
		BrandID:            brandUUID,
		UserID:             userID,
		Goals:              goalsJSON,
		ContentThemes:      themesJSON,
		TargetAudience:     req.TargetAudience,
		PostingTimes:       timesJSON,
		Duration:           req.Duration,
		PostsCount:         req.PostsCount,
		StartDate:          startDate,
		ContentMix:         contentMixJSON, // ✅ Store percentage-based distribution
		Status:             "queued", // ✅ Queued, not generating! Worker will process it
		PostsGenerated:     0,
		ProgressPercentage: 0,
		RetryCount:         0,
		MaxRetries:         3,
		Message:            &message,
		// Discovery Flow Context (for persona-aware AI prompts)
		PersonaID:      req.PersonaID,
		UserIntro:      req.UserIntro,
		SuccessGoalID:  req.SuccessGoalID,
		ComfortLevelID: req.ComfortLevelID,
		VisualStyleID:  req.VisualStyleID,
	}
	plan.EndDate = plan.CalculateEndDate()

	// Calculate estimated duration
	estimatedDuration := plan.EstimateDuration()
	plan.EstimatedSecondsRemaining = &estimatedDuration

	// Save plan to database
	if err := db.Create(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Failed to create plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create content plan",
		})
	}

	// 📥 Queue job to Redis for immediate processing by worker
	ctx := c.Context()
	if err := h.queueService.Enqueue(ctx, plan.ID, brandUUID, userID, req.PostsCount); err != nil {
		log.Printf("⚠️ [CONTENT_PLAN] CreateContentPlan - Failed to enqueue job: %v (plan will be picked up by DB polling)", err)
		// Don't fail - plan is created, worker can poll DB as fallback
	} else {
		log.Printf("📥 [CONTENT_PLAN] CreateContentPlan - Job queued to Redis for plan %s", plan.ID)
	}

	log.Printf("✅ [CONTENT_PLAN] CreateContentPlan - Plan %s queued (status: queued)", plan.ID)
	log.Printf("📊 [CONTENT_PLAN] CreateContentPlan - Estimated duration: %d seconds for %d posts", estimatedDuration, req.PostsCount)
	log.Printf("🔄 [CONTENT_PLAN] Redis worker will process this plan immediately")

	// ✅ Return 202 Accepted immediately (don't wait for generation!)
	// Background worker will pick this up and process it
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"id":                         plan.ID,
		"brand_id":                   plan.BrandID,
		"user_id":                    plan.UserID,
		"status":                     plan.Status,
		"posts_count":                plan.PostsCount,
		"posts_generated":            plan.PostsGenerated,
		"progress_percentage":        plan.ProgressPercentage,
		"estimated_duration_seconds": estimatedDuration,
		"start_date":                 plan.StartDate,
		"end_date":                   plan.EndDate,
		"goals":                      req.Goals,
		"content_themes":             req.ContentThemes,
		"target_audience":            req.TargetAudience,
		"posting_times":              req.PostingTimes,
		"duration":                   plan.Duration,
		"created_at":                 plan.CreatedAt,
		"message":                    *plan.Message,
	})
}

// GetContentPlan returns a specific content plan
func (h *ContentPlanHandler) GetContentPlan(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] GetContentPlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] GetContentPlan - Failed to get user ID: %v", err)
		return err
	}

	planID := c.Params("plan_id")
	if planID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Plan ID is required",
		})
	}

	planUUID, err := uuid.Parse(planID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	db := database.GetDB()
	var plan models.ContentPlan

	// Verify ownership
	if err := db.Where("id = ? AND user_id = ?", planUUID, userID).
		Preload("Brand").
		First(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] GetContentPlan - Plan not found")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	log.Printf("✅ [CONTENT_PLAN] GetContentPlan - Plan found: %s", plan.ID)

	// Parse content mix for response
	var contentMix map[string]int
	if plan.ContentMix != nil {
		json.Unmarshal(plan.ContentMix, &contentMix)
	}

	// Count posts
	var postsCount int64
	db.Model(&models.Post{}).Where("content_plan_id = ?", plan.ID).Count(&postsCount)

	response := struct {
		models.ContentPlan
		PostsGenerated int            `json:"posts_generated"`
		ContentMixMap  map[string]int `json:"content_mix_map,omitempty"`
	}{
		ContentPlan:    plan,
		PostsGenerated: int(postsCount),
		ContentMixMap:  contentMix,
	}

	return c.JSON(response)
}

// ListContentPlans returns all content plans for a brand
func (h *ContentPlanHandler) ListContentPlans(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] ListContentPlans - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	db := database.GetDB()
	var plans []models.ContentPlan

	if err := db.Where("brand_id = ? AND user_id = ?", brandUUID, userID).
		Order("created_at DESC").
		Find(&plans).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] ListContentPlans - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch content plans",
		})
	}

	log.Printf("✅ [CONTENT_PLAN] ListContentPlans - Found %d plans", len(plans))

	// Return list with data/count format (REST standard)
	return c.JSON(fiber.Map{
		"data":  plans,
		"count": len(plans),
	})
}

// GetPlanPosts returns all posts for a content plan
func (h *ContentPlanHandler) GetPlanPosts(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] GetPlanPosts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	planID := c.Params("plan_id")
	planUUID, err := uuid.Parse(planID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	db := database.GetDB()

	// Verify plan ownership
	var plan models.ContentPlan
	if err := db.Where("id = ? AND user_id = ?", planUUID, userID).First(&plan).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	// Get posts
	var posts []models.Post
	if err := db.Where("content_plan_id = ?", planUUID).
		Preload("Brand").
		Order("scheduled_time ASC").
		Find(&posts).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] GetPlanPosts - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch posts",
		})
	}

	log.Printf("✅ [CONTENT_PLAN] GetPlanPosts - Found %d posts", len(posts))

	// Return list with data/count format (REST standard)
	return c.JSON(fiber.Map{
		"data":  posts,
		"count": len(posts),
	})
}

// DeleteContentPlan deletes a content plan and all its posts
func (h *ContentPlanHandler) DeleteContentPlan(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] DeleteContentPlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	planID := c.Params("plan_id")
	planUUID, err := uuid.Parse(planID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	db := database.GetDB()

	// Verify ownership
	var plan models.ContentPlan
	if err := db.Where("id = ? AND user_id = ?", planUUID, userID).First(&plan).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	// Delete all posts in this plan
	if err := db.Where("content_plan_id = ?", planUUID).Delete(&models.Post{}).Error; err != nil {
		log.Printf("⚠️ [CONTENT_PLAN] DeleteContentPlan - Failed to delete posts: %v", err)
	}

	// Delete plan
	if err := db.Delete(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] DeleteContentPlan - Failed to delete plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete content plan",
		})
	}

	log.Printf("✅ [CONTENT_PLAN] DeleteContentPlan - Plan deleted: %s", planID)

	// Return 204 No Content (REST standard)
	return c.SendStatus(fiber.StatusNoContent)
}

// UpdateContentPlanRequest represents the request to update a content plan
type UpdateContentPlanRequest struct {
	Name           *string  `json:"name"`            // Custom plan name
	TargetAudience *string  `json:"target_audience"` // Update target audience
	Goals          []string `json:"goals"`           // Update goals
	ContentThemes  []string `json:"content_themes"`  // Update themes
}

// UpdateContentPlan updates metadata for an existing content plan
func (h *ContentPlanHandler) UpdateContentPlan(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] UpdateContentPlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] UpdateContentPlan - Failed to get user ID: %v", err)
		return err
	}

	planID := c.Params("plan_id")
	planUUID, err := uuid.Parse(planID)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] UpdateContentPlan - Invalid plan ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	var req UpdateContentPlanRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [CONTENT_PLAN] UpdateContentPlan - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()

	// Verify plan ownership
	var plan models.ContentPlan
	if err := db.Where("id = ? AND user_id = ?", planUUID, userID).First(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] UpdateContentPlan - Plan not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	// Update fields (only if provided)
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.TargetAudience != nil {
		updates["target_audience"] = *req.TargetAudience
	}
	if len(req.Goals) > 0 {
		goalsJSON, _ := json.Marshal(req.Goals)
		updates["goals"] = datatypes.JSON(goalsJSON)
	}
	if len(req.ContentThemes) > 0 {
		themesJSON, _ := json.Marshal(req.ContentThemes)
		updates["content_themes"] = datatypes.JSON(themesJSON)
	}

	if len(updates) == 0 {
		log.Printf("⚠️ [CONTENT_PLAN] UpdateContentPlan - No fields to update")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No fields to update",
		})
	}

	if err := db.Model(&plan).Updates(updates).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] UpdateContentPlan - Failed to update: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update content plan",
		})
	}

	// Fetch updated plan
	if err := db.Preload("Brand").First(&plan, planUUID).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] UpdateContentPlan - Failed to fetch updated plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch updated plan",
		})
	}

	log.Printf("✅ [CONTENT_PLAN] UpdateContentPlan - Plan %s updated", planID)
	return c.JSON(plan)
}

// PausePlan pauses a content plan (sets all draft posts to paused status)
func (h *ContentPlanHandler) PausePlan(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] PausePlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] PausePlan - Failed to get user ID: %v", err)
		return err
	}

	planID := c.Params("plan_id")
	planUUID, err := uuid.Parse(planID)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] PausePlan - Invalid plan ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	db := database.GetDB()

	// Verify plan ownership
	var plan models.ContentPlan
	if err := db.Where("id = ? AND user_id = ?", planUUID, userID).First(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] PausePlan - Plan not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	// Update plan status
	if err := db.Model(&plan).Update("status", "paused").Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] PausePlan - Failed to pause plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to pause plan",
		})
	}

	// Pause all draft and approved posts in this plan
	result := db.Model(&models.Post{}).
		Where("content_plan_id = ? AND status IN ?", planUUID, []string{"draft", "approved"}).
		Update("status", "paused")

	if result.Error != nil {
		log.Printf("⚠️ [CONTENT_PLAN] PausePlan - Failed to pause posts: %v", result.Error)
	}

	log.Printf("✅ [CONTENT_PLAN] PausePlan - Plan %s paused (%d posts affected)", planID, result.RowsAffected)

	return c.JSON(fiber.Map{
		"message":        "Plan paused successfully",
		"plan_id":        planID,
		"posts_affected": result.RowsAffected,
	})
}

// ResumePlan resumes a paused content plan (sets paused posts back to draft)
func (h *ContentPlanHandler) ResumePlan(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] ResumePlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] ResumePlan - Failed to get user ID: %v", err)
		return err
	}

	planID := c.Params("plan_id")
	planUUID, err := uuid.Parse(planID)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] ResumePlan - Invalid plan ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	db := database.GetDB()

	// Verify plan ownership
	var plan models.ContentPlan
	if err := db.Where("id = ? AND user_id = ?", planUUID, userID).First(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] ResumePlan - Plan not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	// Update plan status
	if err := db.Model(&plan).Update("status", "completed").Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] ResumePlan - Failed to resume plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to resume plan",
		})
	}

	// Resume all paused posts (set back to draft)
	result := db.Model(&models.Post{}).
		Where("content_plan_id = ? AND status = ?", planUUID, "paused").
		Update("status", "draft")

	if result.Error != nil {
		log.Printf("⚠️ [CONTENT_PLAN] ResumePlan - Failed to resume posts: %v", result.Error)
	}

	log.Printf("✅ [CONTENT_PLAN] ResumePlan - Plan %s resumed (%d posts affected)", planID, result.RowsAffected)

	return c.JSON(fiber.Map{
		"message":        "Plan resumed successfully",
		"plan_id":        planID,
		"posts_affected": result.RowsAffected,
	})
}

// DuplicatePlan creates a copy of an existing content plan
func (h *ContentPlanHandler) DuplicatePlan(c *fiber.Ctx) error {
	log.Printf("🔵 [CONTENT_PLAN] DuplicatePlan - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] DuplicatePlan - Failed to get user ID: %v", err)
		return err
	}

	planID := c.Params("plan_id")
	planUUID, err := uuid.Parse(planID)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] DuplicatePlan - Invalid plan ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid plan ID format",
		})
	}

	db := database.GetDB()

	// Fetch original plan with posts
	var originalPlan models.ContentPlan
	if err := db.Preload("Posts").Where("id = ? AND user_id = ?", planUUID, userID).First(&originalPlan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] DuplicatePlan - Plan not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Content plan not found",
		})
	}

	// Create new plan (copy of original)
	newPlan := models.ContentPlan{
		ID:             uuid.New(),
		BrandID:        originalPlan.BrandID,
		UserID:         originalPlan.UserID,
		Goals:          originalPlan.Goals,
		ContentThemes:  originalPlan.ContentThemes,
		TargetAudience: originalPlan.TargetAudience,
		PostingTimes:   originalPlan.PostingTimes,
		Duration:       originalPlan.Duration,
		PostsCount:     originalPlan.PostsCount,
		StartDate:      time.Now().UTC(),
		EndDate:        calculateNewEndDate(originalPlan.Duration),
		Status:         "completed", // Mark as completed (posts are drafts)
		ContentMix:     originalPlan.ContentMix,
	}

	if err := db.Create(&newPlan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] DuplicatePlan - Failed to create plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to duplicate plan",
		})
	}

	// Duplicate posts
	duplicatedPosts := 0
	for _, originalPost := range originalPlan.Posts {
		newPost := models.Post{
			ID:             uuid.New(),
			BrandID:        originalPost.BrandID,
			ContentPlanID:  &newPlan.ID,
			Theme:          originalPost.Theme,
			AutoGenerated:  originalPost.AutoGenerated,
			ScheduledTime:  calculateNewScheduledTime(originalPost.ScheduledTime, originalPlan.StartDate, newPlan.StartDate),
			Status:         "draft", // All duplicated posts start as draft
			ImageURL:       originalPost.ImageURL,
			Caption:        originalPost.Caption,
			PlatformTarget: originalPost.PlatformTarget,
		}

		if err := db.Create(&newPost).Error; err != nil {
			log.Printf("⚠️ [CONTENT_PLAN] DuplicatePlan - Failed to duplicate post: %v", err)
			continue
		}
		duplicatedPosts++
	}

	log.Printf("✅ [CONTENT_PLAN] DuplicatePlan - Plan duplicated: %s -> %s (%d posts)", planID, newPlan.ID, duplicatedPosts)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message":          "Plan duplicated successfully",
		"original_plan_id": planID,
		"new_plan_id":      newPlan.ID.String(),
		"posts_duplicated": duplicatedPosts,
		"new_plan":         newPlan,
	})
}

// Helper function to calculate new end date based on duration
func calculateNewEndDate(duration string) time.Time {
	startDate := time.Now().UTC()
	switch duration {
	case "1_day":
		return startDate.Add(23*time.Hour + 59*time.Minute + 59*time.Second) // Same day, end of day
	case "3_days":
		return startDate.AddDate(0, 0, 2).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	case "7_days":
		return startDate.AddDate(0, 0, 6).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	case "1_month":
		return startDate.AddDate(0, 1, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	case "3_months":
		return startDate.AddDate(0, 3, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	case "6_months":
		return startDate.AddDate(0, 6, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	default:
		return startDate.AddDate(0, 1, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	}
}

// Helper function to calculate new scheduled time (offset from original plan start to new plan start)
func calculateNewScheduledTime(originalScheduledTime, originalPlanStart, newPlanStart time.Time) time.Time {
	offset := originalScheduledTime.Sub(originalPlanStart)
	return newPlanStart.Add(offset)
}
