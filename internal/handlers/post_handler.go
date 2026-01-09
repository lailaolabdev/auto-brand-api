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
	"gorm.io/datatypes"
)

// PostHandler handles post-related requests
type PostHandler struct {
	aiService *services.AIService
}

// NewPostHandler creates a new post handler
func NewPostHandler(aiService *services.AIService) *PostHandler {
	return &PostHandler{
		aiService: aiService,
	}
}

// CreatePostRequest represents the request to create a post
type CreatePostRequest struct {
	BrandID        string   `json:"brand_id" validate:"required"`
	ScheduledTime  time.Time `json:"scheduled_time" validate:"required"`
	Caption        string    `json:"caption"`
	PlatformTarget string    `json:"platform_target" validate:"required"`
	ImageURL       string    `json:"image_url"`                      // Legacy: single image
	Images         []string  `json:"images"`                         // NEW: multiple images for carousel
	VideoURL       *string   `json:"video_url"`                      // NEW: video URL for video posts
	PostType       string    `json:"post_type"`                      // NEW: single_image, carousel, video, story
}

// UpdatePostRequest represents the request to update a post
type UpdatePostRequest struct {
	ScheduledTime  *time.Time `json:"scheduled_time"`
	Caption        *string    `json:"caption"`
	PlatformTarget *string    `json:"platform_target"`
	ImageURL       *string    `json:"image_url"`              // Legacy: single image
	Images         *[]string  `json:"images"`                 // NEW: multiple images
	VideoURL       *string    `json:"video_url"`              // NEW: video URL
	PostType       *string    `json:"post_type"`              // NEW: post type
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

	log.Printf("🔵 [POST] ListPosts - User ID: %s, Filters: brand_id=%s, status=%s, platform=%s, content_plan_id=%s",
		userID, c.Query("brand_id"), c.Query("status"), c.Query("platform"), c.Query("content_plan_id"))

	// Optional filters
	brandID := c.Query("brand_id")
	status := c.Query("status")
	platform := c.Query("platform")
	contentPlanID := c.Query("content_plan_id")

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
	if contentPlanID != "" {
		query = query.Where("posts.content_plan_id = ?", contentPlanID)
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

	// Determine post type
	postType := req.PostType
	if postType == "" {
		if req.VideoURL != nil && *req.VideoURL != "" {
			postType = "video"
		} else if len(req.Images) > 1 {
			postType = "carousel"
		} else {
			postType = "single_image"
		}
	}

	// Validate post type
	validPostTypes := map[string]bool{
		"single_image": true,
		"carousel":     true,
		"video":        true,
		"story":        true,
	}
	if !validPostTypes[postType] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post_type. Must be single_image, carousel, video, or story",
		})
	}

	// Convert images array to JSON
	var imagesJSON datatypes.JSON
	if len(req.Images) > 0 {
		// Build array of image objects
		imageObjects := make([]map[string]string, len(req.Images))
		for i, url := range req.Images {
			imageObjects[i] = map[string]string{
				"url": url,
				"alt": fmt.Sprintf("Image %d", i+1),
			}
		}
		imagesBytes, _ := json.Marshal(imageObjects)
		imagesJSON = datatypes.JSON(imagesBytes)
	} else if req.ImageURL != "" {
		// Legacy single image - convert to array
		imageObjects := []map[string]string{{
			"url": req.ImageURL,
			"alt": "Image 1",
		}}
		imagesBytes, _ := json.Marshal(imageObjects)
		imagesJSON = datatypes.JSON(imagesBytes)
	}

	// Create post
	post := models.Post{
		BrandID:        brandID,
		ScheduledTime:  req.ScheduledTime,
		Caption:        req.Caption,
		PlatformTarget: req.PlatformTarget,
		ImageURL:       req.ImageURL, // Keep legacy field for backward compatibility
		Images:         imagesJSON,
		VideoURL:       req.VideoURL,
		PostType:       postType,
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
	log.Printf("🔵 [POST] ApprovePost - Request received")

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

	// Check if already approved
	if post.ApprovalStatus == models.ApprovalStatusApproved {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post is already approved",
		})
	}

	// Check if being regenerated
	if post.ApprovalStatus == models.ApprovalStatusRegenerating {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post is currently being regenerated. Please wait.",
		})
	}

	// Update status to approved (both approval_status and status)
	now := time.Now().UTC()
	if err := db.Model(&post).Updates(map[string]interface{}{
		"status":          "approved",
		"approval_status": models.ApprovalStatusApproved,
		"approved_at":     now,
	}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to approve post",
		})
	}

	log.Printf("✅ [POST] ApprovePost - Post %s approved", postID)

	// Check if all posts in the plan are approved
	allApproved := false
	if post.ContentPlanID != nil {
		var pendingCount int64
		db.Model(&models.Post{}).
			Where("content_plan_id = ? AND approval_status != ?", post.ContentPlanID, models.ApprovalStatusApproved).
			Count(&pendingCount)
		allApproved = pendingCount == 0
	}

	// Reload with relationships
	db.Preload("Brand").First(&post, post.ID)

	return c.JSON(fiber.Map{
		"success":      true,
		"message":      "Post approved successfully",
		"post":         post,
		"all_approved": allApproved,
	})
}

