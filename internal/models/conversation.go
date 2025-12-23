package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ConversationPlatform represents the social media platform
type ConversationPlatform string

const (
	PlatformFacebook  ConversationPlatform = "facebook"
	PlatformInstagram ConversationPlatform = "instagram"
	PlatformTikTok    ConversationPlatform = "tiktok"
	PlatformLINE      ConversationPlatform = "line"
	PlatformMessenger ConversationPlatform = "messenger"
)

// ConversationState represents the current state of a sales conversation
type ConversationState string

const (
	// === Initial States ===
	StateNew      ConversationState = "new"      // Just started
	StateBrowsing ConversationState = "browsing" // Customer looking at products
	StateInquiry  ConversationState = "inquiry"  // Customer asking questions

	// === Auto-Order Flow States ===
	StateProductDetected     ConversationState = "product_detected"     // Product code detected, waiting confirmation
	StateWaitingConfirmation ConversationState = "waiting_confirmation" // Asked customer to confirm order
	StateCollectingAddress   ConversationState = "collecting_address"   // Confirmed, now collecting address
	StateCollectingPhone     ConversationState = "collecting_phone"     // Got address, need phone
	StateCollectingPayment   ConversationState = "collecting_payment"   // Got contact, asking payment method

	// === Order Created States ===
	StateOrderCreated ConversationState = "order_created" // Order created, awaiting payment
	StatePaymentSent  ConversationState = "payment_sent"  // Payment link/QR sent
	StatePaid         ConversationState = "paid"          // Payment confirmed

	// === Delivery States ===
	StateDelivering ConversationState = "delivering" // Being delivered
	StateCompleted  ConversationState = "completed"  // Delivered successfully

	// === End States ===
	StateCancelled ConversationState = "cancelled" // Customer cancelled
	StateAbandoned ConversationState = "abandoned" // No response for 24h+

	// === Legacy States ===
	StateInterested     ConversationState = "interested"      // Customer shows interest (legacy)
	StateCollectingInfo ConversationState = "collecting_info" // Generic info collection (legacy)
)

// Conversation represents a chat conversation with a customer
type Conversation struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`      // Brand owner
	LocationID *uuid.UUID `gorm:"type:uuid;index" json:"location_id,omitempty"` // Location/branch handling this conversation

	// Platform Information
	Platform         ConversationPlatform `gorm:"type:varchar(20);not null;index" json:"platform"`
	PlatformThreadID string               `gorm:"type:varchar(255);index" json:"platform_thread_id"` // Facebook thread ID, etc.
	PostID           *string              `gorm:"type:varchar(255);index" json:"post_id,omitempty"`  // If conversation started from a post comment

	// Customer Information (from platform)
	CustomerPlatformID   string  `gorm:"type:varchar(255);not null;index" json:"customer_platform_id"` // Facebook user ID
	CustomerName         *string `gorm:"type:varchar(255)" json:"customer_name,omitempty"`
	CustomerProfileURL   *string `gorm:"type:varchar(500)" json:"customer_profile_url,omitempty"`
	CustomerProfilePhoto *string `gorm:"type:varchar(500)" json:"customer_profile_photo,omitempty"`

	// Conversation State
	State          ConversationState `gorm:"type:varchar(30);default:'new';index" json:"state"`
	LastIntent     *string           `gorm:"type:varchar(50)" json:"last_intent,omitempty"` // Last detected intent
	CurrentProduct *uuid.UUID        `gorm:"type:uuid" json:"current_product,omitempty"`    // Product being discussed
	OrderID        *uuid.UUID        `gorm:"type:uuid;index" json:"order_id,omitempty"`     // Linked order if any

	// Context for AI (stored as JSON)
	Context datatypes.JSON `gorm:"type:jsonb" json:"context,omitempty"` // Flexible context storage

	// Collected Customer Info
	CustomerPhone   *string `gorm:"type:varchar(50)" json:"customer_phone,omitempty"`
	CustomerAddress *string `gorm:"type:text" json:"customer_address,omitempty"`

	// Metrics
	MessageCount     int        `gorm:"default:0" json:"message_count"`
	UnreadCount      int        `gorm:"default:0" json:"unread_count"` // Unread messages for brand owner
	LastMessageAt    *time.Time `json:"last_message_at,omitempty"`
	LastCustomerMsg  *time.Time `json:"last_customer_msg,omitempty"` // For detecting abandoned conversations
	FirstResponseAt  *time.Time `json:"first_response_at,omitempty"` // Response time tracking
	ConvertedToOrder bool       `gorm:"default:false" json:"converted_to_order"`

	// Read Status Tracking
	LastReadAt         *time.Time `json:"last_read_at,omitempty"`                          // When brand owner last read
	LastReadMessageID  *uuid.UUID `gorm:"type:uuid" json:"last_read_message_id,omitempty"` // Last message read by brand owner
	BrandLastSeenAt    *time.Time `json:"brand_last_seen_at,omitempty"`                    // Brand owner last viewed conversation
	CustomerLastSeenAt *time.Time `json:"customer_last_seen_at,omitempty"`                 // When customer last read our messages

	// Language Detection
	DetectedLanguage *string `gorm:"type:varchar(10)" json:"detected_language,omitempty"` // "lo", "th", "en"

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand    BrandProfile          `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
	Messages []ConversationMessage `gorm:"foreignKey:ConversationID;constraint:OnDelete:CASCADE" json:"messages,omitempty"`
}

