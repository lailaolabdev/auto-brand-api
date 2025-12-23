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

// CategoryHandler handles category-related requests
type CategoryHandler struct{}

// NewCategoryHandler creates a new CategoryHandler
func NewCategoryHandler() *CategoryHandler {
	return &CategoryHandler{}
}

// CreateCategoryRequest represents the request to create a category
type CreateCategoryRequest struct {
	Name        string    `json:"name" validate:"required"`     // Required
	ParentID    *string   `json:"parent_id"`                    // Optional - UUID string
	Description *string   `json:"description"`                  // Optional
	ImageURL    *string   `json:"image_url"`                    // Optional
	Icon        *string   `json:"icon"`                         // Optional
	Slug        string    `json:"slug"`                         // Optional - auto-generated if empty
	Status      string    `json:"status"`                       // Optional (default: active)
	IsVisible   *bool     `json:"is_visible"`                   // Optional (default: true)
	IsFeatured  *bool     `json:"is_featured"`                  // Optional (default: false)
	SortOrder   *int      `json:"sort_order"`                   // Optional (default: 0)
	Metadata    fiber.Map `json:"metadata"`                     // Optional
}

// CategoryResponse represents a category with additional computed fields
type CategoryResponse struct {
	models.Category
	Breadcrumbs []string `json:"breadcrumbs,omitempty"`
}

// CreateCategory creates a new category for a brand
func (h *CategoryHandler) CreateCategory(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] CreateCategory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CATEGORY] CreateCategory - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	var brandUUID uuid.UUID

	// Handle "current" keyword
	if brandIDParam == "current" {
		db := database.GetDB()
		var user models.User
		if err := db.First(&user, userID).Error; err != nil {
			log.Printf("🔴 [CATEGORY] CreateCategory - User not found: %v", err)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		if user.CurrentBrandID == nil {
			log.Printf("🔴 [CATEGORY] CreateCategory - No current brand selected")
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "No current brand selected",
			})
		}
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			log.Printf("🔴 [CATEGORY] CreateCategory - Invalid brand ID: %v", err)
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	var req CreateCategoryRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [CATEGORY] CreateCategory - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate required fields
	if req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Category name is required",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [CATEGORY] CreateCategory - Brand not found or access denied: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Parse parent_id if provided
	var parentUUID *uuid.UUID
	if req.ParentID != nil && *req.ParentID != "" {
		parsed, err := uuid.Parse(*req.ParentID)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid parent_id format",
			})
		}

		// Verify parent exists and belongs to same brand
		var parent models.Category
		if err := db.Where("id = ? AND brand_id = ?", parsed, brandUUID).First(&parent).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Parent category not found",
			})
		}

		// Check if parent level allows adding children (max 3 levels: 0, 1, 2)
		if parent.Level >= models.MaxCategoryLevel {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Maximum category depth reached (max 3 levels)",
			})
		}

		parentUUID = &parsed
	}

	// Create category model
	category := models.Category{
		BrandID:     brandUUID,
		ParentID:    parentUUID,
		Name:        req.Name,
		Slug:        req.Slug,
		Description: req.Description,
		ImageURL:    req.ImageURL,
		Icon:        req.Icon,
		Status:      models.CategoryStatusActive, // Default
	}

	// Set status if provided
	if req.Status != "" {
		category.Status = req.Status
	}

	// Set visibility
	if req.IsVisible != nil {
		category.IsVisible = *req.IsVisible
	} else {
		category.IsVisible = true // Default
	}

	// Set featured
	if req.IsFeatured != nil {
		category.IsFeatured = *req.IsFeatured
	}

	// Set sort order
	if req.SortOrder != nil {
		category.SortOrder = *req.SortOrder
	}

	// Convert metadata to JSON
	if req.Metadata != nil {
		metadataBytes, _ := json.Marshal(req.Metadata)
		category.Metadata = datatypes.JSON(metadataBytes)
	}

	// Create in database (BeforeCreate hook will set level and path)
	if err := db.Create(&category).Error; err != nil {
		log.Printf("🔴 [CATEGORY] CreateCategory - Failed to create category: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create category: " + err.Error(),
		})
	}

	log.Printf("✅ [CATEGORY] CreateCategory - Category %s created for brand %s", category.ID, brand.Name)
	return c.Status(fiber.StatusCreated).JSON(category)
}

