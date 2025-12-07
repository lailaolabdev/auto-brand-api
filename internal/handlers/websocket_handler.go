package handlers

import (
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/digital-artisan/auto-brand-api/pkg/utils"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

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
		log.Printf("🔴 [WEBSOCKET] Connection rejected: no token")
		c.WriteJSON(fiber.Map{"type": "error", "message": "Authorization token required"})
		c.Close()
		return
	}

	// Validate JWT token
	claims, err := utils.ValidateToken(token, h.jwtSecret)
	if err != nil {
		log.Printf("🔴 [WEBSOCKET] Connection rejected: invalid token")
		c.WriteJSON(fiber.Map{"type": "error", "message": "Invalid or expired token"})
		c.Close()
		return
	}

	userID := claims.UserID
	if userID == uuid.Nil {
		log.Printf("🔴 [WEBSOCKET] Connection rejected: invalid user ID")
		c.WriteJSON(fiber.Map{"type": "error", "message": "Invalid user ID"})
		c.Close()
		return
	}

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

	// Send welcome message
	c.WriteJSON(fiber.Map{
		"type":    "connected",
		"message": "WebSocket connected successfully",
		"user_id": userID.String(),
		"brands":  len(brandIDs),
	})

	// Start goroutines for reading and writing
	go h.writePump(client)
	h.readPump(client)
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
				client.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			client.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("🔴 [WEBSOCKET] Write error: %v", err)
				return
			}

		case <-ticker.C:
			// Send ping
			client.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// handleMessage processes incoming messages from clients
func (h *WebSocketHandler) handleMessage(client *services.WebSocketClient, msg []byte) {
	// For now, we just handle ping/pong
	// Future: handle subscribe to specific conversation, etc.
	log.Printf("📨 [WEBSOCKET] Received from %s: %s", client.ID, string(msg))

	// Echo back for testing
	client.Conn.WriteJSON(fiber.Map{
		"type": "pong",
		"time": time.Now().UTC(),
	})
}

// GetStats returns WebSocket statistics
func (h *WebSocketHandler) GetStats(c *fiber.Ctx) error {
	stats := h.hub.GetStats()
	return c.JSON(stats)
}
