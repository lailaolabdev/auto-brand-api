package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

// =============================
// Redis WebSocket Session Store
// =============================
// Production-ready WebSocket session management using Redis.
// Enables horizontal scaling with multiple server instances.
//
// Architecture:
// - Each server registers itself and sends heartbeats
// - Client sessions are stored in Redis with server affinity
// - Pub/Sub enables cross-server message broadcasting
// - Automatic cleanup of stale sessions from dead servers

// RedisWSConfig holds configuration for Redis WebSocket
type RedisWSConfig struct {
	ServerID          string        // Unique ID for this server instance
	HeartbeatInterval time.Duration // How often to send heartbeat (default: 30s)
	SessionTTL        time.Duration // Session expiry (default: 1h, refreshed on activity)
	ServerTTL         time.Duration // Server registration TTL (default: 60s)
	CleanupInterval   time.Duration // How often to cleanup stale sessions (default: 5m)
}

// DefaultRedisWSConfig returns default configuration
func DefaultRedisWSConfig() *RedisWSConfig {
	// Generate unique server ID if not set
	hostname, _ := os.Hostname()
	serverID := fmt.Sprintf("%s-%s", hostname, uuid.New().String()[:8])

	return &RedisWSConfig{
		ServerID:          serverID,
		HeartbeatInterval: 30 * time.Second,
		SessionTTL:        1 * time.Hour,
		ServerTTL:         60 * time.Second,
		CleanupInterval:   5 * time.Minute,
	}
}

// RedisWSSessionStore manages WebSocket sessions in Redis
type RedisWSSessionStore struct {
	client *redis.Client
	config *RedisWSConfig
	pubsub *redis.PubSub

	// Local cache for fast lookups (synced with Redis)
	localClients map[string]*WSClientSession
	mu           sync.RWMutex

	// Channels
	stopChan    chan struct{}
	messageChan chan *WSBroadcastMessage
	wg          sync.WaitGroup

	// Callbacks for local message delivery
	onMessage func(clientID string, message []byte)
}

