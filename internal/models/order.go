package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// OrderStatus represents the status of an order
type OrderStatus string

const (
	OrderStatusPending        OrderStatus = "pending"          // Order created, awaiting confirmation
	OrderStatusConfirmed      OrderStatus = "confirmed"        // Order confirmed by customer
	OrderStatusPaymentPending OrderStatus = "payment_pending"  // Awaiting payment
	OrderStatusPaid           OrderStatus = "paid"             // Payment received
	OrderStatusPreparing      OrderStatus = "preparing"        // Being prepared
	OrderStatusReadyForPickup OrderStatus = "ready_for_pickup" // Ready for delivery pickup
	OrderStatusInDelivery     OrderStatus = "in_delivery"      // Out for delivery
	OrderStatusDelivered      OrderStatus = "delivered"        // Successfully delivered
	OrderStatusCancelled      OrderStatus = "cancelled"        // Cancelled by customer or admin
	OrderStatusRefunded       OrderStatus = "refunded"         // Payment refunded
	OrderStatusFailed         OrderStatus = "failed"           // Delivery failed
)

// PaymentMethod represents how the customer will pay
type PaymentMethod string

const (
	PaymentMethodCOD          PaymentMethod = "cod"           // Cash on delivery
	PaymentMethodBCELOnePay   PaymentMethod = "bcel_onepay"   // BCEL OnePay (Laos)
	PaymentMethodPromptPay    PaymentMethod = "promptpay"     // PromptPay (Thailand)
	PaymentMethodBankTransfer PaymentMethod = "bank_transfer" // Bank transfer
	PaymentMethodQR           PaymentMethod = "qr"            // Generic QR payment
	PaymentMethodPending      PaymentMethod = "pending"       // Not yet selected
)

// OrderSource represents how the order was created
type OrderSource string

const (
	OrderSourceManual   OrderSource = "manual"    // Created manually by shop owner
	OrderSourceAutoChat OrderSource = "auto_chat" // Auto-created from chat (product code detection)
	OrderSourceWebsite  OrderSource = "website"   // From website checkout
	OrderSourceAPI      OrderSource = "api"       // From external API
)

// FulfillmentType represents how the order will be fulfilled
type FulfillmentType string

const (
	FulfillmentTypeDelivery FulfillmentType = "delivery"
	FulfillmentTypePickup   FulfillmentType = "pickup"
	FulfillmentTypeOnline   FulfillmentType = "online" // Digital products
)

