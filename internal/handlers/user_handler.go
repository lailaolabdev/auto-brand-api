package handlers

import (
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
)

// UserHandler handles user-related requests
type UserHandler struct{}

// NewUserHandler creates a new user handler
func NewUserHandler() *UserHandler {
	return &UserHandler{}
}

// GetMe returns the current user's context (user info, current brand, all brands)
func (h *UserHandler) GetMe(c *fiber.Ctx) error {
	log.Printf("🔵 [USER] GetMe - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [USER] GetMe - Failed to get user ID: %v", err)
		return err
	}

	db := database.GetDB()
	var user models.User

	// Get user with current brand and all brands preloaded
	// Note: Assets relation was removed - logos are now stored directly as logo_url in BrandProfile
	if err := db.Preload("CurrentBrand").
		Preload("BrandProfiles").
		First(&user, userID).Error; err != nil {
		log.Printf("🔴 [USER] GetMe - User not found: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	log.Printf("✅ [USER] GetMe - User: %s, Phone: %s, Brands: %d",
		user.ID, user.PhoneNumber, len(user.BrandProfiles))

	return c.JSON(fiber.Map{
		"user":          user,
		"current_brand": user.CurrentBrand,
		"brands":        user.BrandProfiles,
		"total_brands":  len(user.BrandProfiles),
	})
}
