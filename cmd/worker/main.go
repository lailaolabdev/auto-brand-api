package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/digital-artisan/auto-brand-api/internal/config"
	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/jobs"
	"github.com/digital-artisan/auto-brand-api/internal/services"
)

// Standalone worker process for content plan generation
// This runs separately from the API server
//
// Usage:
//   go run cmd/worker/main.go
//   OR
//   go build -o worker cmd/worker/main.go && ./worker
//
// Production deployment options:
//   1. AWS Lambda + EventBridge (trigger every 1-5 minutes)
//   2. Kubernetes CronJob
//   3. Systemd service on Linux
//   4. Docker container with restart policy
//   5. Cloud Run Jobs (GCP) / ECS Tasks (AWS)

func main() {
	log.Println("🔄 Content Plan Worker Starting...")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("❌ Failed to load configuration: %v", err)
	}

	// Initialize database (requires env for log level)
	if err := database.Connect(cfg.DatabaseURL, cfg.Env); err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}
	log.Println("✅ Database connected")

	if err := database.Migrate(); err != nil {
		log.Fatalf("❌ Failed to run migrations: %v", err)
	}

	// Initialize S3 service (required for image uploads)
	s3Service, err := services.NewS3Service(
		cfg.S3AccessKey,
		cfg.S3SecretKey,
		cfg.S3Bucket,
		cfg.S3Region,
	)
	if err != nil {
		log.Fatalf("❌ Failed to initialize S3 service: %v", err)
	}
	log.Println("✅ S3 service initialized")

	// Initialize AI service - NO hardcoded models! Must use GEMINI_MODEL from config
	aiService, err := services.NewAIService(cfg.GeminiAPIKey, cfg.GeminiModel)
	if err != nil {
		log.Fatalf("❌ Failed to initialize AI service: %v", err)
	}
	log.Println("✅ AI service initialized")

	// Initialize Gemini Image service - NO hardcoded models!
	geminiImageService, err := services.NewGeminiImageService(
		cfg.GeminiAPIKey,
		cfg.GeminiModel,
		cfg.GeminiImageModel,
		s3Service,
	)
	if err != nil {
		log.Fatalf("❌ Failed to initialize Gemini Image service: %v", err)
	}
	log.Println("✅ Gemini Image service initialized")

	// Initialize Notification service
	notificationService := services.NewNotificationService(&cfg.FCM, database.GetDB())
	if notificationService.IsConfigured() {
		log.Println("✅ Notification service initialized (FCM)")
	} else {
		log.Println("⚠️ Notification service not configured (push notifications disabled)")
	}

	// Initialize content strategy service
	strategyService := services.NewContentStrategyService(aiService)

	// Initialize and start worker with all required services
	worker := jobs.NewContentPlanWorker(
		strategyService,
		aiService,
		geminiImageService,
		notificationService,
		s3Service,
	)
	worker.Start()
	log.Println("✅ Content plan worker started")
	log.Println("🔄 Checking for queued plans every 5 seconds...")

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("🛑 Shutting down worker gracefully...")
	worker.Stop()
	log.Println("✅ Worker stopped")
}
