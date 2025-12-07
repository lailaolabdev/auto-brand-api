package jobs

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/google/uuid"
)

// NotificationWorker processes notifications from the queue and sends push notifications
type NotificationWorker struct {
	notificationService *services.NotificationService
	queueService        *services.NotificationQueueService
	workerCount         int
	stopCh              chan struct{}
	wg                  sync.WaitGroup
	running             bool
	mu                  sync.Mutex
}

// NewNotificationWorker creates a new notification worker
func NewNotificationWorker(
	notificationService *services.NotificationService,
	queueService *services.NotificationQueueService,
	workerCount int,
) *NotificationWorker {
	if workerCount <= 0 {
		workerCount = 3 // Default to 3 workers
	}
	return &NotificationWorker{
		notificationService: notificationService,
		queueService:        queueService,
		workerCount:         workerCount,
		stopCh:              make(chan struct{}),
	}
}

// Start starts the notification worker goroutines
func (w *NotificationWorker) Start() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.stopCh = make(chan struct{})
	w.mu.Unlock()

	log.Printf("🚀 [NOTIFICATION_WORKER] Starting %d worker goroutines", w.workerCount)

	// Start worker goroutines
	for i := 0; i < w.workerCount; i++ {
		w.wg.Add(1)
		go w.runWorker(i)
	}

	// Start delayed notification processor
	w.wg.Add(1)
	go w.runDelayedProcessor()

	// Start cleanup goroutine
	w.wg.Add(1)
	go w.runCleanup()
}

// Stop gracefully stops all workers
func (w *NotificationWorker) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	w.mu.Unlock()

	log.Println("🛑 [NOTIFICATION_WORKER] Stopping workers...")
	close(w.stopCh)
	w.wg.Wait()
	log.Println("✅ [NOTIFICATION_WORKER] All workers stopped")
}

// runWorker is the main worker loop
func (w *NotificationWorker) runWorker(workerID int) {
	defer w.wg.Done()
	log.Printf("🔵 [NOTIFICATION_WORKER] Worker %d started", workerID)

	ctx := context.Background()
	timeout := 5 * time.Second

	for {
		select {
		case <-w.stopCh:
			log.Printf("🔵 [NOTIFICATION_WORKER] Worker %d stopping", workerID)
			return
		default:
			// Try to get next notification from queue
			msg, err := w.queueService.Dequeue(ctx, timeout)
			if err != nil {
				log.Printf("🔴 [NOTIFICATION_WORKER] Worker %d dequeue error: %v", workerID, err)
				time.Sleep(time.Second)
				continue
			}

			if msg == nil {
				// Queue is empty, wait before checking again
				continue
			}

			// Process the notification
			w.processNotification(ctx, workerID, msg)
		}
	}
}

// processNotification processes a single notification
func (w *NotificationWorker) processNotification(ctx context.Context, workerID int, msg *services.QueuedNotification) {
	log.Printf("🔄 [NOTIFICATION_WORKER] Worker %d processing notification %s", workerID, msg.NotificationID)

	// Check if delayed
	if msg.DelayUntil != nil && time.Now().UTC().Before(*msg.DelayUntil) {
		// Re-queue as delayed
		if err := w.queueService.EnqueueDelayed(ctx, msg.NotificationID, msg.UserID, *msg.DelayUntil); err != nil {
			log.Printf("⚠️ [NOTIFICATION_WORKER] Failed to re-queue delayed notification: %v", err)
		}
		return
	}

	// Get notification from database
	db := database.GetDB()
	var notification models.Notification
	if err := db.First(&notification, msg.NotificationID).Error; err != nil {
		log.Printf("⚠️ [NOTIFICATION_WORKER] Notification %s not found: %v", msg.NotificationID, err)
		return
	}

	// Skip if already sent
	if notification.IsSent {
		log.Printf("🔵 [NOTIFICATION_WORKER] Notification %s already sent, skipping", msg.NotificationID)
		return
	}

	// Send the notification
	err := w.notificationService.SendToUser(ctx, msg.UserID, &notification)
	if err != nil {
		log.Printf("🔴 [NOTIFICATION_WORKER] Failed to send notification %s: %v", msg.NotificationID, err)

		// Requeue for retry
		if err := w.queueService.Requeue(ctx, msg); err != nil {
			log.Printf("🔴 [NOTIFICATION_WORKER] Failed to requeue notification: %v", err)
		}
		return
	}

	log.Printf("✅ [NOTIFICATION_WORKER] Worker %d sent notification %s", workerID, msg.NotificationID)
}

