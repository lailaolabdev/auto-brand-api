package handlers

import (
	"log"
	"strconv"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ConversationHandler handles conversation-related API requests
type ConversationHandler struct{}

// NewConversationHandler creates a new ConversationHandler
func NewConversationHandler() *ConversationHandler {
	return &ConversationHandler{}
}

// ListConversations returns all conversations for a brand
// GET /brands/:id/conversations
func (h *ConversationHandler) ListConversations(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] ListConversations - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] ListConversations - Failed to get user ID: %v", err)
		return err
	}

	// Resolve brand ID (supports "current" keyword)
	brandIDParam := c.Params("id")
	brandID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return err
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("🔴 [CONVERSATION_HANDLER] Brand not found or access denied: %s", brandID)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Brand not found or access denied"})
		}
		log.Printf("🔴 [CONVERSATION_HANDLER] DB error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify brand"})
	}

	// Build query with filters
	query := db.Where("brand_id = ?", brandID)

	log.Printf("🔍 [CONVERSATION_HANDLER] Querying conversations for brand: %s", brandID)
	log.Printf("🔍 [CONVERSATION_HANDLER] User ID: %s", userID)

	// Filter by state
	if state := c.Query("state"); state != "" {
		query = query.Where("state = ?", state)
	}

	// Filter by platform
	if platform := c.Query("platform"); platform != "" {
		query = query.Where("platform = ?", platform)
	}

	// Filter by language
	if language := c.Query("language"); language != "" {
		query = query.Where("detected_language = ?", language)
	}

	// Filter by converted to order
	if converted := c.Query("converted"); converted != "" {
		if converted == "true" {
			query = query.Where("converted_to_order = ?", true)
		} else if converted == "false" {
			query = query.Where("converted_to_order = ?", false)
		}
	}

	// Search by customer name or phone
	if search := c.Query("search"); search != "" {
		searchPattern := "%" + search + "%"
		query = query.Where("customer_name ILIKE ? OR customer_phone ILIKE ? OR customer_platform_id ILIKE ?",
			searchPattern, searchPattern, searchPattern)
	}

	// Date range filter
	if since := c.Query("since"); since != "" {
		if sinceTime, err := time.Parse(time.RFC3339, since); err == nil {
			query = query.Where("created_at >= ?", sinceTime)
		}
	}

	// Active only (has message in last 24 hours)
	if active := c.Query("active"); active == "true" {
		cutoff := time.Now().UTC().Add(-24 * time.Hour)
		query = query.Where("last_message_at >= ?", cutoff)
	}

	// Pagination
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	// Count total
	var count int64
	query.Model(&models.Conversation{}).Count(&count)

	log.Printf("🔍 [CONVERSATION_HANDLER] Total conversations found: %d", count)

	// Fetch conversations ordered by last message (most recent first)
	var conversations []models.Conversation
	if err := query.
		Order("last_message_at DESC NULLS LAST, created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&conversations).Error; err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Failed to fetch conversations: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch conversations"})
	}

	log.Printf("🔍 [CONVERSATION_HANDLER] Retrieved %d conversations after pagination", len(conversations))

	// Build response with latest message for each conversation
	type ConversationWithLatestMessage struct {
		models.Conversation
		LatestMessage *LatestMessagePreview `json:"latest_message,omitempty"`
	}

	result := make([]ConversationWithLatestMessage, len(conversations))
	conversationIDs := make([]uuid.UUID, len(conversations))
	for i, conv := range conversations {
		conversationIDs[i] = conv.ID
		result[i] = ConversationWithLatestMessage{Conversation: conv}
	}

	// Fetch latest message for each conversation in a single query
	if len(conversationIDs) > 0 {
		var latestMessages []models.ConversationMessage
		// Get the most recent message for each conversation
		subQuery := db.Model(&models.ConversationMessage{}).
			Select("conversation_id, MAX(created_at) as max_created_at").
			Where("conversation_id IN ?", conversationIDs).
			Group("conversation_id")

		db.Model(&models.ConversationMessage{}).
			Joins("JOIN (?) as sub ON conversation_messages.conversation_id = sub.conversation_id AND conversation_messages.created_at = sub.max_created_at", subQuery).
			Where("conversation_messages.conversation_id IN ?", conversationIDs).
			Find(&latestMessages)

		// Map latest messages to conversations
		latestMsgMap := make(map[uuid.UUID]*models.ConversationMessage)
		for i := range latestMessages {
			latestMsgMap[latestMessages[i].ConversationID] = &latestMessages[i]
		}

		for i := range result {
			if msg, ok := latestMsgMap[result[i].ID]; ok {
				preview := truncateMessage(msg.Content, 100)
				result[i].LatestMessage = &LatestMessagePreview{
					ID:        msg.ID.String(),
					Content:   preview,
					Sender:    string(msg.Sender),
					Type:      string(msg.Type),
					CreatedAt: msg.CreatedAt,
					IsRead:    msg.IsRead,
				}
			}
		}
	}

	log.Printf("✅ [CONVERSATION_HANDLER] Found %d conversations for brand %s", len(conversations), brandID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":  result,
		"count": count,
	})
}

