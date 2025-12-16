package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// WebhookWorker processes webhook events from the Redis queue
// Designed to handle millions of messages with multiple worker instances
type WebhookWorker struct {
	queueService        *services.WebhookQueueService
	facebookService     *services.FacebookService
	conversationAI      *services.ConversationAIService
	autoOrderService    *services.AutoOrderService
	notificationService *services.NotificationService
	notificationQueue   *services.NotificationQueueService
	wsHub               *services.WebSocketHub
	encryptionKey       string
	numWorkers          int
	stopChan            chan struct{}
	wg                  sync.WaitGroup
	running             bool
	mu                  sync.Mutex

	// Metrics
	processedCount   int64
	errorCount       int64
	autoOrderCount   int64 // Track auto-orders created
	metricsStartTime time.Time
}

// NewWebhookWorker creates a new webhook worker
func NewWebhookWorker(
	queueService *services.WebhookQueueService,
	facebookService *services.FacebookService,
	conversationAI *services.ConversationAIService,
	autoOrderService *services.AutoOrderService,
	notificationService *services.NotificationService,
	notificationQueue *services.NotificationQueueService,
	encryptionKey string,
	numWorkers int,
) *WebhookWorker {
	if numWorkers < 1 {
		numWorkers = 3 // Default to 3 workers
	}

	return &WebhookWorker{
		queueService:        queueService,
		facebookService:     facebookService,
		conversationAI:      conversationAI,
		autoOrderService:    autoOrderService,
		notificationService: notificationService,
		notificationQueue:   notificationQueue,
		wsHub:               services.GetWebSocketHub(),
		encryptionKey:       encryptionKey,
		numWorkers:          numWorkers,
		stopChan:            make(chan struct{}),
	}
}

// Start starts the worker pool
func (w *WebhookWorker) Start() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.metricsStartTime = time.Now()
	w.mu.Unlock()

	log.Printf("🚀 [WEBHOOK_WORKER] Starting %d workers...", w.numWorkers)

	// Start worker goroutines
	for i := 0; i < w.numWorkers; i++ {
		w.wg.Add(1)
		go w.worker(i)
	}

	// Start delayed items processor
	w.wg.Add(1)
	go w.delayedItemsProcessor()

	// Start metrics logger
	w.wg.Add(1)
	go w.metricsLogger()

	log.Printf("✅ [WEBHOOK_WORKER] All %d workers started", w.numWorkers)
}

// Stop stops all workers gracefully
func (w *WebhookWorker) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	w.mu.Unlock()

	log.Println("🛑 [WEBHOOK_WORKER] Stopping workers...")
	close(w.stopChan)
	w.wg.Wait()
	log.Println("✅ [WEBHOOK_WORKER] All workers stopped")
}

// worker is a single worker goroutine
func (w *WebhookWorker) worker(id int) {
	defer w.wg.Done()
	log.Printf("🔵 [WORKER-%d] Started", id)

	for {
		select {
		case <-w.stopChan:
			log.Printf("🔴 [WORKER-%d] Stopping", id)
			return
		default:
			// Try to get next item from queue
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			item, err := w.queueService.Dequeue(ctx, 2*time.Second)
			cancel()

			if err != nil {
				log.Printf("⚠️ [WORKER-%d] Dequeue error: %v", id, err)
				time.Sleep(1 * time.Second)
				continue
			}

			if item == nil {
				// No items in queue, wait a bit
				continue
			}

			// Process the item
			log.Printf("📦 [WORKER-%d] Processing %s (%s/%s)", id, item.ID, item.Platform, item.EventType)

			if err := w.processItem(item); err != nil {
				log.Printf("🔴 [WORKER-%d] Error processing %s: %v", id, item.ID, err)
				w.mu.Lock()
				w.errorCount++
				w.mu.Unlock()

				// Requeue for retry
				if err := w.queueService.Requeue(context.Background(), item); err != nil {
					log.Printf("🔴 [WORKER-%d] Failed to requeue: %v", id, err)
				}
			} else {
				w.mu.Lock()
				w.processedCount++
				w.mu.Unlock()
				log.Printf("✅ [WORKER-%d] Processed %s", id, item.ID)
			}
		}
	}
}

// processItem processes a single queue item
func (w *WebhookWorker) processItem(item *services.WebhookQueueItem) error {
	switch item.Platform {
	case "facebook":
		return w.processFacebookItem(item)
	case "tiktok":
		return w.processTikTokItem(item)
	case "instagram":
		return w.processInstagramItem(item)
	default:
		log.Printf("⚠️ [WORKER] Unknown platform: %s", item.Platform)
		return nil // Don't retry unknown platforms
	}
}

