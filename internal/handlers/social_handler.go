package handlers

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// SocialHandler handles social media connection operations
type SocialHandler struct {
	encryptionKey string
}

// NewSocialHandler creates a new social handler
func NewSocialHandler(encryptionKey string) *SocialHandler {
	return &SocialHandler{
		encryptionKey: encryptionKey,
	}
}

// GetConnectURL initiates OAuth flow for a social platform
func (h *SocialHandler) GetConnectURL(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("id")
	platform := c.Params("platform")

	if brandID == "" || platform == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID and platform are required",
		})
	}

	// Validate platform
	if platform != "facebook" && platform != "tiktok" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Platform must be 'facebook' or 'tiktok'",
		})
	}

	// Verify brand ownership
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Generate OAuth state
	state := uuid.New().String()

	// TODO: Implement actual OAuth URL generation
	// For Facebook: Use Facebook Graph API OAuth flow
	// For TikTok: Use TikTok for Business API OAuth flow

	var redirectURL string
	if platform == "facebook" {
		// redirectURL = fmt.Sprintf("https://www.facebook.com/v18.0/dialog/oauth?client_id=%s&redirect_uri=%s&state=%s&scope=pages_manage_posts,pages_read_engagement", fbAppID, callbackURL, state)
		redirectURL = "https://facebook.com/oauth/authorize" // Placeholder
	} else {
		// redirectURL = fmt.Sprintf("https://www.tiktok.com/auth/authorize/?client_key=%s&redirect_uri=%s&state=%s&scope=user.info.basic,video.upload", ttClientKey, callbackURL, state)
		redirectURL = "https://tiktok.com/oauth/authorize" // Placeholder
	}

	return c.JSON(fiber.Map{
		"url":      redirectURL,
		"state":    state,
		"platform": platform,
		"message":  "Complete authentication in the browser",
	})
}

// HandleCallback handles OAuth callback from social platforms
func (h *SocialHandler) HandleCallback(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	type CallbackRequest struct {
		BrandID           string `json:"brand_id" validate:"required"`
		Platform          string `json:"platform" validate:"required"`
		Code              string `json:"code" validate:"required"`
		State             string `json:"state"`
		ProviderAccountID string `json:"provider_account_id"` // e.g., Facebook Page ID
		AccessToken       string `json:"access_token"`
	}

	var req CallbackRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Verify brand ownership
	brandUUID, err := uuid.Parse(req.BrandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// TODO: Exchange code for access token with provider
	// For now, use the provided access_token directly (for testing)
	accessToken := req.AccessToken
	if accessToken == "" {
		// In production, exchange code for token here
		accessToken = "dummy_token_" + uuid.New().String()
	}

	// Encrypt the access token
	encryptedToken, err := h.encryptToken(accessToken)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to encrypt token",
		})
	}

	// Create or update social connection
	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		brandUUID, req.Platform, req.ProviderAccountID).First(&connection)

	if result.Error != nil {
		// Create new connection
		connection = models.SocialConnection{
			BrandID:           brandUUID,
			Platform:          req.Platform,
			ProviderAccountID: req.ProviderAccountID,
			EncryptedToken:    encryptedToken,
		}
		if err := db.Create(&connection).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to save connection",
			})
		}
	} else {
		// Update existing connection
		connection.EncryptedToken = encryptedToken
		if err := db.Save(&connection).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to update connection",
			})
		}
	}

	// Return connection directly (REST standard)
	return c.JSON(connection)
}

// ListConnections returns all social connections for a brand
func (h *SocialHandler) ListConnections(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("id")
	if brandID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID is required",
		})
	}

	// Verify brand ownership
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get connections
	db := database.GetDB()
	var connections []models.SocialConnection

	if err := db.Where("brand_id = ?", brandID).Find(&connections).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch connections",
		})
	}

	// Return list with data/count format (REST standard for collections)
	return c.JSON(fiber.Map{
		"data":  connections,
		"count": len(connections),
	})
}

// DisconnectAccount removes a social connection
func (h *SocialHandler) DisconnectAccount(c *fiber.Ctx) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID := c.Params("id")
	connectionID := c.Params("connection_id")

	if brandID == "" || connectionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID and connection ID are required",
		})
	}

	// Verify brand ownership
	brandUUID, err := uuid.Parse(brandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Delete connection
	db := database.GetDB()
	result := db.Where("id = ? AND brand_id = ?", connectionID, brandID).Delete(&models.SocialConnection{})

	if result.Error != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to disconnect account",
		})
	}

	if result.RowsAffected == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// Return 204 No Content (REST standard for successful deletion)
	return c.SendStatus(fiber.StatusNoContent)
}

// encryptToken encrypts an OAuth token using AES-GCM
func (h *SocialHandler) encryptToken(plaintext string) ([]byte, error) {
	// Use JWT secret as encryption key (in production, use a dedicated encryption key)
	key := []byte(h.encryptionKey)
	if len(key) > 32 {
		key = key[:32]
	} else if len(key) < 32 {
		// Pad key to 32 bytes
		padding := make([]byte, 32-len(key))
		key = append(key, padding...)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return ciphertext, nil
}

// decryptToken decrypts an OAuth token
func (h *SocialHandler) decryptToken(ciphertext []byte) (string, error) {
	key := []byte(h.encryptionKey)
	if len(key) > 32 {
		key = key[:32]
	} else if len(key) < 32 {
		padding := make([]byte, 32-len(key))
		key = append(key, padding...)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// EncodeToken is a helper to base64 encode encrypted token for storage
func EncodeToken(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// DecodeToken is a helper to base64 decode encrypted token from storage
func DecodeToken(encoded string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(encoded)
}
