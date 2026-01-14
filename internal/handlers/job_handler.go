package handlers

import (
	"strconv"

	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// JobHandler handles job-related HTTP requests
type JobHandler struct {
	jobService *services.JobService
}

// NewJobHandler creates a new job handler
func NewJobHandler(jobService *services.JobService) *JobHandler {
	return &JobHandler{
		jobService: jobService,
	}
}

// GetJob retrieves a specific job by ID
// GET /api/v1/jobs/:id
func (h *JobHandler) GetJob(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	jobID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid job ID"})
	}

	job, err := h.jobService.GetJobByUser(c.Context(), jobID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Job not found"})
	}

	return c.JSON(job.ToResponse())
}

// GetJobs retrieves jobs for the current user
// GET /api/v1/jobs
// Query params: status, type, limit
func (h *JobHandler) GetJobs(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	// Parse optional filters
	var status *models.JobStatus
	if statusStr := c.Query("status"); statusStr != "" {
		s := models.JobStatus(statusStr)
		status = &s
	}

	var jobType *models.JobType
	if typeStr := c.Query("type"); typeStr != "" {
		t := models.JobType(typeStr)
		jobType = &t
	}

	limit := 20
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	jobs, err := h.jobService.GetUserJobs(c.Context(), userID, status, jobType, limit)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch jobs"})
	}

	// Convert to response format
	responses := make([]models.JobResponse, len(jobs))
	for i, job := range jobs {
		responses[i] = job.ToResponse()
	}

	return c.JSON(fiber.Map{
		"jobs":  responses,
		"count": len(responses),
	})
}

// GetActiveJobs retrieves active (queued/processing) jobs for the user
// GET /api/v1/jobs/active
func (h *JobHandler) GetActiveJobs(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	// Get queued jobs
	queuedStatus := models.JobStatusQueued
	queuedJobs, _ := h.jobService.GetUserJobs(c.Context(), userID, &queuedStatus, nil, 50)

	// Get processing jobs
	processingStatus := models.JobStatusProcessing
	processingJobs, _ := h.jobService.GetUserJobs(c.Context(), userID, &processingStatus, nil, 50)

	// Combine and convert to response
	allJobs := append(processingJobs, queuedJobs...)
	responses := make([]models.JobResponse, len(allJobs))
	for i, job := range allJobs {
		responses[i] = job.ToResponse()
	}

	return c.JSON(fiber.Map{
		"jobs":  responses,
		"count": len(responses),
	})
}

// GetJobsForReference retrieves jobs for a specific reference (e.g., post_id)
// GET /api/v1/jobs/reference/:type/:id
func (h *JobHandler) GetJobsForReference(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	refType := c.Params("type")
	refID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid reference ID"})
	}

	jobs, err := h.jobService.GetActiveJobsForReference(c.Context(), refType, refID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch jobs"})
	}

	// Filter to only user's jobs
	userJobs := make([]models.JobResponse, 0)
	for _, job := range jobs {
		if job.UserID == userID {
			userJobs = append(userJobs, job.ToResponse())
		}
	}

	return c.JSON(fiber.Map{
		"jobs":  userJobs,
		"count": len(userJobs),
	})
}

// CancelJob cancels a queued or processing job
// POST /api/v1/jobs/:id/cancel
func (h *JobHandler) CancelJob(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	jobID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid job ID"})
	}

	if err := h.jobService.CancelJob(c.Context(), jobID, userID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"message": "Job cancelled successfully"})
}

// RetryJob retries a failed job
// POST /api/v1/jobs/:id/retry
func (h *JobHandler) RetryJob(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	jobID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid job ID"})
	}

	job, err := h.jobService.RetryJob(c.Context(), jobID, userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(job.ToResponse())
}
