package handlers

import (
	"encoding/json"
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// ProductHandler handles product-related requests
type ProductHandler struct{}

// NewProductHandler creates a new ProductHandler
func NewProductHandler() *ProductHandler {
	return &ProductHandler{}
}

// CreateProductRequest represents the request to create a product
type CreateProductRequest struct {
	Name        *string   `json:"name"`        // OPTIONAL
	Description *string   `json:"description"` // OPTIONAL
	Price       *float64  `json:"price"`       // OPTIONAL
	Currency    string    `json:"currency"`    // OPTIONAL (default: USD)
	ImageURL    *string   `json:"image_url"`   // OPTIONAL
	Images      []string  `json:"images"`      // OPTIONAL - additional images
	Category    *string   `json:"category"`    // OPTIONAL
	SKU         *string   `json:"sku"`         // OPTIONAL
	Status      string    `json:"status"`      // OPTIONAL (default: active)
	Tags        []string  `json:"tags"`        // OPTIONAL
	Metadata    fiber.Map `json:"metadata"`    // OPTIONAL
}

// CreateProduct creates a new product for a brand
func (h *ProductHandler) CreateProduct(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] CreateProduct - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PRODUCT] CreateProduct - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	var brandUUID uuid.UUID

	// Handle "current" keyword
	if brandIDParam == "current" {
		db := database.GetDB()
		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			log.Printf("🔴 [PRODUCT] CreateProduct - User not found: %v", err)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		if user.CurrentBrandID == nil {
			log.Printf("🔴 [PRODUCT] CreateProduct - No current brand selected")
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "No current brand selected",
			})
		}
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			log.Printf("🔴 [PRODUCT] CreateProduct - Invalid brand ID: %v", err)
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	var req CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [PRODUCT] CreateProduct - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] CreateProduct - Brand not found or access denied: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Create product model
	product := models.Product{
		BrandID:     brandUUID,
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Currency:    "USD", // Default
		ImageURL:    req.ImageURL,
		Category:    req.Category,
		SKU:         req.SKU,
		Status:      "active", // Default
	}

	// Set currency if provided
	if req.Currency != "" {
		product.Currency = req.Currency
	}

	// Set status if provided
	if req.Status != "" {
		product.Status = req.Status
	}

	// Convert images array to JSON
	if len(req.Images) > 0 {
		imagesBytes, _ := json.Marshal(req.Images)
		product.Images = datatypes.JSON(imagesBytes)
	}

	// Convert tags array to JSON
	if len(req.Tags) > 0 {
		tagsBytes, _ := json.Marshal(req.Tags)
		product.Tags = datatypes.JSON(tagsBytes)
	}

	// Convert metadata to JSON
	if req.Metadata != nil {
		metadataBytes, _ := json.Marshal(req.Metadata)
		product.Metadata = datatypes.JSON(metadataBytes)
	}

	if err := db.Create(&product).Error; err != nil {
		log.Printf("🔴 [PRODUCT] CreateProduct - Failed to create product: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create product",
		})
	}

	log.Printf("✅ [PRODUCT] CreateProduct - Product %s created for brand %s", product.ID, brand.Name)
	return c.Status(fiber.StatusCreated).JSON(product)
}

// ListProducts returns all products for a brand
func (h *ProductHandler) ListProducts(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] ListProducts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PRODUCT] ListProducts - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	var brandUUID uuid.UUID

	// Handle "current" keyword
	if brandIDParam == "current" {
		db := database.GetDB()
		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			log.Printf("🔴 [PRODUCT] ListProducts - User not found: %v", err)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		if user.CurrentBrandID == nil {
			log.Printf("🔴 [PRODUCT] ListProducts - No current brand selected")
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "No current brand selected",
			})
		}
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			log.Printf("🔴 [PRODUCT] ListProducts - Invalid brand ID: %v", err)
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] ListProducts - Brand not found or access denied: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Optional filters
	query := db.Where("brand_id = ?", brandUUID)

	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	if category := c.Query("category"); category != "" {
		query = query.Where("category = ?", category)
	}

	var products []models.Product
	if err := query.Order("created_at DESC").Find(&products).Error; err != nil {
		log.Printf("🔴 [PRODUCT] ListProducts - Failed to fetch products: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch products",
		})
	}

	log.Printf("✅ [PRODUCT] ListProducts - Found %d products for brand %s", len(products), brand.Name)
	return c.JSON(fiber.Map{
		"data":  products,
		"count": len(products),
	})
}

