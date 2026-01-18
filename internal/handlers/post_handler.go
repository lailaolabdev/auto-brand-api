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
	aiService          *services.AIService
	geminiImageService *services.GeminiImageService // For image regeneration
	jwtSecret          string                       // For token decryption (used in PublishNow)
}

// NewPostHandler creates a new post handler
func NewPostHandler(
	aiService *services.AIService, 
	geminiImageService *services.GeminiImageService,
	jwtSecret string,
) *PostHandler {
	return &PostHandler{
		aiService:          aiService,
		geminiImageService: geminiImageService,
		jwtSecret:          jwtSecret,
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

	// Check max regeneration limit
	if !post.CanRegenerate() {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error":              "Maximum regenerations reached",
			"max_regenerations":  models.MaxRegenerations,
			"regenerate_count":   post.RegenerateCount,
			"message":            fmt.Sprintf("This post has already been regenerated %d times. Maximum is %d.", post.RegenerateCount, models.MaxRegenerations),
		})
	}

	// Check if this is the first version and save it
	var existingVersions int64
	db.Model(&models.PostVersion{}).Where("post_id = ?", post.ID).Count(&existingVersions)
	
	if existingVersions == 0 {
		// Save original content as version 1
		originalVersion := models.PostVersion{
			PostID:        post.ID,
			VersionNumber: 1,
			Caption:       post.Caption,
			ImageURL:      post.ImageURL,
			Images:        post.Images,
			VideoURL:      post.VideoURL,
			IsSelected:    false, // Will be replaced by new version
			Feedback:      nil,   // Original has no feedback
		}
		if err := db.Create(&originalVersion).Error; err != nil {
			log.Printf("⚠️ [POST] Failed to save original version: %v", err)
		} else {
			log.Printf("✅ [POST] Saved original content as version 1")
		}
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

	// Track new status for partial success
	newCaptionStatus := post.CaptionStatus
	newImageStatus := post.ImageStatus
	newImageSource := post.ImageSource
	var newImageFailReason *string

	// Regenerate image using Gemini 2.0 Flash (Nano Banana)
	if req.RegenerateImage && h.geminiImageService != nil {
		log.Printf("🎨 [POST] Regenerating image with feedback: %s", req.Feedback)
		
		// Fetch product info for better image generation
		productName := ""
		productPrice := ""
		productImageURL := ""
		var products []models.Product
		db.Where("brand_id = ? AND status = ?", post.BrandID, "active").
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
		
		// Analyze caption and build professional image prompt
		captionAnalysis := services.AnalyzeCaption(newCaption)
		baseImagePrompt := services.BuildImagePromptFromCaption(
			newCaption,
			productName,
			productPrice,
			productImageURL,
			post.Brand.Name,
			captionAnalysis,
		)
		
		// Append user's specific feedback
		imagePrompt := fmt.Sprintf(`%s

User feedback: %s
Theme: %s

IMPORTANT: Follow the user's feedback while maintaining professional e-commerce styling.`,
			baseImagePrompt, req.Feedback, post.Theme)

		// Collect reference images
		var referenceURLs []string
		if previousImageURL != "" {
			referenceURLs = append(referenceURLs, previousImageURL)
		}
		// Add product image as reference
		if productImageURL != "" {
			referenceURLs = append(referenceURLs, productImageURL)
		}
		
		// Generate new image
		result, err := h.geminiImageService.RegenerateImage(imagePrompt, req.Feedback, referenceURLs)
		if err != nil {
			log.Printf("⚠️ [POST] Image regeneration failed: %v (keeping previous image)", err)
			// Update status to failed but keep previous image
			newImageStatus = models.GenerationStatusFailed
			failReason := fmt.Sprintf("Regeneration failed: %v", err)
			newImageFailReason = &failReason
		} else {
			newImageURL = result.ImageURL
			newImageStatus = models.GenerationStatusSuccess
			newImageSource = models.ImageSourceAIGenerated
			newImageFailReason = nil
			log.Printf("✅ [POST] Image regenerated successfully: %s", newImageURL)
		}
	}

	// Update caption status if text was regenerated
	if req.RegenerateText {
		newCaptionStatus = models.GenerationStatusSuccess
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

	// Save new content as a new version
	// First, unselect all previous versions
	db.Model(&models.PostVersion{}).Where("post_id = ?", post.ID).Update("is_selected", false)
	
	// Get next version number
	var maxVersionNumber int
	db.Model(&models.PostVersion{}).Where("post_id = ?", post.ID).Select("COALESCE(MAX(version_number), 0)").Scan(&maxVersionNumber)
	
	// Create new version
	feedbackPtr := &req.Feedback
	newVersion := models.PostVersion{
		PostID:        post.ID,
		VersionNumber: maxVersionNumber + 1,
		Caption:       newCaption,
		ImageURL:      newImageURL,
		Images:        post.Images,
		VideoURL:      post.VideoURL,
		IsSelected:    true, // New version is selected by default
		Feedback:      feedbackPtr,
	}
	if err := db.Create(&newVersion).Error; err != nil {
		log.Printf("⚠️ [POST] Failed to save new version: %v", err)
	} else {
		log.Printf("✅ [POST] Saved regenerated content as version %d", newVersion.VersionNumber)
	}

	// Update post with new content and partial success status
	updateFields := map[string]interface{}{
		"caption":           newCaption,
		"image_url":         newImageURL,
		"approval_status":   models.ApprovalStatusPending,
		"regenerate_count":  post.RegenerateCount + 1,
		"caption_status":    newCaptionStatus,
		"image_status":      newImageStatus,
		"image_source":      newImageSource,
		"image_fail_reason": newImageFailReason,
	}
	
	if err := db.Model(&post).Updates(updateFields).Error; err != nil {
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

// RetryImageGeneration retries image generation for a post with failed image
// POST /posts/:id/retry-image
// This is a quick action for users to retry image generation without feedback
func (h *PostHandler) RetryImageGeneration(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] RetryImageGeneration - Request received")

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

	// Find post
	var post models.Post
	if err := db.Preload("Brand").
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Check if image service is available
	if h.geminiImageService == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "Image generation service not available",
		})
	}

	log.Printf("🎨 [POST] Retrying image generation for post %s", postID)

	// Try to get product info for better image generation
	productName := ""
	productPrice := ""
	productImageURL := ""
	var products []models.Product
	database.GetDB().Where("brand_id = ? AND status = ?", post.BrandID, "active").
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

	// Analyze caption to build image prompt
	captionAnalysis := services.AnalyzeCaption(post.Caption)
	
	// Build image prompt from caption with product info
	imagePrompt := services.BuildImagePromptFromCaption(
		post.Caption,
		productName,
		productPrice,
		productImageURL,
		post.Brand.Name,
		captionAnalysis,
	)

	// Try to generate image
	result, genErr := h.geminiImageService.GenerateImage(imagePrompt, nil)
	
	if genErr != nil {
		log.Printf("⚠️ [POST] Image retry failed: %v", genErr)
		
		// Update status to failed
		failReason := fmt.Sprintf("Retry failed: %v", genErr)
		db.Model(&post).Updates(map[string]interface{}{
			"image_status":      models.GenerationStatusFailed,
			"image_fail_reason": failReason,
		})

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":   "Image generation failed",
			"details": genErr.Error(),
			"post":    post,
		})
	}

	// Success! Update post
	db.Model(&post).Updates(map[string]interface{}{
		"image_url":         result.ImageURL,
		"image_status":      models.GenerationStatusSuccess,
		"image_source":      models.ImageSourceAIGenerated,
		"image_fail_reason": nil,
	})

	// Reload post
	db.Preload("Brand").First(&post, postUUID)

	log.Printf("✅ [POST] Image regenerated successfully for post %s", postID)

	return c.JSON(fiber.Map{
		"success":   true,
		"message":   "Image generated successfully",
		"image_url": result.ImageURL,
		"post":      post,
	})
}

