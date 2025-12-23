package handlers

import (
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// InventoryHandler handles inventory-related requests
type InventoryHandler struct{}

// NewInventoryHandler creates a new inventory handler
func NewInventoryHandler() *InventoryHandler {
	return &InventoryHandler{}
}

// ListInventory returns inventory for a location
// GET /api/v1/locations/:location_id/inventory
func (h *InventoryHandler) ListInventory(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] ListInventory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	locationID, err := uuid.Parse(c.Params("location_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	db := database.GetDB()

	// Verify location belongs to user's brand
	var location models.Location
	if err := db.Preload("Brand").Where("id = ?", locationID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	if location.Brand.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Get inventory with product details
	var inventory []models.Inventory
	query := db.Where("location_id = ?", locationID).
		Preload("Product").
		Preload("Location")

	// Filter options
	if lowStockOnly := c.Query("low_stock"); lowStockOnly == "true" {
		query = query.Where("quantity_available <= reorder_point")
	}
	if outOfStockOnly := c.Query("out_of_stock"); outOfStockOnly == "true" {
		query = query.Where("quantity_available = 0")
	}

	// Sorting
	sortBy := c.Query("sort_by", "product_id")
	order := c.Query("order", "asc")
	query = query.Order(sortBy + " " + order)

	if err := query.Find(&inventory).Error; err != nil {
		log.Printf("🔴 [INVENTORY] ListInventory - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch inventory",
		})
	}

	// Build response with product details
	type InventoryResponse struct {
		models.Inventory
		ProductName  string  `json:"product_name"`
		ProductSKU   *string `json:"product_sku,omitempty"`
		ProductImage *string `json:"product_image,omitempty"`
		TotalValue   float64 `json:"total_value"`
	}

	var response []InventoryResponse
	for _, inv := range inventory {
		totalValue := 0.0
		if inv.UnitCost != nil {
			totalValue = float64(inv.QuantityAvailable) * *inv.UnitCost
		}

		var productName string
		var productSKU *string
		var productImage *string

		if inv.Product != nil {
			productName = inv.Product.GetDisplayName()
			productSKU = inv.Product.SKU
			productImage = inv.Product.ImageURL
		}

		response = append(response, InventoryResponse{
			Inventory:    inv,
			ProductName:  productName,
			ProductSKU:   productSKU,
			ProductImage: productImage,
			TotalValue:   totalValue,
		})
	}

	log.Printf("✅ [INVENTORY] ListInventory - Found %d items for location: %s", len(response), locationID)

	return c.JSON(fiber.Map{
		"inventory": response,
		"count":     len(response),
		"location":  location,
	})
}

// GetInventoryItem returns inventory for a specific product at a location
// GET /api/v1/locations/:location_id/inventory/:product_id
func (h *InventoryHandler) GetInventoryItem(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] GetInventoryItem - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	locationID, err := uuid.Parse(c.Params("location_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	productID, err := uuid.Parse(c.Params("product_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product_id format",
		})
	}

	db := database.GetDB()

	// Verify location belongs to user's brand
	var location models.Location
	if err := db.Preload("Brand").Where("id = ?", locationID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	if location.Brand.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Get inventory item
	var inventory models.Inventory
	if err := db.Where("location_id = ? AND product_id = ?", locationID, productID).
		Preload("Product").
		Preload("Location").
		First(&inventory).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Inventory item not found",
		})
	}

	// Get recent transactions
	var transactions []models.InventoryTransaction
	db.Where("inventory_id = ?", inventory.ID).
		Order("created_at DESC").
		Limit(10).
		Find(&transactions)

	log.Printf("✅ [INVENTORY] GetInventoryItem - Found item: %s at location: %s", productID, locationID)

	return c.JSON(fiber.Map{
		"inventory":           inventory,
		"recent_transactions": transactions,
	})
}

