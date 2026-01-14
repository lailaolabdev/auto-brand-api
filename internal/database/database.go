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
