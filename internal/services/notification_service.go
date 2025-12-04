package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/config"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// NotificationService handles push notifications via FCM
type NotificationService struct {
	cfg        *config.FCMConfig
	httpClient *http.Client
	isMock     bool
	db         *gorm.DB
}

// NewNotificationService creates a new notification service
func NewNotificationService(cfg *config.FCMConfig, db *gorm.DB) *NotificationService {
	isMock := cfg.ServerKey == "" && cfg.ProjectID == ""
	if isMock {
		log.Println("⚠️ Notification service running in MOCK mode. Set FCM_SERVER_KEY or FCM_PROJECT_ID for live push notifications.")
	}
	return &NotificationService{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		isMock:     isMock,
		db:         db,
	}
}

// IsConfigured returns true if FCM is properly configured
func (s *NotificationService) IsConfigured() bool {
	return !s.isMock
}

// NotificationPayload represents the payload to queue for sending
type NotificationPayload struct {
	UserID    uuid.UUID                   `json:"user_id"`
	BrandID   *uuid.UUID                  `json:"brand_id,omitempty"`
	Type      models.NotificationType     `json:"type"`
	Priority  models.NotificationPriority `json:"priority"`
	Title     string                      `json:"title"`
	Body      string                      `json:"body"`
	ImageURL  *string                     `json:"image_url,omitempty"`
	Data      map[string]string           `json:"data,omitempty"`
	ExpiresIn *time.Duration              `json:"expires_in,omitempty"` // Optional expiry duration
}

// FCMMessage represents Firebase Cloud Messaging message structure
type FCMMessage struct {
	To              string            `json:"to,omitempty"`               // Device token
	RegistrationIDs []string          `json:"registration_ids,omitempty"` // Multiple tokens
	Priority        string            `json:"priority,omitempty"`         // "high" or "normal"
	Notification    FCMNotification   `json:"notification"`
	Data            map[string]string `json:"data,omitempty"`
	Android         *FCMAndroidConfig `json:"android,omitempty"`
	APNS            *FCMAPNSConfig    `json:"apns,omitempty"`
}

// FCMNotification represents the notification payload
type FCMNotification struct {
	Title       string `json:"title"`
	Body        string `json:"body"`
	ImageURL    string `json:"image,omitempty"`
	Sound       string `json:"sound,omitempty"`
	Badge       string `json:"badge,omitempty"`
	ClickAction string `json:"click_action,omitempty"`
}

// FCMAndroidConfig represents Android-specific configuration
type FCMAndroidConfig struct {
	Priority     string                  `json:"priority,omitempty"` // "high" or "normal"
	Notification *FCMAndroidNotification `json:"notification,omitempty"`
}

// FCMAndroidNotification represents Android notification options
type FCMAndroidNotification struct {
	ChannelID   string `json:"channel_id,omitempty"`
	Sound       string `json:"sound,omitempty"`
	ClickAction string `json:"click_action,omitempty"`
	Tag         string `json:"tag,omitempty"`
}

// FCMAPNSConfig represents iOS-specific configuration
type FCMAPNSConfig struct {
	Payload *FCMAPNSPayload `json:"payload,omitempty"`
}

// FCMAPNSPayload represents iOS notification payload
type FCMAPNSPayload struct {
	Aps *FCMAPSAlert `json:"aps,omitempty"`
}

// FCMAPSAlert represents iOS APS alert
type FCMAPSAlert struct {
	Sound            string `json:"sound,omitempty"`
	Badge            int    `json:"badge,omitempty"`
	ContentAvailable int    `json:"content-available,omitempty"`
	MutableContent   int    `json:"mutable-content,omitempty"`
}

// FCMResponse represents FCM API response
type FCMResponse struct {
	MulticastID int64       `json:"multicast_id"`
	Success     int         `json:"success"`
	Failure     int         `json:"failure"`
	Results     []FCMResult `json:"results"`
}

// FCMResult represents individual send result
type FCMResult struct {
	MessageID      string `json:"message_id,omitempty"`
	RegistrationID string `json:"registration_id,omitempty"` // New token if updated
	Error          string `json:"error,omitempty"`
}

