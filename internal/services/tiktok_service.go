package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

// TikTokService handles TikTok API interactions
type TikTokService struct {
	clientKey    string
	clientSecret string
	redirectURI  string
	scopes       string
	httpClient   *http.Client
}

// NewTikTokService creates a new TikTokService
func NewTikTokService(clientKey, clientSecret, redirectURI, scopes string) *TikTokService {
	return &TikTokService{
		clientKey:    clientKey,
		clientSecret: clientSecret,
		redirectURI:  redirectURI,
		scopes:       scopes,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// BuildOAuthURL builds the TikTok OAuth authorization URL
func (s *TikTokService) BuildOAuthURL(state string) string {
	// TikTok for Business OAuth URL
	return fmt.Sprintf(
		"https://www.tiktok.com/v2/auth/authorize/?"+
			"client_key=%s&"+
			"redirect_uri=%s&"+
			"state=%s&"+
			"scope=%s&"+
			"response_type=code",
		s.clientKey,
		url.QueryEscape(s.redirectURI),
		state,
		url.QueryEscape(s.scopes),
	)
}

// ExchangeCodeForToken exchanges an authorization code for an access token
func (s *TikTokService) ExchangeCodeForToken(ctx context.Context, code string) (*TikTokTokenResponse, error) {
	log.Printf("🔵 [TIKTOK] Exchanging code for token")

	apiURL := "https://open.tiktokapis.com/v2/oauth/token/"

	// TikTok uses form data for token exchange
	formData := url.Values{
		"client_key":    {s.clientKey},
		"client_secret": {s.clientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {s.redirectURI},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewBufferString(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [TIKTOK] Token exchange failed: %s", string(body))
		var errResp TikTokErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Code != "" {
			return nil, fmt.Errorf("tiktok error: %s - %s", errResp.Error.Code, errResp.Error.Message)
		}
		return nil, fmt.Errorf("tiktok API error: %s", string(body))
	}

	var tokenResp TikTokTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [TIKTOK] Token exchange successful, expires in: %d seconds", tokenResp.ExpiresIn)
	return &tokenResp, nil
}

// RefreshToken refreshes an access token using a refresh token
func (s *TikTokService) RefreshToken(ctx context.Context, refreshToken string) (*TikTokTokenResponse, error) {
	log.Printf("🔵 [TIKTOK] Refreshing token")

	apiURL := "https://open.tiktokapis.com/v2/oauth/token/"

	formData := url.Values{
		"client_key":    {s.clientKey},
		"client_secret": {s.clientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewBufferString(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [TIKTOK] Token refresh failed: %s", string(body))
		return nil, fmt.Errorf("tiktok API error: %s", string(body))
	}

	var tokenResp TikTokTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [TIKTOK] Token refreshed, expires in: %d seconds", tokenResp.ExpiresIn)
	return &tokenResp, nil
}

// GetUserInfo fetches the authenticated user's info
func (s *TikTokService) GetUserInfo(ctx context.Context, accessToken string) (*TikTokUserInfo, error) {
	log.Printf("🔵 [TIKTOK] Fetching user info")

	apiURL := "https://open.tiktokapis.com/v2/user/info/?fields=open_id,union_id,avatar_url,display_name"

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", accessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [TIKTOK] Failed to get user info: %s", string(body))
		return nil, fmt.Errorf("tiktok API error: %s", string(body))
	}

	var userResp TikTokUserInfoResponse
	if err := json.Unmarshal(body, &userResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [TIKTOK] Got user info: %s", userResp.Data.User.DisplayName)
	return &userResp.Data.User, nil
}

// IsConfigured returns true if TikTok OAuth is configured
func (s *TikTokService) IsConfigured() bool {
	return s.clientKey != "" && s.clientSecret != ""
}

// ====== TikTok Response Types ======

// TikTokTokenResponse is the response from token exchange
type TikTokTokenResponse struct {
	AccessToken      string `json:"access_token"`
	ExpiresIn        int    `json:"expires_in"` // Seconds until expiry
	OpenID           string `json:"open_id"`    // TikTok user's unique ID for your app
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresIn int    `json:"refresh_expires_in"` // Seconds until refresh token expires
	Scope            string `json:"scope"`
	TokenType        string `json:"token_type"`
}

// TikTokUserInfoResponse is the response from /user/info
type TikTokUserInfoResponse struct {
	Data struct {
		User TikTokUserInfo `json:"user"`
	} `json:"data"`
	Error TikTokError `json:"error"`
}

// TikTokUserInfo contains user information
type TikTokUserInfo struct {
	OpenID      string `json:"open_id"`
	UnionID     string `json:"union_id"`
	AvatarURL   string `json:"avatar_url"`
	DisplayName string `json:"display_name"`
}

// TikTokErrorResponse is an error response from TikTok
type TikTokErrorResponse struct {
	Error TikTokError `json:"error"`
}

// TikTokError is an error from TikTok API
type TikTokError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	LogID   string `json:"log_id"`
}
