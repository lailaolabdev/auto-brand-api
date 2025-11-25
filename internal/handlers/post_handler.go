package handlers

import (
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
	ImageURL       string    `json:"image_url"`
	Caption        string    `json:"caption"`
	PlatformTarget string    `json:"platform_target"`
}

// UpdatePostRequest represents the request to update a post
type UpdatePostRequest struct {
	Caption       *string    `json:"caption"`
	ScheduledTime *time.Time `json:"scheduled_time"`
	ImageURL      *string    `json:"image_url"`
}

// ListPosts returns posts for a brand
func (h *PostHandler) ListPosts(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Query("brand_id")
	status := c.Query("status")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	db := database.GetDB()

	// If brand_id provided, verify ownership
	if brandID != "" {
		brandUUID, err := uuid.Parse(brandID)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID",
			})
		}

		_, err = ValidateBrandOwnership(brandUUID, userID)
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Brand not found",
			})
		}
	}

	// Build query
	query := db.Model(&models.Post{}).
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("brand_profiles.user_id = ?", userID)

	if brandID != "" {
		query = query.Where("posts.brand_id = ?", brandID)
	}

	if status != "" {
		query = query.Where("posts.status = ?", status)
	}

	if startDate != "" {
		query = query.Where("posts.scheduled_time >= ?", startDate)
	}

	if endDate != "" {
		query = query.Where("posts.scheduled_time <= ?", endDate)
	}

	var posts []models.Post
	if err := query.Order("scheduled_time DESC").Find(&posts).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch posts",
		})
	}

	return c.JSON(fiber.Map{
		"posts": posts,
		"count": len(posts),
	})
}

// GetPost returns a specific post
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

	db := database.GetDB()
	var post models.Post

	// Verify ownership through brand
	if err := db.
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	return c.JSON(post)
}

// CreatePost creates a new post (typically called by AI generation service)
func (h *PostHandler) CreatePost(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	var req CreatePostRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Verify brand ownership
	brandUUID, err := uuid.Parse(req.BrandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	post := models.Post{
		BrandID:        brandUUID,
		ScheduledTime:  req.ScheduledTime,
		ImageURL:       req.ImageURL,
		Caption:        req.Caption,
		PlatformTarget: req.PlatformTarget,
		Status:         "draft",
	}

	db := database.GetDB()
	if err := db.Create(&post).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create post",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Post created successfully",
		"post":    post,
	})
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

	var req UpdatePostRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	var post models.Post

	// Verify ownership
	if err := db.
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Don't allow editing posted posts
	if post.Status == "posted" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot edit already posted content",
		})
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.Caption != nil {
		updates["caption"] = *req.Caption
	}
	if req.ScheduledTime != nil {
		updates["scheduled_time"] = *req.ScheduledTime
	}
	if req.ImageURL != nil {
		updates["image_url"] = *req.ImageURL
	}

	if err := db.Model(&post).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update post",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Post updated successfully",
		"post":    post,
	})
}

// ApprovePost approves a draft post for posting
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

	db := database.GetDB()
	var post models.Post

	// Verify ownership
	if err := db.
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Update status to approved
	post.Status = "approved"
	if err := db.Save(&post).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to approve post",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Post approved successfully",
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

	db := database.GetDB()
	var post models.Post

	// Verify ownership
	if err := db.
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Don't allow deleting posted posts
	if post.Status == "posted" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot delete already posted content",
		})
	}

	if err := db.Delete(&post).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete post",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Post deleted successfully",
	})
}

// RegeneratePost requests a new AI-generated image for a post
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

	db := database.GetDB()
	var post models.Post

	// Verify ownership
	if err := db.
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// TODO: Implement AI regeneration logic
	// This would call the AI generation service to create a new image/caption

	return c.JSON(fiber.Map{
		"message": "Regeneration request queued",
		"post":    post,
	})
}
