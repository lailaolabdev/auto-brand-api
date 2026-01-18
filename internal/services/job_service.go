package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JobService handles async job management
type JobService struct {
	db    *gorm.DB
	wsHub *WebSocketHub
}

// NewJobService creates a new job service
func NewJobService(db *gorm.DB, wsHub *WebSocketHub) *JobService {
	return &JobService{
		db:    db,
		wsHub: wsHub,
	}
}

// CreateJob creates a new job and returns immediately
func (s *JobService) CreateJob(ctx context.Context, userID uuid.UUID, req models.CreateJobRequest) (*models.Job, error) {
	// Set default expiration (24 hours from now)
	expiresAt := time.Now().Add(24 * time.Hour)

	job := &models.Job{
		UserID:        userID,
		BrandID:       req.BrandID,
		JobType:       req.JobType,
		ReferenceID:   req.ReferenceID,
		ReferenceType: req.ReferenceType,
		Status:        models.JobStatusQueued,
		Progress:      0,
		TotalSteps:    s.getTotalStepsForJobType(req.JobType),
		InputData:     req.InputData,
		Metadata:      req.Metadata,
		ExpiresAt:     &expiresAt,
	}

	if err := s.db.WithContext(ctx).Create(job).Error; err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}

	log.Printf("📋 [JOB] Created job %s (type: %s, user: %s)", job.ID, job.JobType, userID)

	// Send initial WebSocket event
	s.sendProgressEvent(job)

	return job, nil
}

// GetJob retrieves a job by ID
func (s *JobService) GetJob(ctx context.Context, jobID uuid.UUID) (*models.Job, error) {
	var job models.Job
	if err := s.db.WithContext(ctx).Where("id = ?", jobID).First(&job).Error; err != nil {
		return nil, err
	}
	return &job, nil
}

// GetJobByUser retrieves a job by ID ensuring it belongs to the user
func (s *JobService) GetJobByUser(ctx context.Context, jobID, userID uuid.UUID) (*models.Job, error) {
	var job models.Job
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", jobID, userID).First(&job).Error; err != nil {
		return nil, err
	}
	return &job, nil
}

// GetUserJobs retrieves jobs for a user with optional filters
func (s *JobService) GetUserJobs(ctx context.Context, userID uuid.UUID, status *models.JobStatus, jobType *models.JobType, limit int) ([]models.Job, error) {
	query := s.db.WithContext(ctx).Where("user_id = ?", userID)

	if status != nil {
		query = query.Where("status = ?", *status)
	}
	if jobType != nil {
		query = query.Where("job_type = ?", *jobType)
	}

	if limit <= 0 {
		limit = 20
	}

	var jobs []models.Job
	if err := query.Order("created_at DESC").Limit(limit).Find(&jobs).Error; err != nil {
		return nil, err
	}

	return jobs, nil
}

// GetActiveJobsForReference gets active jobs for a specific reference
func (s *JobService) GetActiveJobsForReference(ctx context.Context, referenceType string, referenceID uuid.UUID) ([]models.Job, error) {
	var jobs []models.Job
	err := s.db.WithContext(ctx).
		Where("reference_type = ? AND reference_id = ?", referenceType, referenceID).
		Where("status IN ?", []models.JobStatus{models.JobStatusQueued, models.JobStatusProcessing}).
		Order("created_at DESC").
		Find(&jobs).Error
	return jobs, err
}

// StartJob marks a job as processing
func (s *JobService) StartJob(ctx context.Context, jobID uuid.UUID) error {
	now := time.Now()
	step := "Starting..."
	
	result := s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ? AND status = ?", jobID, models.JobStatusQueued).
		Updates(map[string]interface{}{
			"status":      models.JobStatusProcessing,
			"started_at":  now,
			"current_step": step,
		})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("job not found or already started")
	}

	// Fetch and send progress event
	job, err := s.GetJob(ctx, jobID)
	if err == nil {
		log.Printf("🚀 [JOB] Started job %s", jobID)
		s.sendProgressEvent(job)
	}

	return nil
}

// UpdateProgress updates job progress and sends WebSocket event
func (s *JobService) UpdateProgress(ctx context.Context, jobID uuid.UUID, progress int, stepNumber int, stepName string) error {
	result := s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ?", jobID).
		Updates(map[string]interface{}{
			"progress":            progress,
			"current_step_number": stepNumber,
			"current_step":        stepName,
		})

	if result.Error != nil {
		return result.Error
	}

	// Log progress
	s.logProgress(ctx, jobID, progress, stepName, "")

	// Fetch and send progress event
	job, err := s.GetJob(ctx, jobID)
	if err == nil {
		log.Printf("📊 [JOB] Progress %s: %d%% - %s", jobID, progress, stepName)
		s.sendProgressEvent(job)
	}

	return nil
}

