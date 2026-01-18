package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/digital-artisan/auto-brand-api/internal/config"
	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/handlers"
	"github.com/digital-artisan/auto-brand-api/internal/jobs"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("❌ Failed to load configuration: %v", err)
	}

	// Connect to database
	if err := database.Connect(cfg.DatabaseURL, cfg.Env); err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}
	defer database.Close()

	// Run migrations
	if err := database.Migrate(); err != nil {
		log.Fatalf("❌ Failed to run migrations: %v", err)
	}

	// Seed default pricing (idempotent - adds missing entries)
	if err := handlers.SeedDefaultPricing(database.GetDB()); err != nil {
		log.Printf("⚠️ Failed to seed pricing: %v", err)
	}

	// Seed default Lao prompt templates (idempotent)
	handlers.SeedPromptTemplates(database.GetDB())

	// Initialize Redis
	if err := services.InitRedis(cfg.RedisURL); err != nil {
		log.Fatalf("❌ Failed to connect to Redis: %v", err)
	}
	defer services.CloseRedis()

	// Initialize S3 service
	s3Service, err := services.NewS3Service(
		cfg.S3AccessKey,
		cfg.S3SecretKey,
		cfg.S3Bucket,
		cfg.S3Region,
	)
	if err != nil {
		log.Printf("⚠️ S3 initialization failed: %v", err)
	}

	// Initialize SMS service
	smsService := services.NewSMSService(cfg.SMSAPIKey)

	// ======================================================
	// Initialize AI Services (Development vs Production)
	// ======================================================
	// AI_PROVIDER: "gemini" (simple API key, development) or "vertex" (service account, production)
	log.Printf("🤖 AI Provider: %s", cfg.AIProvider)

	// Initialize AI service (text generation using configured model)
	aiService, err := services.NewAIService(cfg.GeminiAPIKey, cfg.GeminiModel)
	if err != nil {
		log.Printf("⚠️ AI service initialization failed: %v", err)
	}
	defer func() {
		if aiService != nil {
			aiService.Close()
		}
	}()

	// Initialize image generation service based on provider
	var geminiImageService *services.GeminiImageService
	var vertexAIService *services.VertexAIService

	if cfg.AIProvider == "vertex" {
		// Production: Use Vertex AI with service account authentication
		log.Println("🚀 Using Vertex AI for PRODUCTION")
		vertexConfig := &services.VertexAIConfig{
			ProjectID:  cfg.VertexProjectID,
			Location:   cfg.VertexLocation,
			TextModel:  cfg.VertexTextModel,
			ImageModel: cfg.VertexImageModel,
		}
		vertexAIService, err = services.NewVertexAIService(vertexConfig, s3Service)
		if err != nil {
			log.Printf("⚠️ Vertex AI initialization failed: %v (falling back to Gemini API)", err)
			// Fallback to Gemini API
			geminiImageService, err = services.NewGeminiImageService(cfg.GeminiAPIKey, cfg.GeminiModel, cfg.GeminiImageModel, s3Service)
			if err != nil {
				log.Fatalf("❌ FATAL: Failed to initialize Gemini Image Service: %v", err)
			}
		}
	} else {
		// Development: Use simple Gemini API with API key
		log.Println("🔧 Using Gemini API for DEVELOPMENT")
		geminiImageService, err = services.NewGeminiImageService(cfg.GeminiAPIKey, cfg.GeminiModel, cfg.GeminiImageModel, s3Service)
		if err != nil {
			log.Fatalf("❌ FATAL: Failed to initialize Gemini Image Service: %v", err)
		}
	}

	// Log active image service
	if vertexAIService != nil && vertexAIService.IsConfigured() {
		log.Printf("✅ Image generation: Vertex AI (Imagen 3) - Production Ready")
	} else if geminiImageService != nil {
		log.Printf("✅ Image generation: Gemini API - Development Mode")
	}

	// Initialize Facebook service
	facebookService := services.NewFacebookService(
		cfg.Facebook.AppID,
		cfg.Facebook.AppSecret,
		cfg.Facebook.GraphAPIVersion,
	)
	if facebookService.IsConfigured() {
		log.Println("✅ Facebook service initialized")
	} else {
		log.Println("⚠️ Facebook service not configured (set FACEBOOK_APP_ID and FACEBOOK_APP_SECRET)")
	}

	// Initialize TikTok service
	tiktokService := services.NewTikTokService(
		cfg.TikTok.ClientKey,
		cfg.TikTok.ClientSecret,
		cfg.TikTok.RedirectURI,
		cfg.TikTok.Scopes,
	)
	if tiktokService.IsConfigured() {
		log.Println("✅ TikTok service initialized")
	} else {
		log.Println("⚠️ TikTok service not configured (set TIKTOK_CLIENT_KEY and TIKTOK_CLIENT_SECRET)")
	}

	// Initialize Conversation AI service (for chatbot)
	var conversationAIService *services.ConversationAIService
	if aiService != nil && aiService.GetClient() != nil {
		conversationAIService = services.NewConversationAIService(aiService.GetClient())
		log.Println("✅ Conversation AI service initialized")
	} else {
		log.Println("⚠️ Conversation AI service not initialized (AI service unavailable)")
	}

	// Initialize Webhook Queue Service (Redis-based for scalability)
	webhookQueueService := services.NewWebhookQueueService()
	log.Println("✅ Webhook queue service initialized (Redis)")

	// Initialize Phapay payment service (Laos)
	phapayService := services.NewPhapayService(cfg.Phapay)
	if phapayService.IsConfigured() {
		log.Println("✅ Phapay payment service initialized")
	} else {
		log.Println("⚠️ Phapay payment service not configured (will use mock payments)")
	}

	// Initialize Notification service (FCM Push Notifications)
	notificationService := services.NewNotificationService(&cfg.FCM, database.GetDB())
	if notificationService.IsConfigured() {
		log.Println("✅ Notification service initialized (FCM)")
	} else {
		log.Println("⚠️ Notification service not configured (will use mock notifications)")
	}

	// Initialize Notification Queue service
	notificationQueueService := services.NewNotificationQueueService()

	// Initialize Auto-Order service (for product code detection and auto-ordering)
	autoOrderService := services.NewAutoOrderService()
	log.Println("✅ Auto-order service initialized (product code detection)")

	// ======================================================
	// Initialize Redis-backed WebSocket Hub (Production-Ready)
	// ======================================================
	// This enables horizontal scaling with multiple server instances:
	// - Sessions stored in Redis (survives server restarts)
	// - Pub/Sub for cross-server message broadcasting
	// - Automatic cleanup of stale sessions
	// - Supports millions of concurrent connections
	wsHub := services.GetWebSocketHub()

	// Create Redis WebSocket session store with production config
	redisWSConfig := services.DefaultRedisWSConfig()
	log.Printf("📡 [WEBSOCKET] Initializing Redis-backed WebSocket hub (server: %s)", redisWSConfig.ServerID)

	redisWSStore := services.NewRedisWSSessionStore(services.RedisClient, redisWSConfig)

	// Initialize hub with Redis backend
	if err := wsHub.InitializeWithRedis(redisWSStore); err != nil {
		log.Fatalf("❌ Failed to initialize WebSocket hub with Redis: %v", err)
	}
	defer wsHub.Stop() // Graceful shutdown

	log.Println("✅ WebSocket hub initialized with Redis backend (production-ready)")
	log.Println("   📊 Features: Cross-server broadcasting, Session persistence, Auto-cleanup")

	// Initialize cron scheduler
	scheduler := jobs.NewScheduler()

	// Register AI generation job (runs daily at 2 AM)
	// Note: Job will register even if AI service is not configured
	// It will log warnings when it can't perform AI operations
	aiGenJob := jobs.NewAIGenerationJob(aiService, s3Service)
	if addErr := scheduler.AddJob(aiGenJob); addErr != nil {
		log.Printf("⚠️ Failed to register AI generation job: %v", addErr)
	}

	// Register social posting job (runs every 10 minutes)
	postingJob := jobs.NewSocialPostingJob(cfg.JWTSecret, facebookService, tiktokService)
	if addErr := scheduler.AddJob(postingJob); addErr != nil {
		log.Printf("⚠️ Failed to register social posting job: %v", addErr)
	}

	// Start the scheduler
	scheduler.Start()
	defer scheduler.Stop()

	// Initialize content strategy service for async content plan generation
	strategyService := services.NewContentStrategyService(aiService)

	// Initialize instant post service for quick AI content generation and posting
	instantPostService := services.NewInstantPostService(
		database.GetDB(),
		aiService,
		s3Service,
		facebookService,
		cfg.JWTSecret,
	)
	log.Println("✅ Instant post service initialized")

	// 🔄 Content Plan Worker (Redis-based queue)
	// Uses Redis queue for instant job pickup with WebSocket progress updates
	// Uses Gemini 2.0 Flash (Nano Banana) for image generation
	// Production note: For high-scale, deploy workers as separate services
	contentPlanWorker := jobs.NewContentPlanWorker(strategyService, aiService, geminiImageService, notificationService, s3Service)
	contentPlanWorker.Start()
	defer contentPlanWorker.Stop()
	log.Println("✅ Content plan background worker started (Redis queue + Gemini image generation)")

	// 🔄 Post Regeneration Worker (Database-based queue)
	// Processes async post regeneration jobs from SendChatMessageAsync endpoint
	// Sends real-time progress updates via WebSocket
	jobService := services.NewJobService(database.GetDB(), wsHub)
	postJobExecutor := services.NewPostJobExecutor(database.GetDB(), jobService, aiService, geminiImageService)
	postJobWorker := services.NewPostJobWorker(postJobExecutor)
	go postJobWorker.Start(context.Background())
	defer postJobWorker.Stop()
	log.Println("✅ Post regeneration worker started (async job processing with WebSocket updates)")

	// Initialize Fiber app
	app := fiber.New(fiber.Config{
		AppName:      "Digital Artisan API",
		ErrorHandler: customErrorHandler,
		BodyLimit:    10 * 1024 * 1024, // 10MB for file uploads
	})

	// Middleware
	app.Use(recover.New())
	app.Use(logger.New(logger.Config{
		Format: "[${time}] ${status} - ${method} ${path} (${latency})\n",
	}))
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowMethods: "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
	}))

	// Initialize and start Webhook Worker (processes messages from Redis queue)
	// This worker can handle millions of messages
	// Now includes: auto-order detection, WebSocket broadcasting, push notifications
	webhookWorker := jobs.NewWebhookWorker(
		webhookQueueService,
		facebookService,
		conversationAIService,
		autoOrderService,         // NEW: Auto-order detection and creation
		notificationService,      // NEW: Push notifications
		notificationQueueService, // NEW: Notification queue
		cfg.JWTSecret,            // encryption key for tokens
		3,                        // number of worker goroutines
	)
	webhookWorker.Start()
	defer webhookWorker.Stop()
	log.Println("✅ Webhook worker started (3 goroutines, with auto-order + notifications)")

	// Initialize and start Notification Worker (sends push notifications)
	notificationWorker := jobs.NewNotificationWorker(
		notificationService,
		notificationQueueService,
		3, // number of worker goroutines
	)
	notificationWorker.Start()
	defer notificationWorker.Stop()
	log.Println("✅ Notification worker started (3 goroutines)")

	// Initialize WebSocket handler
	wsHandler := handlers.NewWebSocketHandler(cfg.JWTSecret)

	// Routes
	setupRoutes(app, cfg, s3Service, smsService, aiService, geminiImageService, strategyService, scheduler, facebookService, tiktokService, webhookQueueService, phapayService, notificationService, notificationQueueService, wsHandler, instantPostService)

	// Graceful shutdown
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-c
		log.Println("🛑 Shutting down server...")
		_ = app.Shutdown()
	}()

	// Start server
	port := cfg.ServerPort
	log.Printf("🚀 Server starting on port %s", port)
	log.Printf("📝 Environment: %s", cfg.Env)
	log.Printf("🌐 Health check: http://localhost:%s/health", port)
	log.Printf("📚 API Base: http://localhost:%s/api/v1", port)

	if err := app.Listen(":" + port); err != nil {
		log.Fatalf("❌ Failed to start server: %v", err)
	}
}

