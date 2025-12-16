package handlers

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// SocialPageHandler handles multi-page social media connection operations
type SocialPageHandler struct {
	encryptionKey   string
	facebookService *services.FacebookService
	facebookAppID   string // Current Facebook App ID from environment
	environment     string // Current environment (development/staging/production)
}

// NewSocialPageHandler creates a new social page handler
func NewSocialPageHandler(encryptionKey string, facebookService *services.FacebookService) *SocialPageHandler {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "production"
	}

	return &SocialPageHandler{
		encryptionKey:   encryptionKey,
		facebookService: facebookService,
		facebookAppID:   os.Getenv("FACEBOOK_APP_ID"),
		environment:     env,
	}
}

// GetFacebookAppID returns the current Facebook App ID
func (h *SocialPageHandler) GetFacebookAppID() string {
	return h.facebookAppID
}

// GetEnvironment returns the current environment
func (h *SocialPageHandler) GetEnvironment() string {
	return h.environment
}

// GetAvailablePages returns Facebook Pages available for connection after SDK login
// POST /brands/current/social/facebook/available-pages
func (h *SocialPageHandler) GetAvailablePages(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] GetAvailablePages - Request received")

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

	// Parse request
	type AvailablePagesRequest struct {
		AccessToken string `json:"access_token"`
	}

	var req AvailablePagesRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.AccessToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "access_token is required",
		})
	}

	ctx := context.Background()

	// Validate token
	debugResp, err := h.facebookService.DebugToken(ctx, req.AccessToken)
	if err != nil || !debugResp.Data.IsValid {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid or expired Facebook access token",
		})
	}

	// Get user info
	userInfo, err := h.facebookService.GetUserInfo(ctx, req.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL-PAGE] Could not get user info: %v", err)
	}

	// Get pages with Instagram accounts
	pagesWithIG, err := h.facebookService.GetPagesWithInstagram(ctx, req.AccessToken)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to fetch pages: %v", err),
		})
	}

	if len(pagesWithIG) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":    "No Facebook Pages found. Please create a Facebook Page first.",
			"help_url": "https://www.facebook.com/pages/create",
		})
	}

	// Get existing connections for this brand
	db := database.GetDB()
	var existingConnections []models.SocialConnection
	db.Where("brand_id = ?", brandUUID).Find(&existingConnections)

	// Build map of connected page IDs
	connectedPages := make(map[string]bool)
	connectedIG := make(map[string]bool)
	for _, conn := range existingConnections {
		if conn.Platform == "facebook" {
			connectedPages[conn.ProviderAccountID] = true
		} else if conn.Platform == "instagram" {
			connectedIG[conn.ProviderAccountID] = true
		}
	}

	// Build response
	availablePages := make([]models.AvailablePage, 0, len(pagesWithIG))
	for _, page := range pagesWithIG {
		pictureURL := ""
		if page.Picture != nil {
			pictureURL = page.Picture.Data.URL
		}

		ap := models.AvailablePage{
			PageID:         page.ID,
			Name:           page.Name,
			Category:       page.Category,
			PictureURL:     pictureURL,
			FollowersCount: page.FanCount,
			IsConnected:    connectedPages[page.ID],
		}

		// Add Instagram account if linked
		if page.InstagramAccount != nil {
			ap.InstagramAccount = &models.AvailableInstagramAccount{
				InstagramID:       page.InstagramAccount.ID,
				Username:          page.InstagramAccount.Username,
				ProfilePictureURL: page.InstagramAccount.ProfilePictureURL,
				FollowersCount:    page.InstagramAccount.FollowersCount,
				IsConnected:       connectedIG[page.InstagramAccount.ID],
			}
		}

		availablePages = append(availablePages, ap)
	}

	response := fiber.Map{
		"data": availablePages,
	}

	if userInfo != nil {
		response["user_name"] = userInfo.Name
		response["user_id"] = userInfo.ID
	}

	log.Printf("✅ [SOCIAL-PAGE] Found %d available pages", len(availablePages))
	return c.JSON(response)
}