// ListCategories returns all categories for a brand
func (h *CategoryHandler) ListCategories(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] ListCategories - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CATEGORY] ListCategories - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	var brandUUID uuid.UUID

	// Handle "current" keyword
	if brandIDParam == "current" {
		db := database.GetDB()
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
		brandUUID = *user.CurrentBrandID
	} else {
		brandUUID, err = uuid.Parse(brandIDParam)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid brand ID format",
			})
		}
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Check if tree structure is requested
	treeView := c.Query("tree") == "true"

	if treeView {
		// Return hierarchical tree structure
		tree, err := models.BuildCategoryTree(db, brandUUID)
		if err != nil {
			log.Printf("🔴 [CATEGORY] ListCategories - Failed to build tree: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to fetch categories",
			})
		}

		log.Printf("✅ [CATEGORY] ListCategories - Tree view returned for brand %s", brand.Name)
		return c.JSON(fiber.Map{
			"data":  tree,
			"count": len(tree),
			"view":  "tree",
		})
	}

	// Flat list with optional filters
	query := db.Where("brand_id = ?", brandUUID)

	// Filter by status
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	// Filter by level
	if level := c.Query("level"); level != "" {
		query = query.Where("level = ?", level)
	}

	// Filter by parent (get children of specific category)
	if parentID := c.Query("parent_id"); parentID != "" {
		if parentID == "null" || parentID == "root" {
			query = query.Where("parent_id IS NULL")
		} else {
			parentUUID, err := uuid.Parse(parentID)
			if err == nil {
				query = query.Where("parent_id = ?", parentUUID)
			}
		}
	}

	// Filter by visibility
	if visible := c.Query("visible"); visible == "true" {
		query = query.Where("is_visible = ?", true)
	}

	var categories []models.Category
	if err := query.Order("level ASC, sort_order ASC, name ASC").Find(&categories).Error; err != nil {
		log.Printf("🔴 [CATEGORY] ListCategories - Failed to fetch categories: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch categories",
		})
	}

	// Optionally include product counts
	if c.Query("include_counts") == "true" {
		for i := range categories {
			categories[i].ProductCount = categories[i].GetProductCount(db)
		}
	}

	log.Printf("✅ [CATEGORY] ListCategories - Found %d categories for brand %s", len(categories), brand.Name)
	return c.JSON(fiber.Map{
		"data":  categories,
		"count": len(categories),
	})
}

// GetCategory returns a specific category by ID
func (h *CategoryHandler) GetCategory(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] GetCategory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	categoryIDParam := c.Params("category_id")
	categoryUUID, err := uuid.Parse(categoryIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid category ID format",
		})
	}

	db := database.GetDB()
	var category models.Category

	// Get category
	if err := db.First(&category, categoryUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", category.BrandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Build response with additional data
	response := CategoryResponse{
		Category:    category,
		Breadcrumbs: category.GetBreadcrumbs(db),
	}

	// Include product count
	response.ProductCount = category.GetProductCount(db)

	// Include children if requested
	if c.Query("include_children") == "true" {
		children, _ := models.FindChildCategories(db, category.ID)
		response.Children = children
	}

	// Include parent if requested
	if c.Query("include_parent") == "true" && category.ParentID != nil {
		var parent models.Category
		if err := db.First(&parent, category.ParentID).Error; err == nil {
			response.Parent = &parent
		}
	}

	log.Printf("✅ [CATEGORY] GetCategory - Category %s retrieved", category.ID)
	return c.JSON(response)
}

