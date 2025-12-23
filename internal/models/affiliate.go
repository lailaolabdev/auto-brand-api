package models

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// AffiliateStatus represents the status of an affiliate
type AffiliateStatus string

const (
	AffiliateStatusPending   AffiliateStatus = "pending"
	AffiliateStatusActive    AffiliateStatus = "active"
	AffiliateStatusSuspended AffiliateStatus = "suspended"
	AffiliateStatusRejected  AffiliateStatus = "rejected"
)

// AffiliateTier represents the performance tier
type AffiliateTier string

const (
	AffiliateTierStandard AffiliateTier = "standard"
	AffiliateTierSilver   AffiliateTier = "silver"
	AffiliateTierGold     AffiliateTier = "gold"
	AffiliateTierPlatinum AffiliateTier = "platinum"
)

// CommissionType represents how commission is calculated
type CommissionType string

const (
	CommissionTypePercentage CommissionType = "percentage"
	CommissionTypeFixed      CommissionType = "fixed"
)

// PaymentInfo stores payment details for affiliate payouts
type PaymentInfo map[string]interface{}

// Scan implements sql.Scanner interface
func (p *PaymentInfo) Scan(value interface{}) error {
	if value == nil {
		*p = make(PaymentInfo)
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}
	return json.Unmarshal(bytes, p)
}

// Value implements driver.Valuer interface
func (p PaymentInfo) Value() (driver.Value, error) {
	if p == nil {
		return json.Marshal(make(map[string]interface{}))
	}
	return json.Marshal(p)
}

// Affiliate represents an affiliate/referral partner
type Affiliate struct {
	ID      uuid.UUID  `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	BrandID uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	UserID  *uuid.UUID `gorm:"type:uuid;index" json:"user_id,omitempty"` // Optional: if affiliate has account
	
	// Affiliate Information
	Email string  `gorm:"type:varchar(255);not null" json:"email"`
	Name  string  `gorm:"type:varchar(255);not null" json:"name"`
	Phone *string `gorm:"type:varchar(50)" json:"phone,omitempty"`
	
	// Referral Code & Link
	ReferralCode string  `gorm:"type:varchar(50);not null;index" json:"referral_code"` // e.g., "NAENG10"
	ReferralLink *string `gorm:"type:text" json:"referral_link,omitempty"`
	
	// Commission Settings
	CommissionRate float64        `gorm:"type:decimal(5,2);not null;default:10.00" json:"commission_rate"` // 10.00 = 10%
	CommissionType CommissionType `gorm:"type:varchar(20);not null;default:'percentage'" json:"commission_type"`
	Tier           AffiliateTier  `gorm:"type:varchar(20);default:'standard'" json:"tier"`
	
	// Status & Approval
	Status            AffiliateStatus `gorm:"type:varchar(30);not null;default:'pending';index" json:"status"`
	ApprovedAt        *time.Time      `json:"approved_at,omitempty"`
	ApprovedBy        *uuid.UUID      `gorm:"type:uuid" json:"approved_by,omitempty"`
	SuspendedAt       *time.Time      `json:"suspended_at,omitempty"`
	SuspensionReason  *string         `gorm:"type:text" json:"suspension_reason,omitempty"`
	
	// Financial Tracking
	TotalEarned     float64 `gorm:"type:decimal(15,2);default:0.00" json:"total_earned"`
	TotalPaid       float64 `gorm:"type:decimal(15,2);default:0.00" json:"total_paid"`
	Balance         float64 `gorm:"type:decimal(15,2);default:0.00" json:"balance"`          // Approved but not paid
	PendingBalance  float64 `gorm:"type:decimal(15,2);default:0.00" json:"pending_balance"` // Not yet approved
	
	// Payout Settings
	MinimumPayout float64      `gorm:"type:decimal(10,2);default:50.00" json:"minimum_payout"`
	PaymentMethod *string      `gorm:"type:varchar(30)" json:"payment_method,omitempty"` // 'bank_transfer', 'bcel_onepay', 'qr_code', 'cash'
	PaymentInfo   *PaymentInfo `gorm:"type:jsonb" json:"payment_info,omitempty"`
	
	// Performance Metrics
	TotalClicks      int     `gorm:"default:0" json:"total_clicks"`
	TotalConversions int     `gorm:"default:0" json:"total_conversions"`
	TotalOrders      int     `gorm:"default:0" json:"total_orders"`
	ConversionRate   float64 `gorm:"type:decimal(5,2);default:0.00" json:"conversion_rate"` // %
	
	// Cookie/Tracking Settings
	AttributionWindowDays int `gorm:"default:30" json:"attribution_window_days"` // Cookie duration
	
	// Notes & Metadata
	Notes    *string         `gorm:"type:text" json:"notes,omitempty"`
	Metadata *PaymentInfo    `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"`
	
	// Timestamps
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	LastSaleAt *time.Time `json:"last_sale_at,omitempty"`
	
	// Relationships
	Brand       *BrandProfile           `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	User        *User                   `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Referrals   []Referral              `gorm:"foreignKey:AffiliateID" json:"referrals,omitempty"`
	Commissions []CommissionTransaction `gorm:"foreignKey:AffiliateID" json:"commissions,omitempty"`
}

