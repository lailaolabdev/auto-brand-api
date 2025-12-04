package handlers

import (
	"log"
	"strconv"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationHandler handles notification-related API requests
type NotificationHandler struct {
	notificationService *services.NotificationService
	queueService        *services.NotificationQueueService
}

// NewNotificationHandler creates a new notification handler
func NewNotificationHandler(notificationService *services.NotificationService, queueService *services.NotificationQueueService) *NotificationHandler {
	return &NotificationHandler{
		notificationService: notificationService,
		queueService:        queueService,
	}
}

// RegisterDeviceRequest represents the request to register a device token
type RegisterDeviceRequest struct {
	DeviceID   string                `json:"device_id" validate:"required"`
	FCMToken   string                `json:"fcm_token" validate:"required"`
	Platform   models.DevicePlatform `json:"platform" validate:"required"` // ios, android, web
	DeviceName *string               `json:"device_name,omitempty"`
	AppVersion *string               `json:"app_version,omitempty"`
	OSVersion  *string               `json:"os_version,omitempty"`
}

// RegisterDevice registers a device token for push notifications
func (h *NotificationHandler) RegisterDevice(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] RegisterDevice - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] RegisterDevice - Failed to get user ID: %v", err)
		return err
	}

	var req RegisterDeviceRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [NOTIFICATION] RegisterDevice - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.DeviceID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "device_id is required",
		})
	}

	if req.FCMToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "fcm_token is required",
		})
	}

	if req.Platform == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "platform is required (ios, android, web)",
		})
	}

	// Validate platform
	if req.Platform != models.DevicePlatformIOS &&
		req.Platform != models.DevicePlatformAndroid &&
		req.Platform != models.DevicePlatformWeb {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid platform. Must be 'ios', 'android', or 'web'",
		})
	}

	db := database.GetDB()

	// Check if device already exists for this user
	var existingToken models.DeviceToken
	err = db.Where("device_id = ?", req.DeviceID).First(&existingToken).Error
	if err == nil {
		// Device exists - update token and user if needed
		existingToken.FCMToken = req.FCMToken
		existingToken.UserID = userID
		existingToken.Platform = req.Platform
		existingToken.DeviceName = req.DeviceName
		existingToken.AppVersion = req.AppVersion
		existingToken.OSVersion = req.OSVersion
		existingToken.IsActive = true

		if err := db.Save(&existingToken).Error; err != nil {
			log.Printf("🔴 [NOTIFICATION] Failed to update device token: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to update device registration",
			})
		}

		log.Printf("✅ [NOTIFICATION] Updated device token for user %s, device %s", userID, req.DeviceID)
		return c.Status(fiber.StatusOK).JSON(existingToken)
	}

	if err != gorm.ErrRecordNotFound {
		log.Printf("🔴 [NOTIFICATION] Failed to check existing device: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to check device registration",
		})
	}

	// Create new device token
	deviceToken := models.DeviceToken{
		UserID:     userID,
		DeviceID:   req.DeviceID,
		FCMToken:   req.FCMToken,
		Platform:   req.Platform,
		DeviceName: req.DeviceName,
		AppVersion: req.AppVersion,
		OSVersion:  req.OSVersion,
		IsActive:   true,
	}

	if err := db.Create(&deviceToken).Error; err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to create device token: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to register device",
		})
	}

	// Create default notification preferences if they don't exist
	_, _ = models.GetOrCreatePreference(db, userID)

	log.Printf("✅ [NOTIFICATION] Registered device for user %s, device %s (%s)", userID, req.DeviceID, req.Platform)
	return c.Status(fiber.StatusCreated).JSON(deviceToken)
}

// UnregisterDevice removes a device token
func (h *NotificationHandler) UnregisterDevice(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] UnregisterDevice - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] UnregisterDevice - Failed to get user ID: %v", err)
		return err
	}

	deviceID := c.Params("device_id")
	if deviceID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "device_id is required",
		})
	}

	db := database.GetDB()

	// Find and delete the device token
	result := db.Where("user_id = ? AND device_id = ?", userID, deviceID).Delete(&models.DeviceToken{})
	if result.Error != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to delete device token: %v", result.Error)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to unregister device",
		})
	}

	if result.RowsAffected == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Device not found",
		})
	}

	log.Printf("✅ [NOTIFICATION] Unregistered device %s for user %s", deviceID, userID)
	return c.SendStatus(fiber.StatusNoContent)
}