// setupRoutes configures all application routes
func setupRoutes(app *fiber.App, cfg *config.Config, s3Service *services.S3Service, smsService *services.SMSService, aiService *services.AIService, geminiImageService *services.GeminiImageService, strategyService *services.ContentStrategyService, scheduler *jobs.Scheduler, facebookService *services.FacebookService, tiktokService *services.TikTokService, webhookQueueService *services.WebhookQueueService, phapayService *services.PhapayService, notificationService *services.NotificationService, notificationQueueService *services.NotificationQueueService, wsHandler *handlers.WebSocketHandler, instantPostService *services.InstantPostService) {
	// Health check endpoint
	app.Get("/health", healthCheckHandler)

	// WebSocket endpoint for real-time updates
	// Connect with: ws://localhost:8080/ws?token=<jwt_token>
	app.Use("/ws", func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			c.Locals("allowed", true)
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})
	app.Get("/ws", websocket.New(wsHandler.Upgrade))

	// API version group
	api := app.Group("/api")
	v1 := api.Group("/v1")

	// Welcome endpoint
	v1.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"message": "Digital Artisan API v1",
			"status":  "ready",
			"version": "1.0.0",
		})
	})

	// System environment info (public - helps frontend know which FB App is active)
	v1.Get("/system/environment", func(c *fiber.Ctx) error {
		fbAppID := cfg.Facebook.AppID
		env := cfg.Env

		return c.JSON(fiber.Map{
			"environment":     env,
			"facebook_app_id": fbAppID,
			"features": fiber.Map{
				"facebook_login":  fbAppID != "",
				"instagram_login": fbAppID != "",
				"tiktok_login":    cfg.TikTok.ClientKey != "",
			},
		})
	})

	// Initialize handlers
	authHandler := handlers.NewAuthHandler(
		cfg.JWTSecret,
		cfg.JWTExpiry,
		cfg.RefreshExpiry,
		smsService,
		cfg.Security.OTPExpiryMinutes,
		cfg.Security.OTPMaxAttempts,
		cfg.Security.OTPRateLimitCount,
		cfg.Security.OTPRateLimitHours,
		cfg.Security.EnableRateLimiting,
	)
	userHandler := handlers.NewUserHandler()
	brandHandler := handlers.NewBrandHandler(s3Service) // S3 for logo uploads
	productHandler := handlers.NewProductHandler(s3Service) // S3 for product image uploads
	categoryHandler := handlers.NewCategoryHandler() // Product categories (multi-level)
	hostImageHandler := handlers.NewHostImageHandler(s3Service) // Host/presenter images for AI generation
	postHandler := handlers.NewPostHandler(aiService, geminiImageService, cfg.JWTSecret) // Now with image regeneration and multi-page publishing
	
	// Job service and handler (async job management with progress tracking)
	wsHub := services.GetWebSocketHub()
	jobService := services.NewJobService(database.GetDB(), wsHub)
	jobHandler := handlers.NewJobHandler(jobService)
	
	// Post job executor (background processing for post generation)
	postJobExecutor := services.NewPostJobExecutor(database.GetDB(), jobService, aiService, geminiImageService)
	_ = postJobExecutor // Will be used by job worker
	
	socialHandler := handlers.NewSocialHandler(
		cfg.JWTSecret, // Encryption key for tokens
		facebookService,
		tiktokService,
		cfg.Facebook,
		cfg.TikTok,
		cfg.MobileAppScheme,
	)
	paymentHandler := handlers.NewPaymentHandler(phapayService)

	// Content plan handler (AI-powered content strategy) - uses strategyService from main()
	contentPlanHandler := handlers.NewContentPlanHandler(strategyService)
	
	// Plan discovery handler (AI-guided content plan creation flow)
	planDiscoveryHandler := handlers.NewPlanDiscoveryHandler(database.GetDB())
	
	// Pricing handler (content plan pricing - LAK, THB, USD)
	pricingHandler := handlers.NewPricingHandler()

	// Webhook handler (Facebook, TikTok, etc.) - uses Redis queue for scalability
	webhookHandler := handlers.NewWebhookHandler(
		facebookService,
		cfg.Facebook.WebhookVerifyToken,
		webhookQueueService,
	)

	// Order handler (e-commerce orders from chatbot)
	orderHandler := handlers.NewOrderHandler()

	// Analytics handler (dashboard metrics)
	analyticsHandler := handlers.NewAnalyticsHandler()

	// Conversation handler (AI chatbot conversations)
	conversationHandler := handlers.NewConversationHandler()

	// Notification handler (push notifications)
	notificationHandler := handlers.NewNotificationHandler(notificationService, notificationQueueService)

	// Social page handler (multi-page management)
	socialPageHandler := handlers.NewSocialPageHandler(cfg.JWTSecret, facebookService)

	// Instant post handler (quick AI content generation and posting)
	instantPostHandler := handlers.NewInstantPostHandler(instantPostService)

	// Auth middleware
	authMiddleware := middleware.AuthMiddleware(cfg.JWTSecret)

	// --- Public Routes ---

	// Auth endpoints
	auth := v1.Group("/auth")
	auth.Post("/request-otp", authHandler.RequestOTP)
	auth.Post("/verify-otp", authHandler.VerifyOTP)
	auth.Post("/refresh-token", authHandler.RefreshToken)

	// Webhooks (public - these don't require auth, they're called by external services)
	webhooks := v1.Group("/webhooks")
	webhooks.Post("/phapay", paymentHandler.PhapayWebhook)

	// Facebook/Meta webhooks (for AI Chatbot)
	webhooks.Get("/facebook", webhookHandler.VerifyFacebookWebhook)  // Facebook verification challenge
	webhooks.Post("/facebook", webhookHandler.HandleFacebookWebhook) // Facebook events (messages, comments)

	// OAuth Callbacks (public - these are redirected from Facebook/TikTok after user authorizes)
	oauth := v1.Group("/oauth")
	oauth.Get("/facebook/callback", socialHandler.HandleOAuthCallback)  // Facebook OAuth callback
	oauth.Get("/instagram/callback", socialHandler.HandleOAuthCallback) // Instagram OAuth callback (same as Facebook)
	oauth.Get("/tiktok/callback", socialHandler.HandleOAuthCallback)    // TikTok OAuth callback

	// --- Protected Routes (require authentication) ---

	// User context endpoint
	v1.Get("/me", authMiddleware, userHandler.GetMe)

	// Brand endpoints
	brands := v1.Group("/brands", authMiddleware)
	brands.Get("/", brandHandler.ListBrands)
	brands.Post("/", brandHandler.CreateBrand)
	brands.Get("/current", brandHandler.GetCurrentBrand) // Get current brand
	brands.Post("/:id/select", brandHandler.SelectBrand) // Select a brand as current
	brands.Get("/:id", brandHandler.GetBrand)
	brands.Put("/:id", brandHandler.UpdateBrand)
	brands.Delete("/:id", brandHandler.DeleteBrand)

	// Brand logo upload (simple endpoint - replaces old Assets API)
	brands.Post("/:id/logo", brandHandler.UploadLogo)
	brands.Delete("/:id/logo", brandHandler.DeleteLogo)

	// Brand setup status (for content planning pre-requisite check)
	brandSetupHandler := handlers.NewBrandSetupHandler()
	brands.Get("/current/setup-status", brandSetupHandler.GetSetupStatus)
	brands.Get("/current/products/for-selection", brandSetupHandler.GetProductsForSelection)

	// Host/Presenter images (for AI content generation with real hosts)
	// Note: More specific routes MUST come before generic ones (Fiber routing rule)
	brands.Post("/:id/host-images/upload-multiple", hostImageHandler.UploadMultipleHostImages) // Upload multiple host images at once
	brands.Post("/:id/host-images/temp-upload", hostImageHandler.TempUploadImage)              // Temp upload for chat reference
	brands.Post("/:id/host-images", hostImageHandler.UploadHostImage)                          // Upload single host image
	brands.Get("/:id/host-images", hostImageHandler.ListHostImages)                            // List host images
	brands.Patch("/:id/host-images/:imageId/default", hostImageHandler.SetDefaultHostImage)   // Set default host
	brands.Delete("/:id/host-images/:imageId", hostImageHandler.DeleteHostImage)              // Delete host image

	// Template categories (for content planning category selection)
	brands.Get("/template-categories", hostImageHandler.GetTemplateCategories)                // Get available categories

	// Product endpoints (product catalog management)
	brands.Post("/:id/products", productHandler.CreateProduct)                   // Create product for brand
	brands.Post("/:id/products/upload-images", productHandler.UploadProductImages) // Upload multiple product images at once
	brands.Get("/:id/products", productHandler.ListProducts)                     // List all products for brand
	brands.Get("/:id/products/search", productHandler.SearchProducts)            // Search products by name/code
	brands.Get("/:id/products/by-code/:code", productHandler.GetProductByCode)   // Get product by SKU/code (for auto-order)

	// Product management endpoints (access by product_id)
	products := v1.Group("/products", authMiddleware)
	products.Get("/image-guidance", productHandler.GetProductImageGuidance) // Get product image upload guidance
	products.Get("/:product_id", productHandler.GetProduct)                 // Get specific product
	products.Put("/:product_id", productHandler.UpdateProduct)              // Update product
	products.Patch("/:product_id/stock", productHandler.UpdateStock)        // Update stock quantity
	products.Delete("/:product_id", productHandler.DeleteProduct)           // Delete product

	// Category endpoints (multi-level product categories)
	brands.Post("/:id/categories", categoryHandler.CreateCategory)       // Create category for brand
	brands.Get("/:id/categories", categoryHandler.ListCategories)        // List all categories (supports ?tree=true for hierarchy)
	brands.Get("/:id/categories/:category_id", categoryHandler.GetCategory) // Get specific category

	// Category management endpoints (access by category_id)
	categories := v1.Group("/categories", authMiddleware)
	categories.Put("/:category_id", categoryHandler.UpdateCategory)                    // Update category
	categories.Delete("/:category_id", categoryHandler.DeleteCategory)                 // Delete category (only if no products/children)
	categories.Get("/:category_id/children", categoryHandler.GetCategoryChildren)      // Get direct children
	categories.Get("/:category_id/products", categoryHandler.GetCategoryProducts)      // Get products in category

	// Social connection endpoints (OAuth flow - fallback)
	brands.Get("/:id/social/:platform/connect", socialHandler.GetConnectURL)       // Get OAuth URL (fallback for web)
	brands.Post("/:id/social/:platform/callback", socialHandler.HandleCallback)    // Mobile sends code (fallback)
	brands.Post("/:id/social/:platform/connect-sdk", socialHandler.ConnectWithSDK) // SDK single-page connection (legacy)

	// ✅ NEW: Multi-page social connection endpoints (RECOMMENDED for mobile apps)
	brands.Post("/:id/social/facebook/available-pages", socialPageHandler.GetAvailablePages)                      // Get available pages after SDK login
	brands.Post("/:id/social/connect-pages", socialPageHandler.ConnectPages)                                      // Connect selected pages
	brands.Get("/:id/social/pages", socialPageHandler.ListConnectedPages)                                         // List all connected pages
	brands.Get("/:id/social/pages/:connection_id", socialPageHandler.GetConnectedPage)                            // Get single page details
	brands.Patch("/:id/social/pages/:connection_id", socialPageHandler.UpdatePageSettings)                        // Update page settings
	brands.Delete("/:id/social/pages/:connection_id", socialPageHandler.DisconnectPage)                           // Disconnect page
	brands.Post("/:id/social/pages/:connection_id/reconnect", socialPageHandler.ReconnectPage)                    // Reconnect expired token
	brands.Post("/:id/social/pages/:connection_id/subscribe-webhooks", socialPageHandler.SubscribePageToWebhooks) // Manually subscribe to webhooks
	brands.Get("/:id/social/pages/:connection_id/webhook-status", socialPageHandler.GetPageWebhookStatus)         // Get webhook subscription status
	brands.Post("/:id/social/subscribe-all-webhooks", socialPageHandler.SubscribeAllPagesToWebhooks)              // Subscribe all pages to webhooks
	brands.Patch("/:id/social/pages/bulk-update", socialPageHandler.BulkUpdatePageSettings)                       // Bulk update settings
	brands.Delete("/:id/social/cleanup-mismatched", socialPageHandler.CleanupMismatchedConnections)               // Cleanup connections from different FB Apps

	// Legacy social connection endpoints (kept for backwards compatibility)
	brands.Get("/:id/social/:platform/pages", socialHandler.GetFacebookPages)          // List Facebook pages (legacy)
	brands.Get("/:id/social", socialHandler.ListConnections)                           // List all connections (legacy)
	brands.Delete("/:id/social/:connection_id", socialHandler.DisconnectAccount)       // Disconnect account (legacy)
	brands.Post("/:id/social/:connection_id/refresh", socialHandler.RefreshConnection) // Refresh expired token (legacy)

	// Content plan endpoints (AI-powered content strategy)
	brands.Post("/:id/content-plan", contentPlanHandler.CreateContentPlan) // Create AI content plan
	brands.Get("/:id/content-plans", contentPlanHandler.ListContentPlans)  // List all plans for brand

	// Payment endpoints
	brands.Post("/:id/checkout", paymentHandler.CreateCheckout)
	brands.Get("/:id/subscription", paymentHandler.GetSubscriptionStatus)

	// Instant post endpoints (quick AI content generation and posting)
	brands.Post("/:id/instant-post/generate", instantPostHandler.Generate)           // Generate AI content
	brands.Get("/:id/instant-posts", instantPostHandler.GetHistory)                  // Get instant post history
	brands.Get("/:id/instant-post/check-connection", instantPostHandler.CheckSocialConnection) // Check if social account connected

	// Order endpoints (e-commerce from AI chatbot)
	brands.Get("/:id/orders", orderHandler.ListOrders)          // List orders for brand
	brands.Get("/:id/orders/stats", orderHandler.GetOrderStats) // Get order statistics

	// Analytics endpoints (dashboard metrics)
	brands.Get("/:id/analytics/overview", analyticsHandler.GetOverview)                   // Dashboard overview
	brands.Get("/:id/analytics/conversations", analyticsHandler.GetConversationAnalytics) // Conversation metrics
	brands.Get("/:id/analytics/payments", analyticsHandler.GetPaymentAnalytics)           // Payment/revenue metrics
	brands.Get("/:id/analytics/content", analyticsHandler.GetContentAnalytics)            // Content performance

	// Conversation endpoints (AI chatbot conversations)
	brands.Get("/:id/conversations", conversationHandler.ListConversations)          // List conversations for brand
	brands.Get("/:id/conversations/stats", conversationHandler.GetConversationStats) // Get conversation stats

	// Conversation management endpoints (access by conversation_id)
	conversations := v1.Group("/conversations", authMiddleware)
	conversations.Get("/unread-summary", conversationHandler.GetUnreadSummary)        // Get unread counts (badge)
	conversations.Get("/:id", conversationHandler.GetConversation)                    // Get conversation with messages
	conversations.Get("/:id/messages", conversationHandler.GetConversationMessages)   // Get messages (paginated)
	conversations.Patch("/:id", conversationHandler.UpdateConversation)               // Update conversation
	conversations.Post("/:id/close", conversationHandler.CloseConversation)           // Close conversation
	conversations.Post("/:id/read", conversationHandler.MarkConversationRead)         // NEW: Mark all as read
	conversations.Post("/:id/messages/read", conversationHandler.MarkMessagesRead)    // NEW: Mark specific messages
	conversations.Post("/:id/typing", conversationHandler.SendTypingIndicator)        // NEW: Send typing to customer
	conversations.Post("/:id/send-read-receipt", conversationHandler.SendReadReceipt) // NEW: Send read receipt

	// Order management endpoints (access by order_id)
	orders := v1.Group("/orders", authMiddleware)
	orders.Post("/", orderHandler.CreateOrder)                        // Create order manually
	orders.Get("/:order_id", orderHandler.GetOrder)                   // Get order details
	orders.Put("/:order_id", orderHandler.UpdateOrder)                // Update order
	orders.Patch("/:order_id/status", orderHandler.UpdateOrderStatus) // Update order status
	orders.Post("/:order_id/cancel", orderHandler.CancelOrder)        // Cancel order
	orders.Delete("/:order_id", orderHandler.DeleteOrder)             // Delete order

	// Order payment endpoints
	orders.Post("/:order_id/payments", paymentHandler.CreateOrderPayment) // Create payment for order
	orders.Get("/:order_id/payments", paymentHandler.GetOrderPayments)    // List payments for order

	// Payment management endpoints (access by payment_id)
	payments := v1.Group("/payments", authMiddleware)
	payments.Get("/:payment_id", paymentHandler.GetPaymentStatus)      // Get payment status
	payments.Post("/:payment_id/refund", paymentHandler.RefundPayment) // Refund payment
	payments.Post("/:payment_id/cancel", paymentHandler.CancelPayment) // Cancel pending payment

	// Post endpoints
	posts := v1.Group("/posts", authMiddleware)
	posts.Get("/", postHandler.ListPosts) // Supports ?content_plan_id=uuid filter
	posts.Post("/", postHandler.CreatePost)
	posts.Post("/bulk-approve", postHandler.BulkApprovePosts) // Bulk approve multiple posts
	posts.Post("/bulk-delete", postHandler.BulkDeletePosts)   // Bulk delete multiple posts
	posts.Get("/:id", postHandler.GetPost)
	posts.Put("/:id", postHandler.UpdatePost)
	posts.Patch("/:id/approve", postHandler.ApprovePost)
	posts.Post("/:id/regenerate", postHandler.RegeneratePost)
	posts.Get("/:id/regeneration-history", postHandler.GetRegenerationHistory) // Get regeneration history
	posts.Post("/:id/publish-now", postHandler.PublishNow)                     // Immediate posting
	posts.Post("/:id/retry", postHandler.RetryFailedPost)                      // Retry failed post
	posts.Post("/:id/retry-image", postHandler.RetryImageGeneration)           // Retry only image generation
	posts.Post("/:id/upload-image", postHandler.UploadPostImage)               // Upload user's own image
	posts.Get("/:id/chat", postHandler.GetChatHistory)                         // Get chat history for post
	posts.Post("/:id/chat", postHandler.SendChatMessage)                       // Chat-based regeneration (sync - legacy)
	posts.Post("/:id/chat/async", postHandler.SendChatMessageAsync)            // Chat-based regeneration (async with job)
	posts.Delete("/:id/chat", postHandler.ClearChatHistory)                    // Clear chat history
	posts.Get("/:id/versions", postHandler.GetPostVersions)                    // Get all generated versions
	posts.Post("/:id/versions/:version_id/select", postHandler.SelectPostVersion) // Select a version as active
	posts.Delete("/:id", postHandler.DeletePost)

	// Instant post session management endpoints
	instantPosts := v1.Group("/instant-post", authMiddleware)
	instantPosts.Get("/:session_id", instantPostHandler.GetSession)                     // Get session details
	instantPosts.Patch("/:session_id/text", instantPostHandler.UpdateText)              // Update text
	instantPosts.Post("/:session_id/regenerate-text", instantPostHandler.RegenerateText)   // Regenerate text
	instantPosts.Post("/:session_id/regenerate-image", instantPostHandler.RegenerateImage) // Regenerate image
	instantPosts.Post("/:session_id/publish", instantPostHandler.Publish)               // Publish to social media

	// Content plan endpoints (access by plan_id)
	contentPlans := v1.Group("/content-plans", authMiddleware)
	contentPlans.Get("/pricing", pricingHandler.GetContentPlanPricing)         // Get pricing options (LAK, THB, USD)
	
	// Plan Discovery Flow (AI-guided content plan creation)
	contentPlans.Get("/discovery/options", planDiscoveryHandler.GetDiscoveryOptions)       // Get all discovery options
	contentPlans.Post("/discovery/generate-strategy", planDiscoveryHandler.GenerateStrategy) // Generate AI strategy
	contentPlans.Get("/discovery/personas/:id", planDiscoveryHandler.GetPersona)           // Get single persona
	contentPlans.Put("/discovery/personas/:id", planDiscoveryHandler.UpdatePersona)        // Update persona (admin)
	
	contentPlans.Get("/:plan_id", contentPlanHandler.GetContentPlan)           // Get specific plan
	contentPlans.Put("/:plan_id", contentPlanHandler.UpdateContentPlan)        // Update plan metadata
	contentPlans.Get("/:plan_id/posts", contentPlanHandler.GetPlanPosts)       // Get all posts in plan
	contentPlans.Patch("/:plan_id/pause", contentPlanHandler.PausePlan)        // Pause plan
	contentPlans.Patch("/:plan_id/resume", contentPlanHandler.ResumePlan)      // Resume plan
	contentPlans.Post("/:plan_id/duplicate", contentPlanHandler.DuplicatePlan) // Duplicate plan
	contentPlans.Delete("/:plan_id", contentPlanHandler.DeleteContentPlan)     // Delete plan and posts

	// Notification endpoints (push notifications)
	notifications := v1.Group("/notifications", authMiddleware)
	notifications.Post("/register-device", notificationHandler.RegisterDevice)                  // Register FCM token
	notifications.Delete("/unregister-device/:device_id", notificationHandler.UnregisterDevice) // Remove device
	notifications.Get("/", notificationHandler.ListNotifications)                               // List notifications (inbox)
	notifications.Get("/unread-count", notificationHandler.GetUnreadCount)                      // Get unread count (badge)
	notifications.Patch("/read-all", notificationHandler.MarkAllAsRead)                         // Mark all as read
	notifications.Get("/preferences", notificationHandler.GetPreferences)                       // Get notification preferences
	notifications.Put("/preferences", notificationHandler.UpdatePreferences)                    // Update preferences
	notifications.Get("/devices", notificationHandler.ListDevices)                              // List registered devices
	notifications.Get("/:id", notificationHandler.GetNotification)                              // Get specific notification
	notifications.Patch("/:id/read", notificationHandler.MarkAsRead)                            // Mark as read
	notifications.Delete("/:id", notificationHandler.DeleteNotification)                        // Delete notification

	// Job management endpoints (async job tracking)
	jobs := v1.Group("/jobs", authMiddleware)
	jobs.Get("/", jobHandler.GetJobs)                          // List user's jobs
	jobs.Get("/active", jobHandler.GetActiveJobs)              // Get active (queued/processing) jobs
	jobs.Get("/reference/:type/:id", jobHandler.GetJobsForReference) // Get jobs for a reference (e.g., post)
	jobs.Get("/:id", jobHandler.GetJob)                        // Get specific job status
	jobs.Post("/:id/cancel", jobHandler.CancelJob)             // Cancel a job
	jobs.Post("/:id/retry", jobHandler.RetryJob)               // Retry a failed job

	// --- Admin/Testing Routes (Protected) ---
	admin := v1.Group("/admin", authMiddleware)

	// Manual job triggers for testing
	admin.Post("/jobs/ai-generation/run", func(c *fiber.Ctx) error {
		go scheduler.RunJobNow("AI Content Generation")
		return c.JSON(fiber.Map{
			"message": "AI generation job triggered",
		})
	})

	admin.Post("/jobs/social-posting/run", func(c *fiber.Ctx) error {
		go scheduler.RunJobNow("Social Media Posting")
		return c.JSON(fiber.Map{
			"message": "Social posting job triggered",
		})
	})

	admin.Get("/jobs", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"jobs": scheduler.ListJobs(),
		})
	})

	// Notification queue stats
	admin.Get("/notifications/queue-stats", notificationHandler.GetQueueStats)

	// WebSocket stats
	admin.Get("/websocket/stats", wsHandler.GetStats)

	// 404 handler
	app.Use(func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Route not found",
		})
	})
}

// healthCheckHandler returns the health status of the server
func healthCheckHandler(c *fiber.Ctx) error {
	// Check database connection
	sqlDB, err := database.DB.DB()
	if err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"status":   "unhealthy",
			"database": "error",
			"error":    err.Error(),
		})
	}

	if err := sqlDB.Ping(); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"status":   "unhealthy",
			"database": "disconnected",
			"error":    err.Error(),
		})
	}

	return c.JSON(fiber.Map{
		"status":   "healthy",
		"database": "connected",
		"service":  "Digital Artisan API",
	})
}

// customErrorHandler handles errors globally
func customErrorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError

	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
	}

	return c.Status(code).JSON(fiber.Map{
		"error":   err.Error(),
		"status":  code,
		"message": fmt.Sprintf("An error occurred: %v", err),
	})
}