// ConnectPages connects one or more Facebook Pages and their Instagram accounts
// POST /brands/current/social/connect-pages
func (h *SocialPageHandler) ConnectPages(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] ConnectPages - Request received")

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

	// Parse request
	type ConnectPagesRequest struct {
		AccessToken string                      `json:"access_token"`
		Pages       []models.ConnectPageRequest `json:"pages"`
	}

	var req ConnectPagesRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.AccessToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "access_token is required",
		})
	}

	if len(req.Pages) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "At least one page must be selected",
		})
	}

	ctx := context.Background()

	// Get long-lived token
	longLivedToken, err := h.facebookService.GetLongLivedToken(ctx, req.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL-PAGE] Could not get long-lived token, using short-lived: %v", err)
		longLivedToken = &services.FacebookTokenResponse{
			AccessToken: req.AccessToken,
			ExpiresIn:   3600,
		}
	}

	// Get all pages to find the selected ones
	pagesWithIG, err := h.facebookService.GetPagesWithInstagram(ctx, longLivedToken.AccessToken)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to fetch pages: %v", err),
		})
	}

	// Build map of pages by ID
	pageMap := make(map[string]services.FacebookPageWithInstagram)
	for _, page := range pagesWithIG {
		pageMap[page.ID] = page
	}

	db := database.GetDB()
	var connectedPages []models.SocialConnectionResponse
	fbCount, igCount := 0, 0

	for _, pageReq := range req.Pages {
		page, found := pageMap[pageReq.PageID]
		if !found {
			log.Printf("⚠️ [SOCIAL-PAGE] Page %s not found in user's pages", pageReq.PageID)
			continue
		}

		// 🔥 MULTI-BRAND SUPPORT: Allow same page to connect to multiple brands
		// Only check if THIS SPECIFIC brand already has this page connected (prevent duplicates)
		var existingConn models.SocialConnection
		result := db.Where("provider_account_id = ? AND platform = ? AND brand_id = ?",
			page.ID, "facebook", brandUUID).First(&existingConn)
		if result.Error == nil {
			log.Printf("ℹ️ [SOCIAL-PAGE] Page '%s' already connected to this brand, updating...", page.Name)
			// Don't return error - we'll update the existing connection below
		}

		// Encrypt the page access token
		encryptedToken, err := h.encryptToken(page.AccessToken)
		if err != nil {
			log.Printf("🔴 [SOCIAL-PAGE] Failed to encrypt token for page %s: %v", page.ID, err)
			continue
		}

		// Calculate token expiry (page tokens from long-lived user tokens are long-lived)
		var tokenExpiry *time.Time
		if longLivedToken.ExpiresIn > 0 {
			exp := time.Now().Add(time.Duration(longLivedToken.ExpiresIn) * time.Second)
			tokenExpiry = &exp
		}

		pictureURL := ""
		if page.Picture != nil {
			pictureURL = page.Picture.Data.URL
		}

		// Create or update Facebook page connection
		var fbConn models.SocialConnection
		result = db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
			brandUUID, "facebook", page.ID).First(&fbConn)

		if result.Error != nil {
			// Create new connection
			fbConn = models.SocialConnection{
				BrandID:           brandUUID,
				Platform:          "facebook",
				ProviderAccountID: page.ID,
				AccountName:       page.Name,
				PictureURL:        pictureURL,
				Category:          page.Category,
				FollowersCount:    page.FanCount,
				EncryptedToken:    encryptedToken,
				TokenExpiry:       tokenExpiry,
				AIEnabled:         true,
				AutoPostEnabled:   true,
				Status:            models.ConnectionStatusConnected,
				FacebookAppID:     h.facebookAppID, // Track which FB App created this token
				Environment:       h.environment,   // Track environment
			}
			if err := db.Create(&fbConn).Error; err != nil {
				log.Printf("🔴 [SOCIAL-PAGE] Failed to create FB connection: %v", err)
				continue
			}
			log.Printf("✅ [SOCIAL-PAGE] Created Facebook connection: %s (App: %s)", page.Name, h.facebookAppID)
		} else {
			// Update existing connection
			fbConn.EncryptedToken = encryptedToken
			fbConn.TokenExpiry = tokenExpiry
			fbConn.AccountName = page.Name
			fbConn.PictureURL = pictureURL
			fbConn.Category = page.Category
			fbConn.FollowersCount = page.FanCount
			fbConn.Status = models.ConnectionStatusConnected
			fbConn.FacebookAppID = h.facebookAppID // Update FB App ID on reconnect
			fbConn.Environment = h.environment     // Update environment
			if err := db.Save(&fbConn).Error; err != nil {
				log.Printf("🔴 [SOCIAL-PAGE] Failed to update FB connection: %v", err)
				continue
			}
			log.Printf("✅ [SOCIAL-PAGE] Updated Facebook connection: %s (App: %s)", page.Name, h.facebookAppID)
		}

		// 🔥 CRITICAL: Subscribe page to webhooks so we receive messages and comments
		// Without this call, Facebook won't send any webhook events for this page!
		webhookFields := []string{"messages", "feed"}
		subResp, subErr := h.facebookService.SubscribePageToWebhooks(ctx, page.AccessToken, page.ID, webhookFields)
		if subErr != nil {
			log.Printf("⚠️ [SOCIAL-PAGE] Failed to subscribe page %s to webhooks: %v", page.Name, subErr)
			// Don't fail the connection, but log the warning
			// The page is connected but won't receive webhooks until this is fixed
		} else if subResp != nil && subResp.Success {
			log.Printf("✅ [SOCIAL-PAGE] Page %s subscribed to webhooks (fields: %v)", page.Name, webhookFields)
		}

		connectedPages = append(connectedPages, fbConn.ToResponse())
		fbCount++

		// Connect Instagram if requested and available
		if pageReq.ConnectInstagram && page.InstagramAccount != nil {
			ig := page.InstagramAccount

			// 🔥 MULTI-BRAND SUPPORT: Allow same Instagram to connect to multiple brands
			// Only check if THIS SPECIFIC brand already has this Instagram connected
			result = db.Where("provider_account_id = ? AND platform = ? AND brand_id = ?",
				ig.ID, "instagram", brandUUID).First(&existingConn)
			if result.Error == nil {
				log.Printf("ℹ️ [SOCIAL-PAGE] Instagram @%s already connected to this brand, updating...", ig.Username)
				// Don't skip - we'll update the existing connection below
			}

			// Create or update Instagram connection
			var igConn models.SocialConnection
			result = db.Where("brand_id = ? AND platform = ? AND provider_account_id = ?",
				brandUUID, "instagram", ig.ID).First(&igConn)

			if result.Error != nil {
				// Create new connection
				igConn = models.SocialConnection{
					BrandID:                    brandUUID,
					Platform:                   "instagram",
					ProviderAccountID:          ig.ID,
					AccountName:                ig.Username,
					PictureURL:                 ig.ProfilePictureURL,
					FollowersCount:             ig.FollowersCount,
					LinkedFacebookConnectionID: &fbConn.ID,
					EncryptedToken:             encryptedToken, // Use same token as FB page
					TokenExpiry:                tokenExpiry,
					AIEnabled:                  true,
					AutoPostEnabled:            true,
					Status:                     models.ConnectionStatusConnected,
					FacebookAppID:              h.facebookAppID, // Track which FB App created this token
					Environment:                h.environment,   // Track environment
				}
				if err := db.Create(&igConn).Error; err != nil {
					log.Printf("🔴 [SOCIAL-PAGE] Failed to create IG connection: %v", err)
					continue
				}
				log.Printf("✅ [SOCIAL-PAGE] Created Instagram connection: @%s (App: %s)", ig.Username, h.facebookAppID)
			} else {
				// Update existing connection
				igConn.EncryptedToken = encryptedToken
				igConn.TokenExpiry = tokenExpiry
				igConn.AccountName = ig.Username
				igConn.PictureURL = ig.ProfilePictureURL
				igConn.FollowersCount = ig.FollowersCount
				igConn.LinkedFacebookConnectionID = &fbConn.ID
				igConn.Status = models.ConnectionStatusConnected
				igConn.FacebookAppID = h.facebookAppID // Update FB App ID on reconnect
				igConn.Environment = h.environment     // Update environment
				if err := db.Save(&igConn).Error; err != nil {
					log.Printf("🔴 [SOCIAL-PAGE] Failed to update IG connection: %v", err)
					continue
				}
				log.Printf("✅ [SOCIAL-PAGE] Updated Instagram connection: @%s (App: %s)", ig.Username, h.facebookAppID)
			}

			connectedPages = append(connectedPages, igConn.ToResponse())
			igCount++
		}
	}

	log.Printf("✅ [SOCIAL-PAGE] Connected %d Facebook pages and %d Instagram accounts", fbCount, igCount)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"data": connectedPages,
		"summary": fiber.Map{
			"facebook_pages_connected":     fbCount,
			"instagram_accounts_connected": igCount,
		},
	})
}