// UploadPostImage allows user to upload their own image for a post
// POST /posts/:id/upload-image
func (h *PostHandler) UploadPostImage(c *fiber.Ctx) error {
	log.Printf("🔵 [POST] UploadPostImage - Request received")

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

	// Get uploaded file
	file, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Image file is required",
		})
	}

	db := database.GetDB()

	// Find post
	var post models.Post
	if err := db.Preload("Brand").
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Upload to S3 (need S3 service - for now return error if not available)
	// This would typically be injected into the handler
	return c.Status(fiber.StatusNotImplemented).JSON(fiber.Map{
		"error":   "Image upload endpoint not fully implemented",
		"message": "Please use the regenerate endpoint or provide an image URL",
		"file":    file.Filename,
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

	// Get ALL social connections for this brand and platform
	// FIX: Changed from "active" to "connected" (the actual status stored in DB)
	// FIX: Changed from First() to Find() to get ALL connected pages
	var connections []models.SocialConnection
	if err := db.Where("brand_id = ? AND platform = ? AND status = ?", 
		post.BrandID, post.PlatformTarget, models.ConnectionStatusConnected).Find(&connections).Error; err != nil {
		log.Printf("🔴 [POST] PublishNow - Failed to query connections: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to query social connections",
		})
	}

	// Check if any connections found
	if len(connections) == 0 {
		// Provide detailed error with brand info for debugging
		log.Printf("🔴 [POST] PublishNow - No %s connections found for brand %s (%s)", 
			post.PlatformTarget, post.Brand.Name, post.BrandID)
		
		// Check if connections exist with different status (for better error message)
		var allConnections []models.SocialConnection
		db.Where("brand_id = ? AND platform = ?", post.BrandID, post.PlatformTarget).Find(&allConnections)
		
		if len(allConnections) > 0 {
			// Connections exist but not in "connected" status
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   fmt.Sprintf("No active %s connection found for brand '%s'", post.PlatformTarget, post.Brand.Name),
				"message": fmt.Sprintf("Found %d connection(s) but none are active. Please reconnect your %s page(s).", len(allConnections), post.PlatformTarget),
				"brand_id": post.BrandID,
			})
		}

		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error":   fmt.Sprintf("No %s pages connected to brand '%s'", post.PlatformTarget, post.Brand.Name),
			"message": "Please connect your Facebook page(s) to this brand first",
			"brand_id": post.BrandID,
			"how_to_fix": "Go to Settings > Connect Accounts and connect your Facebook page to this brand",
		})
	}

	log.Printf("🔵 [POST] PublishNow - Found %d %s connection(s) for brand %s", 
		len(connections), post.PlatformTarget, post.Brand.Name)

	// Post to social media
	socialPoster := services.NewSocialPosterService()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute) // Extended for multiple pages
	defer cancel()

	// Track results for each page
	type PostResult struct {
		PageName       string `json:"page_name"`
		PageID         string `json:"page_id"`
		Success        bool   `json:"success"`
		ExternalPostID string `json:"external_post_id,omitempty"`
		Error          string `json:"error,omitempty"`
	}
	
	var results []PostResult
	var successCount, failCount int
	var firstExternalID string

	// Post to ALL connected pages
	for _, connection := range connections {
		// Decrypt access token
		accessToken, err := connection.DecryptToken(h.jwtSecret)
		if err != nil {
			log.Printf("🔴 [POST] PublishNow - Failed to decrypt token for %s: %v", connection.AccountName, err)
			results = append(results, PostResult{
				PageName: connection.AccountName,
				PageID:   connection.ProviderAccountID,
				Success:  false,
				Error:    "Failed to decrypt access token",
			})
			failCount++
			continue
		}

		log.Printf("📤 [POST] PublishNow - Posting to page: %s (%s)", connection.AccountName, connection.ProviderAccountID)

		result, err := socialPoster.PostWithRetry(ctx, &connection, &post, accessToken, 2)

		if err != nil || !result.Success {
			errorMsg := "Unknown error"
			if result != nil && result.ErrorMessage != "" {
				errorMsg = result.ErrorMessage
			} else if err != nil {
				errorMsg = err.Error()
			}

			log.Printf("❌ [POST] PublishNow - Failed to publish to %s: %v", connection.AccountName, errorMsg)
			results = append(results, PostResult{
				PageName: connection.AccountName,
				PageID:   connection.ProviderAccountID,
				Success:  false,
				Error:    errorMsg,
			})
			failCount++
		} else {
			log.Printf("✅ [POST] PublishNow - Successfully posted to %s (External ID: %s)", 
				connection.AccountName, result.ExternalPostID)
			results = append(results, PostResult{
				PageName:       connection.AccountName,
				PageID:         connection.ProviderAccountID,
				Success:        true,
				ExternalPostID: result.ExternalPostID,
			})
			successCount++
			
			// Keep track of first successful external ID
			if firstExternalID == "" {
				firstExternalID = result.ExternalPostID
			}
		}
	}

	// Determine overall status
	if successCount == 0 {
		// All failed
		errorMsg := fmt.Sprintf("Failed to publish to all %d page(s)", len(connections))
		post.Status = "failed"
		post.ErrorMessage = &errorMsg
		post.RetryCount++
		db.Save(&post)

		log.Printf("❌ [POST] PublishNow - All pages failed for post %s", postUUID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":         errorMsg,
			"results":       results,
			"success_count": successCount,
			"fail_count":    failCount,
			"can_retry":     post.CanRetry(),
		})
	}

	// At least one succeeded - mark as posted
	post.Status = "posted"
	post.ExternalPostID = &firstExternalID
	post.ErrorMessage = nil
	
	if err := db.Save(&post).Error; err != nil {
		log.Printf("⚠️ [POST] PublishNow - Post succeeded but failed to update database: %v", err)
	}

	log.Printf("✅ [POST] PublishNow - Post %s published to %d/%d pages", 
		postUUID, successCount, len(connections))

	// Reload with relationships
	db.Preload("Brand").First(&post, post.ID)

	// Build response message
	message := fmt.Sprintf("Post published successfully to %d page(s)", successCount)
	if failCount > 0 {
		message = fmt.Sprintf("Post published to %d of %d page(s). %d failed.", successCount, len(connections), failCount)
	}

	return c.JSON(fiber.Map{
		"message":          message,
		"post":             post,
		"external_post_id": firstExternalID,
		"platform":         post.PlatformTarget,
		"results":          results,
		"success_count":    successCount,
		"fail_count":       failCount,
		"total_pages":      len(connections),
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

// ============================================================================
// CHAT-BASED REGENERATION API
// ============================================================================

// ChatMessageRequest represents a user message in the regeneration chat
type ChatMessageRequest struct {
	Message         string   `json:"message"`          // User's request (e.g., "Add price", "Make it longer")
	ReferenceImages []string `json:"reference_images"` // Optional: URLs of reference images to guide AI generation
}

// SendChatMessage handles chat-based content regeneration
// POST /posts/:id/chat
func (h *PostHandler) SendChatMessage(c *fiber.Ctx) error {
	startTime := time.Now()
	log.Printf("🔵 [POST_CHAT] SendChatMessage - Request received")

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

	var req ChatMessageRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.Message == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Message is required",
		})
	}

	db := database.GetDB()

	// Find post with brand
	var post models.Post
	if err := db.Preload("Brand").
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Check if already approved
	if post.ApprovalStatus == models.ApprovalStatusApproved {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot modify an approved post. Please unapprove first.",
		})
	}

	// ========================================================================
	// FETCH PERSONA CONTEXT FROM CONTENT PLAN & HOST IMAGE
	// This ensures regeneration uses the same persona-aware prompts as first generation
	// ========================================================================
	personaID := ""
	userIntro := ""
	hostName := ""
	hostImageURL := ""
	
	if post.ContentPlanID != nil {
		var contentPlan models.ContentPlan
		if err := db.First(&contentPlan, post.ContentPlanID).Error; err == nil {
			personaID = contentPlan.PersonaID
			userIntro = contentPlan.UserIntro
			log.Printf("🎭 [POST_CHAT] Persona context loaded: persona=%s", personaID)
		} else {
			log.Printf("⚠️ [POST_CHAT] Could not load content plan for persona context: %v", err)
		}
	}
	
	// Fetch host image from brand (for personal branding / content creator personas)
	if personaID == "personal_brand" || personaID == "content_creator" {
		var hostImage models.HostImage
		if err := db.Where("brand_id = ? AND is_active = true", post.BrandID).
			Order("is_default DESC").First(&hostImage).Error; err == nil {
			hostName = hostImage.Name
			hostImageURL = hostImage.ImageURL
			log.Printf("👤 [POST_CHAT] Host image loaded: %s", hostName)
		}
	}

	// Save user message to conversation history (including reference images if provided)
	userConv := models.PostConversation{
		PostID:          postUUID,
		Role:            models.RoleUser,
		Message:         req.Message,
		ReferenceImages: models.StringArray(req.ReferenceImages), // Store reference image URLs
	}
	db.Create(&userConv)

	// Analyze what user wants to change
	changeIntent := h.analyzeChangeIntent(req.Message)
	log.Printf("🔍 [POST_CHAT] Intent analysis: text=%v, image=%v", changeIntent.ChangeText, changeIntent.ChangeImage)

	// Store previous content
	previousCaption := post.Caption
	previousImageURL := post.ImageURL

	// Generate new content based on intent
	ctx := context.Background()
	newCaption := post.Caption
	newImageURL := post.ImageURL
	var aiResponse string
	processingMs := 0

	// Regenerate text if requested - NOW PERSONA-AWARE!
	if changeIntent.ChangeText && h.aiService != nil {
		regeneratedCaption, err := h.aiService.RegenerateCaption(ctx, &services.RegenerateCaptionRequest{
			Brand:           &post.Brand,
			OriginalCaption: post.Caption,
			Feedback:        req.Message,
			Theme:           post.Theme,
			Platform:        post.PlatformTarget,
			// Persona context for persona-aware regeneration
			PersonaID: personaID,
			UserIntro: userIntro,
			HostName:  hostName,
		})
		if err != nil {
			log.Printf("⚠️ [POST_CHAT] Text regeneration failed: %v", err)
			aiResponse = "ຂໍອະໄພ, ການສ້າງຂໍ້ຄວາມໃໝ່ບໍ່ສຳເລັດ. ກະລຸນາລອງໃໝ່ອີກຄັ້ງ."
		} else {
			newCaption = regeneratedCaption
			post.CaptionStatus = models.GenerationStatusSuccess
		}
	}

	// Regenerate image if requested - NOW PERSONA-AWARE!
	if changeIntent.ChangeImage && h.geminiImageService != nil {
		log.Printf("🎨 [POST_CHAT] Regenerating image with request: %s (persona: %s)", req.Message, personaID)
		
		// Fetch product info for better image generation (only relevant for product_sales/local_business)
		productName := ""
		productPrice := ""
		productImageURL := ""
		var products []models.Product
		db.Where("brand_id = ? AND status = ?", post.BrandID, "active").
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
		
		// Analyze caption and build PERSONA-AWARE image prompt
		captionAnalysis := services.AnalyzeCaption(newCaption)
		
		// Use persona-aware image prompt instead of default product_sales
		baseImagePrompt := services.BuildPersonaAwareImagePrompt(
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
		
		// Append user's specific request with persona-aware styling instruction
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
			baseImagePrompt, req.Message, styleInstruction)

		var referenceURLs []string
		if previousImageURL != "" {
			referenceURLs = append(referenceURLs, previousImageURL)
		}
		// Add host image as reference for personal branding
		if hostImageURL != "" && (personaID == "personal_brand" || personaID == "content_creator") {
			referenceURLs = append(referenceURLs, hostImageURL)
		}
		// Add product image as reference if available (for product_sales/local_business)
		if productImageURL != "" && (personaID == "product_sales" || personaID == "local_business" || personaID == "") {
			referenceURLs = append(referenceURLs, productImageURL)
		}

		result, err := h.geminiImageService.RegenerateImage(imagePrompt, req.Message, referenceURLs)
		if err != nil {
			log.Printf("⚠️ [POST_CHAT] Image regeneration failed: %v", err)
			post.ImageStatus = models.GenerationStatusFailed
			failReason := fmt.Sprintf("Image regeneration failed: %v", err)
			post.ImageFailReason = &failReason
		} else {
			newImageURL = result.ImageURL
			post.ImageStatus = models.GenerationStatusSuccess
			post.ImageSource = models.ImageSourceAIGenerated
			post.ImageFailReason = nil
		}
	}

	// Build AI response message
	if changeIntent.ChangeText && changeIntent.ChangeImage {
		aiResponse = "✅ ອັບເດດຂໍ້ຄວາມ ແລະ ຮູບພາບແລ້ວ!"
	} else if changeIntent.ChangeText {
		aiResponse = "✅ ອັບເດດຂໍ້ຄວາມແລ້ວ!"
	} else if changeIntent.ChangeImage {
		if post.ImageStatus == models.GenerationStatusFailed {
			aiResponse = "⚠️ ການສ້າງຮູບໃໝ່ບໍ່ສຳເລັດ. ກະລຸນາລອງໃໝ່ ຫຼື ອັບໂຫຼດຮູບເອງ."
		} else {
			aiResponse = "✅ ສ້າງຮູບໃໝ່ແລ້ວ!"
		}
	} else {
		aiResponse = "ກະລຸນາບອກວ່າຕ້ອງການປ່ຽນແປງຫຍັງ? ຕົວຢ່າງ: 'ເພີ່ມລາຄາ', 'ເພີ່ມ hashtag', 'ປ່ຽນຮູບ'"
	}

	processingMs = int(time.Since(startTime).Milliseconds())

	// Save AI response to conversation history
	assistantConv := models.PostConversation{
		PostID:            postUUID,
		Role:              models.RoleAssistant,
		Message:           aiResponse,
		GeneratedCaption:  &newCaption,
		GeneratedImageURL: &newImageURL,
		ConversationType:  h.getConversationType(changeIntent),
		ProcessingTimeMs:  processingMs,
	}
	db.Create(&assistantConv)

	// Save regeneration history
	if changeIntent.ChangeText || changeIntent.ChangeImage {
		regeneration := models.PostRegeneration{
			PostID:           post.ID,
			Feedback:         req.Message,
			PreviousCaption:  previousCaption,
			PreviousImageURL: previousImageURL,
			NewCaption:       newCaption,
			NewImageURL:      newImageURL,
			RegenerateText:   changeIntent.ChangeText,
			RegenerateImage:  changeIntent.ChangeImage,
		}
		db.Create(&regeneration)
	}

	// Update post
	post.Caption = newCaption
	post.ImageURL = newImageURL
	post.LastFeedback = &req.Message
	post.RegenerateCount++
	db.Save(&post)

	log.Printf("✅ [POST_CHAT] Chat processed in %dms", processingMs)

	return c.JSON(fiber.Map{
		"conversation": fiber.Map{
			"user_message": userConv,
			"ai_response":  assistantConv,
		},
		"post": post,
		"changes": fiber.Map{
			"text_changed":  changeIntent.ChangeText,
			"image_changed": changeIntent.ChangeImage,
		},
		"processing_time_ms": processingMs,
	})
}

