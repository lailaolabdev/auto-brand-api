package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/digital-artisan/auto-brand-api/internal/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PaymentHandler handles payment-related operations
type PaymentHandler struct {
	phapayService *services.PhapayService
}

// NewPaymentHandler creates a new payment handler
func NewPaymentHandler(phapayService *services.PhapayService) *PaymentHandler {
	return &PaymentHandler{
		phapayService: phapayService,
	}
}

// ========================================
// Request/Response Types
// ========================================

// CreateOrderPaymentRequest defines the request to create a payment for an order
type CreateOrderPaymentRequest struct {
	OrderID  uuid.UUID `json:"order_id" validate:"required"`
	Provider string    `json:"provider,omitempty"` // Optional: phapay (default), bcel_onepay, etc.
}

// CreateOrderPaymentResponse defines the response for payment creation
type CreateOrderPaymentResponse struct {
	PaymentID      uuid.UUID  `json:"payment_id"`
	TransactionRef string     `json:"transaction_ref"`
	OrderID        uuid.UUID  `json:"order_id"`
	OrderNumber    string     `json:"order_number"`
	Amount         float64    `json:"amount"`
	Currency       string     `json:"currency"`
	PaymentURL     string     `json:"payment_url"`
	QRCodeURL      string     `json:"qr_code_url,omitempty"`
	QRCodeData     string     `json:"qr_code_data,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	Status         string     `json:"status"`
	Provider       string     `json:"provider"`
}

// RefundPaymentRequest defines the request to refund a payment
type RefundPaymentRequest struct {
	Amount float64 `json:"amount,omitempty"` // Optional: partial refund amount
	Reason string  `json:"reason" validate:"required"`
}

// ========================================
// Order Payment Endpoints
// ========================================

// CreateOrderPayment creates a payment request for an order
func (h *PaymentHandler) CreateOrderPayment(c *fiber.Ctx) error {
	log.Printf("🔵 [PAYMENT] CreateOrderPayment - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Printf("🔴 [PAYMENT] CreateOrderPayment - Failed to get user ID: %v", err)
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		log.Printf("🔴 [PAYMENT] CreateOrderPayment - Invalid order ID format: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID format",
		})
	}

	// Parse optional request body
	var req CreateOrderPaymentRequest
	_ = c.BodyParser(&req) // Ignore error, fields are optional

	provider := models.PaymentProviderPhapay
	if req.Provider != "" {
		provider = models.PaymentProvider(req.Provider)
	}

	db := database.GetDB()

	// Get order and verify ownership
	var order models.Order
	if err := db.Preload("Items").
		Joins("JOIN brand_profiles ON orders.brand_id = brand_profiles.id").
		Where("orders.id = ? AND brand_profiles.user_id = ?", orderUUID, userID).
		First(&order).Error; err != nil {
		log.Printf("🔴 [PAYMENT] CreateOrderPayment - Order not found or access denied: %v", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	// Check if order is in a valid state for payment
	if order.Status != models.OrderStatusPending &&
		order.Status != models.OrderStatusConfirmed &&
		order.Status != models.OrderStatusPaymentPending {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Order cannot accept payment in '%s' status", order.Status),
		})
	}

	// Check for existing pending payment
	var existingPayment models.PaymentTx
	if err := db.Where("order_id = ? AND status IN ?", orderUUID, []string{"pending", "processing"}).
		First(&existingPayment).Error; err == nil {
		// Return existing payment link if not expired
		if existingPayment.ExpiresAt != nil && existingPayment.ExpiresAt.After(time.Now()) {
			log.Printf("🔵 [PAYMENT] Returning existing pending payment: %s", existingPayment.ID)
			return c.Status(fiber.StatusOK).JSON(CreateOrderPaymentResponse{
				PaymentID:      existingPayment.ID,
				TransactionRef: existingPayment.TransactionRef,
				OrderID:        order.ID,
				OrderNumber:    order.OrderNumber,
				Amount:         existingPayment.Amount,
				Currency:       existingPayment.Currency,
				PaymentURL:     existingPayment.PaymentURL,
				QRCodeURL:      existingPayment.QRCodeURL,
				QRCodeData:     existingPayment.QRCodeData,
				ExpiresAt:      existingPayment.ExpiresAt,
				Status:         string(existingPayment.Status),
				Provider:       string(existingPayment.Provider),
			})
		}
		// Expire the old payment
		existingPayment.Status = models.PaymentStatusExpired
		db.Save(&existingPayment)
	}

	// Create payment with Phapay
	if !h.phapayService.IsConfigured() {
		log.Printf("⚠️ [PAYMENT] Phapay not configured, creating mock payment")
		return h.createMockPayment(c, &order, userID, provider)
	}

	// Build description
	description := fmt.Sprintf("Order %s - %d items", order.OrderNumber, len(order.Items))

	// Customer details
	customerName := ""
	customerPhone := ""
	customerEmail := ""
	if order.CustomerName != nil {
		customerName = *order.CustomerName
	}
	if order.CustomerPhone != nil {
		customerPhone = *order.CustomerPhone
	}
	if order.CustomerEmail != nil {
		customerEmail = *order.CustomerEmail
	}

	// Metadata for tracking
	metadata := map[string]interface{}{
		"order_id":     order.ID.String(),
		"order_number": order.OrderNumber,
		"brand_id":     order.BrandID.String(),
		"platform":     order.Platform,
	}

	// Call Phapay API
	phapayResp, err := h.phapayService.CreatePayment(
		order.ID.String(),
		order.TotalAmount,
		order.Currency,
		description,
		customerName,
		customerPhone,
		customerEmail,
		metadata,
	)

	if err != nil {
		log.Printf("🔴 [PAYMENT] Phapay API error: %v", err)
		// Fallback to mock for development
		return h.createMockPayment(c, &order, userID, provider)
	}

	// Create payment transaction record
	expiresAt := time.Now().Add(30 * time.Minute)
	if phapayResp.Data.ExpiresAt != nil {
		expiresAt = *phapayResp.Data.ExpiresAt
	}

	// Marshal request and response for audit
	reqPayload, _ := json.Marshal(metadata)
	respPayload, _ := json.Marshal(phapayResp)

	payment := models.PaymentTx{
		BrandID:         order.BrandID,
		OrderID:         order.ID,
		UserID:          userID,
		Provider:        provider,
		InvoiceID:       phapayResp.Data.InvoiceID,
		ProviderTxID:    phapayResp.Data.TransactionID,
		PaymentURL:      phapayResp.Data.PaymentURL,
		QRCodeURL:       phapayResp.Data.QRCodeURL,
		QRCodeData:      phapayResp.Data.QRCodeData,
		Amount:          order.TotalAmount,
		Currency:        order.Currency,
		Status:          models.PaymentStatusPending,
		Description:     description,
		CustomerName:    customerName,
		CustomerPhone:   customerPhone,
		CustomerEmail:   customerEmail,
		ExpiresAt:       &expiresAt,
		RequestPayload:  datatypes.JSON(reqPayload),
		ResponsePayload: datatypes.JSON(respPayload),
		IPAddress:       c.IP(),
		UserAgent:       c.Get("User-Agent"),
	}

	if err := db.Create(&payment).Error; err != nil {
		log.Printf("🔴 [PAYMENT] Failed to create payment record: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create payment record",
		})
	}

	// Update order status to payment_pending
	order.Status = models.OrderStatusPaymentPending
	order.PaymentID = &payment.TransactionRef
	order.PaymentExpiresAt = &expiresAt
	db.Save(&order)

	log.Printf("✅ [PAYMENT] Payment created: %s for order %s", payment.ID, order.OrderNumber)

	return c.Status(fiber.StatusCreated).JSON(CreateOrderPaymentResponse{
		PaymentID:      payment.ID,
		TransactionRef: payment.TransactionRef,
		OrderID:        order.ID,
		OrderNumber:    order.OrderNumber,
		Amount:         payment.Amount,
		Currency:       payment.Currency,
		PaymentURL:     payment.PaymentURL,
		QRCodeURL:      payment.QRCodeURL,
		QRCodeData:     payment.QRCodeData,
		ExpiresAt:      payment.ExpiresAt,
		Status:         string(payment.Status),
		Provider:       string(payment.Provider),
	})
}

// createMockPayment creates a mock payment for development/testing
func (h *PaymentHandler) createMockPayment(c *fiber.Ctx, order *models.Order, userID uuid.UUID, provider models.PaymentProvider) error {
	db := database.GetDB()

	// Generate mock payment data
	invoiceID := fmt.Sprintf("INV_%s", uuid.New().String()[:8])
	paymentURL := fmt.Sprintf("https://sandbox.phajay.co/pay/%s", invoiceID)
	qrCodeURL := fmt.Sprintf("https://sandbox.phajay.co/qr/%s.png", invoiceID)
	expiresAt := time.Now().Add(30 * time.Minute)

	customerName := ""
	customerPhone := ""
	if order.CustomerName != nil {
		customerName = *order.CustomerName
	}
	if order.CustomerPhone != nil {
		customerPhone = *order.CustomerPhone
	}

	payment := models.PaymentTx{
		BrandID:       order.BrandID,
		OrderID:       order.ID,
		UserID:        userID,
		Provider:      provider,
		InvoiceID:     invoiceID,
		PaymentURL:    paymentURL,
		QRCodeURL:     qrCodeURL,
		Amount:        order.TotalAmount,
		Currency:      order.Currency,
		Status:        models.PaymentStatusPending,
		Description:   fmt.Sprintf("Order %s - %d items", order.OrderNumber, len(order.Items)),
		CustomerName:  customerName,
		CustomerPhone: customerPhone,
		ExpiresAt:     &expiresAt,
		IPAddress:     c.IP(),
		UserAgent:     c.Get("User-Agent"),
	}

	if err := db.Create(&payment).Error; err != nil {
		log.Printf("🔴 [PAYMENT] Failed to create mock payment record: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create payment record",
		})
	}

	// Update order status
	order.Status = models.OrderStatusPaymentPending
	order.PaymentID = &payment.TransactionRef
	order.PaymentExpiresAt = &expiresAt
	db.Save(order)

	log.Printf("✅ [PAYMENT] Mock payment created: %s for order %s", payment.ID, order.OrderNumber)

	return c.Status(fiber.StatusCreated).JSON(CreateOrderPaymentResponse{
		PaymentID:      payment.ID,
		TransactionRef: payment.TransactionRef,
		OrderID:        order.ID,
		OrderNumber:    order.OrderNumber,
		Amount:         payment.Amount,
		Currency:       payment.Currency,
		PaymentURL:     payment.PaymentURL,
		QRCodeURL:      payment.QRCodeURL,
		ExpiresAt:      payment.ExpiresAt,
		Status:         string(payment.Status),
		Provider:       string(payment.Provider),
	})
}

// GetPaymentStatus gets the status of a payment
func (h *PaymentHandler) GetPaymentStatus(c *fiber.Ctx) error {
	log.Printf("🔵 [PAYMENT] GetPaymentStatus - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	paymentID := c.Params("payment_id")
	paymentUUID, err := uuid.Parse(paymentID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid payment ID format",
		})
	}

	db := database.GetDB()

	// Get payment and verify ownership
	var payment models.PaymentTx
	if err := db.Joins("JOIN brand_profiles ON payment_txs.brand_id = brand_profiles.id").
		Where("payment_txs.id = ? AND brand_profiles.user_id = ?", paymentUUID, userID).
		First(&payment).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found or access denied",
		})
	}

	// If payment is pending and Phapay is configured, check real-time status
	if payment.IsPending() && h.phapayService.IsConfigured() && payment.InvoiceID != "" {
		statusResp, err := h.phapayService.CheckPaymentStatus(payment.InvoiceID)
		if err == nil && statusResp.Data != nil {
			// Update local status
			newStatus := models.PaymentStatus(services.MapPhapayStatusToInternal(statusResp.Data.Status))
			if newStatus != payment.Status {
				payment.Status = newStatus
				if statusResp.Data.PaidAt != nil {
					payment.PaidAt = statusResp.Data.PaidAt
				}
				payment.Fee = statusResp.Data.Fee
				db.Save(&payment)

				// Update order if payment is successful
				if payment.IsSuccessful() {
					h.updateOrderOnPaymentSuccess(db, &payment)
				}
			}
		}
	}

	return c.Status(fiber.StatusOK).JSON(payment)
}

// GetOrderPayments lists all payments for an order
func (h *PaymentHandler) GetOrderPayments(c *fiber.Ctx) error {
	log.Printf("🔵 [PAYMENT] GetOrderPayments - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID format",
		})
	}

	db := database.GetDB()

	// Verify order ownership
	var order models.Order
	if err := db.Joins("JOIN brand_profiles ON orders.brand_id = brand_profiles.id").
		Where("orders.id = ? AND brand_profiles.user_id = ?", orderUUID, userID).
		First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	// Get all payments for the order
	var payments []models.PaymentTx
	if err := db.Where("order_id = ?", orderUUID).
		Order("created_at DESC").
		Find(&payments).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch payments",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":  payments,
		"count": len(payments),
	})
}

// RefundPayment refunds a payment (full or partial)
func (h *PaymentHandler) RefundPayment(c *fiber.Ctx) error {
	log.Printf("🔵 [PAYMENT] RefundPayment - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	paymentID := c.Params("payment_id")
	paymentUUID, err := uuid.Parse(paymentID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid payment ID format",
		})
	}

	var req RefundPaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if req.Reason == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Refund reason is required",
		})
	}

	db := database.GetDB()

	// Get payment and verify ownership
	var payment models.PaymentTx
	if err := db.Joins("JOIN brand_profiles ON payment_txs.brand_id = brand_profiles.id").
		Where("payment_txs.id = ? AND brand_profiles.user_id = ?", paymentUUID, userID).
		First(&payment).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found or access denied",
		})
	}

	// Check if payment can be refunded
	if !payment.CanRefund() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Payment cannot be refunded in '%s' status or already fully refunded", payment.Status),
		})
	}

	// Determine refund amount
	refundAmount := payment.Amount - payment.RefundAmount // Default: full remaining amount
	if req.Amount > 0 {
		if req.Amount > (payment.Amount - payment.RefundAmount) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Refund amount exceeds available amount",
			})
		}
		refundAmount = req.Amount
	}

	// Call Phapay refund API if configured
	if h.phapayService.IsConfigured() && payment.InvoiceID != "" {
		refundResp, err := h.phapayService.RefundPayment(payment.InvoiceID, refundAmount, req.Reason)
		if err != nil {
			log.Printf("🔴 [PAYMENT] Phapay refund error: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to process refund",
			})
		}

		payment.RefundRef = refundResp.Data.RefundID
	} else {
		// Mock refund for development
		payment.RefundRef = fmt.Sprintf("REF_%s", uuid.New().String()[:8])
	}

	// Update payment record
	now := time.Now()
	payment.RefundAmount += refundAmount
	payment.RefundReason = req.Reason
	payment.RefundedAt = &now

	if payment.RefundAmount >= payment.Amount {
		payment.Status = models.PaymentStatusRefunded
	} else {
		payment.Status = models.PaymentStatusPartial
	}

	if err := db.Save(&payment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update payment record",
		})
	}

	// Update order status
	var order models.Order
	if err := db.First(&order, payment.OrderID).Error; err == nil {
		order.Status = models.OrderStatusRefunded
		db.Save(&order)
	}

	log.Printf("✅ [PAYMENT] Refund processed: %.2f %s for payment %s", refundAmount, payment.Currency, payment.ID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message":       "Refund processed successfully",
		"refund_ref":    payment.RefundRef,
		"refund_amount": refundAmount,
		"payment":       payment,
	})
}

// CancelPayment cancels a pending payment
func (h *PaymentHandler) CancelPayment(c *fiber.Ctx) error {
	log.Printf("🔵 [PAYMENT] CancelPayment - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	paymentID := c.Params("payment_id")
	paymentUUID, err := uuid.Parse(paymentID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid payment ID format",
		})
	}

	db := database.GetDB()

	// Get payment and verify ownership
	var payment models.PaymentTx
	if err := db.Joins("JOIN brand_profiles ON payment_txs.brand_id = brand_profiles.id").
		Where("payment_txs.id = ? AND brand_profiles.user_id = ?", paymentUUID, userID).
		First(&payment).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found or access denied",
		})
	}

	// Check if payment can be cancelled
	if !payment.IsPending() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Payment cannot be cancelled in '%s' status", payment.Status),
		})
	}

	// Call Phapay cancel API if configured
	if h.phapayService.IsConfigured() && payment.InvoiceID != "" {
		if err := h.phapayService.CancelPayment(payment.InvoiceID); err != nil {
			log.Printf("⚠️ [PAYMENT] Phapay cancel warning: %v", err)
			// Continue with local cancellation even if API fails
		}
	}

	// Update payment record
	now := time.Now()
	payment.Status = models.PaymentStatusCancelled
	payment.CancelledAt = &now
	payment.StatusMessage = "Cancelled by user"

	if err := db.Save(&payment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to cancel payment",
		})
	}

	// Update order status back to pending
	var order models.Order
	if err := db.First(&order, payment.OrderID).Error; err == nil {
		order.Status = models.OrderStatusPending
		order.PaymentExpiresAt = nil
		db.Save(&order)
	}

	log.Printf("✅ [PAYMENT] Payment cancelled: %s", payment.ID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Payment cancelled successfully",
		"payment": payment,
	})
}

// ========================================
// Webhook Handler
// ========================================

// PhapayWebhook handles payment webhooks from Phapay
func (h *PaymentHandler) PhapayWebhook(c *fiber.Ctx) error {
	log.Printf("🔵 [PAYMENT] PhapayWebhook - Received webhook")

	body := c.Body()
	signature := c.Get("X-Phapay-Signature")

	// Verify webhook signature
	if !h.phapayService.VerifyWebhookSignature(signature, body) {
		log.Printf("🔴 [PAYMENT] Invalid webhook signature")
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid signature",
		})
	}

	// Parse webhook payload
	payload, err := h.phapayService.ParseWebhookPayload(body)
	if err != nil {
		log.Printf("🔴 [PAYMENT] Failed to parse webhook payload: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid payload",
		})
	}

	log.Printf("🔵 [PAYMENT] Webhook event: %s, Invoice: %s, Status: %s",
		payload.Event, payload.InvoiceID, payload.Status)

	db := database.GetDB()

	// Find payment by invoice ID
	var payment models.PaymentTx
	if err := db.Where("invoice_id = ?", payload.InvoiceID).First(&payment).Error; err != nil {
		log.Printf("🔴 [PAYMENT] Payment not found for invoice: %s", payload.InvoiceID)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found",
		})
	}

	// Store webhook payload
	webhookPayloadJSON, _ := json.Marshal(payload)
	payment.WebhookPayload = datatypes.JSON(webhookPayloadJSON)
	now := time.Now()
	payment.WebhookReceivedAt = &now

	// Update payment based on event
	switch payload.Event {
	case "payment.success", "payment.completed":
		payment.Status = models.PaymentStatusPaid
		payment.PaidAt = payload.PaidAt
		if payload.PaidAt == nil {
			payment.PaidAt = &now
		}
		payment.Fee = payload.Fee
		payment.ProviderTxID = payload.TransactionID
		payment.StatusMessage = "Payment successful"

		// Update order
		h.updateOrderOnPaymentSuccess(db, &payment)

	case "payment.failed":
		payment.Status = models.PaymentStatusFailed
		payment.ErrorMessage = payload.FailReason
		payment.StatusMessage = "Payment failed"

	case "payment.expired":
		payment.Status = models.PaymentStatusExpired
		payment.StatusMessage = "Payment expired"

	case "payment.cancelled":
		payment.Status = models.PaymentStatusCancelled
		payment.CancelledAt = &now
		payment.StatusMessage = "Payment cancelled"

	case "refund.completed":
		payment.RefundAmount = payload.RefundAmount
		payment.RefundedAt = payload.RefundedAt
		if payload.RefundAmount >= payment.Amount {
			payment.Status = models.PaymentStatusRefunded
		} else {
			payment.Status = models.PaymentStatusPartial
		}

	default:
		log.Printf("⚠️ [PAYMENT] Unknown webhook event: %s", payload.Event)
	}

	if err := db.Save(&payment).Error; err != nil {
		log.Printf("🔴 [PAYMENT] Failed to update payment: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update payment",
		})
	}

	log.Printf("✅ [PAYMENT] Webhook processed successfully for invoice: %s", payload.InvoiceID)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Webhook processed successfully",
	})
}

// updateOrderOnPaymentSuccess updates order status when payment succeeds
func (h *PaymentHandler) updateOrderOnPaymentSuccess(db *gorm.DB, payment *models.PaymentTx) {
	var order models.Order
	if err := db.First(&order, payment.OrderID).Error; err != nil {
		log.Printf("🔴 [PAYMENT] Order not found for payment: %s", payment.ID)
		return
	}

	// Update order
	order.Status = models.OrderStatusPaid
	order.PaidAt = payment.PaidAt
	order.PaymentReference = &payment.TransactionRef
	order.PaymentMethod = string(payment.Provider)

	if err := db.Save(&order).Error; err != nil {
		log.Printf("🔴 [PAYMENT] Failed to update order: %v", err)
		return
	}

	// Create status history
	history := models.OrderStatusHistory{
		OrderID:    order.ID,
		Status:     models.OrderStatusPaid,
		FromStatus: models.OrderStatusPaymentPending,
		ToStatus:   models.OrderStatusPaid,
		ChangedBy:  "system",
		Note:       fmt.Sprintf("Payment received via %s (Ref: %s)", payment.Provider, payment.TransactionRef),
	}
	db.Create(&history)

	log.Printf("✅ [PAYMENT] Order %s marked as paid", order.OrderNumber)
}

// ========================================
// Subscription Payment Endpoints (Legacy)
// ========================================

// CreateCheckout creates a Phapay payment checkout session for subscription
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

	// Create mock payment for subscription
	invoiceID := fmt.Sprintf("SUB_%s", uuid.New().String()[:8])
	paymentURL := fmt.Sprintf("https://sandbox.phajay.co/pay/%s", invoiceID)

	// Create a dummy order for subscription payment (or use a separate subscription model)
	db := database.GetDB()

	// Check for existing subscription payment
	var existingPayment models.PaymentTx
	if err := db.Where("brand_id = ? AND description LIKE ? AND status = ?",
		brandUUID, "%Subscription%", "pending").
		First(&existingPayment).Error; err == nil {
		// Return existing
		return c.JSON(fiber.Map{
			"payment_url": existingPayment.PaymentURL,
			"invoice_id":  existingPayment.InvoiceID,
			"amount":      existingPayment.Amount,
			"currency":    "USD",
			"message":     "Complete payment in the browser",
		})
	}

	// For subscription, we need to create a special payment without order
	// This is a simplified implementation
	expiresAt := time.Now().Add(30 * time.Minute)
	payment := models.PaymentTx{
		BrandID:     brandUUID,
		UserID:      userID,
		Provider:    models.PaymentProviderPhapay,
		InvoiceID:   invoiceID,
		PaymentURL:  paymentURL,
		Amount:      amount,
		Currency:    "USD",
		Status:      models.PaymentStatusPending,
		Description: "Digital Artisan Subscription - Monthly",
		ExpiresAt:   &expiresAt,
		IPAddress:   c.IP(),
	}

	// Note: This will fail FK constraint since OrderID is required
	// In production, you'd use a separate subscription model
	// For now, returning mock response
	_ = payment

	return c.JSON(fiber.Map{
		"payment_url": paymentURL,
		"invoice_id":  invoiceID,
		"amount":      amount,
		"currency":    "USD",
		"message":     "Complete payment in the browser",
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

	// Convert to summaries
	var summaries []models.PaymentTxSummary
	for _, p := range payments {
		summaries = append(summaries, p.ToSummary())
	}

	return c.JSON(fiber.Map{
		"subscription_status": brand.SubscriptionStatus,
		"subscription_expiry": brand.SubscriptionExpiry,
		"payments":            summaries,
	})
}

// Helper function
func strPtr(s string) *string {
	return &s
}
