-- Migration: Two-Step Persona Selection (World Standard)
-- Description: Restructure personas to follow the world-standard 2-step selection:
--   Step 1: Personal vs Business
--   Step 2 (if Business): B2B/Tech, E-commerce, Local Business

-- ============================================
-- STEP 1: ADD NEW COLUMNS TO plan_personas
-- ============================================
ALTER TABLE plan_personas ADD COLUMN IF NOT EXISTS persona_type VARCHAR(20) DEFAULT 'business';
ALTER TABLE plan_personas ADD COLUMN IF NOT EXISTS parent_id VARCHAR(50);
ALTER TABLE plan_personas ADD COLUMN IF NOT EXISTS is_top_level BOOLEAN DEFAULT false;
ALTER TABLE plan_personas ADD COLUMN IF NOT EXISTS icon_url TEXT;

-- Create index for hierarchical queries
CREATE INDEX IF NOT EXISTS idx_plan_personas_parent ON plan_personas(parent_id);
CREATE INDEX IF NOT EXISTS idx_plan_personas_type ON plan_personas(persona_type, is_top_level);

-- ============================================
-- STEP 2: INSERT TOP-LEVEL PERSONAS (Step 1 choices)
-- ============================================
-- These are the 2 main categories users choose first

INSERT INTO plan_personas (id, emoji, title, subtitle, description, example_intro, content_focus, sort_order, is_active, persona_type, is_top_level)
VALUES 
-- PERSONAL: Individual-focused content (you are the brand)
('personal', '👤', 'Personal', 'I am the face of my brand', 
 'Content focuses on YOU as an individual - your expertise, journey, personality. Your face and story are the brand.',
 'I share my expertise and personal journey',
 ARRAY['thought_leadership', 'personal_journey', 'expertise', 'lifestyle'],
 1, true, 'personal', true),

-- BUSINESS: Company/brand-focused content (company is the brand)
('business', '🏢', 'Business', 'My company/brand is the focus',
 'Content focuses on your COMPANY - products, services, brand identity. The business is the star, not necessarily you.',
 'Our company provides value through products and services',
 ARRAY['brand_awareness', 'products', 'services', 'company_culture'],
 2, true, 'business', true)

ON CONFLICT (id) DO UPDATE SET
    emoji = EXCLUDED.emoji,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    description = EXCLUDED.description,
    example_intro = EXCLUDED.example_intro,
    content_focus = EXCLUDED.content_focus,
    sort_order = EXCLUDED.sort_order,
    persona_type = EXCLUDED.persona_type,
    is_top_level = EXCLUDED.is_top_level;

-- ============================================
-- STEP 3: UPDATE EXISTING PERSONAS (Sub-categories)
-- ============================================

-- Personal Brand stays as sub-option under "Personal"
UPDATE plan_personas 
SET parent_id = 'personal', 
    persona_type = 'personal',
    is_top_level = false,
    title = 'Expert & Thought Leader',
    subtitle = 'CEO, Founder, Professional, Expert',
    sort_order = 1
WHERE id = 'personal_brand';

-- Content Creator moves under "Personal" (individual-focused)
UPDATE plan_personas 
SET parent_id = 'personal', 
    persona_type = 'personal',
    is_top_level = false,
    title = 'Content Creator',
    subtitle = 'Influencer, Creator, Blogger',
    sort_order = 2
WHERE id = 'content_creator';

-- ============================================
-- STEP 4: INSERT NEW BUSINESS BRAND PERSONA
-- ============================================
-- This is the NEW category for B2B/Tech companies like APPZAP

INSERT INTO plan_personas (id, emoji, title, subtitle, description, example_intro, content_focus, sort_order, is_active, persona_type, is_top_level, parent_id)
VALUES 
('business_brand', '🏢', 'Business Brand', 'B2B, Tech Company, Startup, Corporate',
 'Perfect for companies that want to build their BRAND identity. Content features your logo, brand story, customer success stories, and company culture - not necessarily a specific person.',
 'APPZAP is a data-driven restaurant ecosystem company providing POS, market platform, and supply chain solutions',
 ARRAY['brand_awareness', 'customer_stories', 'industry_insights', 'company_culture', 'product_updates'],
 1, true, 'business', false, 'business')
ON CONFLICT (id) DO UPDATE SET
    emoji = EXCLUDED.emoji,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    description = EXCLUDED.description,
    example_intro = EXCLUDED.example_intro,
    content_focus = EXCLUDED.content_focus,
    sort_order = EXCLUDED.sort_order,
    persona_type = EXCLUDED.persona_type,
    is_top_level = EXCLUDED.is_top_level,
    parent_id = EXCLUDED.parent_id;

-- Product Sales becomes sub-option under "Business"
UPDATE plan_personas 
SET parent_id = 'business', 
    persona_type = 'business',
    is_top_level = false,
    title = 'E-commerce & Retail',
    subtitle = 'Online Shop, Product Sales, Retail',
    emoji = '🛒',
    sort_order = 2
WHERE id = 'product_sales';

-- Local Business stays as sub-option under "Business"
UPDATE plan_personas 
SET parent_id = 'business', 
    persona_type = 'business',
    is_top_level = false,
    title = 'Local Business',
    subtitle = 'Restaurant, Cafe, Salon, Service',
    sort_order = 3
WHERE id = 'local_business';