// processFacebookItem processes a Facebook webhook item
func (w *WebhookWorker) processFacebookItem(item *services.WebhookQueueItem) error {
	var payload services.FacebookWebhookPayload
	if err := json.Unmarshal(item.Payload, &payload); err != nil {
		return err
	}

	ctx := context.Background()

	switch item.EventType {
	case "message":
		return w.handleFacebookMessage(ctx, &payload)
	case "comment":
		return w.handleFacebookComment(ctx, &payload)
	case "postback":
		return w.handleFacebookPostback(ctx, &payload)
	default:
		log.Printf("⚠️ [WORKER] Unknown Facebook event type: %s", item.EventType)
		return nil
	}
}

// handleFacebookMessage processes a Facebook Messenger message
func (w *WebhookWorker) handleFacebookMessage(ctx context.Context, payload *services.FacebookWebhookPayload) error {
	if payload.MessageText == "" {
		return nil // Skip empty messages
	}

	return w.handleIncomingMessage(
		ctx,
		payload.PageID,
		payload.SenderID,
		payload.CustomerName,   // Customer name from webhook
		payload.CustomerAvatar, // Customer avatar URL from webhook
		payload.MessageText,
		payload.MessageID, // Facebook's mid
		"messenger",
		nil,
	)
}

// handleFacebookComment processes a Facebook page comment
func (w *WebhookWorker) handleFacebookComment(ctx context.Context, payload *services.FacebookWebhookPayload) error {
	if payload.MessageText == "" {
		return nil // Skip empty comments
	}

	return w.handleIncomingMessage(
		ctx,
		payload.PageID,
		payload.SenderID,
		payload.CustomerName,   // Customer name from webhook
		payload.CustomerAvatar, // Customer avatar URL (may be empty for comments)
		payload.MessageText,
		payload.CommentID, // Facebook's comment_id
		"facebook",
		&payload.PostID,
	)
}

// handleFacebookPostback processes a Facebook postback (button click)
func (w *WebhookWorker) handleFacebookPostback(ctx context.Context, payload *services.FacebookWebhookPayload) error {
	// Convert postback to message based on payload
	message := payload.PostbackPayload
	if message == "" {
		message = payload.PostbackTitle
	}

	// Handle special postbacks
	switch payload.PostbackPayload {
	case "GET_STARTED":
		message = "เริ່มต้น"
	case "ORDER_NOW":
		message = "ต้องการสั่งซื้อ"
	case "CHECK_PRICE":
		message = "ราคาเท่าไหร่"
	case "VIEW_PRODUCTS":
		message = "ดูสินค้า"
	case "CONFIRM_ORDER":
		message = "ยืนยันคำสั่งซื้อ"
	case "CANCEL_ORDER":
		message = "ยกเลิกคำสั่งซื้อ"
	}

	return w.handleIncomingMessage(
		ctx,
		payload.PageID,
		payload.SenderID,
		payload.CustomerName,   // Customer name from webhook
		payload.CustomerAvatar, // Customer avatar URL from webhook
		message,
		"", // No platform message ID for postbacks
		"messenger",
		nil,
	)
}

