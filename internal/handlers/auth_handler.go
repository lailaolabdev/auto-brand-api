package handlers

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/digital-artisan/auto-brand-api/pkg/utils"
	"github.com/gofiber/fiber/v2"
)

// AuthHandler handles authentication-related requests
type AuthHandler struct {
	jwtSecret          string
	jwtExpiry          int
	refreshExpiry      int
	smsService         *services.SMSService
	otpExpiryMinutes   int
	otpMaxAttempts     int
	otpRateLimitCount  int
	otpRateLimitHours  int
	enableRateLimiting bool
}

// NewAuthHandler creates a new auth handler
func NewAuthHandler(jwtSecret string, jwtExpiry, refreshExpiry int, smsService *services.SMSService,
	otpExpiryMinutes, otpMaxAttempts, otpRateLimitCount, otpRateLimitHours int, enableRateLimiting bool) *AuthHandler {
	return &AuthHandler{
		jwtSecret:          jwtSecret,
		jwtExpiry:          jwtExpiry,
		refreshExpiry:      refreshExpiry,
		smsService:         smsService,
		otpExpiryMinutes:   otpExpiryMinutes,
		otpMaxAttempts:     otpMaxAttempts,
		otpRateLimitCount:  otpRateLimitCount,
		otpRateLimitHours:  otpRateLimitHours,
		enableRateLimiting: enableRateLimiting,
	}
}

// RequestOTPRequest represents the request body for OTP request
type RequestOTPRequest struct {
	PhoneNumber string `json:"phone_number" validate:"required"`
}

// VerifyOTPRequest represents the request body for OTP verification
type VerifyOTPRequest struct {
	PhoneNumber string `json:"phone_number" validate:"required"`
	Code        string `json:"code" validate:"required,len=6"`
}

// TokenResponse represents the authentication response
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	UserID       string `json:"user_id"`
	Message      string `json:"message"`
}

// RequestOTP sends an OTP to the user's phone number
func (h *AuthHandler) RequestOTP(c *fiber.Ctx) error {
	var req RequestOTPRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [AUTH] RequestOTP - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	log.Printf("🔵 [AUTH] RequestOTP - Received request for phone: %s", req.PhoneNumber)

	// Normalize phone number to consistent format
	normalizedPhone, err := utils.NormalizePhoneNumber(req.PhoneNumber)
	if err != nil {
		log.Printf("🔴 [AUTH] RequestOTP - Invalid phone format: %s, error: %v", req.PhoneNumber, err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid phone number format: %v", err),
		})
	}

	log.Printf("🔵 [AUTH] RequestOTP - Normalized phone: %s → %s", req.PhoneNumber, normalizedPhone)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 🔒 SECURITY: Check rate limiting
	if h.enableRateLimiting {
		remaining, resetIn, err := services.CheckOTPRateLimit(ctx, normalizedPhone, h.otpRateLimitCount, h.otpRateLimitHours)
		if err != nil {
			log.Printf("🔴 [AUTH] RequestOTP - Rate limit exceeded for: %s", normalizedPhone)
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error":    err.Error(),
				"reset_in": fmt.Sprintf("%d minutes", int(resetIn.Minutes())),
			})
		}
		log.Printf("🔒 [AUTH] RequestOTP - Rate limit OK: %d requests remaining", remaining)
	}

	// Generate OTP
	otp, err := utils.GenerateOTP()
	if err != nil {
		log.Printf("🔴 [AUTH] RequestOTP - Failed to generate OTP: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate OTP",
		})
	}

	log.Printf("🔵 [AUTH] RequestOTP - Generated OTP: %s for phone: %s", otp, normalizedPhone)

	// Store OTP in Redis with configured TTL
	otpExpiry := time.Duration(h.otpExpiryMinutes) * time.Minute
	if err := services.SetOTP(ctx, normalizedPhone, otp, otpExpiry); err != nil {
		log.Printf("🔴 [AUTH] RequestOTP - Failed to store OTP in Redis: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to store OTP",
		})
	}

	log.Printf("✅ [AUTH] RequestOTP - OTP stored in Redis with key: otp:%s", normalizedPhone)

	// 🔒 SECURITY: Increment rate limit counter
	if h.enableRateLimiting {
		if err := services.IncrementOTPRateLimit(ctx, normalizedPhone, h.otpRateLimitHours); err != nil {
			log.Printf("⚠️ [AUTH] RequestOTP - Failed to increment rate limit: %v", err)
			// Don't fail the request if rate limit increment fails
		}
	}

	// Send OTP via SMS (use original phone format for display)
	if err := h.smsService.SendOTP(req.PhoneNumber, otp); err != nil {
		log.Printf("🔴 [AUTH] RequestOTP - Failed to send SMS: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to send OTP",
		})
	}

	log.Printf("✅ [AUTH] RequestOTP - Success! OTP sent to %s", normalizedPhone)

	return c.JSON(fiber.Map{
		"message":          "OTP sent successfully",
		"expires_in":       fmt.Sprintf("%d minutes", h.otpExpiryMinutes),
		"normalized_phone": normalizedPhone,
	})
}

