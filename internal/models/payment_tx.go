package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PaymentStatus represents the status of a payment transaction
type PaymentStatus string

const (
	PaymentStatusPending    PaymentStatus = "pending"    // Payment created, waiting for user action
	PaymentStatusProcessing PaymentStatus = "processing" // Payment is being processed
	PaymentStatusPaid       PaymentStatus = "paid"       // Payment successful
	PaymentStatusFailed     PaymentStatus = "failed"     // Payment failed
	PaymentStatusExpired    PaymentStatus = "expired"    // Payment link expired
	PaymentStatusCancelled  PaymentStatus = "cancelled"  // Payment cancelled by user
	PaymentStatusRefunded   PaymentStatus = "refunded"   // Payment refunded
	PaymentStatusPartial    PaymentStatus = "partial"    // Partially refunded
)

// PaymentProvider represents supported payment providers
type PaymentProvider string

const (
	PaymentProviderPhapay       PaymentProvider = "phapay"        // Phapay (Laos)
	PaymentProviderBCELOnePay   PaymentProvider = "bcel_onepay"   // BCEL OnePay (Laos)
	PaymentProviderPromptPay    PaymentProvider = "promptpay"     // PromptPay (Thailand)
	PaymentProviderStripe       PaymentProvider = "stripe"        // Stripe (International)
	PaymentProviderCOD          PaymentProvider = "cod"           // Cash on Delivery
	PaymentProviderBankTransfer PaymentProvider = "bank_transfer" // Manual bank transfer
)

