package services

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/google/uuid"
)

// ===================================
// WebSocket Message Types
// ===================================

// WebSocketMessageType represents the type of real-time message
type WebSocketMessageType string

const (
	// Server → Client Events
	WSTypeNewMessage         WebSocketMessageType = "new_message"          // New chat message from customer
	WSTypeNewComment         WebSocketMessageType = "new_comment"          // New comment on post
	WSTypeAIResponse         WebSocketMessageType = "ai_response"          // AI auto-reply
	WSTypeNewOrder           WebSocketMessageType = "new_order"            // New order (auto or manual)
	WSTypeOrderUpdate        WebSocketMessageType = "order_update"         // Order status changed
	WSTypeConversation       WebSocketMessageType = "conversation"         // Conversation update
	WSTypeConversationUpdate WebSocketMessageType = "conversation_updated" // Conversation state changed
	WSTypeTyping             WebSocketMessageType = "typing"               // Customer typing status
	WSTypeTypingStart        WebSocketMessageType = "typing_start"         // Customer is typing
	WSTypeTypingStop         WebSocketMessageType = "typing_stop"          // Customer stopped typing
	WSTypeMessageRead        WebSocketMessageType = "message_read"         // Customer read our messages
	WSTypeMessageDelivered   WebSocketMessageType = "message_delivered"    // Message delivered to customer
	WSTypeUnreadCount        WebSocketMessageType = "unread_count_update"  // Unread count changed
	WSTypeHeartbeat          WebSocketMessageType = "heartbeat"            // Server heartbeat
	WSTypePong               WebSocketMessageType = "pong"                 // Pong response
	WSTypeConnected          WebSocketMessageType = "connected"            // Connection established
	WSTypeError              WebSocketMessageType = "error"                // Error message

	// Client → Server Events (handled by handler)
	WSTypeMarkRead    WebSocketMessageType = "mark_read"    // Mark messages as read
	WSTypeTypingBrand WebSocketMessageType = "typing_start" // Brand owner typing
	WSTypeTypingStop2 WebSocketMessageType = "typing_stop"  // Brand owner stopped typing
	WSTypeSubscribe   WebSocketMessageType = "subscribe"    // Subscribe to conversation
	WSTypeUnsubscribe WebSocketMessageType = "unsubscribe"  // Unsubscribe from conversation
	WSTypePing        WebSocketMessageType = "ping"         // Client ping
)