// runDelayedProcessor periodically moves delayed notifications to main queue
func (w *NotificationWorker) runDelayedProcessor() {
	defer w.wg.Done()
	log.Println("🔵 [NOTIFICATION_WORKER] Delayed processor started")

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	ctx := context.Background()

	for {
		select {
		case <-w.stopCh:
			log.Println("🔵 [NOTIFICATION_WORKER] Delayed processor stopping")
			return
		case <-ticker.C:
			moved, err := w.queueService.ProcessDelayed(ctx)
			if err != nil {
				log.Printf("⚠️ [NOTIFICATION_WORKER] Error processing delayed: %v", err)
			}
			if moved > 0 {
				log.Printf("🔄 [NOTIFICATION_WORKER] Moved %d delayed notifications", moved)
			}
		}
	}
}

// runCleanup periodically cleans up expired notifications
func (w *NotificationWorker) runCleanup() {
	defer w.wg.Done()
	log.Println("🔵 [NOTIFICATION_WORKER] Cleanup processor started")

	// Run cleanup every hour
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			log.Println("🔵 [NOTIFICATION_WORKER] Cleanup processor stopping")
			return
		case <-ticker.C:
			deleted, err := w.notificationService.DeleteExpired()
			if err != nil {
				log.Printf("⚠️ [NOTIFICATION_WORKER] Error cleaning up expired: %v", err)
			}
			if deleted > 0 {
				log.Printf("🧹 [NOTIFICATION_WORKER] Deleted %d expired notifications", deleted)
			}
		}
	}
}

// GetStats returns worker statistics
func (w *NotificationWorker) GetStats() map[string]interface{} {
	ctx := context.Background()
	queueStats, _ := w.queueService.GetQueueStats(ctx)

	return map[string]interface{}{
		"running":      w.running,
		"worker_count": w.workerCount,
		"queue_stats":  queueStats,
	}
}

// NotifyOrderCreated is a helper to quickly notify about a new order
func NotifyOrderCreated(notificationService *services.NotificationService, order *models.Order) {
	if notificationService == nil {
		return
	}

	go func() {
		ctx := context.Background()
		err := notificationService.NotifyNewOrder(ctx, order.BrandID, order.ID, order.OrderNumber, order.TotalAmount, order.Currency)
		if err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to notify new order: %v", err)
		}
	}()
}

// NotifyPaymentSuccess is a helper to quickly notify about a successful payment
func NotifyPaymentSuccess(notificationService *services.NotificationService, payment *models.PaymentTx, orderNumber string) {
	if notificationService == nil {
		return
	}

	go func() {
		ctx := context.Background()
		err := notificationService.NotifyPaymentReceived(ctx, payment.BrandID, payment.OrderID, orderNumber, payment.Amount, payment.Currency)
		if err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to notify payment received: %v", err)
		}
	}()
}

// NotifyContentPlanDone is a helper to notify when content plan is complete
func NotifyContentPlanDone(notificationService *services.NotificationService, plan *models.ContentPlan) {
	if notificationService == nil {
		return
	}

	go func() {
		ctx := context.Background()
		err := notificationService.NotifyContentPlanComplete(ctx, plan.UserID, plan.BrandID, plan.ID, plan.PostsGenerated)
		if err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to notify content plan complete: %v", err)
		}
	}()
}

// NotifyNewChat is a helper to notify about a new conversation
func NotifyNewChat(notificationService *services.NotificationService, conversation *models.Conversation) {
	if notificationService == nil {
		return
	}

	go func() {
		ctx := context.Background()
		customerName := "Customer"
		if conversation.CustomerName != nil && *conversation.CustomerName != "" {
			customerName = *conversation.CustomerName
		}
		err := notificationService.NotifyNewConversation(ctx, conversation.BrandID, conversation.ID, customerName, string(conversation.Platform))
		if err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to notify new conversation: %v", err)
		}
	}()
}

// BroadcastToAllBrandOwners sends a notification to all brand owners (for system notifications)
func BroadcastToAllBrandOwners(notificationService *services.NotificationService, payload services.NotificationPayload) {
	if notificationService == nil {
		return
	}

	go func() {
		ctx := context.Background()
		db := database.GetDB()

		// Get all unique user IDs that own brands
		var userIDs []uuid.UUID
		if err := db.Model(&models.BrandProfile{}).Distinct("user_id").Pluck("user_id", &userIDs).Error; err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to get brand owners: %v", err)
			return
		}

		if err := notificationService.SendToMultipleUsers(ctx, userIDs, payload); err != nil {
			log.Printf("⚠️ [NOTIFICATION] Failed to broadcast to brand owners: %v", err)
		}
	}()
}
