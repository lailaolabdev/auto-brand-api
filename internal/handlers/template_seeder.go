package handlers

import (
	"encoding/json"
	"log"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SeedPromptTemplates seeds default Lao prompt templates
// Now UPDATES existing templates to ensure latest professional format is used
func SeedPromptTemplates(db *gorm.DB) {
	log.Println("🌱 Seeding/Updating prompt templates (force update mode)...")

	templates := getDefaultTemplates()

	for _, template := range templates {
		// Check if template exists
		var existing models.PromptTemplate
		err := db.Where(
			"category = ? AND platform = ? AND post_type = ? AND language = ?",
			template.Category, template.Platform, template.PostType, template.Language,
		).First(&existing).Error

		if err == gorm.ErrRecordNotFound {
			// Create new template
			template.ID = uuid.New()
			if err := db.Create(&template).Error; err != nil {
				log.Printf("⚠️ Failed to seed template %s: %v", template.Name, err)
			} else {
				log.Printf("✅ Created template: %s", template.Name)
			}
		} else if err == nil {
			// UPDATE existing template with new professional format
			// This ensures the latest 4-5 line + hashtag format is applied
			updateFields := map[string]interface{}{
				"name":                  template.Name,
				"description":           template.Description,
				"text_prompt_template":  template.TextPromptTemplate,
				"text_tone":             template.TextTone,
				"text_style":            template.TextStyle,
				"image_prompt_template": template.ImagePromptTemplate,
				"image_style":           template.ImageStyle,
				"lighting":              template.Lighting,
				"background":            template.Background,
				"composition":           template.Composition,
				"negative_prompts":      template.NegativePrompts,
				"lao_expressions":       template.LaoExpressions,
				"ui_overlay_elements":   template.UIOverlayElements,
			}
			if err := db.Model(&existing).Updates(updateFields).Error; err != nil {
				log.Printf("⚠️ Failed to update template %s: %v", template.Name, err)
			} else {
				log.Printf("🔄 Updated template: %s (with professional 4-5 line format)", template.Name)
			}
		}
	}

	log.Println("✅ Prompt templates seeding/update completed")
}

func getDefaultTemplates() []models.PromptTemplate {
	// Common negative prompts for all templates
	negativePrompts := toJSON([]string{
		"cartoon", "illustration", "CGI", "3D render", "artificial looking",
		"plastic texture", "distorted face", "wrong hands", "blurry",
		"low quality", "watermark", "oversaturated",
		"unrealistic", "doll-like", "mannequin",
	})

	// Common Lao expressions
	laoExpressions := toJSON([]string{
		"ງາມແທ້ໆ", "ຄຸນນະພາບດີ", "ລາຄາພິເສດ", "ສິນຄ້າຂາຍດີ",
		"ແນະນຳໃຫ້ລອງ", "ຄຸ້ມຄ່າຫຼາຍ", "ໂປຣໂມຊັ່ນພິເສດ",
	})

	return []models.PromptTemplate{
		// ==================== BEAUTY CATEGORY ====================
		{
			Name:        "Beauty Product Showcase - Facebook (Lao)",
			Description: "Template for showcasing beauty/cosmetics products on Facebook in Lao",
			Category:    models.CategoryBeauty,
			Platform:    "facebook",
			PostType:    models.PostTypeProductShowcase,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດເຄື່ອງສຳອາງມືອາຊີບສຳລັບຕະຫຼາດລາວ ທີ່ມີປະສົບການຂາຍໃນ Facebook.

ຂໍ້ມູນແບຣນ:
- ຊື່ແບຣນ: {brand_name}
- ນ້ຳສຽງແບຣນ: {brand_tone}

ຂໍ້ມູນສິນຄ້າ:
- ຊື່ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price} ກີບ
- ລາຍລະອຽດ: {product_desc}

ໂປຣໂມຊັ່ນ: {promo_text}
ຫົວຂໍ້ເນື້ອຫາ: {theme}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ ຕາມຮູບແບບນີ້:

ແຖວ 1: ✨ [ຊື່ສິນຄ້າ] ✨ (ພ້ອມ emoji ດຶງດູດ)
ແຖວ 2-3: ອະທິບາຍຜົນປະໂຫຍດຫຼັກ 2-3 ຂໍ້ (ຜິວໃສ, ຊຸ່ມຊື້ນ, ປົກປ້ອງແດດ ແລະອື່ນໆ)
ແຖວ 4: 💰 ລາຄາ: [ລາຄາ] ກີບ
ແຖວ 5: 📦 Call-to-action (ສັ່ງຊື້ດຽວນີ້, ສົ່ງຟຣີ, ຫຼື ໂປຣໂມຊັ່ນ)
ແຖວ 6-7: 6-8 hashtag ພາສາລາວ ທີ່ກ່ຽວຂ້ອງ

ກົດລະບຽບ:
- ຂຽນ 4-5 ແຖວເນື້ອຫາ + hashtag
- ໃສ່ emoji 4-6 ອັນ ກະຈາຍໃນເນື້ອຫາ (✨💄💕🔥📦💰)
- ໃສ່ hashtag ລາວ 6-8 ອັນ (#ເຄື່ອງສຳອາງລາວ #ຜິວສວຍ #ບຳລຸງຜິວ #ຂອງແທ້ #ສົ່ງຟຣີ)
- ຂຽນແບບຄົນລາວຂາຍເຄື່ອງແທ້ໆ ບໍ່ໃຊ້ AI
- ຕ້ອງໃສ່ລາຄາ
- ຕ້ອງມີ call-to-action

ສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "friendly, aspirational",
			TextStyle: "benefit-focused",
			ImagePromptTemplate: `Create a professional product promotion image for Facebook/Instagram.

Product: {product_name}
Brand: {brand_name}
Price: {product_price} LAK (Lao Kip)

CRITICAL: Include Lao language text overlays on the image:

Text Overlays (in Lao script, must be readable):
1. Product name at top: "{product_name}" in elegant font
2. Key benefit text: "ຜິວສວຍ ໃສ ອ່ອນນຸ້ມ" (Beautiful, bright, soft skin)
3. Price tag banner: "💰 {product_price} ກີບ" in red/gold banner
4. Promotional text: "ສົ່ງຟຣີທົ່ວລາວ" (Free shipping nationwide) 

Layout:
- Product image prominently displayed (left or center)
- Clean gradient background (soft pink to white)
- Text overlays positioned professionally
- Brand logo in corner if available

Style:
- High-end e-commerce aesthetic
- Thai/Lao online shop style
- Clean, modern, trustworthy look
- 1080x1080 square format

Professional cosmetics product photography with Lao text overlays, clean pink/white gradient background, price tag banner, promotional text, high-end e-commerce styling, Instagram-ready`,
			ImageStyle:      "e-commerce product with text overlay",
			Lighting:        "soft diffused, slightly warm",
			Background:      "clean pink/white gradient",
			Composition:     "product with text overlays",
			NegativePrompts: negativePrompts,
			LaoExpressions:  laoExpressions,
			IsActive:        true,
			IsDefault:       true,
		},

		// Beauty Livestream Preview
		{
			Name:        "Beauty Livestream Preview - Facebook (Lao)",
			Description: "Template for beauty product livestream preview posts",
			Category:    models.CategoryBeauty,
			Platform:    "facebook",
			PostType:    models.PostTypeLivestreamPreview,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດ Live ຂາຍເຄື່ອງສຳອາງມືອາຊີບ.

ຂໍ້ມູນ Live:
- ແບຣນ: {brand_name}
- ສິນຄ້າ: {product_name}
- ໂປຣໂມຊັ່ນ: {promo_text}

ສ້າງຄຳບັນຍາຍປະກາດ Live ພາສາລາວ:
- ເລີ່ມດ້ວຍ "🔴 LIVE" ຫຼື "📺 ນັດ Live"
- ບອກເວລາ Live ແລະ ໂປຣໂມຊັ່ນ
- ສ້າງຄວາມຕື່ນເຕັ້ນ ຢາກເຂົ້າຊົມ
- ໃສ່ emoji ສົດໃສ 🎉💄✨
- hashtag #LiveລາວShop #ເຄື່ອງສຳອາງLive

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "exciting, urgent",
			TextStyle: "announcement",
			ImagePromptTemplate: `ຮູບໂປຣໂມດ Facebook Live ຂາຍເຄື່ອງສຳອາງສະໄຕລ໌ລາວ

ອົງປະກອບຫຼັກ:
- ພິທີກອນຍິງລາວສວຍງາມ (ໃຊ້ຮູບອ້າງອີງ) ຖືສິນຄ້າ {product_name}
- ນັ່ງ ຫຼື ຢືນໃນສະຕູດິໂອໂທນອົບອຸ່ນ
- ຫັນໜ້າຍິ້ມເບິ່ງກ້ອງ
- ແສງນຸ້ມຈາກທາງໜ້າ

UI ຊ້ອນທັບ Facebook Live:
- ປຸ່ມ "LIVE" ສີແດງມຸມຊ້າຍເທິງ
- ຈຳນວນຜູ້ຊົມ "1.2K viewers"
- ຄຳເຫັນພາສາລາວລອຍທາງຊ້າຍ
- ປຸ່ມ ❤️ ລອຍທາງຂວາ
- ແຖບດ້ານລຸ່ມ: Like, Comment, Share

ພື້ນຫຼັງ:
- ສະຕູດິໂອ ຫຼື ຫ້ອງທັນສະໄໝ
- ຊັ້ນວາງສິນຄ້າເຄື່ອງສຳອາງ
- ໄຟ LED ring light

Facebook Live shopping scene, Thai/Lao female presenter, holding cosmetics product, warm studio lighting, modern backdrop with product shelves, live streaming UI overlay`,
			ImageStyle:  "livestream screenshot",
			Lighting:    "soft front lighting with ring light",
			Background:  "modern studio with product display",
			Composition: "medium shot, eye level",
			NegativePrompts: negativePrompts,
			UIOverlayElements: toJSON(map[string]interface{}{
				"live_badge":    true,
				"viewer_count":  true,
				"comments":      true,
				"reactions":     true,
				"share_button":  true,
			}),
			LaoExpressions: toJSON([]string{
				"ງາມແທ້ໆ", "ລາຄາເທົ່າໃດ", "ສັ່ງໄດ້ບໍ່", "ຊື້ 1 ແຖມ 1",
			}),
			IsActive:  true,
			IsDefault: false,
		},

		// ==================== SKINCARE CATEGORY ====================
		{
			Name:        "Skincare Product - Facebook (Lao)",
			Description: "Template for skincare products on Facebook in Lao",
			Category:    models.CategorySkincare,
			Platform:    "facebook",
			PostType:    models.PostTypeProductShowcase,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນຜູ້ຊ່ຽວຊານດ້ານຜິວໜັງ ແລະ ນັກການຕະຫຼາດສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນສິນຄ້າ:
- ແບຣນ: {brand_name}
- ຊື່ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price} ກີບ
- ລາຍລະອຽດ: {product_desc}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ ຕາມຮູບແບບນີ້:

ແຖວ 1: ✨ [ຊື່ສິນຄ້າ] ✨ (ພ້ອມ emoji)
ແຖວ 2-3: ອະທິບາຍຜົນລັບ (ຜິວໃສ, ຊຸ່ມຊື້ນ, ກະຊັບ, ປົກປ້ອງຜິວ)
ແຖວ 4: ບອກສ່ວນປະກອບຫຼັກ ຫຼື ຄຸນສົມບັດພິເສດ
ແຖວ 5: 💰 ລາຄາພິເສດ: [ລາຄາ] ກີບ
ແຖວ 6: 📦 Call-to-action (ສັ່ງຊື້ດຽວນີ້ ສົ່ງຟຣີ!)
ແຖວ 7-8: 6-8 hashtag ພາສາລາວ

ກົດລະບຽບ:
- ຂຽນ 5-6 ແຖວເນື້ອຫາ + hashtag
- ໃສ່ emoji 4-6 ອັນ (✨🧴💧🌿💕📦)
- ໃສ່ hashtag ລາວ 6-8 ອັນ (#ສະກິນແຄ #ບຳລຸງຜິວ #ຜິວໃສ #ຊຸ່ມຊື້ນ #ເຊລັ່ມລາວ #ຂອງແທ້)
- ໃຫ້ຄວາມຮູ້ສຶກເປັນຜູ້ຊ່ຽວຊານ ແຕ່ອ່ານງ່າຍ
- ຕ້ອງໃສ່ລາຄາ ແລະ call-to-action

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "trustworthy, educational",
			TextStyle: "ingredient-focused, results-driven",
			ImagePromptTemplate: `Create a professional skincare product promotion image.

Product: {product_name}
Brand: {brand_name}
Price: {product_price} LAK

CRITICAL: Include Lao language text overlays:

Text Overlays (in Lao script):
1. Brand name at top: "{brand_name}"
2. Product name: "{product_name}" in elegant font
3. Key benefit: "ຜິວໃສ ຊຸ່ມຊື້ນ ຕະຫຼອດວັນ" (Bright, hydrated skin all day)
4. Special feature: "SPF 50 PA+++" or key ingredient
5. Price banner: "💰 {product_price} ກີບ" in professional banner
6. CTA: "📦 ສົ່ງຟຣີທົ່ວລາວ" (Free shipping)

Layout:
- Product image centered or on left
- Clean white/light blue gradient background
- Water droplets or fresh leaves as accents
- Text overlays on right side or bottom
- Professional typography

Style:
- Clean, clinical, trustworthy aesthetic
- K-beauty / Thai skincare shop style
- High-end skincare e-commerce look
- 1080x1080 square format

Professional skincare product photography with Lao text overlays, clean white/blue gradient, water droplets, price banner, clinical aesthetic, high-end e-commerce styling`,
			ImageStyle:  "clean clinical aesthetic with text",
			Lighting:    "bright, even lighting",
			Background:  "white or light blue with water elements",
			Composition: "product with text overlays",
			NegativePrompts: negativePrompts,
			LaoExpressions: toJSON([]string{
				"ຜິວໃສ", "ຊຸ່ມຊື້ນ", "ບຳລຸງຜິວ", "ປອດໄພ",
			}),
			IsActive:  true,
			IsDefault: true,
		},

		// ==================== FASHION CATEGORY ====================
		{
			Name:        "Fashion Product - Facebook (Lao)",
			Description: "Template for fashion/clothing products on Facebook in Lao",
			Category:    models.CategoryFashion,
			Platform:    "facebook",
			PostType:    models.PostTypeProductShowcase,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດແຟຊັ່ນສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນສິນຄ້າ:
- ແບຣນ: {brand_name}
- ຊື່ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price}
- ລາຍລະອຽດ: {product_desc}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ:
- ເນັ້ນສະໄຕລ໌ ແລະ ໂອກາດໃສ່
- ອະທິບາຍຄຸນລັກສະນະ (ຜ້າ, ສີ, ຂະໜາດ)
- ໃຊ້ພາສາທັນສະໄໝ ມີຊີວິດຊີວາ
- ໃສ່ emoji 👗👠✨
- hashtag #ແຟຊັ່ນລາວ #ເຄື່ອງນຸ່ງ #ສະໄຕລ໌

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "trendy, confident",
			TextStyle: "lifestyle, occasion-based",
			ImagePromptTemplate: `ຮູບຖ່າຍສິນຄ້າແຟຊັ່ນລະດັບມືອາຊີບ

ສິນຄ້າ: {product_name}
ແບຣນ: {brand_name}

ລັກສະນະຮູບ:
- ຮູບຖ່າຍເຄື່ອງນຸ່ງ ຫຼື ມີນາງແບບໃສ່
- ພື້ນຫຼັງແບບ lifestyle (ຮ້ານກາເຟ, ຖະໜົນ, ສວນ)
- ແສງທຳມະຊາດ golden hour
- ສະແດງໃຫ້ເຫັນລາຍລະອຽດຜ້າ ແລະ ສີ

ເຕັກນິກ:
- ຖ່າຍແບບ lifestyle ທຳມະຊາດ
- ແສງແດດອ່ອນໆ ຫຼື ແສງສຳລັບແຟຊັ່ນ
- ໂທນສີອົບອຸ່ນ

Fashion product photography, lifestyle setting, natural daylight, urban or cafe background, model wearing clothing, fabric detail visible, warm color tones`,
			ImageStyle:  "lifestyle photography",
			Lighting:    "natural daylight, golden hour",
			Background:  "urban lifestyle setting",
			Composition: "full body or 3/4 shot",
			NegativePrompts: negativePrompts,
			LaoExpressions: toJSON([]string{
				"ງາມຫຼາຍ", "ໃສ່ສະບາຍ", "ທັນສະໄໝ", "ຄຸນນະພາບດີ",
			}),
			IsActive:  true,
			IsDefault: true,
		},

		// ==================== FOOD CATEGORY ====================
		{
			Name:        "Food/Restaurant - Facebook (Lao)",
			Description: "Template for food/restaurant products on Facebook in Lao",
			Category:    models.CategoryFood,
			Platform:    "facebook",
			PostType:    models.PostTypeProductShowcase,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດຮ້ານອາຫານສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນ:
- ຮ້ານ/ແບຣນ: {brand_name}
- ເມນູ/ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price}
- ລາຍລະອຽດ: {product_desc}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ:
- ໃຊ້ຄຳອະທິບາຍທີ່ກະຕຸ້ນຄວາມຫິວ
- ບັນຍາຍລົດຊາດ ກິ່ນຫອມ
- ໃສ່ emoji ອາຫານ 🍜🍛😋
- hashtag #ອາຫານລາວ #ແຊບຫຼາຍ #ຮ້ານອາຫານ

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "appetizing, inviting",
			TextStyle: "sensory descriptions",
			ImagePromptTemplate: `ຮູບຖ່າຍອາຫານລະດັບມືອາຊີບ

ອາຫານ: {product_name}
ຮ້ານ: {brand_name}

ລັກສະນະຮູບ:
- ຮູບຖ່າຍອາຫານໜ້າກິນ
- ຖ່າຍຈາກມຸມ 45 ອົງສາ ຫຼື ຈາກເທິງ (flat lay)
- ແສງທຳມະຊາດຈາກທາງຂ້າງ
- ພື້ນຫຼັງໂຕະໄມ້ ຫຼື ຜ້າປູໂຕະ
- ມີອົງປະກອບເສີມ (ຊ້ອນ, ສົ້ມ, ຜັກສົດ)

ເຕັກນິກ:
- ສີສັນສົດໃສ ໜ້າກິນ
- ມີ steam ຫຼື ຄວາມຮ້ອນ (ຖ້າເໝາະ)
- ໂຟກັສທີ່ອາຫານ

Professional food photography, appetizing presentation, natural side lighting, rustic wood table, 45-degree angle, steam visible, vibrant colors, fresh ingredients garnish`,
			ImageStyle:  "food photography",
			Lighting:    "natural side lighting",
			Background:  "rustic wood or clean table setting",
			Composition: "45-degree or overhead",
			NegativePrompts: negativePrompts,
			LaoExpressions: toJSON([]string{
				"ແຊບຫຼາຍ", "ຫອມ", "ໜ້າກິນ", "ລົດຊາດດີ",
			}),
			IsActive:  true,
			IsDefault: true,
		},

		// ==================== GENERAL CATEGORY ====================
		{
			Name:        "General Product - Facebook (Lao)",
			Description: "Default template for any product type on Facebook in Lao",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    models.PostTypeProductShowcase,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດໂຊຊຽວມີເດຍມືອາຊີບສຳລັບຕະຫຼາດລາວ ທີ່ຂາຍເຄື່ອງໃນ Facebook ມາຫຼາຍປີ.

ຂໍ້ມູນ:
- ແບຣນ: {brand_name}
- ອຸດສາຫະກຳ: {industry}
- ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price} ກີບ
- ລາຍລະອຽດ: {product_desc}
- ໂປຣໂມຊັ່ນ: {promo_text}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ ຕາມຮູບແບບນີ້:

ແຖວ 1: ✨ [ຊື່ສິນຄ້າ] ✨ (ພ້ອມ emoji ດຶງດູດ)
ແຖວ 2-3: ອະທິບາຍປະໂຫຍດ/ຄຸນສົມບັດຫຼັກ 2-3 ຂໍ້
ແຖວ 4: 💰 ລາຄາ: [ລາຄາ] ກີບ (ຖ້າມີໂປຣໂມຊັ່ນໃຫ້ບອກ)
ແຖວ 5: 📦 Call-to-action (ສັ່ງຊື້ດຽວນີ້, inbox ມາເລີຍ, ສົ່ງຟຣີ!)
ແຖວ 6-7: 6-8 hashtag ພາສາລາວທີ່ກ່ຽວຂ້ອງ

ກົດລະບຽບສຳຄັນ:
- ຂຽນ 4-5 ແຖວເນື້ອຫາ + hashtag (ບໍ່ແມ່ນແຖວດຽວສັ້ນໆ!)
- ໃສ່ emoji 4-6 ອັນ ກະຈາຍໃນເນື້ອຫາ
- ໃສ່ hashtag ລາວ 6-8 ອັນ
- ຂຽນແບບຄົນລາວຂາຍເຄື່ອງໃນ Facebook ແທ້ໆ
- ຕ້ອງໃສ່ລາຄາສະເໝີ
- ຕ້ອງມີ call-to-action ສະເໝີ
- ຫ້າມຂຽນສັ້ນເກີນໄປ!

ສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "friendly, professional",
			TextStyle: "benefit-focused",
			ImagePromptTemplate: `Create a professional product promotion image for Facebook/Instagram.

Product: {product_name}
Brand: {brand_name}
Price: {product_price} LAK (Lao Kip)

CRITICAL: Include Lao language text overlays on the image:

Text Overlays (in Lao script, must be clearly readable):
1. Product name: "{product_name}" - large, elegant font at top
2. Brand name: "{brand_name}" - smaller, professional placement
3. Price banner: "💰 ລາຄາ {product_price} ກີບ" - in eye-catching banner (red/gold)
4. Promotional text: "📦 ສົ່ງຟຣີທົ່ວລາວ" (Free shipping nationwide)
5. Optional: "ຂອງແທ້ 100%" (100% Authentic) badge

Layout:
- Product image prominently displayed (center or left 60%)
- Clean gradient background (match product colors)
- Text overlays on right side or bottom
- Price banner clearly visible
- Brand logo in corner

Style:
- Professional Thai/Lao e-commerce aesthetic
- Modern, clean, trustworthy look
- High-end online shop style
- 1080x1080 square format for Instagram/Facebook

Professional product photography with Lao text overlays, price banner, promotional text, clean gradient background, e-commerce styling, Instagram-ready, high resolution`,
			ImageStyle:      "e-commerce product with text overlay",
			Lighting:        "studio lighting",
			Background:      "clean gradient",
			Composition:     "product with text overlays",
			NegativePrompts: negativePrompts,
			LaoExpressions:  laoExpressions,
			IsActive:        true,
			IsDefault:       true,
		},

		// Promotion template
		{
			Name:        "Promotion Post - Facebook (Lao)",
			Description: "Template for promotional posts on Facebook in Lao",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    models.PostTypePromotion,
			Language:    models.LanguageLao,
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດໂປຣໂມຊັ່ນມືອາຊີບສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນໂປຣໂມຊັ່ນ:
- ແບຣນ: {brand_name}
- ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price} ກີບ
- ໂປຣໂມຊັ່ນ: {promo_text}