// LatestMessagePreview represents a preview of the latest message in a conversation
type LatestMessagePreview struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"` // Truncated content for preview
	Sender    string    `json:"sender"`  // "customer", "ai", "human"
	Type      string    `json:"type"`    // "text", "image", etc.
	CreatedAt time.Time `json:"created_at"`
	IsRead    bool      `json:"is_read"`
}

// truncateMessage truncates a message to the specified length
func truncateMessage(message string, maxLength int) string {
	if len(message) <= maxLength {
		return message
	}
	// Find the last space before maxLength to avoid cutting words
	lastSpace := maxLength
	for i := maxLength - 1; i >= 0 && i > maxLength-20; i-- {
		if message[i] == ' ' {
			lastSpace = i
			break
		}
	}
	return message[:lastSpace] + "..."
}

// GetConversation returns a specific conversation with its messages
// GET /conversations/:id
func (h *ConversationHandler) GetConversation(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] GetConversation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] GetConversation - Failed to get user ID: %v", err)
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Invalid conversation ID format: %s", conversationID)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	db := database.GetDB()

	var conversation models.Conversation
	if err := db.
		Preload("Brand").
		Where("id = ? AND user_id = ?", conversationUUID, userID).
		First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("🔴 [CONVERSATION_HANDLER] Conversation not found or access denied: %s", conversationID)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		log.Printf("🔴 [CONVERSATION_HANDLER] DB error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch conversation"})
	}

	// Load recent messages (last 50 by default)
	messagesLimit, _ := strconv.Atoi(c.Query("messages_limit", "50"))
	if messagesLimit > 200 {
		messagesLimit = 200
	}

	var messages []models.ConversationMessage
	if err := db.
		Where("conversation_id = ?", conversationUUID).
		Order("created_at DESC").
		Limit(messagesLimit).
		Find(&messages).Error; err != nil {
		log.Printf("⚠️ [CONVERSATION_HANDLER] Failed to load messages: %v", err)
	} else {
		// Reverse to show oldest first
		for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
			messages[i], messages[j] = messages[j], messages[i]
		}
		conversation.Messages = messages
	}

	log.Printf("✅ [CONVERSATION_HANDLER] Retrieved conversation %s with %d messages", conversationID, len(messages))

	return c.Status(fiber.StatusOK).JSON(conversation)
}