// RegeneratePostRequest represents the request to regenerate a post with feedback
type RegeneratePostRequest struct {
	Feedback        string `json:"feedback"`
	RegenerateText  bool   `json:"regenerate_text"`
	RegenerateImage bool   `json:"regenerate_image"`
}

// RegeneratePost regenerates AI content for a post based on user feedback
func (h *PostHandler) RegeneratePost(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] RegeneratePost - Request received")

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

	// Parse request body
	var req RegeneratePostRequest
	if err := c.BodyParser(&req); err != nil {
		// If no body, default to regenerating text
		req.RegenerateText = true
	}

	// Require feedback
	if req.Feedback == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Feedback is required to regenerate content",
		})
	}

	// Default to regenerating text if nothing specified
	if !req.RegenerateText && !req.RegenerateImage {
		req.RegenerateText = true
	}

	db := database.GetDB()

	// Find post with brand (needed for AI context)
	var post models.Post
	if err := db.Preload("Brand").
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Check if being regenerated
	if post.ApprovalStatus == models.ApprovalStatusRegenerating {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Post is already being regenerated. Please wait.",
		})
	}

	// Check if already approved
	if post.ApprovalStatus == models.ApprovalStatusApproved {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot regenerate an approved post",
		})
	}

	// Store previous content for history
	previousCaption := post.Caption
	previousImageURL := post.ImageURL

	// Mark as regenerating
	if err := db.Model(&post).Updates(map[string]interface{}{
		"approval_status": models.ApprovalStatusRegenerating,
		"last_feedback":   req.Feedback,
	}).Error; err != nil {
		log.Printf("🔴 [POST] Failed to mark post as regenerating: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to start regeneration",
		})
	}

	log.Printf("🔄 [POST] Regenerating post %s with feedback: %s", postID, req.Feedback)

	// Regenerate content with AI
	ctx := context.Background()
	newCaption := post.Caption
	newImageURL := post.ImageURL

	if req.RegenerateText && h.aiService != nil {
		regeneratedCaption, err := h.aiService.RegenerateCaption(ctx, &services.RegenerateCaptionRequest{
			Brand:           &post.Brand,
			OriginalCaption: post.Caption,
			Feedback:        req.Feedback,
			Theme:           post.Theme,
			Platform:        post.PlatformTarget,
		})
		if err != nil {
			log.Printf("🔴 [POST] AI regeneration failed: %v", err)
			// Revert status on failure
			db.Model(&post).Update("approval_status", models.ApprovalStatusPending)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "AI regeneration failed. Please try again.",
			})
		}
		newCaption = regeneratedCaption
	}

	// TODO: Implement image regeneration if req.RegenerateImage
	if req.RegenerateImage {
		log.Printf("⚠️ [POST] Image regeneration not yet implemented")
	}

	// Save regeneration history
	regeneration := models.PostRegeneration{
		PostID:           post.ID,
		Feedback:         req.Feedback,
		PreviousCaption:  previousCaption,
		PreviousImageURL: previousImageURL,
		NewCaption:       newCaption,
		NewImageURL:      newImageURL,
		RegenerateText:   req.RegenerateText,
		RegenerateImage:  req.RegenerateImage,
	}
	if err := db.Create(&regeneration).Error; err != nil {
		log.Printf("⚠️ [POST] Failed to save regeneration history: %v", err)
	}

	// Update post with new content
	if err := db.Model(&post).Updates(map[string]interface{}{
		"caption":          newCaption,
		"image_url":        newImageURL,
		"approval_status":  models.ApprovalStatusPending,
		"regenerate_count": post.RegenerateCount + 1,
	}).Error; err != nil {
		log.Printf("🔴 [POST] Failed to update post: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save regenerated content",
		})
	}

	// Reload post
	db.Preload("Brand").First(&post, postUUID)

	log.Printf("✅ [POST] Post %s regenerated successfully (version %d)", postID, post.RegenerateCount)

	return c.JSON(fiber.Map{
		"success": true,
		"message": fmt.Sprintf("Content regenerated successfully (version %d)", post.RegenerateCount),
		"post":    post,
		"changes": fiber.Map{
			"text_changed":  req.RegenerateText,
			"image_changed": req.RegenerateImage,
		},
	})
}

