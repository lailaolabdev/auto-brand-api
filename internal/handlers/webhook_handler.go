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
	log.Printf("🔵 [WEBHOOK] ═══════════════════════════════════════════════════════")
	log.Printf("🔵 [WEBHOOK] Facebook event received!")

	// Get raw body for signature verification
	body := c.Body()

	// 🔍 DEBUG: Log raw body for troubleshooting
	log.Printf("📦 [WEBHOOK] Raw body (%d bytes): %s", len(body), string(body))

	// Log headers for debugging
	log.Printf("📋 [WEBHOOK] Content-Type: %s", c.Get("Content-Type"))
	log.Printf("📋 [WEBHOOK] X-Hub-Signature-256: %s", truncateForLog(c.Get("X-Hub-Signature-256"), 30))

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

	// 🔍 DEBUG: Log parsed event details
	log.Printf("✅ [WEBHOOK] Parsed event - Object: %s, Entries: %d", event.Object, len(event.Entry))

	// Enqueue events asynchronously (non-blocking, fast)
	go h.enqueueFacebookEvents(event)

	// Facebook expects a 200 OK response quickly (< 15 seconds)
	// By enqueueing instead of processing, we return immediately
	log.Printf("🔵 [WEBHOOK] ═══════════════════════════════════════════════════════")
	return c.SendStatus(fiber.StatusOK)
}

// enqueueFacebookEvents enqueues all events from a webhook to Redis
// This is the key to handling millions of events - just push to queue and return
func (h *WebhookHandler) enqueueFacebookEvents(event services.FacebookWebhookEvent) {
	ctx := context.Background()

	log.Printf("📊 [WEBHOOK] Processing %d entries from webhook", len(event.Entry))

	for i, entry := range event.Entry {
		pageID := entry.ID
		log.Printf("📍 [WEBHOOK] Entry %d: PageID=%s, Messaging=%d, Changes=%d",
			i+1, pageID, len(entry.Messaging), len(entry.Changes))

		// Enqueue Messenger events to Redis queue
		for j, messaging := range entry.Messaging {
			log.Printf("💬 [WEBHOOK] Messenger event %d: Sender=%s, HasMessage=%v, HasPostback=%v",
				j+1, messaging.Sender.ID, messaging.Message != nil, messaging.Postback != nil)
			h.enqueueMessengerEvent(ctx, pageID, messaging)
		}

		// Log ALL changes (not just feed)
		for j, change := range entry.Changes {
			log.Printf("🔄 [WEBHOOK] Change %d: Field=%s", j+1, change.Field)

			if change.Field == "feed" {
				// 🔍 DEBUG: Log feed event details
				log.Printf("📰 [WEBHOOK] Feed event details: Item=%s, Verb=%s, PostID=%s, CommentID=%s, From=%s (%s)",
					change.Value.Item,
					change.Value.Verb,
					change.Value.PostID,
					change.Value.CommentID,
					change.Value.From.Name,
					change.Value.From.ID,
				)
				if change.Value.Message != "" {
					log.Printf("📰 [WEBHOOK] Feed message: %s", truncateForLog(change.Value.Message, 100))
				}
				h.enqueueFeedEvent(ctx, pageID, change.Value)
			} else {
				// Log other change types we're not handling yet
				log.Printf("⚠️ [WEBHOOK] Unhandled change field: %s (we only process 'feed' currently)", change.Field)
			}
		}
	}

	log.Printf("✅ [WEBHOOK] Finished processing all entries")
}

// enqueueMessengerEvent adds a Messenger event to the Redis queue
func (h *WebhookHandler) enqueueMessengerEvent(ctx context.Context, pageID string, event services.FacebookMessagingEvent) {
	senderID := event.Sender.ID

	// Skip if sender is the page itself (echo of our own message)
	if senderID == pageID {
		log.Printf("⏭️ [WEBHOOK] Skipping messenger event: Sender is the page itself (echo)")
		return
	}

	// Handle incoming message
	if event.Message != nil && event.Message.Text != "" {
		log.Printf("✅ [WEBHOOK] Processing incoming message from %s: %s", senderID, truncateForLog(event.Message.Text, 50))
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
			log.Printf("📥 [WEBHOOK] Message enqueued successfully from %s", senderID)
		}
	} else if event.Message != nil {
		log.Printf("⏭️ [WEBHOOK] Skipping message event: No text content (might be attachment/sticker)")
	}

	// Handle postback (button click)
	if event.Postback != nil {
		log.Printf("✅ [WEBHOOK] Processing postback from %s: Title=%s, Payload=%s",
			senderID, event.Postback.Title, event.Postback.Payload)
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
			log.Printf("📥 [WEBHOOK] Postback enqueued successfully from %s: %s", senderID, event.Postback.Title)
		}
	}

	// Log if no actionable event
	if event.Message == nil && event.Postback == nil {
		log.Printf("⏭️ [WEBHOOK] Messenger event has no message or postback (might be read receipt/delivery)")
	}
}

// enqueueFeedEvent adds a Feed event (comment) to the Redis queue
func (h *WebhookHandler) enqueueFeedEvent(ctx context.Context, pageID string, value services.FacebookChangeValue) {
	// Only process new comments - log why we skip other events
	if value.Item != "comment" {
		log.Printf("⏭️ [WEBHOOK] Skipping feed event: Item=%s (we only process 'comment', not '%s')",
			value.Item, value.Item)
		log.Printf("ℹ️ [WEBHOOK] This is normal - we received a '%s' event which is not actionable for comments", value.Item)
		return
	}

	if value.Verb != "add" {
		log.Printf("⏭️ [WEBHOOK] Skipping comment event: Verb=%s (we only process 'add', not '%s')",
			value.Verb, value.Verb)
		return
	}

	log.Printf("✅ [WEBHOOK] Processing new comment: Item=%s, Verb=%s", value.Item, value.Verb)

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