ສ້າງຄຳບັນຍາຍໂປຣໂມຊັ່ນ Facebook ພາສາລາວ ຕາມຮູບແບບນີ້:

ແຖວ 1: 🔥 [ໂປຣໂມຊັ່ນພິເສດ!] 🔥 ຫຼື 🎉 [ລົດລາຄາ XX%!] 🎉
ແຖວ 2: ✨ [ຊື່ສິນຄ້າ] ✨
ແຖວ 3: ອະທິບາຍໂປຣໂມຊັ່ນຊັດເຈນ (ຊື້ 1 ແຖມ 1, ລົດ 30%, ແລະອື່ນໆ)
ແຖວ 4: 💰 ລາຄາເກົ່າ: XXX ➡️ ລາຄາໃໝ່: [ລາຄາ] ກີບ
ແຖວ 5: ⏰ ຈຳກັດເວລາ! ຫຼື ⚡ ມີຈຳນວນຈຳກັດ!
ແຖວ 6: 📦 ສັ່ງຊື້ດຽວນີ້ inbox ມາເລີຍ!
ແຖວ 7-8: 6-8 hashtag ພາສາລາວ

ກົດລະບຽບ:
- ສ້າງຄວາມຮູ້ສຶກດ່ວນ ຢາກຊື້ໄວ
- ໃສ່ emoji ສົດໃສ 5-7 ອັນ (🔥💥🎁⚡⏰💰📦)
- ໃສ່ hashtag ລາວ 6-8 ອັນ (#ໂປຣໂມຊັ່ນ #ລົດລາຄາ #ຊື້1ແຖມ1 #ຈຳກັດເວລາ)
- ຕ້ອງບອກລາຄາ ແລະ ໂປຣໂມຊັ່ນຊັດເຈນ

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "urgent, exciting",
			TextStyle: "promotional, action-driven",
			ImagePromptTemplate: `Create an eye-catching promotional image for Facebook/Instagram sale.

Product: {product_name}
Brand: {brand_name}
Price: {product_price} LAK
Promotion: {promo_text}

CRITICAL: Include Lao language promotional text overlays:

Text Overlays (in Lao script, BOLD and LARGE):
1. Main promo banner: "🔥 ໂປຣໂມຊັ່ນພິເສດ! 🔥" or "🎉 ລົດລາຄາ 30%! 🎉"
2. Product name: "{product_name}"
3. Price comparison: "ລາຄາເກົ່າ XXX ➡️ ລາຄາໃໝ່ {product_price} ກີບ"
4. Urgency text: "⏰ ຈຳກັດເວລາ!" or "⚡ ເຫຼືອພຽງ X ອັນ!"
5. CTA: "📦 ສັ່ງຊື້ດຽວນີ້!" in action button style

Layout:
- Product image with promotional badges
- Vibrant red/yellow/orange background or gradient
- Large promotional banners with sale percentage
- Price tag prominently displayed
- Urgency elements (countdown style, limited badge)

Style:
- Thai/Lao e-commerce flash sale style
- Attention-grabbing, vibrant colors
- Commercial advertising aesthetic
- 1080x1080 square format

Promotional product image with Lao text overlays, vibrant red/yellow background, sale banner, discount percentage, price comparison, urgency badges, flash sale style, attention-grabbing`,
			ImageStyle:      "promotional banner with text",
			Lighting:        "bright, commercial",
			Background:      "vibrant promotional colors",
			Composition:     "product with sale badges and text",
			NegativePrompts: negativePrompts,
			LaoExpressions: toJSON([]string{
				"ລົດລາຄາ", "ໂປຣໂມຊັ່ນ", "ຊື້ດ່ວນ", "ຈຳກັດເວລາ",
			}),
			IsActive:  true,
			IsDefault: false,
		},
	}
}

// toJSON converts any value to datatypes.JSON
func toJSON(v interface{}) datatypes.JSON {
	data, _ := json.Marshal(v)
	return datatypes.JSON(data)
}

