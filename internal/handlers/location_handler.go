package handlers

import (
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// LocationHandler handles location-related requests
type LocationHandler struct{}

// NewLocationHandler creates a new location handler
func NewLocationHandler() *LocationHandler {
	return &LocationHandler{}
}

// ListLocations returns all locations for a brand
// GET /api/v1/brands/:brand_id/locations
func (h *LocationHandler) ListLocations(c *fiber.Ctx) error {
	log.Printf("🔵 [LOCATION] ListLocations - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [LOCATION] ListLocations - Failed to get user ID: %v", err)
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		log.Printf("🔴 [LOCATION] ListLocations - Invalid brand_id: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	log.Printf("🔵 [LOCATION] ListLocations - User: %s, Brand: %s", userID, brandID)

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		log.Printf("🔴 [LOCATION] ListLocations - Brand not found or unauthorized")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get all locations for the brand
	var locations []models.Location
	if err := db.Where("brand_id = ?", brandID).
		Order("is_primary DESC, name ASC").
		Find(&locations).Error; err != nil {
		log.Printf("🔴 [LOCATION] ListLocations - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch locations",
		})
	}

	log.Printf("✅ [LOCATION] ListLocations - Found %d locations for brand: %s", len(locations), brandID)

	return c.JSON(fiber.Map{
		"locations": locations,
		"count":     len(locations),
	})
}

// GetLocation returns a specific location by ID
// GET /api/v1/brands/:brand_id/locations/:id
func (h *LocationHandler) GetLocation(c *fiber.Ctx) error {
	log.Printf("🔵 [LOCATION] GetLocation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	locationID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	log.Printf("🔵 [LOCATION] GetLocation - User: %s, Brand: %s, Location: %s", userID, brandID, locationID)

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get the location
	var location models.Location
	if err := db.Where("id = ? AND brand_id = ?", locationID, brandID).First(&location).Error; err != nil {
		log.Printf("🔴 [LOCATION] GetLocation - Location not found")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	// Get inventory statistics for this location
	var stats struct {
		TotalProducts     int64
		TotalStockValue   float64
		LowStockProducts  int64
		OutOfStockProducts int64
	}

	db.Model(&models.Inventory{}).
		Where("location_id = ?", locationID).
		Count(&stats.TotalProducts)

	db.Model(&models.Inventory{}).
		Select("COALESCE(SUM(quantity_available * COALESCE(unit_cost, 0)), 0)").
		Where("location_id = ?", locationID).
		Scan(&stats.TotalStockValue)

	db.Model(&models.Inventory{}).
		Where("location_id = ? AND quantity_available <= reorder_point", locationID).
		Count(&stats.LowStockProducts)

	db.Model(&models.Inventory{}).
		Where("location_id = ? AND quantity_available = 0", locationID).
		Count(&stats.OutOfStockProducts)

	log.Printf("✅ [LOCATION] GetLocation - Location found: %s", location.Name)

	return c.JSON(fiber.Map{
		"location": location,
		"stats": fiber.Map{
			"total_products":      stats.TotalProducts,
			"total_stock_value":   stats.TotalStockValue,
			"low_stock_products":  stats.LowStockProducts,
			"out_of_stock_products": stats.OutOfStockProducts,
		},
	})
}

// CreateLocation creates a new location
// POST /api/v1/brands/:brand_id/locations
func (h *LocationHandler) CreateLocation(c *fiber.Ctx) error {
	log.Printf("🔵 [LOCATION] CreateLocation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	log.Printf("🔵 [LOCATION] CreateLocation - User: %s, Brand: %s", userID, brandID)

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Parse request body
	var req models.CreateLocationRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [LOCATION] CreateLocation - Invalid request body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// If setting as primary, unset other primary locations
	if req.IsPrimary {
		db.Model(&models.Location{}).
			Where("brand_id = ? AND is_primary = true", brandID).
			Update("is_primary", false)
	}

	// If this is the first location, make it primary automatically
	var locationCount int64
	db.Model(&models.Location{}).Where("brand_id = ?", brandID).Count(&locationCount)
	if locationCount == 0 {
		req.IsPrimary = true
	}

	// Set default country if not provided
	if req.Country == "" {
		req.Country = "LA"
	}

	// Create location
	location := models.Location{
		BrandID:           brandID,
		Name:              req.Name,
		Code:              req.Code,
		Type:              req.Type,
		Address:           req.Address,
		City:              req.City,
		Province:          req.Province,
		PostalCode:        req.PostalCode,
		Country:           req.Country,
		Phone:             req.Phone,
		Email:             req.Email,
		Latitude:          req.Latitude,
		Longitude:         req.Longitude,
		IsPrimary:         req.IsPrimary,
		IsActive:          req.IsActive,
		AllowOnlineOrders: req.AllowOnlineOrders,
		AllowPickup:       req.AllowPickup,
		AllowDelivery:     req.AllowDelivery,
		OperatingHours:    req.OperatingHours,
	}

	if err := db.Create(&location).Error; err != nil {
		log.Printf("🔴 [LOCATION] CreateLocation - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create location",
		})
	}

	log.Printf("✅ [LOCATION] CreateLocation - Location created: %s (%s)", location.Name, location.ID)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"location": location,
	})
}

// UpdateLocation updates a location
// PUT /api/v1/brands/:brand_id/locations/:id
func (h *LocationHandler) UpdateLocation(c *fiber.Ctx) error {
	log.Printf("🔵 [LOCATION] UpdateLocation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	locationID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	log.Printf("🔵 [LOCATION] UpdateLocation - User: %s, Brand: %s, Location: %s", userID, brandID, locationID)

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get existing location
	var location models.Location
	if err := db.Where("id = ? AND brand_id = ?", locationID, brandID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	// Parse request body
	var req models.UpdateLocationRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Update fields if provided
	if req.Name != nil {
		location.Name = *req.Name
	}
	if req.Code != nil {
		location.Code = *req.Code
	}
	if req.Type != nil {
		location.Type = *req.Type
	}
	if req.Address != nil {
		location.Address = req.Address
	}
	if req.City != nil {
		location.City = req.City
	}
	if req.Province != nil {
		location.Province = req.Province
	}
	if req.PostalCode != nil {
		location.PostalCode = req.PostalCode
	}
	if req.Country != nil {
		location.Country = *req.Country
	}
	if req.Phone != nil {
		location.Phone = req.Phone
	}
	if req.Email != nil {
		location.Email = req.Email
	}
	if req.Latitude != nil {
		location.Latitude = req.Latitude
	}
	if req.Longitude != nil {
		location.Longitude = req.Longitude
	}
	if req.IsActive != nil {
		location.IsActive = *req.IsActive
	}
	if req.AllowOnlineOrders != nil {
		location.AllowOnlineOrders = *req.AllowOnlineOrders
	}
	if req.AllowPickup != nil {
		location.AllowPickup = *req.AllowPickup
	}
	if req.AllowDelivery != nil {
		location.AllowDelivery = *req.AllowDelivery
	}
	if req.OperatingHours != nil {
		location.OperatingHours = *req.OperatingHours
	}

	// Save updates
	if err := db.Save(&location).Error; err != nil {
		log.Printf("🔴 [LOCATION] UpdateLocation - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update location",
		})
	}

	log.Printf("✅ [LOCATION] UpdateLocation - Location updated: %s", location.Name)

	return c.JSON(fiber.Map{
		"location": location,
	})
}

// DeleteLocation deletes a location
// DELETE /api/v1/brands/:brand_id/locations/:id
func (h *LocationHandler) DeleteLocation(c *fiber.Ctx) error {
	log.Printf("🔵 [LOCATION] DeleteLocation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	locationID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	log.Printf("🔵 [LOCATION] DeleteLocation - User: %s, Brand: %s, Location: %s", userID, brandID, locationID)

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get the location
	var location models.Location
	if err := db.Where("id = ? AND brand_id = ?", locationID, brandID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	// Prevent deleting primary location if it's the only one
	if location.IsPrimary {
		var locationCount int64
		db.Model(&models.Location{}).Where("brand_id = ?", brandID).Count(&locationCount)
		if locationCount == 1 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Cannot delete the only location for this brand",
			})
		}
	}

	// Check if location has inventory
	var inventoryCount int64
	db.Model(&models.Inventory{}).Where("location_id = ?", locationID).Count(&inventoryCount)
	if inventoryCount > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot delete location with existing inventory. Please transfer stock first.",
		})
	}

	// Delete the location
	if err := db.Delete(&location).Error; err != nil {
		log.Printf("🔴 [LOCATION] DeleteLocation - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete location",
		})
	}

	log.Printf("✅ [LOCATION] DeleteLocation - Location deleted: %s", locationID)

	return c.JSON(fiber.Map{
		"message": "Location deleted successfully",
	})
}

// SetPrimaryLocation sets a location as primary
// PATCH /api/v1/brands/:brand_id/locations/:id/primary
func (h *LocationHandler) SetPrimaryLocation(c *fiber.Ctx) error {
	log.Printf("🔵 [LOCATION] SetPrimaryLocation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	locationID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	log.Printf("🔵 [LOCATION] SetPrimaryLocation - User: %s, Brand: %s, Location: %s", userID, brandID, locationID)

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get the location
	var location models.Location
	if err := db.Where("id = ? AND brand_id = ?", locationID, brandID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	// Use transaction to ensure atomicity
	tx := db.Begin()

	// Unset all other primary locations for this brand
	if err := tx.Model(&models.Location{}).
		Where("brand_id = ? AND id != ?", brandID, locationID).
		Update("is_primary", false).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update locations",
		})
	}

	// Set this location as primary
	location.IsPrimary = true
	if err := tx.Save(&location).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to set primary location",
		})
	}

	tx.Commit()

	log.Printf("✅ [LOCATION] SetPrimaryLocation - Location set as primary: %s", location.Name)

	return c.JSON(fiber.Map{
		"location": location,
		"message":  "Location set as primary successfully",
	})
}