// GetConversationMessages returns messages for a specific conversation with pagination
// GET /conversations/:id/messages
func (h *ConversationHandler) GetConversationMessages(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] GetConversationMessages - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] GetConversationMessages - Failed to get user ID: %v", err)
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Invalid conversation ID format: %s", conversationID)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	db := database.GetDB()

	// Verify conversation access
	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("🔴 [CONVERSATION_HANDLER] Conversation not found or access denied: %s", conversationID)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		log.Printf("🔴 [CONVERSATION_HANDLER] DB error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify conversation"})
	}

	// Build query
	query := db.Where("conversation_id = ?", conversationUUID)

	// Filter by sender
	if sender := c.Query("sender"); sender != "" {
		query = query.Where("sender = ?", sender)
	}

	// Filter by type
	if msgType := c.Query("type"); msgType != "" {
		query = query.Where("type = ?", msgType)
	}

	// Filter by date range
	if after := c.Query("after"); after != "" {
		if afterTime, err := time.Parse(time.RFC3339, after); err == nil {
			query = query.Where("created_at > ?", afterTime)
		}
	}

	if before := c.Query("before"); before != "" {
		if beforeTime, err := time.Parse(time.RFC3339, before); err == nil {
			query = query.Where("created_at < ?", beforeTime)
		}
	}

	// Pagination
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	if limit > 200 {
		limit = 200
	}
	offset := (page - 1) * limit

	// Count total
	var count int64
	query.Model(&models.ConversationMessage{}).Count(&count)

	// Fetch messages
	var messages []models.ConversationMessage
	order := c.Query("order", "asc") // default oldest first
	if order == "desc" {
		query = query.Order("created_at DESC")
	} else {
		query = query.Order("created_at ASC")
	}

	if err := query.Limit(limit).Offset(offset).Find(&messages).Error; err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Failed to fetch messages: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch messages"})
	}

	log.Printf("✅ [CONVERSATION_HANDLER] Retrieved %d messages for conversation %s", len(messages), conversationID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":  messages,
		"count": count,
	})
}

// UpdateConversationRequest defines the request body for updating a conversation
type UpdateConversationRequest struct {
	State           *string `json:"state,omitempty"`
	CustomerName    *string `json:"customer_name,omitempty"`
	CustomerPhone   *string `json:"customer_phone,omitempty"`
	CustomerAddress *string `json:"customer_address,omitempty"`
	Notes           *string `json:"notes,omitempty"`
}

// UpdateConversation updates a conversation (state, customer info, etc.)
// PATCH /conversations/:id
func (h *ConversationHandler) UpdateConversation(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] UpdateConversation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] UpdateConversation - Failed to get user ID: %v", err)
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Invalid conversation ID format: %s", conversationID)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	var req UpdateConversationRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Failed to parse request body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	db := database.GetDB()

	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("🔴 [CONVERSATION_HANDLER] Conversation not found or access denied: %s", conversationID)
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		log.Printf("🔴 [CONVERSATION_HANDLER] DB error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch conversation"})
	}

	// Update fields
	if req.State != nil {
		// Validate state
		validStates := map[string]bool{
			"new": true, "browsing": true, "inquiry": true, "interested": true,
			"collecting_info": true, "order_created": true, "payment_sent": true,
			"paid": true, "delivering": true, "completed": true, "cancelled": true, "abandoned": true,
		}
		if !validStates[*req.State] {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid state value"})
		}
		conversation.State = models.ConversationState(*req.State)
	}

	if req.CustomerName != nil {
		conversation.CustomerName = req.CustomerName
	}

	if req.CustomerPhone != nil {
		conversation.CustomerPhone = req.CustomerPhone
	}

	if req.CustomerAddress != nil {
		conversation.CustomerAddress = req.CustomerAddress
	}

	if err := db.Save(&conversation).Error; err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Failed to update conversation: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update conversation"})
	}

	log.Printf("✅ [CONVERSATION_HANDLER] Updated conversation %s", conversationID)

	return c.Status(fiber.StatusOK).JSON(conversation)
}

// CloseConversation marks a conversation as completed
// POST /conversations/:id/close
func (h *ConversationHandler) CloseConversation(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] CloseConversation - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] CloseConversation - Failed to get user ID: %v", err)
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Invalid conversation ID format: %s", conversationID)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	db := database.GetDB()

	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch conversation"})
	}

	conversation.State = models.StateCompleted
	if err := db.Save(&conversation).Error; err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] Failed to close conversation: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to close conversation"})
	}

	log.Printf("✅ [CONVERSATION_HANDLER] Closed conversation %s", conversationID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message":      "Conversation closed successfully",
		"conversation": conversation,
	})
}