// ListConnectedPages returns all connected pages for a brand
// GET /brands/current/social/pages
// Query params:
//   - platform: "all", "facebook", "instagram" (default: "all")
//   - include_mismatched: "true", "false" (default: "true") - include connections from other FB Apps
func (h *SocialPageHandler) ListConnectedPages(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] ListConnectedPages - Request received")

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

	platform := c.Query("platform", "all")
	includeMismatched := c.Query("include_mismatched", "true") == "true"

	db := database.GetDB()
	var connections []models.SocialConnection

	query := db.Where("brand_id = ?", brandUUID)
	if platform != "all" {
		query = query.Where("platform = ?", platform)
	}

	// Optionally filter out connections from different Facebook Apps
	if !includeMismatched && h.facebookAppID != "" {
		query = query.Where("facebook_app_id = ? OR facebook_app_id IS NULL OR facebook_app_id = ''", h.facebookAppID)
	}

	// Preload linked Facebook connection for Instagram accounts
	if err := query.Preload("LinkedFacebookConnection").Find(&connections).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch connections",
		})
	}

	// Convert to response format with app ID validation
	response := make([]models.SocialConnectionResponse, 0, len(connections))
	fbCount, igCount, needsReconnection, appMismatchCount := 0, 0, 0, 0

	for _, conn := range connections {
		// Use ToResponseWithAppCheck to include mismatch info
		resp := conn.ToResponseWithAppCheck(h.facebookAppID)

		if conn.Platform == "facebook" {
			fbCount++
		} else if conn.Platform == "instagram" {
			igCount++
		}

		if conn.IsTokenExpired() {
			needsReconnection++
		}

		if !resp.AppIDMatch {
			appMismatchCount++
		}

		response = append(response, resp)
	}

	log.Printf("✅ [SOCIAL-PAGE] Found %d connections (%d app mismatches)", len(connections), appMismatchCount)

	return c.JSON(fiber.Map{
		"data": response,
		"summary": fiber.Map{
			"total_connections":  len(connections),
			"facebook_pages":     fbCount,
			"instagram_accounts": igCount,
			"needs_reconnection": needsReconnection,
			"app_mismatch_count": appMismatchCount, // NEW: Count of connections from different FB App
		},
		"meta": fiber.Map{
			"facebook_app_id": h.facebookAppID,
			"environment":     h.environment,
		},
	})
}