// UpdateCategory updates an existing category
func (h *CategoryHandler) UpdateCategory(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] UpdateCategory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	categoryIDParam := c.Params("category_id")
	categoryUUID, err := uuid.Parse(categoryIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid category ID format",
		})
	}

	var req CreateCategoryRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	var category models.Category

	// Get category
	if err := db.First(&category, categoryUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", category.BrandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Update fields
	if req.Name != "" {
		category.Name = req.Name
	}
	if req.Slug != "" {
		category.Slug = req.Slug
	}
	if req.Description != nil {
		category.Description = req.Description
	}
	if req.ImageURL != nil {
		category.ImageURL = req.ImageURL
	}
	if req.Icon != nil {
		category.Icon = req.Icon
	}
	if req.Status != "" {
		category.Status = req.Status
	}
	if req.IsVisible != nil {
		category.IsVisible = *req.IsVisible
	}
	if req.IsFeatured != nil {
		category.IsFeatured = *req.IsFeatured
	}
	if req.SortOrder != nil {
		category.SortOrder = *req.SortOrder
	}

	// Update parent (with validation)
	if req.ParentID != nil {
		if *req.ParentID == "" {
			// Remove parent (make root)
			category.ParentID = nil
		} else {
			parsed, err := uuid.Parse(*req.ParentID)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"error": "Invalid parent_id format",
				})
			}

			// Cannot set self as parent
			if parsed == category.ID {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"error": "Category cannot be its own parent",
				})
			}

			// Verify parent exists and belongs to same brand
			var parent models.Category
			if err := db.Where("id = ? AND brand_id = ?", parsed, category.BrandID).First(&parent).Error; err != nil {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"error": "Parent category not found",
				})
			}

			// Check depth
			if parent.Level >= models.MaxCategoryLevel {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"error": "Maximum category depth reached",
				})
			}

			category.ParentID = &parsed
		}
	}

	// Update metadata
	if req.Metadata != nil {
		metadataBytes, _ := json.Marshal(req.Metadata)
		category.Metadata = datatypes.JSON(metadataBytes)
	}

	// Save (BeforeUpdate hook will update path)
	if err := db.Save(&category).Error; err != nil {
		log.Printf("🔴 [CATEGORY] UpdateCategory - Failed to update: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update category",
		})
	}

	log.Printf("✅ [CATEGORY] UpdateCategory - Category %s updated", category.ID)
	return c.JSON(category)
}

// DeleteCategory deletes a category (only if no products or children)
func (h *CategoryHandler) DeleteCategory(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] DeleteCategory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	categoryIDParam := c.Params("category_id")
	categoryUUID, err := uuid.Parse(categoryIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid category ID format",
		})
	}

	db := database.GetDB()
	var category models.Category

	// Get category
	if err := db.First(&category, categoryUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", category.BrandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Check if can delete
	canDelete, reason := category.CanDelete(db)
	if !canDelete {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": reason,
		})
	}

	// Delete (database trigger will also prevent if products exist)
	if err := db.Delete(&category).Error; err != nil {
		log.Printf("🔴 [CATEGORY] DeleteCategory - Failed to delete: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete category: " + err.Error(),
		})
	}

	log.Printf("✅ [CATEGORY] DeleteCategory - Category %s deleted", categoryUUID)
	return c.SendStatus(fiber.StatusNoContent)
}

// GetCategoryChildren returns direct children of a category
func (h *CategoryHandler) GetCategoryChildren(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] GetCategoryChildren - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	categoryIDParam := c.Params("category_id")
	categoryUUID, err := uuid.Parse(categoryIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid category ID format",
		})
	}

	db := database.GetDB()
	var category models.Category

	// Get category
	if err := db.First(&category, categoryUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", category.BrandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Get children
	children, err := models.FindChildCategories(db, category.ID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch children",
		})
	}

	log.Printf("✅ [CATEGORY] GetCategoryChildren - Found %d children for category %s", len(children), category.ID)
	return c.JSON(fiber.Map{
		"data":  children,
		"count": len(children),
	})
}

// GetCategoryProducts returns all products in a category
func (h *CategoryHandler) GetCategoryProducts(c *fiber.Ctx) error {
	log.Printf("🔵 [CATEGORY] GetCategoryProducts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	categoryIDParam := c.Params("category_id")
	categoryUUID, err := uuid.Parse(categoryIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid category ID format",
		})
	}

	db := database.GetDB()
	var category models.Category

	// Get category
	if err := db.First(&category, categoryUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", category.BrandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Get products in this category
	var products []models.Product
	query := db.Where("category_id = ?", category.ID)

	// Optional status filter
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	if err := query.Order("sort_order ASC, created_at DESC").Find(&products).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch products",
		})
	}

	log.Printf("✅ [CATEGORY] GetCategoryProducts - Found %d products in category %s", len(products), category.Name)
	return c.JSON(fiber.Map{
		"data":     products,
		"count":    len(products),
		"category": category,
	})
}