// CreateAndQueue creates a notification and queues it for sending
func (s *NotificationService) CreateAndQueue(ctx context.Context, payload NotificationPayload) (*models.Notification, error) {
	// Create notification in database (inbox)
	notification := &models.Notification{
		UserID:   payload.UserID,
		BrandID:  payload.BrandID,
		Type:     payload.Type,
		Priority: payload.Priority,
		Title:    payload.Title,
		Body:     payload.Body,
		ImageURL: payload.ImageURL,
		IsRead:   false,
		IsSent:   false,
	}

	// Convert data to JSON
	if payload.Data != nil {
		dataJSON, err := json.Marshal(payload.Data)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal notification data: %w", err)
		}
		notification.Data = datatypes.JSON(dataJSON)
	}

	// Set expiry if provided
	if payload.ExpiresIn != nil {
		expiresAt := time.Now().UTC().Add(*payload.ExpiresIn)
		notification.ExpiresAt = &expiresAt
	}

	// Save to database
	if err := s.db.Create(notification).Error; err != nil {
		return nil, fmt.Errorf("failed to create notification: %w", err)
	}

	// Queue for push notification
	if err := s.queueNotification(notification.ID); err != nil {
		log.Printf("⚠️ [NOTIFICATION] Failed to queue notification %s: %v", notification.ID, err)
		// Don't fail - notification is still in inbox
	}

	return notification, nil
}

// queueNotification adds notification to Redis queue for async processing
func (s *NotificationService) queueNotification(notificationID uuid.UUID) error {
	ctx := context.Background()
	queueKey := "notifications:pending"

	// Add to Redis list (queue)
	return RedisClient.RPush(ctx, queueKey, notificationID.String()).Err()
}

// SendToUser sends a push notification to all devices of a user
func (s *NotificationService) SendToUser(ctx context.Context, userID uuid.UUID, notification *models.Notification) error {
	// Check user preferences
	prefs, err := models.GetOrCreatePreference(s.db, userID)
	if err != nil {
		return fmt.Errorf("failed to get notification preferences: %w", err)
	}

	// Check if user wants this type of notification
	if !prefs.ShouldNotify(notification.Type) {
		log.Printf("🔵 [NOTIFICATION] User %s opted out of %s notifications", userID, notification.Type)
		return nil
	}

	// Check quiet hours
	if prefs.IsQuietHours(time.Now().UTC()) {
		log.Printf("🔵 [NOTIFICATION] User %s is in quiet hours, delaying notification", userID)
		// Could implement delayed sending here
		return nil
	}

	// Get user's device tokens
	var deviceTokens []models.DeviceToken
	if err := s.db.Where("user_id = ? AND is_active = ?", userID, true).Find(&deviceTokens).Error; err != nil {
		return fmt.Errorf("failed to get device tokens: %w", err)
	}

	if len(deviceTokens) == 0 {
		log.Printf("⚠️ [NOTIFICATION] No active device tokens for user %s", userID)
		return nil
	}

	// Build notification data
	data := make(map[string]string)
	if notification.Data != nil {
		_ = json.Unmarshal(notification.Data, &data)
	}
	data["notification_id"] = notification.ID.String()
	data["type"] = string(notification.Type)
	if notification.BrandID != nil {
		data["brand_id"] = notification.BrandID.String()
	}

	// Send to each device
	var sentCount int
	var failedTokens []string

	for _, token := range deviceTokens {
		err := s.sendPush(ctx, token.FCMToken, notification, data, token.Platform)
		if err != nil {
			log.Printf("🔴 [NOTIFICATION] Failed to send to device %s: %v", token.DeviceID, err)
			failedTokens = append(failedTokens, token.ID.String())

			// Check if token is invalid and should be deactivated
			if isInvalidTokenError(err.Error()) {
				token.IsActive = false
				s.db.Save(&token)
			}
		} else {
			sentCount++
			// Update last used
			token.Touch(s.db)
		}
	}

	// Mark notification as sent if at least one succeeded
	if sentCount > 0 {
		notification.MarkAsSent(s.db)
		log.Printf("✅ [NOTIFICATION] Sent notification %s to %d/%d devices", notification.ID, sentCount, len(deviceTokens))
	} else {
		errMsg := fmt.Sprintf("Failed to send to all %d devices", len(deviceTokens))
		notification.MarkAsFailed(s.db, errMsg)
	}

	return nil
}