// WSClientSession represents a WebSocket client session in Redis
type WSClientSession struct {
	ClientID    string            `json:"client_id"`
	UserID      uuid.UUID         `json:"user_id"`
	BrandIDs    []uuid.UUID       `json:"brand_ids"`
	ServerID    string            `json:"server_id"`
	ConnectedAt time.Time         `json:"connected_at"`
	LastSeenAt  time.Time         `json:"last_seen_at"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// WSBroadcastMessage represents a message to broadcast
type WSBroadcastMessage struct {
	Type         string          `json:"type"`          // "brand", "user", "client", "all"
	TargetID     string          `json:"target_id"`     // brandID, userID, clientID, or empty for all
	Message      json.RawMessage `json:"message"`       // The actual WebSocket message
	OriginServer string          `json:"origin_server"` // Server that sent the message
	Timestamp    time.Time       `json:"timestamp"`
}

// Redis key patterns
const (
	// Server registration
	wsKeyServerPrefix = "ws:server:" // ws:server:{serverID} → heartbeat timestamp
	wsKeyServersSet   = "ws:servers" // Set of all active server IDs

	// Client sessions
	wsKeyClientPrefix  = "ws:client:"           // ws:client:{clientID} → WSClientSession JSON
	wsKeyUserClients   = "ws:user:%s:clients"   // ws:user:{userID}:clients → Set of clientIDs
	wsKeyBrandClients  = "ws:brand:%s:clients"  // ws:brand:{brandID}:clients → Set of clientIDs
	wsKeyServerClients = "ws:server:%s:clients" // ws:server:{serverID}:clients → Set of clientIDs

	// Pub/Sub channels
	wsPubSubBrand        = "ws:pubsub:brand:%s" // ws:pubsub:brand:{brandID}
	wsPubSubUser         = "ws:pubsub:user:%s"  // ws:pubsub:user:{userID}
	wsPubSubAll          = "ws:pubsub:all"      // Global broadcast channel
	wsPubSubServerPrefix = "ws:pubsub:server:"  // ws:pubsub:server:{serverID} for direct server messages

	// Message queue (Redis Streams for guaranteed delivery)
	wsStreamOutgoing = "ws:stream:outgoing" // High-priority outgoing messages
	wsStreamDLQ      = "ws:stream:dlq"      // Dead letter queue

	// Sync notification queue (for offline users)
	wsSyncQueuePrefix = "ws:sync:user:" // ws:sync:user:{userID} → List of sync notifications
	wsSyncQueueTTL    = 24 * time.Hour  // Expire sync hints after 24 hours
	wsSyncQueueMaxLen = 100             // Maximum sync notifications per user
)

// SyncNotification is a lightweight hint for offline users
// NOTE: We store hints (not full messages) to avoid duplicates when client syncs via REST API
type SyncNotification struct {
	Type           string    `json:"type"`            // "new_message", "new_comment", "new_order"
	BrandID        string    `json:"brand_id"`        // Which brand has new data
	ConversationID string    `json:"conversation_id"` // Which conversation has new data (optional)
	MessageID      string    `json:"message_id"`      // Reference ID for deduplication (optional)
	Timestamp      time.Time `json:"timestamp"`       // When this notification was created
}

// NewRedisWSSessionStore creates a new Redis-backed session store
func NewRedisWSSessionStore(client *redis.Client, config *RedisWSConfig) *RedisWSSessionStore {
	if config == nil {
		config = DefaultRedisWSConfig()
	}

	store := &RedisWSSessionStore{
		client:       client,
		config:       config,
		localClients: make(map[string]*WSClientSession),
		stopChan:     make(chan struct{}),
		messageChan:  make(chan *WSBroadcastMessage, 10000), // Large buffer for high traffic
	}

	return store
}

// Start initializes the session store and starts background workers
func (s *RedisWSSessionStore) Start(onMessage func(clientID string, message []byte)) error {
	s.onMessage = onMessage

	ctx := context.Background()

	// Register this server
	if err := s.registerServer(ctx); err != nil {
		return fmt.Errorf("failed to register server: %w", err)
	}

	// Subscribe to relevant Pub/Sub channels
	if err := s.startPubSub(ctx); err != nil {
		return fmt.Errorf("failed to start pubsub: %w", err)
	}

	// Start background workers
	s.wg.Add(3)
	go s.heartbeatWorker()
	go s.cleanupWorker()
	go s.messageQueueWorker()

	log.Printf("✅ [REDIS-WS] Session store started (server: %s)", s.config.ServerID)
	return nil
}

// Stop gracefully shuts down the session store
func (s *RedisWSSessionStore) Stop() {
	log.Printf("🛑 [REDIS-WS] Stopping session store (server: %s)", s.config.ServerID)

	close(s.stopChan)
	s.wg.Wait()

	// Unsubscribe from Pub/Sub
	if s.pubsub != nil {
		s.pubsub.Close()
	}

	// Deregister server and cleanup its sessions
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.deregisterServer(ctx)

	log.Printf("✅ [REDIS-WS] Session store stopped")
}

// =============================
// Server Registration
// =============================

func (s *RedisWSSessionStore) registerServer(ctx context.Context) error {
	serverKey := wsKeyServerPrefix + s.config.ServerID

	// Register server with TTL
	pipe := s.client.Pipeline()
	pipe.Set(ctx, serverKey, time.Now().UTC().Format(time.RFC3339), s.config.ServerTTL)
	pipe.SAdd(ctx, wsKeyServersSet, s.config.ServerID)
	_, err := pipe.Exec(ctx)

	if err != nil {
		return err
	}

	log.Printf("✅ [REDIS-WS] Server registered: %s", s.config.ServerID)
	return nil
}

func (s *RedisWSSessionStore) deregisterServer(ctx context.Context) {
	serverKey := wsKeyServerPrefix + s.config.ServerID
	serverClientsKey := fmt.Sprintf(wsKeyServerClients, s.config.ServerID)

	// Get all clients for this server
	clientIDs, _ := s.client.SMembers(ctx, serverClientsKey).Result()

	// Remove each client
	for _, clientID := range clientIDs {
		s.RemoveSession(ctx, clientID)
	}

	// Remove server registration
	pipe := s.client.Pipeline()
	pipe.Del(ctx, serverKey)
	pipe.Del(ctx, serverClientsKey)
	pipe.SRem(ctx, wsKeyServersSet, s.config.ServerID)
	pipe.Exec(ctx)

	log.Printf("✅ [REDIS-WS] Server deregistered: %s (cleaned %d sessions)", s.config.ServerID, len(clientIDs))
}

// heartbeatWorker sends regular heartbeats to keep server registration alive
func (s *RedisWSSessionStore) heartbeatWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.config.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			serverKey := wsKeyServerPrefix + s.config.ServerID
			s.client.Set(ctx, serverKey, time.Now().UTC().Format(time.RFC3339), s.config.ServerTTL)
			cancel()
		}
	}
}

// cleanupWorker removes stale sessions from dead servers
func (s *RedisWSSessionStore) cleanupWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.config.CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			s.cleanupStaleSessions(ctx)
			cancel()
		}
	}
}

func (s *RedisWSSessionStore) cleanupStaleSessions(ctx context.Context) {
	// Get all registered servers
	servers, err := s.client.SMembers(ctx, wsKeyServersSet).Result()
	if err != nil {
		log.Printf("⚠️ [REDIS-WS] Failed to get servers list: %v", err)
		return
	}

	staleServers := []string{}

	for _, serverID := range servers {
		serverKey := wsKeyServerPrefix + serverID
		exists, err := s.client.Exists(ctx, serverKey).Result()
		if err != nil {
			continue
		}

		// If server key doesn't exist, the server is dead
		if exists == 0 {
			staleServers = append(staleServers, serverID)
		}
	}

	// Cleanup stale servers
	for _, serverID := range staleServers {
		s.cleanupServerSessions(ctx, serverID)
	}

	if len(staleServers) > 0 {
		log.Printf("🧹 [REDIS-WS] Cleaned up %d stale servers", len(staleServers))
	}
}

func (s *RedisWSSessionStore) cleanupServerSessions(ctx context.Context, serverID string) {
	serverClientsKey := fmt.Sprintf(wsKeyServerClients, serverID)

	// Get all clients for the stale server
	clientIDs, _ := s.client.SMembers(ctx, serverClientsKey).Result()

	// Remove each client session
	for _, clientID := range clientIDs {
		s.removeSessionInternal(ctx, clientID)
	}

	// Remove server from registry
	pipe := s.client.Pipeline()
	pipe.Del(ctx, serverClientsKey)
	pipe.SRem(ctx, wsKeyServersSet, serverID)
	pipe.Exec(ctx)

	log.Printf("🧹 [REDIS-WS] Cleaned up stale server %s (%d sessions)", serverID, len(clientIDs))
}

// =============================
// Session Management
// =============================

// AddSession adds a new client session to Redis
func (s *RedisWSSessionStore) AddSession(ctx context.Context, session *WSClientSession) error {
	session.ServerID = s.config.ServerID
	session.ConnectedAt = time.Now().UTC()
	session.LastSeenAt = session.ConnectedAt

	// Serialize session
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("failed to marshal session: %w", err)
	}

	clientKey := wsKeyClientPrefix + session.ClientID
	serverClientsKey := fmt.Sprintf(wsKeyServerClients, s.config.ServerID)

	pipe := s.client.Pipeline()

	// Store client session
	pipe.Set(ctx, clientKey, sessionJSON, s.config.SessionTTL)

	// Add to server's client set
	pipe.SAdd(ctx, serverClientsKey, session.ClientID)

	// Add to user's client set
	userClientsKey := fmt.Sprintf(wsKeyUserClients, session.UserID.String())
	pipe.SAdd(ctx, userClientsKey, session.ClientID)

	// Add to each brand's client set
	for _, brandID := range session.BrandIDs {
		brandClientsKey := fmt.Sprintf(wsKeyBrandClients, brandID.String())
		pipe.SAdd(ctx, brandClientsKey, session.ClientID)
	}

	_, err = pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to add session: %w", err)
	}

	// Add to local cache
	s.mu.Lock()
	s.localClients[session.ClientID] = session
	s.mu.Unlock()

	log.Printf("✅ [REDIS-WS] Session added: %s (user: %s, brands: %d)",
		session.ClientID, session.UserID, len(session.BrandIDs))
	return nil
}

// RemoveSession removes a client session from Redis
func (s *RedisWSSessionStore) RemoveSession(ctx context.Context, clientID string) error {
	// Remove from local cache first
	s.mu.Lock()
	delete(s.localClients, clientID)
	s.mu.Unlock()

	return s.removeSessionInternal(ctx, clientID)
}

func (s *RedisWSSessionStore) removeSessionInternal(ctx context.Context, clientID string) error {
	clientKey := wsKeyClientPrefix + clientID

	// Get session to know which sets to clean up
	sessionJSON, err := s.client.Get(ctx, clientKey).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil // Already removed
		}
		return err
	}

	var session WSClientSession
	if err := json.Unmarshal(sessionJSON, &session); err != nil {
		// Session data corrupted, just delete the key
		s.client.Del(ctx, clientKey)
		return nil
	}

	pipe := s.client.Pipeline()

	// Remove client session
	pipe.Del(ctx, clientKey)

	// Remove from server's client set
	serverClientsKey := fmt.Sprintf(wsKeyServerClients, session.ServerID)
	pipe.SRem(ctx, serverClientsKey, clientID)

	// Remove from user's client set
	userClientsKey := fmt.Sprintf(wsKeyUserClients, session.UserID.String())
	pipe.SRem(ctx, userClientsKey, clientID)

	// Remove from brand client sets
	for _, brandID := range session.BrandIDs {
		brandClientsKey := fmt.Sprintf(wsKeyBrandClients, brandID.String())
		pipe.SRem(ctx, brandClientsKey, clientID)
	}

	_, err = pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to remove session: %w", err)
	}

	log.Printf("🔴 [REDIS-WS] Session removed: %s", clientID)
	return nil
}

// GetSession retrieves a client session
func (s *RedisWSSessionStore) GetSession(ctx context.Context, clientID string) (*WSClientSession, error) {
	// Check local cache first
	s.mu.RLock()
	if session, exists := s.localClients[clientID]; exists {
		s.mu.RUnlock()
		return session, nil
	}
	s.mu.RUnlock()

	// Fetch from Redis
	clientKey := wsKeyClientPrefix + clientID
	sessionJSON, err := s.client.Get(ctx, clientKey).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, err
	}

	var session WSClientSession
	if err := json.Unmarshal(sessionJSON, &session); err != nil {
		return nil, err
	}

	return &session, nil
}

// RefreshSession updates the last seen time and extends TTL
func (s *RedisWSSessionStore) RefreshSession(ctx context.Context, clientID string) error {
	clientKey := wsKeyClientPrefix + clientID

	// Get current session
	session, err := s.GetSession(ctx, clientID)
	if err != nil || session == nil {
		return err
	}

	// Update last seen
	session.LastSeenAt = time.Now().UTC()

	// Re-serialize and update
	sessionJSON, _ := json.Marshal(session)
	return s.client.Set(ctx, clientKey, sessionJSON, s.config.SessionTTL).Err()
}

// UpdateBrandSubscriptions updates which brands a client is subscribed to
func (s *RedisWSSessionStore) UpdateBrandSubscriptions(ctx context.Context, clientID string, newBrandIDs []uuid.UUID) error {
	session, err := s.GetSession(ctx, clientID)
	if err != nil || session == nil {
		return fmt.Errorf("session not found")
	}

	oldBrandIDs := session.BrandIDs
	session.BrandIDs = newBrandIDs

	pipe := s.client.Pipeline()

	// Remove from old brand sets
	for _, brandID := range oldBrandIDs {
		found := false
		for _, newID := range newBrandIDs {
			if brandID == newID {
				found = true
				break
			}
		}
		if !found {
			brandClientsKey := fmt.Sprintf(wsKeyBrandClients, brandID.String())
			pipe.SRem(ctx, brandClientsKey, clientID)
		}
	}

	// Add to new brand sets
	for _, brandID := range newBrandIDs {
		found := false
		for _, oldID := range oldBrandIDs {
			if brandID == oldID {
				found = true
				break
			}
		}
		if !found {
			brandClientsKey := fmt.Sprintf(wsKeyBrandClients, brandID.String())
			pipe.SAdd(ctx, brandClientsKey, clientID)
		}
	}

	// Update session
	sessionJSON, _ := json.Marshal(session)
	clientKey := wsKeyClientPrefix + clientID
	pipe.Set(ctx, clientKey, sessionJSON, s.config.SessionTTL)

	_, err = pipe.Exec(ctx)
	if err != nil {
		return err
	}

	// Update local cache
	s.mu.Lock()
	s.localClients[clientID] = session
	s.mu.Unlock()

	return nil
}

// =============================
// Pub/Sub Broadcasting
// =============================

func (s *RedisWSSessionStore) startPubSub(ctx context.Context) error {
	// Subscribe to:
	// 1. Global broadcast channel
	// 2. This server's direct channel
	serverChannel := wsPubSubServerPrefix + s.config.ServerID

	s.pubsub = s.client.Subscribe(ctx, wsPubSubAll, serverChannel)

	// Wait for subscription confirmation
	_, err := s.pubsub.Receive(ctx)
	if err != nil {
		return err
	}

	// Start listening goroutine
	s.wg.Add(1)
	go s.pubsubListener()

	log.Printf("✅ [REDIS-WS] Subscribed to Pub/Sub channels")
	return nil
}

func (s *RedisWSSessionStore) pubsubListener() {
	defer s.wg.Done()

	ch := s.pubsub.Channel()

	for {
		select {
		case <-s.stopChan:
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			s.handlePubSubMessage(msg)
		}
	}
}

func (s *RedisWSSessionStore) handlePubSubMessage(msg *redis.Message) {
	var broadcast WSBroadcastMessage
	if err := json.Unmarshal([]byte(msg.Payload), &broadcast); err != nil {
		log.Printf("⚠️ [REDIS-WS] Failed to unmarshal pubsub message: %v", err)
		return
	}

	// Skip messages from our own server (already delivered locally)
	if broadcast.OriginServer == s.config.ServerID {
		return
	}

	// Deliver to local clients
	s.deliverToLocalClients(&broadcast)
}

func (s *RedisWSSessionStore) deliverToLocalClients(broadcast *WSBroadcastMessage) {
	if s.onMessage == nil {
		return
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	switch broadcast.Type {
	case "brand":
		// Find all local clients subscribed to this brand
		brandID, err := uuid.Parse(broadcast.TargetID)
		if err != nil {
			return
		}
		for clientID, session := range s.localClients {
			for _, bid := range session.BrandIDs {
				if bid == brandID {
					s.onMessage(clientID, broadcast.Message)
					break
				}
			}
		}

	case "user":
		// Find all local clients for this user
		userID, err := uuid.Parse(broadcast.TargetID)
		if err != nil {
			return
		}
		for clientID, session := range s.localClients {
			if session.UserID == userID {
				s.onMessage(clientID, broadcast.Message)
			}
		}

	case "client":
		// Direct message to specific client
		if _, exists := s.localClients[broadcast.TargetID]; exists {
			s.onMessage(broadcast.TargetID, broadcast.Message)
		}

	case "all":
		// Broadcast to all local clients
		for clientID := range s.localClients {
			s.onMessage(clientID, broadcast.Message)
		}
	}
}

// BroadcastToBrand sends a message to all clients subscribed to a brand
func (s *RedisWSSessionStore) BroadcastToBrand(ctx context.Context, brandID uuid.UUID, message []byte) error {
	// First, deliver to local clients immediately
	s.mu.RLock()
	for clientID, session := range s.localClients {
		for _, bid := range session.BrandIDs {
			if bid == brandID {
				if s.onMessage != nil {
					s.onMessage(clientID, message)
				}
				break
			}
		}
	}
	s.mu.RUnlock()

	// Then publish to Redis for other servers
	broadcast := WSBroadcastMessage{
		Type:         "brand",
		TargetID:     brandID.String(),
		Message:      message,
		OriginServer: s.config.ServerID,
		Timestamp:    time.Now().UTC(),
	}

	broadcastJSON, err := json.Marshal(broadcast)
	if err != nil {
		return err
	}

	// Publish to global channel (all servers listen to this)
	return s.client.Publish(ctx, wsPubSubAll, broadcastJSON).Err()
}

// BroadcastToUser sends a message to all clients of a specific user
func (s *RedisWSSessionStore) BroadcastToUser(ctx context.Context, userID uuid.UUID, message []byte) error {
	// First, deliver to local clients immediately
	s.mu.RLock()
	for clientID, session := range s.localClients {
		if session.UserID == userID {
			if s.onMessage != nil {
				s.onMessage(clientID, message)
			}
		}
	}
	s.mu.RUnlock()

	// Then publish to Redis for other servers
	broadcast := WSBroadcastMessage{
		Type:         "user",
		TargetID:     userID.String(),
		Message:      message,
		OriginServer: s.config.ServerID,
		Timestamp:    time.Now().UTC(),
	}

	broadcastJSON, err := json.Marshal(broadcast)
	if err != nil {
		return err
	}

	return s.client.Publish(ctx, wsPubSubAll, broadcastJSON).Err()
}

// BroadcastToAll sends a message to all connected clients
func (s *RedisWSSessionStore) BroadcastToAll(ctx context.Context, message []byte) error {
	// First, deliver to local clients immediately
	s.mu.RLock()
	for clientID := range s.localClients {
		if s.onMessage != nil {
			s.onMessage(clientID, message)
		}
	}
	s.mu.RUnlock()

	// Then publish to Redis for other servers
	broadcast := WSBroadcastMessage{
		Type:         "all",
		Message:      message,
		OriginServer: s.config.ServerID,
		Timestamp:    time.Now().UTC(),
	}

	broadcastJSON, err := json.Marshal(broadcast)
	if err != nil {
		return err
	}

	return s.client.Publish(ctx, wsPubSubAll, broadcastJSON).Err()
}

// =============================
// Message Queue (Redis Streams)
// =============================

// QueueMessage adds a message to the outgoing queue for guaranteed delivery
func (s *RedisWSSessionStore) QueueMessage(ctx context.Context, broadcast *WSBroadcastMessage) error {
	broadcastJSON, err := json.Marshal(broadcast)
	if err != nil {
		return err
	}

	return s.client.XAdd(ctx, &redis.XAddArgs{
		Stream: wsStreamOutgoing,
		MaxLen: 100000, // Keep last 100k messages
		Values: map[string]interface{}{
			"data": broadcastJSON,
		},
	}).Err()
}

func (s *RedisWSSessionStore) messageQueueWorker() {
	defer s.wg.Done()

	// This worker processes the message queue for guaranteed delivery
	// It's especially useful for high-traffic scenarios where Pub/Sub
	// might not be reliable enough

	lastID := "$" // Start from new messages only

	for {
		select {
		case <-s.stopChan:
			return
		default:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

			// Read from stream with blocking
			streams, err := s.client.XRead(ctx, &redis.XReadArgs{
				Streams: []string{wsStreamOutgoing, lastID},
				Count:   100,
				Block:   2 * time.Second,
			}).Result()
			cancel()

			if err != nil {
				if err == redis.Nil {
					continue // No new messages
				}
				time.Sleep(1 * time.Second)
				continue
			}

			for _, stream := range streams {
				for _, msg := range stream.Messages {
					s.processQueuedMessage(msg)
					lastID = msg.ID
				}
			}
		}
	}
}

func (s *RedisWSSessionStore) processQueuedMessage(msg redis.XMessage) {
	data, ok := msg.Values["data"].(string)
	if !ok {
		return
	}

	var broadcast WSBroadcastMessage
	if err := json.Unmarshal([]byte(data), &broadcast); err != nil {
		log.Printf("⚠️ [REDIS-WS] Failed to unmarshal queued message: %v", err)
		return
	}

	// Deliver to local clients
	s.deliverToLocalClients(&broadcast)
}

// =============================
// Sync Notification Queue
// =============================
// Queues lightweight sync hints for offline users.
// When a message is broadcast and no client receives it, we queue a sync hint
// so the client knows which conversations to fetch from REST API on reconnect.
// This avoids the duplicate message problem by not queuing full messages.

// QueueSyncNotification stores a sync hint for an offline user
// NOTE: We only store references (conversation_id), NOT full messages
// This prevents duplicates when client fetches from REST API
func (s *RedisWSSessionStore) QueueSyncNotification(ctx context.Context, userID uuid.UUID, notification *SyncNotification) error {
	if notification.Timestamp.IsZero() {
		notification.Timestamp = time.Now().UTC()
	}

	data, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("failed to marshal sync notification: %w", err)
	}

	key := wsSyncQueuePrefix + userID.String()

	pipe := s.client.Pipeline()
	// Add to the right (FIFO order)
	pipe.RPush(ctx, key, data)
	// Trim to max size (keep most recent)
	pipe.LTrim(ctx, key, -wsSyncQueueMaxLen, -1)
	// Set/refresh TTL
	pipe.Expire(ctx, key, wsSyncQueueTTL)

	_, err = pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to queue sync notification: %w", err)
	}

	log.Printf("📦 [REDIS-WS] Queued sync notification for user %s: type=%s, conv=%s",
		userID, notification.Type, notification.ConversationID)
	return nil
}

// GetPendingSyncNotifications retrieves and clears all pending sync hints for a user
// Returns a deduplicated list of conversations that need syncing
func (s *RedisWSSessionStore) GetPendingSyncNotifications(ctx context.Context, userID uuid.UUID) ([]SyncNotification, error) {
	key := wsSyncQueuePrefix + userID.String()

	// Get all pending notifications
	data, err := s.client.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get sync notifications: %w", err)
	}

	if len(data) == 0 {
		return nil, nil
	}

	// Parse notifications
	notifications := make([]SyncNotification, 0, len(data))
	for _, d := range data {
		var n SyncNotification
		if err := json.Unmarshal([]byte(d), &n); err == nil {
			notifications = append(notifications, n)
		}
	}

	// Clear the queue after reading
	if err := s.client.Del(ctx, key).Err(); err != nil {
		log.Printf("⚠️ [REDIS-WS] Failed to clear sync queue for user %s: %v", userID, err)
	}

	log.Printf("📤 [REDIS-WS] Retrieved %d sync notifications for user %s", len(notifications), userID)
	return notifications, nil
}

// GetConversationsToSync returns a deduplicated list of conversation IDs that need syncing
// This is a convenience method that extracts unique conversation IDs from sync notifications
func (s *RedisWSSessionStore) GetConversationsToSync(ctx context.Context, userID uuid.UUID) ([]string, error) {
	notifications, err := s.GetPendingSyncNotifications(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Deduplicate conversation IDs
	convMap := make(map[string]bool)
	for _, n := range notifications {
		if n.ConversationID != "" {
			convMap[n.ConversationID] = true
		}
	}

	// Convert to slice
	conversations := make([]string, 0, len(convMap))
	for convID := range convMap {
		conversations = append(conversations, convID)
	}

	return conversations, nil
}

// HasPendingSyncNotifications checks if a user has any pending sync notifications
// without retrieving or clearing them
func (s *RedisWSSessionStore) HasPendingSyncNotifications(ctx context.Context, userID uuid.UUID) (bool, int64, error) {
	key := wsSyncQueuePrefix + userID.String()
	count, err := s.client.LLen(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return false, 0, nil
		}
		return false, 0, err
	}
	return count > 0, count, nil
}

// =============================
// Statistics
// =============================

// GetStats returns current statistics
func (s *RedisWSSessionStore) GetStats(ctx context.Context) map[string]interface{} {
	s.mu.RLock()
	localClientCount := len(s.localClients)
	s.mu.RUnlock()

	// Get total counts from Redis
	servers, _ := s.client.SMembers(ctx, wsKeyServersSet).Result()

	stats := map[string]interface{}{
		"server_id":      s.config.ServerID,
		"local_clients":  localClientCount,
		"active_servers": len(servers),
		"servers":        servers,
	}

	// Try to get total client count across all servers
	var totalClients int64
	for _, serverID := range servers {
		serverClientsKey := fmt.Sprintf(wsKeyServerClients, serverID)
		count, _ := s.client.SCard(ctx, serverClientsKey).Result()
		totalClients += count
	}
	stats["total_clients"] = totalClients

	return stats
}

// GetLocalClientIDs returns IDs of clients connected to this server
func (s *RedisWSSessionStore) GetLocalClientIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := make([]string, 0, len(s.localClients))
	for id := range s.localClients {
		ids = append(ids, id)
	}
	return ids
}

// IsLocalClient checks if a client is connected to this server
func (s *RedisWSSessionStore) IsLocalClient(clientID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.localClients[clientID]
	return exists
}

// GetBrandSubscriberCount returns the number of clients subscribed to a brand
func (s *RedisWSSessionStore) GetBrandSubscriberCount(ctx context.Context, brandID uuid.UUID) (int64, error) {
	brandClientsKey := fmt.Sprintf(wsKeyBrandClients, brandID.String())
	return s.client.SCard(ctx, brandClientsKey).Result()
}

// GetUserConnectionCount returns the number of connections for a user
func (s *RedisWSSessionStore) GetUserConnectionCount(ctx context.Context, userID uuid.UUID) (int64, error) {
	userClientsKey := fmt.Sprintf(wsKeyUserClients, userID.String())
	return s.client.SCard(ctx, userClientsKey).Result()
}
