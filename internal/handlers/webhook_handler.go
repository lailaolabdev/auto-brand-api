package handlers

import (
	"context"
	"encoding/json"
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
)

// WebhookHandler handles social media webhook events
// Uses Redis queue for scalability - can handle millions of events
type WebhookHandler struct {
	facebookService    *services.FacebookService
	webhookVerifyToken string
	queueService       *services.WebhookQueueService // Redis queue for scalability
}

// NewWebhookHandler creates a new WebhookHandler
func NewWebhookHandler(
	facebookService *services.FacebookService,
	webhookVerifyToken string,
	queueService *services.WebhookQueueService,
) *WebhookHandler {
	return &WebhookHandler{
		facebookService:    facebookService,
		webhookVerifyToken: webhookVerifyToken,
		queueService:       queueService,
	}
}

// VerifyFacebookWebhook handles the Facebook webhook verification challenge
// Facebook sends a GET request to verify the webhook endpoint
func (h *WebhookHandler) VerifyFacebookWebhook(c *fiber.Ctx) error {
	log.Printf("🔵 [WEBHOOK] Facebook verification request received")

	mode := c.Query("hub.mode")
	token := c.Query("hub.verify_token")
	challenge := c.Query("hub.challenge")

	log.Printf("📝 [WEBHOOK] Mode: %s, Token: %s, Challenge: %s", mode, token, challenge)

	if mode == "subscribe" && token == h.webhookVerifyToken {
		log.Printf("✅ [WEBHOOK] Facebook webhook verified successfully")
		return c.SendString(challenge)
	}

	log.Printf("🔴 [WEBHOOK] Facebook webhook verification failed - token mismatch")
	return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
		"error": "Verification failed",
	})
}

// HandleFacebookWebhook processes incoming Facebook webhook events
// Returns 200 OK immediately and enqueues events for async processing
// This design can handle millions of webhooks without timeouts
func (h *WebhookHandler) HandleFacebookWebhook(c *fiber.Ctx) error {
	log.Printf("🔵 [WEBHOOK] Facebook event received")

	// Get raw body for signature verification
	body := c.Body()

	// Verify signature (recommended in production)
	signature := c.Get("X-Hub-Signature-256")
	if signature != "" && !h.facebookService.VerifyWebhookSignature(signature, body) {
		log.Printf("🔴 [WEBHOOK] Invalid signature")
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid signature",
		})
	}

	// Parse the webhook event
	var event services.FacebookWebhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to parse event: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid event format",
		})
	}

	// Enqueue events asynchronously (non-blocking, fast)
	go h.enqueueFacebookEvents(event)

	// Facebook expects a 200 OK response quickly (< 15 seconds)
	// By enqueueing instead of processing, we return immediately
	return c.SendStatus(fiber.StatusOK)
}

// enqueueFacebookEvents enqueues all events from a webhook to Redis
// This is the key to handling millions of events - just push to queue and return
func (h *WebhookHandler) enqueueFacebookEvents(event services.FacebookWebhookEvent) {
	ctx := context.Background()

	for _, entry := range event.Entry {
		pageID := entry.ID

		// Enqueue Messenger events to Redis queue
		for _, messaging := range entry.Messaging {
			h.enqueueMessengerEvent(ctx, pageID, messaging)
		}

		// Enqueue Feed events (comments) to Redis queue
		for _, change := range entry.Changes {
			if change.Field == "feed" {
				h.enqueueFeedEvent(ctx, pageID, change.Value)
			}
		}
	}
}

// enqueueMessengerEvent adds a Messenger event to the Redis queue
func (h *WebhookHandler) enqueueMessengerEvent(ctx context.Context, pageID string, event services.FacebookMessagingEvent) {
	senderID := event.Sender.ID

	// Skip if sender is the page itself (echo of our own message)
	if senderID == pageID {
		return
	}

	// Handle incoming message
	if event.Message != nil && event.Message.Text != "" {
		if err := h.queueService.EnqueueFacebookMessage(
			ctx,
			pageID,
			senderID,
			event.Message.MID,
			event.Message.Text,
			event.Timestamp,
		); err != nil {
			log.Printf("🔴 [WEBHOOK] Failed to enqueue message: %v", err)
		} else {
			log.Printf("📥 [WEBHOOK] Message enqueued from %s", senderID)
		}
	}

	// Handle postback (button click)
	if event.Postback != nil {
		if err := h.queueService.EnqueueFacebookPostback(
			ctx,
			pageID,
			senderID,
			event.Postback.Title,
			event.Postback.Payload,
			event.Timestamp,
		); err != nil {
			log.Printf("🔴 [WEBHOOK] Failed to enqueue postback: %v", err)
		} else {
			log.Printf("📥 [WEBHOOK] Postback enqueued from %s: %s", senderID, event.Postback.Title)
		}
	}
}

// enqueueFeedEvent adds a Feed event (comment) to the Redis queue
func (h *WebhookHandler) enqueueFeedEvent(ctx context.Context, pageID string, value services.FacebookChangeValue) {
	// Only process new comments
	if value.Item != "comment" || value.Verb != "add" {
		return
	}

	if err := h.queueService.EnqueueFacebookComment(
		ctx,
		pageID,
		value.From.ID,
		value.From.Name,
		value.CommentID,
		value.PostID,
		value.Message,
		value.CreatedTime,
	); err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to enqueue comment: %v", err)
	} else {
		log.Printf("📥 [WEBHOOK] Comment enqueued from %s: %s", value.From.Name, truncateForLog(value.Message, 50))
	}
}

// GetQueueStats returns queue statistics (for monitoring)
func (h *WebhookHandler) GetQueueStats(c *fiber.Ctx) error {
	ctx := context.Background()

	stats, err := h.queueService.GetQueueStats(ctx)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to get queue stats",
		})
	}

	return c.JSON(stats)
}

// Helper function
func truncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