// TableName specifies the table name
func (Affiliate) TableName() string {
	return "affiliates"
}

// CanWithdraw checks if affiliate can request payout
func (a *Affiliate) CanWithdraw() bool {
	return a.Status == AffiliateStatusActive && a.Balance >= a.MinimumPayout
}

// IsActive checks if affiliate is active
func (a *Affiliate) IsActive() bool {
	return a.Status == AffiliateStatusActive
}

// CalculateCommission calculates commission for an order
func (a *Affiliate) CalculateCommission(orderSubtotal float64) float64 {
	if a.CommissionType == CommissionTypePercentage {
		return orderSubtotal * (a.CommissionRate / 100.0)
	}
	return a.CommissionRate // Fixed amount
}

// Referral represents a customer referred by an affiliate
type Referral struct {
	ID          uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	AffiliateID uuid.UUID `gorm:"type:uuid;not null;index" json:"affiliate_id"`
	BrandID     uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	
	// Customer Information
	CustomerPlatformID string  `gorm:"type:varchar(255);not null;index" json:"customer_platform_id"` // Facebook user ID
	CustomerName       *string `gorm:"type:varchar(255)" json:"customer_name,omitempty"`
	CustomerPhone      *string `gorm:"type:varchar(50)" json:"customer_phone,omitempty"`
	CustomerEmail      *string `gorm:"type:varchar(255)" json:"customer_email,omitempty"`
	
	// Tracking Information
	ReferredAt     time.Time `gorm:"default:CURRENT_TIMESTAMP" json:"referred_at"`
	ReferralSource *string   `gorm:"type:varchar(50)" json:"referral_source,omitempty"` // 'facebook', 'instagram', 'tiktok', 'direct_link'
	ClickID        *string   `gorm:"type:varchar(100)" json:"click_id,omitempty"`
	IPAddress      *string   `gorm:"type:varchar(45)" json:"ip_address,omitempty"`
	UserAgent      *string   `gorm:"type:text" json:"user_agent,omitempty"`
	
	// Conversion Tracking
	FirstOrderID         *uuid.UUID `gorm:"type:uuid" json:"first_order_id,omitempty"`
	FirstOrderAt         *time.Time `json:"first_order_at,omitempty"`
	TotalOrders          int        `gorm:"default:0" json:"total_orders"`
	TotalOrderValue      float64    `gorm:"type:decimal(15,2);default:0.00" json:"total_order_value"`
	TotalCommissionEarned float64   `gorm:"type:decimal(15,2);default:0.00" json:"total_commission_earned"`
	
	// Status
	Status      string     `gorm:"type:varchar(30);default:'pending';index" json:"status"` // 'pending', 'converted', 'inactive'
	ConvertedAt *time.Time `json:"converted_at,omitempty"`
	
	// Cookie Expiration
	CookieExpiresAt time.Time `json:"cookie_expires_at"`
	
	// Timestamps
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	LastOrderAt *time.Time `json:"last_order_at,omitempty"`
	
	// Relationships
	Affiliate  *Affiliate    `gorm:"foreignKey:AffiliateID" json:"affiliate,omitempty"`
	Brand      *BrandProfile `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	FirstOrder *Order        `gorm:"foreignKey:FirstOrderID" json:"first_order,omitempty"`
}

// TableName specifies the table name
func (Referral) TableName() string {
	return "referrals"
}

// IsActive checks if referral is still active (within attribution window)
func (r *Referral) IsActive() bool {
	return time.Now().Before(r.CookieExpiresAt)
}

// HasConverted checks if customer has made a purchase
func (r *Referral) HasConverted() bool {
	return r.Status == "converted" && r.TotalOrders > 0
}

// CommissionTransactionType represents the type of commission transaction
type CommissionTransactionType string

const (
	CommissionTransactionEarned      CommissionTransactionType = "earned"
	CommissionTransactionApproved    CommissionTransactionType = "approved"
	CommissionTransactionPaid        CommissionTransactionType = "paid"
	CommissionTransactionRefunded    CommissionTransactionType = "refunded"
	CommissionTransactionClawedBack  CommissionTransactionType = "clawed_back"
	CommissionTransactionAdjusted    CommissionTransactionType = "adjusted"
)

// CommissionTransactionStatus represents the status
type CommissionTransactionStatus string

const (
	CommissionTransactionStatusPending     CommissionTransactionStatus = "pending"
	CommissionTransactionStatusApproved    CommissionTransactionStatus = "approved"
	CommissionTransactionStatusPaid        CommissionTransactionStatus = "paid"
	CommissionTransactionStatusCancelled   CommissionTransactionStatus = "cancelled"
	CommissionTransactionStatusClawedBack  CommissionTransactionStatus = "clawed_back"
)

// CommissionTransaction represents a commission event
type CommissionTransaction struct {
	ID          uuid.UUID  `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	AffiliateID uuid.UUID  `gorm:"type:uuid;not null;index" json:"affiliate_id"`
	BrandID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"brand_id"`
	ReferralID  *uuid.UUID `gorm:"type:uuid;index" json:"referral_id,omitempty"`
	OrderID     *uuid.UUID `gorm:"type:uuid;index" json:"order_id,omitempty"`
	
	// Transaction Details
	Type   CommissionTransactionType   `gorm:"type:varchar(30);not null;index" json:"type"`
	Amount float64                     `gorm:"type:decimal(15,2);not null" json:"amount"`
	
	// Commission Calculation Details
	RateApplied    *float64        `gorm:"type:decimal(5,2)" json:"rate_applied,omitempty"`
	CommissionType *CommissionType `gorm:"type:varchar(20)" json:"commission_type,omitempty"`
	OrderSubtotal  *float64        `gorm:"type:decimal(15,2)" json:"order_subtotal,omitempty"`
	
	// Status & Approval
	Status      CommissionTransactionStatus `gorm:"type:varchar(30);not null;default:'pending';index" json:"status"`
	ApprovedAt  *time.Time                  `json:"approved_at,omitempty"`
	ApprovedBy  *uuid.UUID                  `gorm:"type:uuid" json:"approved_by,omitempty"`
	PaidAt      *time.Time                  `json:"paid_at,omitempty"`
	PaidBy      *uuid.UUID                  `gorm:"type:uuid" json:"paid_by,omitempty"`
	CancelledAt *time.Time                  `json:"cancelled_at,omitempty"`
	
	// Payment Details
	PaymentMethod    *string `gorm:"type:varchar(30)" json:"payment_method,omitempty"`
	PaymentReference *string `gorm:"type:varchar(255)" json:"payment_reference,omitempty"`
	PaymentProofURL  *string `gorm:"type:varchar(500)" json:"payment_proof_url,omitempty"`
	
	// Notes
	Notes              *string `gorm:"type:text" json:"notes,omitempty"`
	CancellationReason *string `gorm:"type:text" json:"cancellation_reason,omitempty"`
	
	// Timestamp
	CreatedAt time.Time `json:"created_at"`
	
	// Relationships
	Affiliate *Affiliate    `gorm:"foreignKey:AffiliateID" json:"affiliate,omitempty"`
	Brand     *BrandProfile `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	Referral  *Referral     `gorm:"foreignKey:ReferralID" json:"referral,omitempty"`
	Order     *Order        `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

// TableName specifies the table name
func (CommissionTransaction) TableName() string {
	return "commission_transactions"
}

// AffiliateClick represents a click on an affiliate link
type AffiliateClick struct {
	ID          uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	AffiliateID uuid.UUID `gorm:"type:uuid;not null;index" json:"affiliate_id"`
	BrandID     uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	
	// Click Details
	ClickID      string `gorm:"type:varchar(100);unique;not null;index" json:"click_id"`
	ReferralCode string `gorm:"type:varchar(50);not null" json:"referral_code"`
	
	// Visitor Information
	IPAddress   *string `gorm:"type:varchar(45)" json:"ip_address,omitempty"`
	UserAgent   *string `gorm:"type:text" json:"user_agent,omitempty"`
	ReferrerURL *string `gorm:"type:text" json:"referrer_url,omitempty"`
	LandingPage *string `gorm:"type:text" json:"landing_page,omitempty"`
	
	// Device/Browser Info
	DeviceType *string `gorm:"type:varchar(20)" json:"device_type,omitempty"` // 'mobile', 'tablet', 'desktop'
	Browser    *string `gorm:"type:varchar(50)" json:"browser,omitempty"`
	OS         *string `gorm:"type:varchar(50)" json:"os,omitempty"`
	Country    *string `gorm:"type:varchar(2)" json:"country,omitempty"` // ISO country code
	
	// Conversion Tracking
	Converted      bool       `gorm:"default:false;index" json:"converted"`
	ConversionID   *uuid.UUID `gorm:"type:uuid" json:"conversion_id,omitempty"`
	ConvertedAt    *time.Time `json:"converted_at,omitempty"`
	
	// Timestamp
	ClickedAt time.Time `gorm:"default:CURRENT_TIMESTAMP;index" json:"clicked_at"`
	
	// Relationships
	Affiliate  *Affiliate    `gorm:"foreignKey:AffiliateID" json:"affiliate,omitempty"`
	Brand      *BrandProfile `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	Conversion *Referral     `gorm:"foreignKey:ConversionID" json:"conversion,omitempty"`
}

