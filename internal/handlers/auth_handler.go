package handlers

import (
	"context"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/digital-artisan/auto-brand-api/pkg/utils"
	"github.com/gofiber/fiber/v2"
)

// AuthHandler handles authentication-related requests
type AuthHandler struct {
	jwtSecret     string
	jwtExpiry     int
	refreshExpiry int
	smsService    *services.SMSService
}

// NewAuthHandler creates a new auth handler
func NewAuthHandler(jwtSecret string, jwtExpiry, refreshExpiry int, smsService *services.SMSService) *AuthHandler {
	return &AuthHandler{
		jwtSecret:     jwtSecret,
		jwtExpiry:     jwtExpiry,
		refreshExpiry: refreshExpiry,
		smsService:    smsService,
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
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate phone number
	if err := services.ValidatePhoneNumber(req.PhoneNumber); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	// Generate OTP
	otp, err := utils.GenerateOTP()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate OTP",
		})
	}

	// Store OTP in Redis with 5-minute TTL
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := services.SetOTP(ctx, req.PhoneNumber, otp, 5*time.Minute); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to store OTP",
		})
	}

	// Send OTP via SMS
	if err := h.smsService.SendOTP(req.PhoneNumber, otp); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to send OTP",
		})
	}

	return c.JSON(fiber.Map{
		"message":    "OTP sent successfully",
		"expires_in": "5 minutes",
	})
}

// VerifyOTP verifies the OTP and returns JWT tokens
func (h *AuthHandler) VerifyOTP(c *fiber.Ctx) error {
	var req VerifyOTPRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Get OTP from Redis
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	storedOTP, err := services.GetOTP(ctx, req.PhoneNumber)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid or expired OTP",
		})
	}

	// Verify OTP
	if storedOTP != req.Code {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid OTP code",
		})
	}

	// Delete used OTP
	_ = services.DeleteOTP(ctx, req.PhoneNumber)

	// Find or create user
	db := database.GetDB()
	var user models.User

	result := db.Where("phone_number = ?", req.PhoneNumber).First(&user)
	if result.Error != nil {
		// User doesn't exist, create new one
		user = models.User{
			PhoneNumber: req.PhoneNumber,
		}
		if err := db.Create(&user).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create user",
			})
		}
	}

	// Generate JWT tokens
	accessToken, refreshToken, err := utils.GenerateTokenPair(
		user.ID,
		h.jwtSecret,
		h.jwtExpiry,
		h.refreshExpiry,
	)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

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
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate refresh token
	claims, err := utils.ValidateToken(req.RefreshToken, h.jwtSecret)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid or expired refresh token",
		})
	}

	// Generate new token pair
	accessToken, refreshToken, err := utils.GenerateTokenPair(
		claims.UserID,
		h.jwtSecret,
		h.jwtExpiry,
		h.refreshExpiry,
	)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

	return c.JSON(TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		UserID:       claims.UserID.String(),
		Message:      "Token refreshed successfully",
	})
}