// AsyncChatMessageRequest represents the request for async chat message
type AsyncChatMessageRequest struct {
	Message         string   `json:"message"`
	QuickAction     string   `json:"quick_action,omitempty"`     // Optional: predefined quick actions
	ReferenceImages []string `json:"reference_images,omitempty"` // Optional: URLs of reference images for AI guidance
}

// SendChatMessageAsync handles chat-based content regeneration asynchronously
// POST /posts/:id/chat/async
// Returns immediately with a job ID, progress is sent via WebSocket
func (h *PostHandler) SendChatMessageAsync(c *fiber.Ctx) error {
	log.Printf("🔵 [POST_CHAT_ASYNC] SendChatMessageAsync - Request received")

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

	var req AsyncChatMessageRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.Message == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Message is required",
		})
	}

	db := database.GetDB()

	// Find post with brand
	var post models.Post
	if err := db.Preload("Brand").
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Check if already approved
	if post.ApprovalStatus == models.ApprovalStatusApproved {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot modify an approved post. Please unapprove first.",
		})
	}

	// Check if there's already an active job for this post
	jobService := services.NewJobService(db, nil) // WebSocket service will be injected via dependency
	activeJobs, _ := jobService.GetActiveJobsForReference(c.Context(), "post", postUUID)
	if len(activeJobs) > 0 {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":    "A generation job is already in progress for this post",
			"job_id":   activeJobs[0].ID,
			"job":      activeJobs[0].ToResponse(),
		})
	}

	// Save user message to conversation history (including reference images if provided)
	userConv := models.PostConversation{
		PostID:          postUUID,
		Role:            models.RoleUser,
		Message:         req.Message,
		ReferenceImages: models.StringArray(req.ReferenceImages), // Store reference image URLs
	}
	db.Create(&userConv)

	// Analyze what user wants to change
	changeIntent := h.analyzeChangeIntent(req.Message)
	log.Printf("🔍 [POST_CHAT_ASYNC] Intent analysis: text=%v, image=%v", changeIntent.ChangeText, changeIntent.ChangeImage)

	// Create input data for the job (including reference images if provided)
	inputData, _ := json.Marshal(models.PostGenerationInput{
		PostID:          postUUID,
		BrandID:         post.BrandID,
		Feedback:        req.Message,
		QuickAction:     req.QuickAction,
		RegenerateText:  changeIntent.ChangeText,
		RegenerateImage: changeIntent.ChangeImage,
		ReferenceImages: req.ReferenceImages, // Pass reference images to job
	})

	// Create the job
	refType := "post"
	job, err := jobService.CreateJob(c.Context(), userID, models.CreateJobRequest{
		JobType:       models.JobTypePostRegeneration,
		BrandID:       &post.BrandID,
		ReferenceID:   &postUUID,
		ReferenceType: &refType,
		InputData:     inputData,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create job: " + err.Error(),
		})
	}

	log.Printf("✅ [POST_CHAT_ASYNC] Created job %s for post %s", job.ID, postUUID)

	// Return immediately with job info (202 Accepted)
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"message":         "Generation started. Progress will be sent via WebSocket.",
		"job":             job.ToResponse(),
		"user_message":    userConv,
		"changes_planned": fiber.Map{
			"text_change":  changeIntent.ChangeText,
			"image_change": changeIntent.ChangeImage,
		},
	})
}

