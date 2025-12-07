package services

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/google/uuid"
)

// WebSocketMessageType represents the type of real-time message
type WebSocketMessageType string

const (
	WSTypeNewMessage     WebSocketMessageType = "new_message"  // New chat message from customer
	WSTypeNewComment     WebSocketMessageType = "new_comment"  // New comment on post
	WSTypeNewOrder       WebSocketMessageType = "new_order"    // New order (auto or manual)
	WSTypeOrderUpdate    WebSocketMessageType = "order_update" // Order status changed
	WSTypeConversation   WebSocketMessageType = "conversation" // Conversation update
	WSTypeTypingStart    WebSocketMessageType = "typing_start" // Customer is typing
	WSTypeTypingStop     WebSocketMessageType = "typing_stop"  // Customer stopped typing
	WSTypeConnectionTest WebSocketMessageType = "ping"         // Connection test
	WSTypeError          WebSocketMessageType = "error"        // Error message
)

// WebSocketMessage is the message format for WebSocket communication
type WebSocketMessage struct {
	Type      WebSocketMessageType   `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	BrandID   string                 `json:"brand_id,omitempty"`
	Data      map[string]interface{} `json:"data,omitempty"`
}

// WebSocketClient represents a connected WebSocket client
type WebSocketClient struct {
	ID       string
	UserID   uuid.UUID
	BrandIDs []uuid.UUID // User can subscribe to multiple brands
	Conn     *websocket.Conn
	Send     chan []byte
}

// WebSocketHub manages all WebSocket connections
type WebSocketHub struct {
	// Registered clients by user ID
	clients map[uuid.UUID]map[string]*WebSocketClient

	// Brand subscriptions: brandID -> set of client IDs
	brandSubscriptions map[uuid.UUID]map[string]bool

	// Channels for operations
	register   chan *WebSocketClient
	unregister chan *WebSocketClient
	broadcast  chan *BrandBroadcast

	// Mutex for thread-safe operations
	mu sync.RWMutex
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
			clients:            make(map[uuid.UUID]map[string]*WebSocketClient),
			brandSubscriptions: make(map[uuid.UUID]map[string]bool),
			register:           make(chan *WebSocketClient, 100),
			unregister:         make(chan *WebSocketClient, 100),
			broadcast:          make(chan *BrandBroadcast, 1000),
		}
		go wsHub.run()
		log.Println("✅ [WEBSOCKET] Hub initialized")
	})
	return wsHub
}

// run is the main event loop for the WebSocket hub
func (h *WebSocketHub) run() {
	for {
		select {
		case client := <-h.register:
			h.registerClient(client)

		case client := <-h.unregister:
			h.unregisterClient(client)

		case broadcast := <-h.broadcast:
			h.broadcastToBrand(broadcast)
		}
	}
}

// registerClient adds a new client to the hub
func (h *WebSocketHub) registerClient(client *WebSocketClient) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Add to user's clients
	if h.clients[client.UserID] == nil {
		h.clients[client.UserID] = make(map[string]*WebSocketClient)
	}
	h.clients[client.UserID][client.ID] = client

	// Subscribe to brands
	for _, brandID := range client.BrandIDs {
		if h.brandSubscriptions[brandID] == nil {
			h.brandSubscriptions[brandID] = make(map[string]bool)
		}
		h.brandSubscriptions[brandID][client.ID] = true
	}

	log.Printf("✅ [WEBSOCKET] Client registered: %s (user: %s, brands: %d)",
		client.ID, client.UserID, len(client.BrandIDs))
}

// unregisterClient removes a client from the hub
func (h *WebSocketHub) unregisterClient(client *WebSocketClient) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Remove from brand subscriptions
	for _, brandID := range client.BrandIDs {
		if h.brandSubscriptions[brandID] != nil {
			delete(h.brandSubscriptions[brandID], client.ID)
			if len(h.brandSubscriptions[brandID]) == 0 {
				delete(h.brandSubscriptions, brandID)
			}
		}
	}

	// Remove from user's clients
	if h.clients[client.UserID] != nil {
		delete(h.clients[client.UserID], client.ID)
		if len(h.clients[client.UserID]) == 0 {
			delete(h.clients, client.UserID)
		}
	}

	// Close send channel
	close(client.Send)

	log.Printf("🔴 [WEBSOCKET] Client unregistered: %s", client.ID)
}

// broadcastToBrand sends a message to all clients subscribed to a brand
func (h *WebSocketHub) broadcastToBrand(broadcast *BrandBroadcast) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	subscribers := h.brandSubscriptions[broadcast.BrandID]
	if subscribers == nil || len(subscribers) == 0 {
		return
	}

	// Serialize message
	msgBytes, err := json.Marshal(broadcast.Message)
	if err != nil {
		log.Printf("🔴 [WEBSOCKET] Failed to marshal message: %v", err)
		return
	}

	// Send to all subscribed clients
	sentCount := 0
	for clientID := range subscribers {
		// Find the client
		for _, userClients := range h.clients {
			if client, exists := userClients[clientID]; exists {
				select {
				case client.Send <- msgBytes:
					sentCount++
				default:
					// Client's send buffer is full, skip
					log.Printf("⚠️ [WEBSOCKET] Client %s buffer full, skipping", clientID)
				}
				break
			}
		}
	}

	log.Printf("📡 [WEBSOCKET] Broadcast to brand %s: %d clients", broadcast.BrandID, sentCount)
}

// Register adds a client to the hub
func (h *WebSocketHub) Register(client *WebSocketClient) {
	h.register <- client
}

// Unregister removes a client from the hub
func (h *WebSocketHub) Unregister(client *WebSocketClient) {
	h.unregister <- client
}

// BroadcastToUser sends a message to all of a user's connected clients
func (h *WebSocketHub) BroadcastToUser(userID uuid.UUID, message *WebSocketMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	userClients := h.clients[userID]
	if userClients == nil || len(userClients) == 0 {
		return
	}

	msgBytes, err := json.Marshal(message)
	if err != nil {
		log.Printf("🔴 [WEBSOCKET] Failed to marshal message: %v", err)
		return
	}

	for _, client := range userClients {
		select {
		case client.Send <- msgBytes:
		default:
			// Buffer full
		}
	}
}

// BroadcastToBrand sends a message to all clients subscribed to a brand
func (h *WebSocketHub) BroadcastToBrand(brandID uuid.UUID, message *WebSocketMessage) {
	message.Timestamp = time.Now().UTC()
	message.BrandID = brandID.String()

	h.broadcast <- &BrandBroadcast{
		BrandID: brandID,
		Message: message,
	}
}

// SendNewMessage broadcasts a new chat message to brand subscribers
func (h *WebSocketHub) SendNewMessage(brandID uuid.UUID, conversationID, customerName, messageText, platform string) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeNewMessage,
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"customer_name":   customerName,
			"message":         messageText,
			"platform":        platform,
		},
	})
}

// SendNewComment broadcasts a new comment to brand subscribers
func (h *WebSocketHub) SendNewComment(brandID uuid.UUID, postID, customerName, commentText, platform string) {
	h.BroadcastToBrand(brandID, &WebSocketMessage{
		Type: WSTypeNewComment,
		Data: map[string]interface{}{
			"post_id":       postID,
			"customer_name": customerName,
			"comment":       commentText,
			"platform":      platform,
		},
	})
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

// GetStats returns current WebSocket connection statistics
func (h *WebSocketHub) GetStats() map[string]interface{} {
	h.mu.RLock()
	defer h.mu.RUnlock()

	totalClients := 0
	for _, userClients := range h.clients {
		totalClients += len(userClients)
	}

	return map[string]interface{}{
		"total_clients":    totalClients,
		"total_users":      len(h.clients),
		"total_brand_subs": len(h.brandSubscriptions),
		"broadcast_queue":  len(h.broadcast),
	}
}