// Order represents a customer order
type Order struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	UserID         uuid.UUID  `gorm:"type:uuid;index" json:"user_id,omitempty"` // Brand owner (optional for auto-orders)
	ConversationID *uuid.UUID `gorm:"type:uuid;index" json:"conversation_id,omitempty"`
	LocationID     *uuid.UUID `gorm:"type:uuid;index" json:"location_id,omitempty"` // Which location/branch handles this order

	// Affiliate Tracking
	AffiliateID         *uuid.UUID `gorm:"type:uuid;index" json:"affiliate_id,omitempty"`
	ReferralID          *uuid.UUID `gorm:"type:uuid;index" json:"referral_id,omitempty"`
	AffiliateCommission float64    `gorm:"type:decimal(15,2);default:0.00" json:"affiliate_commission"`
	CommissionStatus    string     `gorm:"type:varchar(30);default:'pending';index" json:"commission_status"` // 'pending', 'approved', 'paid', 'cancelled', 'clawed_back'
	CommissionPaidAt    *time.Time `json:"commission_paid_at,omitempty"`

	// Order Number (human readable)
	OrderNumber string `gorm:"type:varchar(50);uniqueIndex" json:"order_number"`

	// Customer Information
	CustomerName       *string `gorm:"type:varchar(255)" json:"customer_name,omitempty"`
	CustomerPhone      *string `gorm:"type:varchar(50)" json:"customer_phone,omitempty"`
	CustomerAddress    *string `gorm:"type:text" json:"customer_address,omitempty"`
	CustomerPlatformID *string `gorm:"type:varchar(255)" json:"customer_platform_id,omitempty"`
	CustomerEmail      *string `gorm:"type:varchar(255)" json:"customer_email,omitempty"`

	// Order Details
	Platform        string          `gorm:"type:varchar(30)" json:"platform"`                      // facebook, tiktok, website
	Source          string          `gorm:"type:varchar(30);default:'manual';index" json:"source"` // manual, auto_chat, website, api
	Status          OrderStatus     `gorm:"type:varchar(30);default:'pending';index" json:"status"`
	PaymentMethod   string          `gorm:"type:varchar(30);default:'pending'" json:"payment_method"`
	FulfillmentType FulfillmentType `gorm:"type:varchar(50);default:'delivery';index" json:"fulfillment_type"` // delivery, pickup, online
	IsAutoOrder     bool            `gorm:"default:false" json:"is_auto_order"`                                // True if auto-created from chat

	// Pricing
	SubtotalAmount float64 `json:"subtotal_amount"` // Renamed from Subtotal for clarity
	DeliveryFee    float64 `json:"delivery_fee"`
	DiscountAmount float64 `json:"discount_amount"`                                // Renamed from Discount for clarity
	TaxAmount      float64 `json:"tax_amount"`                                     // Renamed from Tax for clarity
	TotalAmount    float64 `json:"total_amount"`                                   // Renamed from Total for clarity
	Currency       string  `gorm:"type:varchar(10);default:'LAK'" json:"currency"` // LAK, THB, USD

	// Payment Information
	PaymentID        *string    `gorm:"type:varchar(255)" json:"payment_id,omitempty"`
	PaymentReference *string    `gorm:"type:varchar(255)" json:"payment_reference,omitempty"`
	PaymentProofURL  *string    `gorm:"type:varchar(500)" json:"payment_proof_url,omitempty"`
	PaidAt           *time.Time `json:"paid_at,omitempty"`
	PaymentExpiresAt *time.Time `json:"payment_expires_at,omitempty"`

	// Delivery Information
	DeliveryProvider    *string    `gorm:"type:varchar(50)" json:"delivery_provider,omitempty"` // lalamove, kerry, etc.
	DeliveryTrackingID  *string    `gorm:"type:varchar(255)" json:"delivery_tracking_id,omitempty"`
	DeliveryTrackingURL *string    `gorm:"type:varchar(500)" json:"delivery_tracking_url,omitempty"`
	EstimatedDelivery   *time.Time `json:"estimated_delivery,omitempty"`
	DeliveredAt         *time.Time `json:"delivered_at,omitempty"`
	DeliveryNotes       *string    `gorm:"type:text" json:"delivery_notes,omitempty"`

	// Location (for delivery)
	DeliveryLat *float64 `json:"delivery_lat,omitempty"`
	DeliveryLng *float64 `json:"delivery_lng,omitempty"`

	// Additional Info
	Notes         *string        `gorm:"type:text" json:"notes,omitempty"`
	InternalNotes *string        `gorm:"type:text" json:"internal_notes,omitempty"`
	Metadata      datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
	CancelReason  *string        `gorm:"type:text" json:"cancel_reason,omitempty"`
	CancelledBy   *string        `gorm:"type:varchar(50)" json:"cancelled_by,omitempty"` // customer, admin, system

	// Timestamps
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	// Relationships
	Brand         BrandProfile         `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
	Location      *Location            `gorm:"foreignKey:LocationID" json:"location,omitempty"`
	Conversation  *Conversation        `gorm:"foreignKey:ConversationID" json:"conversation,omitempty"`
	Items         []OrderItem          `gorm:"foreignKey:OrderID;constraint:OnDelete:CASCADE" json:"items,omitempty"`
	StatusHistory []OrderStatusHistory `gorm:"foreignKey:OrderID;constraint:OnDelete:CASCADE" json:"status_history,omitempty"`
	// Affiliate relationships will be added after affiliate models are imported
}

// BeforeCreate hook to generate UUID and order number
func (o *Order) BeforeCreate(tx *gorm.DB) error {
	if o.ID == uuid.Nil {
		o.ID = uuid.New()
	}
	if o.OrderNumber == "" {
		// Generate human-readable order number: ORD-YYYYMMDD-XXXX
		o.OrderNumber = generateOrderNumber()
	}
	return nil
}

// TableName overrides table name
func (Order) TableName() string {
	return "orders"
}

// OrderItem represents an item in an order
type OrderItem struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"order_id"`
	ProductID *uuid.UUID `gorm:"type:uuid;index" json:"product_id,omitempty"` // Optional - product may be deleted

	// Product snapshot (in case product is deleted/changed later)
	ProductName  string  `gorm:"type:varchar(255);not null" json:"product_name"`
	ProductSKU   *string `gorm:"type:varchar(100)" json:"product_sku,omitempty"`
	ProductImage *string `gorm:"type:varchar(500)" json:"product_image,omitempty"`

	// Variant (size, color, etc.)
	Variant    *string `gorm:"type:varchar(255)" json:"variant,omitempty"`
	VariantSKU *string `gorm:"type:varchar(100)" json:"variant_sku,omitempty"`

	// Pricing
	Quantity   int     `gorm:"not null;default:1" json:"quantity"`
	UnitPrice  float64 `json:"unit_price"`
	Discount   float64 `json:"discount"`
	TotalPrice float64 `json:"total_price"`

	// Additional
	Notes    *string        `gorm:"type:text" json:"notes,omitempty"`
	Metadata datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Order   Order    `gorm:"foreignKey:OrderID" json:"order,omitempty"`
	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// BeforeCreate hook to generate UUID