// CompleteJob marks a job as completed with results
func (s *JobService) CompleteJob(ctx context.Context, jobID uuid.UUID, resultData interface{}) error {
	now := time.Now()

	var resultJSON json.RawMessage
	if resultData != nil {
		data, err := json.Marshal(resultData)
		if err != nil {
			return fmt.Errorf("failed to marshal result data: %w", err)
		}
		resultJSON = data
	}

	step := "Completed!"
	result := s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ?", jobID).
		Updates(map[string]interface{}{
			"status":       models.JobStatusCompleted,
			"progress":     100,
			"current_step": step,
			"completed_at": now,
			"result_data":  resultJSON,
		})

	if result.Error != nil {
		return result.Error
	}

	// Fetch and send completion event
	job, err := s.GetJob(ctx, jobID)
	if err == nil {
		log.Printf("✅ [JOB] Completed job %s", jobID)
		s.sendCompletedEvent(job)
	}

	return nil
}

// FailJob marks a job as failed
func (s *JobService) FailJob(ctx context.Context, jobID uuid.UUID, errMsg string, errCode *string) error {
	now := time.Now()

	result := s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ?", jobID).
		Updates(map[string]interface{}{
			"status":        models.JobStatusFailed,
			"error_message": errMsg,
			"error_code":    errCode,
			"completed_at":  now,
			"current_step":  "Failed",
		})

	if result.Error != nil {
		return result.Error
	}

	// Increment retry count
	s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ?", jobID).
		UpdateColumn("retry_count", gorm.Expr("retry_count + 1"))

	// Fetch and send failure event
	job, err := s.GetJob(ctx, jobID)
	if err == nil {
		log.Printf("❌ [JOB] Failed job %s: %s", jobID, errMsg)
		s.sendFailedEvent(job)
	}

	return nil
}

// CancelJob cancels a job
func (s *JobService) CancelJob(ctx context.Context, jobID, userID uuid.UUID) error {
	now := time.Now()

	result := s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ? AND user_id = ?", jobID, userID).
		Where("status IN ?", []models.JobStatus{models.JobStatusQueued, models.JobStatusProcessing}).
		Updates(map[string]interface{}{
			"status":       models.JobStatusCancelled,
			"completed_at": now,
			"current_step": "Cancelled",
		})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("job not found or cannot be cancelled")
	}

	log.Printf("🚫 [JOB] Cancelled job %s", jobID)
	return nil
}

// RetryJob retries a failed job
func (s *JobService) RetryJob(ctx context.Context, jobID, userID uuid.UUID) (*models.Job, error) {
	var job models.Job
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", jobID, userID).First(&job).Error; err != nil {
		return nil, err
	}

	if job.Status != models.JobStatusFailed {
		return nil, fmt.Errorf("only failed jobs can be retried")
	}

	if job.RetryCount >= job.MaxRetries {
		return nil, fmt.Errorf("maximum retry attempts reached")
	}

	// Reset job to queued state
	result := s.db.WithContext(ctx).Model(&models.Job{}).
		Where("id = ?", jobID).
		Updates(map[string]interface{}{
			"status":        models.JobStatusQueued,
			"progress":      0,
			"current_step":  nil,
			"error_message": nil,
			"error_code":    nil,
			"started_at":    nil,
			"completed_at":  nil,
		})

	if result.Error != nil {
		return nil, result.Error
	}

	log.Printf("🔄 [JOB] Retrying job %s (attempt %d)", jobID, job.RetryCount+1)

	return s.GetJob(ctx, jobID)
}

// CleanupExpiredJobs removes old completed/failed jobs
func (s *JobService) CleanupExpiredJobs(ctx context.Context) (int64, error) {
	result := s.db.WithContext(ctx).
		Where("expires_at IS NOT NULL AND expires_at < ?", time.Now()).
		Where("status IN ?", []models.JobStatus{models.JobStatusCompleted, models.JobStatusFailed, models.JobStatusCancelled}).
		Delete(&models.Job{})

	if result.Error != nil {
		return 0, result.Error
	}

	if result.RowsAffected > 0 {
		log.Printf("🧹 [JOB] Cleaned up %d expired jobs", result.RowsAffected)
	}

	return result.RowsAffected, nil
}

// ==================== Helper Methods ====================

func (s *JobService) getTotalStepsForJobType(jobType models.JobType) int {
	switch jobType {
	case models.JobTypePostGeneration, models.JobTypePostRegeneration:
		return 4 // 1. Generate caption, 2. Generate image, 3. Upload to S3, 4. Save to database
	case models.JobTypeContentPlanGeneration:
		return 3 // 1. Generate themes, 2. Generate posts, 3. Save to database
	case models.JobTypeImageGeneration:
		return 3 // 1. Generate image, 2. Upload to S3, 3. Save
	default:
		return 1
	}
}

func (s *JobService) logProgress(ctx context.Context, jobID uuid.UUID, progress int, stepName, message string) {
	log := &models.JobProgressLog{
		JobID:    jobID,
		Progress: progress,
		StepName: &stepName,
	}
	if message != "" {
		log.Message = &message
	}
	s.db.WithContext(ctx).Create(log)
}

