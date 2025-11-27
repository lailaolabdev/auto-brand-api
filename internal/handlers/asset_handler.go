package handlers

import (
	"fmt"
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// AssetHandler handles brand asset operations
type AssetHandler struct {
	s3Service *services.S3Service
}

// NewAssetHandler creates a new asset handler
func NewAssetHandler(s3Service *services.S3Service) *AssetHandler {
	return &AssetHandler{
		s3Service: s3Service,
	}
}

// UploadAsset uploads a brand asset (logo or product photo)
func (h *AssetHandler) UploadAsset(c *fiber.Ctx) error {
	log.Printf("🔵 [ASSET] UploadAsset - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [ASSET] UploadAsset - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	log.Printf("🔵 [ASSET] UploadAsset - Brand ID from params: '%s', User ID: %s", brandIDParam, userID)

	if brandIDParam == "" {
		log.Printf("🔴 [ASSET] UploadAsset - Brand ID is empty")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [ASSET] UploadAsset - Failed to resolve brand ID '%s': %v", brandIDParam, err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	log.Printf("🔵 [ASSET] UploadAsset - Resolved brand ID: %s", brandUUID)

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get asset type from form
	assetType := c.FormValue("type")
	if assetType == "" {
		assetType = "product"
	}

	// Validate asset type
	if assetType != "logo" && assetType != "product" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Asset type must be 'logo' or 'product'",
		})
	}

	// Get file from multipart form
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No file uploaded",
		})
	}

	// Validate file size (max 10MB)
	maxSize := int64(10 * 1024 * 1024)
	if file.Size > maxSize {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "File size exceeds 10MB limit",
		})
	}

	// Upload to S3
	folder := fmt.Sprintf("brands/%s/%s", brandUUID, assetType)
	s3Key, url, err := h.s3Service.UploadFile(file, folder)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to upload file: %v", err),
		})
	}

	// Save asset record to database
	asset := models.BrandAsset{
		BrandID: brandUUID,
		S3Key:   s3Key,
		URL:     url,
		Type:    assetType,
	}

	db := database.GetDB()
	if err := db.Create(&asset).Error; err != nil {
		// Try to delete from S3 if database insert fails
		_ = h.s3Service.DeleteFile(s3Key)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save asset record",
		})
	}

	// If this is a logo, update the brand's logo_url
	if assetType == "logo" {
		db.Model(&models.BrandProfile{}).Where("id = ?", brandUUID).Update("logo_url", url)
	}

	log.Printf("✅ [ASSET] UploadAsset - Asset uploaded: %s (type: %s)", asset.ID, asset.Type)

	// Return asset directly (REST standard)
	return c.Status(fiber.StatusCreated).JSON(asset)
}

// ListAssets returns all assets for a brand
func (h *AssetHandler) ListAssets(c *fiber.Ctx) error {
	log.Printf("🔵 [ASSET] ListAssets - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [ASSET] ListAssets - Failed to get user ID: %v", err)
		return err
	}

	brandIDParam := c.Params("id")
	log.Printf("🔵 [ASSET] ListAssets - Brand ID from params: '%s', User ID: %s, Full path: %s", brandIDParam, userID, c.Path())

	if brandIDParam == "" {
		log.Printf("🔴 [ASSET] ListAssets - Brand ID is empty")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		log.Printf("🔴 [ASSET] ListAssets - Failed to resolve brand ID '%s': %v", brandIDParam, err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	log.Printf("🔵 [ASSET] ListAssets - Resolved brand ID: %s", brandUUID)

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get assets
	db := database.GetDB()
	var assets []models.BrandAsset

	assetType := c.Query("type")
	query := db.Where("brand_id = ?", brandUUID)
	if assetType != "" {
		query = query.Where("type = ?", assetType)
	}

	if err := query.Order("created_at DESC").Find(&assets).Error; err != nil {
		log.Printf("🔴 [ASSET] ListAssets - Failed to fetch assets: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch assets",
		})
	}

	log.Printf("✅ [ASSET] ListAssets - Found %d assets", len(assets))

	// Return list with data/count format (REST standard for collections)
	return c.JSON(fiber.Map{
		"data":  assets,
		"count": len(assets),
	})
}

// DeleteAsset deletes a brand asset
func (h *AssetHandler) DeleteAsset(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("id")
	assetID := c.Params("asset_id")

	if brandID == "" || assetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID and Asset ID are required",
		})
	}

	// Verify brand ownership
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get asset
	db := database.GetDB()
	var asset models.BrandAsset

	if err := db.Where("id = ? AND brand_id = ?", assetID, brandID).First(&asset).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Asset not found",
		})
	}

	// Delete from S3
	if err := h.s3Service.DeleteFile(asset.S3Key); err != nil {
		// Log error but continue with database deletion
		fmt.Printf("Warning: Failed to delete from S3: %v\n", err)
	}

	// Delete from database
	if err := db.Delete(&asset).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete asset",
		})
	}

	log.Printf("✅ [ASSET] DeleteAsset - Asset deleted: %s", assetID)

	// Return 204 No Content (REST standard for successful deletion)
	return c.SendStatus(fiber.StatusNoContent)
}
