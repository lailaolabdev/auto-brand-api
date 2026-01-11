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
func SeedPromptTemplates(db *gorm.DB) {
	log.Println("🌱 Seeding default prompt templates...")

	templates := getDefaultTemplates()

	for _, template := range templates {
		// Check if template exists
		var existing models.PromptTemplate
		err := db.Where(
			"category = ? AND platform = ? AND post_type = ? AND language = ?",
			template.Category, template.Platform, template.PostType, template.Language,
		).First(&existing).Error

		if err == gorm.ErrRecordNotFound {
			template.ID = uuid.New()
			if err := db.Create(&template).Error; err != nil {
				log.Printf("⚠️ Failed to seed template %s: %v", template.Name, err)
			} else {
				log.Printf("✅ Seeded template: %s", template.Name)
			}
		}
	}

	log.Println("✅ Prompt templates seeding completed")
}

func getDefaultTemplates() []models.PromptTemplate {
	// Common negative prompts for all templates
	negativePrompts := toJSON([]string{
		"cartoon", "illustration", "CGI", "3D render", "artificial looking",
		"plastic texture", "distorted face", "wrong hands", "blurry",
		"low quality", "watermark", "text overlay", "oversaturated",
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
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດເຄື່ອງສຳອາງມືອາຊີບສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນແບຣນ:
- ຊື່ແບຣນ: {brand_name}
- ນ້ຳສຽງແບຣນ: {brand_tone}

ຂໍ້ມູນສິນຄ້າ:
- ຊື່ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price}
- ລາຍລະອຽດ: {product_desc}

ໂປຣໂມຊັ່ນ: {promo_text}
ຫົວຂໍ້ເນື້ອຫາ: {theme}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ:
- ຂຽນແບບເປັນກັນເອງ ອົບອຸ່ນ ໃກ້ຊິດລູກຄ້າ
- ເນັ້ນຜົນປະໂຫຍດຂອງສິນຄ້າ (ຜິວສວຍ, ງາມຂຶ້ນ)
- ໃສ່ emoji 2-3 ອັນ (✨💄💕)
- ໃສ່ hashtag ລາວ 3-5 ອັນ (#ເຄື່ອງສຳອາງລາວ #ຜິວສວຍ)
- ຄວາມຍາວ 50-150 ຕົວອັກສອນ
- ຫຼີກເວັ້ນພາສາທີ່ເບິ່ງຄື AI

ສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "friendly, aspirational",
			TextStyle: "benefit-focused",
			ImagePromptTemplate: `ຮູບຖ່າຍສິນຄ້າເຄື່ອງສຳອາງລະດັບມືອາຊີບສຳລັບ Facebook

ສິນຄ້າ: {product_name}
ແບຣນ: {brand_name}

ລັກສະນະຮູບ:
- ຮູບຖ່າຍສິນຄ້າລະດັບສູງ ຄົມຊັດ
- ແສງນຸ້ມ ອົບອຸ່ນ ແບບສະຕູດິໂອ
- ພື້ນຫຼັງສະອາດ ໂຕນສີຊົມພູ ຫຼື ຂາວ gradient
- ສິນຄ້າວາງຢູ່ກາງ ມີອົງປະກອບເສີມ (ດອກໄມ້, ຜ້າໄໝ)
- ສະແດງໃຫ້ເຫັນຄວາມຫຼູຫຼາ ແລະ ຄຸນນະພາບ

ເຕັກນິກ:
- ຄວາມລະອຽດສູງ 1080x1080
- ແສງໄຟ 3 ຈຸດ (key, fill, rim)
- ໂຟກັສຄົມຊັດທີ່ສິນຄ້າ
- ສີສັນສົດໃສ ແຕ່ທຳມະຊາດ

Professional beauty product photography, soft diffused lighting, clean pink/white gradient background, elegant composition, high-end cosmetics styling, studio quality`,
			ImageStyle:      "soft-focus product photography",
			Lighting:        "soft diffused, slightly warm",
			Background:      "clean pink/white gradient",
			Composition:     "centered with decorative elements",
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
- ລາຄາ: {product_price}
- ລາຍລະອຽດ: {product_desc}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ:
- ເນັ້ນຜົນລັບທີ່ຈະໄດ້ (ຜິວໃສ, ຊຸ່ມຊື້ນ, ກະຊັບ)
- ອະທິບາຍສ່ວນປະກອບຫຼັກ (ຖ້າມີ)
- ຂຽນແບບໃຫ້ຄວາມຮູ້ ແຕ່ເຂົ້າໃຈງ່າຍ
- ໃສ່ emoji ທີ່ກ່ຽວຂ້ອງ 🧴✨💧
- hashtag #ສະກິນແຄລາວ #ຜິວສວຍ #ດູແລຜິວ

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "trustworthy, educational",
			TextStyle: "ingredient-focused, results-driven",
			ImagePromptTemplate: `ຮູບຖ່າຍສິນຄ້າສະກິນແຄລະດັບມືອາຊີບ

ສິນຄ້າ: {product_name}
ແບຣນ: {brand_name}

ລັກສະນະຮູບ:
- ຮູບຖ່າຍສິນຄ້າສະອາດ ຄົມຊັດ
- ພື້ນຫຼັງສີຂາວ ຫຼື ຟ້າອ່ອນ (ໃຫ້ຄວາມຮູ້ສຶກສະອາດ ປອດໄພ)
- ມີອົງປະກອບເສີມ: ຢອດນ້ຳ, ໃບໄມ້ສົດ, ກ້ອນຫີນ
- ສະແດງຄວາມສົດຊື່ນ ແລະ ທຳມະຊາດ
- ຖ້າເປັນ serum ສະແດງ texture ໃສ

ເຕັກນິກ:
- ແສງສະຫວ່າງສະອາດ ເຕັມພື້ນທີ່
- ໂທນສີເຢັນ ສະອາດ
- ມີ water droplets ຫຼື splash ເລັກນ້ອຍ

Professional skincare product photography, clean clinical aesthetic, bright even lighting, white or light blue background, water droplets, fresh green leaves, high-end cosmetics styling`,
			ImageStyle:  "clean clinical aesthetic",
			Lighting:    "bright, even lighting",
			Background:  "white or light blue with water elements",
			Composition: "centered with texture elements",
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
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດໂຊຊຽວມີເດຍມືອາຊີບສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນ:
- ແບຣນ: {brand_name}
- ອຸດສາຫະກຳ: {industry}
- ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price}
- ລາຍລະອຽດ: {product_desc}
- ໂປຣໂມຊັ່ນ: {promo_text}

ສ້າງຄຳບັນຍາຍໂພສ Facebook ພາສາລາວ:
- ຂຽນເປັນພາສາລາວແທ້ໆ ທຳມະຊາດ
- ເນັ້ນປະໂຫຍດຂອງສິນຄ້າ
- ໃສ່ emoji 2-3 ອັນ ທີ່ກ່ຽວຂ້ອງ
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ
- ຄວາມຍາວ 50-150 ຕົວອັກສອນ
- ຫຼີກເວັ້ນພາສາທີ່ເບິ່ງຄື AI

ສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "friendly, professional",
			TextStyle: "benefit-focused",
			ImagePromptTemplate: `ຮູບຖ່າຍສິນຄ້າລະດັບມືອາຊີບ

ສິນຄ້າ: {product_name}
ແບຣນ: {brand_name}

ລັກສະນະຮູບ:
- ຮູບຖ່າຍສິນຄ້າຄຸນນະພາບສູງ
- ພື້ນຫຼັງສະອາດ gradient ອ່ອນໆ
- ແສງສະຕູດິໂອມືອາຊີບ
- ສິນຄ້າວາງຢູ່ກາງ ຊັດເຈນ

ເຕັກນິກ:
- ຄວາມລະອຽດສູງ 1080x1080
- ໂຟກັສຄົມຊັດທີ່ສິນຄ້າ
- ສີສັນສົດໃສ ແຕ່ທຳມະຊາດ

Professional product photography, clean background, studio lighting, product centered, high resolution, sharp focus, natural colors`,
			ImageStyle:      "product photography",
			Lighting:        "studio lighting",
			Background:      "clean gradient",
			Composition:     "centered",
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
			TextPromptTemplate: `ທ່ານເປັນນັກການຕະຫຼາດມືອາຊີບສຳລັບຕະຫຼາດລາວ.

ຂໍ້ມູນໂປຣໂມຊັ່ນ:
- ແບຣນ: {brand_name}
- ສິນຄ້າ: {product_name}
- ລາຄາ: {product_price}
- ໂປຣໂມຊັ່ນ: {promo_text}

ສ້າງຄຳບັນຍາຍໂປຣໂມຊັ່ນ Facebook ພາສາລາວ:
- ເລີ່ມດ້ວຍ 🔥 ຫຼື 🎉 ເພື່ອດຶງດູດ
- ບອກໂປຣໂມຊັ່ນຊັດເຈນ
- ສ້າງຄວາມຮູ້ສຶກດ່ວນ (ຈຳກັດເວລາ)
- ໃສ່ emoji ສົດໃສ 🔥💥🎁
- hashtag #ໂປຣໂມຊັ່ນ #ລົດລາຄາ

ສ້າງຄຳບັນຍາຍດຽວ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "urgent, exciting",
			TextStyle: "promotional, action-driven",
			ImagePromptTemplate: `ຮູບໂປຣໂມຊັ່ນສຳລັບ Facebook

ສິນຄ້າ: {product_name}
ແບຣນ: {brand_name}
ໂປຣໂມຊັ່ນ: {promo_text}

ລັກສະນະຮູບ:
- ຮູບສິນຄ້າພ້ອມ banner ໂປຣໂມຊັ່ນ
- ສີສັນສົດໃສ ດຶງດູດສາຍຕາ
- ມີປ້າຍລາຄາ ຫຼື % ລົດ
- ພື້ນຫຼັງໂທນແດງ/ເຫຼືອງ/ສົ້ມ

Promotional product image, vibrant colors, sale badge, discount tag, red/yellow/orange background, attention-grabbing, commercial advertising style`,
			ImageStyle:      "promotional banner",
			Lighting:        "bright, commercial",
			Background:      "vibrant promotional colors",
			Composition:     "product with sale badge",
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