// handleIncomingMessage is the core message processing logic
// OPTIMIZED: Pre-generates message UUID, broadcasts immediately, then saves to DB
func (w *WebhookWorker) handleIncomingMessage(
	ctx context.Context,
	pageID string,
	senderID string,
	customerName string, // Customer name from webhook
	customerAvatar string, // Customer avatar URL from webhook
	message string,
	platformMessageID string, // Facebook's comment_id or mid
	platform string,
	postID *string,
) error {
	db := database.GetDB()

	// Find the social connection for this page
	var connection models.SocialConnection
	if err := db.Where("provider_account_id = ? AND platform = ?", pageID, "facebook").First(&connection).Error; err != nil {
		log.Printf("⚠️ [WORKER] No social connection found for page %s", pageID)
		return nil // Don't retry - no connection
	}

	// Get the brand and user
	var brand models.BrandProfile
	if err := db.First(&brand, connection.BrandID).Error; err != nil {
		log.Printf("🔴 [WORKER] Brand not found for connection %s", connection.ID)
		return nil // Don't retry - no brand
	}

	// Get brand's products for context
	var products []models.Product
	db.Where("brand_id = ? AND status = ?", brand.ID, models.ProductStatusActive).Limit(50).Find(&products)

	// Find or create conversation (with customer name and avatar)
	conv, err := w.findOrCreateConversation(ctx, &brand, senderID, customerName, customerAvatar, platform, postID)
	if err != nil {
		return err
	}

	// ========== IDEMPOTENCY CHECK (Prevent duplicate messages on retry) ==========
	// Check if this message was already processed (by platform_message_id)
	if platformMessageID != "" {
		var existingMsg models.ConversationMessage
		err := db.Where("platform_message_id = ? AND conversation_id = ?", platformMessageID, conv.ID).
			First(&existingMsg).Error

		if err == nil {
			// Message already exists - this is a retry (likely due to AI failure)
			log.Printf("⚠️ [WORKER] Message already processed (idempotency): platform_message_id=%s, conversation_id=%s",
				platformMessageID, conv.ID)
			log.Printf("   → Existing message_id: %s", existingMsg.ID)
			log.Printf("   → Skipping duplicate processing (webhook marked as success)")
			return nil // Don't process again - webhook is considered successful
		}
		// err != nil means not found, which is good - proceed with processing
	}

	// ========== PRE-GENERATE MESSAGE UUID (Option C - Fast + Robust) ==========
	// Generate UUID BEFORE broadcasting so frontend gets consistent ID
	preGeneratedMsgID := uuid.New()

	// Resolve display name
	displayName := "Customer"
	if conv.CustomerName != nil && *conv.CustomerName != "" {
		displayName = *conv.CustomerName
	} else if customerName != "" {
		displayName = customerName
	}

	// Resolve avatar
	var avatarPtr *string
	if conv.CustomerProfilePhoto != nil && *conv.CustomerProfilePhoto != "" {
		avatarPtr = conv.CustomerProfilePhoto
	} else if customerAvatar != "" {
		avatarPtr = &customerAvatar
	}

	// ========== PRE-CALCULATE CONVERSATION METADATA (for Hybrid approach) ==========
	// Calculate what the counts WILL BE after this message
	// This allows us to broadcast immediately with accurate metadata
	newUnreadCount := conv.UnreadCount + 1
	newMessageCount := conv.MessageCount + 1
	newLastMessageAt := time.Now()

	// ========== BROADCAST TO WEBSOCKET IMMEDIATELY (Real-time update) ==========
	// Frontend receives message instantly with all IDs for proper sync
	// Also queues sync notification for offline users (UserID is used for sync queue)
	// ⭐ NOW INCLUDES CONVERSATION METADATA (Hybrid approach - Industry standard)
	if postID != nil {
		// This is a comment
		w.wsHub.SendNewComment(brand.ID, &services.NewCommentData{
			ConversationID:    conv.ID.String(),
			MessageID:         preGeneratedMsgID.String(),
			PlatformMessageID: platformMessageID,
			PostID:            *postID,
			Message:           message,
			CustomerName:      displayName,
			CustomerAvatar:    avatarPtr,
			Platform:          platform,
			Sender:            "customer",
			UserID:            brand.UserID, // For sync queue when user is offline

			// ⭐ Conversation metadata (Hybrid approach)
			ConversationUnreadCount:   newUnreadCount,
			ConversationMessageCount:  newMessageCount,
			ConversationLastMessageAt: newLastMessageAt,
		})
	} else {
		// This is a chat message
		w.wsHub.SendNewMessage(brand.ID, &services.NewMessageData{
			ConversationID:    conv.ID.String(),
			MessageID:         preGeneratedMsgID.String(),
			PlatformMessageID: platformMessageID,
			Message:           message,
			CustomerName:      displayName,
			CustomerAvatar:    avatarPtr,
			Platform:          platform,
			Sender:            "customer",
			UserID:            brand.UserID, // For sync queue when user is offline

			// ⭐ Conversation metadata (Hybrid approach)
			ConversationUnreadCount:   newUnreadCount,
			ConversationMessageCount:  newMessageCount,
			ConversationLastMessageAt: newLastMessageAt,
		})
	}

	// ========== SEND PUSH NOTIFICATION (if enabled) ==========
	w.sendMessageNotification(ctx, &brand, conv, message, postID != nil)

	// ========== SAVE MESSAGE TO DB (with pre-generated UUID) ==========
	customerMsg := models.ConversationMessage{
		ID:                preGeneratedMsgID, // Use pre-generated UUID!
		ConversationID:    conv.ID,
		Sender:            models.SenderCustomer,
		Type:              models.TypeText,
		Content:           message,
		PlatformMessageID: &platformMessageID,
	}

	// ========== TRY AUTO-ORDER FIRST (Product code detection) ==========
	// This is the key feature for Laos/Thailand customers who type product codes
	var autoOrderResult *services.AutoOrderResult
	var autoOrderResponse string

	if w.autoOrderService != nil {
		// Detect language
		language := "lo" // Default to Lao
		if conv.DetectedLanguage != nil {
			language = *conv.DetectedLanguage
		}

		autoOrderResult, err = w.autoOrderService.ProcessMessage(ctx, conv, message, language)
		if err != nil {
			log.Printf("⚠️ [WORKER] Auto-order processing failed: %v", err)
		} else if autoOrderResult != nil && autoOrderResult.ResponseMessage != "" {
			// Auto-order detected something!
			autoOrderResponse = autoOrderResult.ResponseMessage

			// If an order was created, send notification and broadcast
			if autoOrderResult.OrderCreated && autoOrderResult.Order != nil {
				w.mu.Lock()
				w.autoOrderCount++
				w.mu.Unlock()

				log.Printf("✅ [WORKER] Auto-order created: %s", autoOrderResult.Order.OrderNumber)

				// Send WebSocket broadcast for new order
				w.wsHub.SendNewOrder(
					brand.ID,
					autoOrderResult.Order.ID.String(),
					autoOrderResult.Order.OrderNumber,
					autoOrderResult.Order.TotalAmount,
					true, // isAutoOrder
					customerName,
				)

				// Send push notification for auto-order
				w.sendAutoOrderNotification(ctx, &brand, autoOrderResult.Order)
			}

			// Update detected language
			if autoOrderResult.Language != "" {
				conv.DetectedLanguage = &autoOrderResult.Language
			}
		}
	}

	// ========== AI ANALYSIS (non-blocking) ==========
	// Analyze the message with AI (for intent detection and general responses)
	// NOTE: AI failures here do NOT block webhook processing
	if w.conversationAI != nil {
		analysisResult, err := w.conversationAI.AnalyzeMessage(ctx, &services.MessageAnalysisRequest{
			Message:        message,
			BrandName:      brand.Name,
			BrandIndustry:  brand.Industry,
			BrandTone:      brand.Tone,
			Products:       products,
			RecentMessages: w.getRecentMessages(conv),
		})

		if err != nil {
			log.Printf("⚠️ [WORKER] Message analysis failed: %v", err)
			log.Printf("   → Continuing webhook processing without AI analysis")
		} else {
			customerMsg.DetectedIntent = &analysisResult.Intent
			customerMsg.IntentConfidence = &analysisResult.IntentConfidence
			customerMsg.DetectedLanguage = &analysisResult.Language
			customerMsg.SentimentScore = &analysisResult.Sentiment

			if len(analysisResult.ExtractedProducts) > 0 {
				entitiesJSON, _ := json.Marshal(models.ExtractedEntities{
					Products:    w.convertToExtractedProducts(analysisResult.ExtractedProducts, products),
					Quantity:    analysisResult.ExtractedQuantity,
					PhoneNumber: analysisResult.ExtractedPhone,
					Address:     analysisResult.ExtractedAddress,
					Size:        analysisResult.ExtractedSize,
					Color:       analysisResult.ExtractedColor,
				})
				customerMsg.ExtractedEntities = datatypes.JSON(entitiesJSON)
			}

			// Update conversation with detected info
			if conv.DetectedLanguage == nil || *conv.DetectedLanguage != analysisResult.Language {
				conv.DetectedLanguage = &analysisResult.Language
			}
			conv.LastIntent = (*string)(&analysisResult.Intent)

			// Extract and store customer info for order
			if analysisResult.ExtractedPhone != nil && conv.CustomerPhone == nil {
				conv.CustomerPhone = analysisResult.ExtractedPhone
			}
			if analysisResult.ExtractedAddress != nil && conv.CustomerAddress == nil {
				conv.CustomerAddress = analysisResult.ExtractedAddress
			}

			// Handle order-related intents (only if auto-order didn't handle it)
			if autoOrderResponse == "" {
				w.handleOrderIntent(ctx, conv, analysisResult, &brand, products)
			}
		}
	}

	// Save customer message
	if err := db.Create(&customerMsg).Error; err != nil {
		log.Printf("🔴 [WORKER] Failed to save customer message: %v", err)
	}

	// Update conversation
	now := time.Now()
	conv.MessageCount++
	conv.LastMessageAt = &now
	conv.LastCustomerMsg = &now
	conv.UnreadCount++ // Increment unread count for brand owner
	db.Save(conv)

	log.Printf("📬 [WORKER] Incremented unread count for conversation %s (now: %d)", conv.ID, conv.UnreadCount)

	// ========== BROADCAST UNREAD COUNT UPDATE (Option A - Aggregated) ==========
	// Calculate total unread counts for the brand across all conversations
	w.broadcastUnreadCountUpdate(ctx, &brand)

	// Generate AI response
	intent := models.IntentUnknown
	if customerMsg.DetectedIntent != nil {
		intent = *customerMsg.DetectedIntent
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

	// Check if we should skip AI response (e.g., after order confirmation)
	if w.shouldSkipAIResponse(conv, intent) {
		return nil
	}

	var responseResult *services.GeneratedResponse

	// Use auto-order response if available, otherwise generate AI response
	if autoOrderResponse != "" {
		// Auto-order service already generated a response
		responseResult = &services.GeneratedResponse{
			Message:  autoOrderResponse,
			Language: preferredLang,
		}
	} else if w.conversationAI != nil {
		// Generate AI response
		var err error
		responseResult, err = w.conversationAI.GenerateResponse(ctx, &services.ResponseGenerationRequest{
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
			ConversationHistory: w.getRecentMessages(conv),
		})

		if err != nil {
			// ========== AI FAILURE DOES NOT BLOCK WEBHOOK ==========
			// Log the error but DON'T return it - webhook was processed successfully
			// The message is already saved, broadcast sent, and unread count updated
			log.Printf("🔴 [WORKER] Failed to generate AI response: %v", err)
			log.Printf("   → Webhook processing SUCCESSFUL (message saved)")
			log.Printf("   → AI failure will NOT cause webhook retry")
			return nil // Webhook processed successfully, even without AI response
		}
	}

	if responseResult == nil {
		log.Printf("⚠️ [WORKER] No response generated (but webhook processed successfully)")
		return nil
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
		log.Printf("🔴 [WORKER] Failed to save AI message: %v", err)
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
	w.sendResponse(ctx, &connection, senderID, platform, responseResult, postID, platformMessageID)

	return nil
}

// handleOrderIntent handles order-related intents
func (w *WebhookWorker) handleOrderIntent(
	ctx context.Context,
	conv *models.Conversation,
	analysis *services.MessageAnalysisResult,
	brand *models.BrandProfile,
	products []models.Product,
) {
	db := database.GetDB()

	switch analysis.Intent {
	case models.IntentOrderIntent:
		// Customer wants to order - move to collecting info state
		if conv.State == models.StateNew || conv.State == models.StateBrowsing || conv.State == models.StateInquiry || conv.State == models.StateInterested {
			conv.State = models.StateCollectingInfo
			db.Save(conv)
		}

	case models.IntentAddressProvide:
		// Customer provided address - check if we have all info for order
		if analysis.ExtractedAddress != nil {
			conv.CustomerAddress = analysis.ExtractedAddress
		}
		if analysis.ExtractedPhone != nil {
			conv.CustomerPhone = analysis.ExtractedPhone
		}
		db.Save(conv)

		// If we have address and phone, we can create order
		if conv.CustomerAddress != nil && conv.CustomerPhone != nil && conv.State == models.StateCollectingInfo {
			// Create order from conversation context
			w.createOrderFromConversation(ctx, conv, brand, products)
		}

	case models.IntentPaymentConfirm:
		// Customer says they paid - update order status
		if conv.OrderID != nil {
			var order models.Order
			if err := db.First(&order, conv.OrderID).Error; err == nil {
				// Mark as payment pending verification
				order.Status = models.OrderStatusPaymentPending
				db.Save(&order)
				conv.State = models.StatePaymentSent
				db.Save(conv)
			}
		}

	case models.IntentCancel:
		// Customer wants to cancel
		if conv.OrderID != nil {
			var order models.Order
			if err := db.First(&order, conv.OrderID).Error; err == nil {
				order.Status = models.OrderStatusCancelled
				db.Save(&order)
			}
		}
		conv.State = models.StateCancelled
		db.Save(conv)
	}
}

// createOrderFromConversation creates an order from conversation context
func (w *WebhookWorker) createOrderFromConversation(
	ctx context.Context,
	conv *models.Conversation,
	brand *models.BrandProfile,
	products []models.Product,
) {
	db := database.GetDB()

	// Get conversation context
	var convContext models.ConversationContext
	if conv.Context != nil {
		json.Unmarshal(conv.Context, &convContext)
	}

	// Create order
	order := models.Order{
		BrandID:         conv.BrandID,
		UserID:          conv.UserID,
		ConversationID:  &conv.ID,
		CustomerName:    conv.CustomerName,
		CustomerPhone:   conv.CustomerPhone,
		CustomerAddress: conv.CustomerAddress,
		Platform:        string(conv.Platform),
		Status:          models.OrderStatusPending,
		PaymentMethod:   "pending",
		Currency:        "LAK", // Default to LAK, can be configured per brand
	}

	// Add order items from context
	if len(convContext.OrderItems) > 0 {
		var subtotal float64
		for _, item := range convContext.OrderItems {
			productID := item.ProductID
			order.Items = append(order.Items, models.OrderItem{
				ProductID:   &productID,
				ProductName: item.ProductName,
				Quantity:    item.Quantity,
				UnitPrice:   item.UnitPrice,
				TotalPrice:  item.TotalPrice,
				Variant:     item.Variant,
			})
			subtotal += item.TotalPrice
		}
		order.SubtotalAmount = subtotal
		order.TotalAmount = subtotal // Add delivery fee later
	} else if conv.CurrentProduct != nil {
		// Use current product if no specific items
		for _, p := range products {
			if p.ID == *conv.CurrentProduct {
				quantity := 1
				// Default to quantity 1
				price := 0.0
				if p.Price != nil {
					price = *p.Price
				}
				name := "Product"
				if p.Name != nil {
					name = *p.Name
				}

				productID := p.ID
				order.Items = append(order.Items, models.OrderItem{
					ProductID:   &productID,
					ProductName: name,
					Quantity:    quantity,
					UnitPrice:   price,
					TotalPrice:  price * float64(quantity),
				})
				order.SubtotalAmount = price * float64(quantity)
				order.TotalAmount = order.SubtotalAmount
				break
			}
		}
	}

	// Save order
	if err := db.Create(&order).Error; err != nil {
		log.Printf("🔴 [WORKER] Failed to create order: %v", err)
		return
	}

	// Update conversation with order ID
	conv.OrderID = &order.ID
	conv.State = models.StateOrderCreated
	conv.ConvertedToOrder = true
	db.Save(conv)

	log.Printf("✅ [WORKER] Created order %s from conversation %s", order.ID, conv.ID)
}

// shouldSkipAIResponse determines if we should skip generating AI response
func (w *WebhookWorker) shouldSkipAIResponse(conv *models.Conversation, intent models.CustomerIntent) bool {
	// Skip if conversation is completed or cancelled
	if conv.State == models.StateCompleted || conv.State == models.StateCancelled {
		return true
	}
	return false
}

// sendResponse sends the AI response via the appropriate channel
func (w *WebhookWorker) sendResponse(
	ctx context.Context,
	connection *models.SocialConnection,
	recipientID string,
	platform string,
	response *services.GeneratedResponse,
	postID *string,
	replyToMessageID string,
) {
	accessToken, err := connection.DecryptToken(w.encryptionKey)
	if err != nil {
		log.Printf("🔴 [WORKER] Failed to decrypt access token: %v", err)
		return
	}

	if platform == "messenger" {
		message := &services.MessengerMessage{
			Text: response.Message,
		}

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

		_, err = w.facebookService.SendMessengerMessage(ctx, accessToken, recipientID, message)
		if err != nil {
			log.Printf("🔴 [WORKER] Failed to send Messenger message: %v", err)
		}
	} else {
		_, err = w.facebookService.SendCommentReply(ctx, accessToken, replyToMessageID, response.Message)
		if err != nil {
			log.Printf("🔴 [WORKER] Failed to send comment reply: %v", err)
		}
	}
}

// findOrCreateConversation finds an existing conversation or creates a new one
func (w *WebhookWorker) findOrCreateConversation(
	ctx context.Context,
	brand *models.BrandProfile,
	customerID string,
	customerName string, // Customer name from webhook
	customerAvatar string, // Customer avatar URL from webhook
	platform string,
	postID *string,
) (*models.Conversation, error) {
	db := database.GetDB()

	var conv models.Conversation
	query := db.Where("brand_id = ? AND customer_platform_id = ? AND platform = ?", brand.ID, customerID, platform)

	if postID != nil {
		query = query.Where("post_id = ?", *postID)
	}

	// Find recent conversation (within 24 hours)
	query = query.Where("last_message_at > ?", time.Now().Add(-24*time.Hour))

	err := query.Order("created_at DESC").First(&conv).Error
	if err == nil {
		// Update customer name and avatar if they were empty
		updates := map[string]interface{}{}
		if (conv.CustomerName == nil || *conv.CustomerName == "") && customerName != "" {
			conv.CustomerName = &customerName
			updates["customer_name"] = customerName
		}
		if (conv.CustomerProfilePhoto == nil || *conv.CustomerProfilePhoto == "") && customerAvatar != "" {
			conv.CustomerProfilePhoto = &customerAvatar
			updates["customer_profile_photo"] = customerAvatar
		}
		if len(updates) > 0 {
			db.Model(&conv).Updates(updates)
			log.Printf("✅ [WORKER] Updated customer info for conversation %s: name=%s", conv.ID, customerName)
		}
		return &conv, nil
	}

	// Create new conversation with customer name and avatar
	conv = models.Conversation{
		BrandID:            brand.ID,
		UserID:             brand.UserID,
		Platform:           models.ConversationPlatform(platform),
		CustomerPlatformID: customerID,
		PostID:             postID,
		State:              models.StateNew,
	}

	// Set customer name if not empty
	if customerName != "" {
		conv.CustomerName = &customerName
	}
	// Set customer avatar if not empty
	if customerAvatar != "" {
		conv.CustomerProfilePhoto = &customerAvatar
	}

	if err := db.Create(&conv).Error; err != nil {
		return nil, err
	}

	log.Printf("✅ [WORKER] Created new conversation %s for customer: %s", conv.ID, customerName)
	return &conv, nil
}

// getRecentMessages gets recent messages for AI context
func (w *WebhookWorker) getRecentMessages(conv *models.Conversation) []string {
	if conv == nil {
		return nil
	}

	db := database.GetDB()
	var messages []models.ConversationMessage
	db.Where("conversation_id = ?", conv.ID).Order("created_at DESC").Limit(5).Find(&messages)

	if len(messages) == 0 {
		return nil
	}

	// Reverse to get chronological order
	result := make([]string, len(messages))
	for i, msg := range messages {
		sender := "Customer"
		if msg.Sender == models.SenderAI {
			sender = "Assistant"
		}
		result[len(messages)-1-i] = sender + ": " + msg.Content
	}
	return result
}

// convertToExtractedProducts converts UUIDs to extracted products
func (w *WebhookWorker) convertToExtractedProducts(ids []uuid.UUID, products []models.Product) []models.ExtractedProduct {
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

// delayedItemsProcessor moves delayed items back to main queue
func (w *WebhookWorker) delayedItemsProcessor() {
	defer w.wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopChan:
			return
		case <-ticker.C:
			ctx := context.Background()
			if err := w.queueService.ProcessDelayedItems(ctx); err != nil {
				log.Printf("⚠️ [WORKER] Failed to process delayed items: %v", err)
			}
		}
	}
}

// metricsLogger logs metrics periodically
func (w *WebhookWorker) metricsLogger() {
	defer w.wg.Done()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopChan:
			return
		case <-ticker.C:
			w.mu.Lock()
			processed := w.processedCount
			errors := w.errorCount
			autoOrders := w.autoOrderCount
			duration := time.Since(w.metricsStartTime)
			w.mu.Unlock()

			rate := float64(processed) / duration.Seconds()

			ctx := context.Background()
			stats, _ := w.queueService.GetQueueStats(ctx)

			queueLen := int64(0)
			deadLetterLen := int64(0)
			if stats != nil {
				queueLen = stats.QueueLength
				deadLetterLen = stats.DeadLetterLength
			}

			log.Printf("📊 [WORKER] Stats: processed=%d, errors=%d, auto_orders=%d, rate=%.2f/s, queue=%d, dead_letter=%d",
				processed, errors, autoOrders, rate, queueLen, deadLetterLen)
		}
	}
}

