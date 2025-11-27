package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/uuid"
)

// ContentStrategyService handles AI-powered content planning
type ContentStrategyService struct {
	aiService *AIService
}

// NewContentStrategyService creates a new content strategy service
func NewContentStrategyService(aiService *AIService) *ContentStrategyService {
	return &ContentStrategyService{
		aiService: aiService,
	}
}

// ContentMix represents the distribution of content themes
type ContentMix map[string]int

// GenerateContentPlan creates a complete content plan with AI-generated posts
func (s *ContentStrategyService) GenerateContentPlan(ctx context.Context, plan *models.ContentPlan, brand *models.BrandProfile) ([]models.Post, error) {
	log.Printf("🎨 [STRATEGY] Generating content plan: %d posts over %s", plan.PostsCount, plan.Duration)

	// Step 1: Calculate content mix
	contentMix, err := s.calculateContentMix(plan)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate content mix: %w", err)
	}
	log.Printf("📊 [STRATEGY] Content mix: %+v", contentMix)

	// Store content mix in plan
	contentMixJSON, _ := json.Marshal(contentMix)
	plan.ContentMix = contentMixJSON

	// Step 2: Generate posting schedule
	schedule := s.generateSchedule(plan)
	log.Printf("📅 [STRATEGY] Generated schedule for %d time slots", len(schedule))

	// Step 3: Create post sequence with themes
	postSequence := s.createPostSequence(contentMix, len(schedule))
	log.Printf("📝 [STRATEGY] Created post sequence with %d posts", len(postSequence))

	// Step 4: Generate posts with AI
	posts := make([]models.Post, 0, len(postSequence))
	for i, theme := range postSequence {
		if i >= len(schedule) {
			break // Safety check
		}

		log.Printf("🤖 [STRATEGY] Generating post %d/%d (theme: %s)", i+1, len(postSequence), theme)

		post, err := s.generatePost(ctx, brand, plan, theme, schedule[i])
		if err != nil {
			log.Printf("⚠️ [STRATEGY] Failed to generate post %d: %v", i+1, err)
			// Continue with next post instead of failing entire plan
			continue
		}

		posts = append(posts, *post)
	}

	log.Printf("✅ [STRATEGY] Successfully generated %d posts", len(posts))
	return posts, nil
}

// calculateContentMix determines how many posts of each theme to create
func (s *ContentStrategyService) calculateContentMix(plan *models.ContentPlan) (ContentMix, error) {
	var themes []string
	if err := json.Unmarshal(plan.ContentThemes, &themes); err != nil {
		return nil, fmt.Errorf("invalid content themes: %w", err)
	}

	if len(themes) == 0 {
		return nil, fmt.Errorf("no content themes provided")
	}

	mix := make(ContentMix)
	remaining := plan.PostsCount

	// Strategy: Distribute posts across themes
	// Primary theme gets 40%, others split the rest
	if len(themes) == 1 {
		mix[themes[0]] = plan.PostsCount
	} else if len(themes) == 2 {
		// 60/40 split
		mix[themes[0]] = int(float64(plan.PostsCount) * 0.6)
		mix[themes[1]] = plan.PostsCount - mix[themes[0]]
	} else {
		// Primary theme: 40%, others: split remaining 60%
		primaryCount := int(float64(plan.PostsCount) * 0.4)
		mix[themes[0]] = primaryCount
		remaining -= primaryCount

		// Distribute remaining among other themes
		perTheme := remaining / (len(themes) - 1)
		for i := 1; i < len(themes); i++ {
			if i == len(themes)-1 {
				// Last theme gets remaining
				mix[themes[i]] = remaining
			} else {
				mix[themes[i]] = perTheme
				remaining -= perTheme
			}
		}
	}

	return mix, nil
}

// generateSchedule creates a schedule of posting times across the duration
func (s *ContentStrategyService) generateSchedule(plan *models.ContentPlan) []time.Time {
	var postingTimes []string
	if err := json.Unmarshal(plan.PostingTimes, &postingTimes); err != nil || len(postingTimes) == 0 {
		postingTimes = []string{"10:00"} // Default to 10 AM
	}

	schedule := make([]time.Time, 0, plan.PostsCount)
	currentDate := plan.StartDate
	totalDays := plan.DurationToDays()

	// Distribute posts across days
	postsScheduled := 0
	for day := 0; day < totalDays && postsScheduled < plan.PostsCount; day++ {
		for _, timeStr := range postingTimes {
			if postsScheduled >= plan.PostsCount {
				break
			}

			// Parse time (format: "HH:MM")
			hour, minute := 10, 0 // default
			fmt.Sscanf(timeStr, "%d:%d", &hour, &minute)

			scheduledTime := time.Date(
				currentDate.Year(),
				currentDate.Month(),
				currentDate.Day(),
				hour, minute, 0, 0,
				currentDate.Location(),
			)

			schedule = append(schedule, scheduledTime)
			postsScheduled++
		}
		currentDate = currentDate.AddDate(0, 0, 1) // Next day
	}

	return schedule
}

// createPostSequence creates a varied sequence of themes to avoid repetition
func (s *ContentStrategyService) createPostSequence(mix ContentMix, totalPosts int) []string {
	sequence := make([]string, 0, totalPosts)

	// Create a pool of themes based on their counts
	pool := make([]string, 0)
	for theme, count := range mix {
		for i := 0; i < count; i++ {
			pool = append(pool, theme)
		}
	}

	// Shuffle for variety (Fisher-Yates shuffle)
	rand.Seed(time.Now().UnixNano())
	for i := len(pool) - 1; i > 0; i-- {
		j := rand.Intn(i + 1)
		pool[i], pool[j] = pool[j], pool[i]
	}

	// Ensure no more than 2 consecutive posts of same theme
	sequence = append(sequence, pool...)
	s.smoothSequence(sequence)

	return sequence[:totalPosts]
}

