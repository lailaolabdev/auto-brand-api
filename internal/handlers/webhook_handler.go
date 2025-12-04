package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// WebhookHandler handles social media webhook events
type WebhookHandler struct {
	facebookService    *services.FacebookService
	conversationAI     *services.ConversationAIService
	webhookVerifyToken string
	encryptionKey      string // For decrypting stored access tokens
}

// NewWebhookHandler creates a new WebhookHandler
func NewWebhookHandler(
	facebookService *services.FacebookService,
	conversationAI *services.ConversationAIService,
	webhookVerifyToken string,
	encryptionKey string,
) *WebhookHandler {
	return &WebhookHandler{
		facebookService:    facebookService,
		conversationAI:     conversationAI,
		webhookVerifyToken: webhookVerifyToken,
		encryptionKey:      encryptionKey,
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
func (h *WebhookHandler) HandleFacebookWebhook(c *fiber.Ctx) error {
	log.Printf("🔵 [WEBHOOK] Facebook event received")

	// Get raw body for signature verification
	body := c.Body()

	// Verify signature (optional but recommended in production)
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

	// Process the event asynchronously to respond quickly to Facebook
	go h.processFacebookEvent(event)

	// Facebook expects a 200 OK response quickly
	return c.SendStatus(fiber.StatusOK)
}

// processFacebookEvent processes the Facebook webhook event
func (h *WebhookHandler) processFacebookEvent(event services.FacebookWebhookEvent) {
	ctx := context.Background()

	for _, entry := range event.Entry {
		pageID := entry.ID

		// Process Messenger events
		for _, messaging := range entry.Messaging {
			h.processMessengerEvent(ctx, pageID, messaging)
		}

		// Process Feed events (comments)
		for _, change := range entry.Changes {
			if change.Field == "feed" {
				h.processFeedEvent(ctx, pageID, change.Value)
			}
		}
	}
}

// processMessengerEvent handles Messenger messages
func (h *WebhookHandler) processMessengerEvent(ctx context.Context, pageID string, event services.FacebookMessagingEvent) {
	senderID := event.Sender.ID

	// Skip if sender is the page itself (echo of our own message)
	if senderID == pageID {
		return
	}

	log.Printf("🔵 [WEBHOOK] Messenger event from %s to page %s", senderID, pageID)

	// Handle incoming message
	if event.Message != nil {
		h.handleIncomingMessage(ctx, pageID, senderID, event.Message.Text, event.Message.MID, "messenger", nil)
	}

	// Handle postback (button click)
	if event.Postback != nil {
		h.handlePostback(ctx, pageID, senderID, event.Postback)
	}
}

// processFeedEvent handles feed events (comments)
func (h *WebhookHandler) processFeedEvent(ctx context.Context, pageID string, value services.FacebookChangeValue) {
	// Only process new comments
	if value.Item != "comment" || value.Verb != "add" {
		return
	}

	log.Printf("🔵 [WEBHOOK] New comment on page %s from %s: %s", pageID, value.From.Name, value.Message)

	// Handle the comment as a message
	h.handleIncomingMessage(ctx, pageID, value.From.ID, value.Message, value.CommentID, "facebook", &value.PostID)
}

// handleIncomingMessage processes an incoming message (from Messenger or comment)
func (h *WebhookHandler) handleIncomingMessage(
	ctx context.Context,
	pageID string,
	senderID string,
	message string,
	messageID string,
	platform string,
	postID *string,
) {
	if message == "" {
		log.Printf("⚠️ [WEBHOOK] Empty message, skipping")
		return
	}

	log.Printf("📨 [WEBHOOK] Processing message: %s", truncateForLog(message, 100))

	db := database.GetDB()

	// Find the social connection for this page
	var connection models.SocialConnection
	if err := db.Where("provider_account_id = ? AND platform = ?", pageID, "facebook").First(&connection).Error; err != nil {
		log.Printf("⚠️ [WEBHOOK] No social connection found for page %s", pageID)
		return
	}

	// Get the brand and user
	var brand models.BrandProfile
	if err := db.Preload("User").First(&brand, connection.BrandID).Error; err != nil {
		log.Printf("🔴 [WEBHOOK] Brand not found for connection %s", connection.ID)
		return
	}

	// Get brand's products for context
	var products []models.Product
	db.Where("brand_id = ? AND status = ?", brand.ID, "active").Limit(20).Find(&products)

	// Find or create conversation
	conv, err := h.findOrCreateConversation(ctx, &brand, senderID, platform, postID)
	if err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to get/create conversation: %v", err)
		return
	}

	// Save incoming message
	customerMsg := models.ConversationMessage{
		ConversationID:    conv.ID,
		Sender:            models.SenderCustomer,
		Type:              models.TypeText,
		Content:           message,
		PlatformMessageID: &messageID,
	}

	// Analyze the message with AI
	analysisResult, err := h.conversationAI.AnalyzeMessage(ctx, &services.MessageAnalysisRequest{
		Message:        message,
		BrandName:      brand.Name,
		BrandIndustry:  brand.Industry,
		BrandTone:      brand.Tone,
		Products:       products,
		RecentMessages: getRecentMessages(conv),
	})

	if err != nil {
		log.Printf("⚠️ [WEBHOOK] Message analysis failed: %v", err)
	} else {
		// Store analysis results
		customerMsg.DetectedIntent = &analysisResult.Intent
		customerMsg.IntentConfidence = &analysisResult.IntentConfidence
		customerMsg.DetectedLanguage = &analysisResult.Language
		customerMsg.SentimentScore = &analysisResult.Sentiment

		if len(analysisResult.ExtractedProducts) > 0 {
			entitiesJSON, _ := json.Marshal(models.ExtractedEntities{
				Products:    convertToExtractedProducts(analysisResult.ExtractedProducts, products),
				Quantity:    analysisResult.ExtractedQuantity,
				PhoneNumber: analysisResult.ExtractedPhone,
				Address:     analysisResult.ExtractedAddress,
				Size:        analysisResult.ExtractedSize,
				Color:       analysisResult.ExtractedColor,
			})
			customerMsg.ExtractedEntities = datatypes.JSON(entitiesJSON)
		}

		// Update conversation language if detected
		if conv.DetectedLanguage == nil || *conv.DetectedLanguage != analysisResult.Language {
			conv.DetectedLanguage = &analysisResult.Language
		}
		conv.LastIntent = (*string)(&analysisResult.Intent)
	}

	// Save customer message
	if err := db.Create(&customerMsg).Error; err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to save customer message: %v", err)
	}

	// Update conversation
	now := time.Now()
	conv.MessageCount++
	conv.LastMessageAt = &now
	conv.LastCustomerMsg = &now
	db.Save(conv)

	// Generate AI response
	intent := models.IntentUnknown
	if analysisResult != nil {
		intent = analysisResult.Intent
	}

	preferredLang := "en"
	if conv.DetectedLanguage != nil {
		preferredLang = *conv.DetectedLanguage
	}

	var currentProduct *models.Product
	if conv.CurrentProduct != nil {
		for _, p := range products {
			if p.ID == *conv.CurrentProduct {
				currentProduct = &p
				break
			}
		}
	}

	responseResult, err := h.conversationAI.GenerateResponse(ctx, &services.ResponseGenerationRequest{
		ConversationID:      conv.ID,
		CustomerMessage:     message,
		Intent:              intent,
		ConversationState:   conv.State,
		PreferredLanguage:   preferredLang,
		BrandName:           brand.Name,
		BrandIndustry:       brand.Industry,
		BrandTone:           brand.Tone,
		CurrentProduct:      currentProduct,
		Products:            products,
		ConversationHistory: getRecentMessages(conv),
	})

	if err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to generate response: %v", err)
		return
	}

	// Save AI response message
	aiMsg := models.ConversationMessage{
		ConversationID:   conv.ID,
		Sender:           models.SenderAI,
		Type:             models.TypeText,
		Content:          responseResult.Message,
		DetectedLanguage: &responseResult.Language,
	}

	if len(responseResult.QuickReplies) > 0 {
		quickRepliesJSON, _ := json.Marshal(responseResult.QuickReplies)
		aiMsg.QuickReplies = datatypes.JSON(quickRepliesJSON)
	}

	if err := db.Create(&aiMsg).Error; err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to save AI message: %v", err)
	}

	// Update conversation state if suggested
	if responseResult.SuggestedState != "" && responseResult.SuggestedState != conv.State {
		conv.State = responseResult.SuggestedState
		db.Save(conv)
	}

	// Update first response time if this is the first response
	if conv.FirstResponseAt == nil {
		conv.FirstResponseAt = &now
		db.Save(conv)
	}

	// Send the response via Facebook API
	h.sendResponse(ctx, &connection, senderID, platform, responseResult, postID, messageID)

	log.Printf("✅ [WEBHOOK] Message processed and response sent for conversation %s", conv.ID)
}

