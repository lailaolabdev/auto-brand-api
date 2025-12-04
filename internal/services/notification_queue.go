package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

// NotificationQueueService handles notification queue operations with Redis
type NotificationQueueService struct {
	queueKey      string
	deadLetterKey string
	delayedKey    string
}

// NewNotificationQueueService creates a new notification queue service
func NewNotificationQueueService() *NotificationQueueService {
	return &NotificationQueueService{
		queueKey:      "notifications:pending",
		deadLetterKey: "notifications:dead_letter",
		delayedKey:    "notifications:delayed",
	}
}

// QueuedNotification represents a notification in the queue
type QueuedNotification struct {
	NotificationID uuid.UUID  `json:"notification_id"`
	UserID         uuid.UUID  `json:"user_id"`
	RetryCount     int        `json:"retry_count"`
	MaxRetries     int        `json:"max_retries"`
	QueuedAt       time.Time  `json:"queued_at"`
	DelayUntil     *time.Time `json:"delay_until,omitempty"` // For quiet hours
}

// Enqueue adds a notification to the queue
func (s *NotificationQueueService) Enqueue(ctx context.Context, notificationID, userID uuid.UUID) error {
	msg := QueuedNotification{
		NotificationID: notificationID,
		UserID:         userID,
		RetryCount:     0,
		MaxRetries:     3,
		QueuedAt:       time.Now().UTC(),
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal queue message: %w", err)
	}

	return RedisClient.RPush(ctx, s.queueKey, data).Err()
}

// EnqueueDelayed adds a notification to be processed after a delay
func (s *NotificationQueueService) EnqueueDelayed(ctx context.Context, notificationID, userID uuid.UUID, delayUntil time.Time) error {
	msg := QueuedNotification{
		NotificationID: notificationID,
		UserID:         userID,
		RetryCount:     0,
		MaxRetries:     3,
		QueuedAt:       time.Now().UTC(),
		DelayUntil:     &delayUntil,
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal queue message: %w", err)
	}

	// Use sorted set with delay timestamp as score
	score := float64(delayUntil.Unix())
	return RedisClient.ZAdd(ctx, s.delayedKey, &redis.Z{
		Score:  score,
		Member: data,
	}).Err()
}

// Dequeue gets the next notification from the queue (blocking)
func (s *NotificationQueueService) Dequeue(ctx context.Context, timeout time.Duration) (*QueuedNotification, error) {
	result, err := RedisClient.BLPop(ctx, timeout, s.queueKey).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil // Queue is empty, timeout reached
		}
		return nil, fmt.Errorf("failed to dequeue: %w", err)
	}

	if len(result) < 2 {
		return nil, nil
	}

	var msg QueuedNotification
	if err := json.Unmarshal([]byte(result[1]), &msg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal queue message: %w", err)
	}

	return &msg, nil
}

// Requeue adds a failed notification back to the queue for retry
func (s *NotificationQueueService) Requeue(ctx context.Context, msg *QueuedNotification) error {
	msg.RetryCount++

	if msg.RetryCount >= msg.MaxRetries {
		// Move to dead letter queue
		return s.MoveToDeadLetter(ctx, msg, "max retries exceeded")
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal queue message: %w", err)
	}

	// Add back to queue with exponential backoff (via delayed queue)
	delay := time.Duration(msg.RetryCount*msg.RetryCount) * time.Second * 10
	delayUntil := time.Now().UTC().Add(delay)
	msg.DelayUntil = &delayUntil

	score := float64(delayUntil.Unix())
	return RedisClient.ZAdd(ctx, s.delayedKey, &redis.Z{
		Score:  score,
		Member: data,
	}).Err()
}

// MoveToDeadLetter moves a notification to the dead letter queue
func (s *NotificationQueueService) MoveToDeadLetter(ctx context.Context, msg *QueuedNotification, reason string) error {
	deadMsg := map[string]interface{}{
		"notification": msg,
		"reason":       reason,
		"moved_at":     time.Now().UTC(),
	}

	data, err := json.Marshal(deadMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal dead letter message: %w", err)
	}

	return RedisClient.RPush(ctx, s.deadLetterKey, data).Err()
}

// ProcessDelayed moves delayed notifications that are ready to the main queue
func (s *NotificationQueueService) ProcessDelayed(ctx context.Context) (int, error) {
	now := float64(time.Now().UTC().Unix())

	// Get all delayed notifications that are ready
	result, err := RedisClient.ZRangeByScore(ctx, s.delayedKey, &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%f", now),
	}).Result()

	if err != nil {
		return 0, fmt.Errorf("failed to get delayed notifications: %w", err)
	}

	if len(result) == 0 {
		return 0, nil
	}

	// Move each to main queue
	moved := 0
	for _, data := range result {
		// Add to main queue
		if err := RedisClient.RPush(ctx, s.queueKey, data).Err(); err != nil {
			log.Printf("⚠️ [NOTIFICATION_QUEUE] Failed to move delayed notification: %v", err)
			continue
		}

		// Remove from delayed queue
		RedisClient.ZRem(ctx, s.delayedKey, data)
		moved++
	}

	if moved > 0 {
		log.Printf("🔄 [NOTIFICATION_QUEUE] Moved %d delayed notifications to main queue", moved)
	}

	return moved, nil
}

// GetQueueStats returns queue statistics
func (s *NotificationQueueService) GetQueueStats(ctx context.Context) (map[string]int64, error) {
	stats := make(map[string]int64)

	pending, err := RedisClient.LLen(ctx, s.queueKey).Result()
	if err != nil {
		return nil, err
	}
	stats["pending"] = pending

	delayed, err := RedisClient.ZCard(ctx, s.delayedKey).Result()
	if err != nil {
		return nil, err
	}
	stats["delayed"] = delayed

	deadLetter, err := RedisClient.LLen(ctx, s.deadLetterKey).Result()
	if err != nil {
		return nil, err
	}
	stats["dead_letter"] = deadLetter

	return stats, nil
}

// ClearQueue clears the main queue (for testing)
func (s *NotificationQueueService) ClearQueue(ctx context.Context) error {
	return RedisClient.Del(ctx, s.queueKey).Err()
}
