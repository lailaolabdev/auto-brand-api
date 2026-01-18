package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Job-related constants for WebSocket events
const (
	WSEventJobProgress  = "job_progress"
	WSEventJobCompleted = "job_completed"
	WSEventJobFailed    = "job_failed"
)

// JobType represents the type of async job
type JobType string

const (
	JobTypePostGeneration        JobType = "post_generation"
	JobTypePostRegeneration      JobType = "post_regeneration"
	JobTypeContentPlanGeneration JobType = "content_plan_generation"
	JobTypeImageGeneration       JobType = "image_generation"
	JobTypeBulkImport            JobType = "bulk_import"
)

// JobStatus represents the status of a job
type JobStatus string

const (
	JobStatusQueued     JobStatus = "queued"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
	JobStatusCancelled  JobStatus = "cancelled"
)

// Job represents an async job in the system
type Job struct {
	ID        uuid.UUID  `json:"id" gorm:"type:uuid;primary_key;default:gen_random_uuid()"`
	UserID    uuid.UUID  `json:"user_id" gorm:"type:uuid;not null"`
	BrandID   *uuid.UUID `json:"brand_id,omitempty" gorm:"type:uuid"`

	// Job type and reference
	JobType       JobType    `json:"job_type" gorm:"type:varchar(50);not null"`
	ReferenceID   *uuid.UUID `json:"reference_id,omitempty" gorm:"type:uuid"`
	ReferenceType *string    `json:"reference_type,omitempty" gorm:"type:varchar(50)"`

	// Status
	Status JobStatus `json:"status" gorm:"type:varchar(20);not null;default:'queued'"`

	// Progress tracking
	Progress          int     `json:"progress" gorm:"default:0"`
	CurrentStep       *string `json:"current_step,omitempty" gorm:"type:varchar(255)"`
	TotalSteps        int     `json:"total_steps" gorm:"default:1"`
	CurrentStepNumber int     `json:"current_step_number" gorm:"default:0"`

	// Input/Output as JSON
	InputData  json.RawMessage `json:"input_data,omitempty" gorm:"type:jsonb"`
	ResultData json.RawMessage `json:"result_data,omitempty" gorm:"type:jsonb"`

	// Error handling
	ErrorMessage *string `json:"error_message,omitempty" gorm:"type:text"`
	ErrorCode    *string `json:"error_code,omitempty" gorm:"type:varchar(50)"`
	RetryCount   int     `json:"retry_count" gorm:"default:0"`
	MaxRetries   int     `json:"max_retries" gorm:"default:3"`

	// Timing
	CreatedAt   time.Time  `json:"created_at" gorm:"autoCreateTime"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`

	// Metadata
	Metadata json.RawMessage `json:"metadata,omitempty" gorm:"type:jsonb;default:'{}'"`
}

// TableName specifies the table name for Job
func (Job) TableName() string {
	return "jobs"
}

// JobProgressLog represents a progress log entry for a job
type JobProgressLog struct {
	ID        uuid.UUID       `json:"id" gorm:"type:uuid;primary_key;default:gen_random_uuid()"`
	JobID     uuid.UUID       `json:"job_id" gorm:"type:uuid;not null"`
	Progress  int             `json:"progress" gorm:"not null"`
	StepName  *string         `json:"step_name,omitempty" gorm:"type:varchar(255)"`
	Message   *string         `json:"message,omitempty" gorm:"type:text"`
	Metadata  json.RawMessage `json:"metadata,omitempty" gorm:"type:jsonb;default:'{}'"`
	CreatedAt time.Time       `json:"created_at" gorm:"autoCreateTime"`
}

// TableName specifies the table name for JobProgressLog
func (JobProgressLog) TableName() string {
	return "job_progress_logs"
}

// ==================== Request/Response DTOs ====================

// CreateJobRequest represents a request to create a new job
type CreateJobRequest struct {
	JobType       JobType         `json:"job_type" binding:"required"`
	BrandID       *uuid.UUID      `json:"brand_id,omitempty"`
	ReferenceID   *uuid.UUID      `json:"reference_id,omitempty"`
	ReferenceType *string         `json:"reference_type,omitempty"`
	InputData     json.RawMessage `json:"input_data,omitempty"`
	Metadata      json.RawMessage `json:"metadata,omitempty"`
}