// findOrCreateConversation finds an existing conversation or creates a new one
func (h *WebhookHandler) findOrCreateConversation(
	ctx context.Context,
	brand *models.BrandProfile,
	customerID string,
	platform string,
	postID *string,
) (*models.Conversation, error) {
	db := database.GetDB()

	var conv models.Conversation
	query := db.Where("brand_id = ? AND customer_platform_id = ? AND platform = ?", brand.ID, customerID, platform)

	// If it's a post comment, check for existing conversation on that post
	if postID != nil {
		query = query.Where("post_id = ?", *postID)
	}

	// Find recent conversation (within 24 hours)
	query = query.Where("last_message_at > ?", time.Now().Add(-24*time.Hour))

	err := query.Order("created_at DESC").First(&conv).Error
	if err == nil {
		return &conv, nil
	}

	// Create new conversation
	log.Printf("🆕 [WEBHOOK] Creating new conversation for customer %s on %s", customerID, platform)

	conv = models.Conversation{
		BrandID:            brand.ID,
		UserID:             brand.UserID,
		Platform:           models.ConversationPlatform(platform),
		CustomerPlatformID: customerID,
		PostID:             postID,
		State:              models.StateNew,
	}

	if err := db.Create(&conv).Error; err != nil {
		return nil, err
	}

	return &conv, nil
}

