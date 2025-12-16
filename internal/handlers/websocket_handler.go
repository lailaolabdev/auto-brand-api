package handlers

import (
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/digital-artisan/auto-brand-api/pkg/utils"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// contains checks if s contains substr (case insensitive)
func contains(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// WebSocketHandler handles WebSocket connections
type WebSocketHandler struct {
	hub       *services.WebSocketHub
	jwtSecret string
}

// NewWebSocketHandler creates a new WebSocket handler
func NewWebSocketHandler(jwtSecret string) *WebSocketHandler {
	return &WebSocketHandler{
		hub:       services.GetWebSocketHub(),
		jwtSecret: jwtSecret,
	}
}

// Upgrade handles the WebSocket upgrade and maintains the connection
func (h *WebSocketHandler) Upgrade(c *websocket.Conn) {
	// Get token from query parameter (can't use headers in WebSocket)
	token := c.Query("token")
	if token == "" {
		log.Printf("🔴 [WEBSOCKET] Connection rejected: no token provided in query parameter")
		log.Printf("   💡 Frontend should connect with: ws://host/ws?token=<JWT_ACCESS_TOKEN>")
		c.WriteJSON(fiber.Map{
			"type":    "error",
			"code":    "NO_TOKEN",
			"message": "Authorization token required",
			"hint":    "Pass JWT access token as query parameter: ws://host/ws?token=YOUR_TOKEN",
		})
		c.Close()
		return
	}

	// Log token info for debugging (first/last few chars only for security)
	tokenPreview := token
	if len(token) > 20 {
		tokenPreview = token[:10] + "..." + token[len(token)-10:]
	}
	log.Printf("🔵 [WEBSOCKET] Validating token: %s (length: %d)", tokenPreview, len(token))

	// Validate JWT token
	claims, err := utils.ValidateToken(token, h.jwtSecret)
	if err != nil {
		// Detailed error logging
		errMsg := err.Error()
		var errorCode, hint string

		switch {
		case contains(errMsg, "expired"):
			errorCode = "TOKEN_EXPIRED"
			hint = "Token has expired. Get a new token from /auth/refresh-token"
			log.Printf("🔴 [WEBSOCKET] Connection rejected: token EXPIRED")
		case contains(errMsg, "signature"):
			errorCode = "INVALID_SIGNATURE"
			hint = "Token signature is invalid. Ensure using correct JWT secret"
			log.Printf("🔴 [WEBSOCKET] Connection rejected: invalid SIGNATURE (wrong secret?)")
		case contains(errMsg, "malformed"):
			errorCode = "MALFORMED_TOKEN"
			hint = "Token format is invalid. Ensure passing a valid JWT"
			log.Printf("🔴 [WEBSOCKET] Connection rejected: MALFORMED token")
		case contains(errMsg, "invalid"):
			errorCode = "INVALID_TOKEN"
			hint = "Token is invalid"
			log.Printf("🔴 [WEBSOCKET] Connection rejected: INVALID token")
		default:
			errorCode = "TOKEN_ERROR"
			hint = "Token validation failed"
			log.Printf("🔴 [WEBSOCKET] Connection rejected: %v", err)
		}

		log.Printf("   📝 Token preview: %s", tokenPreview)
		log.Printf("   💡 Hint: %s", hint)

		c.WriteJSON(fiber.Map{
			"type":    "error",
			"code":    errorCode,
			"message": "Invalid or expired token",
			"hint":    hint,
		})
		c.Close()
		return
	}

	userID := claims.UserID
	if userID == uuid.Nil {
		log.Printf("🔴 [WEBSOCKET] Connection rejected: token valid but user_id is nil/empty")
		c.WriteJSON(fiber.Map{
			"type":    "error",
			"code":    "INVALID_USER",
			"message": "Invalid user ID in token",
		})
		c.Close()
		return
	}

	log.Printf("✅ [WEBSOCKET] Token validated for user: %s", userID)

	// Get user's brands for subscription
	db := database.GetDB()
	var brands []models.BrandProfile
	db.Where("user_id = ?", userID).Find(&brands)

	brandIDs := make([]uuid.UUID, len(brands))
	for i, brand := range brands {
		brandIDs[i] = brand.ID
	}

	// Create WebSocket client
	clientID := uuid.New().String()
	client := &services.WebSocketClient{
		ID:       clientID,
		UserID:   userID,
		BrandIDs: brandIDs,
		Conn:     c,
		Send:     make(chan []byte, 256),
	}

	// Register client with hub
	h.hub.Register(client)

	// Get any pending sync notifications for this user
	conversationsToSync, err := h.hub.GetConversationsToSync(userID)
	syncRequired := err == nil && len(conversationsToSync) > 0

	if syncRequired {
		log.Printf("📤 [WEBSOCKET] User %s has %d conversations to sync", userID, len(conversationsToSync))
	}

	// Send welcome message with sync info
	c.WriteJSON(fiber.Map{
		"type":                  "connected",
		"message":               "WebSocket connected successfully",
		"user_id":               userID.String(),
		"brands":                len(brandIDs),
		"sync_required":         syncRequired,
		"conversations_to_sync": conversationsToSync, // List of conversation IDs that have new data
	})

	// Start goroutines for reading and writing
	go h.writePump(client)
	h.readPump(client)
}

// safeWriteJSON safely writes JSON to the WebSocket with mutex protection
func (h *WebSocketHandler) safeWriteJSON(client *services.WebSocketClient, data interface{}) error {
	client.Mu.Lock()
	defer client.Mu.Unlock()
	
	client.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return client.Conn.WriteJSON(data)
}

// readPump handles incoming messages from the client
func (h *WebSocketHandler) readPump(client *services.WebSocketClient) {
	defer func() {
		h.hub.Unregister(client)
		client.Conn.Close()
	}()

	// Set read deadline and pong handler
	client.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	client.Conn.SetPongHandler(func(string) error {
		client.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, msg, err := client.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("⚠️ [WEBSOCKET] Unexpected close: %v", err)
			}
			break
		}

		// Handle incoming messages (ping, subscribe, etc.)
		h.handleMessage(client, msg)
	}
}

// writePump sends messages to the client
func (h *WebSocketHandler) writePump(client *services.WebSocketClient) {
	ticker := time.NewTicker(30 * time.Second) // Ping every 30 seconds
	defer func() {
		ticker.Stop()
		client.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-client.Send:
			if !ok {
				// Channel closed
				client.Mu.Lock()
				client.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				client.Mu.Unlock()
				return
			}

			client.Mu.Lock()
			client.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := client.Conn.WriteMessage(websocket.TextMessage, message)
			client.Mu.Unlock()
			
			if err != nil {
				log.Printf("🔴 [WEBSOCKET] Write error: %v", err)
				return
			}

		case <-ticker.C:
			// Send ping
			client.Mu.Lock()
			client.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := client.Conn.WriteMessage(websocket.PingMessage, nil)
			client.Mu.Unlock()
			
			if err != nil {
				return
			}
		}
	}
}