// JobResponse represents the API response for a job
type JobResponse struct {
	ID                uuid.UUID       `json:"id"`
	UserID            uuid.UUID       `json:"user_id"`
	BrandID           *uuid.UUID      `json:"brand_id,omitempty"`
	JobType           JobType         `json:"job_type"`
	ReferenceID       *uuid.UUID      `json:"reference_id,omitempty"`
	ReferenceType     *string         `json:"reference_type,omitempty"`
	Status            JobStatus       `json:"status"`
	Progress          int             `json:"progress"`
	CurrentStep       *string         `json:"current_step,omitempty"`
	TotalSteps        int             `json:"total_steps"`
	CurrentStepNumber int             `json:"current_step_number"`
	ResultData        json.RawMessage `json:"result_data,omitempty"`
	ErrorMessage      *string         `json:"error_message,omitempty"`
	ErrorCode         *string         `json:"error_code,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	StartedAt         *time.Time      `json:"started_at,omitempty"`
	CompletedAt       *time.Time      `json:"completed_at,omitempty"`
	
	// Computed fields
	DurationMs        *int64          `json:"duration_ms,omitempty"`
	IsComplete        bool            `json:"is_complete"`
	CanRetry          bool            `json:"can_retry"`
}

// ToResponse converts a Job to JobResponse
func (j *Job) ToResponse() JobResponse {
	response := JobResponse{
		ID:                j.ID,
		UserID:            j.UserID,
		BrandID:           j.BrandID,
		JobType:           j.JobType,
		ReferenceID:       j.ReferenceID,
		ReferenceType:     j.ReferenceType,
		Status:            j.Status,
		Progress:          j.Progress,
		CurrentStep:       j.CurrentStep,
		TotalSteps:        j.TotalSteps,
		CurrentStepNumber: j.CurrentStepNumber,
		ResultData:        j.ResultData,
		ErrorMessage:      j.ErrorMessage,
		ErrorCode:         j.ErrorCode,
		CreatedAt:         j.CreatedAt,
		StartedAt:         j.StartedAt,
		CompletedAt:       j.CompletedAt,
		IsComplete:        j.Status == JobStatusCompleted || j.Status == JobStatusFailed || j.Status == JobStatusCancelled,
		CanRetry:          j.Status == JobStatusFailed && j.RetryCount < j.MaxRetries,
	}

	// Calculate duration if started
	if j.StartedAt != nil {
		endTime := time.Now()
		if j.CompletedAt != nil {
			endTime = *j.CompletedAt
		}
		duration := endTime.Sub(*j.StartedAt).Milliseconds()
		response.DurationMs = &duration
	}

	return response
}

// ==================== WebSocket Events ====================

// JobProgressEvent represents a WebSocket event for job progress
type JobProgressEvent struct {
	Type              string     `json:"type"` // "job_progress"
	JobID             uuid.UUID  `json:"job_id"`
	JobType           JobType    `json:"job_type"`
	Status            JobStatus  `json:"status"`
	Progress          int        `json:"progress"`
	CurrentStep       *string    `json:"current_step,omitempty"`
	TotalSteps        int        `json:"total_steps"`
	CurrentStepNumber int        `json:"current_step_number"`
	ReferenceID       *uuid.UUID `json:"reference_id,omitempty"`
	ReferenceType     *string    `json:"reference_type,omitempty"`
	Timestamp         time.Time  `json:"timestamp"`
}

// JobCompletedEvent represents a WebSocket event when job completes
type JobCompletedEvent struct {
	Type          string          `json:"type"` // "job_completed"
	JobID         uuid.UUID       `json:"job_id"`
	JobType       JobType         `json:"job_type"`
	Status        JobStatus       `json:"status"`
	ResultData    json.RawMessage `json:"result_data,omitempty"`
	ReferenceID   *uuid.UUID      `json:"reference_id,omitempty"`
	ReferenceType *string         `json:"reference_type,omitempty"`
	DurationMs    int64           `json:"duration_ms"`
	Timestamp     time.Time       `json:"timestamp"`
}

// JobFailedEvent represents a WebSocket event when job fails
type JobFailedEvent struct {
	Type          string     `json:"type"` // "job_failed"
	JobID         uuid.UUID  `json:"job_id"`
	JobType       JobType    `json:"job_type"`
	ErrorMessage  string     `json:"error_message"`
	ErrorCode     *string    `json:"error_code,omitempty"`
	CanRetry      bool       `json:"can_retry"`
	ReferenceID   *uuid.UUID `json:"reference_id,omitempty"`
	ReferenceType *string    `json:"reference_type,omitempty"`
	Timestamp     time.Time  `json:"timestamp"`
}

// ==================== Input/Result Data Structures ====================

// PostGenerationInput represents input for post generation job
type PostGenerationInput struct {
	PostID          uuid.UUID `json:"post_id"`
	BrandID         uuid.UUID `json:"brand_id"`
	Feedback        string    `json:"feedback,omitempty"`
	QuickAction     string    `json:"quick_action,omitempty"`
	RegenerateText  bool      `json:"regenerate_text"`
	RegenerateImage bool      `json:"regenerate_image"`
	ReferenceImages []string  `json:"reference_images,omitempty"` // URLs of reference images for AI guidance
}

// PostGenerationResult represents result of post generation job
type PostGenerationResult struct {
	PostID          uuid.UUID `json:"post_id"`
	Caption         string    `json:"caption,omitempty"`
	ImageURL        string    `json:"image_url,omitempty"`
	CaptionStatus   string    `json:"caption_status"`
	ImageStatus     string    `json:"image_status"`
	ProcessingTimeMs int64    `json:"processing_time_ms"`
}

// ContentPlanGenerationInput represents input for content plan generation
type ContentPlanGenerationInput struct {
	ContentPlanID uuid.UUID `json:"content_plan_id"`
	BrandID       uuid.UUID `json:"brand_id"`
	StartDate     string    `json:"start_date"`
	EndDate       string    `json:"end_date"`
	PostCount     int       `json:"post_count"`
}

// ContentPlanGenerationResult represents result of content plan generation
type ContentPlanGenerationResult struct {
	ContentPlanID   uuid.UUID   `json:"content_plan_id"`
	PostsGenerated  int         `json:"posts_generated"`
	PostIDs         []uuid.UUID `json:"post_ids"`
	ProcessingTimeMs int64      `json:"processing_time_ms"`
}