// BeforeCreate hook to generate UUID
func (c *Conversation) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}

// ConversationContext is the structure stored in Context JSON field
type ConversationContext struct {
	// Products discussed
	ProductsDiscussed []uuid.UUID `json:"products_discussed,omitempty"`

	// Customer preferences
	PreferredSize  *string `json:"preferred_size,omitempty"`
	PreferredColor *string `json:"preferred_color,omitempty"`
	DeliveryTime   *string `json:"delivery_time,omitempty"`
	PaymentMethod  *string `json:"payment_method,omitempty"` // "cod", "qr", "transfer"

	// === Pending Order (before creation) ===
	PendingOrder *PendingOrderContext `json:"pending_order,omitempty"`

	// Order details being collected (legacy)
	OrderItems []ConversationOrderItem `json:"order_items,omitempty"`

	// Special notes
	Notes *string `json:"notes,omitempty"`

	// Last few messages for AI context
	RecentMessages []string `json:"recent_messages,omitempty"`

	// Last AI analysis
	LastIntent      string   `json:"last_intent,omitempty"`
	ExtractedCodes  []string `json:"extracted_codes,omitempty"`  // Product codes found in message
	ConfirmationMsg string   `json:"confirmation_msg,omitempty"` // The order confirmation message we sent
}

// PendingOrderContext holds the order being built before creation
type PendingOrderContext struct {
	Items       []ConversationOrderItem `json:"items"`
	TotalAmount float64                 `json:"total_amount"`
	Currency    string                  `json:"currency"`

	// Customer info being collected
	CustomerName    *string `json:"customer_name,omitempty"`
	CustomerPhone   *string `json:"customer_phone,omitempty"`
	CustomerAddress *string `json:"customer_address,omitempty"`

	// Delivery/Payment
	PaymentMethod string  `json:"payment_method,omitempty"` // "cod", "qr", "transfer"
	DeliveryNotes *string `json:"delivery_notes,omitempty"`

	// Status
	IsConfirmed      bool `json:"is_confirmed"`       // Customer confirmed the items
	HasAddress       bool `json:"has_address"`        // Address collected
	HasPhone         bool `json:"has_phone"`          // Phone collected
	HasPaymentMethod bool `json:"has_payment_method"` // Payment method chosen
}

// ConversationOrderItem represents an item being ordered in conversation
type ConversationOrderItem struct {
	ProductID   uuid.UUID `json:"product_id"`
	ProductCode string    `json:"product_code"` // "AA01", "B02", etc.
	ProductName string    `json:"product_name"`
	Quantity    int       `json:"quantity"`
	UnitPrice   float64   `json:"unit_price"`
	TotalPrice  float64   `json:"total_price"`
	Variant     *string   `json:"variant,omitempty"` // Size, color, etc.
	Currency    string    `json:"currency"`
}

// GetPendingOrderTotal calculates the total of pending order
func (ctx *ConversationContext) GetPendingOrderTotal() float64 {
	if ctx.PendingOrder == nil {
		return 0
	}
	total := 0.0
	for _, item := range ctx.PendingOrder.Items {
		total += item.TotalPrice
	}
	return total
}

// AddItemToPendingOrder adds a product to the pending order
func (ctx *ConversationContext) AddItemToPendingOrder(product *Product, quantity int) {
	if ctx.PendingOrder == nil {
		ctx.PendingOrder = &PendingOrderContext{
			Items:    []ConversationOrderItem{},
			Currency: product.Currency,
		}
	}

	price := 0.0
	if product.Price != nil {
		price = *product.Price
	}

	item := ConversationOrderItem{
		ProductID:   product.ID,
		ProductCode: product.GetProductCode(),
		ProductName: product.GetDisplayName(),
		Quantity:    quantity,
		UnitPrice:   price,
		TotalPrice:  price * float64(quantity),
		Currency:    product.Currency,
	}

	// Check if product already in order
	for i, existing := range ctx.PendingOrder.Items {
		if existing.ProductID == product.ID {
			// Update quantity
			ctx.PendingOrder.Items[i].Quantity += quantity
			ctx.PendingOrder.Items[i].TotalPrice = ctx.PendingOrder.Items[i].UnitPrice * float64(ctx.PendingOrder.Items[i].Quantity)
			ctx.PendingOrder.TotalAmount = ctx.GetPendingOrderTotal()
			return
		}
	}

	// Add new item
	ctx.PendingOrder.Items = append(ctx.PendingOrder.Items, item)
	ctx.PendingOrder.TotalAmount = ctx.GetPendingOrderTotal()
}

// ClearPendingOrder clears the pending order
func (ctx *ConversationContext) ClearPendingOrder() {
	ctx.PendingOrder = nil
}

// IsReadyToCreateOrder returns true if we have all info needed to create order
func (ctx *ConversationContext) IsReadyToCreateOrder() bool {
	if ctx.PendingOrder == nil || len(ctx.PendingOrder.Items) == 0 {
		return false
	}
	return ctx.PendingOrder.IsConfirmed &&
		ctx.PendingOrder.HasAddress &&
		ctx.PendingOrder.HasPhone &&
		ctx.PendingOrder.HasPaymentMethod
}