// GetConversationStats returns conversation statistics for a brand
// GET /brands/:id/conversations/stats
func (h *ConversationHandler) GetConversationStats(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] GetConversationStats - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [CONVERSATION_HANDLER] GetConversationStats - Failed to get user ID: %v", err)
		return err
	}

	// Resolve brand ID
	brandIDParam := c.Params("id")
	brandID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return err
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Brand not found or access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify brand"})
	}

	// Total conversations
	var totalCount int64
	db.Model(&models.Conversation{}).Where("brand_id = ?", brandID).Count(&totalCount)

	// Active conversations (message in last 24h)
	var activeCount int64
	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	db.Model(&models.Conversation{}).Where("brand_id = ? AND last_message_at >= ?", brandID, cutoff).Count(&activeCount)

	// New today
	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	var todayCount int64
	db.Model(&models.Conversation{}).Where("brand_id = ? AND created_at >= ?", brandID, todayStart).Count(&todayCount)

	// Converted to order
	var convertedCount int64
	db.Model(&models.Conversation{}).Where("brand_id = ? AND converted_to_order = ?", brandID, true).Count(&convertedCount)

	// Total messages
	var totalMessages int64
	db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversations.id = conversation_messages.conversation_id").
		Where("conversations.brand_id = ?", brandID).
		Count(&totalMessages)

	// State distribution
	type stateCount struct {
		State string `json:"state"`
		Count int64  `json:"count"`
	}
	var stateDistribution []stateCount
	db.Model(&models.Conversation{}).
		Select("state, count(*) as count").
		Where("brand_id = ?", brandID).
		Group("state").
		Scan(&stateDistribution)

	stateMap := make(map[string]int64)
	for _, s := range stateDistribution {
		stateMap[s.State] = s.Count
	}

	// Platform distribution
	var platformDistribution []stateCount
	db.Model(&models.Conversation{}).
		Select("platform as state, count(*) as count").
		Where("brand_id = ?", brandID).
		Group("platform").
		Scan(&platformDistribution)

	platformMap := make(map[string]int64)
	for _, p := range platformDistribution {
		platformMap[p.State] = p.Count
	}

	// Language distribution
	var languageDistribution []stateCount
	db.Model(&models.Conversation{}).
		Select("detected_language as state, count(*) as count").
		Where("brand_id = ? AND detected_language IS NOT NULL", brandID).
		Group("detected_language").
		Scan(&languageDistribution)

	languageMap := make(map[string]int64)
	for _, l := range languageDistribution {
		languageMap[l.State] = l.Count
	}

	log.Printf("✅ [CONVERSATION_HANDLER] Retrieved stats for brand %s", brandID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"total_conversations":   totalCount,
		"active_conversations":  activeCount,
		"today_conversations":   todayCount,
		"converted_to_order":    convertedCount,
		"conversion_rate":       calculateRate(convertedCount, totalCount),
		"total_messages":        totalMessages,
		"state_distribution":    stateMap,
		"platform_distribution": platformMap,
		"language_distribution": languageMap,
		"generated_at":          time.Now().UTC(),
	})
}

func calculateRate(numerator, denominator int64) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator) * 100
}

// ========== NEW: Read/Unread Management ==========

// MarkAsReadRequest defines the request body for marking messages as read
type MarkAsReadRequest struct {
	MessageIDs []string `json:"message_ids,omitempty"` // If empty, mark all unread as read
}

