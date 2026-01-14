package handlers

import (
	"fmt"
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// BrandHandler handles brand-related requests
type BrandHandler struct {
	s3Service *services.S3Service
}

// NewBrandHandler creates a new brand handler
func NewBrandHandler(s3Service *services.S3Service) *BrandHandler {
	return &BrandHandler{
		s3Service: s3Service,
	}
}

// CreateBrandRequest represents the request to create a brand
type CreateBrandRequest struct {
	Name        string `json:"name" validate:"required"`
	Description string `json:"description"`
	Industry    string `json:"industry"`
	Tone        string `json:"tone"`
	LogoURL     string `json:"logo_url"`
}

// UpdateBrandRequest represents the request to update a brand
type UpdateBrandRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Industry    *string `json:"industry"`
	Tone        *string `json:"tone"`
	LogoURL     *string `json:"logo_url"`
}

// ListBrands returns all brands for the authenticated user
func (h *BrandHandler) ListBrands(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] ListBrands - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND] ListBrands - Failed to get user ID: %v", err)
		return err
	}

	log.Printf("🔵 [BRAND] ListBrands - User ID: %s", userID)

	db := database.GetDB()
	var brands []models.BrandProfile

	if err := db.Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&brands).Error; err != nil {
		log.Printf("🔴 [BRAND] ListBrands - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch brands",
		})
	}

	log.Printf("✅ [BRAND] ListBrands - Found %d brands for user: %s", len(brands), userID)

	return c.JSON(fiber.Map{
		"brands": brands,
		"count":  len(brands),
	})
}

// GetBrand returns a specific brand by ID
func (h *BrandHandler) GetBrand(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] GetBrand - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND] GetBrand - Failed to get user ID: %v", err)
		return err
	}

	brandID := c.Params("id")
	log.Printf("🔵 [BRAND] GetBrand - Brand ID: %s, User ID: %s", brandID, userID)

	if brandID == "" {
		log.Printf("🔴 [BRAND] GetBrand - Brand ID is missing")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	db := database.GetDB()
	var brand models.BrandProfile

	if err := db.Where("id = ? AND user_id = ?", brandID, userID).
		Preload("SocialConnections").
		First(&brand).Error; err != nil {
		log.Printf("🔴 [BRAND] GetBrand - Brand not found or access denied: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	log.Printf("✅ [BRAND] GetBrand - Brand found: %s (%s)", brand.ID, brand.Name)

	return c.JSON(brand)
}

// CreateBrand creates a new brand profile
func (h *BrandHandler) CreateBrand(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] CreateBrand - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND] CreateBrand - Failed to get user ID: %v", err)
		return err
	}

	var req CreateBrandRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [BRAND] CreateBrand - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	log.Printf("🔵 [BRAND] CreateBrand - User: %s, Brand name: %s", userID, req.Name)

	if req.Name == "" {
		log.Printf("🔴 [BRAND] CreateBrand - Brand name is empty")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand name is required",
		})
	}

	brand := models.BrandProfile{
		UserID:             userID,
		Name:               req.Name,
		Description:        req.Description,
		Industry:           req.Industry,
		Tone:               req.Tone,
		LogoURL:            req.LogoURL,
		SubscriptionStatus: "trial",
	}

	db := database.GetDB()
	if err := db.Create(&brand).Error; err != nil {
		log.Printf("🔴 [BRAND] CreateBrand - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create brand",
		})
	}

	log.Printf("✅ [BRAND] CreateBrand - Brand created successfully: %s (%s)", brand.ID, brand.Name)

	// Auto-select as current brand if user has no current brand
	var user models.User
	isCurrent := false
	if err := db.First(&user, userID).Error; err == nil {
		if user.CurrentBrandID == nil {
			// This is user's first brand, auto-select it
			if err := db.Model(&user).Update("current_brand_id", brand.ID).Error; err != nil {
				log.Printf("⚠️ [BRAND] CreateBrand - Failed to set current brand: %v", err)
			} else {
				log.Printf("✅ [BRAND] CreateBrand - Auto-selected as current brand for user")
				isCurrent = true
			}
		}
	}

	// Return resource directly (REST standard)
	return c.Status(fiber.StatusCreated).JSON(struct {
		models.BrandProfile
		IsCurrent bool `json:"is_current"`
	}{
		BrandProfile: brand,
		IsCurrent:    isCurrent,
	})
}