func (oi *OrderItem) BeforeCreate(tx *gorm.DB) error {
	if oi.ID == uuid.Nil {
		oi.ID = uuid.New()
	}
	return nil
}

// TableName overrides table name
func (OrderItem) TableName() string {
	return "order_items"
}

// OrderStatusHistory tracks status changes
type OrderStatusHistory struct {
	ID         uuid.UUID   `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID    uuid.UUID   `gorm:"type:uuid;not null;index" json:"order_id"`
	Status     OrderStatus `gorm:"type:varchar(30);not null" json:"status"`       // Current status (for simple history)
	FromStatus OrderStatus `gorm:"type:varchar(30)" json:"from_status,omitempty"` // Previous status
	ToStatus   OrderStatus `gorm:"type:varchar(30)" json:"to_status,omitempty"`   // New status (legacy, same as Status)
	ChangedBy  string      `gorm:"type:varchar(100)" json:"changed_by"`           // user_id, "system", "customer"
	Note       string      `gorm:"type:text" json:"note,omitempty"`               // Note about the change
	Notes      *string     `gorm:"type:text" json:"notes,omitempty"`              // Legacy field
	CreatedAt  time.Time   `json:"created_at"`

	// Relationships
	Order Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

// BeforeCreate hook to generate UUID
func (h *OrderStatusHistory) BeforeCreate(tx *gorm.DB) error {
	if h.ID == uuid.Nil {
		h.ID = uuid.New()
	}
	return nil
}

// TableName overrides table name
func (OrderStatusHistory) TableName() string {
	return "order_status_history"
}

// generateOrderNumber generates a unique human-readable order number
func generateOrderNumber() string {
	now := time.Now()
	// Format: ORD-YYYYMMDD-XXXXX (random 5 digit suffix)
	randomSuffix := uuid.New().String()[:5]
	return now.Format("ORD-20060102-") + randomSuffix
}

// CalculateTotal recalculates the order total
func (o *Order) CalculateTotal() {
	var subtotal float64
	for _, item := range o.Items {
		subtotal += item.TotalPrice
	}
	o.SubtotalAmount = subtotal
	o.TotalAmount = o.SubtotalAmount + o.DeliveryFee - o.DiscountAmount + o.TaxAmount
}

// UpdateStatus updates order status and creates history entry
func (o *Order) UpdateStatus(tx *gorm.DB, newStatus OrderStatus, changedBy string, notes string) error {
	oldStatus := o.Status
	o.Status = newStatus

	// Create history entry
	history := OrderStatusHistory{
		OrderID:    o.ID,
		Status:     newStatus,
		FromStatus: oldStatus,
		ToStatus:   newStatus,
		ChangedBy:  changedBy,
		Note:       notes,
	}

	if err := tx.Create(&history).Error; err != nil {
		return err
	}

	// Update specific timestamps based on status
	now := time.Now()
	switch newStatus {
	case OrderStatusConfirmed:
		o.ConfirmedAt = &now
	case OrderStatusPaid:
		o.PaidAt = &now
	case OrderStatusDelivered:
		o.DeliveredAt = &now
	case OrderStatusCancelled:
		o.CancelledAt = &now
	}

	return tx.Save(o).Error
}

// OrderSummary is a simplified order view
type OrderSummary struct {
	ID              uuid.UUID       `json:"id"`
	OrderNumber     string          `json:"order_number"`
	Status          OrderStatus     `json:"status"`
	Source          string          `json:"source"`
	IsAutoOrder     bool            `json:"is_auto_order"`
	FulfillmentType FulfillmentType `json:"fulfillment_type"`
	TotalAmount     float64         `json:"total_amount"`
	Currency        string          `json:"currency"`
	ItemCount       int             `json:"item_count"`
	CustomerName    *string         `json:"customer_name,omitempty"`
	Platform        string          `json:"platform"`
	LocationID      *uuid.UUID      `json:"location_id,omitempty"`
	LocationName    *string         `json:"location_name,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
}

// ToSummary converts an order to a summary
func (o *Order) ToSummary() OrderSummary {
	var locationName *string
	if o.Location != nil {
		locationName = &o.Location.Name
	}

	return OrderSummary{
		ID:              o.ID,
		OrderNumber:     o.OrderNumber,
		Status:          o.Status,
		Source:          o.Source,
		IsAutoOrder:     o.IsAutoOrder,
		FulfillmentType: o.FulfillmentType,
		TotalAmount:     o.TotalAmount,
		Currency:        o.Currency,
		ItemCount:       len(o.Items),
		CustomerName:    o.CustomerName,
		Platform:        o.Platform,
		LocationID:      o.LocationID,
		LocationName:    locationName,
		CreatedAt:       o.CreatedAt,
	}
}
