package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Product represents a product/service offered by a brand
type Product struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID     uuid.UUID      `gorm:"type:uuid;not null;index" json:"brand_id"`
	Name        *string        `json:"name,omitempty"`                       // OPTIONAL - product name
	Description *string        `json:"description,omitempty"`                // OPTIONAL - product details
	Price       *float64       `json:"price,omitempty"`                      // OPTIONAL - product price
	Currency    string         `gorm:"default:'USD'" json:"currency"`        // Currency code (USD, LAK, THB, etc.)
	ImageURL    *string        `json:"image_url,omitempty"`                  // OPTIONAL - main product image
	Images      datatypes.JSON `gorm:"type:jsonb" json:"images,omitempty"`   // OPTIONAL - additional images array
	Category    *string        `json:"category,omitempty"`                   // OPTIONAL - product category
	SKU         *string        `json:"sku,omitempty"`                        // OPTIONAL - stock keeping unit
	Status      string         `gorm:"default:'active'" json:"status"`       // active, inactive, draft
	Tags        datatypes.JSON `gorm:"type:jsonb" json:"tags,omitempty"`     // OPTIONAL - tags for filtering
	Metadata    datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"` // OPTIONAL - additional data
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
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
func (p *Product) GetFormattedPrice() string {
	if p.Price == nil {
		return ""
	}

	switch p.Currency {
	case "USD":
		return fmt.Sprintf("$%.2f", *p.Price)
	case "LAK":
		return fmt.Sprintf("₭%.0f", *p.Price)
	case "THB":
		return fmt.Sprintf("฿%.2f", *p.Price)
	default:
		return fmt.Sprintf("%s %.2f", p.Currency, *p.Price)
	}
}

// HasDetails returns true if product has any details filled
func (p *Product) HasDetails() bool {
	return p.Name != nil || p.Description != nil || p.Price != nil || p.ImageURL != nil
}