// MarkConversationRead marks all or specific messages in a conversation as read
// POST /conversations/:id/read
func (h *ConversationHandler) MarkConversationRead(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] MarkConversationRead - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	var req MarkAsReadRequest
	c.BodyParser(&req) // Optional body

	db := database.GetDB()

	// Verify access
	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify conversation"})
	}

	now := time.Now().UTC()
	var markedCount int64

	if len(req.MessageIDs) > 0 {
		// Mark specific messages
		messageUUIDs := make([]uuid.UUID, 0)
		for _, id := range req.MessageIDs {
			if uid, err := uuid.Parse(id); err == nil {
				messageUUIDs = append(messageUUIDs, uid)
			}
		}

		if len(messageUUIDs) > 0 {
			result := db.Model(&models.ConversationMessage{}).
				Where("id IN ? AND conversation_id = ? AND is_read = ?", messageUUIDs, conversationUUID, false).
				Updates(map[string]interface{}{
					"is_read": true,
					"read_at": now,
					"read_by": "brand",
				})
			markedCount = result.RowsAffected
		}
	} else {
		// Mark all unread customer messages as read
		result := db.Model(&models.ConversationMessage{}).
			Where("conversation_id = ? AND sender = ? AND is_read = ?", conversationUUID, models.SenderCustomer, false).
			Updates(map[string]interface{}{
				"is_read": true,
				"read_at": now,
				"read_by": "brand",
			})
		markedCount = result.RowsAffected
	}

	// Update conversation
	db.Model(&conversation).Updates(map[string]interface{}{
		"unread_count":       0,
		"last_read_at":       now,
		"brand_last_seen_at": now,
	})

	log.Printf("✅ [CONVERSATION_HANDLER] Marked %d messages as read in conversation %s", markedCount, conversationID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"conversation_id": conversationID,
		"messages_marked": markedCount,
		"read_at":         now,
	})
}

// MarkMessagesRead marks specific messages as read
// POST /conversations/:id/messages/read
func (h *ConversationHandler) MarkMessagesRead(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] MarkMessagesRead - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	var req MarkAsReadRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	if len(req.MessageIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "message_ids is required"})
	}

	db := database.GetDB()

	// Verify access
	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify conversation"})
	}

	now := time.Now().UTC()

	messageUUIDs := make([]uuid.UUID, 0)
	for _, id := range req.MessageIDs {
		if uid, err := uuid.Parse(id); err == nil {
			messageUUIDs = append(messageUUIDs, uid)
		}
	}

	var markedCount int64
	if len(messageUUIDs) > 0 {
		result := db.Model(&models.ConversationMessage{}).
			Where("id IN ? AND conversation_id = ?", messageUUIDs, conversationUUID).
			Updates(map[string]interface{}{
				"is_read": true,
				"read_at": now,
				"read_by": "brand",
			})
		markedCount = result.RowsAffected
	}

	// Recalculate unread count
	var unreadCount int64
	db.Model(&models.ConversationMessage{}).
		Where("conversation_id = ? AND sender = ? AND is_read = ?", conversationUUID, models.SenderCustomer, false).
		Count(&unreadCount)

	db.Model(&conversation).Updates(map[string]interface{}{
		"unread_count":       unreadCount,
		"brand_last_seen_at": now,
	})

	log.Printf("✅ [CONVERSATION_HANDLER] Marked %d messages as read", markedCount)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"conversation_id": conversationID,
		"messages_marked": markedCount,
		"read_at":         now,
	})
}