// ListNotifications lists notifications for the authenticated user
func (h *NotificationHandler) ListNotifications(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] ListNotifications - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] ListNotifications - Failed to get user ID: %v", err)
		return err
	}

	db := database.GetDB()
	query := db.Where("user_id = ?", userID).Order("created_at DESC")

	// Filter by read status
	if isReadStr := c.Query("is_read"); isReadStr != "" {
		isRead := isReadStr == "true"
		query = query.Where("is_read = ?", isRead)
	}

	// Filter by type
	if notifType := c.Query("type"); notifType != "" {
		query = query.Where("type = ?", notifType)
	}

	// Pagination
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	var count int64
	query.Model(&models.Notification{}).Count(&count)

	var notifications []models.Notification
	if err := query.Limit(limit).Offset(offset).Find(&notifications).Error; err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to fetch notifications: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch notifications",
		})
	}

	log.Printf("✅ [NOTIFICATION] Found %d notifications for user %s", len(notifications), userID)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":  notifications,
		"count": count,
	})
}

// GetNotification gets a specific notification
func (h *NotificationHandler) GetNotification(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] GetNotification - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] GetNotification - Failed to get user ID: %v", err)
		return err
	}

	notificationID := c.Params("id")
	notifUUID, err := uuid.Parse(notificationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid notification ID format",
		})
	}

	db := database.GetDB()
	var notification models.Notification
	if err := db.Where("id = ? AND user_id = ?", notifUUID, userID).First(&notification).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Notification not found",
			})
		}
		log.Printf("🔴 [NOTIFICATION] Failed to fetch notification: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch notification",
		})
	}

	return c.Status(fiber.StatusOK).JSON(notification)
}

// MarkAsRead marks a notification as read
func (h *NotificationHandler) MarkAsRead(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] MarkAsRead - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] MarkAsRead - Failed to get user ID: %v", err)
		return err
	}

	notificationID := c.Params("id")
	notifUUID, err := uuid.Parse(notificationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid notification ID format",
		})
	}

	db := database.GetDB()
	var notification models.Notification
	if err := db.Where("id = ? AND user_id = ?", notifUUID, userID).First(&notification).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Notification not found",
			})
		}
		log.Printf("🔴 [NOTIFICATION] Failed to fetch notification: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch notification",
		})
	}

	if err := notification.MarkAsRead(db); err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to mark as read: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to mark notification as read",
		})
	}

	log.Printf("✅ [NOTIFICATION] Marked notification %s as read", notificationID)
	return c.Status(fiber.StatusOK).JSON(notification)
}

// MarkAllAsRead marks all notifications as read
func (h *NotificationHandler) MarkAllAsRead(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] MarkAllAsRead - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] MarkAllAsRead - Failed to get user ID: %v", err)
		return err
	}

	if err := h.notificationService.MarkAllAsRead(userID); err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to mark all as read: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to mark notifications as read",
		})
	}

	log.Printf("✅ [NOTIFICATION] Marked all notifications as read for user %s", userID)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "All notifications marked as read",
	})
}

// GetUnreadCount returns the count of unread notifications
func (h *NotificationHandler) GetUnreadCount(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] GetUnreadCount - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] GetUnreadCount - Failed to get user ID: %v", err)
		return err
	}

	count, err := h.notificationService.GetUnreadCount(userID)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to get unread count: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to get unread count",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"unread_count": count,
	})
}

// DeleteNotification deletes a notification
func (h *NotificationHandler) DeleteNotification(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] DeleteNotification - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] DeleteNotification - Failed to get user ID: %v", err)
		return err
	}

	notificationID := c.Params("id")
	notifUUID, err := uuid.Parse(notificationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid notification ID format",
		})
	}

	db := database.GetDB()
	result := db.Where("id = ? AND user_id = ?", notifUUID, userID).Delete(&models.Notification{})
	if result.Error != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to delete notification: %v", result.Error)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete notification",
		})
	}

	if result.RowsAffected == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Notification not found",
		})
	}

	log.Printf("✅ [NOTIFICATION] Deleted notification %s for user %s", notificationID, userID)
	return c.SendStatus(fiber.StatusNoContent)
}

// GetPreferences gets notification preferences for the user
func (h *NotificationHandler) GetPreferences(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] GetPreferences - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] GetPreferences - Failed to get user ID: %v", err)
		return err
	}

	db := database.GetDB()
	prefs, err := models.GetOrCreatePreference(db, userID)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to get preferences: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to get preferences",
		})
	}

	return c.Status(fiber.StatusOK).JSON(prefs)
}

