package services

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/config"
)

// PhapayService handles all Phapay payment gateway interactions
type PhapayService struct {
	baseURL       string
	merchantID    string
	apiKey        string
	apiSecret     string
	webhookSecret string
	callbackURL   string
	successURL    string
	cancelURL     string
	httpClient    *http.Client
}

// NewPhapayService creates a new PhapayService instance
func NewPhapayService(cfg config.PhapayConfig) *PhapayService {
	return &PhapayService{
		baseURL:       cfg.BaseURL,
		merchantID:    cfg.MerchantID,
		apiKey:        cfg.APIKey,
		apiSecret:     cfg.APISecret,
		webhookSecret: cfg.WebhookSecret,
		callbackURL:   cfg.CallbackURL,
		successURL:    cfg.SuccessURL,
		cancelURL:     cfg.CancelURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// IsConfigured checks if Phapay is properly configured
func (s *PhapayService) IsConfigured() bool {
	return s.apiKey != "" && s.apiSecret != "" && s.merchantID != ""
}

// ========================================
// Request/Response Types
// ========================================

// CreatePaymentRequest represents a request to create a new payment
type CreatePaymentRequest struct {
	MerchantID    string                 `json:"merchant_id"`
	OrderID       string                 `json:"order_id"` // Your internal order ID
	Amount        float64                `json:"amount"`
	Currency      string                 `json:"currency"` // LAK, THB, USD
	Description   string                 `json:"description"`
	CustomerName  string                 `json:"customer_name,omitempty"`
	CustomerPhone string                 `json:"customer_phone,omitempty"`
	CustomerEmail string                 `json:"customer_email,omitempty"`
	CallbackURL   string                 `json:"callback_url"`         // Webhook URL for payment status updates
	SuccessURL    string                 `json:"success_url"`          // Redirect URL after successful payment
	CancelURL     string                 `json:"cancel_url"`           // Redirect URL after cancelled payment
	ExpiresIn     int                    `json:"expires_in,omitempty"` // Payment link expiry in minutes (default: 30)
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// CreatePaymentResponse represents the response from creating a payment
type CreatePaymentResponse struct {
	Success   bool         `json:"success"`
	Message   string       `json:"message,omitempty"`
	Error     string       `json:"error,omitempty"`
	ErrorCode string       `json:"error_code,omitempty"`
	Data      *PaymentData `json:"data,omitempty"`
}

// PaymentData contains the payment details from Phapay
type PaymentData struct {
	InvoiceID     string     `json:"invoice_id"`
	TransactionID string     `json:"transaction_id"`
	PaymentURL    string     `json:"payment_url"`
	QRCodeURL     string     `json:"qr_code_url,omitempty"`
	QRCodeData    string     `json:"qr_code_data,omitempty"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// CheckPaymentRequest represents a request to check payment status
type CheckPaymentRequest struct {
	InvoiceID     string `json:"invoice_id,omitempty"`
	TransactionID string `json:"transaction_id,omitempty"`
	OrderID       string `json:"order_id,omitempty"`
}

// CheckPaymentResponse represents the response from checking payment status
type CheckPaymentResponse struct {
	Success   bool               `json:"success"`
	Message   string             `json:"message,omitempty"`
	Error     string             `json:"error,omitempty"`
	ErrorCode string             `json:"error_code,omitempty"`
	Data      *PaymentStatusData `json:"data,omitempty"`
}

// PaymentStatusData contains the payment status details
type PaymentStatusData struct {
	InvoiceID     string     `json:"invoice_id"`
	TransactionID string     `json:"transaction_id"`
	OrderID       string     `json:"order_id"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"` // pending, processing, paid, failed, expired, cancelled
	PaidAmount    float64    `json:"paid_amount,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	PaymentMethod string     `json:"payment_method,omitempty"` // bcel_onepay, ldb, jdb, etc.
	Fee           float64    `json:"fee,omitempty"`
	SettledAmount float64    `json:"settled_amount,omitempty"`
	SettledAt     *time.Time `json:"settled_at,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	FailReason    string     `json:"fail_reason,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// RefundRequest represents a request to refund a payment
type RefundRequest struct {
	InvoiceID string  `json:"invoice_id"`
	Amount    float64 `json:"amount,omitempty"` // Optional: for partial refund, if omitted full refund
	Reason    string  `json:"reason"`
}

// RefundResponse represents the response from a refund request
type RefundResponse struct {
	Success   bool        `json:"success"`
	Message   string      `json:"message,omitempty"`
	Error     string      `json:"error,omitempty"`
	ErrorCode string      `json:"error_code,omitempty"`
	Data      *RefundData `json:"data,omitempty"`
}

// RefundData contains the refund details
type RefundData struct {
	RefundID   string     `json:"refund_id"`
	InvoiceID  string     `json:"invoice_id"`
	Amount     float64    `json:"amount"`
	Status     string     `json:"status"` // pending, completed, failed
	RefundedAt *time.Time `json:"refunded_at,omitempty"`
	FailReason string     `json:"fail_reason,omitempty"`
}

// WebhookPayload represents the webhook payload from Phapay
type WebhookPayload struct {
	Event         string     `json:"event"` // payment.success, payment.failed, payment.expired, refund.completed
	InvoiceID     string     `json:"invoice_id"`
	TransactionID string     `json:"transaction_id"`
	OrderID       string     `json:"order_id"`
	MerchantID    string     `json:"merchant_id"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	PaidAmount    float64    `json:"paid_amount,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	PaymentMethod string     `json:"payment_method,omitempty"`
	Fee           float64    `json:"fee,omitempty"`
	RefundAmount  float64    `json:"refund_amount,omitempty"`
	RefundedAt    *time.Time `json:"refunded_at,omitempty"`
	FailReason    string     `json:"fail_reason,omitempty"`
	Timestamp     time.Time  `json:"timestamp"`
	Signature     string     `json:"signature"` // HMAC signature for verification
}

// ========================================
// API Methods
// ========================================

// CreatePayment creates a new payment request with Phapay
func (s *PhapayService) CreatePayment(orderID string, amount float64, currency string, description string, customerName, customerPhone, customerEmail string, metadata map[string]interface{}) (*CreatePaymentResponse, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("phapay service is not configured")
	}

	req := CreatePaymentRequest{
		MerchantID:    s.merchantID,
		OrderID:       orderID,
		Amount:        amount,
		Currency:      currency,
		Description:   description,
		CustomerName:  customerName,
		CustomerPhone: customerPhone,
		CustomerEmail: customerEmail,
		CallbackURL:   s.callbackURL,
		SuccessURL:    s.successURL,
		CancelURL:     s.cancelURL,
		ExpiresIn:     30, // 30 minutes expiry
		Metadata:      metadata,
	}

	endpoint := fmt.Sprintf("%s/payments", s.baseURL)

	log.Printf("🔵 [PHAPAY] Creating payment for order %s, amount: %.2f %s", orderID, amount, currency)

	resp, err := s.doRequest("POST", endpoint, req)
	if err != nil {
		log.Printf("🔴 [PHAPAY] Failed to create payment: %v", err)
		return nil, fmt.Errorf("failed to create payment: %w", err)
	}

	var result CreatePaymentResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		log.Printf("🔴 [PHAPAY] Failed to parse create payment response: %v", err)
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if !result.Success {
		log.Printf("🔴 [PHAPAY] Payment creation failed: %s (%s)", result.Error, result.ErrorCode)
		return &result, fmt.Errorf("payment creation failed: %s", result.Error)
	}

	log.Printf("✅ [PHAPAY] Payment created successfully. Invoice: %s, URL: %s",
		result.Data.InvoiceID, result.Data.PaymentURL)

	return &result, nil
}

// CheckPaymentStatus checks the status of a payment
func (s *PhapayService) CheckPaymentStatus(invoiceID string) (*CheckPaymentResponse, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("phapay service is not configured")
	}

	endpoint := fmt.Sprintf("%s/payments/%s", s.baseURL, invoiceID)

	log.Printf("🔵 [PHAPAY] Checking payment status for invoice: %s", invoiceID)

	resp, err := s.doRequest("GET", endpoint, nil)
	if err != nil {
		log.Printf("🔴 [PHAPAY] Failed to check payment status: %v", err)
		return nil, fmt.Errorf("failed to check payment status: %w", err)
	}

	var result CheckPaymentResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		log.Printf("🔴 [PHAPAY] Failed to parse payment status response: %v", err)
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Data != nil {
		log.Printf("✅ [PHAPAY] Payment status: %s for invoice: %s", result.Data.Status, invoiceID)
	}

	return &result, nil
}

// RefundPayment initiates a refund for a payment
func (s *PhapayService) RefundPayment(invoiceID string, amount float64, reason string) (*RefundResponse, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("phapay service is not configured")
	}

	req := RefundRequest{
		InvoiceID: invoiceID,
		Amount:    amount, // 0 or nil for full refund
		Reason:    reason,
	}

	endpoint := fmt.Sprintf("%s/refunds", s.baseURL)

	log.Printf("🔵 [PHAPAY] Initiating refund for invoice %s, amount: %.2f", invoiceID, amount)

	resp, err := s.doRequest("POST", endpoint, req)
	if err != nil {
		log.Printf("🔴 [PHAPAY] Failed to create refund: %v", err)
		return nil, fmt.Errorf("failed to create refund: %w", err)
	}

	var result RefundResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		log.Printf("🔴 [PHAPAY] Failed to parse refund response: %v", err)
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if !result.Success {
		log.Printf("🔴 [PHAPAY] Refund creation failed: %s (%s)", result.Error, result.ErrorCode)
		return &result, fmt.Errorf("refund creation failed: %s", result.Error)
	}

	log.Printf("✅ [PHAPAY] Refund initiated successfully. Refund ID: %s", result.Data.RefundID)

	return &result, nil
}

// CancelPayment cancels a pending payment
func (s *PhapayService) CancelPayment(invoiceID string) error {
	if !s.IsConfigured() {
		return fmt.Errorf("phapay service is not configured")
	}

	endpoint := fmt.Sprintf("%s/payments/%s/cancel", s.baseURL, invoiceID)

	log.Printf("🔵 [PHAPAY] Cancelling payment for invoice: %s", invoiceID)

	resp, err := s.doRequest("POST", endpoint, nil)
	if err != nil {
		log.Printf("🔴 [PHAPAY] Failed to cancel payment: %v", err)
		return fmt.Errorf("failed to cancel payment: %w", err)
	}

	var result struct {
		Success bool   `json:"success"`
		Message string `json:"message,omitempty"`
		Error   string `json:"error,omitempty"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	if !result.Success {
		return fmt.Errorf("failed to cancel payment: %s", result.Error)
	}

	log.Printf("✅ [PHAPAY] Payment cancelled successfully for invoice: %s", invoiceID)
	return nil
}

// ========================================
// Webhook Verification
// ========================================

// VerifyWebhookSignature verifies the webhook signature from Phapay
func (s *PhapayService) VerifyWebhookSignature(signature string, payload []byte) bool {
	if s.webhookSecret == "" {
		log.Println("⚠️ [PHAPAY] Webhook secret not configured, skipping signature verification")
		return true // Allow if not configured (for development)
	}

	expectedSignature := s.generateSignature(payload)

	if !hmac.Equal([]byte(signature), []byte(expectedSignature)) {
		log.Printf("🔴 [PHAPAY] Webhook signature mismatch. Expected: %s, Got: %s", expectedSignature, signature)
		return false
	}

	log.Println("✅ [PHAPAY] Webhook signature verified successfully")
	return true
}

// ParseWebhookPayload parses the webhook payload from Phapay
func (s *PhapayService) ParseWebhookPayload(body []byte) (*WebhookPayload, error) {
	var payload WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse webhook payload: %w", err)
	}
	return &payload, nil
}

// ========================================
// Helper Methods
// ========================================

// doRequest performs an HTTP request to the Phapay API
func (s *PhapayService) doRequest(method, url string, body interface{}) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewBuffer(jsonBody)
	}

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-API-Key", s.apiKey)

	// Generate request signature
	timestamp := time.Now().Unix()
	signaturePayload := fmt.Sprintf("%s%d%s", s.apiKey, timestamp, s.apiSecret)
	signature := s.generateHMAC([]byte(signaturePayload))
	req.Header.Set("X-Timestamp", fmt.Sprintf("%d", timestamp))
	req.Header.Set("X-Signature", signature)

	// Perform request
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Log response for debugging
	log.Printf("🔵 [PHAPAY] Response [%d]: %s", resp.StatusCode, string(respBody))

	// Check for HTTP errors
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return respBody, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// generateSignature generates HMAC-SHA256 signature for a payload
func (s *PhapayService) generateSignature(payload []byte) string {
	return s.generateHMAC(payload)
}

// generateHMAC generates HMAC-SHA256 hash
func (s *PhapayService) generateHMAC(data []byte) string {
	h := hmac.New(sha256.New, []byte(s.webhookSecret))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// GetPaymentMethods returns available payment methods
func (s *PhapayService) GetPaymentMethods() []string {
	return []string{
		"bcel_onepay",   // BCEL One Pay
		"ldb",           // Lao Development Bank
		"jdb",           // Joint Development Bank
		"apb",           // Agricultural Promotion Bank
		"lvb",           // Lao-Viet Bank
		"banque_franco", // Banque Franco Lao
		"phongsavanh",   // Phongsavanh Bank
		"bic_lao",       // BIC Lao
	}
}

// MapPhapayStatusToInternal maps Phapay status to internal PaymentStatus
func MapPhapayStatusToInternal(phapayStatus string) string {
	switch phapayStatus {
	case "pending":
		return "pending"
	case "processing":
		return "processing"
	case "paid", "success", "completed":
		return "paid"
	case "failed":
		return "failed"
	case "expired":
		return "expired"
	case "cancelled", "canceled":
		return "cancelled"
	case "refunded":
		return "refunded"
	case "partial_refund":
		return "partial"
	default:
		return "pending"
	}
}

// MapInternalStatusToOrderPayment maps internal payment status to order payment status
func MapInternalStatusToOrderPayment(paymentStatus string) string {
	switch paymentStatus {
	case "paid":
		return "paid"
	case "pending", "processing":
		return "payment_pending"
	case "failed", "expired", "cancelled":
		return "pending" // Back to pending if payment failed
	case "refunded", "partial":
		return "refunded"
	default:
		return "pending"
	}
}
