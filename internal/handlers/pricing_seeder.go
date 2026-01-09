package handlers

import (
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"gorm.io/gorm"
)

// SeedDefaultPricing seeds the default content plan pricing in LAK (Lao Kip)
// Pricing in LAK (approximate conversions: 1 USD ≈ 20,000 LAK, 1 THB ≈ 550 LAK)
func SeedDefaultPricing(db *gorm.DB) error {
	log.Println("📦 [PRICING] Seeding default pricing data (LAK)...")

	// Define default pricing
	defaultPricing := []models.ContentPlanPricing{
		// === 1 Day (QUICK TEST - FREE) ===
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 0, Currency: models.CurrencyLAK, IsFreeTriel: true, SortOrder: 0},
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 0, Currency: models.CurrencyLAK, IsFreeTriel: true, SortOrder: 0},
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 0, Currency: models.CurrencyLAK, IsFreeTriel: true, SortOrder: 0},

		// === 3 Days (FREE TRIAL) ===
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 0, Currency: models.CurrencyLAK, IsFreeTriel: true, SortOrder: 1},
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 0, Currency: models.CurrencyLAK, IsFreeTriel: true, SortOrder: 1},
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 0, Currency: models.CurrencyLAK, IsFreeTriel: true, SortOrder: 1},

		// === 1 Week ===
		// Light: ~$10 = 200,000 LAK
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 200000, Currency: models.CurrencyLAK, IsFreeTriel: false, SortOrder: 2},
		// Medium: ~$15 = 300,000 LAK (Popular)
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 300000, Currency: models.CurrencyLAK, IsFreeTriel: false, IsPopular: true, SortOrder: 2},
		// Heavy: ~$20 = 400,000 LAK
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 400000, Currency: models.CurrencyLAK, IsFreeTriel: false, SortOrder: 2},

		// === 1 Month ===
		// Light: ~$30 = 600,000 LAK
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 600000, Currency: models.CurrencyLAK, IsFreeTriel: false, SortOrder: 3},
		// Medium: ~$50 = 1,000,000 LAK
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 1000000, Currency: models.CurrencyLAK, IsFreeTriel: false, SortOrder: 3},
		// Heavy: ~$70 = 1,400,000 LAK
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 1400000, Currency: models.CurrencyLAK, IsFreeTriel: false, SortOrder: 3},
	}

	// Seed each pricing
	for _, pricing := range defaultPricing {
		// Check if exists
		var existing models.ContentPlanPricing
		result := db.Where("duration_id = ? AND frequency_id = ? AND currency = ?", 
			pricing.DurationID, pricing.FrequencyID, pricing.Currency).First(&existing)
		
		if result.Error == gorm.ErrRecordNotFound {
			// Create new
			if err := db.Create(&pricing).Error; err != nil {
				log.Printf("⚠️ [PRICING] Failed to create pricing %s-%s: %v", pricing.DurationID, pricing.FrequencyID, err)
				continue
			}
			log.Printf("✅ [PRICING] Created: %s × %s = %s", pricing.DurationName, pricing.FrequencyName, pricing.GetFormattedPrice())
		} else {
			// Update existing
			existing.Price = pricing.Price
			existing.IsFreeTriel = pricing.IsFreeTriel
			existing.IsPopular = pricing.IsPopular
			existing.SortOrder = pricing.SortOrder
			existing.IsActive = true
			if err := db.Save(&existing).Error; err != nil {
				log.Printf("⚠️ [PRICING] Failed to update pricing %s-%s: %v", pricing.DurationID, pricing.FrequencyID, err)
			}
		}
	}

	log.Println("✅ [PRICING] Default pricing seeded successfully")
	return nil
}