// GetProduct returns a specific product by ID
func (h *ProductHandler) GetProduct(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] GetProduct - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PRODUCT] GetProduct - Failed to get user ID: %v", err)
		return err
	}

	productIDParam := c.Params("product_id")
	productUUID, err := uuid.Parse(productIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] GetProduct - Invalid product ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product ID format",
		})
	}

	db := database.GetDB()
	var product models.Product

	// Get product and verify ownership through brand
	if err := db.Preload("Brand").First(&product, productUUID).Error; err != nil {
		log.Printf("🔴 [PRODUCT] GetProduct - Product not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", product.BrandID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] GetProduct - Access denied: %v", err)
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	log.Printf("✅ [PRODUCT] GetProduct - Product %s retrieved", product.ID)
	return c.JSON(product)
}

// UpdateProduct updates an existing product
func (h *ProductHandler) UpdateProduct(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] UpdateProduct - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PRODUCT] UpdateProduct - Failed to get user ID: %v", err)
		return err
	}

	productIDParam := c.Params("product_id")
	productUUID, err := uuid.Parse(productIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] UpdateProduct - Invalid product ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product ID format",
		})
	}

	var req CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [PRODUCT] UpdateProduct - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	var product models.Product

	// Get product and verify ownership
	if err := db.First(&product, productUUID).Error; err != nil {
		log.Printf("🔴 [PRODUCT] UpdateProduct - Product not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", product.BrandID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] UpdateProduct - Access denied: %v", err)
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Update fields (only if provided)
	if req.Name != nil {
		product.Name = req.Name
	}
	if req.Description != nil {
		product.Description = req.Description
	}
	if req.Price != nil {
		product.Price = req.Price
	}
	if req.Currency != "" {
		product.Currency = req.Currency
	}
	if req.ImageURL != nil {
		product.ImageURL = req.ImageURL
	}
	if req.Category != nil {
		product.Category = req.Category
	}
	if req.SKU != nil {
		product.SKU = req.SKU
	}
	if req.Status != "" {
		product.Status = req.Status
	}
	if len(req.Images) > 0 {
		imagesBytes, _ := json.Marshal(req.Images)
		product.Images = datatypes.JSON(imagesBytes)
	}
	if len(req.Tags) > 0 {
		tagsBytes, _ := json.Marshal(req.Tags)
		product.Tags = datatypes.JSON(tagsBytes)
	}
	if req.Metadata != nil {
		metadataBytes, _ := json.Marshal(req.Metadata)
		product.Metadata = datatypes.JSON(metadataBytes)
	}

	if err := db.Save(&product).Error; err != nil {
		log.Printf("🔴 [PRODUCT] UpdateProduct - Failed to update product: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update product",
		})
	}

	log.Printf("✅ [PRODUCT] UpdateProduct - Product %s updated", product.ID)
	return c.JSON(product)
}

// DeleteProduct deletes a product
func (h *ProductHandler) DeleteProduct(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] DeleteProduct - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PRODUCT] DeleteProduct - Failed to get user ID: %v", err)
		return err
	}

	productIDParam := c.Params("product_id")
	productUUID, err := uuid.Parse(productIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] DeleteProduct - Invalid product ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product ID format",
		})
	}

	db := database.GetDB()
	var product models.Product

	// Get product and verify ownership
	if err := db.First(&product, productUUID).Error; err != nil {
		log.Printf("🔴 [PRODUCT] DeleteProduct - Product not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", product.BrandID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] DeleteProduct - Access denied: %v", err)
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	if err := db.Delete(&product).Error; err != nil {
		log.Printf("🔴 [PRODUCT] DeleteProduct - Failed to delete product: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete product",
		})
	}

	log.Printf("✅ [PRODUCT] DeleteProduct - Product %s deleted", productUUID)
	return c.SendStatus(fiber.StatusNoContent)
}
