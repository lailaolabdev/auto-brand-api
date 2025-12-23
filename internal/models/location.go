package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// LocationType represents the type of location
type LocationType string

const (
	LocationTypeOnlineOnly   LocationType = "online_only"
	LocationTypePhysicalShop LocationType = "physical_shop"
	LocationTypeWarehouse    LocationType = "warehouse"
	LocationTypeHybrid       LocationType = "hybrid"
)

// OperatingHours represents the opening/closing times for each day
type OperatingHours map[string]DayHours

// DayHours represents opening and closing time for a day
type DayHours struct {
	Open  string `json:"open"`  // Format: "09:00"
	Close string `json:"close"` // Format: "18:00"
}

// Scan implements sql.Scanner interface for OperatingHours
func (oh *OperatingHours) Scan(value interface{}) error {
	if value == nil {
		*oh = make(OperatingHours)
		return nil
	}

	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}

	return json.Unmarshal(bytes, oh)
}

// Value implements driver.Valuer interface for OperatingHours
func (oh OperatingHours) Value() (driver.Value, error) {
	if oh == nil {
		return json.Marshal(make(map[string]DayHours))
	}
	return json.Marshal(oh)
}

// Location represents a physical or virtual location where business operates
// Examples: Online store, Physical shop, Warehouse, Branch office
type Location struct {
	ID      uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	BrandID uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`

	// Basic Information
	Name string       `gorm:"type:varchar(255);not null" json:"name"`
	Code string       `gorm:"type:varchar(50);index" json:"code"` // e.g., "HQ", "BR001", "WH-VTE"
	Type LocationType `gorm:"type:varchar(50);not null;default:'online_only'" json:"type"`

	// Address Information
	Address    *string `gorm:"type:text" json:"address,omitempty"`
	City       *string `gorm:"type:varchar(100)" json:"city,omitempty"`
	Province   *string `gorm:"type:varchar(100)" json:"province,omitempty"`
	PostalCode *string `gorm:"type:varchar(20)" json:"postal_code,omitempty"`
	Country    string  `gorm:"type:varchar(2);default:'LA'" json:"country"` // ISO 3166-1 alpha-2

	// Contact Information
	Phone *string `gorm:"type:varchar(50)" json:"phone,omitempty"`
	Email *string `gorm:"type:varchar(255)" json:"email,omitempty"`

	// Geographic Coordinates
	Latitude  *float64 `gorm:"type:decimal(10,8)" json:"latitude,omitempty"`
	Longitude *float64 `gorm:"type:decimal(11,8)" json:"longitude,omitempty"`

	// Settings & Flags
	IsPrimary         bool `gorm:"default:false;index" json:"is_primary"`   // Main location for the brand
	IsActive          bool `gorm:"default:true;index" json:"is_active"`     // Active/Inactive
	AllowOnlineOrders bool `gorm:"default:true" json:"allow_online_orders"` // Accept online orders
	AllowPickup       bool `gorm:"default:true" json:"allow_pickup"`        // Allow customer pickup
	AllowDelivery     bool `gorm:"default:false" json:"allow_delivery"`     // Offer delivery from this location

	// Operating Hours (JSON)
	OperatingHours OperatingHours `gorm:"type:jsonb;default:'{}'" json:"operating_hours"`

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand     *BrandProfile `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	Inventory []Inventory   `gorm:"foreignKey:LocationID" json:"inventory,omitempty"`
}

// TableName specifies the table name for GORM
func (Location) TableName() string {
	return "locations"
}

// IsOpen checks if the location is open at a given time
func (l *Location) IsOpen(day string, hour int) bool {
	if l.OperatingHours == nil {
		return true // If no hours set, assume always open
	}

	dayHours, exists := l.OperatingHours[day]
	if !exists {
		return false // Closed on this day
	}

	// Simple hour-based check (can be enhanced for minute precision)
	// Assuming format "09:00" - extract hour part
	var openHour, closeHour int
	_, err := fmt.Sscanf(dayHours.Open, "%d:", &openHour)
	if err != nil {
		return true
	}
	_, err = fmt.Sscanf(dayHours.Close, "%d:", &closeHour)
	if err != nil {
		return true
	}

	return hour >= openHour && hour < closeHour
}

// LocationSummary is a lightweight version for list responses
type LocationSummary struct {
	ID                uuid.UUID    `json:"id"`
	Name              string       `json:"name"`
	Code              string       `json:"code"`
	Type              LocationType `json:"type"`
	City              *string      `json:"city,omitempty"`
	Province          *string      `json:"province,omitempty"`
	IsPrimary         bool         `json:"is_primary"`
	IsActive          bool         `json:"is_active"`
	AllowOnlineOrders bool         `json:"allow_online_orders"`
	ProductCount      int          `json:"product_count,omitempty"`     // From inventory
	TotalStockValue   float64      `json:"total_stock_value,omitempty"` // From inventory
}

// LocationWithStats includes location data with inventory statistics
type LocationWithStats struct {
	Location
	TotalProducts      int     `json:"total_products"`        // Unique products in stock
	TotalStockValue    float64 `json:"total_stock_value"`     // Total inventory value
	LowStockProducts   int     `json:"low_stock_products"`    // Products below reorder point
	OutOfStockProducts int     `json:"out_of_stock_products"` // Products with zero stock
}

// CreateLocationRequest is the DTO for creating a new location
type CreateLocationRequest struct {
	Name              string         `json:"name" binding:"required,min=2,max=255"`
	Code              string         `json:"code" binding:"omitempty,max=50"`
	Type              LocationType   `json:"type" binding:"required,oneof=online_only physical_shop warehouse hybrid"`
	Address           *string        `json:"address"`
	City              *string        `json:"city"`
	Province          *string        `json:"province"`
	PostalCode        *string        `json:"postal_code"`
	Country           string         `json:"country" binding:"omitempty,len=2"`
	Phone             *string        `json:"phone"`
	Email             *string        `json:"email" binding:"omitempty,email"`
	Latitude          *float64       `json:"latitude"`
	Longitude         *float64       `json:"longitude"`
	IsPrimary         bool           `json:"is_primary"`
	IsActive          bool           `json:"is_active"`
	AllowOnlineOrders bool           `json:"allow_online_orders"`
	AllowPickup       bool           `json:"allow_pickup"`
	AllowDelivery     bool           `json:"allow_delivery"`
	OperatingHours    OperatingHours `json:"operating_hours"`
}

// UpdateLocationRequest is the DTO for updating a location
type UpdateLocationRequest struct {
	Name              *string         `json:"name" binding:"omitempty,min=2,max=255"`
	Code              *string         `json:"code" binding:"omitempty,max=50"`
	Type              *LocationType   `json:"type" binding:"omitempty,oneof=online_only physical_shop warehouse hybrid"`
	Address           *string         `json:"address"`
	City              *string         `json:"city"`
	Province          *string         `json:"province"`
	PostalCode        *string         `json:"postal_code"`
	Country           *string         `json:"country" binding:"omitempty,len=2"`
	Phone             *string         `json:"phone"`
	Email             *string         `json:"email" binding:"omitempty,email"`
	Latitude          *float64        `json:"latitude"`
	Longitude         *float64        `json:"longitude"`
	IsActive          *bool           `json:"is_active"`
	AllowOnlineOrders *bool           `json:"allow_online_orders"`
	AllowPickup       *bool           `json:"allow_pickup"`
	AllowDelivery     *bool           `json:"allow_delivery"`
	OperatingHours    *OperatingHours `json:"operating_hours"`
}