// GetConnectedPage returns details about a specific connected page
// GET /brands/current/social/pages/:connection_id
func (h *SocialPageHandler) GetConnectedPage(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] GetConnectedPage - Request received")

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

	connUUID, err := uuid.Parse(connectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	db := database.GetDB()
	var connection models.SocialConnection

	if err := db.Where("id = ? AND brand_id = ?", connUUID, brandUUID).
		Preload("LinkedFacebookConnection").
		First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// Use ToResponseWithAppCheck to include mismatch info
	resp := connection.ToResponseWithAppCheck(h.facebookAppID)

	// TODO: Add detailed stats
	// resp.Stats = &models.SocialConnectionStats{...}

	log.Printf("✅ [SOCIAL-PAGE] Found connection: %s (app_match: %v)", connection.AccountName, resp.AppIDMatch)
	return c.JSON(resp)
}

// UpdatePageSettings updates settings for a connected page
// PATCH /brands/current/social/pages/:connection_id
func (h *SocialPageHandler) UpdatePageSettings(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] UpdatePageSettings - Request received")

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

	connUUID, err := uuid.Parse(connectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	// Parse request
	type UpdateSettingsRequest struct {
		AIEnabled       *bool `json:"ai_enabled"`
		AutoPostEnabled *bool `json:"auto_post_enabled"`
	}

	var req UpdateSettingsRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()
	var connection models.SocialConnection

	if err := db.Where("id = ? AND brand_id = ?", connUUID, brandUUID).
		First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// Update settings
	if req.AIEnabled != nil {
		connection.AIEnabled = *req.AIEnabled
	}
	if req.AutoPostEnabled != nil {
		connection.AutoPostEnabled = *req.AutoPostEnabled
	}

	if err := db.Save(&connection).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update settings",
		})
	}

	log.Printf("✅ [SOCIAL-PAGE] Updated settings for: %s", connection.AccountName)

	return c.JSON(fiber.Map{
		"connection_id":     connection.ID,
		"platform":          connection.Platform,
		"page_id":           connection.ProviderAccountID,
		"page_name":         connection.AccountName,
		"ai_enabled":        connection.AIEnabled,
		"auto_post_enabled": connection.AutoPostEnabled,
		"updated_at":        connection.UpdatedAt,
	})
}

