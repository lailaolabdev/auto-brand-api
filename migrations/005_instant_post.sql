-- Migration: 005_instant_post.sql
-- Description: Create instant_post_sessions table for quick AI content generation and posting
-- Created: 2026-01-05

-- ============================================
-- INSTANT POST SESSIONS TABLE
-- ============================================
-- Stores sessions for quick/instant post feature
-- Allows users to test AI content generation and post immediately to social media

CREATE TABLE IF NOT EXISTS instant_post_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    
    -- User's original prompt/request
    user_prompt TEXT NOT NULL,
    
    -- Target platform
    platform VARCHAR(30) NOT NULL,
    
    -- AI Generated Content
    generated_text TEXT,
    generated_hashtags TEXT, -- JSON array of hashtags
    image_description TEXT,  -- Description used for image generation
    image_url VARCHAR(500),  -- Generated image URL (S3)
    
    -- Final content (after user edits)
    final_text TEXT,
    
    -- Status: generating, ready, publishing, published, failed
    status VARCHAR(30) NOT NULL DEFAULT 'generating',
    
    -- Social connection used for posting
    social_connection_id UUID REFERENCES social_connections(id) ON DELETE SET NULL,
    
    -- Publishing details
    external_post_id VARCHAR(255),
    post_url VARCHAR(500),
    published_at TIMESTAMP,
    
    -- Error tracking
    error_message TEXT,
    
    -- Timestamps
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Indexes for common queries
CREATE INDEX IF NOT EXISTS idx_instant_posts_brand_id ON instant_post_sessions(brand_id);
CREATE INDEX IF NOT EXISTS idx_instant_posts_user_id ON instant_post_sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_instant_posts_status ON instant_post_sessions(status);
CREATE INDEX IF NOT EXISTS idx_instant_posts_created_at ON instant_post_sessions(created_at DESC);

-- Trigger to update updated_at
CREATE OR REPLACE FUNCTION update_instant_post_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS instant_post_updated_at_trigger ON instant_post_sessions;
CREATE TRIGGER instant_post_updated_at_trigger
    BEFORE UPDATE ON instant_post_sessions
    FOR EACH ROW
    EXECUTE FUNCTION update_instant_post_updated_at();

-- ============================================
-- COMMENTS
-- ============================================
COMMENT ON TABLE instant_post_sessions IS 'Stores instant post sessions for quick AI content generation and immediate posting';
COMMENT ON COLUMN instant_post_sessions.user_prompt IS 'The original prompt/description user provided for content generation';
COMMENT ON COLUMN instant_post_sessions.generated_text IS 'AI-generated caption text';
COMMENT ON COLUMN instant_post_sessions.generated_hashtags IS 'JSON array of AI-generated hashtags';
COMMENT ON COLUMN instant_post_sessions.image_description IS 'AI-generated description used for image generation';
COMMENT ON COLUMN instant_post_sessions.image_url IS 'S3 URL of the generated image';
COMMENT ON COLUMN instant_post_sessions.final_text IS 'Final text after user edits (if any)';
COMMENT ON COLUMN instant_post_sessions.status IS 'Session status: generating, ready, publishing, published, failed';

