package handlers

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/url"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/config"
	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
)

// SocialHandler handles social media connection operations
type SocialHandler struct {
	encryptionKey   string
	facebookService *services.FacebookService
	tiktokService   *services.TikTokService
	facebookConfig  config.FacebookConfig
	tiktokConfig    config.TikTokConfig
	mobileAppScheme string
}

// NewSocialHandler creates a new social handler
func NewSocialHandler(
	encryptionKey string,
	facebookService *services.FacebookService,
	tiktokService *services.TikTokService,
	facebookConfig config.FacebookConfig,
	tiktokConfig config.TikTokConfig,
	mobileAppScheme string,
) *SocialHandler {
	return &SocialHandler{
		encryptionKey:   encryptionKey,
		facebookService: facebookService,
		tiktokService:   tiktokService,
		facebookConfig:  facebookConfig,
		tiktokConfig:    tiktokConfig,
		mobileAppScheme: mobileAppScheme,
	}
}

// GetConnectURL initiates OAuth flow for a social platform
func (h *SocialHandler) GetConnectURL(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] GetConnectURL - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	platform := c.Params("platform")

	if brandIDParam == "" || platform == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID and platform are required",
		})
	}

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Validate platform
	if platform != "facebook" && platform != "tiktok" && platform != "instagram" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":               "Platform must be 'facebook', 'instagram', or 'tiktok'",
			"supported_platforms": []string{"facebook", "instagram", "tiktok"},
		})
	}

	// Generate OAuth state and store in Redis
	state, err := services.GenerateOAuthState(brandUUID, userID, platform)
	if err != nil {
		log.Printf("🔴 [SOCIAL] Failed to generate OAuth state: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to initiate OAuth flow",
		})
	}

	var oauthURL string
	var configured bool

	switch platform {
	case "facebook", "instagram":
		// Instagram uses Facebook's OAuth (Instagram Business accounts are connected via Facebook)
		if !h.facebookService.IsConfigured() {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"error":   "Facebook OAuth not configured",
				"message": "Please contact support to enable Facebook/Instagram connection",
			})
		}
		configured = true
		oauthURL = h.facebookService.BuildOAuthURL(
			h.facebookConfig.RedirectURI,
			h.facebookConfig.Scopes,
			state,
		)

	case "tiktok":
		if !h.tiktokService.IsConfigured() {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"error":   "TikTok OAuth not configured",
				"message": "Please contact support to enable TikTok connection",
			})
		}
		configured = true
		oauthURL = h.tiktokService.BuildOAuthURL(state)
	}

	if !configured {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": fmt.Sprintf("%s OAuth not configured", platform),
		})
	}

	log.Printf("✅ [SOCIAL] Generated OAuth URL for %s, state: %s...", platform, state[:8])

	return c.JSON(fiber.Map{
		"url":      oauthURL,
		"state":    state,
		"platform": platform,
		"message":  "Complete authentication in the browser. You will be redirected back to the app.",
	})
}

