package services

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/go-redis/redis/v8"
)

var RedisClient *redis.Client

// InitRedis initializes the Redis connection
func InitRedis(redisURL string) error {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return fmt.Errorf("failed to parse Redis URL: %w", err)
	}

	RedisClient = redis.NewClient(opt)

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := RedisClient.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("failed to connect to Redis: %w", err)
	}

	log.Println("✅ Redis connection established")
	return nil
}

// SetOTP stores an OTP in Redis with TTL
func SetOTP(ctx context.Context, phone, otp string, ttl time.Duration) error {
	key := fmt.Sprintf("otp:%s", phone)
	log.Printf("🔵 [REDIS] SetOTP - Storing key: %s, value: %s, TTL: %v", key, otp, ttl)

	err := RedisClient.Set(ctx, key, otp, ttl).Err()
	if err != nil {
		log.Printf("🔴 [REDIS] SetOTP - Failed to store: %v", err)
		return err
	}

	log.Printf("✅ [REDIS] SetOTP - Successfully stored OTP for: %s", phone)
	return nil
}

// GetOTP retrieves an OTP from Redis
func GetOTP(ctx context.Context, phone string) (string, error) {
	key := fmt.Sprintf("otp:%s", phone)
	log.Printf("🔵 [REDIS] GetOTP - Looking up key: %s", key)

	value, err := RedisClient.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			log.Printf("🔴 [REDIS] GetOTP - Key not found (expired or never existed): %s", key)
		} else {
			log.Printf("🔴 [REDIS] GetOTP - Redis error: %v", err)
		}
		return "", err
	}

	log.Printf("✅ [REDIS] GetOTP - Found OTP: %s for key: %s", value, key)

	// Also check TTL for debugging
	ttl, _ := RedisClient.TTL(ctx, key).Result()
	log.Printf("🔵 [REDIS] GetOTP - TTL remaining: %v", ttl)

	return value, nil
}

// DeleteOTP removes an OTP from Redis
func DeleteOTP(ctx context.Context, phone string) error {
	key := fmt.Sprintf("otp:%s", phone)
	log.Printf("🔵 [REDIS] DeleteOTP - Deleting key: %s", key)

	deleted, err := RedisClient.Del(ctx, key).Result()
	if err != nil {
		log.Printf("🔴 [REDIS] DeleteOTP - Failed to delete: %v", err)
		return err
	}

	if deleted > 0 {
		log.Printf("✅ [REDIS] DeleteOTP - Successfully deleted key: %s", key)
	} else {
		log.Printf("⚠️ [REDIS] DeleteOTP - Key not found (already deleted or expired): %s", key)
	}

	return nil
}

// CloseRedis closes the Redis connection
func CloseRedis() error {
	if RedisClient != nil {
		return RedisClient.Close()
	}
	return nil
}

// --- Rate Limiting Functions ---

// CheckOTPRateLimit checks if a phone number has exceeded OTP request rate limit
// Returns: remaining requests, reset time, error if limit exceeded
func CheckOTPRateLimit(ctx context.Context, phone string, maxRequests int, windowHours int) (remaining int, resetIn time.Duration, err error) {
	key := fmt.Sprintf("otp_rate:%s", phone)

	log.Printf("🔵 [REDIS] CheckOTPRateLimit - Checking rate limit for: %s", phone)

	// Get current count
	count, err := RedisClient.Get(ctx, key).Int()
	if err != nil && err != redis.Nil {
		log.Printf("🔴 [REDIS] CheckOTPRateLimit - Redis error: %v", err)
		return 0, 0, fmt.Errorf("failed to check rate limit: %w", err)
	}

	if err == redis.Nil {
		count = 0
	}

	// Check if limit exceeded
	if count >= maxRequests {
		ttl, _ := RedisClient.TTL(ctx, key).Result()
		log.Printf("🔴 [REDIS] CheckOTPRateLimit - Rate limit exceeded for: %s (%d/%d requests, reset in: %v)",
			phone, count, maxRequests, ttl)
		return 0, ttl, fmt.Errorf("rate limit exceeded: maximum %d OTP requests per %d hours", maxRequests, windowHours)
	}

	remaining = maxRequests - count - 1
	log.Printf("✅ [REDIS] CheckOTPRateLimit - OK for: %s (%d/%d requests used)", phone, count, maxRequests)

	return remaining, 0, nil
}

