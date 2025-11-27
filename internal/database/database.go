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
	err := DB.AutoMigrate(
		&models.User{},
		&models.BrandProfile{},
		&models.BrandAsset{},
		&models.Product{},
		&models.SocialConnection{},
		&models.ContentPlan{},
		&models.Post{},
		&models.PaymentTx{},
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

	log.Println("✅ Database migrations completed")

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