// HandleOAuthCallback handles OAuth callback from social platforms (public endpoint)
// This is called by Facebook/TikTok after user authorizes
func (h *SocialHandler) HandleOAuthCallback(c *fiber.Ctx) error {
	platform := c.Params("platform")
	code := c.Query("code")
	state := c.Query("state")
	errorCode := c.Query("error")
	errorDesc := c.Query("error_description")

	log.Printf("🔵 [SOCIAL] OAuth callback received for %s", platform)

	// Handle OAuth errors
	if errorCode != "" {
		log.Printf("🔴 [SOCIAL] OAuth error: %s - %s", errorCode, errorDesc)
		return h.redirectToApp(c, "error", "", platform, fmt.Sprintf("OAuth error: %s", errorDesc))
	}

	if code == "" || state == "" {
		log.Printf("🔴 [SOCIAL] Missing code or state")
		return h.redirectToApp(c, "error", "", platform, "Missing authorization code")
	}

	// Validate OAuth state
	stateData, err := services.ValidateOAuthState(state)
	if err != nil {
		log.Printf("🔴 [SOCIAL] Invalid OAuth state: %v", err)
		return h.redirectToApp(c, "error", "", platform, "Invalid or expired state. Please try again.")
	}

	ctx := context.Background()
	var connection *models.SocialConnection

	switch platform {
	case "facebook":
		connection, err = h.handleFacebookCallback(ctx, code, stateData)
	case "tiktok":
		connection, err = h.handleTikTokCallback(ctx, code, stateData)
	default:
		err = fmt.Errorf("unsupported platform: %s", platform)
	}

	if err != nil {
		log.Printf("🔴 [SOCIAL] OAuth callback failed: %v", err)
		return h.redirectToApp(c, "error", "", platform, err.Error())
	}

	log.Printf("✅ [SOCIAL] OAuth successful, connection ID: %s", connection.ID)
	return h.redirectToApp(c, "success", connection.ID.String(), platform, "")
}