// UpdatePreferencesRequest represents the request to update preferences
type UpdatePreferencesRequest struct {
	OrderNotifications     *bool   `json:"order_notifications,omitempty"`
	PaymentNotifications   *bool   `json:"payment_notifications,omitempty"`
	ChatNotifications      *bool   `json:"chat_notifications,omitempty"`
	ContentNotifications   *bool   `json:"content_notifications,omitempty"`
	SystemNotifications    *bool   `json:"system_notifications,omitempty"`
	MarketingNotifications *bool   `json:"marketing_notifications,omitempty"`
	PushEnabled            *bool   `json:"push_enabled,omitempty"`
	EmailEnabled           *bool   `json:"email_enabled,omitempty"`
	SMSEnabled             *bool   `json:"sms_enabled,omitempty"`
	QuietHoursEnabled      *bool   `json:"quiet_hours_enabled,omitempty"`
	QuietHoursStart        *string `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd          *string `json:"quiet_hours_end,omitempty"`
	QuietHoursTimezone     *string `json:"quiet_hours_timezone,omitempty"`
	Language               *string `json:"language,omitempty"`
}

// UpdatePreferences updates notification preferences
func (h *NotificationHandler) UpdatePreferences(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] UpdatePreferences - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] UpdatePreferences - Failed to get user ID: %v", err)
		return err
	}

	var req UpdatePreferencesRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [NOTIFICATION] UpdatePreferences - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	prefs, err := models.GetOrCreatePreference(db, userID)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to get preferences: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to get preferences",
		})
	}

	// Update only provided fields
	if req.OrderNotifications != nil {
		prefs.OrderNotifications = *req.OrderNotifications
	}
	if req.PaymentNotifications != nil {
		prefs.PaymentNotifications = *req.PaymentNotifications
	}
	if req.ChatNotifications != nil {
		prefs.ChatNotifications = *req.ChatNotifications
	}
	if req.ContentNotifications != nil {
		prefs.ContentNotifications = *req.ContentNotifications
	}
	if req.SystemNotifications != nil {
		prefs.SystemNotifications = *req.SystemNotifications
	}
	if req.MarketingNotifications != nil {
		prefs.MarketingNotifications = *req.MarketingNotifications
	}
	if req.PushEnabled != nil {
		prefs.PushEnabled = *req.PushEnabled
	}
	if req.EmailEnabled != nil {
		prefs.EmailEnabled = *req.EmailEnabled
	}
	if req.SMSEnabled != nil {
		prefs.SMSEnabled = *req.SMSEnabled
	}
	if req.QuietHoursEnabled != nil {
		prefs.QuietHoursEnabled = *req.QuietHoursEnabled
	}
	if req.QuietHoursStart != nil {
		prefs.QuietHoursStart = req.QuietHoursStart
	}
	if req.QuietHoursEnd != nil {
		prefs.QuietHoursEnd = req.QuietHoursEnd
	}
	if req.QuietHoursTimezone != nil {
		prefs.QuietHoursTimezone = req.QuietHoursTimezone
	}
	if req.Language != nil {
		prefs.Language = *req.Language
	}

	if err := db.Save(prefs).Error; err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to update preferences: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update preferences",
		})
	}

	log.Printf("✅ [NOTIFICATION] Updated preferences for user %s", userID)
	return c.Status(fiber.StatusOK).JSON(prefs)
}

// ListDevices lists all registered devices for the user
func (h *NotificationHandler) ListDevices(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] ListDevices - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] ListDevices - Failed to get user ID: %v", err)
		return err
	}

	db := database.GetDB()
	var devices []models.DeviceToken
	if err := db.Where("user_id = ?", userID).Order("last_used_at DESC").Find(&devices).Error; err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to fetch devices: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch devices",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":  devices,
		"count": len(devices),
	})
}

// GetQueueStats returns notification queue statistics (admin)
func (h *NotificationHandler) GetQueueStats(c *fiber.Ctx) error {
	log.Printf("🔵 [NOTIFICATION] GetQueueStats - Request received")

	stats, err := h.queueService.GetQueueStats(c.Context())
	if err != nil {
		log.Printf("🔴 [NOTIFICATION] Failed to get queue stats: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to get queue statistics",
		})
	}

	return c.Status(fiber.StatusOK).JSON(stats)
}