// processTikTokItem processes TikTok webhook items (placeholder)
func (w *WebhookWorker) processTikTokItem(item *services.WebhookQueueItem) error {
	log.Printf("⚠️ [WORKER] TikTok processing not yet implemented")
	return nil // Don't retry - not implemented
}

// processInstagramItem processes Instagram webhook items (placeholder)
func (w *WebhookWorker) processInstagramItem(item *services.WebhookQueueItem) error {
	log.Printf("⚠️ [WORKER] Instagram processing not yet implemented")
	return nil // Don't retry - not implemented
}

// ========== NOTIFICATION HELPERS ==========

// sendMessageNotification sends a push notification for new chat/comment
func (w *WebhookWorker) sendMessageNotification(
	ctx context.Context,
	brand *models.BrandProfile,
	conv *models.Conversation,
	message string,
	isComment bool,
) {
	if w.notificationService == nil || w.notificationQueue == nil {
		return
	}

	// Determine notification type
	notificationType := models.NotificationTypeChatMessage
	title := "💬 New Message"
	if isComment {
		notificationType = models.NotificationTypeComment
		title = "💬 New Comment"
	}

	// Truncate message for notification body
	body := message
	if len(body) > 100 {
		body = body[:97] + "..."
	}

	customerName := "Customer"
	if conv.CustomerName != nil {
		customerName = *conv.CustomerName
	}

	// Create notification record in database
	db := database.GetDB()
	notification := models.Notification{
		UserID:   brand.UserID,
		BrandID:  &brand.ID,
		Type:     notificationType,
		Priority: models.NotificationPriorityNormal,
		Title:    title,
		Body:     customerName + ": " + body,
	}

	if err := db.Create(&notification).Error; err != nil {
		log.Printf("⚠️ [WORKER] Failed to create notification: %v", err)
		return
	}

	// Enqueue notification for sending
	if err := w.notificationQueue.Enqueue(ctx, notification.ID, brand.UserID); err != nil {
		log.Printf("⚠️ [WORKER] Failed to enqueue message notification: %v", err)
	}
}

