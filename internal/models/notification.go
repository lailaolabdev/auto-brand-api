package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// NotificationType represents the type of notification
type NotificationType string

const (
	// Social Platform Notifications
	NotificationTypeChatMessage NotificationType = "chat_message" // New message from customer (Messenger/DM)
	NotificationTypeComment     NotificationType = "comment"      // New comment on post

	// Auto-Order Notifications
	NotificationTypeAutoOrder NotificationType = "auto_order" // System auto-created an order

	// Business Notifications
	NotificationTypeOrder        NotificationType = "order"        // Manual order, status change
	NotificationTypePayment      NotificationType = "payment"      // Payment success, failed, refund
	NotificationTypeChat         NotificationType = "chat"         // Escalation, human takeover needed
	NotificationTypeContent      NotificationType = "content"      // Content plan complete, post published
	NotificationTypeSystem       NotificationType = "system"       // Account alerts, subscription expiring
	NotificationTypeMarketing    NotificationType = "marketing"    // Marketing notifications
	NotificationTypeDelivery     NotificationType = "delivery"     // Delivery updates
	NotificationTypeSubscription NotificationType = "subscription" // Subscription updates
)

// NotificationPriority represents the priority level
type NotificationPriority string

const (
	NotificationPriorityHigh   NotificationPriority = "high"   // Orders, payments
	NotificationPriorityNormal NotificationPriority = "normal" // Chat, content
	NotificationPriorityLow    NotificationPriority = "low"    // Marketing, system
)

// Notification represents a notification in the user's inbox
type Notification struct {
	ID        uuid.UUID            `gorm:"type:uuid;primaryKey" json:"id"`
	UserID    uuid.UUID            `gorm:"type:uuid;not null;index" json:"user_id"`
	BrandID   *uuid.UUID           `gorm:"type:uuid;index" json:"brand_id,omitempty"` // Optional, for brand-specific notifications
	Type      NotificationType     `gorm:"type:varchar(50);not null;index" json:"type"`
	Priority  NotificationPriority `gorm:"type:varchar(20);default:'normal'" json:"priority"`
	Title     string               `gorm:"type:varchar(255);not null" json:"title"`
	Body      string               `gorm:"type:text" json:"body"`
	ImageURL  *string              `gorm:"type:text" json:"image_url,omitempty"` // Optional notification image
	Data      datatypes.JSON       `gorm:"type:jsonb" json:"data,omitempty"`     // Deep link, order_id, etc.
	IsRead    bool                 `gorm:"default:false;index" json:"is_read"`
	ReadAt    *time.Time           `json:"read_at,omitempty"`
	IsSent    bool                 `gorm:"default:false" json:"is_sent"` // Push sent successfully
	SentAt    *time.Time           `json:"sent_at,omitempty"`
	FailedAt  *time.Time           `json:"failed_at,omitempty"` // When push failed
	ErrorMsg  *string              `gorm:"type:text" json:"error_msg,omitempty"`
	ExpiresAt *time.Time           `json:"expires_at,omitempty"` // Auto-delete after this time
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at"`

	// Relationships
	User  User          `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
	Brand *BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
}

// BeforeCreate generates UUID before creating
func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}

// TableName overrides table name
func (Notification) TableName() string {
	return "notifications"
}

// MarkAsRead marks the notification as read
func (n *Notification) MarkAsRead(db *gorm.DB) error {
	now := time.Now().UTC()
	n.IsRead = true
	n.ReadAt = &now
	return db.Model(n).Updates(map[string]interface{}{
		"is_read": true,
		"read_at": now,
	}).Error
}

// MarkAsSent marks the notification as sent (push delivered)
func (n *Notification) MarkAsSent(db *gorm.DB) error {
	now := time.Now().UTC()
	n.IsSent = true
	n.SentAt = &now
	return db.Model(n).Updates(map[string]interface{}{
		"is_sent": true,
		"sent_at": now,
	}).Error
}

// MarkAsFailed marks the notification push as failed
func (n *Notification) MarkAsFailed(db *gorm.DB, errMsg string) error {
	now := time.Now().UTC()
	n.FailedAt = &now
	n.ErrorMsg = &errMsg
	return db.Model(n).Updates(map[string]interface{}{
		"failed_at": now,
		"error_msg": errMsg,
	}).Error
}

// NotificationData is a helper struct for common notification data fields
type NotificationData struct {
	DeepLink       string `json:"deep_link,omitempty"`       // e.g., "/orders/uuid"
	OrderID        string `json:"order_id,omitempty"`        // Order UUID
	PaymentID      string `json:"payment_id,omitempty"`      // Payment UUID
	ConversationID string `json:"conversation_id,omitempty"` // Conversation UUID
	ContentPlanID  string `json:"content_plan_id,omitempty"` // Content plan UUID
	PostID         string `json:"post_id,omitempty"`         // Post UUID
	Action         string `json:"action,omitempty"`          // "view_order", "reply_message", etc.
	ActionText     string `json:"action_text,omitempty"`     // "View Order", "Reply", etc.
	Extra          string `json:"extra,omitempty"`           // Any extra data
}
