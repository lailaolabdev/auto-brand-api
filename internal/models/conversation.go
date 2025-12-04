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
	StateNew            ConversationState = "new"             // Just started
	StateBrowsing       ConversationState = "browsing"        // Customer looking at products
	StateInquiry        ConversationState = "inquiry"         // Customer asking questions
	StateInterested     ConversationState = "interested"      // Customer shows interest
	StateCollectingInfo ConversationState = "collecting_info" // Collecting address/details
	StateOrderCreated   ConversationState = "order_created"   // Order created, awaiting payment
	StatePaymentSent    ConversationState = "payment_sent"    // Payment link sent
	StatePaid           ConversationState = "paid"            // Payment confirmed
	StateDelivering     ConversationState = "delivering"      // Being delivered
	StateCompleted      ConversationState = "completed"       // Delivered successfully
	StateCancelled      ConversationState = "cancelled"       // Customer cancelled
	StateAbandoned      ConversationState = "abandoned"       // No response for 24h+
)

// Conversation represents a chat conversation with a customer
type Conversation struct {
	ID      uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	UserID  uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"` // Brand owner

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
	LastMessageAt    *time.Time `json:"last_message_at,omitempty"`
	LastCustomerMsg  *time.Time `json:"last_customer_msg,omitempty"` // For detecting abandoned conversations
	FirstResponseAt  *time.Time `json:"first_response_at,omitempty"` // Response time tracking
	ConvertedToOrder bool       `gorm:"default:false" json:"converted_to_order"`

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
	Quantity       *int    `json:"quantity,omitempty"`
	DeliveryTime   *string `json:"delivery_time,omitempty"`
	PaymentMethod  *string `json:"payment_method,omitempty"` // "qr", "cod", "transfer"

	// Order details being collected
	OrderItems []ConversationOrderItem `json:"order_items,omitempty"`

	// Special notes
	Notes *string `json:"notes,omitempty"`

	// Last few messages for AI context
	RecentMessages []string `json:"recent_messages,omitempty"`
}

// ConversationOrderItem represents an item being ordered in conversation
type ConversationOrderItem struct {
	ProductID   uuid.UUID `json:"product_id"`
	ProductName string    `json:"product_name"`
	Quantity    int       `json:"quantity"`
	Price       float64   `json:"price"`
	Variant     *string   `json:"variant,omitempty"` // Size, color, etc.
}