// ClientMessage represents a message received from WebSocket client
type ClientMessage struct {
	Type            string   `json:"type"`
	ConversationID  string   `json:"conversation_id,omitempty"`
	ConversationIDs []string `json:"conversation_ids,omitempty"`
	MessageIDs      []string `json:"message_ids,omitempty"`
	Timestamp       string   `json:"timestamp,omitempty"`
}

// handleMessage processes incoming messages from clients
func (h *WebSocketHandler) handleMessage(client *services.WebSocketClient, msg []byte) {
	log.Printf("📨 [WEBSOCKET] Received from %s: %s", client.ID, string(msg))

	var clientMsg ClientMessage
	if err := json.Unmarshal(msg, &clientMsg); err != nil {
		h.safeWriteJSON(client, fiber.Map{
			"type":    "error",
			"message": "Invalid message format",
		})
		return
	}

	switch clientMsg.Type {
	case "ping":
		h.handlePing(client)

	case "mark_read":
		h.handleMarkRead(client, clientMsg)

	case "typing_start":
		h.handleTypingStart(client, clientMsg.ConversationID)

	case "typing_stop":
		h.handleTypingStop(client, clientMsg.ConversationID)

	case "subscribe":
		h.handleSubscribe(client, clientMsg.ConversationIDs)

	case "unsubscribe":
		h.handleUnsubscribe(client, clientMsg.ConversationIDs)

	default:
		h.safeWriteJSON(client, fiber.Map{
			"type":    "error",
			"message": "Unknown message type: " + clientMsg.Type,
		})
	}
}

// handlePing responds to client ping
func (h *WebSocketHandler) handlePing(client *services.WebSocketClient) {
	h.safeWriteJSON(client, fiber.Map{
		"type":        "pong",
		"timestamp":   time.Now().UTC(),
		"server_time": time.Now().UTC().Format(time.RFC3339),
	})
}