-- ============================================
-- STEP 5: ADD AI PROMPT TEMPLATE FOR BUSINESS_BRAND
-- ============================================
INSERT INTO prompt_templates (
    id, name, description, category, platform, post_type, language, persona_id,
    text_prompt_template, text_tone, text_style,
    image_prompt_template, image_style, lighting, background, composition,
    negative_prompts, lao_expressions, is_active, is_default, sort_order, created_at, updated_at
) VALUES (
    gen_random_uuid(),
    'Business Brand - Company Focus (Lao)',
    'Template for B2B companies, tech startups, and corporate brands building brand awareness',
    'general',
    'facebook',
    'brand_awareness',
    'lao',
    'business_brand',
    'ທ່ານເປັນນັກສ້າງເນື້ອຫາ Brand Building ມືອາຊີບສຳລັບທຸລະກິດໃນລາວ.

===== ຂໍ້ມູນບໍລິສັດ =====
- ຊື່ບໍລິສັດ/ແບຣນ: {brand_name}
- ອຸດສາຫະກຳ: {industry}
- ຄຳອະທິບາຍ: {brand_description}
- ເປົ້າໝາຍ: ສ້າງ Brand Awareness ແລະ ຄວາມໜ້າເຊື່ອຖື

===== ຫົວຂໍ້ເນື້ອຫາ: {theme} =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບ Business Brand Post.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນເລື່ອງຂອງບໍລິສັດ, ພາລະກິດ, ແລະ ຄຸນຄ່າ
2. ✅ ແບ່ງປັນຄວາມສຳເລັດຂອງລູກຄ້າ ແລະ case studies
3. ✅ ໃຫ້ຄວາມຮູ້ກ່ຽວກັບອຸດສາຫະກຳ
4. ✅ ສະແດງວັດທະນະທຳບໍລິສັດ ແລະ ທີມງານ
5. ✅ ໃຊ້ logo ແລະ branding ຢ່າງສະໝ່ຳສະເໝີ
6. ❌ ບໍ່ເນັ້ນຄົນໃດຄົນໜຶ່ງເປັນພິເສດ
7. ❌ ບໍ່ຂາຍສິນຄ້າໂດຍກົງ (ສ້າງ awareness ກ່ອນ)

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 2-3 ອັນ ທີ່ເປັນທາງການ ແຕ່ເປັນມິດ (🚀💡✨)
- ໃສ່ hashtag ກ່ຽວກັບ brand ແລະ ອຸດສາຫະກຳ 3-5 ອັນ
- ຂຽນໃນນາມບໍລິສັດ "ພວກເຮົາ" ບໍ່ແມ່ນ "ຂ້ອຍ"
- ສ້າງຄວາມຮູ້ສຶກເປັນບໍລິສັດທີ່ໜ້າເຊື່ອຖື ແລະ ມືອາຊີບ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.',
    'professional',
    'brand-focused',
    'Professional business brand photography for social media in Laos.

===== BRAND =====
- Company: {brand_name}
- Industry: {industry}
- Type: B2B/Corporate/Tech

===== SCENE =====
- Brand-focused imagery (NOT person-focused)
- Company logo prominently featured
- Professional business setting
- Clean, modern, corporate aesthetic
- Products/services in context (not as hero shot)

===== STYLE =====
- Corporate brand photography
- Clean, professional, trustworthy
- Brand colors incorporated
- Logo placement natural but visible
- Modern business aesthetic

===== COMPOSITION =====
- Brand identity front and center
- Team shots (not individual focus)
- Office/workspace environment
- Customer interaction scenes
- Behind-the-scenes of operations

===== TECHNICAL =====
- High resolution (1080x1080)
- Brand-consistent colors
- Professional lighting
- Clean, uncluttered

Emphasize: Brand identity, professionalism, trustworthiness, company culture
DO NOT include: Individual person as main focus, direct sales messaging, price tags',
    'corporate brand photography',
    'professional studio lighting',
    'modern business environment',
    'brand-centered composition',
    '["individual person focus", "selfie", "personal brand style", "direct sales", "price tags", "promotional text"]',
    '["ພວກເຮົາຊ່ວຍໃຫ້", "ບໍລິສັດຂອງພວກເຮົາ", "ລູກຄ້າຂອງເຮົາ", "ພາລະກິດຂອງເຮົາ", "ຮ່ວມກັນສ້າງ"]',
    true, true, 1, NOW(), NOW()
) ON CONFLICT DO NOTHING;

-- ============================================
-- STEP 6: CREATE VIEW FOR EASY QUERYING
-- ============================================
CREATE OR REPLACE VIEW v_personas_hierarchy AS
SELECT 
    p.id,
    p.emoji,
    p.title,
    p.subtitle,
    p.description,
    p.example_intro,
    p.content_focus,
    p.sort_order,
    p.is_active,
    p.persona_type,
    p.is_top_level,
    p.parent_id,
    parent.title as parent_title,
    parent.emoji as parent_emoji
FROM plan_personas p
LEFT JOIN plan_personas parent ON p.parent_id = parent.id
WHERE p.is_active = true
ORDER BY p.is_top_level DESC, p.parent_id NULLS FIRST, p.sort_order;

-- ============================================
-- STEP 7: UPDATE content_plans TABLE
-- ============================================
-- Add column to store both top-level and specific persona
ALTER TABLE content_plans ADD COLUMN IF NOT EXISTS persona_type VARCHAR(20);