// UpdateBrand updates an existing brand
func (h *BrandHandler) UpdateBrand(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	if brandIDParam == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Resolve brand ID ("current" or UUID) - FIX: was missing this resolution
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	var req UpdateBrandRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	var brand models.BrandProfile

	// Verify ownership using resolved UUID
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Industry != nil {
		updates["industry"] = *req.Industry
	}
	if req.Tone != nil {
		updates["tone"] = *req.Tone
	}
	if req.LogoURL != nil {
		updates["logo_url"] = *req.LogoURL
	}

	if err := db.Model(&brand).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update brand",
		})
	}

	// Reload to get updated timestamps
	if err := db.First(&brand, brand.ID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to reload brand",
		})
	}

	// Return resource directly (REST standard)
	return c.JSON(brand)
}

// DeleteBrand deletes a brand
func (h *BrandHandler) DeleteBrand(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	if brandIDParam == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	db := database.GetDB()
	var brand models.BrandProfile

	// Verify ownership using resolved UUID
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Delete brand (cascade will handle related records)
	if err := db.Delete(&brand).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete brand",
		})
	}

	// Return 204 No Content (REST standard for successful deletion)
	return c.SendStatus(fiber.StatusNoContent)
}

// GetCurrentBrand returns the user's currently selected brand
func (h *BrandHandler) GetCurrentBrand(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] GetCurrentBrand - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND] GetCurrentBrand - Failed to get user ID: %v", err)
		return err
	}

	db := database.GetDB()
	var user models.User

	// Get user with current brand preloaded
	if err := db.Preload("CurrentBrand").
		Preload("CurrentBrand.SocialConnections").First(&user, userID).Error; err != nil {
		log.Printf("🔴 [BRAND] GetCurrentBrand - User not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	if user.CurrentBrandID == nil {
		log.Printf("⚠️ [BRAND] GetCurrentBrand - User has no current brand")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "No current brand selected. Please create a brand first.",
		})
	}

	log.Printf("✅ [BRAND] GetCurrentBrand - Current brand: %s (%s)", user.CurrentBrand.ID, user.CurrentBrand.Name)

	return c.JSON(user.CurrentBrand)
}

// SelectBrand sets a brand as the user's current brand
func (h *BrandHandler) SelectBrand(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] SelectBrand - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND] SelectBrand - Failed to get user ID: %v", err)
		return err
	}

	brandID := c.Params("id")
	log.Printf("🔵 [BRAND] SelectBrand - Brand ID: %s, User ID: %s", brandID, userID)

	if brandID == "" {
		log.Printf("🔴 [BRAND] SelectBrand - Brand ID is missing")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Parse brand UUID
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		log.Printf("🔴 [BRAND] SelectBrand - Invalid brand ID format: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID format",
		})
	}

	db := database.GetDB()

	// Verify brand exists and belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [BRAND] SelectBrand - Brand not found or access denied")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Update user's current brand
	if err := db.Model(&models.User{}).Where("id = ?", userID).
		Update("current_brand_id", brandUUID).Error; err != nil {
		log.Printf("🔴 [BRAND] SelectBrand - Failed to update current brand: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to select brand",
		})
	}

	log.Printf("✅ [BRAND] SelectBrand - Brand selected: %s (%s)", brand.ID, brand.Name)

	// Return brand directly (REST standard)
	return c.JSON(brand)
}