// handleMarkRead marks messages as read and updates conversation
func (h *WebSocketHandler) handleMarkRead(client *services.WebSocketClient, msg ClientMessage) {
	if msg.ConversationID == "" {
		h.safeWriteJSON(client, fiber.Map{
			"type":    "error",
			"message": "conversation_id is required",
		})
		return
	}

	convID, err := uuid.Parse(msg.ConversationID)
	if err != nil {
		h.safeWriteJSON(client, fiber.Map{
			"type":    "error",
			"message": "Invalid conversation_id",
		})
		return
	}

	db := database.GetDB()

	// Verify user owns this conversation's brand
	var conv models.Conversation
	if err := db.First(&conv, convID).Error; err != nil {
		h.safeWriteJSON(client, fiber.Map{
			"type":    "error",
			"message": "Conversation not found",
		})
		return
	}

	// Check if user owns the brand
	hasAccess := false
	for _, brandID := range client.BrandIDs {
		if brandID == conv.BrandID {
			hasAccess = true
			break
		}
	}
	if !hasAccess {
		h.safeWriteJSON(client, fiber.Map{
			"type":    "error",
			"message": "Access denied",
		})
		return
	}

	now := time.Now().UTC()
	markedCount := 0

	// If specific message IDs provided, mark only those
	if len(msg.MessageIDs) > 0 {
		messageUUIDs := make([]uuid.UUID, 0)
		for _, id := range msg.MessageIDs {
			if uid, err := uuid.Parse(id); err == nil {
				messageUUIDs = append(messageUUIDs, uid)
			}
		}

		if len(messageUUIDs) > 0 {
			result := db.Model(&models.ConversationMessage{}).
				Where("id IN ? AND conversation_id = ? AND is_read = ?", messageUUIDs, convID, false).
				Updates(map[string]interface{}{
					"is_read": true,
					"read_at": now,
					"read_by": "brand",
				})
			markedCount = int(result.RowsAffected)
		}
	} else {
		// Mark all unread messages from customer as read
		result := db.Model(&models.ConversationMessage{}).
			Where("conversation_id = ? AND sender = ? AND is_read = ?", convID, models.SenderCustomer, false).
			Updates(map[string]interface{}{
				"is_read": true,
				"read_at": now,
				"read_by": "brand",
			})
		markedCount = int(result.RowsAffected)
	}

	// Update conversation unread count and last read time
	db.Model(&conv).Updates(map[string]interface{}{
		"unread_count":       0,
		"last_read_at":       now,
		"brand_last_seen_at": now,
	})

	// Send acknowledgment
	h.safeWriteJSON(client, fiber.Map{
		"type":            "mark_read_ack",
		"conversation_id": msg.ConversationID,
		"marked_count":    markedCount,
		"success":         true,
	})

	log.Printf("✅ [WEBSOCKET] Marked %d messages as read in conversation %s", markedCount, msg.ConversationID)
}

// handleTypingStart notifies that brand owner is typing
func (h *WebSocketHandler) handleTypingStart(client *services.WebSocketClient, conversationID string) {
	if conversationID == "" {
		return
	}

	convID, err := uuid.Parse(conversationID)
	if err != nil {
		return
	}

	db := database.GetDB()
	var conv models.Conversation
	if err := db.First(&conv, convID).Error; err != nil {
		return
	}

	// TODO: Send typing indicator to Facebook/Instagram via their API
	// This would call facebookService.SendTypingIndicator()

	log.Printf("⌨️ [WEBSOCKET] Brand owner typing in conversation %s", conversationID)
}

// handleTypingStop notifies that brand owner stopped typing
func (h *WebSocketHandler) handleTypingStop(client *services.WebSocketClient, conversationID string) {
	if conversationID == "" {
		return
	}

	log.Printf("⌨️ [WEBSOCKET] Brand owner stopped typing in conversation %s", conversationID)
}

// handleSubscribe subscribes client to specific conversations
func (h *WebSocketHandler) handleSubscribe(client *services.WebSocketClient, conversationIDs []string) {
	// For now, clients are auto-subscribed to all their brands
	// This could be extended to filter specific conversations

	h.safeWriteJSON(client, fiber.Map{
		"type":       "subscribe_ack",
		"subscribed": conversationIDs,
		"success":    true,
	})

	log.Printf("📡 [WEBSOCKET] Client %s subscribed to %d conversations", client.ID, len(conversationIDs))
}

// handleUnsubscribe unsubscribes client from specific conversations
func (h *WebSocketHandler) handleUnsubscribe(client *services.WebSocketClient, conversationIDs []string) {
	h.safeWriteJSON(client, fiber.Map{
		"type":         "unsubscribe_ack",
		"unsubscribed": conversationIDs,
		"success":      true,
	})

	log.Printf("📡 [WEBSOCKET] Client %s unsubscribed from %d conversations", client.ID, len(conversationIDs))
}

// GetStats returns WebSocket statistics
func (h *WebSocketHandler) GetStats(c *fiber.Ctx) error {
	stats := h.hub.GetStats()
	return c.JSON(stats)
}