// SeedTHBPricing seeds Thai Baht pricing (for future use)
func SeedTHBPricing(db *gorm.DB) error {
	log.Println("📦 [PRICING] Seeding THB pricing data...")

	thbPricing := []models.ContentPlanPricing{
		// 1 Day (QUICK TEST - FREE)
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 0, Currency: models.CurrencyTHB, IsFreeTriel: true, SortOrder: 0},
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 0, Currency: models.CurrencyTHB, IsFreeTriel: true, SortOrder: 0},
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 0, Currency: models.CurrencyTHB, IsFreeTriel: true, SortOrder: 0},

		// 3 Days (FREE)
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 0, Currency: models.CurrencyTHB, IsFreeTriel: true, SortOrder: 1},
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 0, Currency: models.CurrencyTHB, IsFreeTriel: true, SortOrder: 1},
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 0, Currency: models.CurrencyTHB, IsFreeTriel: true, SortOrder: 1},

		// 1 Week
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 350, Currency: models.CurrencyTHB, IsFreeTriel: false, SortOrder: 2},
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 550, Currency: models.CurrencyTHB, IsFreeTriel: false, IsPopular: true, SortOrder: 2},
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 700, Currency: models.CurrencyTHB, IsFreeTriel: false, SortOrder: 2},

		// 1 Month
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 1100, Currency: models.CurrencyTHB, IsFreeTriel: false, SortOrder: 3},
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 1800, Currency: models.CurrencyTHB, IsFreeTriel: false, SortOrder: 3},
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 2500, Currency: models.CurrencyTHB, IsFreeTriel: false, SortOrder: 3},
	}

	for _, pricing := range thbPricing {
		var existing models.ContentPlanPricing
		result := db.Where("duration_id = ? AND frequency_id = ? AND currency = ?", 
			pricing.DurationID, pricing.FrequencyID, pricing.Currency).First(&existing)
		
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&pricing).Error; err != nil {
				continue
			}
		}
	}

	log.Println("✅ [PRICING] THB pricing seeded")
	return nil
}

// SeedUSDPricing seeds USD pricing (for future use)
func SeedUSDPricing(db *gorm.DB) error {
	log.Println("📦 [PRICING] Seeding USD pricing data...")

	usdPricing := []models.ContentPlanPricing{
		// 1 Day (QUICK TEST - FREE)
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 0, Currency: models.CurrencyUSD, IsFreeTriel: true, SortOrder: 0},
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 0, Currency: models.CurrencyUSD, IsFreeTriel: true, SortOrder: 0},
		{DurationID: "1_day", DurationDays: 1, DurationName: "1 Day", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 0, Currency: models.CurrencyUSD, IsFreeTriel: true, SortOrder: 0},

		// 3 Days (FREE)
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 0, Currency: models.CurrencyUSD, IsFreeTriel: true, SortOrder: 1},
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 0, Currency: models.CurrencyUSD, IsFreeTriel: true, SortOrder: 1},
		{DurationID: "3_days", DurationDays: 3, DurationName: "3 Days", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 0, Currency: models.CurrencyUSD, IsFreeTriel: true, SortOrder: 1},

		// 1 Week
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 9.99, Currency: models.CurrencyUSD, IsFreeTriel: false, SortOrder: 2},
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 14.99, Currency: models.CurrencyUSD, IsFreeTriel: false, IsPopular: true, SortOrder: 2},
		{DurationID: "7_days", DurationDays: 7, DurationName: "1 Week", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 19.99, Currency: models.CurrencyUSD, IsFreeTriel: false, SortOrder: 2},

		// 1 Month
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "light", PostsPerDay: 1, FrequencyName: "Light", Price: 29.99, Currency: models.CurrencyUSD, IsFreeTriel: false, SortOrder: 3},
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "medium", PostsPerDay: 2, FrequencyName: "Medium", Price: 49.99, Currency: models.CurrencyUSD, IsFreeTriel: false, SortOrder: 3},
		{DurationID: "1_month", DurationDays: 30, DurationName: "1 Month", FrequencyID: "heavy", PostsPerDay: 3, FrequencyName: "Heavy", Price: 69.99, Currency: models.CurrencyUSD, IsFreeTriel: false, SortOrder: 3},
	}

	for _, pricing := range usdPricing {
		var existing models.ContentPlanPricing
		result := db.Where("duration_id = ? AND frequency_id = ? AND currency = ?", 
			pricing.DurationID, pricing.FrequencyID, pricing.Currency).First(&existing)
		
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&pricing).Error; err != nil {
				continue
			}
		}
	}

	log.Println("✅ [PRICING] USD pricing seeded")
	return nil
}