// ResolveBrandID resolves "current" keyword to actual brand UUID
// Returns the brand UUID and a boolean indicating if it was resolved
func ResolveBrandID(c *fiber.Ctx, brandIDParam string) (uuid.UUID, error) {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return uuid.Nil, err
	}

	// If brandID is "current", resolve to user's current brand
	if brandIDParam == "current" {
		db := database.GetDB()
		var user models.User

		if err := db.First(&user, userID).Error; err != nil {
			log.Printf("🔴 [BRAND] ResolveBrandID - User not found: %v", err)
			return uuid.Nil, fmt.Errorf("user not found")
		}

		if user.CurrentBrandID == nil {
			log.Printf("🔴 [BRAND] ResolveBrandID - No current brand set")
			return uuid.Nil, fmt.Errorf("no current brand selected")
		}

		log.Printf("🔵 [BRAND] ResolveBrandID - Resolved 'current' to: %s", *user.CurrentBrandID)
		return *user.CurrentBrandID, nil
	}

	// Otherwise, parse as UUID
	brandUUID, err := uuid.Parse(brandIDParam)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid brand ID format")
	}

	return brandUUID, nil
}

// ValidateBrandOwnership is a helper to verify brand ownership
func ValidateBrandOwnership(brandID, userID uuid.UUID) (*models.BrandProfile, error) {
	db := database.GetDB()
	var brand models.BrandProfile

	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return nil, err
	}

	return &brand, nil
}

// UploadLogo uploads a logo for a brand
// This is a simple endpoint that replaces the old Assets API for logo uploads
func (h *BrandHandler) UploadLogo(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] UploadLogo - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND] UploadLogo - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	log.Printf("🔵 [BRAND] UploadLogo - Brand ID: '%s', User ID: %s", brandIDParam, userID)

	if brandIDParam == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [BRAND] UploadLogo - Failed to resolve brand ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	brand, err := ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Check if S3 service is available
	if h.s3Service == nil {
		log.Printf("🔴 [BRAND] UploadLogo - S3 service not configured")
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "File upload service not available",
		})
	}

	// Get file from multipart form
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No file uploaded. Use 'file' field in multipart form.",
		})
	}

	// Validate file size (max 5MB for logos)
	maxSize := int64(5 * 1024 * 1024)
	if file.Size > maxSize {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "File size exceeds 5MB limit",
		})
	}

	// Upload to S3
	folder := fmt.Sprintf("brands/%s/logo", brandUUID)
	s3Key, url, err := h.s3Service.UploadFile(file, folder)
	if err != nil {
		log.Printf("🔴 [BRAND] UploadLogo - S3 upload failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to upload file: %v", err),
		})
	}

	// Update brand's logo_url in database
	db := database.GetDB()
	oldLogoURL := brand.LogoURL

	if err := db.Model(brand).Update("logo_url", url).Error; err != nil {
		// Try to delete from S3 if database update fails
		_ = h.s3Service.DeleteFile(s3Key)
		log.Printf("🔴 [BRAND] UploadLogo - Failed to update brand: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save logo URL",
		})
	}

	// Delete old logo from S3 if exists (best effort, don't fail if it doesn't work)
	if oldLogoURL != "" {
		// Extract S3 key from old URL and delete
		log.Printf("🔵 [BRAND] UploadLogo - Old logo will be cleaned up: %s", oldLogoURL)
	}

	log.Printf("✅ [BRAND] UploadLogo - Logo uploaded: %s for brand %s", url, brand.ID)

	// Return updated brand
	if err := db.First(brand, brand.ID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to reload brand",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message":  "Logo uploaded successfully",
		"logo_url": url,
		"brand":    brand,
	})
}

// DeleteLogo removes the logo from a brand
func (h *BrandHandler) DeleteLogo(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND] DeleteLogo - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	if brandIDParam == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	brand, err := ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	if brand.LogoURL == "" {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand has no logo to delete",
		})
	}

	// Clear logo_url in database
	db := database.GetDB()
	if err := db.Model(brand).Update("logo_url", "").Error; err != nil {
		log.Printf("🔴 [BRAND] DeleteLogo - Failed to update brand: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete logo",
		})
	}

	log.Printf("✅ [BRAND] DeleteLogo - Logo deleted for brand %s", brand.ID)

	// Return 204 No Content (REST standard for successful deletion)
	return c.SendStatus(fiber.StatusNoContent)
}
