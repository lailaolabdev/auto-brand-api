package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// FacebookService handles Facebook Graph API interactions
type FacebookService struct {
	appID           string
	appSecret       string
	graphAPIVersion string
	httpClient      *http.Client
}

// NewFacebookService creates a new FacebookService
func NewFacebookService(appID, appSecret, graphAPIVersion string) *FacebookService {
	return &FacebookService{
		appID:           appID,
		appSecret:       appSecret,
		graphAPIVersion: graphAPIVersion,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GraphAPIBaseURL returns the base URL for Graph API
func (s *FacebookService) GraphAPIBaseURL() string {
	return fmt.Sprintf("https://graph.facebook.com/%s", s.graphAPIVersion)
}

// VerifyWebhookSignature verifies that the request came from Facebook
func (s *FacebookService) VerifyWebhookSignature(signature string, body []byte) bool {
	if signature == "" || s.appSecret == "" {
		log.Printf("⚠️ [FACEBOOK] Missing signature or app secret")
		return false
	}

	// Signature format: sha256=<hex>
	parts := strings.SplitN(signature, "=", 2)
	if len(parts) != 2 || parts[0] != "sha256" {
		log.Printf("⚠️ [FACEBOOK] Invalid signature format")
		return false
	}

	expectedSignature := parts[1]

	// Compute HMAC SHA256
	mac := hmac.New(sha256.New, []byte(s.appSecret))
	mac.Write(body)
	actualSignature := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expectedSignature), []byte(actualSignature))
}

// SendCommentReply sends a reply to a Facebook comment
func (s *FacebookService) SendCommentReply(ctx context.Context, pageAccessToken, commentID, message string) (*FacebookCommentReplyResponse, error) {
	log.Printf("🔵 [FACEBOOK] Sending reply to comment %s", commentID)

	url := fmt.Sprintf("%s/%s/comments", s.GraphAPIBaseURL(), commentID)

	payload := map[string]string{
		"message": message,
	}
	jsonPayload, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Reply failed: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var response FacebookCommentReplyResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Reply sent successfully, ID: %s", response.ID)
	return &response, nil
}

// SendMessengerMessage sends a message via Messenger
func (s *FacebookService) SendMessengerMessage(ctx context.Context, pageAccessToken, recipientID string, message *MessengerMessage) (*MessengerSendResponse, error) {
	log.Printf("🔵 [FACEBOOK] Sending Messenger message to %s", recipientID)

	url := fmt.Sprintf("%s/me/messages", s.GraphAPIBaseURL())

	payload := MessengerSendRequest{
		Recipient: MessengerRecipient{ID: recipientID},
		Message:   *message,
	}
	jsonPayload, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Message send failed: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var response MessengerSendResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Message sent successfully, ID: %s", response.MessageID)
	return &response, nil
}

// SendQuickReplies sends a message with quick reply buttons
func (s *FacebookService) SendQuickReplies(ctx context.Context, pageAccessToken, recipientID, text string, quickReplies []QuickReply) (*MessengerSendResponse, error) {
	message := &MessengerMessage{
		Text:         text,
		QuickReplies: quickReplies,
	}
	return s.SendMessengerMessage(ctx, pageAccessToken, recipientID, message)
}

