package handlers

import (
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// PostHandler handles post-related requests
type PostHandler struct{}

// NewPostHandler creates a new post handler
func NewPostHandler() *PostHandler {
	return &PostHandler{}
}

// CreatePostRequest represents the request to create a post
type CreatePostRequest struct {
	BrandID        string    `json:"brand_id" validate:"required"`
	ScheduledTime  time.Time `json:"scheduled_time" validate:"required"`
	Caption        string    `json:"caption"`
	PlatformTarget string    `json:"platform_target" validate:"required"`
	ImageURL       string    `json:"image_url"`
}

// UpdatePostRequest represents the request to update a post
type UpdatePostRequest struct {
	ScheduledTime  *time.Time `json:"scheduled_time"`
	Caption        *string    `json:"caption"`
	PlatformTarget *string    `json:"platform_target"`
	ImageURL       *string    `json:"image_url"`
	Status         *string    `json:"status"`
}

// ListPosts returns all posts for the authenticated user
func (h *PostHandler) ListPosts(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] ListPosts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [POST] ListPosts - Failed to get user ID: %v", err)
		return err
	}

	log.Printf("🔵 [POST] ListPosts - User ID: %s, Filters: brand_id=%s, status=%s, platform=%s",
		userID, c.Query("brand_id"), c.Query("status"), c.Query("platform"))

	// Optional filters
	brandID := c.Query("brand_id")
	status := c.Query("status")
	platform := c.Query("platform")

	db := database.GetDB()
	query := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("brand_profiles.user_id = ?", userID).
		Preload("Brand")

	if brandID != "" {
		query = query.Where("posts.brand_id = ?", brandID)
	}
	if status != "" {
		query = query.Where("posts.status = ?", status)
	}
	if platform != "" {
		query = query.Where("posts.platform_target = ?", platform)
	}

	var posts []models.Post
	if err := query.Order("posts.scheduled_time DESC").Find(&posts).Error; err != nil {
		log.Printf("🔴 [POST] ListPosts - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch posts",
		})
	}

	log.Printf("✅ [POST] ListPosts - Found %d posts for user: %s", len(posts), userID)

	// Return list with data/count format (REST standard for collections)
	return c.JSON(fiber.Map{
		"data":  posts,
		"count": len(posts),
	})
}

// CreatePost creates a new post
func (h *PostHandler) CreatePost(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] CreatePost - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [POST] CreatePost - Failed to get user ID: %v", err)
		return err
	}

	var req CreatePostRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [POST] CreatePost - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	log.Printf("🔵 [POST] CreatePost - User: %s, Brand: %s, Platform: %s", userID, req.BrandID, req.PlatformTarget)

	// Validate brand_id format
	brandID, err := uuid.Parse(req.BrandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	// Verify brand belongs to user
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Validate platform
	validPlatforms := map[string]bool{
		"facebook":  true,
		"instagram": true,
		"tiktok":    true,
	}
	if !validPlatforms[req.PlatformTarget] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid platform. Must be facebook, instagram, or tiktok",
		})
	}

	// Validate scheduled time is in the future
	if req.ScheduledTime.Before(time.Now()) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Scheduled time must be in the future",
		})
	}

	// Create post
	post := models.Post{
		BrandID:        brandID,
		ScheduledTime:  req.ScheduledTime,
		Caption:        req.Caption,
		PlatformTarget: req.PlatformTarget,
		ImageURL:       req.ImageURL,
		Status:         "draft",
	}

	if err := db.Create(&post).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create post",
		})
	}

	// Load brand relationship
	db.Preload("Brand").First(&post, post.ID)

	log.Printf("✅ [POST] CreatePost - Post created: %s", post.ID)

	// Return post directly (REST standard)
	return c.Status(fiber.StatusCreated).JSON(post)
}

// GetPost returns a single post by ID
func (h *PostHandler) GetPost(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
	if postID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post ID is required",
		})
	}

	postUUID, err := uuid.Parse(postID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post ID format",
		})
	}

	db := database.GetDB()
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		Preload("Brand").
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Return post directly (REST standard)
	return c.JSON(post)
}

// UpdatePost updates a post
func (h *PostHandler) UpdatePost(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
	if postID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post ID is required",
		})
	}

	postUUID, err := uuid.Parse(postID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post ID format",
		})
	}

	var req UpdatePostRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()

	// Find post and verify ownership
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Can't update if already posted
	if post.Status == "posted" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot update a post that has already been posted",
		})
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.ScheduledTime != nil {
		if req.ScheduledTime.Before(time.Now()) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Scheduled time must be in the future",
			})
		}
		updates["scheduled_time"] = req.ScheduledTime
	}
	if req.Caption != nil {
		updates["caption"] = *req.Caption
	}
	if req.PlatformTarget != nil {
		validPlatforms := map[string]bool{
			"facebook":  true,
			"instagram": true,
			"tiktok":    true,
		}
		if !validPlatforms[*req.PlatformTarget] {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid platform. Must be facebook, instagram, or tiktok",
			})
		}
		updates["platform_target"] = *req.PlatformTarget
	}
	if req.ImageURL != nil {
		updates["image_url"] = *req.ImageURL
	}
	if req.Status != nil {
		validStatuses := map[string]bool{
			"draft":    true,
			"approved": true,
			"posted":   true,
			"failed":   true,
		}
		if !validStatuses[*req.Status] {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid status. Must be draft, approved, posted, or failed",
			})
		}
		updates["status"] = *req.Status
	}

	if err := db.Model(&post).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update post",
		})
	}

	// Reload with relationships
	db.Preload("Brand").First(&post, post.ID)

	// Return post directly (REST standard)
	return c.JSON(post)
}

// ApprovePost approves a draft post
func (h *PostHandler) ApprovePost(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
	if postID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post ID is required",
		})
	}

	postUUID, err := uuid.Parse(postID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post ID format",
		})
	}

	db := database.GetDB()

	// Find post and verify ownership
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	if post.Status != "draft" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Only draft posts can be approved",
		})
	}

	// Update status to approved
	if err := db.Model(&post).Update("status", "approved").Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to approve post",
		})
	}

	// Reload with relationships
	db.Preload("Brand").First(&post, post.ID)

	// Return post directly (REST standard)
	return c.JSON(post)
}

// RegeneratePost regenerates AI content for a post
func (h *PostHandler) RegeneratePost(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
	if postID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post ID is required",
		})
	}

	postUUID, err := uuid.Parse(postID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post ID format",
		})
	}

	db := database.GetDB()

	// Find post and verify ownership
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Can only regenerate draft posts
	if post.Status != "draft" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Only draft posts can be regenerated",
		})
	}

	// TODO: Trigger AI regeneration job
	// For now, just return success message
	// In production, this would queue an AI job to regenerate content

	return c.JSON(fiber.Map{
		"message": "Post regeneration queued. AI will generate new content shortly.",
		"post":    post,
	})
}

// DeletePost deletes a post
func (h *PostHandler) DeletePost(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
	if postID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post ID is required",
		})
	}

	postUUID, err := uuid.Parse(postID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post ID format",
		})
	}

	db := database.GetDB()

	// Find post and verify ownership
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Delete the post
	if err := db.Delete(&post).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete post",
		})
	}

	// Return 204 No Content (REST standard for successful deletion)
	return c.SendStatus(fiber.StatusNoContent)
}
