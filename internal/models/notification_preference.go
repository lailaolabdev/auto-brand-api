package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationPreference stores user preferences for notifications
type NotificationPreference struct {
	ID     uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	UserID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex" json:"user_id"`

	// === Social Platform Notifications (from Facebook/Instagram/TikTok) ===
	// Note: These are IN-APP notifications. Social platforms also send their own push.
	// Users may want to disable these if they already get Facebook/TikTok notifications.
	ChatMessageNotifications bool `gorm:"default:false" json:"chat_message_notifications"` // Messenger/DM messages (default OFF - FB already notifies)
	CommentNotifications     bool `gorm:"default:false" json:"comment_notifications"`      // Post comments (default OFF - FB already notifies)

	// === Auto-Order Notifications (IMPORTANT - default ON) ===
	AutoOrderNotifications bool `gorm:"default:true" json:"auto_order_notifications"` // When system auto-creates order

	// === Business Notifications ===
	OrderNotifications     bool `gorm:"default:true" json:"order_notifications"`      // Manual orders, status changes
	PaymentNotifications   bool `gorm:"default:true" json:"payment_notifications"`    // Payments, refunds
	ChatNotifications      bool `gorm:"default:true" json:"chat_notifications"`       // Escalations, human takeover requests
	ContentNotifications   bool `gorm:"default:true" json:"content_notifications"`    // Content plan complete, posts scheduled
	SystemNotifications    bool `gorm:"default:true" json:"system_notifications"`     // Account alerts, token expiry
	MarketingNotifications bool `gorm:"default:false" json:"marketing_notifications"` // Promotional, tips

	// === Notification Channels ===
	PushEnabled  bool `gorm:"default:true" json:"push_enabled"`   // Master push switch
	EmailEnabled bool `gorm:"default:false" json:"email_enabled"` // Email notifications
	SMSEnabled   bool `gorm:"default:false" json:"sms_enabled"`   // SMS notifications

	// === Quiet Hours ===
	QuietHoursEnabled  bool    `gorm:"default:false" json:"quiet_hours_enabled"`     // Enable quiet hours
	QuietHoursStart    *string `gorm:"type:varchar(10)" json:"quiet_hours_start"`    // e.g., "22:00"
	QuietHoursEnd      *string `gorm:"type:varchar(10)" json:"quiet_hours_end"`      // e.g., "08:00"
	QuietHoursTimezone *string `gorm:"type:varchar(50)" json:"quiet_hours_timezone"` // e.g., "Asia/Vientiane"

	// === Settings ===
	Language  string    `gorm:"type:varchar(10);default:'lo'" json:"language"` // Notification language (lo, th, en)
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

// BeforeCreate generates UUID before creating
func (p *NotificationPreference) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

// TableName overrides table name
func (NotificationPreference) TableName() string {
	return "notification_preferences"
}

// ShouldNotify checks if user should receive notification of given type
func (p *NotificationPreference) ShouldNotify(notificationType NotificationType) bool {
	if !p.PushEnabled {
		return false
	}

	switch notificationType {
	// Social platform notifications (from Facebook/Instagram/TikTok)
	case NotificationTypeChatMessage:
		return p.ChatMessageNotifications
	case NotificationTypeComment:
		return p.CommentNotifications

	// Auto-order notifications (IMPORTANT)
	case NotificationTypeAutoOrder:
		return p.AutoOrderNotifications

	// Business notifications
	case NotificationTypeOrder, NotificationTypeDelivery:
		return p.OrderNotifications
	case NotificationTypePayment:
		return p.PaymentNotifications
	case NotificationTypeChat: // Escalation, human takeover
		return p.ChatNotifications
	case NotificationTypeContent:
		return p.ContentNotifications
	case NotificationTypeSystem, NotificationTypeSubscription:
		return p.SystemNotifications
	case NotificationTypeMarketing:
		return p.MarketingNotifications
	default:
		return true // Default allow unknown types
	}
}

// IsQuietHours checks if current time is within quiet hours
func (p *NotificationPreference) IsQuietHours(currentTime time.Time) bool {
	if !p.QuietHoursEnabled || p.QuietHoursStart == nil || p.QuietHoursEnd == nil {
		return false
	}

	// Parse timezone
	var loc *time.Location
	var err error
	if p.QuietHoursTimezone != nil && *p.QuietHoursTimezone != "" {
		loc, err = time.LoadLocation(*p.QuietHoursTimezone)
		if err != nil {
			loc = time.UTC
		}
	} else {
		loc = time.UTC
	}

	// Convert current time to user's timezone
	localTime := currentTime.In(loc)
	currentHourMin := localTime.Format("15:04")

	startTime := *p.QuietHoursStart
	endTime := *p.QuietHoursEnd

	// Handle overnight quiet hours (e.g., 22:00 - 08:00)
	if startTime > endTime {
		// If current time is after start OR before end, it's quiet hours
		return currentHourMin >= startTime || currentHourMin < endTime
	}

	// Regular quiet hours (e.g., 12:00 - 14:00)
	return currentHourMin >= startTime && currentHourMin < endTime
}

// GetOrCreatePreference gets or creates notification preferences for a user
func GetOrCreatePreference(db *gorm.DB, userID uuid.UUID) (*NotificationPreference, error) {
	var pref NotificationPreference
	err := db.Where("user_id = ?", userID).First(&pref).Error
	if err == gorm.ErrRecordNotFound {
		// Create default preferences
		// Note: Social platform notifications (chat_message, comment) are OFF by default
		// because Facebook/TikTok already sends push notifications for these.
		// Only auto_order is ON by default since that's unique to our system.
		pref = NotificationPreference{
			UserID: userID,

			// Social platform - OFF by default (FB/TikTok already notifies)
			ChatMessageNotifications: false,
			CommentNotifications:     false,

			// Auto-order - ON by default (important!)
			AutoOrderNotifications: true,

			// Business notifications - ON by default
			OrderNotifications:     true,
			PaymentNotifications:   true,
			ChatNotifications:      true, // Escalations, human takeover
			ContentNotifications:   true,
			SystemNotifications:    true,
			MarketingNotifications: false,

			// Channels
			PushEnabled:       true,
			EmailEnabled:      false,
			SMSEnabled:        false,
			QuietHoursEnabled: false,
			Language:          "lo", // Default to Lao
		}
		if err := db.Create(&pref).Error; err != nil {
			return nil, err
		}
		return &pref, nil
	}
	if err != nil {
		return nil, err
	}
	return &pref, nil
}
