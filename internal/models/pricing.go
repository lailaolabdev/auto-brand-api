package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Currency represents supported currencies
type Currency string

const (
	CurrencyLAK Currency = "LAK" // Lao Kip (default)
	CurrencyTHB Currency = "THB" // Thai Baht
	CurrencyUSD Currency = "USD" // US Dollar
)

// ContentPlanPricing represents pricing for content plan packages
type ContentPlanPricing struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	
	// Duration identifier
	DurationID   string `gorm:"type:varchar(50);not null;index" json:"duration_id"` // "3_days", "7_days", "1_month"
	DurationDays int    `gorm:"not null" json:"duration_days"`
	DurationName string `gorm:"type:varchar(100);not null" json:"duration_name"` // "3 Days", "1 Week", "1 Month"
	
	// Frequency identifier
	FrequencyID   string `gorm:"type:varchar(50);not null;index" json:"frequency_id"` // "light", "medium", "heavy"
	PostsPerDay   int    `gorm:"not null" json:"posts_per_day"`
	FrequencyName string `gorm:"type:varchar(100);not null" json:"frequency_name"` // "Light", "Medium", "Heavy"
	
	// Pricing
	Price       float64  `gorm:"not null" json:"price"`
	Currency    Currency `gorm:"type:varchar(10);not null;default:'LAK'" json:"currency"`
	IsFreeTriel bool     `gorm:"default:false" json:"is_free_triel"`
	
	// Display
	IsPopular   bool `gorm:"default:false" json:"is_popular"`
	IsActive    bool `gorm:"default:true" json:"is_active"`
	SortOrder   int  `gorm:"default:0" json:"sort_order"`
	
	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BeforeCreate generates UUID before creating
func (p *ContentPlanPricing) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

// GetFormattedPrice returns price with currency symbol
func (p *ContentPlanPricing) GetFormattedPrice() string {
	if p.IsFreeTriel {
		return "FREE"
	}
	
	switch p.Currency {
	case CurrencyLAK:
		return formatLAK(p.Price)
	case CurrencyTHB:
		return formatTHB(p.Price)
	case CurrencyUSD:
		return formatUSD(p.Price)
	default:
		return formatLAK(p.Price)
	}
}

// formatLAK formats price in Lao Kip (no decimals, comma separator)
func formatLAK(price float64) string {
	// LAK typically shown without decimals
	return addCommas(int64(price)) + " ₭"
}

// formatTHB formats price in Thai Baht
func formatTHB(price float64) string {
	return "฿" + addCommas(int64(price))
}

// formatUSD formats price in US Dollars
func formatUSD(price float64) string {
	return "$" + formatDecimal(price)
}

// addCommas adds thousand separators (Western style: 1,000,000)
func addCommas(n int64) string {
	if n == 0 {
		return "0"
	}
	
	negative := n < 0
	if negative {
		n = -n
	}
	
	// Convert number to string first
	numStr := ""
	for n > 0 {
		numStr = string('0'+n%10) + numStr
		n /= 10
	}
	
	// Add commas every 3 digits from the right
	result := ""
	for i, c := range numStr {
		if i > 0 && (len(numStr)-i)%3 == 0 {
			result += ","
		}
		result += string(c)
	}
	
	if negative {
		return "-" + result
	}
	return result
}

// formatDecimal formats with 2 decimal places
func formatDecimal(price float64) string {
	intPart := int64(price)
	decPart := int64((price - float64(intPart)) * 100)
	
	if decPart == 0 {
		return addCommas(intPart)
	}
	
	decStr := ""
	if decPart < 10 {
		decStr = "0" + string('0'+decPart)
	} else {
		decStr = string('0'+decPart/10) + string('0'+decPart%10)
	}
	
	return addCommas(intPart) + "." + decStr
}

// CalculateTotalPosts returns total posts for this pricing option
func (p *ContentPlanPricing) CalculateTotalPosts() int {
	return p.DurationDays * p.PostsPerDay
}