// handleFacebookCallback processes Facebook OAuth callback
func (h *SocialHandler) handleFacebookCallback(ctx context.Context, code string, stateData *services.OAuthStateData) (*models.SocialConnection, error) {
	// 1. Exchange code for access token
	tokenResp, err := h.facebookService.ExchangeCodeForToken(ctx, code, h.facebookConfig.RedirectURI)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}

	// 2. Get long-lived token
	longLivedToken, err := h.facebookService.GetLongLivedToken(ctx, tokenResp.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL] Could not get long-lived token, using short-lived: %v", err)
		longLivedToken = tokenResp
	}

	// 3. Get user's pages
	pagesResp, err := h.facebookService.GetUserPages(ctx, longLivedToken.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to get pages: %w", err)
	}

	if len(pagesResp.Data) == 0 {
		return nil, fmt.Errorf("no Facebook Pages found. Please create a Page first.")
	}

	// For now, use the first page. In production, you'd let the user select.
	// If multiple pages, we should return them and let user select via /select-page endpoint
	page := pagesResp.Data[0]

	// 4. Encrypt the page access token
	encryptedToken, err := h.encryptToken(page.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token: %w", err)
	}

	// 5. Calculate token expiry (page tokens from long-lived user tokens don't expire)
	var tokenExpiry *time.Time
	if longLivedToken.ExpiresIn > 0 {
		expiry := time.Now().Add(time.Duration(longLivedToken.ExpiresIn) * time.Second)
		tokenExpiry = &expiry
	}

	// 6. Create or update social connection
	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		stateData.BrandID, "facebook", page.ID).First(&connection)

	if result.Error != nil {
		// Create new connection
		connection = models.SocialConnection{
			BrandID:           stateData.BrandID,
			Platform:          "facebook",
			ProviderAccountID: page.ID,
			AccountName:       page.Name,
			EncryptedToken:    encryptedToken,
			TokenExpiry:       tokenExpiry,
		}
		if err := db.Create(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to save connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Created new Facebook connection for page: %s", page.Name)
	} else {
		// Update existing connection
		connection.EncryptedToken = encryptedToken
		connection.TokenExpiry = tokenExpiry
		connection.AccountName = page.Name
		if err := db.Save(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to update connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Updated Facebook connection for page: %s", page.Name)
	}

	return &connection, nil
}

// handleTikTokCallback processes TikTok OAuth callback
func (h *SocialHandler) handleTikTokCallback(ctx context.Context, code string, stateData *services.OAuthStateData) (*models.SocialConnection, error) {
	// 1. Exchange code for access token
	tokenResp, err := h.tiktokService.ExchangeCodeForToken(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}

	// 2. Get user info
	userInfo, err := h.tiktokService.GetUserInfo(ctx, tokenResp.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL] Could not get TikTok user info: %v", err)
		userInfo = &services.TikTokUserInfo{
			OpenID:      tokenResp.OpenID,
			DisplayName: "TikTok User",
		}
	}

	// 3. Encrypt the access token
	encryptedToken, err := h.encryptToken(tokenResp.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token: %w", err)
	}

	// 4. Calculate token expiry
	var tokenExpiry *time.Time
	if tokenResp.ExpiresIn > 0 {
		expiry := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
		tokenExpiry = &expiry
	}

	// 5. Create or update social connection
	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		stateData.BrandID, "tiktok", tokenResp.OpenID).First(&connection)

	if result.Error != nil {
		// Create new connection
		connection = models.SocialConnection{
			BrandID:           stateData.BrandID,
			Platform:          "tiktok",
			ProviderAccountID: tokenResp.OpenID,
			AccountName:       userInfo.DisplayName,
			EncryptedToken:    encryptedToken,
			TokenExpiry:       tokenExpiry,
		}
		if err := db.Create(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to save connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Created new TikTok connection for: %s", userInfo.DisplayName)
	} else {
		// Update existing connection
		connection.EncryptedToken = encryptedToken
		connection.TokenExpiry = tokenExpiry
		connection.AccountName = userInfo.DisplayName
		if err := db.Save(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to update connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Updated TikTok connection for: %s", userInfo.DisplayName)
	}

	return &connection, nil
}

// redirectToApp redirects the user back to the mobile app
func (h *SocialHandler) redirectToApp(c *fiber.Ctx, status, connectionID, platform, errorMsg string) error {
	// Build deep link URL
	var redirectURL string

	if status == "success" {
		redirectURL = fmt.Sprintf("%s://oauth-callback?status=success&platform=%s&connection_id=%s",
			h.mobileAppScheme, platform, connectionID)
	} else {
		redirectURL = fmt.Sprintf("%s://oauth-callback?status=error&platform=%s&error=%s",
			h.mobileAppScheme, platform, url.QueryEscape(errorMsg))
	}

	log.Printf("🔵 [SOCIAL] Redirecting to app: %s", redirectURL)

	// For web/browser testing, show a page with the deep link
	// The mobile app should handle the URL scheme
	return c.Redirect(redirectURL, fiber.StatusTemporaryRedirect)
}

// HandleCallback handles OAuth callback from mobile app (protected endpoint)
// This is for when the mobile app receives the callback and sends the code
func (h *SocialHandler) HandleCallback(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] HandleCallback (mobile) - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	type CallbackRequest struct {
		Code     string `json:"code" validate:"required"`
		State    string `json:"state" validate:"required"`
		Platform string `json:"platform"`
	}

	var req CallbackRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	platform := c.Params("platform")
	if platform == "" {
		platform = req.Platform
	}

	if req.Code == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Authorization code is required",
		})
	}

	// Validate OAuth state
	stateData, err := services.ValidateOAuthState(req.State)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid or expired state token. Please restart the connection process.",
		})
	}

	// Verify user matches
	if stateData.UserID != userID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "State token does not match current user",
		})
	}

	ctx := context.Background()
	var connection *models.SocialConnection

	switch platform {
	case "facebook", "instagram":
		connection, err = h.handleFacebookCallback(ctx, req.Code, stateData)
	case "tiktok":
		connection, err = h.handleTikTokCallback(ctx, req.Code, stateData)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Unsupported platform: %s", platform),
		})
	}

	if err != nil {
		log.Printf("🔴 [SOCIAL] Callback failed: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Printf("✅ [SOCIAL] Connection created: %s", connection.ID)

	// Return connection directly (REST standard)
	return c.JSON(connection)
}

// GetFacebookPages returns available Facebook Pages for selection
func (h *SocialHandler) GetFacebookPages(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] GetFacebookPages - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")

	// Resolve brand ID
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get temporary user access token from query (set during OAuth)
	userAccessToken := c.Query("user_token")
	if userAccessToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "User access token required",
			"message": "Complete OAuth first, then use the returned user_token to list pages",
		})
	}

	ctx := context.Background()
	pagesResp, err := h.facebookService.GetUserPages(ctx, userAccessToken)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to get pages: %v", err),
		})
	}

	// Return pages for selection
	pages := make([]fiber.Map, len(pagesResp.Data))
	for i, page := range pagesResp.Data {
		pictureURL := ""
		if page.Picture != nil {
			pictureURL = page.Picture.Data.URL
		}
		pages[i] = fiber.Map{
			"id":        page.ID,
			"name":      page.Name,
			"category":  page.Category,
			"picture":   pictureURL,
			"fan_count": page.FanCount,
		}
	}

	return c.JSON(fiber.Map{
		"data":    pages,
		"count":   len(pages),
		"message": "Select a page to connect. Use POST /brands/:id/social/facebook/select-page with page_id",
	})
}