// TableName specifies the table name
func (AffiliateClick) TableName() string {
	return "affiliate_clicks"
}

// PayoutStatus represents payout request status
type PayoutStatus string

const (
	PayoutStatusPending    PayoutStatus = "pending"
	PayoutStatusApproved   PayoutStatus = "approved"
	PayoutStatusProcessing PayoutStatus = "processing"
	PayoutStatusCompleted  PayoutStatus = "completed"
	PayoutStatusRejected   PayoutStatus = "rejected"
	PayoutStatusCancelled  PayoutStatus = "cancelled"
)

// AffiliatePayout represents a payout request
type AffiliatePayout struct {
	ID            uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	AffiliateID   uuid.UUID `gorm:"type:uuid;not null;index" json:"affiliate_id"`
	BrandID       uuid.UUID `gorm:"type:uuid;not null;index" json:"brand_id"`
	PayoutNumber  string    `gorm:"type:varchar(50);unique;not null;index" json:"payout_number"` // e.g., "PAY-2025-001"
	
	// Payout Details
	Amount   float64 `gorm:"type:decimal(15,2);not null" json:"amount"`
	Currency string  `gorm:"type:varchar(10);default:'LAK'" json:"currency"`
	
	// Status & Workflow
	Status          PayoutStatus `gorm:"type:varchar(30);not null;default:'pending';index" json:"status"`
	RequestedAt     time.Time    `gorm:"default:CURRENT_TIMESTAMP" json:"requested_at"`
	ApprovedAt      *time.Time   `json:"approved_at,omitempty"`
	ApprovedBy      *uuid.UUID   `gorm:"type:uuid" json:"approved_by,omitempty"`
	ProcessedAt     *time.Time   `json:"processed_at,omitempty"`
	CompletedAt     *time.Time   `json:"completed_at,omitempty"`
	RejectedAt      *time.Time   `json:"rejected_at,omitempty"`
	RejectionReason *string      `gorm:"type:text" json:"rejection_reason,omitempty"`
	
	// Payment Details
	PaymentMethod   string       `gorm:"type:varchar(30);not null" json:"payment_method"`
	PaymentInfo     *PaymentInfo `gorm:"type:jsonb" json:"payment_info,omitempty"`
	PaymentReference *string     `gorm:"type:varchar(255)" json:"payment_reference,omitempty"`
	PaymentProofURL *string      `gorm:"type:varchar(500)" json:"payment_proof_url,omitempty"`
	
	// Transaction References
	CommissionTransactionIDs []uuid.UUID `gorm:"type:uuid[]" json:"commission_transaction_ids,omitempty"`
	
	// Notes
	Notes *string `gorm:"type:text" json:"notes,omitempty"`
	
	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	
	// Relationships
	Affiliate *Affiliate    `gorm:"foreignKey:AffiliateID" json:"affiliate,omitempty"`
	Brand     *BrandProfile `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
}

// TableName specifies the table name
func (AffiliatePayout) TableName() string {
	return "affiliate_payouts"
}

// ==================== DTOs ====================

// CreateAffiliateRequest is the DTO for creating an affiliate
type CreateAffiliateRequest struct {
	Email                 string         `json:"email" binding:"required,email"`
	Name                  string         `json:"name" binding:"required,min=2,max=255"`
	Phone                 *string        `json:"phone"`
	ReferralCode          string         `json:"referral_code" binding:"required,min=3,max=50"`
	CommissionRate        float64        `json:"commission_rate" binding:"required,min=0,max=100"`
	CommissionType        CommissionType `json:"commission_type" binding:"required,oneof=percentage fixed"`
	Tier                  AffiliateTier  `json:"tier" binding:"omitempty,oneof=standard silver gold platinum"`
	AttributionWindowDays int            `json:"attribution_window_days" binding:"omitempty,min=1,max=365"`
	MinimumPayout         float64        `json:"minimum_payout" binding:"omitempty,min=0"`
	PaymentMethod         *string        `json:"payment_method"`
	PaymentInfo           *PaymentInfo   `json:"payment_info"`
	Notes                 *string        `json:"notes"`
}

// UpdateAffiliateRequest is the DTO for updating an affiliate
type UpdateAffiliateRequest struct {
	Name                  *string         `json:"name" binding:"omitempty,min=2,max=255"`
	Phone                 *string         `json:"phone"`
	CommissionRate        *float64        `json:"commission_rate" binding:"omitempty,min=0,max=100"`
	CommissionType        *CommissionType `json:"commission_type" binding:"omitempty,oneof=percentage fixed"`
	Tier                  *AffiliateTier  `json:"tier" binding:"omitempty,oneof=standard silver gold platinum"`
	Status                *AffiliateStatus `json:"status" binding:"omitempty,oneof=pending active suspended rejected"`
	SuspensionReason      *string         `json:"suspension_reason"`
	AttributionWindowDays *int            `json:"attribution_window_days" binding:"omitempty,min=1,max=365"`
	MinimumPayout         *float64        `json:"minimum_payout" binding:"omitempty,min=0"`
	PaymentMethod         *string         `json:"payment_method"`
	PaymentInfo           *PaymentInfo    `json:"payment_info"`
	Notes                 *string         `json:"notes"`
}

// RequestPayoutRequest is the DTO for requesting a payout
type RequestPayoutRequest struct {
	Amount          float64      `json:"amount" binding:"required,min=1"`
	PaymentMethod   string       `json:"payment_method" binding:"required"`
	PaymentInfo     *PaymentInfo `json:"payment_info" binding:"required"`
	Notes           *string      `json:"notes"`
}

// ApprovePayoutRequest is the DTO for approving a payout
type ApprovePayoutRequest struct {
	PaymentReference *string `json:"payment_reference"`
	PaymentProofURL  *string `json:"payment_proof_url"`
	Notes            *string `json:"notes"`
}

// AffiliateSummary is a lightweight version for list responses
type AffiliateSummary struct {
	ID               uuid.UUID       `json:"id"`
	Name             string          `json:"name"`
	Email            string          `json:"email"`
	ReferralCode     string          `json:"referral_code"`
	CommissionRate   float64         `json:"commission_rate"`
	CommissionType   CommissionType  `json:"commission_type"`
	Tier             AffiliateTier   `json:"tier"`
	Status           AffiliateStatus `json:"status"`
	Balance          float64         `json:"balance"`
	PendingBalance   float64         `json:"pending_balance"`
	TotalEarned      float64         `json:"total_earned"`
	TotalPaid        float64         `json:"total_paid"`
	TotalOrders      int             `json:"total_orders"`
	TotalClicks      int             `json:"total_clicks"`
	TotalConversions int             `json:"total_conversions"`
	ConversionRate   float64         `json:"conversion_rate"`
	CreatedAt        time.Time       `json:"created_at"`
	LastSaleAt       *time.Time      `json:"last_sale_at,omitempty"`
}

