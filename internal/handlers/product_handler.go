package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"mime/multipart"
	"strconv"
	"sync"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Constants for product images
const (
	MaxProductImages = 5 // Maximum 5 images per product (1 main + 4 additional)
)

// ProductHandler handles product-related requests
type ProductHandler struct {
	s3Service *services.S3Service
}

// NewProductHandler creates a new ProductHandler
func NewProductHandler(s3Service *services.S3Service) *ProductHandler {
	return &ProductHandler{
		s3Service: s3Service,
	}
}

// CreateProductRequest represents the request to create a product
type CreateProductRequest struct {
	Name        *string   `json:"name"`         // OPTIONAL
	Description *string   `json:"description"`  // OPTIONAL
	Price       *float64  `json:"price"`        // OPTIONAL
	Currency    string    `json:"currency"`     // OPTIONAL (default: LAK)
	ImageURL    *string   `json:"image_url"`    // OPTIONAL
	Images      []string  `json:"images"`       // OPTIONAL - additional images
	Category    *string   `json:"category"`     // OPTIONAL - legacy string-based category
	CategoryID  *string   `json:"category_id"`  // OPTIONAL - new multi-level category (UUID)
	SKU         *string   `json:"sku"`          // OPTIONAL - product code like "AA01"
	ProductCode *string   `json:"product_code"` // OPTIONAL - alias for SKU
	Barcode     *string   `json:"barcode"`      // OPTIONAL - EAN/UPC barcode
	Status      string    `json:"status"`       // OPTIONAL (default: active)
	Tags        []string  `json:"tags"`         // OPTIONAL
	Metadata    fiber.Map `json:"metadata"`     // OPTIONAL

	// Inventory management
	StockQuantity  *int  `json:"stock_quantity"`  // OPTIONAL - current stock (0 = unlimited)
	TrackInventory *bool `json:"track_inventory"` // OPTIONAL - whether to track stock
	LowStockAlert  *int  `json:"low_stock_alert"` // OPTIONAL - alert threshold
	AllowBackorder *bool `json:"allow_backorder"` // OPTIONAL - allow orders when out of stock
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
	
	// Use ResolveBrandID for consistent "current" support
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] CreateProduct - Invalid brand ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	var req CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [PRODUCT] CreateProduct - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Validate max images limit (including main image)
	totalImages := 0
	if req.ImageURL != nil && *req.ImageURL != "" {
		totalImages++
	}
	totalImages += len(req.Images)
	if totalImages > MaxProductImages {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":       fmt.Sprintf("Maximum %d images allowed per product", MaxProductImages),
			"max_allowed": MaxProductImages,
			"provided":    totalImages,
			"guidance":    GetProductImageGuidance(),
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

	// Parse category_id if provided
	var categoryUUID *uuid.UUID
	if req.CategoryID != nil && *req.CategoryID != "" {
		parsed, err := uuid.Parse(*req.CategoryID)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid category_id format",
			})
		}

		// Verify category exists and belongs to same brand
		var category models.Category
		if err := db.Where("id = ? AND brand_id = ?", parsed, brandUUID).First(&category).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Category not found",
			})
		}

		categoryUUID = &parsed
	}

	// Create product model
	product := models.Product{
		BrandID:     brandUUID,
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Currency:    "LAK", // Default for Laos
		ImageURL:    req.ImageURL,
		Category:    req.Category,    // Legacy string-based
		CategoryID:  categoryUUID,    // New multi-level category
		SKU:         req.SKU,
		ProductCode: req.ProductCode,
		Barcode:     req.Barcode,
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

	// Inventory settings
	if req.StockQuantity != nil {
		product.StockQuantity = *req.StockQuantity
	}
	if req.TrackInventory != nil {
		product.TrackInventory = *req.TrackInventory
	}
	if req.LowStockAlert != nil {
		product.LowStockAlert = *req.LowStockAlert
	}
	if req.AllowBackorder != nil {
		product.AllowBackorder = *req.AllowBackorder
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
	
	// Use ResolveBrandID for consistent "current" support
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] ListProducts - Invalid brand ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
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

	// Legacy string-based category filter
	if category := c.Query("category"); category != "" {
		query = query.Where("category = ?", category)
	}

	// New category_id filter
	if categoryID := c.Query("category_id"); categoryID != "" {
		if categoryID == "null" || categoryID == "none" {
			query = query.Where("category_id IS NULL")
		} else {
			catUUID, err := uuid.Parse(categoryID)
			if err == nil {
				query = query.Where("category_id = ?", catUUID)
			}
		}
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
	// Update category_id
	if req.CategoryID != nil {
		if *req.CategoryID == "" {
			// Remove category
			product.CategoryID = nil
		} else {
			catUUID, err := uuid.Parse(*req.CategoryID)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"error": "Invalid category_id format",
				})
			}

			// Verify category exists and belongs to same brand
			var category models.Category
			if err := db.Where("id = ? AND brand_id = ?", catUUID, product.BrandID).First(&category).Error; err != nil {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"error": "Category not found",
				})
			}

			product.CategoryID = &catUUID
		}
	}
	if req.SKU != nil {
		product.SKU = req.SKU
	}
	if req.Status != "" {
		product.Status = req.Status
	}
	// Validate and update images
	if len(req.Images) > 0 {
		// Count total images (main + additional)
		totalImages := len(req.Images)
		if req.ImageURL != nil && *req.ImageURL != "" {
			totalImages++
		} else if product.ImageURL != nil && *product.ImageURL != "" {
			totalImages++ // Keep existing main image
		}
		
		if totalImages > MaxProductImages {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":       fmt.Sprintf("Maximum %d images allowed per product", MaxProductImages),
				"max_allowed": MaxProductImages,
				"provided":    totalImages,
			})
		}
		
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

