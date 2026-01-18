package handlers

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"github.com/digital-artisan/auto-brand-api/internal/models"
)

type PlanDiscoveryHandler struct {
	DB *gorm.DB
}

func NewPlanDiscoveryHandler(db *gorm.DB) *PlanDiscoveryHandler {
	return &PlanDiscoveryHandler{DB: db}
}

// GetDiscoveryOptions returns all options for the content plan discovery flow
// GET /api/v1/content-plans/discovery/options
func (h *PlanDiscoveryHandler) GetDiscoveryOptions(c *fiber.Ctx) error {
	var options models.PlanDiscoveryOptions

	// ================================================
	// FETCH PERSONAS WITH 2-STEP HIERARCHY
	// ================================================
	
	// Step 1: Fetch top-level personas (Personal, Business)
	var topLevelPersonas []models.PlanPersona
	if err := h.DB.Where("is_active = ? AND is_top_level = ?", true, true).
		Order("sort_order ASC").
		Find(&topLevelPersonas).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch top-level personas"})
	}
	
	// Step 2: For each top-level persona, fetch its sub-personas
	for i := range topLevelPersonas {
		var subPersonas []models.PlanPersona
		if err := h.DB.Where("is_active = ? AND parent_id = ?", true, topLevelPersonas[i].ID).
			Order("sort_order ASC").
			Find(&subPersonas).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch sub-personas"})
		}
		topLevelPersonas[i].SubPersonas = subPersonas
	}
	options.TopLevelPersonas = topLevelPersonas
	
	// Step 3: Also fetch all selectable personas (non-top-level) for backward compatibility
	// These are the actual personas used in content plans
	if err := h.DB.Where("is_active = ? AND is_top_level = ?", true, false).
		Order("sort_order ASC").
		Find(&options.Personas).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch personas"})
	}

	// Fetch success goals
	if err := h.DB.Where("is_active = ?", true).
		Order("sort_order ASC").
		Find(&options.SuccessGoals).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch success goals"})
	}

	// Fetch comfort levels
	if err := h.DB.Where("is_active = ?", true).
		Order("sort_order ASC").
		Find(&options.ComfortLevels).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch comfort levels"})
	}

	// Fetch visual styles
	if err := h.DB.Where("is_active = ?", true).
		Order("sort_order ASC").
		Find(&options.VisualStyles).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch visual styles"})
	}

	// Fetch posting schedules
	if err := h.DB.Where("is_active = ?", true).
		Order("sort_order ASC").
		Find(&options.PostingSchedules).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch posting schedules"})
	}

	// Fetch industries
	if err := h.DB.Where("is_active = ?", true).
		Order("sort_order ASC").
		Find(&options.Industries).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch industries"})
	}

	// Fetch brand tones
	if err := h.DB.Where("is_active = ?", true).
		Order("sort_order ASC").
		Find(&options.BrandTones).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch brand tones"})
	}

	return c.JSON(options)
}

// GenerateStrategy generates an AI strategy based on discovery input (with full context)
// POST /api/v1/content-plans/discovery/generate-strategy
func (h *PlanDiscoveryHandler) GenerateStrategy(c *fiber.Ctx) error {
	var input models.PlanDiscoveryInputFull
	if err := c.BodyParser(&input); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
	}

	// Fetch the selected options
	var persona models.PlanPersona
	var successGoal models.PlanSuccessGoal
	var comfortLevel models.PlanComfortLevel
	var visualStyle models.PlanVisualStyle

	if err := h.DB.First(&persona, "id = ?", input.PersonaID).Error; err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid persona"})
	}

	if err := h.DB.First(&successGoal, "id = ?", input.SuccessGoalID).Error; err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid success goal"})
	}

	if err := h.DB.First(&comfortLevel, "id = ?", input.ComfortLevelID).Error; err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid comfort level"})
	}

	if err := h.DB.First(&visualStyle, "id = ?", input.VisualStyleID).Error; err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid visual style"})
	}

	// Find best posting schedule based on persona and goal
	var postingSchedule models.PlanPostingSchedule
	err := h.DB.Where("is_active = ?", true).
		Where("? = ANY(best_for) OR ? = ANY(best_for)", input.PersonaID, input.SuccessGoalID).
		Order("sort_order ASC").
		First(&postingSchedule).Error
	if err != nil {
		// Fallback to default (light)
		h.DB.First(&postingSchedule, "id = ?", "light")
	}

	// Build asset context for smarter AI generation
	assetContext := models.AssetContext{
		HasProducts:    input.HasProducts,
		ProductCount:   input.ProductCount,
		HasHostImages:  input.HasHostImages,
		HostImageCount: input.HostImageCount,
		HasLogo:        input.HasLogo,
		Products:       input.Products,
	}

	// Generate AI strategy based on selections AND asset context
	strategy := generateSmartStrategyWithContext(
		persona, successGoal, comfortLevel, visualStyle, 
		postingSchedule, input.UserIntro, assetContext,
	)

	return c.JSON(fiber.Map{
		"strategy":         strategy,
		"persona":          persona,
		"success_goal":     successGoal,
		"comfort_level":    comfortLevel,
		"visual_style":     visualStyle,
		"posting_schedule": postingSchedule,
	})
}