// VerifyOTP verifies the OTP and returns JWT tokens
func (h *AuthHandler) VerifyOTP(c *fiber.Ctx) error {
	var req VerifyOTPRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [AUTH] VerifyOTP - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	log.Printf("🔵 [AUTH] VerifyOTP - Received request for phone: %s, code: %s", req.PhoneNumber, req.Code)

	// Normalize phone number to match the stored format
	normalizedPhone, err := utils.NormalizePhoneNumber(req.PhoneNumber)
	if err != nil {
		log.Printf("🔴 [AUTH] VerifyOTP - Invalid phone format: %s, error: %v", req.PhoneNumber, err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid phone number format: %v", err),
		})
	}

	log.Printf("🔵 [AUTH] VerifyOTP - Normalized phone: %s → %s", req.PhoneNumber, normalizedPhone)

	// Get OTP from Redis
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 🔒 SECURITY: Check attempt limiting
	attempts, maxAttempts, err := services.CheckOTPAttempts(ctx, normalizedPhone, h.otpMaxAttempts)
	if err != nil {
		log.Printf("🔴 [AUTH] VerifyOTP - Max attempts exceeded for: %s", normalizedPhone)
		// Invalidate OTP after max attempts
		_ = services.DeleteOTP(ctx, normalizedPhone)
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
			"error": err.Error(),
		})
	}
	log.Printf("🔒 [AUTH] VerifyOTP - Attempt check OK: %d/%d attempts used", attempts, maxAttempts)

	log.Printf("🔵 [AUTH] VerifyOTP - Looking up OTP in Redis with key: otp:%s", normalizedPhone)

	storedOTP, err := services.GetOTP(ctx, normalizedPhone)
	if err != nil {
		log.Printf("🔴 [AUTH] VerifyOTP - OTP not found in Redis for key: otp:%s, error: %v", normalizedPhone, err)
		log.Printf("🔴 [AUTH] VerifyOTP - This means either: 1) OTP expired (>%dmin), 2) Wrong phone number, or 3) OTP never requested", h.otpExpiryMinutes)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid or expired OTP. Please request a new one.",
		})
	}

	log.Printf("🔵 [AUTH] VerifyOTP - Found stored OTP: %s, submitted code: %s", storedOTP, req.Code)

	// Verify OTP
	if storedOTP != req.Code {
		// 🔒 SECURITY: Increment failed attempt counter
		attemptCount, _ := services.IncrementOTPAttempts(ctx, normalizedPhone, h.otpExpiryMinutes)
		remainingAttempts := h.otpMaxAttempts - attemptCount

		log.Printf("🔴 [AUTH] VerifyOTP - OTP MISMATCH! Stored: %s, Submitted: %s (Attempt %d/%d)",
			storedOTP, req.Code, attemptCount, h.otpMaxAttempts)

		if remainingAttempts <= 0 {
			// Invalidate OTP after max attempts
			_ = services.DeleteOTP(ctx, normalizedPhone)
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": fmt.Sprintf("Maximum attempts exceeded. OTP invalidated. Please request a new one."),
			})
		}

		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid OTP code. %d attempts remaining.", remainingAttempts),
		})
	}

	log.Printf("✅ [AUTH] VerifyOTP - OTP verified successfully for: %s", normalizedPhone)

	// 🔒 SECURITY: Clear attempt counter on success
	if err := services.ClearOTPAttempts(ctx, normalizedPhone); err != nil {
		log.Printf("⚠️ [AUTH] VerifyOTP - Failed to clear attempts: %v", err)
	}

	// Delete used OTP
	if err := services.DeleteOTP(ctx, normalizedPhone); err != nil {
		log.Printf("⚠️ [AUTH] VerifyOTP - Failed to delete used OTP: %v", err)
	} else {
		log.Printf("🔵 [AUTH] VerifyOTP - Deleted used OTP from Redis")
	}

	// Find or create user
	db := database.GetDB()
	var user models.User

	log.Printf("🔵 [AUTH] VerifyOTP - Looking up user with phone: %s", normalizedPhone)

	result := db.Where("phone_number = ?", normalizedPhone).First(&user)
	if result.Error != nil {
		// User doesn't exist, create new one
		log.Printf("🔵 [AUTH] VerifyOTP - User not found, creating new user for: %s", normalizedPhone)
		user = models.User{
			PhoneNumber: normalizedPhone,
		}
		if err := db.Create(&user).Error; err != nil {
			log.Printf("🔴 [AUTH] VerifyOTP - Failed to create user: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create user",
			})
		}
		log.Printf("✅ [AUTH] VerifyOTP - New user created with ID: %s", user.ID)
	} else {
		log.Printf("✅ [AUTH] VerifyOTP - Existing user found with ID: %s", user.ID)
	}

	// Generate JWT tokens
	log.Printf("🔵 [AUTH] VerifyOTP - Generating JWT tokens for user: %s", user.ID)
	accessToken, refreshToken, err := utils.GenerateTokenPair(
		user.ID,
		h.jwtSecret,
		h.jwtExpiry,
		h.refreshExpiry,
	)
	if err != nil {
		log.Printf("🔴 [AUTH] VerifyOTP - Failed to generate tokens: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

	log.Printf("✅ [AUTH] VerifyOTP - Authentication successful! User: %s, Phone: %s", user.ID, normalizedPhone)

	return c.JSON(TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		UserID:       user.ID.String(),
		Message:      "Authentication successful",
	})
}