// IncrementOTPRateLimit increments the OTP request counter for a phone number
func IncrementOTPRateLimit(ctx context.Context, phone string, windowHours int) error {
	key := fmt.Sprintf("otp_rate:%s", phone)

	log.Printf("🔵 [REDIS] IncrementOTPRateLimit - Incrementing counter for: %s", phone)

	// Increment counter
	count, err := RedisClient.Incr(ctx, key).Result()
	if err != nil {
		log.Printf("🔴 [REDIS] IncrementOTPRateLimit - Failed to increment: %v", err)
		return fmt.Errorf("failed to increment rate limit: %w", err)
	}

	// Set expiry only on first request
	if count == 1 {
		expiry := time.Duration(windowHours) * time.Hour
		if err := RedisClient.Expire(ctx, key, expiry).Err(); err != nil {
			log.Printf("🔴 [REDIS] IncrementOTPRateLimit - Failed to set expiry: %v", err)
			return fmt.Errorf("failed to set rate limit expiry: %w", err)
		}
		log.Printf("✅ [REDIS] IncrementOTPRateLimit - First request, set expiry: %v", expiry)
	}

	log.Printf("✅ [REDIS] IncrementOTPRateLimit - Count now: %d for: %s", count, phone)

	return nil
}

// --- Attempt Limiting Functions ---

// CheckOTPAttempts checks if maximum verification attempts exceeded
// Returns: attempts made, max attempts, error if exceeded
func CheckOTPAttempts(ctx context.Context, phone string, maxAttempts int) (attempts int, max int, err error) {
	key := fmt.Sprintf("otp_attempts:%s", phone)

	log.Printf("🔵 [REDIS] CheckOTPAttempts - Checking attempts for: %s", phone)

	count, err := RedisClient.Get(ctx, key).Int()
	if err != nil && err != redis.Nil {
		log.Printf("🔴 [REDIS] CheckOTPAttempts - Redis error: %v", err)
		return 0, maxAttempts, fmt.Errorf("failed to check attempts: %w", err)
	}

	if err == redis.Nil {
		count = 0
	}

	if count >= maxAttempts {
		log.Printf("🔴 [REDIS] CheckOTPAttempts - Max attempts exceeded for: %s (%d/%d)", phone, count, maxAttempts)
		return count, maxAttempts, fmt.Errorf("maximum verification attempts exceeded (%d). Please request a new OTP", maxAttempts)
	}

	log.Printf("✅ [REDIS] CheckOTPAttempts - OK for: %s (%d/%d attempts)", phone, count, maxAttempts)

	return count, maxAttempts, nil
}

// IncrementOTPAttempts increments the failed verification attempt counter
func IncrementOTPAttempts(ctx context.Context, phone string, otpExpiryMinutes int) (attempts int, err error) {
	key := fmt.Sprintf("otp_attempts:%s", phone)

	log.Printf("🔵 [REDIS] IncrementOTPAttempts - Incrementing for: %s", phone)

	count, err := RedisClient.Incr(ctx, key).Result()
	if err != nil {
		log.Printf("🔴 [REDIS] IncrementOTPAttempts - Failed to increment: %v", err)
		return 0, fmt.Errorf("failed to increment attempts: %w", err)
	}

	// Set expiry to match OTP expiry (attempts reset with OTP)
	if count == 1 {
		expiry := time.Duration(otpExpiryMinutes) * time.Minute
		if err := RedisClient.Expire(ctx, key, expiry).Err(); err != nil {
			log.Printf("🔴 [REDIS] IncrementOTPAttempts - Failed to set expiry: %v", err)
		}
	}

	log.Printf("⚠️ [REDIS] IncrementOTPAttempts - Failed attempt #%d for: %s", count, phone)

	return int(count), nil
}

// ClearOTPAttempts clears the verification attempt counter (after successful verification)
func ClearOTPAttempts(ctx context.Context, phone string) error {
	key := fmt.Sprintf("otp_attempts:%s", phone)

	log.Printf("🔵 [REDIS] ClearOTPAttempts - Clearing attempts for: %s", phone)

	if err := RedisClient.Del(ctx, key).Err(); err != nil {
		log.Printf("🔴 [REDIS] ClearOTPAttempts - Failed to clear: %v", err)
		return err
	}

	log.Printf("✅ [REDIS] ClearOTPAttempts - Cleared for: %s", phone)

	return nil
}
