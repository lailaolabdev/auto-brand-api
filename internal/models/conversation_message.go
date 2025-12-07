package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// MessageSender represents who sent the message
type MessageSender string

const (
	SenderCustomer MessageSender = "customer"
	SenderAI       MessageSender = "ai"
	SenderHuman    MessageSender = "human" // Manual intervention by brand owner
)

// MessageType represents the type of message
type MessageType string

const (
	TypeText       MessageType = "text"
	TypeImage      MessageType = "image"
	TypeProduct    MessageType = "product"     // Product card
	TypePayment    MessageType = "payment"     // Payment link/QR
	TypeTracking   MessageType = "tracking"    // Delivery tracking
	TypeQuickReply MessageType = "quick_reply" // Quick reply buttons
	TypeLocation   MessageType = "location"    // Location/address
)

// CustomerIntent represents AI-detected customer intent
type CustomerIntent string

const (
	IntentGreeting        CustomerIntent = "greeting"         // Hello, hi
	IntentPriceInquiry    CustomerIntent = "price_inquiry"    // How much?
	IntentProductInquiry  CustomerIntent = "product_inquiry"  // Tell me about this
	IntentVariantInquiry  CustomerIntent = "variant_inquiry"  // Do you have size M?
	IntentStockInquiry    CustomerIntent = "stock_inquiry"    // Is this available?
	IntentDeliveryInquiry CustomerIntent = "delivery_inquiry" // Can you deliver today?
	IntentLocationInquiry CustomerIntent = "location_inquiry" // Where is your shop?
	IntentOrderIntent     CustomerIntent = "order_intent"     // I want to order
	IntentAddressProvide  CustomerIntent = "address_provide"  // Here's my address
	IntentPaymentConfirm  CustomerIntent = "payment_confirm"  // I've paid
	IntentTrackingInquiry CustomerIntent = "tracking_inquiry" // Where is my order?
	IntentComplaint       CustomerIntent = "complaint"        // Problem with order
	IntentThanks          CustomerIntent = "thanks"           // Thank you
	IntentCancel          CustomerIntent = "cancel"           // Cancel order
	IntentUnknown         CustomerIntent = "unknown"          // Can't determine
)

// ConversationMessage represents a single message in a conversation
type ConversationMessage struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	ConversationID uuid.UUID `gorm:"type:uuid;not null;index" json:"conversation_id"`

	// Message Content
	Sender   MessageSender `gorm:"type:varchar(20);not null" json:"sender"`
	Type     MessageType   `gorm:"type:varchar(20);default:'text'" json:"type"`
	Content  string        `gorm:"type:text;not null" json:"content"`
	MediaURL *string       `gorm:"type:varchar(500)" json:"media_url,omitempty"` // For images

	// Platform Message IDs (for tracking)
	PlatformMessageID *string `gorm:"type:varchar(255);index" json:"platform_message_id,omitempty"`
	ReplyToMessageID  *string `gorm:"type:varchar(255)" json:"reply_to_message_id,omitempty"`

	// AI Analysis (only for customer messages)
	DetectedIntent    *CustomerIntent `gorm:"type:varchar(50)" json:"detected_intent,omitempty"`
	IntentConfidence  *float64        `json:"intent_confidence,omitempty"`                    // 0-1 confidence score
	ExtractedEntities datatypes.JSON  `gorm:"type:jsonb" json:"extracted_entities,omitempty"` // Products, quantities, etc.
	DetectedLanguage  *string         `gorm:"type:varchar(10)" json:"detected_language,omitempty"`
	SentimentScore    *float64        `json:"sentiment_score,omitempty"` // -1 to 1 (negative to positive)

	// Product Reference (if discussing a specific product)
	ProductID *uuid.UUID `gorm:"type:uuid" json:"product_id,omitempty"`

	// Quick Replies / Buttons (for AI responses)
	QuickReplies datatypes.JSON `gorm:"type:jsonb" json:"quick_replies,omitempty"`

	// Delivery Status
	DeliveryStatus *string    `gorm:"type:varchar(20)" json:"delivery_status,omitempty"` // sent, delivered, read, failed
	DeliveredAt    *time.Time `json:"delivered_at,omitempty"`
	ReadAt         *time.Time `json:"read_at,omitempty"`
	ReadBy         *string    `gorm:"type:varchar(20)" json:"read_by,omitempty"` // customer, brand, ai
	FailedReason   *string    `gorm:"type:text" json:"failed_reason,omitempty"`
	IsRead         bool       `gorm:"default:false" json:"is_read"` // Quick check if message is read

	// AI Generation Metadata
	AIModel          *string `gorm:"type:varchar(50)" json:"ai_model,omitempty"`
	AIPromptTokens   *int    `json:"ai_prompt_tokens,omitempty"`
	AIResponseTokens *int    `json:"ai_response_tokens,omitempty"`
	AILatencyMs      *int    `json:"ai_latency_ms,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Conversation Conversation `gorm:"foreignKey:ConversationID" json:"conversation,omitempty"`
	Product      *Product     `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// BeforeCreate hook to generate UUID
func (m *ConversationMessage) BeforeCreate(tx *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	return nil
}

// QuickReplyOption represents a quick reply button
type QuickReplyOption struct {
	Title   string `json:"title"`          // Button text
	Payload string `json:"payload"`        // Value sent when clicked
	Type    string `json:"type,omitempty"` // "text", "phone", "location"
}

// ExtractedEntities represents entities extracted from customer message
type ExtractedEntities struct {
	Products    []ExtractedProduct `json:"products,omitempty"`
	Quantity    *int               `json:"quantity,omitempty"`
	PhoneNumber *string            `json:"phone_number,omitempty"`
	Address     *string            `json:"address,omitempty"`
	Size        *string            `json:"size,omitempty"`
	Color       *string            `json:"color,omitempty"`
	Date        *string            `json:"date,omitempty"`
	Time        *string            `json:"time,omitempty"`
	Price       *float64           `json:"price,omitempty"`
}

// ExtractedProduct represents a product mentioned in customer message
type ExtractedProduct struct {
	ProductID  uuid.UUID `json:"product_id"`
	Name       string    `json:"name"`
	Confidence float64   `json:"confidence"` // How confident AI is this is the right product
}
