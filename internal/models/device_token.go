package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DevicePlatform represents the platform of a device
type DevicePlatform string

const (
	DevicePlatformIOS     DevicePlatform = "ios"
	DevicePlatformAndroid DevicePlatform = "android"
	DevicePlatformWeb     DevicePlatform = "web"
)

// DeviceToken stores FCM registration tokens for push notifications
type DeviceToken struct {
	ID         uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	UserID     uuid.UUID      `gorm:"type:uuid;not null;index" json:"user_id"`
	DeviceID   string         `gorm:"type:varchar(255);not null;uniqueIndex" json:"device_id"` // Unique device identifier
	FCMToken   string         `gorm:"type:text;not null" json:"fcm_token"`                     // Firebase Cloud Messaging token
	Platform   DevicePlatform `gorm:"type:varchar(20);not null" json:"platform"`               // ios, android, web
	DeviceName *string        `gorm:"type:varchar(255)" json:"device_name,omitempty"`          // e.g., "iPhone 15 Pro", "Samsung S24"
	AppVersion *string        `gorm:"type:varchar(50)" json:"app_version,omitempty"`           // e.g., "1.0.0"
	OSVersion  *string        `gorm:"type:varchar(50)" json:"os_version,omitempty"`            // e.g., "iOS 17.0", "Android 14"
	IsActive   bool           `gorm:"default:true" json:"is_active"`                           // For disabling without deleting
	LastUsedAt time.Time      `json:"last_used_at"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`

	// Relationships
	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

// BeforeCreate generates UUID before creating
func (d *DeviceToken) BeforeCreate(tx *gorm.DB) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	if d.LastUsedAt.IsZero() {
		d.LastUsedAt = time.Now().UTC()
	}
	return nil
}

// TableName overrides table name
func (DeviceToken) TableName() string {
	return "device_tokens"
}

// Touch updates the last_used_at timestamp
func (d *DeviceToken) Touch(db *gorm.DB) error {
	d.LastUsedAt = time.Now().UTC()
	return db.Model(d).Update("last_used_at", d.LastUsedAt).Error
}
