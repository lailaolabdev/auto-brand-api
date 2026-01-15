-- Migration: Plan Discovery Options
-- Description: Store configurable options for the AI-guided content plan discovery flow

-- ============================================
-- PERSONAS TABLE
-- "Who are you?" - Determines the entire strategy
-- ============================================
CREATE TABLE IF NOT EXISTS plan_personas (
    id VARCHAR(50) PRIMARY KEY,
    emoji VARCHAR(10) NOT NULL,
    title VARCHAR(100) NOT NULL,
    subtitle VARCHAR(255) NOT NULL,
    description TEXT,
    example_intro TEXT, -- Example text to help user
    content_focus TEXT[], -- What content types work best for this persona
    sort_order INTEGER DEFAULT 0,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Seed initial personas
INSERT INTO plan_personas (id, emoji, title, subtitle, description, example_intro, content_focus, sort_order) VALUES
('personal_brand', '👔', 'Building My Personal Brand', 'CEO, Founder, Professional, Expert', 
 'Perfect for individuals who want to establish themselves as thought leaders in their industry',
 'I''m CEO of APPZAP, a data-driven restaurant ecosystem company',
 ARRAY['thought_leadership', 'behind_scenes', 'industry_insights', 'personal_journey'],
 1),
('product_sales', '🏪', 'Selling Products or Services', 'Shop Owner, E-commerce, Service Provider',
 'Ideal for businesses focused on promoting products and driving sales',
 'I sell handmade organic skincare products online',
 ARRAY['product_showcase', 'customer_testimonials', 'tips_tutorials', 'promotions'],
 2),
('content_creator', '🎨', 'Creating Content & Growing Audience', 'Influencer, Creator, Blogger',
 'For creators who want to grow their following and engagement',
 'I create cooking videos and share recipes',
 ARRAY['entertainment', 'tutorials', 'lifestyle', 'collaborations'],
 3),
('local_business', '🏠', 'Promoting My Local Business', 'Restaurant, Cafe, Salon, Service',
 'Perfect for local businesses wanting to attract nearby customers',
 'I own a coffee shop in downtown Vientiane',
 ARRAY['local_events', 'customer_stories', 'behind_scenes', 'special_offers'],
 4)
ON CONFLICT (id) DO UPDATE SET
    emoji = EXCLUDED.emoji,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    description = EXCLUDED.description,
    example_intro = EXCLUDED.example_intro,
    content_focus = EXCLUDED.content_focus,
    sort_order = EXCLUDED.sort_order;

-- ============================================
-- SUCCESS GOALS TABLE
-- "What would success look like for you?"
-- ============================================
CREATE TABLE IF NOT EXISTS plan_success_goals (
    id VARCHAR(50) PRIMARY KEY,
    emoji VARCHAR(10) NOT NULL,
    title VARCHAR(100) NOT NULL,
    subtitle VARCHAR(255) NOT NULL,
    description TEXT,
    recommended_frequency VARCHAR(50), -- e.g., "1_per_day", "2_per_day"
    recommended_content_mix JSONB, -- Percentage breakdown
    sort_order INTEGER DEFAULT 0,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Seed initial success goals
INSERT INTO plan_success_goals (id, emoji, title, subtitle, description, recommended_frequency, recommended_content_mix, sort_order) VALUES
('brand_awareness', '🌟', 'Everyone Knows My Name', 'Build recognition & visibility',
 'Focus on getting your name and brand in front of as many people as possible',
 '1_per_day',
 '{"brand_story": 40, "value_content": 35, "engagement": 25}',
 1),
('drive_sales', '💰', 'My Sales Go Through The Roof', 'Convert followers to customers',
 'Strategic content designed to showcase products and drive purchase decisions',
 '2_per_day',
 '{"product_showcase": 50, "testimonials": 25, "promotions": 25}',
 2),
('build_authority', '🎯', 'I''m THE Expert In My Field', 'Establish thought leadership',
 'Position yourself as the go-to expert that everyone trusts and respects',
 '1_per_day',
 '{"thought_leadership": 45, "industry_insights": 30, "case_studies": 25}',
 3),
('grow_business', '📈', 'My Business Grows Bigger', 'Scale and expand reach',
 'Content strategy focused on sustainable growth and expansion',
 '1_per_day',
 '{"success_stories": 35, "value_content": 35, "behind_scenes": 30}',
 4)
ON CONFLICT (id) DO UPDATE SET
    emoji = EXCLUDED.emoji,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    description = EXCLUDED.description,
    recommended_frequency = EXCLUDED.recommended_frequency,
    recommended_content_mix = EXCLUDED.recommended_content_mix,
    sort_order = EXCLUDED.sort_order;

-- ============================================
-- COMFORT LEVELS TABLE
-- "How comfortable are you being on camera?"
-- ============================================
CREATE TABLE IF NOT EXISTS plan_comfort_levels (
    id VARCHAR(50) PRIMARY KEY,
    emoji VARCHAR(10) NOT NULL,
    title VARCHAR(100) NOT NULL,
    subtitle VARCHAR(255) NOT NULL,
    image_style_hint TEXT, -- Hint for AI image generation
    content_style_hint TEXT, -- Hint for content strategy
    sort_order INTEGER DEFAULT 0,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Seed initial comfort levels
INSERT INTO plan_comfort_levels (id, emoji, title, subtitle, image_style_hint, content_style_hint, sort_order) VALUES
('love_camera', '😊', 'Love It! Show My Face', 'I''m comfortable appearing in content',
 'Include person in images, professional headshots, speaking poses, lifestyle shots with face visible',
 'Personal stories, talking-head style content, face-to-face testimonials',
 1),
('sometimes', '😐', 'Sometimes, Not Always', 'Mix of personal and product-focused',
 'Mix of product shots and occasional lifestyle images, silhouette shots, side profile acceptable',
 'Balance between personal insights and product/service focused content',
 2),
('behind_scenes', '😅', 'Prefer To Stay Behind The Scenes', 'Focus on my work, not me',
 'Product-only images, workspace shots, hands-only images, no face required, team shots from behind',
 'Behind-the-scenes content, product showcases, industry insights, quotes and graphics',
 3)
ON CONFLICT (id) DO UPDATE SET
    emoji = EXCLUDED.emoji,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    image_style_hint = EXCLUDED.image_style_hint,
    content_style_hint = EXCLUDED.content_style_hint,
    sort_order = EXCLUDED.sort_order;

-- ============================================
-- VISUAL STYLES TABLE
-- "Which visual style feels more like your brand?"
-- ============================================
CREATE TABLE IF NOT EXISTS plan_visual_styles (
    id VARCHAR(50) PRIMARY KEY,
    emoji VARCHAR(10) NOT NULL,
    title VARCHAR(100) NOT NULL,
    subtitle VARCHAR(255) NOT NULL,
    preview_image_url TEXT, -- Sample image to show user
    color_palette TEXT[], -- Suggested colors
    image_prompt_hints TEXT, -- Hints for AI image generation
    font_style VARCHAR(50), -- e.g., "modern", "classic", "playful"
    sort_order INTEGER DEFAULT 0,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Seed initial visual styles
INSERT INTO plan_visual_styles (id, emoji, title, subtitle, preview_image_url, color_palette, image_prompt_hints, font_style, sort_order) VALUES
('clean_professional', '✨', 'Clean & Professional', 'Minimalist, corporate, trustworthy',
 'https://images.unsplash.com/photo-1497366216548-37526070297c?w=400',
 ARRAY['#1a1a2e', '#16213e', '#0f3460', '#e94560'],
 'Clean white background, minimalist design, professional lighting, corporate aesthetic, sharp focus',
 'modern',
 1),
('bold_colorful', '🎨', 'Bold & Colorful', 'Eye-catching, energetic, playful',
 'https://images.unsplash.com/photo-1558618666-fcd25c85cd64?w=400',
 ARRAY['#ff6b6b', '#feca57', '#48dbfb', '#ff9ff3'],
 'Vibrant colors, dynamic composition, bold contrast, energetic mood, playful elements',
 'playful',
 2),
('warm_friendly', '☀️', 'Warm & Friendly', 'Approachable, cozy, authentic',
 'https://images.unsplash.com/photo-1556745757-8d76bdb6984b?w=400',
 ARRAY['#d4a574', '#c9b896', '#8d7b68', '#f5f0e8'],
 'Warm tones, natural lighting, cozy atmosphere, authentic feel, soft shadows',
 'friendly',
 3),
('dark_elegant', '🌙', 'Dark & Elegant', 'Sophisticated, luxury, premium',
 'https://images.unsplash.com/photo-1557683316-973673baf926?w=400',
 ARRAY['#0d0d0d', '#1a1a2e', '#d4af37', '#f5f5f5'],
 'Dark background, elegant lighting, premium feel, sophisticated composition, gold accents',
 'elegant',
 4)
ON CONFLICT (id) DO UPDATE SET
    emoji = EXCLUDED.emoji,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    preview_image_url = EXCLUDED.preview_image_url,
    color_palette = EXCLUDED.color_palette,
    image_prompt_hints = EXCLUDED.image_prompt_hints,
    font_style = EXCLUDED.font_style,
    sort_order = EXCLUDED.sort_order;

-- ============================================
-- POSTING SCHEDULES TABLE
-- AI-recommended posting schedules
-- ============================================
CREATE TABLE IF NOT EXISTS plan_posting_schedules (
    id VARCHAR(50) PRIMARY KEY,
    title VARCHAR(100) NOT NULL,
    posts_per_day INTEGER NOT NULL,
    posting_times TEXT[] NOT NULL,
    best_for TEXT[], -- Which personas/goals this is best for
    description TEXT,
    sort_order INTEGER DEFAULT 0,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Seed initial posting schedules
INSERT INTO plan_posting_schedules (id, title, posts_per_day, posting_times, best_for, description, sort_order) VALUES
('light', 'Light (1/day)', 1, ARRAY['19:00'],
 ARRAY['personal_brand', 'build_authority'],
 'Perfect for building thought leadership without overwhelming your audience',
 1),
('moderate', 'Moderate (2/day)', 2, ARRAY['09:00', '19:00'],
 ARRAY['product_sales', 'drive_sales'],
 'Ideal balance for product promotion - morning awareness, evening purchase intent',
 2),
('active', 'Active (3/day)', 3, ARRAY['09:00', '13:00', '19:00'],
 ARRAY['content_creator', 'brand_awareness'],
 'Maximum visibility for rapid growth and engagement',
 3)
ON CONFLICT (id) DO UPDATE SET
    title = EXCLUDED.title,
    posts_per_day = EXCLUDED.posts_per_day,
    posting_times = EXCLUDED.posting_times,
    best_for = EXCLUDED.best_for,
    description = EXCLUDED.description,
    sort_order = EXCLUDED.sort_order;

-- ============================================
-- INDEX FOR PERFORMANCE
-- ============================================
CREATE INDEX IF NOT EXISTS idx_plan_personas_active ON plan_personas(is_active, sort_order);
CREATE INDEX IF NOT EXISTS idx_plan_success_goals_active ON plan_success_goals(is_active, sort_order);
CREATE INDEX IF NOT EXISTS idx_plan_comfort_levels_active ON plan_comfort_levels(is_active, sort_order);
CREATE INDEX IF NOT EXISTS idx_plan_visual_styles_active ON plan_visual_styles(is_active, sort_order);
CREATE INDEX IF NOT EXISTS idx_plan_posting_schedules_active ON plan_posting_schedules(is_active, sort_order);

-- ============================================
-- UPDATE CONTENT_PLANS TABLE
-- Add new fields for discovery data
-- ============================================
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS persona_id VARCHAR(50);
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS user_intro TEXT;
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS success_goal_id VARCHAR(50);
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS comfort_level_id VARCHAR(50);
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS visual_style_id VARCHAR(50);
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS ai_strategy JSONB;
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS discovery_data JSONB;
