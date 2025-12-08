package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/go-redis/redis/v8"
)

// WebhookQueueService handles high-volume webhook processing via Redis
// This allows handling millions of webhooks without blocking or timeouts
type WebhookQueueService struct {
	redisClient *redis.Client
	queueName   string
}

// WebhookQueueItem represents a queued webhook event
type WebhookQueueItem struct {
	ID         string          `json:"id"`
	Platform   string          `json:"platform"`   // facebook, tiktok, instagram
	EventType  string          `json:"event_type"` // message, comment, postback
	Payload    json.RawMessage `json:"payload"`
	Timestamp  time.Time       `json:"timestamp"`
	Retries    int             `json:"retries"`
	MaxRetries int             `json:"max_retries"`
}

// FacebookWebhookPayload for Facebook-specific events
type FacebookWebhookPayload struct {
	PageID          string `json:"page_id"`
	SenderID        string `json:"sender_id"`
	RecipientID     string `json:"recipient_id"`
	MessageID       string `json:"message_id,omitempty"`
	MessageText     string `json:"message_text,omitempty"`
	CommentID       string `json:"comment_id,omitempty"`
	PostID          string `json:"post_id,omitempty"`
	PostbackTitle   string `json:"postback_title,omitempty"`
	PostbackPayload string `json:"postback_payload,omitempty"`
	CustomerName    string `json:"customer_name,omitempty"`
	CustomerAvatar  string `json:"customer_avatar,omitempty"` // Profile photo URL
	Timestamp       int64  `json:"timestamp"`
}

const (
	// Queue names
	WebhookQueueName       = "webhook:queue"
	WebhookDeadLetterQueue = "webhook:dead_letter"
	WebhookProcessingQueue = "webhook:processing"

	// Default settings
	DefaultMaxRetries   = 3
	DefaultQueueTimeout = 30 * time.Second
)

// NewWebhookQueueService creates a new webhook queue service
func NewWebhookQueueService() *WebhookQueueService {
	return &WebhookQueueService{
		redisClient: RedisClient, // Use the global Redis client
		queueName:   WebhookQueueName,
	}
}

// Enqueue adds a webhook event to the queue for async processing
// This should return immediately (< 10ms) to meet Facebook's timeout requirements
func (s *WebhookQueueService) Enqueue(ctx context.Context, item *WebhookQueueItem) error {
	if item.ID == "" {
		item.ID = fmt.Sprintf("%s:%d", item.Platform, time.Now().UnixNano())
	}
	if item.Timestamp.IsZero() {
		item.Timestamp = time.Now()
	}
	if item.MaxRetries == 0 {
		item.MaxRetries = DefaultMaxRetries
	}

	data, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("failed to marshal queue item: %w", err)
	}

	// Use LPUSH for FIFO queue (workers use BRPOP)
	if err := s.redisClient.LPush(ctx, s.queueName, data).Err(); err != nil {
		return fmt.Errorf("failed to enqueue webhook: %w", err)
	}

	log.Printf("📥 [QUEUE] Enqueued webhook %s (platform: %s, type: %s)", item.ID, item.Platform, item.EventType)
	return nil
}

// EnqueueFacebookMessage is a helper to enqueue Facebook messages
func (s *WebhookQueueService) EnqueueFacebookMessage(ctx context.Context, pageID, senderID, messageID, messageText string, timestamp int64) error {
	payload := FacebookWebhookPayload{
		PageID:      pageID,
		SenderID:    senderID,
		MessageID:   messageID,
		MessageText: messageText,
		Timestamp:   timestamp,
	}
	payloadJSON, _ := json.Marshal(payload)

	item := &WebhookQueueItem{
		Platform:  "facebook",
		EventType: "message",
		Payload:   payloadJSON,
	}

	return s.Enqueue(ctx, item)
}

// EnqueueFacebookComment is a helper to enqueue Facebook comments
func (s *WebhookQueueService) EnqueueFacebookComment(ctx context.Context, pageID, senderID, senderName, commentID, postID, message string, timestamp int64) error {
	payload := FacebookWebhookPayload{
		PageID:       pageID,
		SenderID:     senderID,
		CustomerName: senderName,
		CommentID:    commentID,
		PostID:       postID,
		MessageText:  message,
		Timestamp:    timestamp,
	}
	payloadJSON, _ := json.Marshal(payload)

	item := &WebhookQueueItem{
		Platform:  "facebook",
		EventType: "comment",
		Payload:   payloadJSON,
	}

	return s.Enqueue(ctx, item)
}

// EnqueueFacebookPostback is a helper to enqueue Facebook postbacks
func (s *WebhookQueueService) EnqueueFacebookPostback(ctx context.Context, pageID, senderID, title, payload string, timestamp int64) error {
	fbPayload := FacebookWebhookPayload{
		PageID:          pageID,
		SenderID:        senderID,
		PostbackTitle:   title,
		PostbackPayload: payload,
		Timestamp:       timestamp,
	}
	payloadJSON, _ := json.Marshal(fbPayload)

	item := &WebhookQueueItem{
		Platform:  "facebook",
		EventType: "postback",
		Payload:   payloadJSON,
	}

	return s.Enqueue(ctx, item)
}