// DisconnectPage removes a connected page
// DELETE /brands/current/social/pages/:connection_id
func (h *SocialPageHandler) DisconnectPage(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] DisconnectPage - Request received")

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

	connUUID, err := uuid.Parse(connectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	// Parse optional request body
	type DisconnectRequest struct {
		DisconnectLinkedInstagram bool `json:"disconnect_linked_instagram"`
	}

	var req DisconnectRequest
	_ = c.BodyParser(&req) // Ignore error, it's optional

	db := database.GetDB()
	var connection models.SocialConnection

	if err := db.Where("id = ? AND brand_id = ?", connUUID, brandUUID).
		First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// If disconnecting Facebook page, optionally disconnect linked Instagram
	if connection.Platform == "facebook" && req.DisconnectLinkedInstagram {
		db.Where("linked_facebook_connection_id = ?", connection.ID).
			Delete(&models.SocialConnection{})
		log.Printf("✅ [SOCIAL-PAGE] Disconnected linked Instagram accounts")
	}

	if err := db.Delete(&connection).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to disconnect page",
		})
	}

	log.Printf("✅ [SOCIAL-PAGE] Disconnected: %s", connection.AccountName)
	return c.SendStatus(fiber.StatusNoContent)
}

// ReconnectPage refreshes the token for an expired connection
// POST /brands/current/social/pages/:connection_id/reconnect
func (h *SocialPageHandler) ReconnectPage(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] ReconnectPage - Request received")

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

	connUUID, err := uuid.Parse(connectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	// Parse request
	type ReconnectRequest struct {
		AccessToken string `json:"access_token"`
	}

	var req ReconnectRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.AccessToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "access_token is required",
		})
	}

	db := database.GetDB()
	var connection models.SocialConnection

	if err := db.Where("id = ? AND brand_id = ?", connUUID, brandUUID).
		First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	ctx := context.Background()

	// Get long-lived token
	longLivedToken, err := h.facebookService.GetLongLivedToken(ctx, req.AccessToken)
	if err != nil {
		log.Printf("⚠️ [SOCIAL-PAGE] Could not get long-lived token: %v", err)
		longLivedToken = &services.FacebookTokenResponse{
			AccessToken: req.AccessToken,
			ExpiresIn:   3600,
		}
	}

	// Get the page access token for this specific page
	pages, err := h.facebookService.GetUserPages(ctx, longLivedToken.AccessToken)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to fetch pages: %v", err),
		})
	}

	// Find the matching page
	var pageToken string
	for _, page := range pages.Data {
		if page.ID == connection.ProviderAccountID {
			pageToken = page.AccessToken
			break
		}
	}

	if pageToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Page not found. You may have lost admin access to this page.",
		})
	}

	// Encrypt new token
	encryptedToken, err := h.encryptToken(pageToken)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to encrypt token",
		})
	}

	// Update connection
	var tokenExpiry *time.Time
	if longLivedToken.ExpiresIn > 0 {
		exp := time.Now().Add(time.Duration(longLivedToken.ExpiresIn) * time.Second)
		tokenExpiry = &exp
	}

	connection.EncryptedToken = encryptedToken
	connection.TokenExpiry = tokenExpiry
	connection.Status = models.ConnectionStatusConnected
	connection.FacebookAppID = h.facebookAppID // Update to current FB App
	connection.Environment = h.environment     // Update environment

	if err := db.Save(&connection).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update connection",
		})
	}

	// Also update linked Instagram accounts (including app ID)
	db.Model(&models.SocialConnection{}).
		Where("linked_facebook_connection_id = ?", connection.ID).
		Updates(map[string]interface{}{
			"encrypted_token": encryptedToken,
			"token_expiry":    tokenExpiry,
			"status":          models.ConnectionStatusConnected,
			"facebook_app_id": h.facebookAppID,
			"environment":     h.environment,
		})

	// 🔥 CRITICAL: Re-subscribe page to webhooks after reconnection
	webhookFields := []string{"messages", "feed"}
	webhookSubscribed := false
	subResp, subErr := h.facebookService.SubscribePageToWebhooks(ctx, pageToken, connection.ProviderAccountID, webhookFields)
	if subErr != nil {
		log.Printf("⚠️ [SOCIAL-PAGE] Failed to re-subscribe page %s to webhooks: %v", connection.AccountName, subErr)
	} else if subResp != nil && subResp.Success {
		log.Printf("✅ [SOCIAL-PAGE] Page %s re-subscribed to webhooks", connection.AccountName)
		webhookSubscribed = true
	}

	log.Printf("✅ [SOCIAL-PAGE] Reconnected: %s", connection.AccountName)

	return c.JSON(fiber.Map{
		"connection_id":      connection.ID,
		"platform":           connection.Platform,
		"page_id":            connection.ProviderAccountID,
		"page_name":          connection.AccountName,
		"status":             connection.Status,
		"token_expires_at":   tokenExpiry,
		"reconnected_at":     time.Now(),
		"webhook_subscribed": webhookSubscribed,
	})
}

