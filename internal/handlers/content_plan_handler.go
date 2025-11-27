package handlers

import (
	"context"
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
)

// ContentPlanHandler handles content plan operations
type ContentPlanHandler struct {
	strategyService *services.ContentStrategyService
}

// NewContentPlanHandler creates a new content plan handler
func NewContentPlanHandler(strategyService *services.ContentStrategyService) *ContentPlanHandler {
	return &ContentPlanHandler{
		strategyService: strategyService,
	}
}

// CreateContentPlanRequest represents the request to create a content plan
type CreateContentPlanRequest struct {
	Goals          []string `json:"goals" validate:"required"`
	ContentThemes  []string `json:"content_themes" validate:"required"`
	TargetAudience string   `json:"target_audience" validate:"required"`
	PostingTimes   []string `json:"posting_times" validate:"required"`
	Duration       string   `json:"duration" validate:"required"` // "7_days", "1_month", "3_months", "6_months"
	PostsCount     int      `json:"posts_count" validate:"required,min=1,max=200"`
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
		"7_days": true, "1_month": true, "3_months": true, "6_months": true,
	}
	if !validDurations[req.Duration] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid duration. Must be one of: 7_days, 1_month, 3_months, 6_months",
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

	// Convert arrays to JSON
	goalsJSON, _ := json.Marshal(req.Goals)
	themesJSON, _ := json.Marshal(req.ContentThemes)
	timesJSON, _ := json.Marshal(req.PostingTimes)

	// Create content plan
	startDate := time.Now()
	plan := models.ContentPlan{
		BrandID:        brandUUID,
		UserID:         userID,
		Goals:          goalsJSON,
		ContentThemes:  themesJSON,
		TargetAudience: req.TargetAudience,
		PostingTimes:   timesJSON,
		Duration:       req.Duration,
		PostsCount:     req.PostsCount,
		StartDate:      startDate,
		Status:         "generating",
	}
	plan.EndDate = plan.CalculateEndDate()

	// Save plan to database
	if err := db.Create(&plan).Error; err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Failed to create plan: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create content plan",
		})
	}

	log.Printf("✅ [CONTENT_PLAN] CreateContentPlan - Plan created: %s", plan.ID)

	// Generate posts with AI (synchronous for MVP)
	ctx := context.Background()
	posts, err := h.strategyService.GenerateContentPlan(ctx, &plan, &brand)
	if err != nil {
		log.Printf("🔴 [CONTENT_PLAN] CreateContentPlan - Failed to generate posts: %v", err)

		// Update plan status to failed
		db.Model(&plan).Updates(map[string]interface{}{
			"status":        "failed",
			"error_message": err.Error(),
		})

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to generate content: %v", err),
		})
	}

	// Save generated posts
	for i := range posts {
		if err := db.Create(&posts[i]).Error; err != nil {
			log.Printf("⚠️ [CONTENT_PLAN] CreateContentPlan - Failed to save post %d: %v", i+1, err)
			continue
		}
	}

	// Update plan status to completed
	db.Model(&plan).Updates(map[string]interface{}{
		"status": "completed",
	})

	log.Printf("✅ [CONTENT_PLAN] CreateContentPlan - Successfully generated %d posts", len(posts))

	// Reload plan with updated data
	db.First(&plan, plan.ID)

	// Parse content mix for response
	var contentMix map[string]int
	if plan.ContentMix != nil {
		json.Unmarshal(plan.ContentMix, &contentMix)
	}

	// Return plan directly (REST standard)
	response := struct {
		models.ContentPlan
		PostsGenerated int            `json:"posts_generated"`
		ContentMixMap  map[string]int `json:"content_mix_map,omitempty"`
	}{
		ContentPlan:    plan,
		PostsGenerated: len(posts),
		ContentMixMap:  contentMix,
	}

	return c.Status(fiber.StatusCreated).JSON(response)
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
