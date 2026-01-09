package handlers

import (
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
)

// PricingHandler handles pricing-related requests
type PricingHandler struct{}

// NewPricingHandler creates a new PricingHandler
func NewPricingHandler() *PricingHandler {
	return &PricingHandler{}
}

// DurationOption represents a duration option for the frontend
type DurationOption struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Days     int    `json:"days"`
	IsFree   bool   `json:"is_free"`
	SortOrder int   `json:"sort_order"`
}

// FrequencyOption represents a frequency option for the frontend
type FrequencyOption struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	PostsPerDay int      `json:"posts_per_day"`
	PostingTimes []string `json:"posting_times"`
	IsPopular   bool     `json:"is_popular"`
}

// PricingMatrix represents the pricing matrix for frontend
type PricingMatrix struct {
	DurationID  string  `json:"duration_id"`
	FrequencyID string  `json:"frequency_id"`
	Price       float64 `json:"price"`
	PriceFormatted string `json:"price_formatted"`
	TotalPosts  int     `json:"total_posts"`
	IsFree      bool    `json:"is_free"`
	IsPopular   bool    `json:"is_popular"`
}

// GetContentPlanPricingResponse is the response for content plan pricing
type GetContentPlanPricingResponse struct {
	Currency    string           `json:"currency"`
	CurrencySymbol string        `json:"currency_symbol"`
	Durations   []DurationOption  `json:"durations"`
	Frequencies []FrequencyOption `json:"frequencies"`
	Pricing     []PricingMatrix   `json:"pricing"`
}

// GetContentPlanPricing returns all pricing options for content plans
// GET /api/v1/content-plans/pricing
func (h *PricingHandler) GetContentPlanPricing(c *fiber.Ctx) error {
	db := database.GetDB()

	// Get currency from query param (default: LAK)
	currency := c.Query("currency", "LAK")
	
	var pricingList []models.ContentPlanPricing
	if err := db.Where("is_active = ? AND currency = ?", true, currency).
		Order("sort_order ASC, duration_days ASC, posts_per_day ASC").
		Find(&pricingList).Error; err != nil {
		log.Printf("🔴 [PRICING] Failed to fetch pricing: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch pricing",
		})
	}

	// If no pricing found, seed default and retry
	if len(pricingList) == 0 {
		log.Println("📦 [PRICING] No pricing found, seeding defaults...")
		if err := SeedDefaultPricing(db); err != nil {
			log.Printf("⚠️ [PRICING] Failed to seed pricing: %v", err)
		}
		
		// Retry fetch
		if err := db.Where("is_active = ? AND currency = ?", true, currency).
			Order("sort_order ASC, duration_days ASC, posts_per_day ASC").
			Find(&pricingList).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to fetch pricing",
			})
		}
	}

	// Build response
	durationsMap := make(map[string]DurationOption)
	frequenciesMap := make(map[string]FrequencyOption)
	var pricingMatrix []PricingMatrix

	for _, p := range pricingList {
		// Add duration if not exists
		if _, exists := durationsMap[p.DurationID]; !exists {
			durationsMap[p.DurationID] = DurationOption{
				ID:       p.DurationID,
				Label:    p.DurationName,
				Days:     p.DurationDays,
				IsFree:   p.IsFreeTriel,
				SortOrder: p.SortOrder,
			}
		}

		// Add frequency if not exists
		if _, exists := frequenciesMap[p.FrequencyID]; !exists {
			frequenciesMap[p.FrequencyID] = FrequencyOption{
				ID:          p.FrequencyID,
				Name:        p.FrequencyName,
				PostsPerDay: p.PostsPerDay,
				PostingTimes: getPostingTimes(p.FrequencyID),
				IsPopular:   p.FrequencyID == "medium",
			}
		}

		// Add to pricing matrix
		pricingMatrix = append(pricingMatrix, PricingMatrix{
			DurationID:     p.DurationID,
			FrequencyID:    p.FrequencyID,
			Price:          p.Price,
			PriceFormatted: p.GetFormattedPrice(),
			TotalPosts:     p.CalculateTotalPosts(),
			IsFree:         p.IsFreeTriel,
			IsPopular:      p.IsPopular,
		})
	}

	// Convert maps to slices (sorted)
	var durations []DurationOption
	for _, d := range durationsMap {
		durations = append(durations, d)
	}
	
	var frequencies []FrequencyOption
	// Order: light, medium, heavy
	freqOrder := []string{"light", "medium", "heavy"}
	for _, fid := range freqOrder {
		if f, exists := frequenciesMap[fid]; exists {
			frequencies = append(frequencies, f)
		}
	}

	// Sort durations by sort_order
	sortDurations(durations)

	// Get currency symbol
	currencySymbol := "₭"
	switch currency {
	case "THB":
		currencySymbol = "฿"
	case "USD":
		currencySymbol = "$"
	}

	return c.JSON(GetContentPlanPricingResponse{
		Currency:       currency,
		CurrencySymbol: currencySymbol,
		Durations:      durations,
		Frequencies:    frequencies,
		Pricing:        pricingMatrix,
	})
}

// getPostingTimes returns best posting times for each frequency
func getPostingTimes(frequencyID string) []string {
	switch frequencyID {
	case "light":
		return []string{"19:00"} // 7 PM - peak engagement
	case "medium":
		return []string{"09:00", "19:00"} // 9 AM + 7 PM
	case "heavy":
		return []string{"09:00", "13:00", "19:00"} // 9 AM + 1 PM + 7 PM
	default:
		return []string{"19:00"}
	}
}

// sortDurations sorts duration options by sort_order
func sortDurations(durations []DurationOption) {
	for i := 0; i < len(durations)-1; i++ {
		for j := i + 1; j < len(durations); j++ {
			if durations[i].SortOrder > durations[j].SortOrder {
				durations[i], durations[j] = durations[j], durations[i]
			}
		}
	}
}

