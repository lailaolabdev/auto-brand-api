package handlers

import (
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// HostImageHandler handles host/presenter image operations
type HostImageHandler struct {
	s3Service *services.S3Service
}

// NewHostImageHandler creates a new host image handler
func NewHostImageHandler(s3Service *services.S3Service) *HostImageHandler {
	return &HostImageHandler{s3Service: s3Service}
}

// UploadHostImage uploads a new host/presenter image for a brand
func (h *HostImageHandler) UploadHostImage(c *fiber.Ctx) error {
	log.Printf("🔵 [HOST_IMAGE] Upload request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("brandId")
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get file from form
	file, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Image file is required",
		})
	}

	// Get form data
	name := c.FormValue("name", "")
	imageType := c.FormValue("image_type", "presenter")
	description := c.FormValue("description", "")
	gender := c.FormValue("gender", "")
	ageRange := c.FormValue("age_range", "adult")
	isDefault := c.FormValue("is_default", "false") == "true"

	// Upload to S3
	folder := "host-images/" + brandID
	_, imageURL, err := h.s3Service.UploadFile(file, folder)
	if err != nil {
		log.Printf("🔴 [HOST_IMAGE] S3 upload failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to upload image",
		})
	}

	// If setting as default, unset other defaults
	if isDefault {
		db.Model(&models.HostImage{}).Where("brand_id = ?", brandUUID).Update("is_default", false)
	}

	// Create host image record
	hostImage := models.HostImage{
		ID:          uuid.New(),
		BrandID:     brandUUID,
		Name:        name,
		ImageURL:    imageURL,
		ImageType:   imageType,
		Description: description,
		Gender:      gender,
		AgeRange:    ageRange,
		IsDefault:   isDefault,
		IsActive:    true,
	}

	if err := db.Create(&hostImage).Error; err != nil {
		log.Printf("🔴 [HOST_IMAGE] DB save failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save host image",
		})
	}

	log.Printf("✅ [HOST_IMAGE] Uploaded host image for brand %s: %s", brandID, hostImage.ID)

	return c.JSON(fiber.Map{
		"message":    "Host image uploaded successfully",
		"host_image": hostImage,
	})
}

// ListHostImages lists all host images for a brand
func (h *HostImageHandler) ListHostImages(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("brandId")
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get host images
	var hostImages []models.HostImage
	if err := db.Where("brand_id = ? AND is_active = true", brandUUID).
		Order("is_default DESC, created_at DESC").
		Find(&hostImages).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch host images",
		})
	}

	return c.JSON(fiber.Map{
		"host_images": hostImages,
		"count":       len(hostImages),
	})
}

// SetDefaultHostImage sets a host image as the default
func (h *HostImageHandler) SetDefaultHostImage(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("brandId")
	imageID := c.Params("imageId")

	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	imageUUID, err := uuid.Parse(imageID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid image ID",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Verify image belongs to brand
	var hostImage models.HostImage
	if err := db.Where("id = ? AND brand_id = ?", imageUUID, brandUUID).First(&hostImage).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Host image not found",
		})
	}

	// Unset all defaults
	db.Model(&models.HostImage{}).Where("brand_id = ?", brandUUID).Update("is_default", false)

	// Set new default
	hostImage.IsDefault = true
	if err := db.Save(&hostImage).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update host image",
		})
	}

	return c.JSON(fiber.Map{
		"message":    "Default host image updated",
		"host_image": hostImage,
	})
}

// DeleteHostImage deletes a host image
func (h *HostImageHandler) DeleteHostImage(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("brandId")
	imageID := c.Params("imageId")

	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	imageUUID, err := uuid.Parse(imageID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid image ID",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Soft delete (mark inactive)
	result := db.Model(&models.HostImage{}).
		Where("id = ? AND brand_id = ?", imageUUID, brandUUID).
		Update("is_active", false)

	if result.RowsAffected == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Host image not found",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Host image deleted",
	})
}

// GetTemplateCategories returns available template categories for content planning
func (h *HostImageHandler) GetTemplateCategories(c *fiber.Ctx) error {
	categories := []map[string]interface{}{
		{
			"id":          models.CategoryBeauty,
			"name":        "ເຄື່ອງສຳອາງ",
			"name_en":     "Beauty/Cosmetics",
			"icon":        "💄",
			"description": "ເຄື່ອງສຳອາງ, ແຕ່ງໜ້າ, ນ້ຳຫອມ",
		},
		{
			"id":          models.CategorySkincare,
			"name":        "ສະກິນແຄ",
			"name_en":     "Skincare",
			"icon":        "🧴",
			"description": "ຜະລິດຕະພັນດູແລຜິວ, ເຊລັ່ມ, ຄຣີມ",
		},
		{
			"id":          models.CategoryFashion,
			"name":        "ແຟຊັ່ນ",
			"name_en":     "Fashion",
			"icon":        "👗",
			"description": "ເຄື່ອງນຸ່ງ, ເກີບ, ກະເປົ໋າ",
		},
		{
			"id":          models.CategoryFood,
			"name":        "ອາຫານ",
			"name_en":     "Food/Restaurant",
			"icon":        "🍜",
			"description": "ອາຫານ, ຮ້ານອາຫານ, ເຄື່ອງດື່ມ",
		},
		{
			"id":          models.CategoryElectronics,
			"name":        "ອີເລັກໂຕຣນິກ",
			"name_en":     "Electronics",
			"icon":        "📱",
			"description": "ໂທລະສັບ, ຄອມພິວເຕີ, ອຸປະກອນ",
		},
		{
			"id":          models.CategoryHealth,
			"name":        "ສຸຂະພາບ",
			"name_en":     "Health",
			"icon":        "💊",
			"description": "ອາຫານເສີມ, ວິຕາມິນ, ສຸຂະພາບ",
		},
		{
			"id":          models.CategoryHome,
			"name":        "ເຮືອນ",
			"name_en":     "Home",
			"icon":        "🏠",
			"description": "ເຟີນິເຈີ, ຂອງຕົບແຕ່ງ, ເຄື່ອງໃຊ້",
		},
		{
			"id":          models.CategoryGeneral,
			"name":        "ທົ່ວໄປ",
			"name_en":     "General",
			"icon":        "📦",
			"description": "ສິນຄ້າອື່ນໆ",
		},
	}

	return c.JSON(fiber.Map{
		"categories": categories,
	})
}