// GetProductByCode finds a product by its SKU or product_code
// GET /brands/:id/products/by-code/:code
func (h *ProductHandler) GetProductByCode(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] GetProductByCode - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PRODUCT] GetProductByCode - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	code := c.Params("code")

	if code == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Product code is required",
		})
	}

	// Use ResolveBrandID for consistent "current" support
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] GetProductByCode - Invalid brand ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] GetProductByCode - Brand not found or access denied: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Find product by code (case insensitive)
	product, err := models.FindProductByCode(db, brandUUID, code)
	if err != nil {
		log.Printf("🔴 [PRODUCT] GetProductByCode - Product not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found with code: " + code,
		})
	}

	log.Printf("✅ [PRODUCT] GetProductByCode - Found product %s for code %s", product.ID, code)
	return c.JSON(product)
}

// SearchProducts searches products by name, SKU, or product_code
// GET /brands/:id/products/search?q=search_term
func (h *ProductHandler) SearchProducts(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] SearchProducts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	searchQuery := c.Query("q")

	if searchQuery == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Search query 'q' is required",
		})
	}

	// Use ResolveBrandID for consistent "current" support
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Search products by name, SKU, or product_code
	var products []models.Product
	searchPattern := "%" + searchQuery + "%"

	err = db.Where("brand_id = ? AND status = ?", brandUUID, models.ProductStatusActive).
		Where("UPPER(name) LIKE UPPER(?) OR UPPER(sku) LIKE UPPER(?) OR UPPER(product_code) LIKE UPPER(?)",
			searchPattern, searchPattern, searchPattern).
		Order("sort_order ASC, created_at DESC").
		Limit(20).
		Find(&products).Error

	if err != nil {
		log.Printf("🔴 [PRODUCT] SearchProducts - Failed to search: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to search products",
		})
	}

	log.Printf("✅ [PRODUCT] SearchProducts - Found %d products for query '%s'", len(products), searchQuery)
	return c.JSON(fiber.Map{
		"data":  products,
		"count": len(products),
		"query": searchQuery,
	})
}

// UpdateStock updates the stock quantity of a product
// PATCH /products/:product_id/stock
func (h *ProductHandler) UpdateStock(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] UpdateStock - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	productIDParam := c.Params("product_id")
	productUUID, err := uuid.Parse(productIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product ID format",
		})
	}

	type UpdateStockRequest struct {
		Quantity  int    `json:"quantity"`  // Absolute quantity or delta
		Operation string `json:"operation"` // "set", "add", "subtract"
	}

	var req UpdateStockRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	var product models.Product

	// Get product and verify ownership
	if err := db.First(&product, productUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", product.BrandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Update stock based on operation
	switch req.Operation {
	case "set":
		product.StockQuantity = req.Quantity
	case "add":
		product.StockQuantity += req.Quantity
	case "subtract":
		if product.StockQuantity < req.Quantity {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Insufficient stock",
			})
		}
		product.StockQuantity -= req.Quantity
	default:
		// Default to "set"
		product.StockQuantity = req.Quantity
	}

	// Ensure non-negative
	if product.StockQuantity < 0 {
		product.StockQuantity = 0
	}

	// Update status based on stock
	if product.StockQuantity == 0 && product.TrackInventory && !product.AllowBackorder {
		product.Status = models.ProductStatusOutOfStock
	} else if product.Status == models.ProductStatusOutOfStock && product.StockQuantity > 0 {
		product.Status = models.ProductStatusActive
	}

	if err := db.Save(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update stock",
		})
	}

	log.Printf("✅ [PRODUCT] UpdateStock - Product %s stock updated to %d", product.ID, product.StockQuantity)
	return c.JSON(product)
}

