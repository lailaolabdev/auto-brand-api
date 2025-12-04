package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationPreference stores user preferences for notifications
type NotificationPreference struct {
	ID                     uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	UserID                 uuid.UUID `gorm:"type:uuid;not null;uniqueIndex" json:"user_id"`
	OrderNotifications     bool      `gorm:"default:true" json:"order_notifications"`       // New orders, status changes
	PaymentNotifications   bool      `gorm:"default:true" json:"payment_notifications"`     // Payments, refunds
	ChatNotifications      bool      `gorm:"default:true" json:"chat_notifications"`        // New messages, escalations
	ContentNotifications   bool      `gorm:"default:true" json:"content_notifications"`     // Content plan complete, posts
	SystemNotifications    bool      `gorm:"default:true" json:"system_notifications"`      // Account alerts
	MarketingNotifications bool      `gorm:"default:false" json:"marketing_notifications"`  // Promotional, tips
	PushEnabled            bool      `gorm:"default:true" json:"push_enabled"`              // Master push switch
	EmailEnabled           bool      `gorm:"default:false" json:"email_enabled"`            // Email notifications
	SMSEnabled             bool      `gorm:"default:false" json:"sms_enabled"`              // SMS notifications
	QuietHoursEnabled      bool      `gorm:"default:false" json:"quiet_hours_enabled"`      // Enable quiet hours
	QuietHoursStart        *string   `gorm:"type:varchar(10)" json:"quiet_hours_start"`     // e.g., "22:00"
	QuietHoursEnd          *string   `gorm:"type:varchar(10)" json:"quiet_hours_end"`       // e.g., "08:00"
	QuietHoursTimezone     *string   `gorm:"type:varchar(50)" json:"quiet_hours_timezone"`  // e.g., "Asia/Vientiane"
	Language               string    `gorm:"type:varchar(10);default:'en'" json:"language"` // Notification language
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`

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
	case NotificationTypeOrder, NotificationTypeDelivery:
		return p.OrderNotifications
	case NotificationTypePayment:
		return p.PaymentNotifications
	case NotificationTypeChat:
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
		pref = NotificationPreference{
			UserID:                 userID,
			OrderNotifications:     true,
			PaymentNotifications:   true,
			ChatNotifications:      true,
			ContentNotifications:   true,
			SystemNotifications:    true,
			MarketingNotifications: false,
			PushEnabled:            true,
			EmailEnabled:           false,
			SMSEnabled:             false,
			QuietHoursEnabled:      false,
			Language:               "en",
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