// sendPush sends a push notification to a specific device
func (s *NotificationService) sendPush(ctx context.Context, fcmToken string, notification *models.Notification, data map[string]string, platform models.DevicePlatform) error {
	if s.isMock {
		log.Printf("🔵 [NOTIFICATION_MOCK] Would send to %s: %s - %s", platform, notification.Title, notification.Body)
		return nil
	}

	// Build FCM message
	msg := FCMMessage{
		To:       fcmToken,
		Priority: s.getPriority(notification.Priority),
		Notification: FCMNotification{
			Title: notification.Title,
			Body:  notification.Body,
			Sound: "default",
		},
		Data: data,
	}

	// Add image if present
	if notification.ImageURL != nil {
		msg.Notification.ImageURL = *notification.ImageURL
	}

	// Platform-specific config
	switch platform {
	case models.DevicePlatformAndroid:
		msg.Android = &FCMAndroidConfig{
			Priority: s.getPriority(notification.Priority),
			Notification: &FCMAndroidNotification{
				ChannelID: s.getChannelID(notification.Type),
				Sound:     "default",
			},
		}
	case models.DevicePlatformIOS:
		msg.APNS = &FCMAPNSConfig{
			Payload: &FCMAPNSPayload{
				Aps: &FCMAPSAlert{
					Sound:            "default",
					ContentAvailable: 1,
				},
			},
		}
	}

	// Send to FCM
	return s.sendToFCM(ctx, msg)
}

// sendToFCM sends the message to Firebase Cloud Messaging
func (s *NotificationService) sendToFCM(ctx context.Context, msg FCMMessage) error {
	jsonBody, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal FCM message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", "https://fcm.googleapis.com/fcm/send", bytes.NewBuffer(jsonBody))
	if err != nil {
		return fmt.Errorf("failed to create FCM request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "key="+s.cfg.ServerKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send FCM request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("FCM returned status %d: %s", resp.StatusCode, string(body))
	}

	var fcmResp FCMResponse
	if err := json.Unmarshal(body, &fcmResp); err != nil {
		return fmt.Errorf("failed to parse FCM response: %w", err)
	}

	if fcmResp.Failure > 0 {
		for _, result := range fcmResp.Results {
			if result.Error != "" {
				return fmt.Errorf("FCM error: %s", result.Error)
			}
		}
	}

	return nil
}

// SendToMultipleUsers sends notification to multiple users at once
func (s *NotificationService) SendToMultipleUsers(ctx context.Context, userIDs []uuid.UUID, payload NotificationPayload) error {
	for _, userID := range userIDs {
		p := payload
		p.UserID = userID
		if _, err := s.CreateAndQueue(ctx, p); err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to queue notification for user %s: %v", userID, err)
		}
	}
	return nil
}

// SendToBrandOwner sends a notification to the owner of a brand
func (s *NotificationService) SendToBrandOwner(ctx context.Context, brandID uuid.UUID, payload NotificationPayload) error {
	// Get brand to find owner
	var brand models.BrandProfile
	if err := s.db.First(&brand, brandID).Error; err != nil {
		return fmt.Errorf("failed to find brand %s: %w", brandID, err)
	}

	payload.UserID = brand.UserID
	payload.BrandID = &brandID
	_, err := s.CreateAndQueue(ctx, payload)
	return err
}

// GetUnreadCount returns the count of unread notifications for a user
func (s *NotificationService) GetUnreadCount(userID uuid.UUID) (int64, error) {
	var count int64
	err := s.db.Model(&models.Notification{}).Where("user_id = ? AND is_read = ?", userID, false).Count(&count).Error
	return count, err
}

// MarkAllAsRead marks all notifications for a user as read
func (s *NotificationService) MarkAllAsRead(userID uuid.UUID) error {
	now := time.Now().UTC()
	return s.db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Updates(map[string]interface{}{
			"is_read": true,
			"read_at": now,
		}).Error
}

