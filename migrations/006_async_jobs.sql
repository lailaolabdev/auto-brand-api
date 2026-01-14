-- Migration: 006_async_jobs.sql
-- Description: Add async job processing support for long-running tasks
-- This enables real-time progress tracking and background processing

-- Jobs table for tracking async operations
CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Who owns this job
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    brand_id UUID REFERENCES brand_profiles(id) ON DELETE CASCADE,
    
    -- Job type and reference
    job_type VARCHAR(50) NOT NULL, -- 'post_generation', 'content_plan_generation', 'image_generation', etc.
    reference_id UUID, -- Reference to the entity being processed (post_id, content_plan_id, etc.)
    reference_type VARCHAR(50), -- 'post', 'content_plan', etc.
    
    -- Job status
    status VARCHAR(20) NOT NULL DEFAULT 'queued', -- 'queued', 'processing', 'completed', 'failed', 'cancelled'
    
    -- Progress tracking
    progress INTEGER NOT NULL DEFAULT 0, -- 0-100 percentage
    current_step VARCHAR(255), -- Human-readable current step description
    total_steps INTEGER DEFAULT 1,
    current_step_number INTEGER DEFAULT 0,
    
    -- Input/Output
    input_data JSONB, -- Input parameters for the job
    result_data JSONB, -- Output/result data when completed
    
    -- Error handling
    error_message TEXT,
    error_code VARCHAR(50),
    retry_count INTEGER DEFAULT 0,
    max_retries INTEGER DEFAULT 3,
    
    -- Timing
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    started_at TIMESTAMP WITH TIME ZONE,
    completed_at TIMESTAMP WITH TIME ZONE,
    expires_at TIMESTAMP WITH TIME ZONE, -- Auto-cleanup old jobs
    
    -- Metadata
    metadata JSONB DEFAULT '{}'::jsonb
);

-- Indexes for efficient querying
CREATE INDEX IF NOT EXISTS idx_jobs_user_id ON jobs(user_id);
CREATE INDEX IF NOT EXISTS idx_jobs_brand_id ON jobs(brand_id);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);
CREATE INDEX IF NOT EXISTS idx_jobs_job_type ON jobs(job_type);
CREATE INDEX IF NOT EXISTS idx_jobs_reference ON jobs(reference_type, reference_id);
CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_user_status ON jobs(user_id, status);
CREATE INDEX IF NOT EXISTS idx_jobs_expires_at ON jobs(expires_at) WHERE expires_at IS NOT NULL;

-- Job progress history for detailed tracking (optional, for debugging)
CREATE TABLE IF NOT EXISTS job_progress_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    progress INTEGER NOT NULL,
    step_name VARCHAR(255),
    message TEXT,
    metadata JSONB DEFAULT '{}'::jsonb,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_job_progress_logs_job_id ON job_progress_logs(job_id);

-- Comments for documentation
COMMENT ON TABLE jobs IS 'Async job queue for long-running operations with progress tracking';
COMMENT ON COLUMN jobs.job_type IS 'Type of job: post_generation, content_plan_generation, image_generation, bulk_import, etc.';
COMMENT ON COLUMN jobs.status IS 'Job status: queued (waiting), processing (running), completed (success), failed (error), cancelled (user cancelled)';
COMMENT ON COLUMN jobs.progress IS 'Progress percentage from 0 to 100';
COMMENT ON COLUMN jobs.current_step IS 'Human-readable description of current step for UI display';
COMMENT ON COLUMN jobs.input_data IS 'JSON input parameters that were passed to start the job';
COMMENT ON COLUMN jobs.result_data IS 'JSON output/result when job completes successfully';