// ChangeIntent represents what the user wants to change
type ChangeIntent struct {
	ChangeText  bool
	ChangeImage bool
}

// analyzeChangeIntent determines what the user wants to change based on their message
func (h *PostHandler) analyzeChangeIntent(message string) ChangeIntent {
	intent := ChangeIntent{
		ChangeText:  false,
		ChangeImage: false,
	}

	// Keywords for text changes
	textKeywords := []string{
		"caption", "text", "ຂໍ້ຄວາມ", "hashtag", "price", "ລາຄາ", 
		"longer", "shorter", "ຍາວ", "ສັ້ນ", "emoji", "professional",
		"add", "ເພີ່ມ", "remove", "ເອົາອອກ", "change", "ປ່ຽນ",
		"make it", "cta", "call-to-action", "promo", "ໂປຣໂມ",
	}

	// Keywords for image changes
	imageKeywords := []string{
		"image", "ຮູບ", "picture", "photo", "style", "ສະໄຕລ໌",
		"background", "ພື້ນຫຼັງ", "color", "ສີ", "generate new image",
		"new image", "ຮູບໃໝ່", "regenerate image", "change image",
		"text on image", "ຂໍ້ຄວາມໃນຮູບ", "overlay", "banner",
	}

	messageLower := message

	// Check for text keywords
	for _, keyword := range textKeywords {
		if containsIgnoreCase(messageLower, keyword) {
			intent.ChangeText = true
			break
		}
	}

	// Check for image keywords
	for _, keyword := range imageKeywords {
		if containsIgnoreCase(messageLower, keyword) {
			intent.ChangeImage = true
			break
		}
	}

	// If nothing detected, default to text change
	if !intent.ChangeText && !intent.ChangeImage {
		intent.ChangeText = true
	}

	return intent
}