// DeleteExpired deletes expired notifications
func (s *NotificationService) DeleteExpired() (int64, error) {
	result := s.db.Where("expires_at IS NOT NULL AND expires_at < ?", time.Now().UTC()).Delete(&models.Notification{})
	return result.RowsAffected, result.Error
}

// Helper functions

func (s *NotificationService) getPriority(priority models.NotificationPriority) string {
	switch priority {
	case models.NotificationPriorityHigh:
		return "high"
	default:
		return "normal"
	}
}

func (s *NotificationService) getChannelID(notificationType models.NotificationType) string {
	switch notificationType {
	case models.NotificationTypeOrder, models.NotificationTypePayment:
		return "orders"
	case models.NotificationTypeChat:
		return "messages"
	case models.NotificationTypeContent:
		return "content"
	default:
		return "default"
	}
}

func isInvalidTokenError(errMsg string) bool {
	invalidErrors := []string{
		"NotRegistered",
		"InvalidRegistration",
		"MismatchSenderId",
	}
	for _, e := range invalidErrors {
		if errMsg == e {
			return true
		}
	}
	return false
}

// --- Convenience methods for common notifications ---

// NotifyNewOrder sends a new order notification to brand owner
func (s *NotificationService) NotifyNewOrder(ctx context.Context, brandID, orderID uuid.UUID, orderNumber string, total float64, currency string) error {
	return s.SendToBrandOwner(ctx, brandID, NotificationPayload{
		Type:     models.NotificationTypeOrder,
		Priority: models.NotificationPriorityHigh,
		Title:    "🛒 New Order!",
		Body:     fmt.Sprintf("Order %s - %s %.2f", orderNumber, currency, total),
		Data: map[string]string{
			"order_id":  orderID.String(),
			"deep_link": "/orders/" + orderID.String(),
			"action":    "view_order",
		},
	})
}

// NotifyPaymentReceived sends a payment confirmation notification
func (s *NotificationService) NotifyPaymentReceived(ctx context.Context, brandID, orderID uuid.UUID, orderNumber string, amount float64, currency string) error {
	return s.SendToBrandOwner(ctx, brandID, NotificationPayload{
		Type:     models.NotificationTypePayment,
		Priority: models.NotificationPriorityHigh,
		Title:    "💰 Payment Received!",
		Body:     fmt.Sprintf("Order %s paid - %s %.2f", orderNumber, currency, amount),
		Data: map[string]string{
			"order_id":  orderID.String(),
			"deep_link": "/orders/" + orderID.String(),
			"action":    "view_order",
		},
	})
}

// NotifyContentPlanComplete sends a content plan completion notification
func (s *NotificationService) NotifyContentPlanComplete(ctx context.Context, userID, brandID, planID uuid.UUID, postsGenerated int) error {
	bID := brandID
	return s.CreateAndQueueForUser(ctx, userID, NotificationPayload{
		BrandID:  &bID,
		Type:     models.NotificationTypeContent,
		Priority: models.NotificationPriorityNormal,
		Title:    "✨ Content Plan Ready!",
		Body:     fmt.Sprintf("%d posts generated and ready for review", postsGenerated),
		Data: map[string]string{
			"plan_id":   planID.String(),
			"deep_link": "/content-plans/" + planID.String(),
			"action":    "view_plan",
		},
	})
}

// NotifyNewConversation sends a new conversation notification
func (s *NotificationService) NotifyNewConversation(ctx context.Context, brandID, conversationID uuid.UUID, customerName, platform string) error {
	return s.SendToBrandOwner(ctx, brandID, NotificationPayload{
		Type:     models.NotificationTypeChat,
		Priority: models.NotificationPriorityNormal,
		Title:    fmt.Sprintf("💬 New message from %s", platform),
		Body:     fmt.Sprintf("%s started a conversation", customerName),
		Data: map[string]string{
			"conversation_id": conversationID.String(),
			"deep_link":       "/conversations/" + conversationID.String(),
			"platform":        platform,
			"action":          "view_conversation",
		},
	})
}

// CreateAndQueueForUser is a helper that sets the UserID directly
func (s *NotificationService) CreateAndQueueForUser(ctx context.Context, userID uuid.UUID, payload NotificationPayload) error {
	payload.UserID = userID
	_, err := s.CreateAndQueue(ctx, payload)
	return err
}
