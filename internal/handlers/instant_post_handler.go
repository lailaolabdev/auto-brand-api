package handlers

import (
	"log"
	"strings"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// InstantPostHandler handles instant post related requests
type InstantPostHandler struct {
	service *services.InstantPostService
}

// NewInstantPostHandler creates a new instant post handler
func NewInstantPostHandler(service *services.InstantPostService) *InstantPostHandler {
	return &InstantPostHandler{
		service: service,
	}
}

// GenerateRequest represents a request to generate instant post content
type GenerateRequest struct {
	Platform string `json:"platform"` // facebook, instagram, tiktok
	Prompt   string `json:"prompt"`   // User's description of what they want to post
}

// parseGenerateRequest parses the request which can be JSON or multipart form
func parseGenerateRequest(c *fiber.Ctx) (*GenerateRequest, error) {
	contentType := c.Get("Content-Type")
	
	// Check if it's multipart form data
	if strings.Contains(contentType, "multipart/form-data") {
		return &GenerateRequest{
			Platform: c.FormValue("platform"),
			Prompt:   c.FormValue("prompt"),
		}, nil
	}
	
	// Otherwise parse as JSON
	var req GenerateRequest
	if err := c.BodyParser(&req); err != nil {
		return nil, err
	}
	return &req, nil
}

// Generate generates AI content for an instant post
// POST /api/v1/instant-post/generate
func (h *InstantPostHandler) Generate(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] Generate - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [INSTANT POST] Generate - Failed to get user ID: %v", err)
		return err
	}

	// Get brand ID from param or use current brand
	brandIDParam := c.Params("id")
	var brandUUID uuid.UUID

	if brandIDParam == "current" || brandIDParam == "" {
		db := database.GetDB()
		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		if user.CurrentBrandID == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "No current brand selected",
			})
		}
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	req, err := parseGenerateRequest(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate required fields
	if req.Prompt == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Prompt is required",
		})
	}

	if req.Platform == "" {
		req.Platform = "facebook" // Default to Facebook
	}

	// Handle optional image uploads (supports both single 'image' and multiple 'images')
	var uploadedImageURLs []string
	
	// First, check for multiple images with key 'images'
	form, err := c.MultipartForm()
	if err == nil && form != nil && form.File != nil {
		if files, ok := form.File["images"]; ok && len(files) > 0 {
			log.Printf("📷 [INSTANT POST] Multiple images uploaded: %d files", len(files))
			for i, imageFile := range files {
				if i >= 3 { // Max 3 images
					break
				}
				imageURL, err := h.service.UploadInstantPostImage(imageFile, brandUUID)
				if err != nil {
					log.Printf("⚠️ [INSTANT POST] Failed to upload image %d to S3: %v", i+1, err)
				} else {
					uploadedImageURLs = append(uploadedImageURLs, imageURL)
					log.Printf("✅ [INSTANT POST] Image %d uploaded to: %s", i+1, imageURL)
				}
			}
		}
	}
	
	// Fallback: check for single image with key 'image' (backward compatibility)
	if len(uploadedImageURLs) == 0 {
		imageFile, err := c.FormFile("image")
		if err == nil && imageFile != nil {
			log.Printf("📷 [INSTANT POST] Single image uploaded: %s (%d bytes)", imageFile.Filename, imageFile.Size)
			imageURL, err := h.service.UploadInstantPostImage(imageFile, brandUUID)
			if err != nil {
				log.Printf("⚠️ [INSTANT POST] Failed to upload image to S3: %v (continuing without image)", err)
			} else {
				uploadedImageURLs = append(uploadedImageURLs, imageURL)
				log.Printf("✅ [INSTANT POST] Image uploaded to: %s", imageURL)
			}
		}
	}

	// Check if brand has connected social account for this platform
	connection, err := h.service.HasConnectedSocialAccount(brandUUID, req.Platform)
	if err != nil || connection == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":            "No connected social account",
			"requires_connect": true,
			"platform":         req.Platform,
			"message":          "Please connect your Facebook Page first to use instant posting",
		})
	}

	// Generate content
	response, err := h.service.GenerateContent(c.Context(), &services.GenerateContentRequest{
		BrandID:        brandUUID,
		UserID:         userID,
		Platform:       req.Platform,
		Prompt:         req.Prompt,
		UploadedImages: uploadedImageURLs, // User-uploaded images take priority
	})
	if err != nil {
		log.Printf("🔴 [INSTANT POST] Generate - Failed: %v", err)
		
		// Check for quota/rate limit errors from AI service
		errStr := err.Error()
		if strings.Contains(errStr, "429") || 
		   strings.Contains(errStr, "quota") || 
		   strings.Contains(errStr, "rate limit") ||
		   strings.Contains(errStr, "exceeded") {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error":      "AI service quota exceeded. Please try again later.",
				"error_type": "quota_exceeded",
				"retry_in":   60,
				"message":    "The AI service has reached its usage limit. Please wait a moment and try again.",
			})
		}
		
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to generate content: " + errStr,
		})
	}

	log.Printf("✅ [INSTANT POST] Generate - Content generated for session %s", response.SessionID)
	return c.Status(fiber.StatusCreated).JSON(response)
}