// containsIgnoreCase checks if s contains substr (case-insensitive)
func containsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) && 
		(s == substr || 
		 len(s) > 0 && len(substr) > 0 && 
		 (s[0:len(substr)] == substr || containsIgnoreCase(s[1:], substr)))
}

// getConversationType returns the conversation type based on intent
func (h *PostHandler) getConversationType(intent ChangeIntent) string {
	if intent.ChangeText && intent.ChangeImage {
		return models.ConvTypeBoth
	} else if intent.ChangeImage {
		return models.ConvTypeImageOnly
	}
	return models.ConvTypeTextOnly
}

// GetChatHistory returns the conversation history for a post
// GET /posts/:id/chat
func (h *PostHandler) GetChatHistory(c *fiber.Ctx) error {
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

	// Verify user owns this post's brand
	var post models.Post
	if err := db.Preload("Brand").
		Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Get conversation history
	var conversations []models.PostConversation
	db.Where("post_id = ?", postUUID).Order("created_at ASC").Find(&conversations)

	// Get quick action suggestions
	quickActions := models.GetQuickActionSuggestions()

	return c.JSON(fiber.Map{
		"post":          post,
		"conversations": conversations,
		"quick_actions": quickActions,
	})
}

// ClearChatHistory clears the conversation history for a post
// DELETE /posts/:id/chat
func (h *PostHandler) ClearChatHistory(c *fiber.Ctx) error {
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

	// Verify user owns this post's brand
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Delete conversation history
	result := db.Where("post_id = ?", postUUID).Delete(&models.PostConversation{})
	
	return c.JSON(fiber.Map{
		"message": fmt.Sprintf("Cleared %d conversation messages", result.RowsAffected),
	})
}