// AdjustInventory manually adjusts inventory levels
// POST /api/v1/locations/:location_id/inventory/adjust
func (h *InventoryHandler) AdjustInventory(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] AdjustInventory - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	locationID, err := uuid.Parse(c.Params("location_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	db := database.GetDB()

	// Verify location belongs to user's brand
	var location models.Location
	if err := db.Preload("Brand").Where("id = ?", locationID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	if location.Brand.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Parse request
	var req models.AdjustInventoryRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Verify product belongs to same brand
	var product models.Product
	if err := db.Where("id = ? AND brand_id = ?", req.ProductID, location.BrandID).First(&product).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}

	// Start transaction
	tx := db.Begin()

	// Find or create inventory record
	var inventory models.Inventory
	err = tx.Where("location_id = ? AND product_id = ?", locationID, req.ProductID).
		First(&inventory).Error

	if err != nil {
		// Create new inventory record
		inventory = models.Inventory{
			LocationID:        locationID,
			ProductID:         req.ProductID,
			QuantityAvailable: 0,
			QuantityReserved:  0,
			QuantityDamaged:   0,
			UnitCost:          req.UnitCost,
		}
		if err := tx.Create(&inventory).Error; err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create inventory record",
			})
		}
	}

	// Record quantity before change
	quantityBefore := inventory.QuantityAvailable

	// Apply change
	newQuantity := quantityBefore + req.QuantityChange
	if newQuantity < 0 {
		tx.Rollback()
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Insufficient stock",
		})
	}

	inventory.QuantityAvailable = newQuantity
	if req.UnitCost != nil {
		inventory.UnitCost = req.UnitCost
	}

	// Update last restocked date if adding stock
	if req.QuantityChange > 0 && (req.Type == models.InventoryTransactionPurchase || 
		req.Type == models.InventoryTransactionTransferIn) {
		now := time.Now()
		inventory.LastRestockedAt = &now
	}

	if err := tx.Save(&inventory).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update inventory",
		})
	}

	// Create transaction record
	totalCost := float64(0)
	if req.UnitCost != nil {
		totalCost = float64(req.QuantityChange) * *req.UnitCost
	}

	transaction := models.InventoryTransaction{
		InventoryID:    inventory.ID,
		LocationID:     locationID,
		ProductID:      req.ProductID,
		Type:           req.Type,
		QuantityChange: req.QuantityChange,
		QuantityBefore: quantityBefore,
		QuantityAfter:  newQuantity,
		ReferenceType:  req.ReferenceType,
		ReferenceID:    req.ReferenceID,
		UnitCost:       req.UnitCost,
		TotalCost:      &totalCost,
		Notes:          req.Notes,
		PerformedBy:    &userID,
	}

	if err := tx.Create(&transaction).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create transaction record",
		})
	}

	tx.Commit()

	log.Printf("✅ [INVENTORY] AdjustInventory - Adjusted %s: %d → %d (%+d)", 
		req.ProductID, quantityBefore, newQuantity, req.QuantityChange)

	return c.JSON(fiber.Map{
		"inventory":   inventory,
		"transaction": transaction,
		"message":     "Inventory adjusted successfully",
	})
}

// UpdateInventorySettings updates inventory settings (reorder points, etc.)
// PUT /api/v1/locations/:location_id/inventory/:product_id
func (h *InventoryHandler) UpdateInventorySettings(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] UpdateInventorySettings - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	locationID, err := uuid.Parse(c.Params("location_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	productID, err := uuid.Parse(c.Params("product_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product_id format",
		})
	}

	db := database.GetDB()

	// Verify location belongs to user's brand
	var location models.Location
	if err := db.Preload("Brand").Where("id = ?", locationID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	if location.Brand.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Get inventory item
	var inventory models.Inventory
	if err := db.Where("location_id = ? AND product_id = ?", locationID, productID).
		First(&inventory).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Inventory item not found",
		})
	}

	// Parse request
	var req models.UpdateInventoryRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Update fields if provided
	if req.ReorderPoint != nil {
		inventory.ReorderPoint = *req.ReorderPoint
	}
	if req.ReorderQuantity != nil {
		inventory.ReorderQuantity = *req.ReorderQuantity
	}
	if req.MaxStockLevel != nil {
		inventory.MaxStockLevel = req.MaxStockLevel
	}
	if req.UnitCost != nil {
		inventory.UnitCost = req.UnitCost
	}

	// Note: For quantity changes, use AdjustInventory endpoint instead
	// to maintain proper audit trail

	if err := db.Save(&inventory).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update inventory settings",
		})
	}

	log.Printf("✅ [INVENTORY] UpdateInventorySettings - Updated settings for product: %s", productID)

	return c.JSON(fiber.Map{
		"inventory": inventory,
		"message":   "Inventory settings updated successfully",
	})
}