// GetProductImageGuidance returns the image guidance for API response
// GET /products/image-guidance
func (h *ProductHandler) GetProductImageGuidance(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"guidance": GetProductImageGuidance(),
	})
}

// GetProductImageGuidance returns guidance for optimal product images
// Note: All image types are recommendations only, not required
func GetProductImageGuidance() map[string]interface{} {
	return map[string]interface{}{
		"max_images": MaxProductImages,
		"note":       "All image types are recommendations only - upload what you have available",
		"note_lao":   "ທຸກປະເພດຮູບເປັນພຽງຄຳແນະນຳເທົ່ານັ້ນ - ອັບໂຫຼດຮູບທີ່ທ່ານມີ",
		"recommended_shots": []map[string]interface{}{
			{
				"type":        "front",
				"name":        "ຮູບໜ້າ",
				"name_en":     "Front View",
				"description": "ຮູບດ້ານໜ້າຂອງສິນຄ້າ ເປັນຮູບຫຼັກ",
				"description_en": "Main front view of the product",
				"tips": []string{
					"ພື້ນຫຼັງສີຂາວ ຫຼື ສີອ່ອນ",
					"ແສງສະຫວ່າງເທົ່າທຽມ ບໍ່ມີເງົາ",
					"ສິນຄ້າຢູ່ກາງຮູບ",
				},
				"tips_en": []string{
					"White or light background",
					"Even lighting without shadows",
					"Product centered in frame",
				},
				"recommended": true,
				"priority":    1,
			},
			{
				"type":        "side",
				"name":        "ຮູບດ້ານຂ້າງ",
				"name_en":     "Side View",
				"description": "ສະແດງຄວາມໜາ ຫຼື ຮູບຊົງຂອງສິນຄ້າ",
				"description_en": "Shows thickness or shape of the product",
				"tips": []string{
					"ຖ່າຍມຸມ 45 ຫຼື 90 ອົງສາ",
					"ສະແດງລາຍລະອຽດດ້ານຂ້າງ",
				},
				"tips_en": []string{
					"45 or 90 degree angle",
					"Show side details clearly",
				},
				"recommended": true,
				"priority":    2,
			},
			{
				"type":        "detail",
				"name":        "ຮູບລາຍລະອຽດ",
				"name_en":     "Detail/Close-up",
				"description": "ຮູບໃກ້ສະແດງເນື້ອຜ້າ, ປ້າຍ, ຫຼື ລາຍລະອຽດສຳຄັນ",
				"description_en": "Close-up showing texture, label, or key details",
				"tips": []string{
					"ໂຟກັສທີ່ຈຸດສຳຄັນ (ປ້າຍ, ເນື້ອຜ້າ, ລວດລາຍ)",
					"ໃຊ້ໂໝດ Macro ຖ້າມີ",
				},
				"tips_en": []string{
					"Focus on key point (label, texture, pattern)",
					"Use Macro mode if available",
				},
				"recommended": false,
				"priority":    3,
			},
			{
				"type":        "back",
				"name":        "ຮູບດ້ານຫຼັງ",
				"name_en":     "Back View",
				"description": "ສະແດງລາຍລະອຽດດ້ານຫຼັງ, ສ່ວນປະກອບ, ຄຳແນະນຳ",
				"description_en": "Shows back details, ingredients, instructions",
				"tips": []string{
					"ສະແດງສ່ວນປະກອບ ຫຼື ຄຳແນະນຳການໃຊ້",
					"ເໝາະສຳລັບສິນຄ້າທີ່ມີຂໍ້ມູນດ້ານຫຼັງ",
				},
				"tips_en": []string{
					"Show ingredients or usage instructions",
					"Good for products with back label info",
				},
				"recommended": false,
				"priority":    4,
			},
			{
				"type":        "lifestyle",
				"name":        "ຮູບການໃຊ້ງານ",
				"name_en":     "Lifestyle/In-Use",
				"description": "ສະແດງສິນຄ້າຕອນໃຊ້ງານຈິງ",
				"description_en": "Shows product being used in real context",
				"tips": []string{
					"ສິນຄ້າຖືກໃຊ້ໂດຍຄົນຈິງ",
					"ສະພາບແວດລ້ອມທີ່ເໝາະສົມ",
					"ສ້າງຄວາມຮູ້ສຶກຢາກຊື້",
				},
				"tips_en": []string{
					"Product being used by real person",
					"Appropriate environment",
					"Creates desire to buy",
				},
				"recommended": false,
				"priority":    5,
			},
		},
		"general_tips": map[string]interface{}{
			"lao": []string{
				"📸 ໃຊ້ຮູບຄຸນນະພາບສູງ (ຢ່າງໜ້ອຍ 1080x1080 px)",
				"💡 ແສງສະຫວ່າງດີ - ແນະນຳແສງທຳມະຊາດ",
				"🎨 ພື້ນຫຼັງສະອາດ - ສີຂາວ ຫຼື ສີອ່ອນ",
				"📐 ສິນຄ້າຢູ່ກາງຮູບ ແລະ ເຕັມເຟຣມ",
				"🔍 ຮູບຊັດ ບໍ່ເບື ບໍ່ມີ noise",
				"🎯 ແນະນຳ 3-5 ຮູບ ເພື່ອຜົນລັບ AI ທີ່ດີທີ່ສຸດ",
			},
			"english": []string{
				"📸 Use high quality images (at least 1080x1080 px)",
				"💡 Good lighting - natural light recommended",
				"🎨 Clean background - white or light colors",
				"📐 Product centered and fills the frame",
				"🔍 Sharp focus, no blur or noise",
				"🎯 Recommend 3-5 images for best AI results",
			},
		},
		"by_category": map[string]interface{}{
			"beauty": map[string]interface{}{
				"name": "ເຄື່ອງສຳອາງ / Beauty",
				"recommended_shots": []string{"front", "detail", "lifestyle"},
				"tips": []string{
					"ສະແດງສີສັນຂອງຜະລິດຕະພັນ",
					"ຮູບປະກອບເວລາໃຊ້ (swatch)",
					"ບັນຈຸພັນຊັດເຈນ",
				},
			},
			"skincare": map[string]interface{}{
				"name": "ສະກິນແຄ / Skincare",
				"recommended_shots": []string{"front", "back", "detail"},
				"tips": []string{
					"ສະແດງສ່ວນປະກອບດ້ານຫຼັງ",
					"ຮູບເນື້ອສຳຜັດຂອງຜະລິດຕະພັນ",
					"ຂະໜາດບັນຈຸພັນຊັດເຈນ",
				},
			},
			"fashion": map[string]interface{}{
				"name": "ແຟຊັ່ນ / Fashion",
				"recommended_shots": []string{"front", "back", "detail", "lifestyle"},
				"tips": []string{
					"ສະແດງເສື້ອຜ້າເຕັມຕົວ",
					"ລາຍລະອຽດເນື້ອຜ້າ",
					"ນາງແບບໃສ່ສິນຄ້າ",
				},
			},
			"electronics": map[string]interface{}{
				"name": "ອີເລັກໂຕຣນິກ / Electronics",
				"recommended_shots": []string{"front", "side", "back", "detail"},
				"tips": []string{
					"ສະແດງພອດ ແລະ ປຸ່ມກົດ",
					"ຂະໜາດເມື່ອທຽບກັບມື",
					"ຫນ້າຈໍເປີດໃຊ້ງານ (ຖ້າມີ)",
				},
			},
			"food": map[string]interface{}{
				"name": "ອາຫານ / Food",
				"recommended_shots": []string{"front", "detail", "lifestyle"},
				"tips": []string{
					"ສະແດງອາຫານໜ້າກິນ",
					"ສີສັນສົດໃສ",
					"ບັນຍາກາດຮ້ານ ຫຼື ໂຕະອາຫານ",
				},
			},
		},
		"why_multiple_images": map[string]interface{}{
			"lao":     "ຮູບຫຼາຍມຸມຊ່ວຍໃຫ້ AI ເຂົ້າໃຈສິນຄ້າດີຂຶ້ນ ແລະ ສ້າງຮູບໂຄສະນາທີ່ສົມຈິງກວ່າ ລູກຄ້າຈະເຊື່ອໃຈຫຼາຍຂຶ້ນ",
			"english": "Multiple angles help AI understand the product better and create more realistic promotional images that customers will trust more",
		},
		"cost_note": map[string]interface{}{
			"lao":     "💰 ຈຳນວນຮູບອ້າງອີງບໍ່ເພີ່ມຄ່າໃຊ້ຈ່າຍ AI - ຮູບເຫຼົ່ານີ້ເປັນພຽງຂໍ້ມູນອ້າງອີງເທົ່ານັ້ນ",
			"english": "💰 Reference images don't increase AI cost - they're just input context for better results",
		},
	}
}