// RegenerateText regenerates only the text content
// POST /api/v1/instant-post/:session_id/regenerate-text
func (h *InstantPostHandler) RegenerateText(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] RegenerateText - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	sessionIDParam := c.Params("session_id")
	sessionUUID, err := uuid.Parse(sessionIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID format",
		})
	}

	// Verify session ownership
	session, err := h.service.GetSession(sessionUUID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Session not found",
		})
	}

	if session.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Regenerate text
	response, err := h.service.RegenerateText(c.Context(), sessionUUID)
	if err != nil {
		log.Printf("🔴 [INSTANT POST] RegenerateText - Failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Printf("✅ [INSTANT POST] RegenerateText - Text regenerated for session %s", sessionUUID)
	return c.JSON(response)
}

// RegenerateImage regenerates only the image
// POST /api/v1/instant-post/:session_id/regenerate-image
func (h *InstantPostHandler) RegenerateImage(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] RegenerateImage - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	sessionIDParam := c.Params("session_id")
	sessionUUID, err := uuid.Parse(sessionIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID format",
		})
	}

	// Verify session ownership
	session, err := h.service.GetSession(sessionUUID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Session not found",
		})
	}

	if session.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Regenerate image
	response, err := h.service.RegenerateImage(c.Context(), sessionUUID)
	if err != nil {
		log.Printf("🔴 [INSTANT POST] RegenerateImage - Failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Printf("✅ [INSTANT POST] RegenerateImage - Image regenerated for session %s", sessionUUID)
	return c.JSON(response)
}

// PublishRequest represents a request to publish an instant post
type PublishRequestBody struct {
	FinalText          string `json:"final_text"`           // Optional - use generated text if empty
	SocialConnectionID string `json:"social_connection_id"` // Required - which page to post to
}

// Publish publishes the instant post to social media
// POST /api/v1/instant-post/:session_id/publish
func (h *InstantPostHandler) Publish(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] Publish - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	sessionIDParam := c.Params("session_id")
	sessionUUID, err := uuid.Parse(sessionIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID format",
		})
	}

	// Verify session ownership
	session, err := h.service.GetSession(sessionUUID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Session not found",
		})
	}

	if session.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	var req PublishRequestBody
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Parse social connection ID
	if req.SocialConnectionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "social_connection_id is required",
		})
	}

	connectionUUID, err := uuid.Parse(req.SocialConnectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid social_connection_id format",
		})
	}

	// Verify social connection belongs to the same brand
	db := database.GetDB()
	var connection models.SocialConnection
	if err := db.Where("id = ? AND brand_id = ?", connectionUUID, session.BrandID).First(&connection).Error; err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Social connection not found or doesn't belong to this brand",
		})
	}

	// Publish
	response, err := h.service.Publish(c.Context(), &services.PublishRequest{
		SessionID:          sessionUUID,
		FinalText:          req.FinalText,
		SocialConnectionID: connectionUUID,
	})
	if err != nil {
		log.Printf("🔴 [INSTANT POST] Publish - Failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	if !response.Success {
		log.Printf("🔴 [INSTANT POST] Publish - Failed: %s", response.ErrorMessage)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   response.ErrorMessage,
			"success": false,
		})
	}

	log.Printf("✅ [INSTANT POST] Publish - Session %s published successfully", sessionUUID)
	return c.JSON(response)
}

// GetSession retrieves a session by ID
// GET /api/v1/instant-post/:session_id
func (h *InstantPostHandler) GetSession(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] GetSession - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	sessionIDParam := c.Params("session_id")
	sessionUUID, err := uuid.Parse(sessionIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID format",
		})
	}

	session, err := h.service.GetSession(sessionUUID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Session not found",
		})
	}

	if session.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	return c.JSON(session)
}

// UpdateText updates the text in a session
// PATCH /api/v1/instant-post/:session_id/text
func (h *InstantPostHandler) UpdateText(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] UpdateText - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	sessionIDParam := c.Params("session_id")
	sessionUUID, err := uuid.Parse(sessionIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID format",
		})
	}

	// Verify session ownership
	session, err := h.service.GetSession(sessionUUID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Session not found",
		})
	}

	if session.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	var req struct {
		Text string `json:"text"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if err := h.service.UpdateSessionText(sessionUUID, req.Text); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	return c.JSON(fiber.Map{
		"message": "Text updated successfully",
	})
}

// GetHistory retrieves instant post history for a brand
// GET /api/v1/brands/:id/instant-posts
func (h *InstantPostHandler) GetHistory(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] GetHistory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	var brandUUID uuid.UUID

	if brandIDParam == "current" {
		db := database.GetDB()
		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		if user.CurrentBrandID == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "No current brand selected",
			})
		}
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Get limit from query param
	limit := c.QueryInt("limit", 20)

	sessions, err := h.service.GetSessionHistory(brandUUID, limit)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	return c.JSON(fiber.Map{
		"data":  sessions,
		"count": len(sessions),
	})
}

// CheckSocialConnection checks if a social connection exists for instant posting
// GET /api/v1/brands/:id/instant-post/check-connection
func (h *InstantPostHandler) CheckSocialConnection(c *fiber.Ctx) error {
	log.Printf("🔵 [INSTANT POST] CheckSocialConnection - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	platform := c.Query("platform", "facebook")
	
	var brandUUID uuid.UUID

	if brandIDParam == "current" {
		db := database.GetDB()
		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		if user.CurrentBrandID == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "No current brand selected",
			})
		}
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Check for connected social account
	connection, err := h.service.HasConnectedSocialAccount(brandUUID, platform)
	
	if err != nil || connection == nil {
		return c.JSON(fiber.Map{
			"connected":        false,
			"platform":         platform,
			"requires_connect": true,
			"message":          "Please connect your " + platform + " page to use instant posting",
		})
	}

	return c.JSON(fiber.Map{
		"connected":     true,
		"platform":      platform,
		"connection_id": connection.ID,
		"page_name":     connection.AccountName,
	})
}