// RefreshToken refreshes an access token using a refresh token
func (h *AuthHandler) RefreshToken(c *fiber.Ctx) error {
	type RefreshRequest struct {
		RefreshToken string `json:"refresh_token" validate:"required"`
	}

	var req RefreshRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [AUTH] RefreshToken - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	log.Printf("🔵 [AUTH] RefreshToken - Received refresh token request")

	// Validate refresh token
	claims, err := utils.ValidateToken(req.RefreshToken, h.jwtSecret)
	if err != nil {
		log.Printf("🔴 [AUTH] RefreshToken - Invalid token: %v", err)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid or expired refresh token",
		})
	}

	log.Printf("🔵 [AUTH] RefreshToken - Valid token for user: %s", claims.UserID)

	// Generate new token pair
	accessToken, refreshToken, err := utils.GenerateTokenPair(
		claims.UserID,
		h.jwtSecret,
		h.jwtExpiry,
		h.refreshExpiry,
	)
	if err != nil {
		log.Printf("🔴 [AUTH] RefreshToken - Failed to generate new tokens: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

	log.Printf("✅ [AUTH] RefreshToken - Token refreshed successfully for user: %s", claims.UserID)

	return c.JSON(TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		UserID:       claims.UserID.String(),
		Message:      "Token refreshed successfully",
	})
}
