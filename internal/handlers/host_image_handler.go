package handlers

import (
	"fmt"
	"log"
	"mime/multipart"
	"strconv"
	"sync"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// Constants for host/presenter images
const (
	MaxHostImagesPerBrand = 5 // Maximum 5 host/presenter images per brand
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

	// FIX: Use "id" param (route is /:id/host-images) and support "current"
	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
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

	// Check max images limit
	var existingCount int64
	db.Model(&models.HostImage{}).Where("brand_id = ? AND is_active = true", brandUUID).Count(&existingCount)
	if existingCount >= MaxHostImagesPerBrand {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":       fmt.Sprintf("Maximum %d host/presenter images allowed per brand", MaxHostImagesPerBrand),
			"max_allowed": MaxHostImagesPerBrand,
			"current":     existingCount,
			"tip":         "Please delete an existing image before adding a new one",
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

	// Validate image type
	validImageTypes := map[string]bool{
		"full_body":  true, // Standing poses, holding products
		"half_body":  true, // Waist up, presenting style
		"face":       true, // Close-up face shots
		"presenter":  true, // General presenter (default)
		"lifestyle":  true, // In context/environment
	}
	if !validImageTypes[imageType] {
		imageType = "presenter"
	}

	// Upload to S3
	folder := "host-images/" + brandUUID.String()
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

	// If this is the first image, make it default automatically
	if existingCount == 0 {
		isDefault = true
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

	log.Printf("✅ [HOST_IMAGE] Uploaded host image for brand %s: %s (type: %s)", brandUUID, hostImage.ID, imageType)

	return c.JSON(fiber.Map{
		"message":       "Host image uploaded successfully",
		"host_image":    hostImage,
		"images_count":  existingCount + 1,
		"max_allowed":   MaxHostImagesPerBrand,
		"remaining":     MaxHostImagesPerBrand - int(existingCount) - 1,
	})
}

// ListHostImages lists all host images for a brand
func (h *HostImageHandler) ListHostImages(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	// FIX: Use "id" param and support "current"
	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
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
		"max_allowed": MaxHostImagesPerBrand,
		"remaining":   MaxHostImagesPerBrand - len(hostImages),
		"guidance":    GetHostImageGuidance(),
	})
}

// SetDefaultHostImage sets a host image as the default
func (h *HostImageHandler) SetDefaultHostImage(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	// FIX: Use "id" param and support "current"
	brandIDParam := c.Params("id")
	imageID := c.Params("imageId")

	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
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

	// FIX: Use "id" param and support "current"
	brandIDParam := c.Params("id")
	imageID := c.Params("imageId")

	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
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

	// Count remaining images
	var remainingCount int64
	db.Model(&models.HostImage{}).Where("brand_id = ? AND is_active = true", brandUUID).Count(&remainingCount)

	return c.JSON(fiber.Map{
		"message":     "Host image deleted",
		"remaining":   remainingCount,
		"max_allowed": MaxHostImagesPerBrand,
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

// GetHostImageGuidance returns guidance for optimal host/presenter images
// Note: All image types are recommendations only, not required
func GetHostImageGuidance() map[string]interface{} {
	return map[string]interface{}{
		"max_images": MaxHostImagesPerBrand,
		"note":       "All image types are recommendations only - upload what you have available",
		"note_lao":   "ທຸກປະເພດຮູບເປັນພຽງຄຳແນະນຳເທົ່ານັ້ນ - ອັບໂຫຼດຮູບທີ່ທ່ານມີ",
		"recommended_types": []map[string]interface{}{
			{
				"type":        "full_body",
				"name":        "ຮູບເຕັມຕົວ",
				"name_en":     "Full Body Shot",
				"description": "ຢືນເຕັມຕົວ, ຖືສິນຄ້າ ຫຼື ທ່າທາງນຳສະເໜີ",
				"description_en": "Standing pose, holding product or presenting gesture",
				"tips": []string{
					"ພື້ນຫຼັງສະອາດ ບໍ່ລົບກວນ",
					"ແສງສະຫວ່າງດີ ເຫັນໜ້າຊັດ",
					"ເຄື່ອງນຸ່ງເປັນທາງການ ຫຼື ຕາມແບຣນ",
				},
				"tips_en": []string{
					"Clean background without distractions",
					"Good lighting, face clearly visible",
					"Professional or brand-appropriate clothing",
				},
				"recommended": true,
				"priority":    1,
			},
			{
				"type":        "half_body",
				"name":        "ຮູບເຄິ່ງຕົວ",
				"name_en":     "Half Body Shot",
				"description": "ຈາກແອວຂຶ້ນ, ສະໄຕລ໌ໄລຟ໌ສະຕຣີມ",
				"description_en": "Waist up, livestream presenting style",
				"tips": []string{
					"ເໝາະສຳລັບຮູບແບບໄລຟ໌ສົດ",
					"ຖືສິນຄ້າໃນມື",
					"ສະແດງອາລົມຍິ້ມ ຫຼື ຕື່ນເຕັ້ນ",
				},
				"tips_en": []string{
					"Perfect for livestream style content",
					"Holding product in hands",
					"Show emotion - smile or excited expression",
				},
				"recommended": true,
				"priority":    2,
			},
			{
				"type":        "face",
				"name":        "ຮູບໜ້າໃກ້",
				"name_en":     "Face Close-up",
				"description": "ຮູບໜ້າຊັດເຈນ ສຳລັບ thumbnail",
				"description_en": "Clear face shot for thumbnails and reactions",
				"tips": []string{
					"ເຫັນໜ້າຊັດເຈນ",
					"ສະແດງອາລົມຕ່າງໆ (ຍິ້ມ, ຕື່ນເຕັ້ນ, ຮ້ອງໄຫ້)",
					"ເໝາະສຳລັບຮູບປົກ ຫຼື thumbnail",
				},
				"tips_en": []string{
					"Face clearly visible",
					"Show various expressions (smile, excited, surprised)",
					"Good for cover photos or thumbnails",
				},
				"recommended": false,
				"priority":    3,
			},
			{
				"type":        "lifestyle",
				"name":        "ຮູບໃນສະພາບແວດລ້ອມ",
				"name_en":     "Lifestyle/Environment",
				"description": "ຢູ່ໃນສະພາບແວດລ້ອມຈິງ ເຊັ່ນ ຮ້ານ, ຫ້ອງ",
				"description_en": "In real environment like store, room, or studio",
				"tips": []string{
					"ສະແດງບັນຍາກາດຂອງແບຣນ",
					"ພື້ນຫຼັງເປັນຫ້ອງ, ສະຕູດິໂອ ຫຼື ຮ້ານ",
					"ສ້າງຄວາມຮູ້ສຶກເປັນມືອາຊີບ",
				},
				"tips_en": []string{
					"Shows brand atmosphere",
					"Background is room, studio, or store",
					"Creates professional feeling",
				},
				"recommended": false,
				"priority":    4,
			},
		},
		"general_tips": map[string]interface{}{
			"lao": []string{
				"📸 ໃຊ້ຮູບຄຸນນະພາບສູງ (ຢ່າງໜ້ອຍ 1080x1080 px)",
				"💡 ແສງສະຫວ່າງດີ ບໍ່ມືດ ບໍ່ສະທ້ອນ",
				"👔 ເຄື່ອງນຸ່ງຄວນຄືກັນ ຫຼື ຕາມແບຣນ",
				"😊 ສະແດງອາລົມທີ່ຫຼາກຫຼາຍ",
				"🎯 ແນະນຳ 3-5 ຮູບ ເພື່ອຜົນລັບທີ່ດີທີ່ສຸດ",
			},
			"english": []string{
				"📸 Use high quality images (at least 1080x1080 px)",
				"💡 Good lighting, not dark or glaring",
				"👔 Consistent clothing or brand uniform",
				"😊 Show varied expressions",
				"🎯 Recommend 3-5 images for best AI results",
			},
		},
		"why_multiple_images": map[string]interface{}{
			"lao":     "ຮູບຫຼາຍມຸມຊ່ວຍໃຫ້ AI ເຂົ້າໃຈລັກສະນະຂອງພິທີກອນດີຂຶ້ນ ແລະ ສ້າງຮູບທີ່ສົມຈິງກວ່າ",
			"english": "Multiple angles help AI understand the presenter's appearance better and generate more realistic images",
		},
		"cost_note": map[string]interface{}{
			"lao":     "💰 ຈຳນວນຮູບອ້າງອີງບໍ່ເພີ່ມຄ່າໃຊ້ຈ່າຍ AI - ຮູບເຫຼົ່ານີ້ເປັນພຽງຂໍ້ມູນອ້າງອີງ",
			"english": "💰 Reference images don't increase AI cost - they're just input context for better results",
		},
	}
}

// UploadMultipleHostImages uploads multiple host/presenter images at once
// POST /api/v1/brands/:id/host-images/upload-multiple
// Accepts multipart form with:
// - images[]: multiple image files (max 5)
// - default_index: index of the default image (0-based, default: 0)
func (h *HostImageHandler) UploadMultipleHostImages(c *fiber.Ctx) error {
	log.Printf("🔵 [HOST_IMAGE] UploadMultipleHostImages - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	db := database.GetDB()
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Check current image count
	var existingCount int64
	db.Model(&models.HostImage{}).Where("brand_id = ? AND is_active = true", brandUUID).Count(&existingCount)

	// Get default_index from form (default: 0 = first image is default)
	defaultIndexStr := c.FormValue("default_index", "0")
	defaultIndex, err := strconv.Atoi(defaultIndexStr)
	if err != nil || defaultIndex < 0 {
		defaultIndex = 0
	}

	// Get all files from the multipart form
	form, err := c.MultipartForm()
	if err != nil {
		log.Printf("🔴 [HOST_IMAGE] UploadMultipleHostImages - Failed to parse form: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid form data",
		})
	}

	files := form.File["images"]
	if len(files) == 0 {
		files = form.File["images[]"]
		if len(files) == 0 {
			files = form.File["file"]
		}
	}

	if len(files) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No images provided. Use 'images' field for multiple images.",
		})
	}

	// Check if adding these would exceed limit
	remainingSlots := MaxHostImagesPerBrand - int(existingCount)
	if remainingSlots <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":       fmt.Sprintf("Maximum %d host/presenter images allowed per brand", MaxHostImagesPerBrand),
			"max_allowed": MaxHostImagesPerBrand,
			"current":     existingCount,
		})
	}

	// Limit files to remaining slots
	if len(files) > remainingSlots {
		files = files[:remainingSlots]
	}

	// Ensure default_index is valid
	if defaultIndex >= len(files) {
		defaultIndex = 0
	}

	log.Printf("🔵 [HOST_IMAGE] UploadMultipleHostImages - Uploading %d images for brand %s (default_index: %d)",
		len(files), brandUUID, defaultIndex)

	// Upload all images to S3 in parallel
	type uploadResult struct {
		Index    int
		URL      string
		Error    error
		Filename string
	}

	results := make([]uploadResult, len(files))
	var wg sync.WaitGroup
	var uploadErrors []string

	folder := "host-images/" + brandUUID.String()

	for i, file := range files {
		wg.Add(1)
		go func(idx int, fileHeader *multipart.FileHeader) {
			defer wg.Done()

			_, url, err := h.s3Service.UploadFile(fileHeader, folder)
			if err != nil {
				results[idx] = uploadResult{Index: idx, Error: fmt.Errorf("failed to upload: %w", err), Filename: fileHeader.Filename}
				return
			}

			results[idx] = uploadResult{Index: idx, URL: url, Filename: fileHeader.Filename}
		}(i, file)
	}

	wg.Wait()

	// Create host image records for successful uploads
	var savedImages []models.HostImage
	var defaultImageURL string

	// If there are existing images and we're uploading new ones, don't auto-set default
	// unless explicitly requested
	shouldSetDefault := existingCount == 0

	for i, result := range results {
		if result.Error != nil {
			uploadErrors = append(uploadErrors, fmt.Sprintf("Image %d: %v", i+1, result.Error))
			continue
		}

		// Determine if this image should be default
		isDefault := shouldSetDefault && (i == defaultIndex)

		// If we're setting a new default, unset other defaults first
		if isDefault && existingCount > 0 {
			db.Model(&models.HostImage{}).Where("brand_id = ?", brandUUID).Update("is_default", false)
		}

		hostImage := models.HostImage{
			ID:          uuid.New(),
			BrandID:     brandUUID,
			Name:        "",       // No name needed - simplified
			ImageURL:    result.URL,
			ImageType:   "presenter",
			Description: "",
			Gender:      "",
			AgeRange:    "",
			IsDefault:   isDefault,
			IsActive:    true,
		}

		if err := db.Create(&hostImage).Error; err != nil {
			uploadErrors = append(uploadErrors, fmt.Sprintf("Image %d: failed to save to database", i+1))
			continue
		}

		savedImages = append(savedImages, hostImage)

		if isDefault {
			defaultImageURL = result.URL
		}
	}

	// If no default was set but we have images, set first one as default
	if defaultImageURL == "" && len(savedImages) > 0 {
		savedImages[0].IsDefault = true
		db.Model(&savedImages[0]).Update("is_default", true)
		defaultImageURL = savedImages[0].ImageURL
	}

	log.Printf("✅ [HOST_IMAGE] UploadMultipleHostImages - Saved %d images for brand %s",
		len(savedImages), brandUUID)

	// Count final total
	var finalCount int64
	db.Model(&models.HostImage{}).Where("brand_id = ? AND is_active = true", brandUUID).Count(&finalCount)

	response := fiber.Map{
		"success":           len(uploadErrors) == 0,
		"host_images":       savedImages,
		"default_image_url": defaultImageURL,
		"total_uploaded":    len(savedImages),
		"total_images":      finalCount,
		"max_allowed":       MaxHostImagesPerBrand,
		"remaining":         MaxHostImagesPerBrand - int(finalCount),
	}

	if len(uploadErrors) > 0 {
		response["errors"] = uploadErrors
		response["partial_success"] = len(savedImages) > 0
	}

	return c.JSON(response)
}

// TempUploadImage uploads a temporary image for chat reference
// POST /brands/:id/host-images/temp-upload
// Returns just the S3 URL without creating a database record
func (h *HostImageHandler) TempUploadImage(c *fiber.Ctx) error {
	log.Printf("🔵 [HOST_IMAGE] Temp upload request received (for chat reference)")

	_, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	// Get file from form
	file, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Image file is required",
		})
	}

	// Validate file type
	contentType := file.Header.Get("Content-Type")
	if contentType != "image/jpeg" && contentType != "image/png" && contentType != "image/webp" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Only JPEG, PNG, and WebP images are supported",
		})
	}

	// Validate file size (max 5MB)
	if file.Size > 5*1024*1024 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Image file size must be less than 5MB",
		})
	}

	// Upload to S3 to a temp folder
	folder := "temp-chat-refs"
	_, imageURL, err := h.s3Service.UploadFile(file, folder)
	if err != nil {
		log.Printf("❌ [HOST_IMAGE] Failed to upload temp image: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to upload image",
		})
	}

	log.Printf("✅ [HOST_IMAGE] Temp image uploaded: %s", imageURL)

	return c.JSON(fiber.Map{
		"url":     imageURL,
		"message": "Image uploaded successfully",
	})
}
