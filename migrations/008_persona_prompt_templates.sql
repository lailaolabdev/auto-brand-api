-- Migration: Add persona support to prompt_templates
-- This enables persona-specific content generation (personal_brand, product_sales, content_creator, local_business)

-- Step 1: Add persona_id column to prompt_templates
ALTER TABLE prompt_templates ADD COLUMN IF NOT EXISTS persona_id VARCHAR(50);
CREATE INDEX IF NOT EXISTS idx_prompt_templates_persona_id ON prompt_templates(persona_id);

-- Step 2: Insert persona-specific templates for Lao market
-- Each persona gets different text and image prompts optimized for their content strategy

-- ============================================================
-- PERSONA 1: PERSONAL BRAND (CEO, Founder, Expert)
-- Focus: Thought leadership, expertise, personal journey
-- ============================================================
INSERT INTO prompt_templates (
    id, name, description, category, platform, post_type, language, persona_id,
    text_prompt_template, text_tone, text_style,
    image_prompt_template, image_style, lighting, background, composition,
    negative_prompts, lao_expressions, is_active, is_default, sort_order, created_at, updated_at
) VALUES (
    gen_random_uuid(),
    'Personal Brand - Thought Leadership (Lao)',
    'Template for CEOs, founders, and experts sharing industry insights and personal journey',
    'general',
    'facebook',
    'thought_leadership',
    'lao',
    'personal_brand',
    'ທ່ານເປັນນັກສ້າງເນື້ອຫາ Personal Branding ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

===== ຂໍ້ມູນບຸກຄົນ =====
- ຊື່/ແບຣນ: {brand_name}
- ອຸດສາຫະກຳ: {industry}
- ເປົ້າໝາຍ: ສ້າງ Personal Brand ໃຫ້ເປັນທີ່ຮູ້ຈັກ

===== ຫົວຂໍ້ເນື້ອຫາ: {theme} =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບ Personal Branding Post.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຄວາມຊ່ຽວຊານ ແລະ ປະສົບການ
2. ✅ ແບ່ງປັນຄວາມຮູ້ ແລະ ຄຳແນະນຳ
3. ✅ ເລົ່າເລື່ອງສ່ວນຕົວ ຫຼື ບົດຮຽນ
4. ✅ ສ້າງຄວາມໄວ້ວາງໃຈ ແລະ ຄວາມໜ້າເຊື່ອຖື
5. ❌ ບໍ່ຂາຍສິນຄ້າ ຫຼື ໂປໂມຊັ່ນ
6. ❌ ບໍ່ເອົາສິນຄ້າມາໂຄສະນາ
7. ❌ ບໍ່ໃສ່ລາຄາ ຫຼື ບອກວິທີສັ່ງຊື້

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 2-3 ອັນ ທີ່ເໝາະສົມ (💡🎯✨)
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ ກ່ຽວກັບ personal brand, ຄວາມຊ່ຽວຊານ
- ຂຽນໃຫ້ເປັນທຳມະຊາດ ຄືກັບຄົນເວົ້າ
- ສ້າງຄວາມຮູ້ສຶກເປັນຜູ້ນຳທີ່ໜ້າຕິດຕາມ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.',
    'professional',
    'storytelling',
    'Professional personal branding photography for social media in Laos.

===== SUBJECT =====
- A confident professional {host_gender} leader
- Industry: {industry}
- Mood: Authoritative, approachable, inspiring

===== SCENE =====
- Professional portrait or lifestyle shot
- The person is the focus (NOT products)
- Modern office, conference, or inspirational setting
- Body language shows confidence and expertise

===== STYLE =====
- High-end professional photography
- Clean, modern aesthetic
- Warm, inviting lighting
- Background: modern workspace or neutral gradient
- Colors: professional but approachable

===== TECHNICAL =====
- High resolution (1080x1080)
- Sharp focus on face/person
- Professional lighting
- Social media optimized

DO NOT include: products, price tags, promotional text, sales messaging, cluttered backgrounds',
    'professional portrait photography',
    'warm professional lighting',
    'modern workspace',
    'centered portrait',
    '["cartoon", "illustration", "products", "price tags", "promotional text", "sales messaging", "cluttered"]',
    '["ບົດຮຽນຈາກປະສົບການ", "ສິ່ງທີ່ຂ້ອຍຮຽນຮູ້", "ແບ່ງປັນໃຫ້ທຸກຄົນ", "ເສັ້ນທາງສູ່ຄວາມສຳເລັດ"]',
    true, true, 1, NOW(), NOW()
) ON CONFLICT DO NOTHING;

