package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// PaymentHandler handles payment-related operations
type PaymentHandler struct {
	phajayAPIKey    string
	phajayAPISecret string
	webhookSecret   string
}

// NewPaymentHandler creates a new payment handler
func NewPaymentHandler(apiKey, apiSecret, webhookSecret string) *PaymentHandler {
	return &PaymentHandler{
		phajayAPIKey:    apiKey,
		phajayAPISecret: apiSecret,
		webhookSecret:   webhookSecret,
	}
}

// CreateCheckout creates a Phajay payment checkout session
func (h *PaymentHandler) CreateCheckout(c *fiber.Ctx) error {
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

	// Define subscription amount
	amount := 29.00 // $29/month

	// TODO: Implement actual Phajay API call
	// Example:
	// client := phajay.NewClient(h.phajayAPIKey, h.phajayAPISecret)
	// invoice, err := client.CreateInvoice(&phajay.InvoiceRequest{
	//     Amount:      amount,
	//     Currency:    "USD",
	//     Description: fmt.Sprintf("Digital Artisan Subscription - %s", brand.Name),
	//     CallbackURL: "https://yourdomain.com/api/v1/webhooks/phajay",
	// })

	// For now, create a mock invoice
	invoiceID := fmt.Sprintf("INV_%s", uuid.New().String())
	paymentURL := fmt.Sprintf("https://checkout.phajay.com/invoice/%s", invoiceID)

	// Create payment transaction record
	tx := models.PaymentTx{
		BrandID:         brandUUID,
		PhajayInvoiceID: invoiceID,
		Amount:          amount,
		Status:          "pending",
	}

	db := database.GetDB()
	if err := db.Create(&tx).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create payment transaction",
		})
	}

	return c.JSON(fiber.Map{
		"payment_url": paymentURL,
		"invoice_id":  invoiceID,
		"amount":      amount,
		"currency":    "USD",
		"message":     "Complete payment in the browser",
	})
}

// PhajayWebhook handles payment webhook from Phajay
func (h *PaymentHandler) PhajayWebhook(c *fiber.Ctx) error {
	// Verify webhook signature
	signature := c.Get("X-Phajay-Signature")
	if signature == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Missing signature",
		})
	}

	body := c.Body()
	if !h.verifyWebhookSignature(body, signature) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid signature",
		})
	}

	// Parse webhook payload
	type WebhookPayload struct {
		InvoiceID string  `json:"invoice_id"`
		Status    string  `json:"status"` // paid, failed, refunded
		Amount    float64 `json:"amount"`
		PaidAt    string  `json:"paid_at"`
	}

	var payload WebhookPayload
	if err := c.BodyParser(&payload); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid payload",
		})
	}

	// Find payment transaction
	db := database.GetDB()
	var tx models.PaymentTx

	if err := db.Where("phajay_invoice_id = ?", payload.InvoiceID).First(&tx).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Transaction not found",
		})
	}

	// Update transaction status
	tx.Status = payload.Status
	if err := db.Save(&tx).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update transaction",
		})
	}

	// If payment successful, update brand subscription
	if payload.Status == "paid" {
		var brand models.BrandProfile
		if err := db.First(&brand, tx.BrandID).Error; err == nil {
			brand.SubscriptionStatus = "active"
			expiryDate := time.Now().AddDate(0, 1, 0) // 1 month from now
			brand.SubscriptionExpiry = &expiryDate
			db.Save(&brand)
		}
	}

	return c.JSON(fiber.Map{
		"message": "Webhook processed successfully",
	})
}

// GetSubscriptionStatus returns the subscription status for a brand
func (h *PaymentHandler) GetSubscriptionStatus(c *fiber.Ctx) error {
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

	brand, err := ValidateBrandOwnership(brandUUID, userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get payment history
	db := database.GetDB()
	var payments []models.PaymentTx
	db.Where("brand_id = ?", brandID).Order("created_at DESC").Limit(10).Find(&payments)

	return c.JSON(fiber.Map{
		"subscription_status": brand.SubscriptionStatus,
		"subscription_expiry": brand.SubscriptionExpiry,
		"payments":            payments,
	})
}

// verifyWebhookSignature verifies the Phajay webhook signature
func (h *PaymentHandler) verifyWebhookSignature(payload []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(h.webhookSecret))
	mac.Write(payload)
	expectedMAC := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signature), []byte(expectedMAC))
}