// generateSmartStrategyWithContext creates a personalized strategy with full asset context
func generateSmartStrategyWithContext(
	persona models.PlanPersona,
	goal models.PlanSuccessGoal,
	comfort models.PlanComfortLevel,
	style models.PlanVisualStyle,
	schedule models.PlanPostingSchedule,
	userIntro string,
	assets models.AssetContext,
) models.AIGeneratedStrategy {
	strategy := generateSmartStrategy(persona, goal, comfort, style, schedule, userIntro)
	
	// Enhance recommendations based on asset context
	if assets.HasProducts && persona.ID == "product_sales" {
		strategy.Recommendations = append(strategy.Recommendations, 
			fmt.Sprintf("Your %d products will be featured automatically in AI-generated content.", assets.ProductCount))
	}
	
	if assets.HasHostImages && (comfort.ID == "love_camera" || comfort.ID == "sometimes") {
		strategy.Recommendations = append(strategy.Recommendations,
			fmt.Sprintf("AI will use your %d photos to create personalized, authentic content.", assets.HostImageCount))
	}
	
	if !assets.HasHostImages && comfort.ID == "love_camera" {
		strategy.Recommendations = append(strategy.Recommendations,
			"💡 Tip: Add your photos in Settings to enable personalized image generation.")
	}
	
	if !assets.HasProducts && persona.ID == "product_sales" {
		strategy.Recommendations = append(strategy.Recommendations,
			"💡 Tip: Add your products in Settings to feature them in AI-generated content.")
	}
	
	// Adjust image style hints based on assets
	if assets.HasHostImages && comfort.ID != "behind_scenes" {
		strategy.ImageStyle = strategy.ImageStyle + " | AI will incorporate your personal photos"
	} else if assets.HasProducts {
		strategy.ImageStyle = strategy.ImageStyle + " | AI will feature your product images"
	}
	
	return strategy
}