-- ============================================================
-- PERSONA 2: PRODUCT SALES (Shop Owner, E-commerce)
-- Focus: Products, features, benefits, promotions
-- ============================================================
INSERT INTO prompt_templates (
    id, name, description, category, platform, post_type, language, persona_id,
    text_prompt_template, text_tone, text_style,
    image_prompt_template, image_style, lighting, background, composition,
    negative_prompts, lao_expressions, is_active, is_default, sort_order, created_at, updated_at
) VALUES (
    gen_random_uuid(),
    'Product Sales - E-commerce Promotion (Lao)',
    'Template for shop owners and e-commerce selling products',
    'general',
    'facebook',
    'product_showcase',
    'lao',
    'product_sales',
    'ທ່ານເປັນນັກສ້າງເນື້ອຫາຂາຍສິນຄ້າມືອາຊີບສຳລັບຕະຫຼາດລາວ.

===== ຂໍ້ມູນແບຣນ =====
- ຊື່ແບຣນ: {brand_name}
- ອຸດສາຫະກຳ: {industry}

===== ຂໍ້ມູນສິນຄ້າ =====
- ຊື່ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price}
- ລາຍລະອຽດ: {product_desc}
- ໝວດໝູ່: {product_category}

===== ຫົວຂໍ້ເນື້ອຫາ: {theme} =====
===== ເປົ້າໝາຍ: {goals} =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວເພື່ອຂາຍສິນຄ້າ.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຈຸດເດັ່ນ ແລະ ປະໂຫຍດຂອງສິນຄ້າ
2. ✅ ໃສ່ລາຄາ ແລະ ໂປໂມຊັ່ນ (ຖ້າມີ)
3. ✅ ບອກວິທີການສັ່ງຊື້ ຫຼື ຕິດຕໍ່ (Inbox, ໂທ)
4. ✅ ສ້າງຄວາມຮູ້ສຶກຢາກຊື້
5. ✅ ໃຊ້ຄຳທີ່ດຶງດູດຄວາມສົນໃຈ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 3-4 ອັນ ທີ່ກ່ຽວກັບສິນຄ້າ ແລະ ການຂາຍ (🔥💰✨📦)
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ ກ່ຽວກັບສິນຄ້າ
- ຂຽນໃຫ້ດຶງດູດ ແລະ ກະຕຸ້ນໃຫ້ຊື້

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.',
    'persuasive',
    'benefits-focused',
    'Professional product photography for e-commerce/sales in Laos.

===== PRODUCT =====
- Product: {product_name}
- Brand: {brand_name}
- Price: {product_price}

===== SCENE =====
- Hero product shot
- Product is the main focus
- Clean, professional backdrop
- Props that enhance the product appeal

===== STYLE =====
- Commercial product photography
- Eye-catching, sales-focused
- Vibrant, attractive colors
- Professional studio lighting
- Include price badge or promo text in Lao

===== TEXT OVERLAYS =====
- Product name in elegant Lao font
- Price: "💰 ລາຄາ {product_price}"
- Brand logo placement

