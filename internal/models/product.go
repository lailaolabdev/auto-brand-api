package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductStatus constants
const (
	ProductStatusActive     = "active"
	ProductStatusInactive   = "inactive"
	ProductStatusDraft      = "draft"
	ProductStatusOutOfStock = "out_of_stock"
)

// Product represents a product/service offered by a brand
type Product struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID     uuid.UUID      `gorm:"type:uuid;not null;index" json:"brand_id"`
	Name        *string        `json:"name,omitempty"`                     // OPTIONAL - product name
	Description *string        `json:"description,omitempty"`              // OPTIONAL - product details
	Price       *float64       `json:"price,omitempty"`                    // OPTIONAL - product price
	Currency    string         `gorm:"default:'LAK'" json:"currency"`      // Currency code (USD, LAK, THB, etc.)
	ImageURL    *string        `json:"image_url,omitempty"`                // OPTIONAL - main product image
	Images      datatypes.JSON `gorm:"type:jsonb" json:"images,omitempty"` // OPTIONAL - additional images array
	Category    *string        `json:"category,omitempty"`                 // OPTIONAL - product category (legacy string-based)
	CategoryID  *uuid.UUID     `gorm:"type:uuid;index" json:"category_id,omitempty"` // OPTIONAL - new multi-level category system

	// === Product Code/SKU for Auto-Order System ===
	SKU         *string `gorm:"index" json:"sku,omitempty"`          // Product code like "AA01", "B02" (indexed for fast lookup)
	ProductCode *string `gorm:"index" json:"product_code,omitempty"` // Alias for SKU (Thai/Lao customers call it "code")
	Barcode     *string `json:"barcode,omitempty"`                   // EAN/UPC barcode

	// === Inventory Management ===
	StockQuantity  int  `gorm:"default:0" json:"stock_quantity"`      // Current stock (0 = unlimited/not tracked)
	TrackInventory bool `gorm:"default:false" json:"track_inventory"` // Whether to track stock
	LowStockAlert  int  `gorm:"default:5" json:"low_stock_alert"`     // Alert when stock below this
	AllowBackorder bool `gorm:"default:false" json:"allow_backorder"` // Allow orders when out of stock

	// === Status & Visibility ===
	Status     string `gorm:"default:'active'" json:"status"`   // active, inactive, draft, out_of_stock
	IsVisible  bool   `gorm:"default:true" json:"is_visible"`   // Show in catalog
	IsFeatured bool   `gorm:"default:false" json:"is_featured"` // Featured product

	// === Additional Info ===
	Tags      datatypes.JSON `gorm:"type:jsonb" json:"tags,omitempty"`     // OPTIONAL - tags for filtering
	Metadata  datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"` // OPTIONAL - additional data
	SortOrder int            `gorm:"default:0" json:"sort_order"`          // For custom ordering

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand         BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
	ProductCategory *Category  `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"product_category,omitempty"`
}

// BeforeCreate hook to generate UUID
func (p *Product) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

// GetDisplayName returns the product name or a default value
func (p *Product) GetDisplayName() string {
	if p.Name != nil && *p.Name != "" {
		return *p.Name
	}
	if p.Category != nil && *p.Category != "" {
		return *p.Category + " Product"
	}
	return "Product"
}

// GetFormattedPrice returns a formatted price string
// Returns "ລາຄາພິເສດ" (Special Price) if price is not set
func (p *Product) GetFormattedPrice() string {
	if p.Price == nil || *p.Price == 0 {
		return "ລາຄາພິເສດ" // "Special Price" - allows AI to be creative
	}

	switch p.Currency {
	case "USD":
		return fmt.Sprintf("$%.2f", *p.Price)
	case "LAK":
		// Format with thousand separators for LAK
		return fmt.Sprintf("₭%s", formatWithCommas(int64(*p.Price)))
	case "THB":
		return fmt.Sprintf("฿%.2f", *p.Price)
	default:
		return fmt.Sprintf("%s %.2f", p.Currency, *p.Price)
	}
}