// ==================== WebSocket Event Senders ====================

func (s *JobService) sendProgressEvent(job *models.Job) {
	if s.wsHub == nil {
		return
	}

	// Build data map for WebSocket message
	data := map[string]interface{}{
		"job_id":              job.ID.String(),
		"job_type":            string(job.JobType),
		"status":              string(job.Status),
		"progress":            job.Progress,
		"total_steps":         job.TotalSteps,
		"current_step_number": job.CurrentStepNumber,
		"timestamp":           time.Now().Format(time.RFC3339),
	}
	if job.CurrentStep != nil {
		data["current_step"] = *job.CurrentStep
	}
	if job.ReferenceID != nil {
		data["reference_id"] = job.ReferenceID.String()
	}
	if job.ReferenceType != nil {
		data["reference_type"] = *job.ReferenceType
	}

	log.Printf("📡 [JOB_WS] Broadcasting job_progress to user %s", job.UserID)
	log.Printf("📡 [JOB_WS]   - job_id: %s", job.ID)
	log.Printf("📡 [JOB_WS]   - progress: %d%%", job.Progress)
	if job.CurrentStep != nil {
		log.Printf("📡 [JOB_WS]   - current_step: %s", *job.CurrentStep)
	}
	
	s.wsHub.BroadcastToUser(job.UserID, &WebSocketMessage{
		Type:      WebSocketMessageType("job_progress"),
		Timestamp: time.Now(),
		Data:      data,
	})
	
	log.Printf("📡 [JOB_WS] ✅ job_progress sent")
}

func (s *JobService) sendCompletedEvent(job *models.Job) {
	if s.wsHub == nil {
		return
	}

	var durationMs int64
	if job.StartedAt != nil && job.CompletedAt != nil {
		durationMs = job.CompletedAt.Sub(*job.StartedAt).Milliseconds()
	}

	// Build data map for WebSocket message
	data := map[string]interface{}{
		"job_id":      job.ID.String(),
		"job_type":    string(job.JobType),
		"status":      string(job.Status),
		"duration_ms": durationMs,
		"timestamp":   time.Now().Format(time.RFC3339),
	}
	if job.ResultData != nil {
		var resultMap map[string]interface{}
		if err := json.Unmarshal(job.ResultData, &resultMap); err == nil {
			data["result_data"] = resultMap
		}
	}
	if job.ReferenceID != nil {
		data["reference_id"] = job.ReferenceID.String()
	}
	if job.ReferenceType != nil {
		data["reference_type"] = *job.ReferenceType
	}

	log.Printf("📡 [JOB_WS] Broadcasting job_completed to user %s", job.UserID)
	log.Printf("📡 [JOB_WS]   - job_id: %s", job.ID)
	log.Printf("📡 [JOB_WS]   - duration: %dms", durationMs)
	
	s.wsHub.BroadcastToUser(job.UserID, &WebSocketMessage{
		Type:      WebSocketMessageType("job_completed"),
		Timestamp: time.Now(),
		Data:      data,
	})
	
	log.Printf("📡 [JOB_WS] ✅ job_completed sent")
}

func (s *JobService) sendFailedEvent(job *models.Job) {
	if s.wsHub == nil {
		return
	}

	errMsg := "Unknown error"
	if job.ErrorMessage != nil {
		errMsg = *job.ErrorMessage
	}

	// Build data map for WebSocket message
	data := map[string]interface{}{
		"job_id":        job.ID.String(),
		"job_type":      string(job.JobType),
		"error_message": errMsg,
		"can_retry":     job.RetryCount < job.MaxRetries,
		"timestamp":     time.Now().Format(time.RFC3339),
	}
	if job.ErrorCode != nil {
		data["error_code"] = *job.ErrorCode
	}
	if job.ReferenceID != nil {
		data["reference_id"] = job.ReferenceID.String()
	}
	if job.ReferenceType != nil {
		data["reference_type"] = *job.ReferenceType
	}

	log.Printf("📡 [JOB_WS] Broadcasting job_failed to user %s", job.UserID)
	log.Printf("📡 [JOB_WS]   - job_id: %s", job.ID)
	log.Printf("📡 [JOB_WS]   - error: %s", errMsg)
	
	s.wsHub.BroadcastToUser(job.UserID, &WebSocketMessage{
		Type:      WebSocketMessageType("job_failed"),
		Timestamp: time.Now(),
		Data:      data,
	})
	
	log.Printf("📡 [JOB_WS] ✅ job_failed sent")
}

// ==================== Job Executor Interface ====================

// JobExecutor is the interface for executing jobs
type JobExecutor interface {
	Execute(ctx context.Context, job *models.Job, progressFn func(progress int, stepNumber int, stepName string)) error
}

// ProgressCallback is a function type for reporting progress
type ProgressCallback func(progress int, stepNumber int, stepName string)