// generateSmartStrategy creates a personalized strategy based on user inputs (base version)
func generateSmartStrategy(
	persona models.PlanPersona,
	goal models.PlanSuccessGoal,
	comfort models.PlanComfortLevel,
	style models.PlanVisualStyle,
	schedule models.PlanPostingSchedule,
	userIntro string,
) models.AIGeneratedStrategy {
	// Build content mix based on persona and goal
	contentMix := map[string]int{}
	
	// Adjust based on persona
	switch persona.ID {
	case "personal_brand":
		contentMix["thought_leadership"] = 35
		contentMix["behind_scenes"] = 25
		contentMix["industry_insights"] = 25
		contentMix["personal_journey"] = 15
	case "business_brand": // NEW: B2B/Tech/Corporate brand
		contentMix["brand_awareness"] = 30
		contentMix["customer_stories"] = 25
		contentMix["industry_insights"] = 25
		contentMix["company_culture"] = 20
	case "product_sales":
		contentMix["product_showcase"] = 40
		contentMix["customer_testimonials"] = 25
		contentMix["tips_tutorials"] = 20
		contentMix["promotions"] = 15
	case "content_creator":
		contentMix["entertainment"] = 35
		contentMix["tutorials"] = 30
		contentMix["lifestyle"] = 20
		contentMix["engagement"] = 15
	case "local_business":
		contentMix["local_stories"] = 30
		contentMix["behind_scenes"] = 25
		contentMix["special_offers"] = 25
		contentMix["customer_features"] = 20
	default:
		contentMix["value_content"] = 40
		contentMix["engagement"] = 30
		contentMix["promotion"] = 30
	}

	// Generate sample topics based on persona
	sampleTopics := []string{}
	switch persona.ID {
	case "personal_brand":
		sampleTopics = []string{
			"Industry trend analysis and insights",
			"Behind-the-scenes of your daily work",
			"Lessons learned from your journey",
			"Tips for others in your industry",
			"Company milestones and achievements",
		}
	case "business_brand": // NEW: B2B/Tech/Corporate brand
		sampleTopics = []string{
			"Customer success stories and case studies",
			"Industry insights and market trends",
			"Company culture and team highlights",
			"Product/service updates and features",
			"Brand story and company mission",
			"Behind-the-scenes of operations",
		}
	case "product_sales":
		sampleTopics = []string{
			"Product features and benefits",
			"Customer success stories",
			"How-to guides and tutorials",
			"Special promotions and offers",
			"New product launches",
		}
	case "content_creator":
		sampleTopics = []string{
			"Tutorial content in your niche",
			"Day in the life content",
			"Trending topics and challenges",
			"Collaborations and features",
			"Q&A with your audience",
		}
	case "local_business":
		sampleTopics = []string{
			"Local community stories",
			"Staff introductions",
			"Daily specials and offers",
			"Customer appreciation posts",
			"Local events and partnerships",
		}
	}

	// Build recommendations based on selections
	recommendations := []string{}
	
	// Comfort level recommendations
	switch comfort.ID {
	case "love_camera":
		recommendations = append(recommendations, "Your face is your brand! Include personal photos and video content regularly.")
	case "sometimes":
		recommendations = append(recommendations, "Mix personal appearances with product/content focused posts for variety.")
	case "behind_scenes":
		recommendations = append(recommendations, "Focus on your work, products, and results. Use office/workspace imagery.")
	}

	// Visual style recommendations
	recommendations = append(recommendations, "Your visual style is "+style.Title+" - maintain consistency across all posts.")

	// Goal-specific recommendations
	switch goal.ID {
	case "brand_awareness":
		recommendations = append(recommendations, "Focus on shareable content that introduces your brand to new audiences.")
	case "drive_sales":
		recommendations = append(recommendations, "Include clear calls-to-action and make it easy for followers to purchase.")
	case "build_authority":
		recommendations = append(recommendations, "Share valuable insights consistently to establish yourself as the expert.")
	case "grow_business":
		recommendations = append(recommendations, "Showcase success stories and growth milestones to build trust.")
	}

	// Determine tone of voice
	toneOfVoice := "professional yet approachable"
	switch style.ID {
	case "bold_colorful":
		toneOfVoice = "energetic and enthusiastic"
	case "warm_friendly":
		toneOfVoice = "warm, friendly, and authentic"
	case "dark_elegant":
		toneOfVoice = "sophisticated and premium"
	}

	return models.AIGeneratedStrategy{
		ContentFocus:    persona.Title,
		ContentMix:      contentMix,
		VisualStyle:     style.Title,
		PostingSchedule: schedule.Title,
		PostingTimes:    []string(schedule.PostingTimes),
		ToneOfVoice:     toneOfVoice,
		SampleTopics:    sampleTopics,
		ImageStyle:      comfort.ImageStyleHint,
		Recommendations: recommendations,
	}
}

// GetPersona returns a single persona by ID
func (h *PlanDiscoveryHandler) GetPersona(c *fiber.Ctx) error {
	id := c.Params("id")
	var persona models.PlanPersona
	if err := h.DB.First(&persona, "id = ?", id).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "Persona not found"})
	}
	return c.JSON(persona)
}

// UpdatePersona updates a persona (admin only)
func (h *PlanDiscoveryHandler) UpdatePersona(c *fiber.Ctx) error {
	id := c.Params("id")
	var persona models.PlanPersona
	if err := h.DB.First(&persona, "id = ?", id).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "Persona not found"})
	}

	if err := c.BodyParser(&persona); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
	}

	if err := h.DB.Save(&persona).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to update persona"})
	}

	return c.JSON(persona)
}