// ListConnections returns all social connections for a brand
func (h *SocialHandler) ListConnections(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] ListConnections - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")

	// Resolve brand ID ("current" or UUID)
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get connections
	db := database.GetDB()
	var connections []models.SocialConnection

	if err := db.Where("brand_id = ?", brandUUID).Find(&connections).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch connections",
		})
	}

	// Add status info to each connection
	response := make([]fiber.Map, len(connections))
	for i, conn := range connections {
		status := "connected"
		if conn.TokenExpiry != nil && conn.TokenExpiry.Before(time.Now()) {
			status = "expired"
		}

		response[i] = fiber.Map{
			"id":                  conn.ID,
			"brand_id":            conn.BrandID,
			"platform":            conn.Platform,
			"provider_account_id": conn.ProviderAccountID,
			"account_name":        conn.AccountName,
			"status":              status,
			"token_expires_at":    conn.TokenExpiry,
			"created_at":          conn.CreatedAt,
			"updated_at":          conn.UpdatedAt,
		}
	}

	log.Printf("✅ [SOCIAL] Found %d connections", len(connections))

	// Return list with data/count format (REST standard for collections)
	return c.JSON(fiber.Map{
		"data":  response,
		"count": len(response),
	})
}

// DisconnectAccount removes a social connection
func (h *SocialHandler) DisconnectAccount(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] DisconnectAccount - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	connectionID := c.Params("connection_id")

	if brandIDParam == "" || connectionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Brand ID and connection ID are required",
		})
	}

	// Resolve brand ID
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Delete connection
	db := database.GetDB()
	result := db.Where("id = ? AND brand_id = ?", connectionID, brandUUID).Delete(&models.SocialConnection{})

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

	log.Printf("✅ [SOCIAL] Disconnected account: %s", connectionID)

	// Return 204 No Content (REST standard for successful deletion)
	return c.SendStatus(fiber.StatusNoContent)
}

// RefreshConnection refreshes an expired social connection token
func (h *SocialHandler) RefreshConnection(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] RefreshConnection - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	connectionID := c.Params("connection_id")

	// Resolve brand ID
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	// Verify brand ownership
	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get connection
	db := database.GetDB()
	var connection models.SocialConnection
	if err := db.Where("id = ? AND brand_id = ?", connectionID, brandUUID).First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// For now, return instruction to re-authenticate
	// In production, you'd implement token refresh for platforms that support it
	return c.JSON(fiber.Map{
		"message":     "Please re-authenticate to refresh the connection",
		"connect_url": fmt.Sprintf("/api/v1/brands/%s/social/%s/connect", brandIDParam, connection.Platform),
	})
}

// encryptToken encrypts an OAuth token using AES-GCM
func (h *SocialHandler) encryptToken(plaintext string) ([]byte, error) {
	key := []byte(h.encryptionKey)
	if len(key) > 32 {
		key = key[:32]
	} else if len(key) < 32 {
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