// BulkUpdatePageSettings updates settings for multiple pages at once
// PATCH /brands/current/social/pages/bulk-update
func (h *SocialPageHandler) BulkUpdatePageSettings(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] BulkUpdatePageSettings - Request received")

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

	// Parse request
	type BulkUpdateRequest struct {
		ConnectionIDs []string `json:"connection_ids"`
		Settings      struct {
			AIEnabled       *bool `json:"ai_enabled"`
			AutoPostEnabled *bool `json:"auto_post_enabled"`
		} `json:"settings"`
	}

	var req BulkUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if len(req.ConnectionIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "connection_ids is required",
		})
	}

	db := database.GetDB()

	// Build update map
	updates := make(map[string]interface{})
	if req.Settings.AIEnabled != nil {
		updates["ai_enabled"] = *req.Settings.AIEnabled
	}
	if req.Settings.AutoPostEnabled != nil {
		updates["auto_post_enabled"] = *req.Settings.AutoPostEnabled
	}

	if len(updates) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "At least one setting must be provided",
		})
	}

	// Update connections
	result := db.Model(&models.SocialConnection{}).
		Where("id IN ? AND brand_id = ?", req.ConnectionIDs, brandUUID).
		Updates(updates)

	if result.Error != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update settings",
		})
	}

	// Fetch updated connections
	var connections []models.SocialConnection
	db.Where("id IN ? AND brand_id = ?", req.ConnectionIDs, brandUUID).Find(&connections)

	response := make([]fiber.Map, 0, len(connections))
	for _, conn := range connections {
		response = append(response, fiber.Map{
			"connection_id":     conn.ID,
			"ai_enabled":        conn.AIEnabled,
			"auto_post_enabled": conn.AutoPostEnabled,
		})
	}

	log.Printf("✅ [SOCIAL-PAGE] Bulk updated %d connections", result.RowsAffected)

	return c.JSON(fiber.Map{
		"updated_count": result.RowsAffected,
		"data":          response,
	})
}