// Dequeue retrieves the next item from the queue (blocking)
// Used by workers to process webhooks
func (s *WebhookQueueService) Dequeue(ctx context.Context, timeout time.Duration) (*WebhookQueueItem, error) {
	// Use BRPOP for blocking pop (FIFO order)
	result, err := s.redisClient.BRPop(ctx, timeout, s.queueName).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil // No items in queue
		}
		return nil, fmt.Errorf("failed to dequeue webhook: %w", err)
	}

	if len(result) < 2 {
		return nil, nil
	}

	var item WebhookQueueItem
	if err := json.Unmarshal([]byte(result[1]), &item); err != nil {
		return nil, fmt.Errorf("failed to unmarshal queue item: %w", err)
	}

	return &item, nil
}

// Requeue puts a failed item back in the queue for retry
func (s *WebhookQueueService) Requeue(ctx context.Context, item *WebhookQueueItem) error {
	item.Retries++

	if item.Retries >= item.MaxRetries {
		// Move to dead letter queue
		return s.MoveToDeadLetter(ctx, item)
	}

	data, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("failed to marshal queue item: %w", err)
	}

	// Add back to queue with delay (exponential backoff)
	delay := time.Duration(item.Retries*item.Retries) * time.Second

	// Use a sorted set for delayed items
	score := float64(time.Now().Add(delay).UnixNano())
	if err := s.redisClient.ZAdd(ctx, s.queueName+":delayed", &redis.Z{
		Score:  score,
		Member: data,
	}).Err(); err != nil {
		return fmt.Errorf("failed to requeue webhook: %w", err)
	}

	log.Printf("🔄 [QUEUE] Requeued webhook %s (retry %d/%d, delay: %v)", item.ID, item.Retries, item.MaxRetries, delay)
	return nil
}

// MoveToDeadLetter moves a failed item to the dead letter queue
func (s *WebhookQueueService) MoveToDeadLetter(ctx context.Context, item *WebhookQueueItem) error {
	data, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("failed to marshal queue item: %w", err)
	}

	if err := s.redisClient.LPush(ctx, WebhookDeadLetterQueue, data).Err(); err != nil {
		return fmt.Errorf("failed to move to dead letter queue: %w", err)
	}

	log.Printf("💀 [QUEUE] Moved webhook %s to dead letter queue after %d retries", item.ID, item.Retries)
	return nil
}

// ProcessDelayedItems moves delayed items back to main queue when ready
func (s *WebhookQueueService) ProcessDelayedItems(ctx context.Context) error {
	now := float64(time.Now().UnixNano())

	// Get items that are ready to be processed
	items, err := s.redisClient.ZRangeByScore(ctx, s.queueName+":delayed", &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%f", now),
	}).Result()
	if err != nil {
		return fmt.Errorf("failed to get delayed items: %w", err)
	}

	for _, item := range items {
		// Move to main queue
		if err := s.redisClient.LPush(ctx, s.queueName, item).Err(); err != nil {
			log.Printf("⚠️ [QUEUE] Failed to move delayed item to queue: %v", err)
			continue
		}
		// Remove from delayed set
		s.redisClient.ZRem(ctx, s.queueName+":delayed", item)
	}

	if len(items) > 0 {
		log.Printf("📦 [QUEUE] Moved %d delayed items to main queue", len(items))
	}

	return nil
}

// GetQueueLength returns the current queue length
func (s *WebhookQueueService) GetQueueLength(ctx context.Context) (int64, error) {
	return s.redisClient.LLen(ctx, s.queueName).Result()
}

// GetDeadLetterQueueLength returns the dead letter queue length
func (s *WebhookQueueService) GetDeadLetterQueueLength(ctx context.Context) (int64, error) {
	return s.redisClient.LLen(ctx, WebhookDeadLetterQueue).Result()
}

// GetDelayedQueueLength returns the delayed queue length
func (s *WebhookQueueService) GetDelayedQueueLength(ctx context.Context) (int64, error) {
	return s.redisClient.ZCard(ctx, s.queueName+":delayed").Result()
}

// GetQueueStats returns comprehensive queue statistics
func (s *WebhookQueueService) GetQueueStats(ctx context.Context) (*QueueStats, error) {
	mainLen, err := s.GetQueueLength(ctx)
	if err != nil {
		return nil, err
	}

	deadLetterLen, err := s.GetDeadLetterQueueLength(ctx)
	if err != nil {
		return nil, err
	}

	delayedLen, err := s.GetDelayedQueueLength(ctx)
	if err != nil {
		return nil, err
	}

	return &QueueStats{
		QueueLength:      mainLen,
		DeadLetterLength: deadLetterLen,
		DelayedLength:    delayedLen,
		Timestamp:        time.Now(),
	}, nil
}

// QueueStats holds queue statistics
type QueueStats struct {
	QueueLength      int64     `json:"queue_length"`
	DeadLetterLength int64     `json:"dead_letter_length"`
	DelayedLength    int64     `json:"delayed_length"`
	Timestamp        time.Time `json:"timestamp"`
}

// ClearQueue clears all items from the queue (use with caution!)
func (s *WebhookQueueService) ClearQueue(ctx context.Context) error {
	return s.redisClient.Del(ctx, s.queueName).Err()
}

// ClearDeadLetterQueue clears the dead letter queue
func (s *WebhookQueueService) ClearDeadLetterQueue(ctx context.Context) error {
	return s.redisClient.Del(ctx, WebhookDeadLetterQueue).Err()
}
