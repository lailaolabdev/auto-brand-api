-- Migration 009: Add reference_images to post_conversations
-- Purpose: Store reference images that users provide during chat-based content regeneration
-- These images are used as visual guidance for AI image generation

-- Add reference_images column (JSONB array of image URLs)
ALTER TABLE post_conversations 
ADD COLUMN IF NOT EXISTS reference_images JSONB DEFAULT NULL;

-- Add comment for documentation
COMMENT ON COLUMN post_conversations.reference_images IS 'Array of reference image URLs provided by user for AI guidance during regeneration';

-- Create index for queries that filter by reference images existence
CREATE INDEX IF NOT EXISTS idx_post_conversations_has_ref_images 
ON post_conversations ((reference_images IS NOT NULL));