// smoothSequence reduces consecutive repetitions of same theme
func (s *ContentStrategyService) smoothSequence(sequence []string) {
	for i := 2; i < len(sequence); i++ {
		// If 3 in a row are the same, swap the middle one
		if sequence[i] == sequence[i-1] && sequence[i-1] == sequence[i-2] {
			// Find a different theme ahead
			for j := i + 1; j < len(sequence); j++ {
				if sequence[j] != sequence[i] {
					sequence[i], sequence[j] = sequence[j], sequence[i]
					break
				}
			}
		}
	}
}

// generatePost creates a single AI-generated post
func (s *ContentStrategyService) generatePost(ctx context.Context, brand *models.BrandProfile, plan *models.ContentPlan, theme string, scheduledTime time.Time) (*models.Post, error) {
	// Fetch products for this brand (for AI context)
	products, err := s.fetchBrandProducts(ctx, brand.ID)
	if err != nil {
		log.Printf("⚠️ [STRATEGY] Failed to fetch products for brand %s: %v", brand.ID, err)
		products = []models.Product{} // Continue without products
	}

	// Parse goals from plan
	var goals []string
	json.Unmarshal(plan.Goals, &goals)

	// Build AI request with full context (brand, products, theme, goals)
	aiReq := &ContentGenerationRequest{
		Brand:    brand,
		Assets:   []models.BrandAsset{}, // TODO: fetch brand assets if needed
		Products: products,
		Theme:    theme,
		Goals:    goals,
	}

	// Generate content with AI
	generatedContent, err := s.aiService.GenerateContent(ctx, aiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to generate content: %w", err)
	}

	// Use brand logo or product image as post image
	imageURL := brand.LogoURL
	if imageURL == "" && len(products) > 0 && products[0].ImageURL != nil {
		imageURL = *products[0].ImageURL
	}
	if imageURL == "" {
		imageURL = "https://via.placeholder.com/1080x1080/4A90E2/FFFFFF?text=Generated+Post"
	}

	post := &models.Post{
		ID:             uuid.New(),
		BrandID:        brand.ID,
		ContentPlanID:  &plan.ID,
		Theme:          theme,
		AutoGenerated:  true,
		ScheduledTime:  scheduledTime,
		Status:         "draft", // All generated posts start as draft
		ImageURL:       imageURL,
		Caption:        generatedContent.Caption,
		PlatformTarget: generatedContent.Platform,
	}

	return post, nil
}

// fetchBrandProducts fetches all active products for a brand
func (s *ContentStrategyService) fetchBrandProducts(ctx context.Context, brandID uuid.UUID) ([]models.Product, error) {
	// Import database package
	db := database.GetDB()

	var products []models.Product
	err := db.Where("brand_id = ? AND status = ?", brandID, "active").
		Order("created_at DESC").
		Limit(10). // Limit to 10 most recent products for AI context
		Find(&products).Error

	return products, err
}

// buildPrompt creates an AI prompt for content generation
func (s *ContentStrategyService) buildPrompt(brand *models.BrandProfile, plan *models.ContentPlan, theme string) string {
	// Parse goals for context
	var goals []string
	json.Unmarshal(plan.Goals, &goals)
	goalsStr := ""
	if len(goals) > 0 {
		goalsStr = fmt.Sprintf("\nMarketing Goals: %v", goals)
	}

	// Theme-specific instructions
	themeInstructions := s.getThemeInstructions(theme)

	prompt := fmt.Sprintf(`Create an engaging social media post for "%s", a %s business.

Brand Tone: %s
Target Audience: %s%s

Content Theme: %s
%s

Requirements:
- Write a compelling caption (150-250 characters)
- Include a clear call-to-action
- Add 3-5 relevant hashtags
- Match the brand's %s tone
- Appeal to: %s

Generate ONLY the caption text (no additional commentary or labels).`,
		brand.Name,
		brand.Industry,
		brand.Tone,
		plan.TargetAudience,
		goalsStr,
		theme,
		themeInstructions,
		brand.Tone,
		plan.TargetAudience,
	)

	return prompt
}

// getThemeInstructions provides specific guidance for each theme
func (s *ContentStrategyService) getThemeInstructions(theme string) string {
	instructions := map[string]string{
		"product_highlights":    "Focus on product features, benefits, and what makes it special. Create desire and highlight value.",
		"brand_story":           "Share authentic stories about the brand's mission, values, or journey. Build emotional connection.",
		"tips":                  "Provide helpful, educational content that adds value. Position the brand as an expert.",
		"behind_the_scenes":     "Show the human side of the business. Create transparency and authenticity.",
		"customer_testimonials": "Highlight customer success stories and social proof. Build trust and credibility.",
		"promotional":           "Announce special offers, sales, or events. Create urgency and drive action.",
		"educational":           "Teach something valuable related to the industry. Establish thought leadership.",
		"community":             "Foster engagement and conversation. Make followers feel part of something.",
	}

	if instruction, exists := instructions[theme]; exists {
		return instruction
	}
	return "Create engaging, relevant content that resonates with the audience."
}