// GetUserProfile fetches user profile from Facebook
func (s *FacebookService) GetUserProfile(ctx context.Context, pageAccessToken, userID string) (*FacebookUserProfile, error) {
	log.Printf("🔵 [FACEBOOK] Fetching user profile for %s", userID)

	url := fmt.Sprintf("%s/%s?fields=first_name,last_name,name,profile_pic,locale", s.GraphAPIBaseURL(), userID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("⚠️ [FACEBOOK] Failed to get user profile: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var profile FacebookUserProfile
	if err := json.Unmarshal(body, &profile); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Got user profile: %s", profile.Name)
	return &profile, nil
}

// GetPostDetails fetches post details including the product context
func (s *FacebookService) GetPostDetails(ctx context.Context, pageAccessToken, postID string) (*FacebookPostDetails, error) {
	log.Printf("🔵 [FACEBOOK] Fetching post details for %s", postID)

	url := fmt.Sprintf("%s/%s?fields=message,created_time,full_picture,attachments", s.GraphAPIBaseURL(), postID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var post FacebookPostDetails
	if err := json.Unmarshal(body, &post); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &post, nil
}

// ====== Request/Response Types ======

// FacebookCommentReplyResponse is the response from posting a comment reply
type FacebookCommentReplyResponse struct {
	ID string `json:"id"`
}

// MessengerSendRequest is the request body for sending a Messenger message
type MessengerSendRequest struct {
	Recipient MessengerRecipient `json:"recipient"`
	Message   MessengerMessage   `json:"message"`
}

// MessengerRecipient identifies the message recipient
type MessengerRecipient struct {
	ID string `json:"id"`
}

// MessengerMessage is the message content
type MessengerMessage struct {
	Text         string       `json:"text,omitempty"`
	Attachment   *Attachment  `json:"attachment,omitempty"`
	QuickReplies []QuickReply `json:"quick_replies,omitempty"`
}

// Attachment for rich messages (images, templates)
type Attachment struct {
	Type    string            `json:"type"` // "image", "template"
	Payload AttachmentPayload `json:"payload"`
}

// AttachmentPayload is the payload for attachments
type AttachmentPayload struct {
	URL          string    `json:"url,omitempty"`           // For images
	TemplateType string    `json:"template_type,omitempty"` // "generic", "button"
	Elements     []Element `json:"elements,omitempty"`      // For templates
	Buttons      []Button  `json:"buttons,omitempty"`       // For button template
}

// Element is an element in a template message
type Element struct {
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle,omitempty"`
	ImageURL      string   `json:"image_url,omitempty"`
	DefaultAction *Button  `json:"default_action,omitempty"`
	Buttons       []Button `json:"buttons,omitempty"`
}

// Button is a button in a template message
type Button struct {
	Type    string `json:"type"` // "web_url", "postback", "phone_number"
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`     // For web_url
	Payload string `json:"payload,omitempty"` // For postback
}

// QuickReply is a quick reply button
type QuickReply struct {
	ContentType string `json:"content_type"` // "text", "user_phone_number", "user_email"
	Title       string `json:"title,omitempty"`
	Payload     string `json:"payload,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
}

// MessengerSendResponse is the response from sending a message
type MessengerSendResponse struct {
	RecipientID string `json:"recipient_id"`
	MessageID   string `json:"message_id"`
}

// FacebookUserProfile is the user profile data
type FacebookUserProfile struct {
	ID         string `json:"id"`
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	Name       string `json:"name"`
	ProfilePic string `json:"profile_pic"`
	Locale     string `json:"locale"`
}

// FacebookPostDetails contains post information
type FacebookPostDetails struct {
	ID          string `json:"id"`
	Message     string `json:"message"`
	CreatedTime string `json:"created_time"`
	FullPicture string `json:"full_picture"`
}

// ====== Webhook Event Types ======

// FacebookWebhookEvent is the top-level webhook event from Facebook
type FacebookWebhookEvent struct {
	Object string                 `json:"object"` // "page"
	Entry  []FacebookWebhookEntry `json:"entry"`
}

// FacebookWebhookEntry is an entry in the webhook event
type FacebookWebhookEntry struct {
	ID        string                   `json:"id"`                  // Page ID
	Time      int64                    `json:"time"`                // Timestamp
	Messaging []FacebookMessagingEvent `json:"messaging,omitempty"` // Messenger events
	Changes   []FacebookChangeEvent    `json:"changes,omitempty"`   // Feed events (comments, etc.)
}

// FacebookMessagingEvent is a Messenger event
type FacebookMessagingEvent struct {
	Sender    FacebookSender    `json:"sender"`
	Recipient FacebookRecipient `json:"recipient"`
	Timestamp int64             `json:"timestamp"`
	Message   *FacebookMessage  `json:"message,omitempty"`
	Postback  *FacebookPostback `json:"postback,omitempty"`
	Referral  *FacebookReferral `json:"referral,omitempty"`
}

// FacebookSender is the sender of a message
type FacebookSender struct {
	ID string `json:"id"`
}

// FacebookRecipient is the recipient of a message
type FacebookRecipient struct {
	ID string `json:"id"`
}

// FacebookMessage is a message in a Messenger event
type FacebookMessage struct {
	MID         string                      `json:"mid"`
	Text        string                      `json:"text,omitempty"`
	Attachments []FacebookAttachment        `json:"attachments,omitempty"`
	QuickReply  *FacebookQuickReplyResponse `json:"quick_reply,omitempty"`
}

// FacebookAttachment is an attachment in a message
type FacebookAttachment struct {
	Type    string                    `json:"type"` // "image", "audio", "video", "file", "location"
	Payload FacebookAttachmentPayload `json:"payload"`
}

// FacebookAttachmentPayload is the payload of an attachment
type FacebookAttachmentPayload struct {
	URL         string               `json:"url,omitempty"`
	Coordinates *FacebookCoordinates `json:"coordinates,omitempty"`
}

// FacebookCoordinates for location attachments
type FacebookCoordinates struct {
	Lat  float64 `json:"lat"`
	Long float64 `json:"long"`
}

// FacebookQuickReplyResponse when user clicks a quick reply
type FacebookQuickReplyResponse struct {
	Payload string `json:"payload"`
}

// FacebookPostback when user clicks a postback button
type FacebookPostback struct {
	Title   string `json:"title"`
	Payload string `json:"payload"`
}

// FacebookReferral for referral tracking
type FacebookReferral struct {
	Ref    string `json:"ref"`
	Source string `json:"source"`
	Type   string `json:"type"`
}

// FacebookChangeEvent is a feed change event (comments, reactions, etc.)
type FacebookChangeEvent struct {
	Field string              `json:"field"` // "feed"
	Value FacebookChangeValue `json:"value"`
}

// FacebookChangeValue is the value of a change event
type FacebookChangeValue struct {
	From        FacebookFrom `json:"from"`
	Item        string       `json:"item"` // "comment", "reaction", "post"
	CommentID   string       `json:"comment_id"`
	PostID      string       `json:"post_id"`
	ParentID    string       `json:"parent_id"` // Parent comment ID if reply
	Message     string       `json:"message"`   // Comment text
	Verb        string       `json:"verb"`      // "add", "edited", "remove"
	CreatedTime int64        `json:"created_time"`
}

// FacebookFrom is the sender info in a change event
type FacebookFrom struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ====== OAuth Methods ======

// BuildOAuthURL builds the Facebook OAuth authorization URL
func (s *FacebookService) BuildOAuthURL(redirectURI, scopes, state string) string {
	return fmt.Sprintf(
		"https://www.facebook.com/%s/dialog/oauth?"+
			"client_id=%s&"+
			"redirect_uri=%s&"+
			"state=%s&"+
			"scope=%s&"+
			"response_type=code",
		s.graphAPIVersion,
		s.appID,
		redirectURI,
		state,
		scopes,
	)
}

// ExchangeCodeForToken exchanges an authorization code for an access token
func (s *FacebookService) ExchangeCodeForToken(ctx context.Context, code, redirectURI string) (*FacebookTokenResponse, error) {
	log.Printf("🔵 [FACEBOOK] Exchanging code for token")

	url := fmt.Sprintf(
		"%s/oauth/access_token?"+
			"client_id=%s&"+
			"client_secret=%s&"+
			"redirect_uri=%s&"+
			"code=%s",
		s.GraphAPIBaseURL(),
		s.appID,
		s.appSecret,
		redirectURI,
		code,
	)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Token exchange failed: %s", string(body))
		var errResp FacebookErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil {
			return nil, fmt.Errorf("facebook error: %s", errResp.Error.Message)
		}
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var tokenResp FacebookTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Token exchange successful, expires in: %d seconds", tokenResp.ExpiresIn)
	return &tokenResp, nil
}

// GetLongLivedToken exchanges a short-lived token for a long-lived token
func (s *FacebookService) GetLongLivedToken(ctx context.Context, shortLivedToken string) (*FacebookTokenResponse, error) {
	log.Printf("🔵 [FACEBOOK] Exchanging for long-lived token")

	url := fmt.Sprintf(
		"%s/oauth/access_token?"+
			"grant_type=fb_exchange_token&"+
			"client_id=%s&"+
			"client_secret=%s&"+
			"fb_exchange_token=%s",
		s.GraphAPIBaseURL(),
		s.appID,
		s.appSecret,
		shortLivedToken,
	)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Long-lived token exchange failed: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var tokenResp FacebookTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Long-lived token obtained, expires in: %d seconds", tokenResp.ExpiresIn)
	return &tokenResp, nil
}

// GetUserPages returns the list of Facebook Pages the user manages
func (s *FacebookService) GetUserPages(ctx context.Context, userAccessToken string) (*FacebookPagesResponse, error) {
	log.Printf("🔵 [FACEBOOK] Fetching user's pages")

	url := fmt.Sprintf("%s/me/accounts?fields=id,name,access_token,category,picture,fan_count", s.GraphAPIBaseURL())

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", userAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Failed to get pages: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var pagesResp FacebookPagesResponse
	if err := json.Unmarshal(body, &pagesResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Found %d pages", len(pagesResp.Data))
	return &pagesResp, nil
}

// GetPageInfo gets information about a specific page
func (s *FacebookService) GetPageInfo(ctx context.Context, pageAccessToken, pageID string) (*FacebookPageInfo, error) {
	log.Printf("🔵 [FACEBOOK] Fetching page info for %s", pageID)

	url := fmt.Sprintf("%s/%s?fields=id,name,category,picture,fan_count,link,about", s.GraphAPIBaseURL(), pageID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Failed to get page info: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var pageInfo FacebookPageInfo
	if err := json.Unmarshal(body, &pageInfo); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Got page info: %s", pageInfo.Name)
	return &pageInfo, nil
}

// DebugToken validates and gets info about an access token
func (s *FacebookService) DebugToken(ctx context.Context, token string) (*FacebookTokenDebugResponse, error) {
	log.Printf("🔵 [FACEBOOK] Debugging token")

	// We need an app access token to debug user tokens
	appToken := fmt.Sprintf("%s|%s", s.appID, s.appSecret)

	url := fmt.Sprintf("%s/debug_token?input_token=%s&access_token=%s",
		s.GraphAPIBaseURL(), token, appToken)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Token debug failed: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var debugResp FacebookTokenDebugResponse
	if err := json.Unmarshal(body, &debugResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Token debug: app_id=%s, is_valid=%v", debugResp.Data.AppID, debugResp.Data.IsValid)
	return &debugResp, nil
}

// IsConfigured returns true if Facebook OAuth is configured
func (s *FacebookService) IsConfigured() bool {
	return s.appID != "" && s.appSecret != ""
}

// GetPageInstagramAccount gets the Instagram Business Account linked to a Facebook Page
func (s *FacebookService) GetPageInstagramAccount(ctx context.Context, pageAccessToken, pageID string) (*InstagramBusinessAccount, error) {
	log.Printf("🔵 [FACEBOOK] Fetching Instagram account for page %s", pageID)

	url := fmt.Sprintf("%s/%s?fields=instagram_business_account{id,username,profile_picture_url,followers_count,name}", s.GraphAPIBaseURL(), pageID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		// It's OK if there's no Instagram account linked
		log.Printf("⚠️ [FACEBOOK] No Instagram account linked to page %s", pageID)
		return nil, nil
	}

	var pageResp struct {
		InstagramBusinessAccount *InstagramBusinessAccount `json:"instagram_business_account"`
	}
	if err := json.Unmarshal(body, &pageResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if pageResp.InstagramBusinessAccount != nil {
		log.Printf("✅ [FACEBOOK] Found Instagram account: @%s", pageResp.InstagramBusinessAccount.Username)
	}

	return pageResp.InstagramBusinessAccount, nil
}

// GetPagesWithInstagram gets all pages with their linked Instagram accounts
func (s *FacebookService) GetPagesWithInstagram(ctx context.Context, userAccessToken string) ([]FacebookPageWithInstagram, error) {
	log.Printf("🔵 [FACEBOOK] Fetching pages with Instagram accounts")

	// First, get all pages
	pagesResp, err := s.GetUserPages(ctx, userAccessToken)
	if err != nil {
		return nil, err
	}

	result := make([]FacebookPageWithInstagram, 0, len(pagesResp.Data))

	for _, page := range pagesResp.Data {
		pageWithIG := FacebookPageWithInstagram{
			FacebookPageInfo: page,
		}

		// Try to get linked Instagram account
		igAccount, err := s.GetPageInstagramAccount(ctx, page.AccessToken, page.ID)
		if err == nil && igAccount != nil {
			pageWithIG.InstagramAccount = igAccount
		}

		result = append(result, pageWithIG)
	}

	log.Printf("✅ [FACEBOOK] Found %d pages with Instagram info", len(result))
	return result, nil
}

// GetUserInfo gets the current user's info
func (s *FacebookService) GetUserInfo(ctx context.Context, userAccessToken string) (*FacebookUserInfo, error) {
	log.Printf("🔵 [FACEBOOK] Fetching user info")

	url := fmt.Sprintf("%s/me?fields=id,name,email", s.GraphAPIBaseURL())

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", userAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Failed to get user info: %s", string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var userInfo FacebookUserInfo
	if err := json.Unmarshal(body, &userInfo); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Got user info: %s", userInfo.Name)
	return &userInfo, nil
}

// ====== OAuth Response Types ======

// FacebookTokenResponse is the response from token exchange
type FacebookTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"` // Seconds until expiry
}

// FacebookPagesResponse is the response from /me/accounts
type FacebookPagesResponse struct {
	Data   []FacebookPageInfo `json:"data"`
	Paging *FacebookPaging    `json:"paging,omitempty"`
}

// FacebookPageInfo contains information about a Facebook Page
type FacebookPageInfo struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	AccessToken string           `json:"access_token,omitempty"` // Page access token (only in /me/accounts)
	Category    string           `json:"category"`
	Picture     *FacebookPicture `json:"picture,omitempty"`
	FanCount    int              `json:"fan_count,omitempty"`
	Link        string           `json:"link,omitempty"`
	About       string           `json:"about,omitempty"`
}

// FacebookPicture is a profile picture
type FacebookPicture struct {
	Data struct {
		URL string `json:"url"`
	} `json:"data"`
}

// FacebookPaging for paginated responses
type FacebookPaging struct {
	Cursors struct {
		Before string `json:"before"`
		After  string `json:"after"`
	} `json:"cursors"`
	Next string `json:"next,omitempty"`
}

// FacebookErrorResponse is an error response from Facebook
type FacebookErrorResponse struct {
	Error struct {
		Message   string `json:"message"`
		Type      string `json:"type"`
		Code      int    `json:"code"`
		FBTraceID string `json:"fbtrace_id"`
	} `json:"error"`
}

// FacebookTokenDebugResponse is the response from debug_token
type FacebookTokenDebugResponse struct {
	Data struct {
		AppID       string   `json:"app_id"`
		Type        string   `json:"type"`
		Application string   `json:"application"`
		ExpiresAt   int64    `json:"expires_at"`
		IsValid     bool     `json:"is_valid"`
		Scopes      []string `json:"scopes"`
		UserID      string   `json:"user_id"`
	} `json:"data"`
}

// InstagramBusinessAccount represents an Instagram Business Account linked to a Facebook Page
type InstagramBusinessAccount struct {
	ID                string `json:"id"`
	Username          string `json:"username"`
	Name              string `json:"name,omitempty"`
	ProfilePictureURL string `json:"profile_picture_url,omitempty"`
	FollowersCount    int    `json:"followers_count,omitempty"`
}

// FacebookPageWithInstagram is a Facebook Page with its linked Instagram account
type FacebookPageWithInstagram struct {
	FacebookPageInfo
	InstagramAccount *InstagramBusinessAccount `json:"instagram_account,omitempty"`
}

// FacebookUserInfo is the current user's info
type FacebookUserInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// ====== Real-time Communication Methods ======

// SenderActionType represents Facebook Messenger sender actions
type SenderActionType string

const (
	SenderActionTypingOn  SenderActionType = "typing_on"
	SenderActionTypingOff SenderActionType = "typing_off"
	SenderActionMarkSeen  SenderActionType = "mark_seen"
)

// SendTypingIndicator sends typing indicator to a user on Messenger
func (s *FacebookService) SendTypingIndicator(ctx context.Context, pageAccessToken, recipientID string, isTyping bool) error {
	log.Printf("🔵 [FACEBOOK] Sending typing indicator to %s (typing: %v)", recipientID, isTyping)

	url := fmt.Sprintf("%s/me/messages", s.GraphAPIBaseURL())

	action := SenderActionTypingOn
	if !isTyping {
		action = SenderActionTypingOff
	}

	payload := map[string]interface{}{
		"recipient":     map[string]string{"id": recipientID},
		"sender_action": string(action),
	}
	jsonPayload, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("🔴 [FACEBOOK] Typing indicator failed: %s", string(body))
		return fmt.Errorf("facebook API error: %s", string(body))
	}

	log.Printf("✅ [FACEBOOK] Typing indicator sent to %s", recipientID)
	return nil
}

// SendReadReceipt sends read receipt (mark_seen) to a user on Messenger
func (s *FacebookService) SendReadReceipt(ctx context.Context, pageAccessToken, recipientID string) error {
	log.Printf("🔵 [FACEBOOK] Sending read receipt to %s", recipientID)

	url := fmt.Sprintf("%s/me/messages", s.GraphAPIBaseURL())

	payload := map[string]interface{}{
		"recipient":     map[string]string{"id": recipientID},
		"sender_action": string(SenderActionMarkSeen),
	}
	jsonPayload, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("🔴 [FACEBOOK] Read receipt failed: %s", string(body))
		return fmt.Errorf("facebook API error: %s", string(body))
	}

	log.Printf("✅ [FACEBOOK] Read receipt sent to %s", recipientID)
	return nil
}

// ====== Page Webhook Subscription Methods ======

// WebhookSubscriptionResponse is the response from subscribing a page to webhooks
type WebhookSubscriptionResponse struct {
	Success bool `json:"success"`
}

// SubscribePageToWebhooks subscribes a Facebook Page to receive webhook events
// This MUST be called after connecting a page to receive messages and feed events
// POST /{page-id}/subscribed_apps?subscribed_fields=messages,feed&access_token={page-token}
func (s *FacebookService) SubscribePageToWebhooks(ctx context.Context, pageAccessToken, pageID string, fields []string) (*WebhookSubscriptionResponse, error) {
	log.Printf("🔵 [FACEBOOK] Subscribing page %s to webhooks (fields: %v)", pageID, fields)

	// Default fields if none specified
	if len(fields) == 0 {
		fields = []string{"messages", "feed"}
	}

	url := fmt.Sprintf("%s/%s/subscribed_apps", s.GraphAPIBaseURL(), pageID)

	payload := map[string]interface{}{
		"subscribed_fields": fields,
	}
	jsonPayload, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Webhook subscription failed for page %s: %s", pageID, string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var response WebhookSubscriptionResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if response.Success {
		log.Printf("✅ [FACEBOOK] Page %s subscribed to webhooks successfully (fields: %v)", pageID, fields)
	} else {
		log.Printf("⚠️ [FACEBOOK] Page %s webhook subscription returned success=false", pageID)
	}

	return &response, nil
}

// UnsubscribePageFromWebhooks removes a page's webhook subscription
// DELETE /{page-id}/subscribed_apps?access_token={page-token}
func (s *FacebookService) UnsubscribePageFromWebhooks(ctx context.Context, pageAccessToken, pageID string) error {
	log.Printf("🔵 [FACEBOOK] Unsubscribing page %s from webhooks", pageID)

	url := fmt.Sprintf("%s/%s/subscribed_apps", s.GraphAPIBaseURL(), pageID)

	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Webhook unsubscription failed for page %s: %s", pageID, string(body))
		return fmt.Errorf("facebook API error: %s", string(body))
	}

	log.Printf("✅ [FACEBOOK] Page %s unsubscribed from webhooks", pageID)
	return nil
}

// GetPageWebhookSubscription gets the current webhook subscription for a page
// GET /{page-id}/subscribed_apps?access_token={page-token}
func (s *FacebookService) GetPageWebhookSubscription(ctx context.Context, pageAccessToken, pageID string) (*PageWebhookSubscriptionInfo, error) {
	log.Printf("🔵 [FACEBOOK] Getting webhook subscription for page %s", pageID)

	url := fmt.Sprintf("%s/%s/subscribed_apps", s.GraphAPIBaseURL(), pageID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", pageAccessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("🔴 [FACEBOOK] Failed to get webhook subscription for page %s: %s", pageID, string(body))
		return nil, fmt.Errorf("facebook API error: %s", string(body))
	}

	var response PageWebhookSubscriptionInfo
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	log.Printf("✅ [FACEBOOK] Got webhook subscription for page %s: %d apps", pageID, len(response.Data))
	return &response, nil
}

// PageWebhookSubscriptionInfo contains info about a page's webhook subscriptions
type PageWebhookSubscriptionInfo struct {
	Data []PageSubscribedApp `json:"data"`
}

// PageSubscribedApp represents an app subscribed to a page's webhooks
type PageSubscribedApp struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Link             string   `json:"link,omitempty"`
	SubscribedFields []string `json:"subscribed_fields,omitempty"`
}