// PaymentTx represents a payment transaction
type PaymentTx struct {
	ID      uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	BrandID uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	OrderID uuid.UUID `gorm:"type:uuid;not null;index" json:"order_id"`
	UserID  uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"` // Brand owner who initiated

	// Payment Reference
	TransactionRef string `gorm:"type:varchar(100);uniqueIndex" json:"transaction_ref"` // Our internal reference
	ProviderRef    string `gorm:"type:varchar(255);index" json:"provider_ref"`          // Provider's transaction ID

	// Provider Details
	Provider     PaymentProvider `gorm:"type:varchar(30);not null" json:"provider"`
	ProviderTxID string          `gorm:"type:varchar(255)" json:"provider_tx_id,omitempty"`   // Provider's transaction ID
	ProviderData datatypes.JSON  `gorm:"type:jsonb" json:"provider_data,omitempty"`           // Raw response from provider
	InvoiceID    string          `gorm:"type:varchar(255);index" json:"invoice_id,omitempty"` // Phapay invoice ID
	PaymentURL   string          `gorm:"type:varchar(500)" json:"payment_url,omitempty"`      // Payment link for customer
	QRCodeURL    string          `gorm:"type:varchar(500)" json:"qr_code_url,omitempty"`      // QR code image URL if applicable
	QRCodeData   string          `gorm:"type:text" json:"qr_code_data,omitempty"`             // Raw QR code data

	// Amount Details
	Amount           float64 `gorm:"type:decimal(12,2);not null" json:"amount"`
	Currency         string  `gorm:"type:varchar(10);default:'LAK'" json:"currency"`
	ExchangeRate     float64 `gorm:"type:decimal(10,4);default:1.0" json:"exchange_rate,omitempty"`
	SettlementAmount float64 `gorm:"type:decimal(12,2)" json:"settlement_amount,omitempty"` // Amount in settlement currency
	Fee              float64 `gorm:"type:decimal(10,2);default:0" json:"fee"`               // Transaction fee charged

	// Status
	Status        PaymentStatus `gorm:"type:varchar(30);default:'pending';index" json:"status"`
	StatusMessage string        `gorm:"type:varchar(500)" json:"status_message,omitempty"`
	ErrorCode     string        `gorm:"type:varchar(50)" json:"error_code,omitempty"`
	ErrorMessage  string        `gorm:"type:text" json:"error_message,omitempty"`

	// Timestamps
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`          // When payment link expires
	PaidAt            *time.Time `json:"paid_at,omitempty"`             // When payment was confirmed
	RefundedAt        *time.Time `json:"refunded_at,omitempty"`         // When refund was processed
	SettledAt         *time.Time `json:"settled_at,omitempty"`          // When funds were settled
	CancelledAt       *time.Time `json:"cancelled_at,omitempty"`        // When payment was cancelled
	WebhookReceivedAt *time.Time `json:"webhook_received_at,omitempty"` // Last webhook timestamp

	// Refund Details
	RefundAmount float64 `gorm:"type:decimal(12,2);default:0" json:"refund_amount,omitempty"`
	RefundRef    string  `gorm:"type:varchar(255)" json:"refund_ref,omitempty"`
	RefundReason string  `gorm:"type:text" json:"refund_reason,omitempty"`

	// Customer Details (for payment records)
	CustomerName  string `gorm:"type:varchar(255)" json:"customer_name,omitempty"`
	CustomerPhone string `gorm:"type:varchar(50)" json:"customer_phone,omitempty"`
	CustomerEmail string `gorm:"type:varchar(255)" json:"customer_email,omitempty"`

	// Metadata
	Description string         `gorm:"type:text" json:"description,omitempty"`
	Notes       string         `gorm:"type:text" json:"notes,omitempty"`
	Metadata    datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`

	// Request/Response Logs (for debugging)
	RequestPayload  datatypes.JSON `gorm:"type:jsonb" json:"request_payload,omitempty"`
	ResponsePayload datatypes.JSON `gorm:"type:jsonb" json:"response_payload,omitempty"`
	WebhookPayload  datatypes.JSON `gorm:"type:jsonb" json:"webhook_payload,omitempty"`

	// Audit
	IPAddress string    `gorm:"type:varchar(50)" json:"ip_address,omitempty"`
	UserAgent string    `gorm:"type:text" json:"user_agent,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Brand BrandProfile `gorm:"foreignKey:BrandID;constraint:OnDelete:CASCADE" json:"brand,omitempty"`
	Order Order        `gorm:"foreignKey:OrderID;constraint:OnDelete:CASCADE" json:"order,omitempty"`
}

// BeforeCreate hook to generate UUID and transaction reference
func (p *PaymentTx) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.TransactionRef == "" {
		p.TransactionRef = generateTransactionRef()
	}
	return nil
}

// TableName overrides table name
func (PaymentTx) TableName() string {
	return "payment_txs"
}

// generateTransactionRef generates a unique transaction reference
func generateTransactionRef() string {
	now := time.Now()
	// Format: PAY-YYYYMMDD-HHMMSS-XXXX
	randomSuffix := uuid.New().String()[:8]
	return now.Format("PAY-20060102-150405-") + randomSuffix
}

// IsPending checks if payment is still pending
func (p *PaymentTx) IsPending() bool {
	return p.Status == PaymentStatusPending || p.Status == PaymentStatusProcessing
}

// IsSuccessful checks if payment was successful
func (p *PaymentTx) IsSuccessful() bool {
	return p.Status == PaymentStatusPaid
}

// IsFailed checks if payment failed
func (p *PaymentTx) IsFailed() bool {
	return p.Status == PaymentStatusFailed || p.Status == PaymentStatusExpired || p.Status == PaymentStatusCancelled
}

// CanRefund checks if payment can be refunded
func (p *PaymentTx) CanRefund() bool {
	return p.Status == PaymentStatusPaid && p.RefundAmount < p.Amount
}

// PaymentTxSummary is a simplified view of payment transaction
type PaymentTxSummary struct {
	ID             uuid.UUID       `json:"id"`
	TransactionRef string          `json:"transaction_ref"`
	Provider       PaymentProvider `json:"provider"`
	Amount         float64         `json:"amount"`
	Currency       string          `json:"currency"`
	Status         PaymentStatus   `json:"status"`
	PaymentURL     string          `json:"payment_url,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	PaidAt         *time.Time      `json:"paid_at,omitempty"`
}

// ToSummary converts a payment to summary
func (p *PaymentTx) ToSummary() PaymentTxSummary {
	return PaymentTxSummary{
		ID:             p.ID,
		TransactionRef: p.TransactionRef,
		Provider:       p.Provider,
		Amount:         p.Amount,
		Currency:       p.Currency,
		Status:         p.Status,
		PaymentURL:     p.PaymentURL,
		CreatedAt:      p.CreatedAt,
		PaidAt:         p.PaidAt,
	}
}