// GetPostVersions returns all generated versions of a post
// GET /posts/:id/versions
func (h *PostHandler) GetPostVersions(c *fiber.Ctx) error {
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

	// Verify user owns this post's brand
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Get all versions
	var versions []models.PostVersion
	if err := db.Where("post_id = ?", postUUID).
		Order("version_number ASC").
		Find(&versions).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch versions",
		})
	}

	// If no versions exist, create one from current post content
	if len(versions) == 0 {
		currentVersion := models.PostVersion{
			PostID:        post.ID,
			VersionNumber: 1,
			Caption:       post.Caption,
			ImageURL:      post.ImageURL,
			Images:        post.Images,
			VideoURL:      post.VideoURL,
			IsSelected:    true,
		}
		if err := db.Create(&currentVersion).Error; err == nil {
			versions = append(versions, currentVersion)
		}
	}

	return c.JSON(fiber.Map{
		"versions":              versions,
		"count":                 len(versions),
		"regenerate_count":      post.RegenerateCount,
		"max_regenerations":     models.MaxRegenerations,
		"remaining_regenerations": post.RemainingRegenerations(),
		"can_regenerate":        post.CanRegenerate(),
	})
}

// SelectPostVersion selects a specific version as the active content
// POST /posts/:id/versions/:version_id/select
func (h *PostHandler) SelectPostVersion(c *fiber.Ctx) error {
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

	versionID := c.Params("version_id")
	versionUUID, err := uuid.Parse(versionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid version ID format",
		})
	}

	db := database.GetDB()

	// Verify user owns this post's brand
	var post models.Post
	if err := db.Joins("JOIN brand_profiles ON posts.brand_id = brand_profiles.id").
		Where("posts.id = ? AND brand_profiles.user_id = ?", postUUID, userID).
		First(&post).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Post not found",
		})
	}

	// Find the version
	var version models.PostVersion
	if err := db.Where("id = ? AND post_id = ?", versionUUID, postUUID).
		First(&version).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Version not found",
		})
	}

	// Start transaction
	tx := db.Begin()

	// Unselect all versions for this post
	if err := tx.Model(&models.PostVersion{}).
		Where("post_id = ?", postUUID).
		Update("is_selected", false).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update versions",
		})
	}

	// Select this version
	if err := tx.Model(&version).Update("is_selected", true).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to select version",
		})
	}

	// Update post with this version's content
	updateFields := map[string]interface{}{
		"caption":   version.Caption,
		"image_url": version.ImageURL,
	}
	if version.Images != nil {
		updateFields["images"] = version.Images
	}
	if version.VideoURL != nil {
		updateFields["video_url"] = version.VideoURL
	}

	if err := tx.Model(&post).Updates(updateFields).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update post content",
		})
	}

	tx.Commit()

	log.Printf("✅ [POST] Selected version %d for post %s", version.VersionNumber, postID)

	// Reload post with new content
	db.First(&post, postUUID)

	return c.JSON(fiber.Map{
		"success":          true,
		"message":          fmt.Sprintf("Selected version %d", version.VersionNumber),
		"selected_version": version,
		"post":             post,
	})
}
