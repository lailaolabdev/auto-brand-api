-- =====================================================
-- Enhanced Social Media Posting System
-- Version: 1.0.0
-- Date: 2025-12-23
-- Description: Adds support for multiple images, videos,
--              retry mechanism, and enhanced error tracking
-- =====================================================

-- =====================================================
-- PHASE 1: ADD NEW COLUMNS TO POSTS TABLE
-- =====================================================

-- Add multiple images support (JSONB array)
ALTER TABLE posts 
ADD COLUMN IF NOT EXISTS images JSONB DEFAULT '[]';

-- Add video URL support (for TikTok, Reels, etc.)
ALTER TABLE posts 
ADD COLUMN IF NOT EXISTS video_url TEXT;

-- Add post type (single_image, carousel, video, story)
ALTER TABLE posts 
ADD COLUMN IF NOT EXISTS post_type VARCHAR(50) DEFAULT 'single_image';

-- Add error tracking
ALTER TABLE posts 
ADD COLUMN IF NOT EXISTS error_message TEXT;

-- Add retry counter
ALTER TABLE posts 
ADD COLUMN IF NOT EXISTS retry_count INT DEFAULT 0;

-- =====================================================
-- PHASE 2: ADD CONSTRAINTS
-- =====================================================

-- Check constraint for post_type
ALTER TABLE posts 
ADD CONSTRAINT IF NOT EXISTS check_post_type 
CHECK (post_type IN ('single_image', 'carousel', 'video', 'story'));

-- Check constraint for retry_count
ALTER TABLE posts 
ADD CONSTRAINT IF NOT EXISTS check_retry_count 
CHECK (retry_count >= 0 AND retry_count <= 5);

-- =====================================================
-- PHASE 3: CREATE INDEXES
-- =====================================================

-- Index for finding failed posts that can be retried
CREATE INDEX IF NOT EXISTS idx_posts_failed_retry 
ON posts(status, retry_count, scheduled_time) 
WHERE status = 'failed' AND retry_count < 3;

-- Index for post type queries
CREATE INDEX IF NOT EXISTS idx_posts_type 
ON posts(post_type);

-- Index for video posts
CREATE INDEX IF NOT EXISTS idx_posts_video 
ON posts(brand_id, post_type) 
WHERE post_type = 'video';

-- Index for finding posts by status and scheduled time (optimize posting job)
CREATE INDEX IF NOT EXISTS idx_posts_status_scheduled 
ON posts(status, scheduled_time DESC) 
WHERE status IN ('approved', 'failed');

-- =====================================================
-- PHASE 4: DATA MIGRATION
-- =====================================================

-- Migrate existing image_url to images array (if not empty)
UPDATE posts 
SET images = jsonb_build_array(
    jsonb_build_object('url', image_url, 'alt', '')
)
WHERE image_url IS NOT NULL 
  AND image_url != '' 
  AND (images IS NULL OR images = '[]'::jsonb);

-- Set post_type based on existing data
UPDATE posts 
SET post_type = CASE 
    WHEN video_url IS NOT NULL AND video_url != '' THEN 'video'
    WHEN jsonb_array_length(images) > 1 THEN 'carousel'
    ELSE 'single_image'
END
WHERE post_type = 'single_image';

-- =====================================================
-- PHASE 5: CREATE HELPER FUNCTIONS
-- =====================================================

-- Function to get post image count
CREATE OR REPLACE FUNCTION get_post_image_count(post_images JSONB)
RETURNS INT AS $$
BEGIN
    IF post_images IS NULL THEN
        RETURN 0;
    END IF;
    RETURN jsonb_array_length(post_images);
END;
$$ LANGUAGE plpgsql IMMUTABLE;

-- Function to check if post can be retried
CREATE OR REPLACE FUNCTION can_retry_post(post_status VARCHAR, retry_attempts INT)
RETURNS BOOLEAN AS $$
BEGIN
    RETURN post_status = 'failed' AND retry_attempts < 3;
END;
$$ LANGUAGE plpgsql IMMUTABLE;

-- Function to increment retry count safely
CREATE OR REPLACE FUNCTION increment_post_retry(post_id UUID)
RETURNS VOID AS $$
BEGIN
    UPDATE posts 
    SET retry_count = retry_count + 1,
        updated_at = CURRENT_TIMESTAMP
    WHERE id = post_id AND retry_count < 5;
END;
$$ LANGUAGE plpgsql;

-- =====================================================
-- PHASE 6: CREATE TRIGGERS
-- =====================================================

