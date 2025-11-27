package handlers

import (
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

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Brand created successfully",
		"brand":   brand,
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

	return c.JSON(fiber.Map{
		"message": "Brand updated successfully",
		"brand":   brand,
	})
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

	return c.JSON(fiber.Map{
		"message": "Brand deleted successfully",
	})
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
