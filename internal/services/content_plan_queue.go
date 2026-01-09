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

// ContentPlanQueueService handles content plan job queuing via Redis
// This enables instant processing and scalability across multiple workers
type ContentPlanQueueService struct {
	redisClient *redis.Client
}

// ContentPlanJob represents a queued content plan generation job
type ContentPlanJob struct {
	ID          string    `json:"id"`           // Job ID
	PlanID      string    `json:"plan_id"`      // Content plan ID
	BrandID     string    `json:"brand_id"`     // Brand ID
	UserID      string    `json:"user_id"`      // User ID for notifications
	PostsCount  int       `json:"posts_count"`  // Total posts to generate
	QueuedAt    time.Time `json:"queued_at"`    // When job was queued
	Retries     int       `json:"retries"`      // Current retry count
	MaxRetries  int       `json:"max_retries"`  // Maximum retries allowed
	Priority    int       `json:"priority"`     // Job priority (higher = first)
}

// ContentPlanProgress represents generation progress
type ContentPlanProgress struct {
	PlanID               string    `json:"plan_id"`
	Status               string    `json:"status"`                // queued, generating, completed, failed
	PostsGenerated       int       `json:"posts_generated"`
	PostsTotal           int       `json:"posts_total"`
	ProgressPercentage   int       `json:"progress_percentage"`
	CurrentTheme         string    `json:"current_theme,omitempty"`
	Message              string    `json:"message"`
	EstimatedSecondsLeft int       `json:"estimated_seconds_left"`
	UpdatedAt            time.Time `json:"updated_at"`
}

const (
	// Queue names for content plan processing
	ContentPlanQueueName       = "content_plan:queue"
	ContentPlanProcessingQueue = "content_plan:processing"
	ContentPlanDeadLetterQueue = "content_plan:dead_letter"
	ContentPlanProgressKey     = "content_plan:progress:" // + plan_id

	// Default settings
	ContentPlanMaxRetries   = 3
	ContentPlanQueueTimeout = 60 * time.Second
)

// NewContentPlanQueueService creates a new content plan queue service
func NewContentPlanQueueService() *ContentPlanQueueService {
	return &ContentPlanQueueService{
		redisClient: RedisClient,
	}
}

// Enqueue adds a content plan job to the Redis queue for async processing
func (s *ContentPlanQueueService) Enqueue(ctx context.Context, planID, brandID, userID uuid.UUID, postsCount int) error {
	job := &ContentPlanJob{
		ID:         fmt.Sprintf("cpj_%d", time.Now().UnixNano()),
		PlanID:     planID.String(),
		BrandID:    brandID.String(),
		UserID:     userID.String(),
		PostsCount: postsCount,
		QueuedAt:   time.Now(),
		MaxRetries: ContentPlanMaxRetries,
		Priority:   1, // Normal priority
	}

	data, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("failed to marshal job: %w", err)
	}

	// Use LPUSH for FIFO queue (workers use BRPOP)
	if err := s.redisClient.LPush(ctx, ContentPlanQueueName, data).Err(); err != nil {
		return fmt.Errorf("failed to enqueue content plan job: %w", err)
	}

	// Initialize progress tracking
	progress := &ContentPlanProgress{
		PlanID:             planID.String(),
		Status:             "queued",
		PostsGenerated:     0,
		PostsTotal:         postsCount,
		ProgressPercentage: 0,
		Message:            "Job queued, waiting for worker...",
		UpdatedAt:          time.Now(),
	}
	s.SetProgress(ctx, planID.String(), progress)

	log.Printf("📥 [CONTENT_PLAN_QUEUE] Enqueued job %s for plan %s (%d posts)", job.ID, planID, postsCount)
	return nil
}

// Dequeue retrieves and removes the next job from the queue (blocking)
func (s *ContentPlanQueueService) Dequeue(ctx context.Context, timeout time.Duration) (*ContentPlanJob, error) {
	result, err := s.redisClient.BRPop(ctx, timeout, ContentPlanQueueName).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil // No jobs available
		}
		return nil, fmt.Errorf("failed to dequeue: %w", err)
	}

	if len(result) < 2 {
		return nil, nil
	}

	var job ContentPlanJob
	if err := json.Unmarshal([]byte(result[1]), &job); err != nil {
		return nil, fmt.Errorf("failed to unmarshal job: %w", err)
	}

	// Move to processing queue for tracking
	s.redisClient.LPush(ctx, ContentPlanProcessingQueue, result[1])

	return &job, nil
}

// SetProgress updates the progress for a content plan
func (s *ContentPlanQueueService) SetProgress(ctx context.Context, planID string, progress *ContentPlanProgress) error {
	progress.UpdatedAt = time.Now()
	data, err := json.Marshal(progress)
	if err != nil {
		return err
	}

	key := ContentPlanProgressKey + planID
	// Store with 24-hour expiry
	return s.redisClient.Set(ctx, key, data, 24*time.Hour).Err()
}

// GetProgress retrieves the current progress for a content plan
func (s *ContentPlanQueueService) GetProgress(ctx context.Context, planID string) (*ContentPlanProgress, error) {
	key := ContentPlanProgressKey + planID
	data, err := s.redisClient.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, err
	}

	var progress ContentPlanProgress
	if err := json.Unmarshal([]byte(data), &progress); err != nil {
		return nil, err
	}

	return &progress, nil
}

// MarkComplete removes job from processing queue
func (s *ContentPlanQueueService) MarkComplete(ctx context.Context, job *ContentPlanJob) error {
	data, _ := json.Marshal(job)
	return s.redisClient.LRem(ctx, ContentPlanProcessingQueue, 1, data).Err()
}

// RequeueWithRetry re-queues a failed job for retry
func (s *ContentPlanQueueService) RequeueWithRetry(ctx context.Context, job *ContentPlanJob) error {
	job.Retries++
	if job.Retries > job.MaxRetries {
		// Move to dead letter queue
		data, _ := json.Marshal(job)
		s.redisClient.LPush(ctx, ContentPlanDeadLetterQueue, data)
		log.Printf("💀 [CONTENT_PLAN_QUEUE] Job %s moved to dead letter (exceeded max retries)", job.ID)
		return fmt.Errorf("job exceeded max retries")
	}

	data, _ := json.Marshal(job)
	s.redisClient.LPush(ctx, ContentPlanQueueName, data)
	log.Printf("🔄 [CONTENT_PLAN_QUEUE] Job %s re-queued for retry %d/%d", job.ID, job.Retries, job.MaxRetries)
	return nil
}

// GetQueueStats returns queue statistics
func (s *ContentPlanQueueService) GetQueueStats(ctx context.Context) map[string]int64 {
	pending, _ := s.redisClient.LLen(ctx, ContentPlanQueueName).Result()
	processing, _ := s.redisClient.LLen(ctx, ContentPlanProcessingQueue).Result()
	deadLetter, _ := s.redisClient.LLen(ctx, ContentPlanDeadLetterQueue).Result()

	return map[string]int64{
		"pending":     pending,
		"processing":  processing,
		"dead_letter": deadLetter,
	}
}