-- Trigger to auto-set post_type on insert/update
CREATE OR REPLACE FUNCTION set_post_type()
RETURNS TRIGGER AS $$
BEGIN
    -- Auto-detect post type if not explicitly set
    IF NEW.post_type IS NULL OR NEW.post_type = '' THEN
        IF NEW.video_url IS NOT NULL AND NEW.video_url != '' THEN
            NEW.post_type := 'video';
        ELSIF NEW.images IS NOT NULL AND jsonb_array_length(NEW.images) > 1 THEN
            NEW.post_type := 'carousel';
        ELSE
            NEW.post_type := 'single_image';
        END IF;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_set_post_type
BEFORE INSERT OR UPDATE ON posts
FOR EACH ROW
EXECUTE FUNCTION set_post_type();

-- Trigger to reset retry_count when post is re-approved
CREATE OR REPLACE FUNCTION reset_retry_on_approve()
RETURNS TRIGGER AS $$
BEGIN
    -- If status changed to 'approved', reset retry count
    IF NEW.status = 'approved' AND OLD.status != 'approved' THEN
        NEW.retry_count := 0;
        NEW.error_message := NULL;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_reset_retry_on_approve
BEFORE UPDATE ON posts
FOR EACH ROW
WHEN (OLD.status IS DISTINCT FROM NEW.status)
EXECUTE FUNCTION reset_retry_on_approve();

-- =====================================================
-- VERIFICATION QUERIES
-- =====================================================

-- Verify columns added
SELECT 
    column_name, 
    data_type, 
    is_nullable
FROM information_schema.columns
WHERE table_name = 'posts' 
  AND column_name IN ('images', 'video_url', 'post_type', 'error_message', 'retry_count')
ORDER BY column_name;

-- Count posts by type
SELECT 
    post_type,
    COUNT(*) as count,
    COUNT(*) FILTER (WHERE status = 'posted') as posted_count
FROM posts
GROUP BY post_type;

-- Check failed posts that can be retried
SELECT 
    COUNT(*) as retryable_posts
FROM posts
WHERE status = 'failed' AND retry_count < 3;

-- =====================================================
-- ROLLBACK SCRIPT (Use only if migration fails)
-- =====================================================

/*
-- To rollback this migration, execute the following:

-- Drop triggers
DROP TRIGGER IF EXISTS trigger_reset_retry_on_approve ON posts;
DROP TRIGGER IF EXISTS trigger_set_post_type ON posts;

-- Drop functions
DROP FUNCTION IF EXISTS reset_retry_on_approve();
DROP FUNCTION IF EXISTS set_post_type();
DROP FUNCTION IF EXISTS increment_post_retry(UUID);
DROP FUNCTION IF EXISTS can_retry_post(VARCHAR, INT);
DROP FUNCTION IF EXISTS get_post_image_count(JSONB);

-- Drop indexes
DROP INDEX IF EXISTS idx_posts_status_scheduled;
DROP INDEX IF EXISTS idx_posts_video;
DROP INDEX IF EXISTS idx_posts_type;
DROP INDEX IF EXISTS idx_posts_failed_retry;

-- Drop constraints
ALTER TABLE posts DROP CONSTRAINT IF EXISTS check_retry_count;
ALTER TABLE posts DROP CONSTRAINT IF EXISTS check_post_type;

-- Drop columns
ALTER TABLE posts DROP COLUMN IF EXISTS retry_count;
ALTER TABLE posts DROP COLUMN IF EXISTS error_message;
ALTER TABLE posts DROP COLUMN IF EXISTS post_type;
ALTER TABLE posts DROP COLUMN IF EXISTS video_url;
ALTER TABLE posts DROP COLUMN IF EXISTS images;
*/

-- =====================================================
-- MIGRATION COMPLETE
-- =====================================================

-- Log migration completion
DO $$
BEGIN
    RAISE NOTICE '✅ Enhanced Social Media Posting Migration Complete';
    RAISE NOTICE '📊 Summary:';
    RAISE NOTICE '   - New columns: 5 (images, video_url, post_type, error_message, retry_count)';
    RAISE NOTICE '   - Constraints: 2 (post_type, retry_count)';
    RAISE NOTICE '   - Indexes: 4 (failed_retry, type, video, status_scheduled)';
    RAISE NOTICE '   - Triggers: 2 (auto post_type, reset retry)';
    RAISE NOTICE '   - Helper functions: 4';
    RAISE NOTICE '🎯 Features:';
    RAISE NOTICE '   ✓ Multiple images support (carousel/album)';
    RAISE NOTICE '   ✓ Video posts support';
    RAISE NOTICE '   ✓ Automatic retry mechanism (max 3 attempts)';
    RAISE NOTICE '   ✓ Enhanced error tracking';
    RAISE NOTICE '   ✓ Backward compatible with existing posts';
END $$;