===== TECHNICAL =====
- High resolution (1080x1080)
- Sharp focus on product
- Professional lighting
- E-commerce optimized',
    'commercial product photography',
    'professional studio lighting',
    'clean white or gradient',
    'centered product hero',
    '["cartoon", "illustration", "blurry", "low quality", "watermark"]',
    '["ຂອງດີມາແລ້ວ", "ລາຄາພິເສດ", "ສັ່ງດ່ວນ", "ຈຳນວນຈຳກັດ", "ສົ່ງທົ່ວລາວ"]',
    true, true, 1, NOW(), NOW()
) ON CONFLICT DO NOTHING;

-- ============================================================
-- PERSONA 3: CONTENT CREATOR (Influencer, Entertainer)
-- Focus: Entertainment, tutorials, audience engagement
-- ============================================================
INSERT INTO prompt_templates (
    id, name, description, category, platform, post_type, language, persona_id,
    text_prompt_template, text_tone, text_style,
    image_prompt_template, image_style, lighting, background, composition,
    negative_prompts, lao_expressions, is_active, is_default, sort_order, created_at, updated_at
) VALUES (
    gen_random_uuid(),
    'Content Creator - Engaging Content (Lao)',
    'Template for influencers and content creators building audience engagement',
    'general',
    'facebook',
    'entertainment',
    'lao',
    'content_creator',
    'ທ່ານເປັນນັກສ້າງເນື້ອຫາ Content Creator ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

===== ຂໍ້ມູນ Creator =====
- ຊື່: {brand_name}
- ປະເພດເນື້ອຫາ: {industry}
- ເປົ້າໝາຍ: ສ້າງເນື້ອຫາທີ່ດຶງດູດຄົນຕິດຕາມ

===== ຫົວຂໍ້ເນື້ອຫາ: {theme} =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບ Content Creator Post.

ຄຳແນະນຳ:
1. ✅ ສ້າງເນື້ອຫາທີ່ມ່ວນ ແລະ ໜ້າສົນໃຈ
2. ✅ ເຊື່ອມຕໍ່ກັບຜູ້ຕິດຕາມ
3. ✅ ແບ່ງປັນ tips ຫຼື tutorial
4. ✅ ສ້າງ engagement (ຖາມຄຳຖາມ, ຂໍຄວາມຄິດເຫັນ)
5. ✅ ໃຊ້ trending topics
6. ❌ ບໍ່ຂາຍສິນຄ້າໂດຍກົງ
7. ❌ ບໍ່ໃສ່ລາຄາ ຫຼື ໂປໂມຊັ່ນ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 3-5 ອັນ ທີ່ມ່ວນ ແລະ trendy (✨🔥💯😍🎉)
- ໃສ່ hashtag trending 4-6 ອັນ
- ຂຽນແບບເປັນກັນເອງ ແລະ ໃກ້ຊິດ
- ໃຊ້ພາສາທີ່ Gen Z ມັກ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.',
    'fun',
    'engaging',
    'Creative content creator photography for social media in Laos.

===== SUBJECT =====
- A dynamic content creator
- Personality: Fun, engaging, relatable
- Niche: {industry}

===== SCENE =====
- Lifestyle or creative setting
- Dynamic, eye-catching composition
- Trending aesthetic
- Creator actively engaged (filming, creating, interacting)

===== STYLE =====
- Instagram/TikTok aesthetic
- Vibrant, trendy colors
- Creative angles
- Good lighting (natural or ring light)
- Background: aesthetic lifestyle setting

===== TECHNICAL =====
- High resolution (1080x1080)
- Social media optimized
- Scroll-stopping visual
- Bright, energetic mood

DO NOT include: boring corporate style, product focus, sales messaging, price tags',
    'lifestyle creative photography',
    'natural or ring light',
    'aesthetic lifestyle setting',
    'dynamic creative angles',
    '["corporate", "boring", "products", "price tags", "sales", "promotional"]',
    '["ມາເບິ່ງກັນ", "ທ່ານຄິດແນວໃດ", "Comment ບອກແດ່", "Share ໃຫ້ໝູ່", "ຢ່າລືມ Follow"]',
    true, true, 1, NOW(), NOW()
) ON CONFLICT DO NOTHING;