// GetLowStock returns products below reorder point
// GET /api/v1/locations/:location_id/inventory/low-stock
func (h *InventoryHandler) GetLowStock(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] GetLowStock - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	locationID, err := uuid.Parse(c.Params("location_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	db := database.GetDB()

	// Verify location belongs to user's brand
	var location models.Location
	if err := db.Preload("Brand").Where("id = ?", locationID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	if location.Brand.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Get low stock items
	var inventory []models.Inventory
	if err := db.Where("location_id = ? AND quantity_available <= reorder_point", locationID).
		Preload("Product").
		Order("quantity_available ASC").
		Find(&inventory).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch low stock items",
		})
	}

	log.Printf("✅ [INVENTORY] GetLowStock - Found %d low stock items", len(inventory))

	return c.JSON(fiber.Map{
		"inventory": inventory,
		"count":     len(inventory),
		"location":  location,
	})
}

// GetInventorySummary returns summary across all locations for a brand
// GET /api/v1/brands/:brand_id/inventory/summary
func (h *InventoryHandler) GetInventorySummary(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] GetInventorySummary - Request received")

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

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get all locations for this brand
	var locations []models.Location
	db.Where("brand_id = ?", brandID).Find(&locations)

	type LocationInventorySummary struct {
		LocationID         uuid.UUID `json:"location_id"`
		LocationName       string    `json:"location_name"`
		TotalProducts      int64     `json:"total_products"`
		TotalStockValue    float64   `json:"total_stock_value"`
		LowStockProducts   int64     `json:"low_stock_products"`
		OutOfStockProducts int64     `json:"out_of_stock_products"`
	}

	var summaries []LocationInventorySummary

	for _, location := range locations {
		var summary LocationInventorySummary
		summary.LocationID = location.ID
		summary.LocationName = location.Name

		// Count products
		db.Model(&models.Inventory{}).
			Where("location_id = ?", location.ID).
			Count(&summary.TotalProducts)

		// Calculate total value
		db.Model(&models.Inventory{}).
			Select("COALESCE(SUM(quantity_available * COALESCE(unit_cost, 0)), 0)").
			Where("location_id = ?", location.ID).
			Scan(&summary.TotalStockValue)

		// Count low stock
		db.Model(&models.Inventory{}).
			Where("location_id = ? AND quantity_available <= reorder_point", location.ID).
			Count(&summary.LowStockProducts)

		// Count out of stock
		db.Model(&models.Inventory{}).
			Where("location_id = ? AND quantity_available = 0", location.ID).
			Count(&summary.OutOfStockProducts)

		summaries = append(summaries, summary)
	}

	// Calculate grand totals
	var grandTotal struct {
		TotalProducts      int64   `json:"total_products"`
		TotalStockValue    float64 `json:"total_stock_value"`
		LowStockProducts   int64   `json:"low_stock_products"`
		OutOfStockProducts int64   `json:"out_of_stock_products"`
	}

	for _, summary := range summaries {
		grandTotal.TotalProducts += summary.TotalProducts
		grandTotal.TotalStockValue += summary.TotalStockValue
		grandTotal.LowStockProducts += summary.LowStockProducts
		grandTotal.OutOfStockProducts += summary.OutOfStockProducts
	}

	log.Printf("✅ [INVENTORY] GetInventorySummary - Brand: %s, Locations: %d", brandID, len(locations))

	return c.JSON(fiber.Map{
		"brand":          brand,
		"locations":      summaries,
		"grand_total":    grandTotal,
		"location_count": len(locations),
	})
}