// WebSocketMessage is the message format for WebSocket communication
type WebSocketMessage struct {
	Type      WebSocketMessageType   `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	BrandID   string                 `json:"brand_id,omitempty"`
	Data      map[string]interface{} `json:"data,omitempty"`
}

// ===================================
// WebSocket Client
// ===================================

// WebSocketClient represents a connected WebSocket client
type WebSocketClient struct {
	ID       string
	UserID   uuid.UUID
	BrandIDs []uuid.UUID // User can subscribe to multiple brands
	Conn     *websocket.Conn
	Send     chan []byte
	hub      *WebSocketHub
	Mu       sync.Mutex // Protects concurrent writes to Conn (exported for handler access)
}

// ===================================
// WebSocket Hub (Redis-backed)
// ===================================

// WebSocketHub manages all WebSocket connections with Redis backend
type WebSocketHub struct {
	// Redis session store (production-ready, scalable)
	redisStore *RedisWSSessionStore

	// Local client connections (for message delivery to actual WebSocket connections)
	// This maps clientID → actual WebSocket connection
	localConns map[string]*WebSocketClient
	connMu     sync.RWMutex

	// Channels for operations
	register   chan *WebSocketClient
	unregister chan *WebSocketClient

	// State
	mu      sync.Mutex
	started bool
}

// BrandBroadcast is a message to broadcast to all clients subscribed to a brand
type BrandBroadcast struct {
	BrandID uuid.UUID
	Message *WebSocketMessage
}

// Global WebSocket hub instance
var wsHub *WebSocketHub
var wsHubOnce sync.Once

// GetWebSocketHub returns the singleton WebSocket hub instance
func GetWebSocketHub() *WebSocketHub {
	wsHubOnce.Do(func() {
		wsHub = &WebSocketHub{
			localConns: make(map[string]*WebSocketClient),
			register:   make(chan *WebSocketClient, 100),
			unregister: make(chan *WebSocketClient, 100),
		}
	})
	return wsHub
}

// InitializeWithRedis initializes the hub with Redis backend
// This must be called at server startup with the Redis client
func (h *WebSocketHub) InitializeWithRedis(redisStore *RedisWSSessionStore) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.started {
		return nil
	}

	h.redisStore = redisStore

	// Start the Redis session store with our message callback
	if err := redisStore.Start(h.handleRedisMessage); err != nil {
		return err
	}

	// Start local connection handlers
	go h.run()

	h.started = true
	log.Println("✅ [WEBSOCKET] Hub initialized with Redis backend")
	return nil
}

// handleRedisMessage is called when a message is received from Redis Pub/Sub
// This delivers messages from other servers to local clients
func (h *WebSocketHub) handleRedisMessage(clientID string, message []byte) {
	h.connMu.RLock()
	client, exists := h.localConns[clientID]
	h.connMu.RUnlock()

	if !exists {
		return
	}

	select {
	case client.Send <- message:
		// Message sent
	default:
		// Client buffer full, log warning
		log.Printf("⚠️ [WEBSOCKET] Client %s buffer full, message dropped", clientID)
	}
}

// run is the main event loop for the WebSocket hub
func (h *WebSocketHub) run() {
	for {
		select {
		case client := <-h.register:
			h.registerClient(client)

		case client := <-h.unregister:
			h.unregisterClient(client)
		}
	}
}

// registerClient adds a new client to the hub
func (h *WebSocketHub) registerClient(client *WebSocketClient) {
	ctx := context.Background()

	// 🔍 DIAGNOSTIC: Log registration details
	log.Printf("🔗 [WS-REGISTER] ═══════════════════════════════════════════════════════")
	log.Printf("🔗 [WS-REGISTER] New client connecting:")
	log.Printf("   → Client ID: %s", client.ID)
	log.Printf("   → User ID: %s", client.UserID)
	log.Printf("   → Initial brand subscriptions: %d", len(client.BrandIDs))

	// Log each brand subscription
	for i, bid := range client.BrandIDs {
		log.Printf("   → Brand[%d]: %s", i, bid)
	}

	if len(client.BrandIDs) == 0 {
		log.Printf("⚠️ [WS-REGISTER] WARNING: Client has NO brand subscriptions!")
		log.Printf("⚠️ [WS-REGISTER] Client must send 'subscribe' message to receive brand events!")
	}

	// Add to local connections
	h.connMu.Lock()
	h.localConns[client.ID] = client
	totalClients := len(h.localConns)
	h.connMu.Unlock()

	log.Printf("✅ [WS-REGISTER] Added to local connections (total: %d)", totalClients)

	// Add session to Redis
	if h.redisStore != nil {
		session := &WSClientSession{
			ClientID: client.ID,
			UserID:   client.UserID,
			BrandIDs: client.BrandIDs,
		}
		if err := h.redisStore.AddSession(ctx, session); err != nil {
			log.Printf("🔴 [WS-REGISTER] Failed to add session to Redis: %v", err)
		} else {
			log.Printf("✅ [WS-REGISTER] Session added to Redis")
		}
	}

	log.Printf("🔗 [WS-REGISTER] ═══════════════════════════════════════════════════════")
}

// unregisterClient removes a client from the hub
func (h *WebSocketHub) unregisterClient(client *WebSocketClient) {
	ctx := context.Background()

	// Remove from local connections
	h.connMu.Lock()
	delete(h.localConns, client.ID)
	h.connMu.Unlock()

	// Remove session from Redis
	if h.redisStore != nil {
		if err := h.redisStore.RemoveSession(ctx, client.ID); err != nil {
			log.Printf("⚠️ [WEBSOCKET] Failed to remove session from Redis: %v", err)
		}
	}

	// Close send channel safely
	select {
	case <-client.Send:
		// Channel already closed
	default:
		close(client.Send)
	}

	log.Printf("🔴 [WEBSOCKET] Client unregistered: %s", client.ID)
}

// Register adds a client to the hub
func (h *WebSocketHub) Register(client *WebSocketClient) {
	client.hub = h
	h.register <- client
}

// Unregister removes a client from the hub
func (h *WebSocketHub) Unregister(client *WebSocketClient) {
	h.unregister <- client
}

// ===================================
// Broadcasting Methods
// ===================================

// BroadcastToUser sends a message to all of a user's connected clients
func (h *WebSocketHub) BroadcastToUser(userID uuid.UUID, message *WebSocketMessage) {
	message.Timestamp = time.Now().UTC()

	msgBytes, err := json.Marshal(message)
	if err != nil {
		log.Printf("🔴 [WEBSOCKET] Failed to marshal message: %v", err)
		return
	}

	if h.redisStore != nil {
		// Use Redis for cross-server broadcasting
		ctx := context.Background()
		if err := h.redisStore.BroadcastToUser(ctx, userID, msgBytes); err != nil {
			log.Printf("⚠️ [WEBSOCKET] Redis broadcast to user failed: %v", err)
		}
	} else {
		// Fallback: deliver to local clients only (not recommended for production)
		h.connMu.RLock()
		for _, client := range h.localConns {
			if client.UserID == userID {
				select {
				case client.Send <- msgBytes:
				default:
				}
			}
		}
		h.connMu.RUnlock()
	}
}

// BroadcastToBrand sends a message to all clients subscribed to a brand
// Returns the number of local clients that received the message
func (h *WebSocketHub) BroadcastToBrand(brandID uuid.UUID, message *WebSocketMessage) int {
	message.Timestamp = time.Now().UTC()
	message.BrandID = brandID.String()

	// 🔍 DIAGNOSTIC: Log broadcast attempt
	log.Printf("📡 [WS-BROADCAST] ═══════════════════════════════════════════════════════")
	log.Printf("📡 [WS-BROADCAST] Broadcasting %s to brand %s", message.Type, brandID)

	msgBytes, err := json.Marshal(message)
	if err != nil {
		log.Printf("🔴 [WS-BROADCAST] Failed to marshal message: %v", err)
		return 0
	}

	if h.redisStore != nil {
		// Use Redis for cross-server broadcasting
		log.Printf("📡 [WS-BROADCAST] Using Redis Pub/Sub for cross-server delivery")
		ctx := context.Background()
		if err := h.redisStore.BroadcastToBrand(ctx, brandID, msgBytes); err != nil {
			log.Printf("🔴 [WS-BROADCAST] Redis broadcast failed: %v", err)
		} else {
			log.Printf("✅ [WS-BROADCAST] Published to Redis channel for brand %s", brandID)
		}
	} else {
		// Fallback: deliver to local clients only (not recommended for production)
		log.Printf("⚠️ [WS-BROADCAST] Redis not available, using local-only delivery")
	}

	// 🔍 DIAGNOSTIC: Always log local delivery stats
	h.connMu.RLock()
	totalClients := len(h.localConns)
	sentCount := 0
	subscribedClients := []string{}

	for clientID, client := range h.localConns {
		clientSubscribed := false
		for _, bid := range client.BrandIDs {
			if bid == brandID {
				clientSubscribed = true
				subscribedClients = append(subscribedClients, clientID[:8]+"...")

				// Send to local client (even if Redis is enabled, for this server's clients)
				select {
				case client.Send <- msgBytes:
					sentCount++
					log.Printf("✅ [WS-BROADCAST] Sent to client %s (user: %s)", clientID[:8]+"...", client.UserID)
				default:
					log.Printf("⚠️ [WS-BROADCAST] Client %s buffer full, message dropped!", clientID[:8]+"...")
				}
				break
			}
		}
		if !clientSubscribed {
			// Log why this client didn't receive the message
			brandList := make([]string, len(client.BrandIDs))
			for i, b := range client.BrandIDs {
				brandList[i] = b.String()[:8] + "..."
			}
			log.Printf("ℹ️ [WS-BROADCAST] Client %s NOT subscribed (subscribed to: %v)", clientID[:8]+"...", brandList)
		}
	}
	h.connMu.RUnlock()

	// Summary
	log.Printf("📊 [WS-BROADCAST] Summary: %d/%d local clients received message", sentCount, totalClients)
	if sentCount == 0 && totalClients > 0 {
		log.Printf("⚠️ [WS-BROADCAST] WARNING: No clients subscribed to brand %s!", brandID)
	}
	if totalClients == 0 {
		log.Printf("⚠️ [WS-BROADCAST] WARNING: No clients connected at all!")
	}
	log.Printf("📡 [WS-BROADCAST] ═══════════════════════════════════════════════════════")

	return sentCount
}

// QueueSyncNotification queues a sync hint for an offline user
// This is called when a broadcast doesn't reach any clients
// The sync hint tells the client which conversations to fetch from REST API on reconnect
func (h *WebSocketHub) QueueSyncNotification(userID uuid.UUID, msgType string, brandID, conversationID, messageID string) {
	if h.redisStore == nil {
		log.Printf("⚠️ [WS-SYNC] Cannot queue sync notification - Redis not available")
		return
	}

	ctx := context.Background()
	notification := &SyncNotification{
		Type:           msgType,
		BrandID:        brandID,
		ConversationID: conversationID,
		MessageID:      messageID,
	}

	if err := h.redisStore.QueueSyncNotification(ctx, userID, notification); err != nil {
		log.Printf("🔴 [WS-SYNC] Failed to queue sync notification: %v", err)
	}
}

// GetConversationsToSync retrieves pending sync hints for a user
// This is called when a client connects to deliver any missed messages
func (h *WebSocketHub) GetConversationsToSync(userID uuid.UUID) ([]string, error) {
	if h.redisStore == nil {
		return nil, nil
	}

	ctx := context.Background()
	return h.redisStore.GetConversationsToSync(ctx, userID)
}

// BroadcastToAll sends a message to all connected clients
func (h *WebSocketHub) BroadcastToAll(message *WebSocketMessage) {
	message.Timestamp = time.Now().UTC()

	msgBytes, err := json.Marshal(message)
	if err != nil {
		log.Printf("🔴 [WEBSOCKET] Failed to marshal message: %v", err)
		return
	}

	if h.redisStore != nil {
		ctx := context.Background()
		if err := h.redisStore.BroadcastToAll(ctx, msgBytes); err != nil {
			log.Printf("⚠️ [WEBSOCKET] Redis broadcast to all failed: %v", err)
		}
	} else {
		h.connMu.RLock()
		for _, client := range h.localConns {
			select {
			case client.Send <- msgBytes:
			default:
			}
		}
		h.connMu.RUnlock()
	}
}

// ===================================
// Convenience Broadcast Methods
// ===================================

// NewMessageData contains all data for a new message broadcast
type NewMessageData struct {
	ConversationID    string    `json:"conversation_id"`
	MessageID         string    `json:"message_id"`                    // Our UUID
	PlatformMessageID string    `json:"platform_message_id,omitempty"` // Facebook's mid or comment_id
	Message           string    `json:"message"`
	CustomerName      string    `json:"customer_name"`
	CustomerAvatar    *string   `json:"customer_avatar,omitempty"`
	Platform          string    `json:"platform"`
	Sender            string    `json:"sender"` // "customer", "ai", "human"
	UserID            uuid.UUID `json:"-"`      // Brand owner's user ID (for sync queue, not sent to client)

	// ⭐ Conversation metadata (Hybrid approach - Industry standard)
	ConversationUnreadCount   int       `json:"conversation_unread_count"`    // Current unread count for THIS conversation
	ConversationMessageCount  int       `json:"conversation_message_count"`   // Total messages in THIS conversation
	ConversationLastMessageAt time.Time `json:"conversation_last_message_at"` // Last message timestamp
}

// NewCommentData contains all data for a new comment broadcast
type NewCommentData struct {
	ConversationID    string    `json:"conversation_id"`
	MessageID         string    `json:"message_id"`                    // Our UUID
	PlatformMessageID string    `json:"platform_message_id,omitempty"` // Facebook's comment_id
	PostID            string    `json:"post_id"`
	Message           string    `json:"message"` // Use "message" to match Facebook's naming
	CustomerName      string    `json:"customer_name"`
	CustomerAvatar    *string   `json:"customer_avatar,omitempty"`
	Platform          string    `json:"platform"`
	Sender            string    `json:"sender"` // "customer", "ai", "human"
	UserID            uuid.UUID `json:"-"`      // Brand owner's user ID (for sync queue, not sent to client)

	// ⭐ Conversation metadata (Hybrid approach - Industry standard)
	ConversationUnreadCount   int       `json:"conversation_unread_count"`    // Current unread count for THIS conversation
	ConversationMessageCount  int       `json:"conversation_message_count"`   // Total messages in THIS conversation
	ConversationLastMessageAt time.Time `json:"conversation_last_message_at"` // Last message timestamp
}

// SendNewMessage broadcasts a new chat message to brand subscribers
// ENHANCED: Now includes message_id and platform_message_id for frontend sync
// Also queues sync notification for offline users
func (h *WebSocketHub) SendNewMessage(brandID uuid.UUID, data *NewMessageData) {
	// 🔍 DIAGNOSTIC: Log new message broadcast
	log.Printf("💬 [WS-NEW_MESSAGE] Sending new_message event:")
	log.Printf("   → Brand: %s", brandID)
	log.Printf("   → Conversation: %s", data.ConversationID)
	log.Printf("   → Message ID: %s", data.MessageID)
	log.Printf("   → Customer: %s", data.CustomerName)
	log.Printf("   → Platform: %s", data.Platform)
	log.Printf("   → Content: %.50s...", data.Message)
	log.Printf("   → Conversation unread: %d", data.ConversationUnreadCount)
	log.Printf("   → Conversation messages: %d", data.ConversationMessageCount)
	log.Printf("   → Conversation updated: %s", data.ConversationLastMessageAt.Format(time.RFC3339))

	sentCount := h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeNewMessage,
		Data: map[string]interface{}{
			"conversation_id":              data.ConversationID,
			"message_id":                   data.MessageID,
			"platform_message_id":          data.PlatformMessageID,
			"message":                      data.Message,
			"customer_name":                data.CustomerName,
			"customer_avatar":              data.CustomerAvatar,
			"platform":                     data.Platform,
			"sender":                       data.Sender,
			"conversation_unread_count":    data.ConversationUnreadCount,
			"conversation_message_count":   data.ConversationMessageCount,
			"conversation_last_message_at": data.ConversationLastMessageAt.Format(time.RFC3339),
		},
	})

	// Queue sync notification if no clients received the message
	if sentCount == 0 && data.UserID != uuid.Nil {
		log.Printf("📦 [WS-NEW_MESSAGE] No clients received message, queueing sync notification for user %s", data.UserID)
		h.QueueSyncNotification(data.UserID, string(WSTypeNewMessage), brandID.String(), data.ConversationID, data.MessageID)
	}
}

// SendNewComment broadcasts a new comment to brand subscribers
// ENHANCED: Now includes conversation_id, message_id, and uses "message" field (matching FB)
// Also queues sync notification for offline users
func (h *WebSocketHub) SendNewComment(brandID uuid.UUID, data *NewCommentData) {
	// 🔍 DIAGNOSTIC: Log new comment broadcast
	log.Printf("💬 [WS-NEW_COMMENT] Sending new_comment event:")
	log.Printf("   → Brand: %s", brandID)
	log.Printf("   → Conversation: %s", data.ConversationID)
	log.Printf("   → Message ID: %s", data.MessageID)
	log.Printf("   → Post ID: %s", data.PostID)
	log.Printf("   → Customer: %s", data.CustomerName)
	log.Printf("   → Platform: %s", data.Platform)
	log.Printf("   → Content: %.50s...", data.Message)
	log.Printf("   → Conversation unread: %d", data.ConversationUnreadCount)
	log.Printf("   → Conversation messages: %d", data.ConversationMessageCount)
	log.Printf("   → Conversation updated: %s", data.ConversationLastMessageAt.Format(time.RFC3339))

	sentCount := h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeNewComment,
		Data: map[string]interface{}{
			"conversation_id":              data.ConversationID,
			"message_id":                   data.MessageID,
			"platform_message_id":          data.PlatformMessageID,
			"post_id":                      data.PostID,
			"message":                      data.Message,
			"customer_name":                data.CustomerName,
			"customer_avatar":              data.CustomerAvatar,
			"platform":                     data.Platform,
			"sender":                       data.Sender,
			"conversation_unread_count":    data.ConversationUnreadCount,
			"conversation_message_count":   data.ConversationMessageCount,
			"conversation_last_message_at": data.ConversationLastMessageAt.Format(time.RFC3339),
		},
	})

	// Queue sync notification if no clients received the message
	if sentCount == 0 && data.UserID != uuid.Nil {
		log.Printf("📦 [WS-NEW_COMMENT] No clients received comment, queueing sync notification for user %s", data.UserID)
		h.QueueSyncNotification(data.UserID, string(WSTypeNewComment), brandID.String(), data.ConversationID, data.MessageID)
	}
}

// SendNewOrder broadcasts a new order to brand subscribers
func (h *WebSocketHub) SendNewOrder(brandID uuid.UUID, orderID, orderNumber string, totalAmount float64, isAutoOrder bool, customerName string) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeNewOrder,
		Data: map[string]interface{}{
			"order_id":      orderID,
			"order_number":  orderNumber,
			"total_amount":  totalAmount,
			"is_auto_order": isAutoOrder,
			"customer_name": customerName,
		},
	})
}

// SendOrderUpdate broadcasts an order status update to brand subscribers
func (h *WebSocketHub) SendOrderUpdate(brandID uuid.UUID, orderID, orderNumber, newStatus string) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeOrderUpdate,
		Data: map[string]interface{}{
			"order_id":     orderID,
			"order_number": orderNumber,
			"status":       newStatus,
		},
	})
}

// SendTypingIndicator broadcasts typing status from customer
func (h *WebSocketHub) SendTypingIndicator(brandID uuid.UUID, conversationID, customerName string, isTyping bool) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeTyping,
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"customer_name":   customerName,
			"is_typing":       isTyping,
		},
	})
}

// SendMessageRead broadcasts when customer reads brand's messages
func (h *WebSocketHub) SendMessageRead(brandID uuid.UUID, conversationID string, messageIDs []string, readBy string) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeMessageRead,
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"message_ids":     messageIDs,
			"read_by":         readBy,
		},
	})
}

// SendConversationUpdated broadcasts when conversation state changes
func (h *WebSocketHub) SendConversationUpdated(brandID uuid.UUID, conversationID string, changes map[string]interface{}) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeConversationUpdate,
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"changes":         changes,
		},
	})
}

// SendUnreadCountUpdate broadcasts updated unread counts
func (h *WebSocketHub) SendUnreadCountUpdate(brandID uuid.UUID, totalUnread int, conversationsWithUnread int, byPlatform map[string]int) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeUnreadCount,
		Data: map[string]interface{}{
			"total_unread":              totalUnread,
			"conversations_with_unread": conversationsWithUnread,
			"by_platform":               byPlatform,
		},
	})
}

// SendAIResponse broadcasts AI auto-reply
func (h *WebSocketHub) SendAIResponse(brandID uuid.UUID, conversationID, messageID, content, aiModel string, latencyMs int) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeAIResponse,
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"message_id":      messageID,
			"content":         content,
			"ai_model":        aiModel,
			"ai_latency_ms":   latencyMs,
		},
	})
}

// ===================================
// Subscription Updates
// ===================================

// UpdateClientBrands updates which brands a client is subscribed to
func (h *WebSocketHub) UpdateClientBrands(clientID string, brandIDs []uuid.UUID) error {
	// 🔍 DIAGNOSTIC: Log subscription update
	brandList := make([]string, len(brandIDs))
	for i, b := range brandIDs {
		brandList[i] = b.String()
	}
	log.Printf("🔔 [WS-SUBSCRIBE] ═══════════════════════════════════════════════════════")
	log.Printf("🔔 [WS-SUBSCRIBE] Updating subscriptions for client %s", clientID[:8]+"...")
	log.Printf("🔔 [WS-SUBSCRIBE] New brand subscriptions: %v", brandList)

	// Update local connection
	h.connMu.Lock()
	if client, exists := h.localConns[clientID]; exists {
		oldBrands := make([]string, len(client.BrandIDs))
		for i, b := range client.BrandIDs {
			oldBrands[i] = b.String()
		}
		log.Printf("🔔 [WS-SUBSCRIBE] Previous subscriptions: %v", oldBrands)
		client.BrandIDs = brandIDs
		log.Printf("✅ [WS-SUBSCRIBE] Local connection updated successfully")
	} else {
		log.Printf("⚠️ [WS-SUBSCRIBE] Client %s not found in local connections!", clientID[:8]+"...")
	}
	h.connMu.Unlock()

	// Update Redis
	if h.redisStore != nil {
		ctx := context.Background()
		err := h.redisStore.UpdateBrandSubscriptions(ctx, clientID, brandIDs)
		if err != nil {
			log.Printf("🔴 [WS-SUBSCRIBE] Redis update failed: %v", err)
		} else {
			log.Printf("✅ [WS-SUBSCRIBE] Redis subscription updated")
		}
		log.Printf("🔔 [WS-SUBSCRIBE] ═══════════════════════════════════════════════════════")
		return err
	}
	log.Printf("🔔 [WS-SUBSCRIBE] ═══════════════════════════════════════════════════════")
	return nil
}

// DebugListAllClients prints all connected clients and their subscriptions (for debugging)
func (h *WebSocketHub) DebugListAllClients() {
	h.connMu.RLock()
	defer h.connMu.RUnlock()

	log.Printf("🔍 [WS-DEBUG] ═══════════════════════════════════════════════════════")
	log.Printf("🔍 [WS-DEBUG] Total connected clients: %d", len(h.localConns))

	for clientID, client := range h.localConns {
		brandList := make([]string, len(client.BrandIDs))
		for i, b := range client.BrandIDs {
			brandList[i] = b.String()[:8] + "..."
		}
		log.Printf("🔍 [WS-DEBUG] Client %s (user: %s) → Brands: %v",
			clientID[:8]+"...", client.UserID, brandList)
	}

	if len(h.localConns) == 0 {
		log.Printf("🔍 [WS-DEBUG] No clients connected!")
	}
	log.Printf("🔍 [WS-DEBUG] ═══════════════════════════════════════════════════════")
}

// ===================================
// Statistics
// ===================================

// GetStats returns current WebSocket connection statistics
func (h *WebSocketHub) GetStats() map[string]interface{} {
	h.connMu.RLock()
	localClientCount := len(h.localConns)
	h.connMu.RUnlock()

	stats := map[string]interface{}{
		"local_clients": localClientCount,
		"redis_enabled": h.redisStore != nil,
	}

	// Get distributed stats from Redis
	if h.redisStore != nil {
		ctx := context.Background()
		redisStats := h.redisStore.GetStats(ctx)
		for k, v := range redisStats {
			stats[k] = v
		}
	}

	return stats
}

// GetLocalClientCount returns the number of clients connected to this server
func (h *WebSocketHub) GetLocalClientCount() int {
	h.connMu.RLock()
	defer h.connMu.RUnlock()
	return len(h.localConns)
}

// GetBrandSubscriberCount returns the number of clients subscribed to a brand
func (h *WebSocketHub) GetBrandSubscriberCount(brandID uuid.UUID) int64 {
	if h.redisStore != nil {
		ctx := context.Background()
		count, _ := h.redisStore.GetBrandSubscriberCount(ctx, brandID)
		return count
	}

	// Fallback: count local clients only
	h.connMu.RLock()
	defer h.connMu.RUnlock()
	var count int64
	for _, client := range h.localConns {
		for _, bid := range client.BrandIDs {
			if bid == brandID {
				count++
				break
			}
		}
	}
	return count
}

// Stop gracefully shuts down the WebSocket hub
func (h *WebSocketHub) Stop() {
	if h.redisStore != nil {
		h.redisStore.Stop()
	}
	log.Println("✅ [WEBSOCKET] Hub stopped")
}
