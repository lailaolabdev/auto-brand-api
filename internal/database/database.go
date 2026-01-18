package database

import (
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB holds the database connection
var DB *gorm.DB

// Connect initializes the database connection
func Connect(databaseURL string, env string) error {
	var err error
	var logLevel logger.LogLevel

	// Set log level based on environment
	if env == "production" {
		logLevel = logger.Warn
	} else {
		logLevel = logger.Info
	}

	// Connect to database
	config := &gorm.Config{
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
		// Disable foreign key constraints during migration to avoid ordering issues
		DisableForeignKeyConstraintWhenMigrating: true,
	}

	// Set log level if not production
	if env != "production" {
		config.Logger = logger.Default.LogMode(logLevel)
	}

	DB, err = gorm.Open(postgres.Open(databaseURL), config)

	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	// Get underlying SQL database
	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %w", err)
	}

	// Set connection pool settings
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	// Test connection
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	log.Println("✅ Database connection established")

	return nil
}

// Migrate runs database migrations
func Migrate() error {
	log.Println("🔄 Running database migrations...")

	// AutoMigrate all models
	// Note: BrandAsset table removed - logos are stored directly in brand.logo_url
	err := DB.AutoMigrate(
		&models.User{},
		&models.BrandProfile{},
		&models.Product{},
		&models.Category{}, // Multi-level product categories
		&models.SocialConnection{},
		&models.ContentPlan{},
		&models.Post{},
		&models.PostRegeneration{},         // Post regeneration history (user feedback loop)
		&models.PostVersion{},              // Post version history (all generated versions)
		&models.PaymentTx{},
		&models.Conversation{},
		&models.ConversationMessage{},
		&models.Order{},
		&models.OrderItem{},
		&models.OrderStatusHistory{},
		&models.DeviceToken{},
		&models.Notification{},
		&models.NotificationPreference{},
		&models.InstantPostSession{},       // Instant post (quick AI content generation)
		&models.ContentPlanPricing{},       // Content plan pricing (LAK, THB, USD)
		&models.PromptTemplate{},           // AI prompt templates (Lao-focused)
		&models.HostImage{},                // Brand presenter/host images
		&models.PostConversation{},         // Chat-based post regeneration history
		&models.Job{},                      // Async job queue with progress tracking
		&models.JobProgressLog{},           // Job progress history logs
		// Plan Discovery Options (AI-guided content plan creation)
		&models.PlanPersona{},              // "Who are you?" options
		&models.PlanSuccessGoal{},          // "What would success look like?" options
		&models.PlanComfortLevel{},         // Camera comfort level options
		&models.PlanVisualStyle{},          // Visual style preference options
		&models.PlanPostingSchedule{},      // Posting schedule options
		&models.Industry{},                 // Business industry categories
		&models.BrandTone{},                // Brand communication tones
	)

	if err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	// Add unique constraint for SocialConnection (BrandID, Platform, ProviderAccountID)
	if err := DB.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_social_connections_unique 
		ON social_connections(brand_id, platform, provider_account_id)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create unique index (may already exist): %v", err)
	}

	// Add index for linked Facebook connections (Instagram linked to Facebook pages)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_social_connections_linked_fb 
		ON social_connections(linked_facebook_connection_id) 
		WHERE linked_facebook_connection_id IS NOT NULL
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create linked FB index: %v", err)
	}

	// Add index for connection status queries
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_social_connections_status 
		ON social_connections(brand_id, status)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create status index: %v", err)
	}

	// Add index for Facebook App ID (multi-environment support)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_social_connections_fb_app_id 
		ON social_connections(facebook_app_id)
		WHERE facebook_app_id IS NOT NULL
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create facebook_app_id index: %v", err)
	}

	// Add composite index for brand + app_id queries
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_social_connections_brand_app 
		ON social_connections(brand_id, facebook_app_id)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create brand_app index: %v", err)
	}

	// Add indexes for async content plan job processing
	log.Println("🔄 Creating indexes for content plan async jobs...")

	// Index for finding queued jobs (most important for worker performance)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_content_plans_queued 
		ON content_plans(status, created_at) 
		WHERE status = 'queued'
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create queued index: %v", err)
	}

	// Index for status queries (dashboard, monitoring)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_content_plans_status 
		ON content_plans(status)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create status index: %v", err)
	}

	// Index for brand + status queries (list plans for brand)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_content_plans_brand_status 
		ON content_plans(brand_id, status, created_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create brand_status index: %v", err)
	}

	// Indexes for AI Chatbot Conversations
	log.Println("🔄 Creating indexes for conversations...")

	// Index for finding conversations by customer
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_conversations_customer 
		ON conversations(brand_id, customer_platform_id, platform)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create conversations customer index: %v", err)
	}

	// Index for finding recent conversations
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_conversations_recent 
		ON conversations(brand_id, last_message_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create conversations recent index: %v", err)
	}

	// Index for conversation state queries
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_conversations_state 
		ON conversations(brand_id, state)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create conversations state index: %v", err)
	}

	// Index for messages by conversation
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_conversation_messages_conv 
		ON conversation_messages(conversation_id, created_at)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create messages conversation index: %v", err)
	}

	// Indexes for Orders (e-commerce)
	log.Println("🔄 Creating indexes for orders...")

	// Index for orders by brand
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_orders_brand 
		ON orders(brand_id, created_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create orders brand index: %v", err)
	}

	// Index for orders by status
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_orders_status 
		ON orders(brand_id, status)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create orders status index: %v", err)
	}

	// Index for orders by conversation (chatbot orders)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_orders_conversation 
		ON orders(conversation_id)
		WHERE conversation_id IS NOT NULL
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create orders conversation index: %v", err)
	}

	// Index for order items
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_order_items_order 
		ON order_items(order_id)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create order items index: %v", err)
	}

	// Indexes for Payments
	log.Println("🔄 Creating indexes for payments...")

	// Index for payments by order
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_payment_txs_order 
		ON payment_txs(order_id, created_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create payments order index: %v", err)
	}

	// Index for payments by brand
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_payment_txs_brand 
		ON payment_txs(brand_id, created_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create payments brand index: %v", err)
	}

	// Index for payment status queries
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_payment_txs_status 
		ON payment_txs(status)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create payments status index: %v", err)
	}

	// Index for finding pending payments by invoice
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_payment_txs_invoice 
		ON payment_txs(invoice_id)
		WHERE invoice_id IS NOT NULL AND invoice_id != ''
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create payments invoice index: %v", err)
	}

	// Index for finding payments by transaction ref
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_payment_txs_ref 
		ON payment_txs(transaction_ref)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create payments ref index: %v", err)
	}

	// Indexes for Notifications
	log.Println("🔄 Creating indexes for notifications...")

	// Index for user notifications (inbox)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_notifications_user 
		ON notifications(user_id, created_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create notifications user index: %v", err)
	}

	// Index for unread notifications
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_notifications_unread 
		ON notifications(user_id, is_read)
		WHERE is_read = false
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create notifications unread index: %v", err)
	}

	// Index for notification type filter
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_notifications_type 
		ON notifications(user_id, type)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create notifications type index: %v", err)
	}

	// Index for pending notifications (not sent)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_notifications_pending 
		ON notifications(is_sent, created_at)
		WHERE is_sent = false
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create notifications pending index: %v", err)
	}

	// Index for expired notifications cleanup
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_notifications_expires 
		ON notifications(expires_at)
		WHERE expires_at IS NOT NULL
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create notifications expires index: %v", err)
	}

	// Index for device tokens by user
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_device_tokens_user 
		ON device_tokens(user_id, is_active)
		WHERE is_active = true
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create device tokens user index: %v", err)
	}

	// Indexes for Products (auto-order system)
	log.Println("🔄 Creating indexes for products (auto-order)...")

	// Index for product SKU/code lookup (critical for auto-order)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_products_sku 
		ON products(brand_id, UPPER(sku))
		WHERE sku IS NOT NULL AND sku != ''
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create products sku index: %v", err)
	}

	// Index for product_code lookup
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_products_code 
		ON products(brand_id, UPPER(product_code))
		WHERE product_code IS NOT NULL AND product_code != ''
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create products code index: %v", err)
	}

	// Index for active products by brand
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_products_active 
		ON products(brand_id, status, sort_order)
		WHERE status = 'active'
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create products active index: %v", err)
	}

	// Index for low stock products
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_products_low_stock 
		ON products(brand_id, stock_quantity)
		WHERE track_inventory = true
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create products low stock index: %v", err)
	}

	// Index for orders by source (auto-order tracking)
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_orders_source 
		ON orders(brand_id, source, created_at DESC)
	`).Error; err != nil {
		log.Printf("⚠️ Warning: Could not create orders source index: %v", err)
	}

	log.Println("✅ Database migrations and indexes completed")

	// Seed plan discovery options if empty
	if err := seedPlanDiscoveryOptions(); err != nil {
		log.Printf("⚠️ Warning: Could not seed plan discovery options: %v", err)
	}

	// Seed persona-specific prompt templates if empty
	if err := seedPersonaPromptTemplates(); err != nil {
		log.Printf("⚠️ Warning: Could not seed persona prompt templates: %v", err)
	}

	// Seed industries and brand tones
	if err := seedIndustriesAndTones(); err != nil {
		log.Printf("⚠️ Warning: Could not seed industries and tones: %v", err)
	}

	return nil
}

// seedPlanDiscoveryOptions seeds the initial data for plan discovery flow
func seedPlanDiscoveryOptions() error {
	log.Println("🔄 Checking plan discovery seed data...")

	// ════════════════════════════════════════════════════════════════════
	// SEED 2-STEP PERSONA HIERARCHY (World Standard)
	// Step 1: Personal vs Business
	// Step 2: Specific sub-personas
	// ════════════════════════════════════════════════════════════════════
	
	// Check if we need to seed the 2-step hierarchy (check for top-level personas)
	var topLevelCount int64
	DB.Model(&models.PlanPersona{}).Where("is_top_level = ?", true).Count(&topLevelCount)
	
	if topLevelCount == 0 {
		log.Println("📝 Seeding 2-step persona hierarchy (World Standard)...")
		
		// Step 1: Create/Upsert TOP-LEVEL personas (Personal vs Business)
		personalParent := "personal"
		businessParent := "business"
		
		topLevelPersonas := []models.PlanPersona{
			{
				ID:          "personal",
				Emoji:       "👤",
				Title:       "Personal",
				Subtitle:    "I am the face of my brand",
				Description: "Content focuses on YOU as an individual - your expertise, journey, personality. Your face and story are the brand.",
				ExampleIntro: "I share my expertise and personal journey",
				PersonaType: "personal",
				IsTopLevel:  true,
				SortOrder:   1,
				IsActive:    true,
			},
			{
				ID:          "business",
				Emoji:       "🏢",
				Title:       "Business",
				Subtitle:    "My company/brand is the focus",
				Description: "Content focuses on your COMPANY - products, services, brand identity. The business is the star, not necessarily you.",
				ExampleIntro: "Our company provides value through products and services",
				PersonaType: "business",
				IsTopLevel:  true,
				SortOrder:   2,
				IsActive:    true,
			},
		}
		
		for _, p := range topLevelPersonas {
			if err := DB.Where("id = ?", p.ID).FirstOrCreate(&p).Error; err != nil {
				log.Printf("⚠️ Warning: Could not create top-level persona %s: %v", p.ID, err)
			}
		}
		log.Println("✅ Created top-level personas: Personal, Business")
		
		// Step 2: Create SUB-PERSONAS under each top-level
		subPersonas := []models.PlanPersona{
			// Under "Personal"
			{
				ID:          "personal_brand",
				Emoji:       "👔",
				Title:       "Expert & Thought Leader",
				Subtitle:    "CEO, Founder, Professional, Expert",
				Description: "Perfect for individuals who want to establish themselves as thought leaders in their industry",
				ExampleIntro: "I'm CEO of APPZAP, a data-driven restaurant ecosystem company",
				PersonaType: "personal",
				IsTopLevel:  false,
				ParentID:    &personalParent,
				SortOrder:   1,
				IsActive:    true,
			},
			{
				ID:          "content_creator",
				Emoji:       "🎨",
				Title:       "Content Creator",
				Subtitle:    "Influencer, Creator, Blogger",
				Description: "For creators who want to grow their following and engagement",
				ExampleIntro: "I create cooking videos and share recipes",
				PersonaType: "personal",
				IsTopLevel:  false,
				ParentID:    &personalParent,
				SortOrder:   2,
				IsActive:    true,
			},
			// Under "Business"
			{
				ID:          "business_brand",
				Emoji:       "🏢",
				Title:       "Business Brand",
				Subtitle:    "B2B, Tech Company, Startup, Corporate",
				Description: "Perfect for companies that want to build their BRAND identity. Content features your logo, brand story, customer success stories, and company culture - not necessarily a specific person.",
				ExampleIntro: "APPZAP is a data-driven restaurant ecosystem company providing POS, market platform, and supply chain solutions",
				PersonaType: "business",
				IsTopLevel:  false,
				ParentID:    &businessParent,
				SortOrder:   1,
				IsActive:    true,
			},
			{
				ID:          "product_sales",
				Emoji:       "🛒",
				Title:       "E-commerce & Retail",
				Subtitle:    "Online Shop, Product Sales, Retail",
				Description: "Ideal for businesses focused on promoting products and driving sales",
				ExampleIntro: "I sell handmade organic skincare products online",
				PersonaType: "business",
				IsTopLevel:  false,
				ParentID:    &businessParent,
				SortOrder:   2,
				IsActive:    true,
			},
			{
				ID:          "local_business",
				Emoji:       "🏠",
				Title:       "Local Business",
				Subtitle:    "Restaurant, Cafe, Salon, Service",
				Description: "Perfect for local businesses wanting to attract nearby customers",
				ExampleIntro: "I own a coffee shop in downtown Vientiane",
				PersonaType: "business",
				IsTopLevel:  false,
				ParentID:    &businessParent,
				SortOrder:   3,
				IsActive:    true,
			},
		}
		
		for _, p := range subPersonas {
			// Use Save to update if exists, create if not
			var existing models.PlanPersona
			if err := DB.Where("id = ?", p.ID).First(&existing).Error; err != nil {
				// Create new
				if err := DB.Create(&p).Error; err != nil {
					log.Printf("⚠️ Warning: Could not create sub-persona %s: %v", p.ID, err)
				} else {
					log.Printf("✅ Created sub-persona: %s", p.ID)
				}
			} else {
				// Update existing with new hierarchy fields
				if err := DB.Model(&existing).Updates(map[string]interface{}{
					"emoji":       p.Emoji,
					"title":       p.Title,
					"subtitle":    p.Subtitle,
					"description": p.Description,
					"persona_type": p.PersonaType,
					"is_top_level": p.IsTopLevel,
					"parent_id":   p.ParentID,
					"sort_order":  p.SortOrder,
				}).Error; err != nil {
					log.Printf("⚠️ Warning: Could not update sub-persona %s: %v", p.ID, err)
				} else {
					log.Printf("✅ Updated sub-persona: %s (added hierarchy)", p.ID)
				}
			}
		}
		
		log.Println("✅ 2-step persona hierarchy seeded successfully!")
	} else {
		log.Println("✅ 2-step persona hierarchy already exists")
	}

	// Seed Success Goals
	var goalCount int64
	DB.Model(&models.PlanSuccessGoal{}).Count(&goalCount)
	if goalCount == 0 {
		log.Println("📝 Seeding plan success goals...")
		goals := []models.PlanSuccessGoal{
			{ID: "brand_awareness", Emoji: "🌟", Title: "Everyone Knows My Name", Subtitle: "Build recognition & visibility", Description: "Focus on getting your name and brand in front of as many people as possible", RecommendedFrequency: "1_per_day", SortOrder: 1, IsActive: true},
			{ID: "drive_sales", Emoji: "💰", Title: "My Sales Go Through The Roof", Subtitle: "Convert followers to customers", Description: "Strategic content designed to showcase products and drive purchase decisions", RecommendedFrequency: "2_per_day", SortOrder: 2, IsActive: true},
			{ID: "build_authority", Emoji: "🎯", Title: "I'm THE Expert In My Field", Subtitle: "Establish thought leadership", Description: "Position yourself as the go-to expert that everyone trusts and respects", RecommendedFrequency: "1_per_day", SortOrder: 3, IsActive: true},
			{ID: "grow_business", Emoji: "📈", Title: "My Business Grows Bigger", Subtitle: "Scale and expand reach", Description: "Content strategy focused on sustainable growth and expansion", RecommendedFrequency: "1_per_day", SortOrder: 4, IsActive: true},
		}
		if err := DB.Create(&goals).Error; err != nil {
			return err
		}
	}

	// Seed Comfort Levels
	var comfortCount int64
	DB.Model(&models.PlanComfortLevel{}).Count(&comfortCount)
	if comfortCount == 0 {
		log.Println("📝 Seeding plan comfort levels...")
		levels := []models.PlanComfortLevel{
			{ID: "love_camera", Emoji: "😊", Title: "Love It! Show My Face", Subtitle: "I'm comfortable appearing in content", ImageStyleHint: "Include person in images, professional headshots, speaking poses, lifestyle shots with face visible", ContentStyleHint: "Personal stories, talking-head style content, face-to-face testimonials", SortOrder: 1, IsActive: true},
			{ID: "sometimes", Emoji: "😐", Title: "Sometimes, Not Always", Subtitle: "Mix of personal and product-focused", ImageStyleHint: "Mix of product shots and occasional lifestyle images, silhouette shots, side profile acceptable", ContentStyleHint: "Balance between personal insights and product/service focused content", SortOrder: 2, IsActive: true},
			{ID: "behind_scenes", Emoji: "😅", Title: "Prefer To Stay Behind The Scenes", Subtitle: "Focus on my work, not me", ImageStyleHint: "Product-only images, workspace shots, hands-only images, no face required, team shots from behind", ContentStyleHint: "Behind-the-scenes content, product showcases, industry insights, quotes and graphics", SortOrder: 3, IsActive: true},
		}
		if err := DB.Create(&levels).Error; err != nil {
			return err
		}
	}

	// Seed Visual Styles
	var styleCount int64
	DB.Model(&models.PlanVisualStyle{}).Count(&styleCount)
	if styleCount == 0 {
		log.Println("📝 Seeding plan visual styles...")
		styles := []models.PlanVisualStyle{
			{ID: "clean_professional", Emoji: "✨", Title: "Clean & Professional", Subtitle: "Minimalist, corporate, trustworthy", PreviewImageURL: "https://images.unsplash.com/photo-1497366216548-37526070297c?w=400", ImagePromptHints: "Clean white background, minimalist design, professional lighting, corporate aesthetic, sharp focus", FontStyle: "modern", SortOrder: 1, IsActive: true},
			{ID: "bold_colorful", Emoji: "🎨", Title: "Bold & Colorful", Subtitle: "Eye-catching, energetic, playful", PreviewImageURL: "https://images.unsplash.com/photo-1558618666-fcd25c85cd64?w=400", ImagePromptHints: "Vibrant colors, dynamic composition, bold contrast, energetic mood, playful elements", FontStyle: "playful", SortOrder: 2, IsActive: true},
			{ID: "warm_friendly", Emoji: "☀️", Title: "Warm & Friendly", Subtitle: "Approachable, cozy, authentic", PreviewImageURL: "https://images.unsplash.com/photo-1556745757-8d76bdb6984b?w=400", ImagePromptHints: "Warm tones, natural lighting, cozy atmosphere, authentic feel, soft shadows", FontStyle: "friendly", SortOrder: 3, IsActive: true},
			{ID: "dark_elegant", Emoji: "🌙", Title: "Dark & Elegant", Subtitle: "Sophisticated, luxury, premium", PreviewImageURL: "https://images.unsplash.com/photo-1557683316-973673baf926?w=400", ImagePromptHints: "Dark background, elegant lighting, premium feel, sophisticated composition, gold accents", FontStyle: "elegant", SortOrder: 4, IsActive: true},
		}
		if err := DB.Create(&styles).Error; err != nil {
			return err
		}
	}

	// Seed Posting Schedules
	var scheduleCount int64
	DB.Model(&models.PlanPostingSchedule{}).Count(&scheduleCount)
	if scheduleCount == 0 {
		log.Println("📝 Seeding plan posting schedules...")
		schedules := []models.PlanPostingSchedule{
			{ID: "light", Title: "Light (1/day)", PostsPerDay: 1, PostingTimes: []string{"19:00"}, BestFor: []string{"personal_brand", "build_authority"}, Description: "Perfect for building thought leadership without overwhelming your audience", SortOrder: 1, IsActive: true},
			{ID: "moderate", Title: "Moderate (2/day)", PostsPerDay: 2, PostingTimes: []string{"09:00", "19:00"}, BestFor: []string{"product_sales", "drive_sales"}, Description: "Ideal balance for product promotion - morning awareness, evening purchase intent", SortOrder: 2, IsActive: true},
			{ID: "active", Title: "Active (3/day)", PostsPerDay: 3, PostingTimes: []string{"09:00", "13:00", "19:00"}, BestFor: []string{"content_creator", "brand_awareness"}, Description: "Maximum visibility for rapid growth and engagement", SortOrder: 3, IsActive: true},
		}
		if err := DB.Create(&schedules).Error; err != nil {
			return err
		}
	}

	log.Println("✅ Plan discovery seed data ready")
	return nil
}

// seedPersonaPromptTemplates seeds persona-specific prompt templates for AI content generation
func seedPersonaPromptTemplates() error {
	log.Println("🔄 Checking persona prompt templates seed data...")

	// Check if all 5 persona templates exist (now including business_brand)
	requiredPersonas := []string{"personal_brand", "product_sales", "content_creator", "local_business", "business_brand"}
	var existingPersonas []string
	DB.Model(&models.PromptTemplate{}).
		Where("persona_id IS NOT NULL AND persona_id != ''").
		Distinct().
		Pluck("persona_id", &existingPersonas)
	
	allExist := true
	for _, p := range requiredPersonas {
		found := false
		for _, e := range existingPersonas {
			if e == p {
				found = true
				break
			}
		}
		if !found {
			allExist = false
			break
		}
	}
	
	if allExist {
		log.Println("✅ All persona prompt templates already exist (including business_brand)")
		return nil
	}

	log.Println("📝 Seeding persona-specific prompt templates...")

	templates := []models.PromptTemplate{
		// PERSONA 1: PERSONAL BRAND (CEO, Founder, Expert)
		{
			Name:        "Personal Brand - Thought Leadership (Lao)",
			Description: "Template for CEOs, founders, and experts sharing industry insights and personal journey",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    "thought_leadership",
			Language:    models.LanguageLao,
			PersonaID:   models.PersonaPersonalBrand,
			TextPromptTemplate: `ທ່ານເປັນນັກສ້າງເນື້ອຫາ Personal Branding ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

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

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "professional",
			TextStyle: "storytelling",
			ImagePromptTemplate: `Professional personal branding photography for social media in Laos.

SUBJECT: A confident professional {host_gender} leader
Industry: {industry}
Mood: Authoritative, approachable, inspiring

SCENE: Professional portrait or lifestyle shot. The person is the focus (NOT products). Modern office, conference, or inspirational setting. Body language shows confidence and expertise.

STYLE: High-end professional photography. Clean, modern aesthetic. Warm, inviting lighting. Background: modern workspace or neutral gradient. Colors: professional but approachable.

TECHNICAL: High resolution (1080x1080). Sharp focus on face/person. Professional lighting. Social media optimized.

DO NOT include: products, price tags, promotional text, sales messaging, cluttered backgrounds`,
			ImageStyle: "professional portrait photography",
			Lighting:   "warm professional lighting",
			Background: "modern workspace",
			IsActive:   true,
			IsDefault:  true,
			SortOrder:  1,
		},

		// PERSONA 2: PRODUCT SALES (Shop Owner, E-commerce)
		{
			Name:        "Product Sales - E-commerce Promotion (Lao)",
			Description: "Template for shop owners and e-commerce selling products",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    models.PostTypeProductShowcase,
			Language:    models.LanguageLao,
			PersonaID:   models.PersonaProductSales,
			TextPromptTemplate: `ທ່ານເປັນນັກສ້າງເນື້ອຫາຂາຍສິນຄ້າມືອາຊີບສຳລັບຕະຫຼາດລາວ.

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

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "persuasive",
			TextStyle: "benefits-focused",
			ImagePromptTemplate: `Professional product photography for e-commerce/sales in Laos.

PRODUCT: {product_name}
Brand: {brand_name}
Price: {product_price}

SCENE: Hero product shot. Product is the main focus. Clean, professional backdrop. Props that enhance the product appeal.

STYLE: Commercial product photography. Eye-catching, sales-focused. Vibrant, attractive colors. Professional studio lighting. Include price badge or promo text in Lao.

TEXT OVERLAYS: Product name in elegant Lao font. Price: "💰 ລາຄາ {product_price}". Brand logo placement.

TECHNICAL: High resolution (1080x1080). Sharp focus on product. Professional lighting. E-commerce optimized.`,
			ImageStyle: "commercial product photography",
			Lighting:   "professional studio lighting",
			Background: "clean white or gradient",
			IsActive:   true,
			IsDefault:  true,
			SortOrder:  2,
		},

		// PERSONA 3: CONTENT CREATOR (Influencer, Entertainer)
		{
			Name:        "Content Creator - Engaging Content (Lao)",
			Description: "Template for influencers and content creators building audience engagement",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    "entertainment",
			Language:    models.LanguageLao,
			PersonaID:   models.PersonaContentCreator,
			TextPromptTemplate: `ທ່ານເປັນນັກສ້າງເນື້ອຫາ Content Creator ມືອາຊີບສຳລັບຕະຫຼາດລາວ.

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

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "fun",
			TextStyle: "engaging",
			ImagePromptTemplate: `Creative content creator photography for social media in Laos.

SUBJECT: A dynamic content creator
Personality: Fun, engaging, relatable
Niche: {industry}

SCENE: Lifestyle or creative setting. Dynamic, eye-catching composition. Trending aesthetic. Creator actively engaged (filming, creating, interacting).

STYLE: Instagram/TikTok aesthetic. Vibrant, trendy colors. Creative angles. Good lighting (natural or ring light). Background: aesthetic lifestyle setting.

TECHNICAL: High resolution (1080x1080). Social media optimized. Scroll-stopping visual. Bright, energetic mood.

DO NOT include: boring corporate style, product focus, sales messaging, price tags`,
			ImageStyle: "lifestyle creative photography",
			Lighting:   "natural or ring light",
			Background: "aesthetic lifestyle setting",
			IsActive:   true,
			IsDefault:  true,
			SortOrder:  3,
		},

		// PERSONA 4: LOCAL BUSINESS (Restaurant, Shop, Service)
		{
			Name:        "Local Business - Community Focus (Lao)",
			Description: "Template for local restaurants, shops, and services connecting with community",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    "local_promotion",
			Language:    models.LanguageLao,
			PersonaID:   models.PersonaLocalBusiness,
			TextPromptTemplate: `ທ່ານເປັນນັກສ້າງເນື້ອຫາສຳລັບທຸລະກິດທ້ອງຖິ່ນໃນລາວ.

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

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "warm",
			TextStyle: "community-focused",
			ImagePromptTemplate: `Authentic local business photography for social media in Laos.

BUSINESS: {brand_name}
Type: {industry}
Location: Laos

SCENE: Showcase the local business environment. Storefront, interior, or staff interaction. Natural, inviting atmosphere. Local products or services. Community and local charm.

STYLE: Warm, inviting, community-focused. Authentic, candid photography. Natural, welcoming lighting. Show the unique atmosphere. Include elements that convey local charm.

TECHNICAL: High resolution (1080x1080). Clear focus on key elements. Warm, natural colors. Authentic feel.

Emphasize: Local charm, community feel, welcoming atmosphere`,
			ImageStyle: "authentic local photography",
			Lighting:   "warm natural lighting",
			Background: "local business environment",
			IsActive:   true,
			IsDefault:  true,
			SortOrder:  4,
		},

		// PERSONA 5: BUSINESS BRAND (B2B, Tech Company, Corporate)
		{
			Name:        "Business Brand - Corporate/B2B (Lao)",
			Description: "Template for companies building business brand identity without personal face",
			Category:    models.CategoryGeneral,
			Platform:    "facebook",
			PostType:    "corporate_branding",
			Language:    models.LanguageLao,
			PersonaID:   models.PersonaBusinessBrand,
			TextPromptTemplate: `ທ່ານເປັນນັກສ້າງເນື້ອຫາ Business Branding ມືອາຊີບສຳລັບບໍລິສັດໃນລາວ.

===== ຂໍ້ມູນບໍລິສັດ =====
- ຊື່ບໍລິສັດ/ແບຣນ: {brand_name}
- ອຸດສາຫະກຳ: {industry}
- ລາຍລະອຽດ: {brand_description}
- ເປົ້າໝາຍ: ສ້າງ Brand Identity ໃຫ້ບໍລິສັດເປັນທີ່ຮູ້ຈັກ ແລະ ໜ້າເຊື່ອຖື

===== ຫົວຂໍ້ເນື້ອຫາ: {theme} =====

===== ໜ້າວຽກ =====
ສ້າງຄຳບັນຍາຍພາສາລາວສຳລັບ Business Brand Post.

ຄຳແນະນຳ:
1. ✅ ເນັ້ນຈຸດເດັ່ນ ແລະ ຄຸນຄ່າຂອງບໍລິສັດ
2. ✅ ແບ່ງປັນຂ່າວສານ, ຄວາມສຳເລັດ, case studies
3. ✅ ສ້າງຄວາມໜ້າເຊື່ອຖື ແລະ ຄວາມເປັນມືອາຊີບ
4. ✅ ເລົ່າເລື່ອງບໍລິສັດ, ວັດທະນະທຳອົງກອນ
5. ✅ ໃຊ້ຂໍ້ມູນ ແລະ ສະຖິຕິເພື່ອສ້າງຄວາມໜ້າເຊື່ອຖື
6. ❌ ບໍ່ຕ້ອງມີຄົນ ຫຼື ໜ້າຄົນເປັນຈຸດໂຟກັສ
7. ❌ ບໍ່ຂາຍສິນຄ້າໂດຍກົງ (ເວັ້ນເສຍແຕ່ເປັນຫົວຂໍ້ product launch)

ຮູບແບບການຂຽນ:
- ໃຊ້ emoji 2-3 ອັນ ທີ່ເປັນມືອາຊີບ (🏢💡🎯📈✨)
- ໃສ່ hashtag ພາສາລາວ 3-5 ອັນ ກ່ຽວກັບ industry ແລະ business
- ຂຽນໃນໂຕນ corporate ແຕ່ເຂົ້າເຖິງງ່າຍ
- ສ້າງຄວາມຮູ້ສຶກເປັນບໍລິສັດທີ່ໜ້າເຊື່ອຖື ແລະ ທັນສະໄໝ

ກະລຸນາສ້າງຄຳບັນຍາຍດຽວເທົ່ານັ້ນ, ບໍ່ຕ້ອງອະທິບາຍ.`,
			TextTone:  "corporate professional",
			TextStyle: "business storytelling",
			ImagePromptTemplate: `Professional corporate branding photography for B2B/tech company in Laos.

COMPANY: {brand_name}
Industry: {industry}
Description: {brand_description}

IMPORTANT: This is BUSINESS branding, NOT personal branding. Focus on the COMPANY, not individual people.

SCENE: Corporate environment showcasing the business. Options:
- Modern office space with brand elements
- Product/service visualization with company logo
- Data visualization, infographics, tech elements
- Team collaboration (no individual faces as focus)
- Industry-relevant professional setting

STYLE: Corporate, professional, tech-forward. Clean, modern aesthetic. Brand colors prominent. Company logo integration. Data-driven, innovative feel.

VISUAL ELEMENTS:
- Company logo placement
- Brand colors
- Modern typography
- Tech/data elements if relevant
- Professional graphics

TECHNICAL: High resolution (1080x1080). Sharp, professional quality. Corporate aesthetic. Clean composition.

DO NOT include: Individual faces as main subject, personal branding style, selfie-style shots, casual lifestyle imagery, product prices`,
			ImageStyle: "corporate professional photography",
			Lighting:   "professional studio/office lighting",
			Background: "modern corporate/tech environment",
			IsActive:   true,
			IsDefault:  true,
			SortOrder:  5,
		},
	}

	for _, tmpl := range templates {
		// Check if template already exists for this persona
		var existing models.PromptTemplate
		result := DB.Where("persona_id = ? AND platform = ? AND language = ?", tmpl.PersonaID, tmpl.Platform, tmpl.Language).First(&existing)
		if result.Error == nil {
			log.Printf("⏭️ Persona template already exists: %s", tmpl.Name)
			continue
		}
		
		if err := DB.Create(&tmpl).Error; err != nil {
			log.Printf("⚠️ Failed to create template %s: %v", tmpl.Name, err)
			continue
		}
		log.Printf("✅ Created persona template: %s (persona=%s)", tmpl.Name, tmpl.PersonaID)
	}

	log.Println("✅ Persona prompt templates seed data ready")
	return nil
}

// seedIndustriesAndTones seeds the initial industry and brand tone options
func seedIndustriesAndTones() error {
	log.Println("🔄 Checking industries and brand tones seed data...")

	// Seed Industries
	var industryCount int64
	DB.Model(&models.Industry{}).Count(&industryCount)
	if industryCount == 0 {
		log.Println("📝 Seeding industries...")
		industries := []models.Industry{
			{ID: "technology", Emoji: "💻", Name: "Technology & Software", Description: "Tech companies, apps, SaaS, IT services", SortOrder: 1, IsActive: true},
			{ID: "food_beverage", Emoji: "🍔", Name: "Food & Beverage", Description: "Restaurants, cafes, food products, catering", SortOrder: 2, IsActive: true},
			{ID: "fashion_beauty", Emoji: "👗", Name: "Fashion & Beauty", Description: "Clothing, accessories, cosmetics, skincare", SortOrder: 3, IsActive: true},
			{ID: "health_wellness", Emoji: "🏥", Name: "Health & Wellness", Description: "Healthcare, fitness, nutrition, mental health", SortOrder: 4, IsActive: true},
			{ID: "education", Emoji: "📚", Name: "Education & Training", Description: "Schools, courses, tutoring, e-learning", SortOrder: 5, IsActive: true},
			{ID: "finance", Emoji: "💰", Name: "Finance & Banking", Description: "Banks, investment, insurance, fintech", SortOrder: 6, IsActive: true},
			{ID: "real_estate", Emoji: "🏠", Name: "Real Estate & Property", Description: "Property sales, rentals, construction", SortOrder: 7, IsActive: true},
			{ID: "travel_hospitality", Emoji: "✈️", Name: "Travel & Hospitality", Description: "Hotels, tours, airlines, travel agencies", SortOrder: 8, IsActive: true},
			{ID: "retail_ecommerce", Emoji: "🛒", Name: "Retail & E-commerce", Description: "Online shops, retail stores, marketplaces", SortOrder: 9, IsActive: true},
			{ID: "agriculture", Emoji: "🌾", Name: "Agriculture & Farming", Description: "Farming, livestock, agricultural products", SortOrder: 10, IsActive: true},
			{ID: "manufacturing", Emoji: "🏭", Name: "Manufacturing & Industry", Description: "Factories, production, industrial goods", SortOrder: 11, IsActive: true},
			{ID: "entertainment", Emoji: "🎬", Name: "Entertainment & Media", Description: "Music, movies, gaming, content creation", SortOrder: 12, IsActive: true},
			{ID: "professional_services", Emoji: "💼", Name: "Professional Services", Description: "Consulting, legal, accounting, marketing", SortOrder: 13, IsActive: true},
			{ID: "automotive", Emoji: "🚗", Name: "Automotive", Description: "Car sales, repairs, parts, dealerships", SortOrder: 14, IsActive: true},
			{ID: "home_services", Emoji: "🔧", Name: "Home Services", Description: "Cleaning, repairs, renovation, interior design", SortOrder: 15, IsActive: true},
			{ID: "sports_fitness", Emoji: "⚽", Name: "Sports & Fitness", Description: "Gyms, sports equipment, coaching", SortOrder: 16, IsActive: true},
			{ID: "art_creative", Emoji: "🎨", Name: "Art & Creative", Description: "Art, photography, design, crafts", SortOrder: 17, IsActive: true},
			{ID: "nonprofit", Emoji: "❤️", Name: "Non-profit & NGO", Description: "Charities, foundations, social causes", SortOrder: 18, IsActive: true},
			{ID: "other", Emoji: "📦", Name: "Other", Description: "Other industries not listed above", SortOrder: 99, IsActive: true},
		}
		if err := DB.Create(&industries).Error; err != nil {
			log.Printf("⚠️ Warning: Failed to seed industries: %v", err)
		} else {
			log.Println("✅ Industries seeded successfully")
		}
	} else {
		log.Println("✅ Industries already exist")
	}

	// Seed Brand Tones
	var toneCount int64
	DB.Model(&models.BrandTone{}).Count(&toneCount)
	if toneCount == 0 {
		log.Println("📝 Seeding brand tones...")
		tones := []models.BrandTone{
			{ID: "friendly", Emoji: "😊", Name: "Friendly", Description: "Warm, approachable, conversational", SortOrder: 1, IsActive: true},
			{ID: "professional", Emoji: "💼", Name: "Professional", Description: "Formal, business-like, authoritative", SortOrder: 2, IsActive: true},
			{ID: "playful", Emoji: "🎉", Name: "Playful", Description: "Fun, lighthearted, energetic", SortOrder: 3, IsActive: true},
			{ID: "inspirational", Emoji: "✨", Name: "Inspirational", Description: "Motivating, uplifting, empowering", SortOrder: 4, IsActive: true},
			{ID: "educational", Emoji: "📖", Name: "Educational", Description: "Informative, helpful, teaching", SortOrder: 5, IsActive: true},
			{ID: "luxury", Emoji: "👑", Name: "Luxury & Premium", Description: "Sophisticated, elegant, exclusive", SortOrder: 6, IsActive: true},
			{ID: "casual", Emoji: "😎", Name: "Casual", Description: "Relaxed, informal, easygoing", SortOrder: 7, IsActive: true},
			{ID: "bold", Emoji: "🔥", Name: "Bold & Direct", Description: "Confident, assertive, impactful", SortOrder: 8, IsActive: true},
			{ID: "caring", Emoji: "💝", Name: "Caring & Empathetic", Description: "Understanding, supportive, nurturing", SortOrder: 9, IsActive: true},
			{ID: "humorous", Emoji: "😂", Name: "Humorous", Description: "Witty, funny, entertaining", SortOrder: 10, IsActive: true},
		}
		if err := DB.Create(&tones).Error; err != nil {
			log.Printf("⚠️ Warning: Failed to seed brand tones: %v", err)
		} else {
			log.Println("✅ Brand tones seeded successfully")
		}
	} else {
		log.Println("✅ Brand tones already exist")
	}

	log.Println("✅ Industries and brand tones seed data ready")
	return nil
}

// Close closes the database connection
func Close() error {
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// GetDB returns the database instance
func GetDB() *gorm.DB {
	return DB
}