// CleanupMismatchedConnections removes connections made with different Facebook Apps
// DELETE /brands/current/social/cleanup-mismatched
func (h *SocialPageHandler) CleanupMismatchedConnections(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] CleanupMismatchedConnections - Request received")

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

	// Parse request
	type CleanupRequest struct {
		Confirm bool `json:"confirm"`
	}

	var req CleanupRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if !req.Confirm {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "Please set confirm: true to proceed with cleanup",
			"warning": "This will permanently delete connections made with different Facebook Apps",
		})
	}

	if h.facebookAppID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "FACEBOOK_APP_ID not configured",
		})
	}

	db := database.GetDB()

	// Find mismatched connections
	var mismatchedConnections []models.SocialConnection
	db.Where("brand_id = ? AND facebook_app_id != ? AND facebook_app_id IS NOT NULL AND facebook_app_id != ''",
		brandUUID, h.facebookAppID).Find(&mismatchedConnections)

	if len(mismatchedConnections) == 0 {
		return c.JSON(fiber.Map{
			"deleted_count": 0,
			"message":       "No mismatched connections found",
		})
	}

	// Collect IDs for deletion
	connectionIDs := make([]uuid.UUID, len(mismatchedConnections))
	deletedPages := make([]string, 0)
	for i, conn := range mismatchedConnections {
		connectionIDs[i] = conn.ID
		deletedPages = append(deletedPages, fmt.Sprintf("%s (%s)", conn.AccountName, conn.Platform))
	}

	// Delete mismatched connections
	result := db.Where("id IN ?", connectionIDs).Delete(&models.SocialConnection{})
	if result.Error != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete connections",
		})
	}

	log.Printf("✅ [SOCIAL-PAGE] Cleaned up %d mismatched connections for brand %s", result.RowsAffected, brandUUID)

	return c.JSON(fiber.Map{
		"deleted_count": result.RowsAffected,
		"deleted_pages": deletedPages,
		"message":       fmt.Sprintf("Removed %d connections from different Facebook App environments", result.RowsAffected),
		"current_app":   h.facebookAppID,
	})
}

// GetEnvironmentInfo returns the current Facebook App environment info
// GET /system/environment
func (h *SocialPageHandler) GetEnvironmentInfo(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] GetEnvironmentInfo - Request received")

	return c.JSON(fiber.Map{
		"environment":       h.environment,
		"facebook_app_id":   h.facebookAppID,
		"facebook_app_name": os.Getenv("FACEBOOK_APP_NAME"), // Optional
		"features": fiber.Map{
			"facebook_login":  h.facebookService.IsConfigured(),
			"instagram_login": h.facebookService.IsConfigured(), // Same as Facebook
			"tiktok_login":    false,                            // TODO: Check TikTok service
		},
	})
}

// SubscribePageToWebhooks manually subscribes a connected page to webhooks
// This is useful for pages connected before webhook subscription was implemented
// POST /brands/:id/social/pages/:connection_id/subscribe-webhooks
func (h *SocialPageHandler) SubscribePageToWebhooks(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] SubscribePageToWebhooks - Request received")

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

	connUUID, err := uuid.Parse(connectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	db := database.GetDB()
	var connection models.SocialConnection

	if err := db.Where("id = ? AND brand_id = ?", connUUID, brandUUID).
		First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// Only Facebook pages can be subscribed
	if connection.Platform != "facebook" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Only Facebook pages can be subscribed to webhooks",
		})
	}

	// Decrypt the page access token
	pageToken, err := h.decryptToken(connection.EncryptedToken)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to decrypt page token",
		})
	}

	ctx := context.Background()

	// Subscribe to webhooks
	webhookFields := []string{"messages", "feed"}
	subResp, subErr := h.facebookService.SubscribePageToWebhooks(ctx, pageToken, connection.ProviderAccountID, webhookFields)
	if subErr != nil {
		log.Printf("🔴 [SOCIAL-PAGE] Failed to subscribe page %s to webhooks: %v", connection.AccountName, subErr)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   fmt.Sprintf("Failed to subscribe to webhooks: %v", subErr),
			"page_id": connection.ProviderAccountID,
		})
	}

	if subResp != nil && subResp.Success {
		log.Printf("✅ [SOCIAL-PAGE] Page %s manually subscribed to webhooks", connection.AccountName)
	}

	return c.JSON(fiber.Map{
		"connection_id":      connection.ID,
		"page_id":            connection.ProviderAccountID,
		"page_name":          connection.AccountName,
		"webhook_subscribed": subResp != nil && subResp.Success,
		"subscribed_fields":  webhookFields,
		"message":            "Page successfully subscribed to webhooks. You should now receive messages and feed events.",
	})
}

