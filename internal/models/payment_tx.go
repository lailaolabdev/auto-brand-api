package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PaymentTx represents a payment transaction via Phajay
type PaymentTx struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID         uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	PhajayInvoiceID string    `gorm:"unique" json:"phajay_invoice_id"`
	Amount          float64   `gorm:"not null" json:"amount"`
	Status          string    `gorm:"not null;default:'pending'" json:"status"` // pending, paid, failed, refunded
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
}

// BeforeCreate hook to generate UUID
func (p *PaymentTx) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

// TableName overrides table name
func (PaymentTx) TableName() string {
	return "payment_txs"
}

