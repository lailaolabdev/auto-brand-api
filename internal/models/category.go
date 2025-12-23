package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// CategoryStatus constants
const (
	CategoryStatusActive   = "active"
	CategoryStatusInactive = "inactive"
)

// MaxCategoryLevel defines the maximum depth of category hierarchy (0-indexed: 0, 1, 2 = 3 levels)
const MaxCategoryLevel = 2

// Category represents a product category with multi-level support
type Category struct {
	ID       uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	ParentID *uuid.UUID `gorm:"type:uuid;index" json:"parent_id,omitempty"` // NULL = root category

	// Basic Info
	Name        string  `gorm:"not null" json:"name"`  // Category name (required)
	Slug        string  `gorm:"index" json:"slug"`     // URL-friendly identifier
	Description *string `json:"description,omitempty"` // Category description (optional)
	ImageURL    *string `json:"image_url,omitempty"`   // Category image (optional)
	Icon        *string `json:"icon,omitempty"`        // Icon name/emoji (optional)

	// Hierarchy
	Level int    `gorm:"default:0;index" json:"level"` // 0 = root, 1 = level 1, 2 = level 2 (max 3 levels)
	Path  string `json:"path,omitempty"`               // Breadcrumb path (e.g., "Electronics > Phones > iPhones")

	// Settings
	Status     string `gorm:"default:'active'" json:"status"`   // active, inactive
	IsVisible  bool   `gorm:"default:true" json:"is_visible"`   // Show in catalog
	IsFeatured bool   `gorm:"default:false" json:"is_featured"` // Featured category
	SortOrder  int    `gorm:"default:0" json:"sort_order"`      // Custom ordering

	// Stats (computed)
	ProductCount int `gorm:"-" json:"product_count,omitempty"` // Number of products in this category

	// Additional Info
	Metadata datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"` // Additional custom data

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand    BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"-"`
	Parent   *Category    `gorm:"foreignKey:ParentID;constraint:OnDelete:RESTRICT" json:"parent,omitempty"`
	Children []Category   `gorm:"foreignKey:ParentID" json:"children,omitempty"`
	Products []Product    `gorm:"foreignKey:CategoryID" json:"-"` // Products in this category
}

// TableName specifies the table name for Category model
func (c *Category) TableName() string {
	return "product_categories"
}

// BeforeCreate hook to generate UUID and set defaults
func (c *Category) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}

	// Auto-generate slug from name if not provided
	if c.Slug == "" {
		c.Slug = GenerateSlug(c.Name)
	}

	// Calculate level based on parent
	if c.ParentID != nil {
		var parent Category
		if err := tx.First(&parent, c.ParentID).Error; err != nil {
			return fmt.Errorf("parent category not found")
		}

		// Validate max depth (0, 1, 2 = 3 levels total)
		if parent.Level >= MaxCategoryLevel {
			return fmt.Errorf("maximum category depth reached (max %d levels)", MaxCategoryLevel+1)
		}

		c.Level = parent.Level + 1
		c.Path = parent.Path + " > " + c.Name
	} else {
		c.Level = 0
		c.Path = c.Name
	}

	return nil
}

// BeforeUpdate hook to update path when name changes
func (c *Category) BeforeUpdate(tx *gorm.DB) error {
	// Recalculate path if name changed
	if c.ParentID != nil {
		var parent Category
		if err := tx.First(&parent, c.ParentID).Error; err == nil {
			c.Path = parent.Path + " > " + c.Name
		}
	} else {
		c.Path = c.Name
	}

	return nil
}

// GetProductCount returns the number of products in this category
func (c *Category) GetProductCount(db *gorm.DB) int {
	var count int64
	db.Model(&Product{}).Where("category_id = ?", c.ID).Count(&count)
	return int(count)
}

// CanDelete checks if category can be deleted (no products and no children)
func (c *Category) CanDelete(db *gorm.DB) (bool, string) {
	// Check if has products
	var productCount int64
	db.Model(&Product{}).Where("category_id = ?", c.ID).Count(&productCount)
	if productCount > 0 {
		return false, fmt.Sprintf("Cannot delete category: %d product(s) are using this category", productCount)
	}

	// Check if has children
	var childCount int64
	db.Model(&Category{}).Where("parent_id = ?", c.ID).Count(&childCount)
	if childCount > 0 {
		return false, fmt.Sprintf("Cannot delete category: %d subcategory(ies) exist", childCount)
	}

	return true, ""
}

// GetAncestors returns all parent categories up to root
func (c *Category) GetAncestors(db *gorm.DB) ([]Category, error) {
	var ancestors []Category
	currentParentID := c.ParentID

	for currentParentID != nil {
		var parent Category
		if err := db.First(&parent, currentParentID).Error; err != nil {
			return nil, err
		}
		ancestors = append([]Category{parent}, ancestors...) // Prepend to maintain order
		currentParentID = parent.ParentID
	}

	return ancestors, nil
}

// GetDescendants returns all child categories recursively
func (c *Category) GetDescendants(db *gorm.DB) ([]Category, error) {
	var descendants []Category

	// Get direct children
	var children []Category
	if err := db.Where("parent_id = ?", c.ID).Find(&children).Error; err != nil {
		return nil, err
	}

	for _, child := range children {
		descendants = append(descendants, child)

		// Get children's descendants recursively
		childDescendants, err := child.GetDescendants(db)
		if err != nil {
			return nil, err
		}
		descendants = append(descendants, childDescendants...)
	}

	return descendants, nil
}

// GetBreadcrumbs returns array of category names from root to current
func (c *Category) GetBreadcrumbs(db *gorm.DB) []string {
	ancestors, err := c.GetAncestors(db)
	if err != nil {
		return []string{c.Name}
	}

	breadcrumbs := make([]string, 0, len(ancestors)+1)
	for _, ancestor := range ancestors {
		breadcrumbs = append(breadcrumbs, ancestor.Name)
	}
	breadcrumbs = append(breadcrumbs, c.Name)

	return breadcrumbs
}

// FindCategoryByID finds a category by ID within a brand
func FindCategoryByID(db *gorm.DB, brandID uuid.UUID, categoryID uuid.UUID) (*Category, error) {
	var category Category
	err := db.Where("id = ? AND brand_id = ?", categoryID, brandID).First(&category).Error
	if err != nil {
		return nil, err
	}
	return &category, nil
}

// FindCategoriesByBrand returns all categories for a brand
func FindCategoriesByBrand(db *gorm.DB, brandID uuid.UUID, activeOnly bool) ([]Category, error) {
	var categories []Category
	query := db.Where("brand_id = ?", brandID)

	if activeOnly {
		query = query.Where("status = ?", CategoryStatusActive)
	}

	err := query.Order("level ASC, sort_order ASC, name ASC").Find(&categories).Error
	return categories, err
}

// FindRootCategories returns top-level categories (no parent)
func FindRootCategories(db *gorm.DB, brandID uuid.UUID) ([]Category, error) {
	var categories []Category
	err := db.Where("brand_id = ? AND parent_id IS NULL", brandID).
		Where("status = ?", CategoryStatusActive).
		Order("sort_order ASC, name ASC").
		Find(&categories).Error
	return categories, err
}

// FindChildCategories returns direct children of a category
func FindChildCategories(db *gorm.DB, parentID uuid.UUID) ([]Category, error) {
	var categories []Category
	err := db.Where("parent_id = ?", parentID).
		Where("status = ?", CategoryStatusActive).
		Order("sort_order ASC, name ASC").
		Find(&categories).Error
	return categories, err
}

// BuildCategoryTree builds a hierarchical tree structure
func BuildCategoryTree(db *gorm.DB, brandID uuid.UUID) ([]Category, error) {
	// Get all categories
	allCategories, err := FindCategoriesByBrand(db, brandID, true)
	if err != nil {
		return nil, err
	}

	// Create a map for quick lookup
	categoryMap := make(map[uuid.UUID]*Category)
	for i := range allCategories {
		categoryMap[allCategories[i].ID] = &allCategories[i]
		allCategories[i].Children = []Category{} // Initialize children slice
	}

	// Build tree structure
	var rootCategories []Category
	for i := range allCategories {
		category := &allCategories[i]
		if category.ParentID == nil {
			// Root category
			rootCategories = append(rootCategories, *category)
		} else {
			// Add to parent's children
			if parent, exists := categoryMap[*category.ParentID]; exists {
				parent.Children = append(parent.Children, *category)
			}
		}
	}

	return rootCategories, nil
}

// GenerateSlug generates a URL-friendly slug from a string
func GenerateSlug(name string) string {
	// Simple slug generation (you can enhance this)
	slug := name
	slug = replaceSpaces(slug)
	slug = toLowerCase(slug)
	return slug
}

// Helper functions for slug generation
func replaceSpaces(s string) string {
	result := ""
	for _, char := range s {
		if char == ' ' {
			result += "-"
		} else {
			result += string(char)
		}
	}
	return result
}

func toLowerCase(s string) string {
	result := ""
	for _, char := range s {
		if char >= 'A' && char <= 'Z' {
			result += string(char + 32)
		} else {
			result += string(char)
		}
	}
	return result
}
