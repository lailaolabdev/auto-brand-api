package handlers

import (
	"fmt"
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// BrandHandler handles brand-related requests
type BrandHandler struct{}

// NewBrandHandler creates a new brand handler
func NewBrandHandler() *BrandHandler {
	return &BrandHandler{}
}

// CreateBrandRequest represents the request to create a brand
type CreateBrandRequest struct {
	Name     string `json:"name" validate:"required"`
	Industry string `json:"industry"`
	Tone     string `json:"tone"`
	LogoURL  string `json:"logo_url"`
}

// UpdateBrandRequest represents the request to update a brand
type UpdateBrandRequest struct {
	Name     *string `json:"name"`
	Industry *string `json:"industry"`
	Tone     *string `json:"tone"`
	LogoURL  *string `json:"logo_url"`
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
		Preload("Assets").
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
		Preload("Assets").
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

	brandID := c.Params("id")
	if brandID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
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

	// Verify ownership
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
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

	brandID := c.Params("id")
	if brandID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	db := database.GetDB()
	var brand models.BrandProfile

	// Verify ownership
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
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
	if err := db.Preload("CurrentBrand").Preload("CurrentBrand.Assets").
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