// sendResponse sends the AI response via the appropriate channel
func (h *WebhookHandler) sendResponse(
	ctx context.Context,
	connection *models.SocialConnection,
	recipientID string,
	platform string,
	response *services.GeneratedResponse,
	postID *string,
	replyToMessageID string,
) {
	// Get page access token from connection
	accessToken, err := connection.DecryptToken(h.encryptionKey)
	if err != nil {
		log.Printf("🔴 [WEBHOOK] Failed to decrypt access token: %v", err)
		return
	}

	if platform == "messenger" {
		// Send via Messenger
		message := &services.MessengerMessage{
			Text: response.Message,
		}

		// Add quick replies if present
		if len(response.QuickReplies) > 0 {
			quickReplies := make([]services.QuickReply, len(response.QuickReplies))
			for i, qr := range response.QuickReplies {
				quickReplies[i] = services.QuickReply{
					ContentType: "text",
					Title:       qr.Title,
					Payload:     qr.Payload,
				}
			}
			message.QuickReplies = quickReplies
		}

		_, err = h.facebookService.SendMessengerMessage(ctx, accessToken, recipientID, message)
		if err != nil {
			log.Printf("🔴 [WEBHOOK] Failed to send Messenger message: %v", err)
		}
	} else {
		// Send as comment reply
		_, err = h.facebookService.SendCommentReply(ctx, accessToken, replyToMessageID, response.Message)
		if err != nil {
			log.Printf("🔴 [WEBHOOK] Failed to send comment reply: %v", err)
		}
	}
}

// handlePostback handles button click postbacks
func (h *WebhookHandler) handlePostback(ctx context.Context, pageID string, senderID string, postback *services.FacebookPostback) {
	log.Printf("🔵 [WEBHOOK] Postback from %s: %s (%s)", senderID, postback.Title, postback.Payload)

	// Handle different postback payloads
	switch postback.Payload {
	case "GET_STARTED":
		// Welcome message flow
		h.handleIncomingMessage(ctx, pageID, senderID, "เริ่มต้น", "", "messenger", nil)
	case "ORDER_NOW":
		h.handleIncomingMessage(ctx, pageID, senderID, "ต้องการสั่งซื้อ", "", "messenger", nil)
	case "CHECK_PRICE":
		h.handleIncomingMessage(ctx, pageID, senderID, "ราคาเท่าไหร่", "", "messenger", nil)
	default:
		// Treat as regular message
		h.handleIncomingMessage(ctx, pageID, senderID, postback.Title, "", "messenger", nil)
	}
}

// Helper functions

func getRecentMessages(conv *models.Conversation) []string {
	if conv == nil || len(conv.Messages) == 0 {
		return nil
	}

	// Get last 5 messages
	messages := conv.Messages
	if len(messages) > 5 {
		messages = messages[len(messages)-5:]
	}

	result := make([]string, len(messages))
	for i, msg := range messages {
		sender := "Customer"
		if msg.Sender == models.SenderAI {
			sender = "Assistant"
		}
		result[i] = fmt.Sprintf("%s: %s", sender, msg.Content)
	}
	return result
}

func convertToExtractedProducts(ids []uuid.UUID, products []models.Product) []models.ExtractedProduct {
	result := make([]models.ExtractedProduct, 0)
	for _, id := range ids {
		for _, p := range products {
			if p.ID == id {
				name := "Product"
				if p.Name != nil {
					name = *p.Name
				}
				result = append(result, models.ExtractedProduct{
					ProductID:  id,
					Name:       name,
					Confidence: 0.9,
				})
				break
			}
		}
	}
	return result
}

func truncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
