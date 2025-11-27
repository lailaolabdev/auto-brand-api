package main

import (
	"context"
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

	// Initialize database
	if err := database.Connect(cfg.DatabaseURL); err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}
	log.Println("✅ Database connected")

	if err := database.Migrate(); err != nil {
		log.Fatalf("❌ Failed to run migrations: %v", err)
	}

	// Initialize AI service
	aiService, err := services.NewAIService(context.Background(), cfg.GeminiAPIKey)
	if err != nil {
		log.Fatalf("❌ Failed to initialize AI service: %v", err)
	}
	log.Println("✅ AI service initialized")

	// Initialize content strategy service
	strategyService := services.NewContentStrategyService(aiService)

	// Initialize and start worker
	worker := jobs.NewContentPlanWorker(strategyService, aiService)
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
