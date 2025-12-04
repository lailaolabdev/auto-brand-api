package jobs

import (
	"context"
	"encoding/json"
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
	queueService    *services.WebhookQueueService
	facebookService *services.FacebookService
	conversationAI  *services.ConversationAIService
	encryptionKey   string
	numWorkers      int
	stopChan        chan struct{}
	wg              sync.WaitGroup
	running         bool
	mu              sync.Mutex

	// Metrics
	processedCount   int64
	errorCount       int64
	metricsStartTime time.Time
}

// NewWebhookWorker creates a new webhook worker
func NewWebhookWorker(
	queueService *services.WebhookQueueService,
	facebookService *services.FacebookService,
	conversationAI *services.ConversationAIService,
	encryptionKey string,
	numWorkers int,
) *WebhookWorker {
	if numWorkers < 1 {
		numWorkers = 3 // Default to 3 workers
	}

	return &WebhookWorker{
		queueService:    queueService,
		facebookService: facebookService,
		conversationAI:  conversationAI,
		encryptionKey:   encryptionKey,
		numWorkers:      numWorkers,
		stopChan:        make(chan struct{}),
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
		payload.MessageText,
		payload.MessageID,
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
		payload.MessageText,
		payload.CommentID,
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
		message = "เริ่มต้น"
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
		message,
		"",
		"messenger",
		nil,
	)
}

// handleIncomingMessage is the core message processing logic
func (w *WebhookWorker) handleIncomingMessage(
	ctx context.Context,
	pageID string,
	senderID string,
	message string,
	messageID string,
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
	db.Where("brand_id = ? AND status = ?", brand.ID, "active").Limit(20).Find(&products)

	// Find or create conversation
	conv, err := w.findOrCreateConversation(ctx, &brand, senderID, platform, postID)
	if err != nil {
		return err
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

			// Handle order-related intents
			w.handleOrderIntent(ctx, conv, analysisResult, &brand, products)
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
	db.Save(conv)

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

	responseResult, err := w.conversationAI.GenerateResponse(ctx, &services.ResponseGenerationRequest{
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
		log.Printf("🔴 [WORKER] Failed to generate response: %v", err)
		return err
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
	w.sendResponse(ctx, &connection, senderID, platform, responseResult, postID, messageID)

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
			order.Items = append(order.Items, models.OrderItem{
				ProductID:   item.ProductID,
				ProductName: item.ProductName,
				Quantity:    item.Quantity,
				UnitPrice:   item.Price,
				TotalPrice:  item.Price * float64(item.Quantity),
				Variant:     item.Variant,
			})
			subtotal += item.Price * float64(item.Quantity)
		}
		order.Subtotal = subtotal
		order.Total = subtotal // Add delivery fee later
	} else if conv.CurrentProduct != nil {
		// Use current product if no specific items
		for _, p := range products {
			if p.ID == *conv.CurrentProduct {
				quantity := 1
				if convContext.Quantity != nil {
					quantity = *convContext.Quantity
				}
				price := 0.0
				if p.Price != nil {
					price = *p.Price
				}
				name := "Product"
				if p.Name != nil {
					name = *p.Name
				}

				order.Items = append(order.Items, models.OrderItem{
					ProductID:   p.ID,
					ProductName: name,
					Quantity:    quantity,
					UnitPrice:   price,
					TotalPrice:  price * float64(quantity),
				})
				order.Subtotal = price * float64(quantity)
				order.Total = order.Subtotal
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
		return &conv, nil
	}

	// Create new conversation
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

			log.Printf("📊 [WORKER] Stats: processed=%d, errors=%d, rate=%.2f/s, queue=%d, dead_letter=%d",
				processed, errors, rate, queueLen, deadLetterLen)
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
