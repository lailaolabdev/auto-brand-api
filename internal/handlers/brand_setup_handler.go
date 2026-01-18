package handlers

import (
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
)

// BrandSetupHandler handles brand setup status checks
type BrandSetupHandler struct{}

// NewBrandSetupHandler creates a new BrandSetupHandler
func NewBrandSetupHandler() *BrandSetupHandler {
	return &BrandSetupHandler{}
}

// BrandSetupStatus represents the setup status of a brand
type BrandSetupStatus struct {
	HasProducts    bool `json:"has_products"`
	ProductCount   int  `json:"product_count"`
	HasLogo        bool `json:"has_logo"`
	HasHostImages  bool `json:"has_host_images"` // Host/presenter images for AI content
	HostImageCount int  `json:"host_image_count"`
	HasBrandImages bool `json:"has_brand_images"` // Alias for HasHostImages
	IsComplete     bool `json:"is_complete"`      // All required items present

	// Brand profile info for auto-fill in content creation
	BrandInfo *BrandInfo `json:"brand_info,omitempty"`

	// Detailed info for products
	Products []ProductSummary `json:"products,omitempty"`
}

// BrandInfo provides brand profile data for auto-fill in content creation flow
type BrandInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Industry    string `json:"industry"`
	Tone        string `json:"tone"`
	LogoURL     string `json:"logo_url,omitempty"`
}

// ProductSummary is a lightweight product representation for selection
type ProductSummary struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	ImageURL *string  `json:"image_url"`
	Price    *float64 `json:"price"`
	Currency string   `json:"currency"`
	Category *string  `json:"category"`
}

// GetSetupStatus returns the current brand's setup status
// GET /brands/current/setup-status
func (h *BrandSetupHandler) GetSetupStatus(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND SETUP] GetSetupStatus - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [BRAND SETUP] GetSetupStatus - Failed to get user ID: %v", err)
		return err
	}

	db := database.GetDB()

	// Get user's current brand
	var user models.User
	if err := db.First(&user, userID).Error; err != nil {
		log.Printf("🔴 [BRAND SETUP] GetSetupStatus - User not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	if user.CurrentBrandID == nil {
		log.Printf("🔴 [BRAND SETUP] GetSetupStatus - No current brand selected")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "No current brand selected",
		})
	}

	brandID := *user.CurrentBrandID

	// Get brand with logo check
	var brand models.BrandProfile
	if err := db.First(&brand, brandID).Error; err != nil {
		log.Printf("🔴 [BRAND SETUP] GetSetupStatus - Brand not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get products for this brand
	var products []models.Product
	if err := db.Where("brand_id = ? AND status = ?", brandID, models.ProductStatusActive).
		Order("sort_order ASC, created_at DESC").
		Find(&products).Error; err != nil {
		log.Printf("⚠️ [BRAND SETUP] GetSetupStatus - Failed to fetch products: %v", err)
		// Continue even if products fetch fails
	}

	// Get host images count for this brand
	var hostImageCount int64
	if err := db.Model(&models.HostImage{}).Where("brand_id = ? AND is_active = true", brandID).Count(&hostImageCount).Error; err != nil {
		log.Printf("⚠️ [BRAND SETUP] GetSetupStatus - Failed to count host images: %v", err)
		// Continue even if host image count fails
	}

	// Build product summaries
	productSummaries := make([]ProductSummary, len(products))
	for i, p := range products {
		name := ""
		if p.Name != nil {
			name = *p.Name
		}
		productSummaries[i] = ProductSummary{
			ID:       p.ID.String(),
			Name:     name,
			ImageURL: p.ImageURL,
			Price:    p.Price,
			Currency: p.Currency,
			Category: p.Category,
		}
	}

	// Build status response
	hasHostImages := hostImageCount > 0
	status := BrandSetupStatus{
		HasProducts:    len(products) > 0,
		ProductCount:   len(products),
		HasLogo:        brand.LogoURL != "",
		HasHostImages:  hasHostImages,
		HostImageCount: int(hostImageCount),
		HasBrandImages: hasHostImages,     // Alias for backwards compatibility
		IsComplete:     len(products) > 0, // Consider complete if has products
		Products:       productSummaries,
		// Include brand info for auto-fill in content creation
		BrandInfo: &BrandInfo{
			ID:          brand.ID.String(),
			Name:        brand.Name,
			Description: brand.Description,
			Industry:    brand.Industry,
			Tone:        brand.Tone,
			LogoURL:     brand.LogoURL,
		},
	}

	log.Printf("✅ [BRAND SETUP] GetSetupStatus - Brand %s: %d products, logo: %v, description: %v",
		brand.ID, len(products), status.HasLogo, brand.Description != "")

	return c.JSON(status)
}

// GetProductsForSelection returns all active products for selection in content planning
// GET /brands/current/products/for-selection
func (h *BrandSetupHandler) GetProductsForSelection(c *fiber.Ctx) error {
	log.Printf("🔵 [BRAND SETUP] GetProductsForSelection - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	db := database.GetDB()

	// Get user's current brand
	var user models.User
	if err := db.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	if user.CurrentBrandID == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "No current brand selected",
		})
	}

	brandID := *user.CurrentBrandID

	// Get products for this brand (active only, with images prioritized)
	var products []models.Product
	if err := db.Where("brand_id = ? AND status = ?", brandID, models.ProductStatusActive).
		Order("CASE WHEN image_url IS NOT NULL AND image_url != '' THEN 0 ELSE 1 END, sort_order ASC, created_at DESC").
		Find(&products).Error; err != nil {
		log.Printf("🔴 [BRAND SETUP] GetProductsForSelection - Failed to fetch products: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch products",
		})
	}

	// Build product summaries
	productSummaries := make([]ProductSummary, len(products))
	for i, p := range products {
		name := ""
		if p.Name != nil {
			name = *p.Name
		}
		productSummaries[i] = ProductSummary{
			ID:       p.ID.String(),
			Name:     name,
			ImageURL: p.ImageURL,
			Price:    p.Price,
			Currency: p.Currency,
			Category: p.Category,
		}
	}

	log.Printf("✅ [BRAND SETUP] GetProductsForSelection - Found %d products", len(products))

	return c.JSON(fiber.Map{
		"products": productSummaries,
		"count":    len(productSummaries),
	})
}
