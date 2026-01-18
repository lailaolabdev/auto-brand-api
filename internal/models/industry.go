package models

import (
	"time"
)

// Industry represents a business industry category for brands
type Industry struct {
	ID          string    `json:"id" gorm:"primaryKey"`
	Emoji       string    `json:"emoji"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Keywords    []string  `json:"keywords,omitempty" gorm:"type:text[];serializer:json"`
	SortOrder   int       `json:"sort_order" gorm:"default:0"`
	IsActive    bool      `json:"is_active" gorm:"default:true"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Industry) TableName() string {
	return "industries"
}

// BrandTone represents the communication tone/voice for brands
type BrandTone struct {
	ID          string    `json:"id" gorm:"primaryKey"`
	Emoji       string    `json:"emoji"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Examples    []string  `json:"examples,omitempty" gorm:"type:text[];serializer:json"`
	SortOrder   int       `json:"sort_order" gorm:"default:0"`
	IsActive    bool      `json:"is_active" gorm:"default:true"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (BrandTone) TableName() string {
	return "brand_tones"
}