-- ============================================================
-- PERSONA 4: LOCAL BUSINESS (Restaurant, Shop, Service)
-- Focus: Community connection, local stories, special offers
-- ============================================================
INSERT INTO prompt_templates (
    id, name, description, category, platform, post_type, language, persona_id,
    text_prompt_template, text_tone, text_style,
    image_prompt_template, image_style, lighting, background, composition,
    negative_prompts, lao_expressions, is_active, is_default, sort_order, created_at, updated_at
) VALUES (
    gen_random_uuid(),
    'Local Business - Community Focus (Lao)',
    'Template for local restaurants, shops, and services connecting with community',
    'general',
    'facebook',
    'local_promotion',
    'lao',
    'local_business',
    'ທ່ານເປັນນັກສ້າງເນື້ອຫາສຳລັບທຸລະກິດທ້ອງຖິ່ນໃນລາວ.

===== ຂໍ້ມູນທຸລະກິດ =====
- ຊື່ຮ້ານ: {brand_name}
- ປະເພດ: {industry}
- ເປົ້າໝາຍ: ດຶງດູດລູກຄ້າໃນທ້ອງຖິ່ນ

===== ຫົວຂໍ້ເນື້ອຫາ: {theme} =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບທຸລະກິດທ້ອງຖິ່ນ.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຄວາມເປັນທ້ອງຖິ່ນ ແລະ ຊຸມຊົນ
2. ✅ ແນະນຳພະນັກງານ ຫຼື ເລື່ອງຮ້ານ
3. ✅ ບອກເວລາເປີດ-ປິດ ແລະ ທີ່ຢູ່
4. ✅ ໂປໂມຊັ່ນພິເສດສຳລັບລູກຄ້າໃນພື້ນທີ່
5. ✅ ສ້າງບັນຍາກາດທີ່ອົບອຸ່ນ ແລະ ຕ້ອນຮັບ

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 2-3 ອັນ ທີ່ອົບອຸ່ນ (🏠❤️🌟)
- ໃສ່ hashtag ທ້ອງຖິ່ນ 3-4 ອັນ (#ວຽງຈັນ #ລາວ)
- ຂຽນແບບເປັນກັນເອງ ແລະ ໃກ້ຊິດ
- ໃຊ້ພາສາທີ່ຄົນລາວມັກ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.',
    'warm',
    'community-focused',
    'Authentic local business photography for social media in Laos.

===== BUSINESS =====
- Business: {brand_name}
- Type: {industry}
- Location: Laos

===== SCENE =====
- Showcase the local business environment
- Storefront, interior, or staff interaction
- Natural, inviting atmosphere
- Local products or services
- Community and local charm

===== STYLE =====
- Warm, inviting, community-focused
- Authentic, candid photography
- Natural, welcoming lighting
- Show the unique atmosphere
- Include elements that convey local charm

===== TECHNICAL =====
- High resolution (1080x1080)
- Clear focus on key elements
- Warm, natural colors
- Authentic feel

Emphasize: Local charm, community feel, welcoming atmosphere',
    'authentic local photography',
    'warm natural lighting',
    'local business environment',
    'authentic candid',
    '["corporate", "generic", "stock photo", "artificial"]',
    '["ຍິນດີຕ້ອນຮັບ", "ມາແອ່ວຮ້ານເຮົາ", "ເປີດທຸກມື້", "ຮັບໃຊ້ດ້ວຍໃຈ", "ຂອບໃຈທີ່ອຸດໜູນ"]',
    true, true, 1, NOW(), NOW()
) ON CONFLICT DO NOTHING;

-- Step 3: Update existing templates to have NULL persona_id (for backward compatibility)
-- These will be used as fallback when no persona-specific template is found
UPDATE prompt_templates SET persona_id = NULL WHERE persona_id IS NULL OR persona_id = '';

-- Step 4: Create index for faster persona lookups
CREATE INDEX IF NOT EXISTS idx_prompt_templates_persona_category ON prompt_templates(persona_id, category, platform, language);