// GetPageWebhookStatus checks the webhook subscription status for a connected page
// GET /brands/:id/social/pages/:connection_id/webhook-status
func (h *SocialPageHandler) GetPageWebhookStatus(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] GetPageWebhookStatus - Request received")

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

	connUUID, err := uuid.Parse(connectionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	db := database.GetDB()
	var connection models.SocialConnection

	if err := db.Where("id = ? AND brand_id = ?", connUUID, brandUUID).
		First(&connection).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Connection not found",
		})
	}

	// Only Facebook pages have webhook subscriptions
	if connection.Platform != "facebook" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Only Facebook pages have webhook subscriptions",
		})
	}

	// Decrypt the page access token
	pageToken, err := h.decryptToken(connection.EncryptedToken)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to decrypt page token",
		})
	}

	ctx := context.Background()

	// Get webhook subscription status
	subInfo, subErr := h.facebookService.GetPageWebhookSubscription(ctx, pageToken, connection.ProviderAccountID)
	if subErr != nil {
		log.Printf("🔴 [SOCIAL-PAGE] Failed to get webhook status for page %s: %v", connection.AccountName, subErr)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   fmt.Sprintf("Failed to get webhook status: %v", subErr),
			"page_id": connection.ProviderAccountID,
		})
	}

	// Check if our app is subscribed
	isSubscribed := false
	var subscribedFields []string
	for _, app := range subInfo.Data {
		if app.ID == h.facebookAppID {
			isSubscribed = true
			subscribedFields = app.SubscribedFields
			break
		}
	}

	return c.JSON(fiber.Map{
		"connection_id":     connection.ID,
		"page_id":           connection.ProviderAccountID,
		"page_name":         connection.AccountName,
		"is_subscribed":     isSubscribed,
		"subscribed_fields": subscribedFields,
		"subscribed_apps":   subInfo.Data,
		"current_app_id":    h.facebookAppID,
	})
}

// SubscribeAllPagesToWebhooks subscribes all connected Facebook pages for a brand to webhooks
// POST /brands/:id/social/subscribe-all-webhooks
func (h *SocialPageHandler) SubscribeAllPagesToWebhooks(c *fiber.Ctx) error {
	log.Printf("🔵 [SOCIAL-PAGE] SubscribeAllPagesToWebhooks - Request received")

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

	// Get all Facebook pages for this brand
	if err := db.Where("brand_id = ? AND platform = ?", brandUUID, "facebook").
		Find(&connections).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch connections",
		})
	}

	if len(connections) == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "No Facebook pages found for this brand",
		})
	}

	ctx := context.Background()
	webhookFields := []string{"messages", "feed"}

	results := make([]fiber.Map, 0, len(connections))
	successCount := 0
	failureCount := 0

	for _, conn := range connections {
		// Decrypt the page access token
		pageToken, err := h.decryptToken(conn.EncryptedToken)
		if err != nil {
			results = append(results, fiber.Map{
				"page_id":   conn.ProviderAccountID,
				"page_name": conn.AccountName,
				"success":   false,
				"error":     "Failed to decrypt token",
			})
			failureCount++
			continue
		}

		// Subscribe to webhooks
		subResp, subErr := h.facebookService.SubscribePageToWebhooks(ctx, pageToken, conn.ProviderAccountID, webhookFields)
		if subErr != nil {
			results = append(results, fiber.Map{
				"page_id":   conn.ProviderAccountID,
				"page_name": conn.AccountName,
				"success":   false,
				"error":     subErr.Error(),
			})
			failureCount++
			continue
		}

		success := subResp != nil && subResp.Success
		if success {
			successCount++
		} else {
			failureCount++
		}

		results = append(results, fiber.Map{
			"page_id":           conn.ProviderAccountID,
			"page_name":         conn.AccountName,
			"success":           success,
			"subscribed_fields": webhookFields,
		})
	}

	log.Printf("✅ [SOCIAL-PAGE] Bulk webhook subscription: %d success, %d failed", successCount, failureCount)

	return c.JSON(fiber.Map{
		"total_pages":   len(connections),
		"success_count": successCount,
		"failure_count": failureCount,
		"results":       results,
		"message":       fmt.Sprintf("Subscribed %d of %d pages to webhooks", successCount, len(connections)),
	})
}

// encryptToken encrypts an OAuth token using AES-GCM
func (h *SocialPageHandler) encryptToken(plaintext string) ([]byte, error) {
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

// decryptToken decrypts an OAuth token using AES-GCM
func (h *SocialPageHandler) decryptToken(ciphertext []byte) (string, error) {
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