// UploadProductImages handles uploading multiple product images at once
// POST /api/v1/brands/:id/products/upload-images
// Accepts multipart form with:
// - images[]: multiple image files (max 5)
// - main_index: index of the main image (0-based, default: 0)
func (h *ProductHandler) UploadProductImages(c *fiber.Ctx) error {
	log.Printf("🔵 [PRODUCT] UploadProductImages - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [PRODUCT] UploadProductImages - Invalid brand ID: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [PRODUCT] UploadProductImages - Brand not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Get main_index from form (default: 0 = first image is main)
	mainIndexStr := c.FormValue("main_index", "0")
	mainIndex, err := strconv.Atoi(mainIndexStr)
	if err != nil || mainIndex < 0 {
		mainIndex = 0
	}

	// Get all files from the multipart form
	form, err := c.MultipartForm()
	if err != nil {
		log.Printf("🔴 [PRODUCT] UploadProductImages - Failed to parse form: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid form data",
		})
	}

	files := form.File["images"]
	if len(files) == 0 {
		// Try alternative field names
		files = form.File["images[]"]
		if len(files) == 0 {
			files = form.File["file"]
		}
	}

	if len(files) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No images provided. Use 'images' field for multiple images.",
		})
	}

	if len(files) > MaxProductImages {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":       fmt.Sprintf("Maximum %d images allowed", MaxProductImages),
			"max_allowed": MaxProductImages,
			"provided":    len(files),
		})
	}

	// Ensure main_index is valid
	if mainIndex >= len(files) {
		mainIndex = 0
	}

	log.Printf("🔵 [PRODUCT] UploadProductImages - Uploading %d images for brand %s (main_index: %d)", 
		len(files), brandUUID, mainIndex)

	// Upload all images to S3 in parallel
	type uploadResult struct {
		Index int
		URL   string
		Error error
	}

	results := make([]uploadResult, len(files))
	var wg sync.WaitGroup
	var uploadErrors []string

	folder := fmt.Sprintf("products/%s", brandUUID.String())

	for i, file := range files {
		wg.Add(1)
		go func(idx int, fileHeader *multipart.FileHeader) {
			defer wg.Done()

			// Open the file from multipart form
			openedFile, err := fileHeader.Open()
			if err != nil {
				results[idx] = uploadResult{Index: idx, Error: fmt.Errorf("failed to open file: %w", err)}
				return
			}
			defer openedFile.Close()

			// Upload to S3
			_, url, err := h.s3Service.UploadFileFromReader(openedFile, fileHeader.Size, folder, fileHeader.Filename)
			if err != nil {
				results[idx] = uploadResult{Index: idx, Error: fmt.Errorf("failed to upload: %w", err)}
				return
			}

			results[idx] = uploadResult{Index: idx, URL: url}
		}(i, file)
	}

	wg.Wait()

	// Collect results
	var imageURLs []string
	var mainImageURL string

	for i, result := range results {
		if result.Error != nil {
			uploadErrors = append(uploadErrors, fmt.Sprintf("Image %d: %v", i+1, result.Error))
			continue
		}
		
		imageURLs = append(imageURLs, result.URL)
		
		if i == mainIndex {
			mainImageURL = result.URL
		}
	}

	// If main image failed to upload, use first successful one
	if mainImageURL == "" && len(imageURLs) > 0 {
		mainImageURL = imageURLs[0]
	}

	// Separate main image from additional images
	var additionalImages []string
	for _, url := range imageURLs {
		if url != mainImageURL {
			additionalImages = append(additionalImages, url)
		}
	}

	log.Printf("✅ [PRODUCT] UploadProductImages - Uploaded %d images (main: %s)", 
		len(imageURLs), truncateStringForProduct(mainImageURL, 50))

	response := fiber.Map{
		"success":           len(uploadErrors) == 0,
		"main_image_url":    mainImageURL,
		"additional_images": additionalImages,
		"all_images":        imageURLs,
		"total_uploaded":    len(imageURLs),
		"main_index":        mainIndex,
	}

	if len(uploadErrors) > 0 {
		response["errors"] = uploadErrors
		response["partial_success"] = len(imageURLs) > 0
	}

	return c.JSON(response)
}

// Helper function to truncate strings for logging
func truncateStringForProduct(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