// GetRegenerationHistory returns the regeneration history for a post
func (h *PostHandler) GetRegenerationHistory(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] GetRegenerationHistory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
	postUUID, err := uuid.Parse(postID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid post ID",
		})
	}

	db := database.GetDB()

	// Verify ownership
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Get history
	var history []models.PostRegeneration
	if err := db.Where("post_id = ?", postUUID).
		Order("created_at DESC").
		Find(&history).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch history",
		})
	}

	return c.JSON(fiber.Map{
		"post_id":          postID,
		"regenerate_count": post.RegenerateCount,
		"history":          history,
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

// BulkApproveRequest represents request to approve multiple posts
type BulkApproveRequest struct {
	PostIDs []string `json:"post_ids" validate:"required"`
}

// BulkApproveResponse represents the response for bulk approve
type BulkApproveResponse struct {
	Success  []string `json:"success"`  // IDs of successfully approved posts
	Failed   []string `json:"failed"`   // IDs of posts that failed to approve
	Total    int      `json:"total"`    // Total posts requested
	Approved int      `json:"approved"` // Number successfully approved
}

// BulkApprovePosts approves multiple posts at once
func (h *PostHandler) BulkApprovePosts(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] BulkApprovePosts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [POST] BulkApprovePosts - Failed to get user ID: %v", err)
		return err
	}

	var req BulkApproveRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [POST] BulkApprovePosts - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if len(req.PostIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "post_ids cannot be empty",
		})
	}

	db := database.GetDB()
	response := BulkApproveResponse{
		Success:  []string{},
		Failed:   []string{},
		Total:    len(req.PostIDs),
		Approved: 0,
	}

	// Process each post
	for _, postIDStr := range req.PostIDs {
		postUUID, err := uuid.Parse(postIDStr)
		if err != nil {
			log.Printf("⚠️ [POST] BulkApprovePosts - Invalid post ID '%s': %v", postIDStr, err)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		var post models.Post
		// Verify ownership through brand
		if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
			Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
			First(&post).Error; err != nil {
			log.Printf("⚠️ [POST] BulkApprovePosts - Post %s not found or access denied", postIDStr)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		// Check if post is in draft status
		if post.Status != "draft" {
			log.Printf("⚠️ [POST] BulkApprovePosts - Post %s is not in draft status (current: %s)", postIDStr, post.Status)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		// Update to approved
		if err := db.Model(&post).Update("status", "approved").Error; err != nil {
			log.Printf("🔴 [POST] BulkApprovePosts - Failed to approve post %s: %v", postIDStr, err)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		response.Success = append(response.Success, postIDStr)
		response.Approved++
	}

	log.Printf("✅ [POST] BulkApprovePosts - Approved %d/%d posts", response.Approved, response.Total)
	return c.JSON(response)
}

// BulkDeleteRequest represents request to delete multiple posts
type BulkDeleteRequest struct {
	PostIDs []string `json:"post_ids" validate:"required"`
}

// BulkDeleteResponse represents the response for bulk delete
type BulkDeleteResponse struct {
	Success []string `json:"success"` // IDs of successfully deleted posts
	Failed  []string `json:"failed"`  // IDs of posts that failed to delete
	Total   int      `json:"total"`   // Total posts requested
	Deleted int      `json:"deleted"` // Number successfully deleted
}

// BulkDeletePosts deletes multiple posts at once
func (h *PostHandler) BulkDeletePosts(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] BulkDeletePosts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [POST] BulkDeletePosts - Failed to get user ID: %v", err)
		return err
	}

	var req BulkDeleteRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [POST] BulkDeletePosts - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if len(req.PostIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "post_ids cannot be empty",
		})
	}

	db := database.GetDB()
	response := BulkDeleteResponse{
		Success: []string{},
		Failed:  []string{},
		Total:   len(req.PostIDs),
		Deleted: 0,
	}

	// Process each post
	for _, postIDStr := range req.PostIDs {
		postUUID, err := uuid.Parse(postIDStr)
		if err != nil {
			log.Printf("⚠️ [POST] BulkDeletePosts - Invalid post ID '%s': %v", postIDStr, err)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		var post models.Post
		// Verify ownership through brand
		if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
			Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
			First(&post).Error; err != nil {
			log.Printf("⚠️ [POST] BulkDeletePosts - Post %s not found or access denied", postIDStr)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		// Delete the post
		if err := db.Delete(&post).Error; err != nil {
			log.Printf("🔴 [POST] BulkDeletePosts - Failed to delete post %s: %v", postIDStr, err)
			response.Failed = append(response.Failed, postIDStr)
			continue
		}

		response.Success = append(response.Success, postIDStr)
		response.Deleted++
	}

	log.Printf("✅ [POST] BulkDeletePosts - Deleted %d/%d posts", response.Deleted, response.Total)
	return c.JSON(response)
}

// PublishNowRequest represents request to immediately publish a post
type PublishNowRequest struct {
	SkipValidation bool `json:"skip_validation"` // Optional: skip media validation
}

// PublishNow publishes a post immediately without waiting for scheduled time
func (h *PostHandler) PublishNow(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] PublishNow - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [POST] PublishNow - Failed to get user ID: %v", err)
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

	var req PublishNowRequest
	// Parse body (optional)
	c.BodyParser(&req)

	db := database.GetDB()

	// Find post and verify ownership
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		Preload("Brand").
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Check if already posted
	if post.Status == "posted" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":         "Post has already been published",
			"external_post_id": post.ExternalPostID,
		})
	}

	// Validate media (unless skipped)
	if !req.SkipValidation {
		mediaValidator := services.NewMediaValidatorService()
		imageURLs := post.GetImageURLs()
		
		if err := mediaValidator.ValidatePostMedia(imageURLs, post.VideoURL, post.PostType, post.PlatformTarget); err != nil {
			log.Printf("⚠️ [POST] PublishNow - Media validation failed: %v", err)
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": fmt.Sprintf("Media validation failed: %v", err),
			})
		}
	}

	// Get social connection
	var connection models.SocialConnection
	if err := db.Where("brand_id = ? AND platform = ? AND status = ?", 
		post.BrandID, post.PlatformTarget, "active").First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": fmt.Sprintf("No active %s connection found for this brand", post.PlatformTarget),
		})
	}

	// Decrypt access token (using base64 decode as fallback)
	accessTokenBytes, err := DecodeToken(string(connection.EncryptedToken))
	if err != nil {
		log.Printf("🔴 [POST] PublishNow - Failed to decrypt token: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to decrypt access token",
		})
	}
	accessToken := string(accessTokenBytes)

	// Post to social media with retry
	socialPoster := services.NewSocialPosterService()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	result, err := socialPoster.PostWithRetry(ctx, &connection, &post, accessToken, 2)

	// Update post status
	if err != nil || !result.Success {
		errorMsg := result.ErrorMessage
		if errorMsg == "" && err != nil {
			errorMsg = err.Error()
		}

		post.Status = "failed"
		post.ErrorMessage = &errorMsg
		post.RetryCount++
		db.Save(&post)

		log.Printf("❌ [POST] PublishNow - Failed to publish: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":         "Failed to publish post",
			"error_message": errorMsg,
			"can_retry":     post.CanRetry(),
		})
	}

	// Success - update post
	post.Status = "posted"
	externalID := result.ExternalPostID
	post.ExternalPostID = &externalID
	post.ErrorMessage = nil
	
	if err := db.Save(&post).Error; err != nil {
		log.Printf("⚠️ [POST] PublishNow - Post succeeded but failed to update database: %v", err)
	}

	log.Printf("✅ [POST] PublishNow - Post %s published successfully to %s (External ID: %s)", 
		postUUID, post.PlatformTarget, externalID)

	// Reload with relationships
	db.Preload("Brand").First(&post, post.ID)

	return c.JSON(fiber.Map{
		"message":         "Post published successfully",
		"post":            post,
		"external_post_id": externalID,
		"platform":        post.PlatformTarget,
	})
}

// RetryFailedPost retries posting a failed post
func (h *PostHandler) RetryFailedPost(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] RetryFailedPost - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	postID := c.Params("id")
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

	// Check if can retry
	if !post.CanRetry() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Cannot retry this post (status: %s, retry_count: %d)", post.Status, post.RetryCount),
		})
	}

	// Reset status to approved so it can be picked up by posting job
	// Or call PublishNow logic
	post.Status = "approved"
	post.ScheduledTime = time.Now() // Schedule for immediate posting
	
	if err := db.Save(&post).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to retry post",
		})
	}

	log.Printf("✅ [POST] RetryFailedPost - Post %s marked for retry", postUUID)

	return c.JSON(fiber.Map{
		"message": "Post queued for retry",
		"post":    post,
	})
}
