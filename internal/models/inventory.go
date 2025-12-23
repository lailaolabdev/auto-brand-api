package models

import (
	"time"

	"github.com/google/uuid"
)

// Inventory represents stock levels for a product at a specific location
type Inventory struct {
	ID         uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	LocationID uuid.UUID `gorm:"type:uuid;not null;index" json:"location_id"`
	ProductID  uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	// VariantID will be added in future when we implement product variants

	// Stock Levels
	QuantityAvailable int `gorm:"not null;default:0" json:"quantity_available"` // Available for sale
	QuantityReserved  int `gorm:"not null;default:0" json:"quantity_reserved"`  // Reserved for pending orders
	QuantityDamaged   int `gorm:"not null;default:0" json:"quantity_damaged"`   // Damaged/unsellable

	// Calculated total (virtual field - calculated on query)
	QuantityTotal int `gorm:"-" json:"quantity_total"` // total = available + reserved + damaged

	// Reorder Thresholds
	ReorderPoint    int  `gorm:"default:10" json:"reorder_point"`    // Trigger reorder when below this
	ReorderQuantity int  `gorm:"default:50" json:"reorder_quantity"` // How much to reorder
	MaxStockLevel   *int `json:"max_stock_level,omitempty"`          // Maximum capacity (optional)

	// Cost Tracking (for inventory valuation)
	UnitCost *float64 `gorm:"type:decimal(15,2)" json:"unit_cost,omitempty"` // Last purchase price

	// Tracking Dates
	LastCountedAt   *time.Time `json:"last_counted_at,omitempty"`   // Last physical count/audit
	LastRestockedAt *time.Time `json:"last_restocked_at,omitempty"` // Last replenishment

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Location *Location `gorm:"foreignKey:LocationID" json:"location,omitempty"`
	Product  *Product  `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// TableName specifies the table name for GORM
func (Inventory) TableName() string {
	return "inventory"
}

// GetTotalQuantity calculates total quantity (available + reserved + damaged)
func (inv *Inventory) GetTotalQuantity() int {
	return inv.QuantityAvailable + inv.QuantityReserved + inv.QuantityDamaged
}

// GetTotalValue calculates total inventory value
func (inv *Inventory) GetTotalValue() float64 {
	if inv.UnitCost == nil {
		return 0
	}
	return float64(inv.QuantityAvailable) * *inv.UnitCost
}

// IsLowStock checks if inventory is below reorder point
func (inv *Inventory) IsLowStock() bool {
	return inv.QuantityAvailable <= inv.ReorderPoint
}

// IsOutOfStock checks if inventory is zero
func (inv *Inventory) IsOutOfStock() bool {
	return inv.QuantityAvailable == 0
}

// CanFulfill checks if there's enough stock to fulfill an order
func (inv *Inventory) CanFulfill(quantity int) bool {
	return inv.QuantityAvailable >= quantity
}

// InventoryTransaction represents a change in inventory (audit trail)
type InventoryTransaction struct {
	ID          uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	InventoryID uuid.UUID `gorm:"type:uuid;not null;index" json:"inventory_id"`
	LocationID  uuid.UUID `gorm:"type:uuid;not null;index" json:"location_id"`
	ProductID   uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`

	// Transaction Details
	Type           InventoryTransactionType `gorm:"type:varchar(50);not null;index" json:"type"`
	QuantityChange int                      `gorm:"not null" json:"quantity_change"` // Positive = increase, Negative = decrease
	QuantityBefore int                      `gorm:"not null" json:"quantity_before"`
	QuantityAfter  int                      `gorm:"not null" json:"quantity_after"`

	// Reference to Source Transaction
	ReferenceType *string    `gorm:"type:varchar(50);index" json:"reference_type,omitempty"` // 'order', 'transfer', 'manual', 'purchase_order'
	ReferenceID   *uuid.UUID `gorm:"type:uuid;index" json:"reference_id,omitempty"`          // ID of related entity

	// Cost/Value Tracking
	UnitCost  *float64 `gorm:"type:decimal(15,2)" json:"unit_cost,omitempty"`
	TotalCost *float64 `gorm:"type:decimal(15,2)" json:"total_cost,omitempty"`

	// Details & Notes
	Notes       *string    `gorm:"type:text" json:"notes,omitempty"`
	PerformedBy *uuid.UUID `gorm:"type:uuid;index" json:"performed_by,omitempty"` // Staff member

	// Timestamp
	CreatedAt time.Time `json:"created_at"`

	// Relationships
	Inventory *Inventory `gorm:"foreignKey:InventoryID" json:"inventory,omitempty"`
	Location  *Location  `gorm:"foreignKey:LocationID" json:"location,omitempty"`
	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// TableName specifies the table name for GORM
func (InventoryTransaction) TableName() string {
	return "inventory_transactions"
}

// InventoryTransactionType represents the type of inventory change
type InventoryTransactionType string

const (
	InventoryTransactionPurchase    InventoryTransactionType = "purchase"      // Stock purchased/received
	InventoryTransactionSale        InventoryTransactionType = "sale"          // Stock sold
	InventoryTransactionAdjustment  InventoryTransactionType = "adjustment"    // Manual adjustment
	InventoryTransactionTransferIn  InventoryTransactionType = "transfer_in"   // Received from another location
	InventoryTransactionTransferOut InventoryTransactionType = "transfer_out"  // Sent to another location
	InventoryTransactionReturn      InventoryTransactionType = "return"        // Customer return
	InventoryTransactionDamage      InventoryTransactionType = "damage"        // Damaged/unsellable
	InventoryTransactionInitial     InventoryTransactionType = "initial_stock" // Initial stock entry
	InventoryTransactionRecount     InventoryTransactionType = "recount"       // Physical count adjustment
)

// InventorySummary is a lightweight version for list responses
type InventorySummary struct {
	ProductID         uuid.UUID `json:"product_id"`
	ProductName       string    `json:"product_name"`
	ProductSKU        string    `json:"product_sku,omitempty"`
	LocationID        uuid.UUID `json:"location_id"`
	LocationName      string    `json:"location_name"`
	QuantityAvailable int       `json:"quantity_available"`
	QuantityReserved  int       `json:"quantity_reserved"`
	QuantityTotal     int       `json:"quantity_total"`
	IsLowStock        bool      `json:"is_low_stock"`
	IsOutOfStock      bool      `json:"is_out_of_stock"`
	UnitCost          *float64  `json:"unit_cost,omitempty"`
	TotalValue        float64   `json:"total_value"`
}

// InventoryWithProduct includes full product details
type InventoryWithProduct struct {
	Inventory
	ProductName  string  `json:"product_name"`
	ProductSKU   string  `json:"product_sku,omitempty"`
	ProductImage *string `json:"product_image,omitempty"`
}

// AdjustInventoryRequest is the DTO for manual inventory adjustments
type AdjustInventoryRequest struct {
	ProductID      uuid.UUID                `json:"product_id" binding:"required"`
	QuantityChange int                      `json:"quantity_change" binding:"required"` // Positive or negative
	Type           InventoryTransactionType `json:"type" binding:"required,oneof=purchase sale adjustment transfer_in transfer_out return damage initial_stock recount"`
	UnitCost       *float64                 `json:"unit_cost"`
	Notes          *string                  `json:"notes"`
	ReferenceType  *string                  `json:"reference_type"`
	ReferenceID    *uuid.UUID               `json:"reference_id"`
}

// UpdateInventoryRequest is the DTO for updating inventory settings
type UpdateInventoryRequest struct {
	QuantityAvailable *int     `json:"quantity_available" binding:"omitempty,min=0"`
	QuantityReserved  *int     `json:"quantity_reserved" binding:"omitempty,min=0"`
	QuantityDamaged   *int     `json:"quantity_damaged" binding:"omitempty,min=0"`
	ReorderPoint      *int     `json:"reorder_point" binding:"omitempty,min=0"`
	ReorderQuantity   *int     `json:"reorder_quantity" binding:"omitempty,min=1"`
	MaxStockLevel     *int     `json:"max_stock_level" binding:"omitempty,min=1"`
	UnitCost          *float64 `json:"unit_cost" binding:"omitempty,min=0"`
}

// InventoryTransfer represents stock movement between locations
type InventoryTransfer struct {
	ID             uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	BrandID        uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	TransferNumber string    `gorm:"type:varchar(50);unique;not null;index" json:"transfer_number"` // e.g., "TRF-2025-001"

	// Transfer Route
	FromLocationID uuid.UUID `gorm:"type:uuid;not null;index" json:"from_location_id"`
	ToLocationID   uuid.UUID `gorm:"type:uuid;not null;index" json:"to_location_id"`

	// Status
	Status InventoryTransferStatus `gorm:"type:varchar(50);not null;default:'pending';index" json:"status"`

	// Timeline
	RequestedAt *time.Time `json:"requested_at"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
	ShippedAt   *time.Time `json:"shipped_at,omitempty"`
	ReceivedAt  *time.Time `json:"received_at,omitempty"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty"`

	// Responsible People
	RequestedBy *uuid.UUID `gorm:"type:uuid" json:"requested_by,omitempty"`
	ApprovedBy  *uuid.UUID `gorm:"type:uuid" json:"approved_by,omitempty"`
	ShippedBy   *uuid.UUID `gorm:"type:uuid" json:"shipped_by,omitempty"`
	ReceivedBy  *uuid.UUID `gorm:"type:uuid" json:"received_by,omitempty"`

	// Notes & Reason
	Notes  *string `gorm:"type:text" json:"notes,omitempty"`
	Reason *string `gorm:"type:varchar(255)" json:"reason,omitempty"` // e.g., "Restock low inventory"

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand        *BrandProfile           `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	FromLocation *Location               `gorm:"foreignKey:FromLocationID" json:"from_location,omitempty"`
	ToLocation   *Location               `gorm:"foreignKey:ToLocationID" json:"to_location,omitempty"`
	Items        []InventoryTransferItem `gorm:"foreignKey:TransferID" json:"items,omitempty"`
}

// TableName specifies the table name for GORM
func (InventoryTransfer) TableName() string {
	return "inventory_transfers"
}

// InventoryTransferStatus represents the status of a transfer
type InventoryTransferStatus string

const (
	InventoryTransferStatusPending   InventoryTransferStatus = "pending"
	InventoryTransferStatusApproved  InventoryTransferStatus = "approved"
	InventoryTransferStatusInTransit InventoryTransferStatus = "in_transit"
	InventoryTransferStatusCompleted InventoryTransferStatus = "completed"
	InventoryTransferStatusCancelled InventoryTransferStatus = "cancelled"
)

// InventoryTransferItem represents a line item in a transfer
type InventoryTransferItem struct {
	ID         uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	TransferID uuid.UUID `gorm:"type:uuid;not null;index" json:"transfer_id"`
	ProductID  uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`

	// Quantities (may differ at each stage)
	QuantityRequested int  `gorm:"not null" json:"quantity_requested"`
	QuantityApproved  *int `json:"quantity_approved,omitempty"` // Manager may approve different amount
	QuantityShipped   *int `json:"quantity_shipped,omitempty"`  // May differ from approved
	QuantityReceived  *int `json:"quantity_received,omitempty"` // May differ from shipped (damage/loss)

	// Cost Tracking
	UnitCost *float64 `gorm:"type:decimal(15,2)" json:"unit_cost,omitempty"`

	// Discrepancy Notes
	Notes *string `gorm:"type:text" json:"notes,omitempty"`

	// Timestamp
	CreatedAt time.Time `json:"created_at"`

	// Relationships
	Transfer *InventoryTransfer `gorm:"foreignKey:TransferID" json:"transfer,omitempty"`
	Product  *Product           `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// TableName specifies the table name for GORM
func (InventoryTransferItem) TableName() string {
	return "inventory_transfer_items"
}

// CreateTransferRequest is the DTO for creating a transfer
type CreateTransferRequest struct {
	FromLocationID uuid.UUID                   `json:"from_location_id" binding:"required"`
	ToLocationID   uuid.UUID                   `json:"to_location_id" binding:"required"`
	Reason         *string                     `json:"reason"`
	Notes          *string                     `json:"notes"`
	Items          []CreateTransferItemRequest `json:"items" binding:"required,min=1,dive"`
}

// CreateTransferItemRequest is the DTO for transfer line items
type CreateTransferItemRequest struct {
	ProductID         uuid.UUID `json:"product_id" binding:"required"`
	QuantityRequested int       `json:"quantity_requested" binding:"required,min=1"`
}

// UpdateTransferRequest is the DTO for updating transfer status
type UpdateTransferRequest struct {
	Status *InventoryTransferStatus    `json:"status"`
	Notes  *string                     `json:"notes"`
	Items  []UpdateTransferItemRequest `json:"items,omitempty"`
}

// UpdateTransferItemRequest is the DTO for updating transfer item quantities
type UpdateTransferItemRequest struct {
	ItemID           uuid.UUID `json:"item_id" binding:"required"`
	QuantityApproved *int      `json:"quantity_approved" binding:"omitempty,min=0"`
	QuantityShipped  *int      `json:"quantity_shipped" binding:"omitempty,min=0"`
	QuantityReceived *int      `json:"quantity_received" binding:"omitempty,min=0"`
	Notes            *string   `json:"notes"`
}