// sendAutoOrderNotification sends a push notification for auto-created order
func (w *WebhookWorker) sendAutoOrderNotification(
	ctx context.Context,
	brand *models.BrandProfile,
	order *models.Order,
) {
	if w.notificationService == nil || w.notificationQueue == nil {
		return
	}

	customerName := "Customer"
	if order.CustomerName != nil {
		customerName = *order.CustomerName
	}

	// Create notification record in database
	db := database.GetDB()
	notification := models.Notification{
		UserID:   brand.UserID,
		BrandID:  &brand.ID,
		Type:     models.NotificationTypeAutoOrder,
		Priority: models.NotificationPriorityHigh,
		Title:    "🛒 New Auto-Order!",
		Body:     fmt.Sprintf("%s placed order %s (%.0f %s)", customerName, order.OrderNumber, order.TotalAmount, order.Currency),
	}

	if err := db.Create(&notification).Error; err != nil {
		log.Printf("⚠️ [WORKER] Failed to create notification: %v", err)
		return
	}

	// Enqueue notification for sending
	if err := w.notificationQueue.Enqueue(ctx, notification.ID, brand.UserID); err != nil {
		log.Printf("⚠️ [WORKER] Failed to enqueue auto-order notification: %v", err)
	}
}

// broadcastUnreadCountUpdate calculates and broadcasts unread counts for a brand
// This is called after incrementing unread count to keep all clients synchronized
func (w *WebhookWorker) broadcastUnreadCountUpdate(ctx context.Context, brand *models.BrandProfile) {
	if w.wsHub == nil {
		return
	}

	db := database.GetDB()

	// Calculate total unread messages across all conversations for this brand
	var totalUnread int64
	if err := db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversations.id = conversation_messages.conversation_id").
		Where("conversations.brand_id = ?", brand.ID).
		Where("conversation_messages.sender = ?", models.SenderCustomer).
		Where("conversation_messages.is_read = ?", false).
		Count(&totalUnread).Error; err != nil {
		log.Printf("🔴 [WORKER] Failed to count total unread messages: %v", err)
		return
	}

	// Calculate number of conversations with unread messages
	var conversationsWithUnread int64
	if err := db.Model(&models.Conversation{}).
		Where("brand_id = ?", brand.ID).
		Where("unread_count > ?", 0).
		Count(&conversationsWithUnread).Error; err != nil {
		log.Printf("🔴 [WORKER] Failed to count conversations with unread: %v", err)
		return
	}

	// Calculate unread counts by platform (facebook, instagram, etc.)
	type PlatformCount struct {
		Platform string
		Count    int64
	}
	var platformCounts []PlatformCount
	if err := db.Model(&models.ConversationMessage{}).
		Select("conversations.platform as platform, count(*) as count").
		Joins("JOIN conversations ON conversations.id = conversation_messages.conversation_id").
		Where("conversations.brand_id = ?", brand.ID).
		Where("conversation_messages.sender = ?", models.SenderCustomer).
		Where("conversation_messages.is_read = ?", false).
		Group("conversations.platform").
		Scan(&platformCounts).Error; err != nil {
		log.Printf("🔴 [WORKER] Failed to count unread by platform: %v", err)
		return
	}

	// Convert to map for WebSocket broadcast
	byPlatform := make(map[string]int)
	for _, pc := range platformCounts {
		byPlatform[pc.Platform] = int(pc.Count)
	}

	// Log the broadcast attempt
	log.Printf("📊 [WORKER] Broadcasting unread count update:")
	log.Printf("   → Brand: %s", brand.ID)
	log.Printf("   → Total unread: %d", totalUnread)
	log.Printf("   → Conversations with unread: %d", conversationsWithUnread)
	log.Printf("   → By platform: %+v", byPlatform)

	// Broadcast to all clients subscribed to this brand
	w.wsHub.SendUnreadCountUpdate(
		brand.ID,
		int(totalUnread),
		int(conversationsWithUnread),
		byPlatform,
	)
}

// GetStats returns worker statistics
func (w *WebhookWorker) GetStats() map[string]interface{} {
	w.mu.Lock()
	defer w.mu.Unlock()

	return map[string]interface{}{
		"processed_count":  w.processedCount,
		"error_count":      w.errorCount,
		"auto_order_count": w.autoOrderCount,
		"uptime_seconds":   time.Since(w.metricsStartTime).Seconds(),
	}
}