// GetInventoryValuation returns total inventory value
// GET /api/v1/brands/:brand_id/inventory/valuation
func (h *InventoryHandler) GetInventoryValuation(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] GetInventoryValuation - Request received")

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

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Calculate valuation
	type ValuationResult struct {
		TotalValue     float64 `json:"total_value"`
		AvailableValue float64 `json:"available_value"`
		ReservedValue  float64 `json:"reserved_value"`
		DamagedValue   float64 `json:"damaged_value"`
	}

	var result ValuationResult

	// Total available value
	db.Table("inventory").
		Select("COALESCE(SUM(quantity_available * COALESCE(unit_cost, 0)), 0)").
		Joins("JOIN locations ON locations.id = inventory.location_id").
		Where("locations.brand_id = ?", brandID).
		Scan(&result.AvailableValue)

	// Reserved value
	db.Table("inventory").
		Select("COALESCE(SUM(quantity_reserved * COALESCE(unit_cost, 0)), 0)").
		Joins("JOIN locations ON locations.id = inventory.location_id").
		Where("locations.brand_id = ?", brandID).
		Scan(&result.ReservedValue)

	// Damaged value
	db.Table("inventory").
		Select("COALESCE(SUM(quantity_damaged * COALESCE(unit_cost, 0)), 0)").
		Joins("JOIN locations ON locations.id = inventory.location_id").
		Where("locations.brand_id = ?", brandID).
		Scan(&result.DamagedValue)

	result.TotalValue = result.AvailableValue + result.ReservedValue + result.DamagedValue

	log.Printf("✅ [INVENTORY] GetInventoryValuation - Total value: %.2f", result.TotalValue)

	return c.JSON(fiber.Map{
		"brand":      brand,
		"valuation":  result,
		"currency":   "LAK", // TODO: Make this dynamic based on brand settings
		"calculated_at": time.Now(),
	})
}

// GetInventoryReport generates detailed report for a location
// GET /api/v1/locations/:location_id/inventory/report
func (h *InventoryHandler) GetInventoryReport(c *fiber.Ctx) error {
	log.Printf("🔵 [INVENTORY] GetInventoryReport - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	locationID, err := uuid.Parse(c.Params("location_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid location_id format",
		})
	}

	db := database.GetDB()

	// Verify location belongs to user's brand
	var location models.Location
	if err := db.Preload("Brand").Where("id = ?", locationID).First(&location).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Location not found",
		})
	}

	if location.Brand.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Access denied",
		})
	}

	// Generate comprehensive report
	var report struct {
		Location           models.Location                 `json:"location"`
		TotalProducts      int64                           `json:"total_products"`
		TotalStockValue    float64                         `json:"total_stock_value"`
		LowStockProducts   int64                           `json:"low_stock_products"`
		OutOfStockProducts int64                           `json:"out_of_stock_products"`
		TopProducts        []models.Inventory              `json:"top_products"`        // By value
		LowStockItems      []models.Inventory              `json:"low_stock_items"`     // Need reorder
		RecentTransactions []models.InventoryTransaction   `json:"recent_transactions"` // Last 20
	}

	report.Location = location

	// Statistics
	db.Model(&models.Inventory{}).Where("location_id = ?", locationID).Count(&report.TotalProducts)
	
	db.Model(&models.Inventory{}).
		Select("COALESCE(SUM(quantity_available * COALESCE(unit_cost, 0)), 0)").
		Where("location_id = ?", locationID).
		Scan(&report.TotalStockValue)
	
	db.Model(&models.Inventory{}).
		Where("location_id = ? AND quantity_available <= reorder_point", locationID).
		Count(&report.LowStockProducts)
	
	db.Model(&models.Inventory{}).
		Where("location_id = ? AND quantity_available = 0", locationID).
		Count(&report.OutOfStockProducts)

	// Top 10 products by value
	db.Where("location_id = ?", locationID).
		Preload("Product").
		Order("(quantity_available * COALESCE(unit_cost, 0)) DESC").
		Limit(10).
		Find(&report.TopProducts)

	// Low stock items
	db.Where("location_id = ? AND quantity_available <= reorder_point", locationID).
		Preload("Product").
		Order("quantity_available ASC").
		Limit(20).
		Find(&report.LowStockItems)

	// Recent transactions
	db.Where("location_id = ?", locationID).
		Preload("Product").
		Order("created_at DESC").
		Limit(20).
		Find(&report.RecentTransactions)

	log.Printf("✅ [INVENTORY] GetInventoryReport - Report generated for location: %s", location.Name)

	return c.JSON(fiber.Map{
		"report":       report,
		"generated_at": time.Now(),
	})
}