// formatWithCommas formats a number with thousand separators
func formatWithCommas(n int64) string {
	if n < 0 {
		return "-" + formatWithCommas(-n)
	}
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return formatWithCommas(n/1000) + "," + fmt.Sprintf("%03d", n%1000)
}

// HasDetails returns true if product has any details filled
func (p *Product) HasDetails() bool {
	return p.Name != nil || p.Description != nil || p.Price != nil || p.ImageURL != nil
}

// GetProductCode returns the product code (SKU or ProductCode)
func (p *Product) GetProductCode() string {
	if p.ProductCode != nil && *p.ProductCode != "" {
		return *p.ProductCode
	}
	if p.SKU != nil && *p.SKU != "" {
		return *p.SKU
	}
	return ""
}

// IsInStock returns true if the product is in stock
func (p *Product) IsInStock() bool {
	// If not tracking inventory, always in stock
	if !p.TrackInventory {
		return true
	}
	// If backorder allowed, always "available"
	if p.AllowBackorder {
		return true
	}
	return p.StockQuantity > 0
}

// CanFulfill returns true if the product can fulfill the given quantity
func (p *Product) CanFulfill(quantity int) bool {
	if quantity <= 0 {
		return false
	}
	if !p.TrackInventory {
		return true
	}
	if p.AllowBackorder {
		return true
	}
	return p.StockQuantity >= quantity
}

// ReduceStock reduces the stock quantity (call within a transaction!)
func (p *Product) ReduceStock(db *gorm.DB, quantity int) error {
	if !p.TrackInventory {
		return nil // Not tracking inventory
	}

	if quantity <= 0 {
		return fmt.Errorf("quantity must be positive")
	}

	// Use atomic update to prevent race conditions
	result := db.Model(p).
		Where("id = ? AND (stock_quantity >= ? OR allow_backorder = true)", p.ID, quantity).
		Update("stock_quantity", gorm.Expr("stock_quantity - ?", quantity))

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("insufficient stock")
	}

	p.StockQuantity -= quantity

	// Check if out of stock and update status
	if p.StockQuantity <= 0 && !p.AllowBackorder {
		db.Model(p).Update("status", ProductStatusOutOfStock)
	}

	return nil
}

// RestoreStock restores the stock quantity (e.g., when order is cancelled)
func (p *Product) RestoreStock(db *gorm.DB, quantity int) error {
	if !p.TrackInventory {
		return nil
	}

	if quantity <= 0 {
		return fmt.Errorf("quantity must be positive")
	}

	result := db.Model(p).
		Update("stock_quantity", gorm.Expr("stock_quantity + ?", quantity))

	if result.Error != nil {
		return result.Error
	}

	p.StockQuantity += quantity

	// Restore status if was out of stock
	if p.Status == ProductStatusOutOfStock && p.StockQuantity > 0 {
		db.Model(p).Update("status", ProductStatusActive)
	}

	return nil
}

// IsLowStock returns true if stock is below the alert threshold
func (p *Product) IsLowStock() bool {
	if !p.TrackInventory {
		return false
	}
	return p.StockQuantity <= p.LowStockAlert
}

// FindProductByCode finds a product by SKU or ProductCode within a brand
func FindProductByCode(db *gorm.DB, brandID uuid.UUID, code string) (*Product, error) {
	var product Product
	err := db.Where(
		"brand_id = ? AND status = ? AND (UPPER(sku) = UPPER(?) OR UPPER(product_code) = UPPER(?))",
		brandID, ProductStatusActive, code, code,
	).First(&product).Error

	if err != nil {
		return nil, err
	}
	return &product, nil
}

// FindProductsByBrand returns all active products for a brand
func FindProductsByBrand(db *gorm.DB, brandID uuid.UUID) ([]Product, error) {
	var products []Product
	err := db.Where("brand_id = ? AND status = ?", brandID, ProductStatusActive).
		Order("sort_order ASC, created_at DESC").
		Find(&products).Error
	return products, err
}
