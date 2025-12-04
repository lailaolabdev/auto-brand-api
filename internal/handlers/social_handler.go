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
	"github.com/google/uuid"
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

// SDKConnectRequest is the request body for SDK-based connections
type SDKConnectRequest struct {
	AccessToken       string `json:"access_token"`        // Required: SDK-obtained token
	PageID            string `json:"page_id"`             // Optional: Facebook Page ID
	PageAccessToken   string `json:"page_access_token"`   // Optional: Facebook Page token
	ProviderAccountID string `json:"provider_account_id"` // Optional: Account ID from SDK
	AccountName       string `json:"account_name"`        // Optional: Display name from SDK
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

// ConnectWithSDK connects a social account using SDK-obtained access token
// This is the RECOMMENDED method for mobile apps using native Facebook/TikTok SDKs
func (h *SocialHandler) ConnectWithSDK(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL] ConnectWithSDK - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	platform := c.Params("platform")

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

	var req SDKConnectRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.AccessToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "access_token is required",
			"message": "Please provide the access token obtained from the native SDK",
		})
	}

	ctx := context.Background()
	var connection *models.SocialConnection

	switch platform {
	case "facebook", "instagram":
		connection, err = h.connectFacebookWithSDK(ctx, brandUUID, &req)
	case "tiktok":
		connection, err = h.connectTikTokWithSDK(ctx, brandUUID, &req)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":               fmt.Sprintf("Unsupported platform: %s", platform),
			"supported_platforms": []string{"facebook", "instagram", "tiktok"},
		})
	}

	if err != nil {
		log.Printf("🔴 [SOCIAL] SDK connect failed: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Printf("✅ [SOCIAL] SDK connection successful: %s (%s)", connection.AccountName, connection.Platform)

	return c.Status(fiber.StatusCreated).JSON(connection)
}

// connectFacebookWithSDK handles Facebook SDK token connection
func (h *SocialHandler) connectFacebookWithSDK(ctx context.Context, brandID uuid.UUID, req *SDKConnectRequest) (*models.SocialConnection, error) {
	// 1. Validate the token with Facebook
	debugResp, err := h.facebookService.DebugToken(ctx, req.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to validate token: %w", err)
	}

	if !debugResp.Data.IsValid {
		return nil, fmt.Errorf("invalid or expired access token")
	}

	log.Printf("✅ [SOCIAL] Facebook token validated: user_id=%s, scopes=%v", debugResp.Data.UserID, debugResp.Data.Scopes)

	// 2. Get long-lived token if this is a short-lived token
	longLivedToken, err := h.facebookService.GetLongLivedToken(ctx, req.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL] Could not get long-lived token, using provided token: %v", err)
		longLivedToken = &services.FacebookTokenResponse{
			AccessToken: req.AccessToken,
			ExpiresIn:   3600,
		}
	}

	// 3. Determine what to connect: Page or User
	var accountID, accountName, tokenToStore string

	if req.PageID != "" {
		// Connecting a specific Facebook Page
		if req.PageAccessToken != "" {
			tokenToStore = req.PageAccessToken
			accountID = req.PageID
			accountName = req.AccountName
			if accountName == "" {
				accountName = "Facebook Page"
			}
		} else {
			// Get page access token from user token
			pagesResp, err := h.facebookService.GetUserPages(ctx, longLivedToken.AccessToken)
			if err != nil {
				return nil, fmt.Errorf("failed to get pages: %w", err)
			}

			var page *services.FacebookPageInfo
			for i := range pagesResp.Data {
				if pagesResp.Data[i].ID == req.PageID {
					page = &pagesResp.Data[i]
					break
				}
			}

			if page == nil {
				return nil, fmt.Errorf("page %s not found or not accessible", req.PageID)
			}

			tokenToStore = page.AccessToken
			accountID = page.ID
			accountName = page.Name
		}
	} else {
		// Get all pages
		pagesResp, err := h.facebookService.GetUserPages(ctx, longLivedToken.AccessToken)
		if err != nil {
			return nil, fmt.Errorf("failed to get pages: %w", err)
		}

		if len(pagesResp.Data) == 0 {
			return nil, fmt.Errorf("no Facebook Pages found. Please create a Page or specify page_id")
		}

		if len(pagesResp.Data) > 1 {
			pagesList := make([]map[string]interface{}, len(pagesResp.Data))
			for i, p := range pagesResp.Data {
				pagesList[i] = map[string]interface{}{
					"id":       p.ID,
					"name":     p.Name,
					"category": p.Category,
				}
			}
			return nil, fmt.Errorf("multiple pages found. Please specify page_id. Available pages: %v", pagesList)
		}

		page := pagesResp.Data[0]
		tokenToStore = page.AccessToken
		accountID = page.ID
		accountName = page.Name
	}

	// 4. Encrypt the token
	encryptedToken, err := h.encryptToken(tokenToStore)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token: %w", err)
	}

	// 5. Calculate expiry
	var tokenExpiry *time.Time
	if longLivedToken.ExpiresIn > 0 {
		expiry := time.Now().Add(time.Duration(longLivedToken.ExpiresIn) * time.Second)
		tokenExpiry = &expiry
	}

	// 6. Create or update connection
	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		brandID, "facebook", accountID).First(&connection)

	if result.Error != nil {
		connection = models.SocialConnection{
			BrandID:           brandID,
			Platform:          "facebook",
			ProviderAccountID: accountID,
			AccountName:       accountName,
			EncryptedToken:    encryptedToken,
			TokenExpiry:       tokenExpiry,
		}
		if err := db.Create(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to save connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Created new Facebook SDK connection: %s", accountName)
	} else {
		connection.EncryptedToken = encryptedToken
		connection.TokenExpiry = tokenExpiry
		connection.AccountName = accountName
		if err := db.Save(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to update connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Updated Facebook SDK connection: %s", accountName)
	}

	return &connection, nil
}

// connectTikTokWithSDK handles TikTok SDK token connection
func (h *SocialHandler) connectTikTokWithSDK(ctx context.Context, brandID uuid.UUID, req *SDKConnectRequest) (*models.SocialConnection, error) {
	// 1. Validate token by getting user info
	userInfo, err := h.tiktokService.GetUserInfo(ctx, req.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to validate token: %w", err)
	}

	log.Printf("✅ [SOCIAL] TikTok token validated: user=%s", userInfo.DisplayName)

	accountID := userInfo.OpenID
	if req.ProviderAccountID != "" {
		accountID = req.ProviderAccountID
	}

	accountName := userInfo.DisplayName
	if req.AccountName != "" {
		accountName = req.AccountName
	}

	// 2. Encrypt the token
	encryptedToken, err := h.encryptToken(req.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token: %w", err)
	}

	// 3. TikTok tokens expire in 24 hours
	expiry := time.Now().Add(24 * time.Hour)
	tokenExpiry := &expiry

	// 4. Create or update connection
	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		brandID, "tiktok", accountID).First(&connection)

	if result.Error != nil {
		connection = models.SocialConnection{
			BrandID:           brandID,
			Platform:          "tiktok",
			ProviderAccountID: accountID,
			AccountName:       accountName,
			EncryptedToken:    encryptedToken,
			TokenExpiry:       tokenExpiry,
		}
		if err := db.Create(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to save connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Created new TikTok SDK connection: %s", accountName)
	} else {
		connection.EncryptedToken = encryptedToken
		connection.TokenExpiry = tokenExpiry
		connection.AccountName = accountName
		if err := db.Save(&connection).Error; err != nil {
			return nil, fmt.Errorf("failed to update connection: %w", err)
		}
		log.Printf("✅ [SOCIAL] Updated TikTok SDK connection: %s", accountName)
	}

	return &connection, nil
}

// HandleOAuthCallback handles OAuth callback from social platforms (public endpoint)
func (h *SocialHandler) HandleOAuthCallback(c *fiber.Ctx) error {
	platform := c.Params("platform")
	code := c.Query("code")
	state := c.Query("state")
	errorCode := c.Query("error")
	errorDesc := c.Query("error_description")

	log.Printf("🔵 [SOCIAL] OAuth callback received for %s", platform)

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
	tokenResp, err := h.facebookService.ExchangeCodeForToken(ctx, code, h.facebookConfig.RedirectURI)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}

	longLivedToken, err := h.facebookService.GetLongLivedToken(ctx, tokenResp.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL] Could not get long-lived token, using short-lived: %v", err)
		longLivedToken = tokenResp
	}

	pagesResp, err := h.facebookService.GetUserPages(ctx, longLivedToken.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to get pages: %w", err)
	}

	if len(pagesResp.Data) == 0 {
		return nil, fmt.Errorf("no Facebook Pages found. Please create a Page first.")
	}

	page := pagesResp.Data[0]

	encryptedToken, err := h.encryptToken(page.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token: %w", err)
	}

	var tokenExpiry *time.Time
	if longLivedToken.ExpiresIn > 0 {
		expiry := time.Now().Add(time.Duration(longLivedToken.ExpiresIn) * time.Second)
		tokenExpiry = &expiry
	}

	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		stateData.BrandID, "facebook", page.ID).First(&connection)

	if result.Error != nil {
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
	tokenResp, err := h.tiktokService.ExchangeCodeForToken(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}

	userInfo, err := h.tiktokService.GetUserInfo(ctx, tokenResp.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL] Could not get TikTok user info: %v", err)
		userInfo = &services.TikTokUserInfo{
			OpenID:      tokenResp.OpenID,
			DisplayName: "TikTok User",
		}
	}

	encryptedToken, err := h.encryptToken(tokenResp.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token: %w", err)
	}

	var tokenExpiry *time.Time
	if tokenResp.ExpiresIn > 0 {
		expiry := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
		tokenExpiry = &expiry
	}

	db := database.GetDB()
	var connection models.SocialConnection

	result := db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
		stateData.BrandID, "tiktok", tokenResp.OpenID).First(&connection)

	if result.Error != nil {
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
	var redirectURL string

	if status == "success" {
		redirectURL = fmt.Sprintf("%s://oauth-callback?status=success&platform=%s&connection_id=%s",
			h.mobileAppScheme, platform, connectionID)
	} else {
		redirectURL = fmt.Sprintf("%s://oauth-callback?status=error&platform=%s&error=%s",
			h.mobileAppScheme, platform, url.QueryEscape(errorMsg))
	}

	log.Printf("🔵 [SOCIAL] Redirecting to app: %s", redirectURL)
	return c.Redirect(redirectURL, fiber.StatusTemporaryRedirect)
}

// HandleCallback handles OAuth callback from mobile app (protected endpoint)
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

	stateData, err := services.ValidateOAuthState(req.State)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid or expired state token. Please restart the connection process.",
		})
	}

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

	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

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
		"message": "Select a page to connect",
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

	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	db := database.GetDB()
	var connections []models.SocialConnection

	if err := db.Where("brand_id = ?", brandUUID).Find(&connections).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch connections",
		})
	}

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

	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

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

	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Invalid brand ID: %v", err),
		})
	}

	_, err = ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	db := database.GetDB()
	var connection models.SocialConnection
	if err := db.Where("id = ? AND brand_id = ?", connectionID, brandUUID).First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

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

// EncodeToken is a helper to base64 encode encrypted token
func EncodeToken(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// DecodeToken is a helper to base64 decode encrypted token
func DecodeToken(encoded string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(encoded)
}