// GetUnreadSummary returns unread message counts for all brands
// GET /conversations/unread-summary
func (h *ConversationHandler) GetUnreadSummary(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] GetUnreadSummary - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	db := database.GetDB()

	// Get all user's brands
	var brands []models.BrandProfile
	db.Where("user_id = ?", userID).Find(&brands)

	brandIDs := make([]uuid.UUID, len(brands))
	for i, brand := range brands {
		brandIDs[i] = brand.ID
	}

	// Total unread messages across all conversations
	var totalUnread int64
	db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversations.id = conversation_messages.conversation_id").
		Where("conversations.brand_id IN ? AND conversation_messages.sender = ? AND conversation_messages.is_read = ?",
			brandIDs, models.SenderCustomer, false).
		Count(&totalUnread)

	// Conversations with unread messages
	var conversationsWithUnread int64
	db.Model(&models.Conversation{}).
		Where("brand_id IN ? AND unread_count > ?", brandIDs, 0).
		Count(&conversationsWithUnread)

	// By platform
	type platformCount struct {
		Platform string `json:"platform"`
		Count    int64  `json:"count"`
	}
	var byPlatform []platformCount
	db.Model(&models.ConversationMessage{}).
		Select("conversations.platform as platform, count(*) as count").
		Joins("JOIN conversations ON conversations.id = conversation_messages.conversation_id").
		Where("conversations.brand_id IN ? AND conversation_messages.sender = ? AND conversation_messages.is_read = ?",
			brandIDs, models.SenderCustomer, false).
		Group("conversations.platform").
		Scan(&byPlatform)

	platformMap := make(map[string]int64)
	for _, p := range byPlatform {
		platformMap[p.Platform] = p.Count
	}

	// By state
	type stateCount struct {
		State string `json:"state"`
		Count int64  `json:"count"`
	}
	var byState []stateCount
	db.Model(&models.Conversation{}).
		Select("state, count(*) as count").
		Where("brand_id IN ? AND unread_count > ?", brandIDs, 0).
		Group("state").
		Scan(&byState)

	stateMap := make(map[string]int64)
	for _, s := range byState {
		stateMap[s.State] = s.Count
	}

	// Oldest unread
	var oldestUnread time.Time
	db.Model(&models.ConversationMessage{}).
		Select("MIN(conversation_messages.created_at)").
		Joins("JOIN conversations ON conversations.id = conversation_messages.conversation_id").
		Where("conversations.brand_id IN ? AND conversation_messages.sender = ? AND conversation_messages.is_read = ?",
			brandIDs, models.SenderCustomer, false).
		Scan(&oldestUnread)

	log.Printf("✅ [CONVERSATION_HANDLER] Retrieved unread summary: %d total unread", totalUnread)

	response := fiber.Map{
		"total_unread":              totalUnread,
		"conversations_with_unread": conversationsWithUnread,
		"by_platform":               platformMap,
		"by_state":                  stateMap,
	}

	if !oldestUnread.IsZero() {
		response["oldest_unread_at"] = oldestUnread
	}

	return c.Status(fiber.StatusOK).JSON(response)
}

// SendTypingRequest defines the request body for typing indicator
type SendTypingRequest struct {
	IsTyping bool `json:"is_typing"`
}

// SendTypingIndicator sends typing indicator to customer on the platform
// POST /conversations/:id/typing
func (h *ConversationHandler) SendTypingIndicator(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] SendTypingIndicator - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	var req SendTypingRequest
	if err := c.BodyParser(&req); err != nil {
		req.IsTyping = true // Default to typing
	}

	db := database.GetDB()

	// Verify access
	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify conversation"})
	}

	// TODO: Integrate with FacebookService to send typing indicator to the customer
	// This would call facebookService.SendTypingIndicator(ctx, pageAccessToken, conversation.CustomerPlatformID, req.IsTyping)
	// For now, just log and return success

	log.Printf("⌨️ [CONVERSATION_HANDLER] Typing indicator sent to %s: %v", conversationID, req.IsTyping)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success":   true,
		"platform":  conversation.Platform,
		"is_typing": req.IsTyping,
		"sent_at":   time.Now().UTC(),
	})
}

// SendReadReceipt sends read receipt to customer on the platform
// POST /conversations/:id/send-read-receipt
func (h *ConversationHandler) SendReadReceipt(c *fiber.Ctx) error {
	log.Printf("🔵 [CONVERSATION_HANDLER] SendReadReceipt - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	conversationID := c.Params("id")
	conversationUUID, err := uuid.Parse(conversationID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid conversation ID format"})
	}

	db := database.GetDB()

	// Verify access
	var conversation models.Conversation
	if err := db.Where("id = ? AND user_id = ?", conversationUUID, userID).First(&conversation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Conversation not found or access denied"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to verify conversation"})
	}

	// TODO: Integrate with FacebookService to send read receipt
	// This would call facebookService.SendReadReceipt(ctx, pageAccessToken, conversation.CustomerPlatformID)
	// For now, just log and return success

	log.Printf("✅ [CONVERSATION_HANDLER] Read receipt sent to %s", conversationID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success":  true,
		"platform": conversation.Platform,
		"sent_at":  time.Now().UTC(),
	})
}
