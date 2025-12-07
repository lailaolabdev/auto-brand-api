package handlers

import (
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// OrderHandler handles order-related requests
type OrderHandler struct{}

// NewOrderHandler creates a new OrderHandler
func NewOrderHandler() *OrderHandler {
	return &OrderHandler{}
}

// CreateOrderRequest defines the request body for creating an order
type CreateOrderRequest struct {
	BrandID         string             `json:"brand_id"`
	CustomerName    *string            `json:"customer_name,omitempty"`
	CustomerPhone   *string            `json:"customer_phone,omitempty"`
	CustomerAddress *string            `json:"customer_address,omitempty"`
	CustomerEmail   *string            `json:"customer_email,omitempty"`
	Platform        string             `json:"platform"`
	PaymentMethod   string             `json:"payment_method,omitempty"`
	DeliveryFee     float64            `json:"delivery_fee,omitempty"`
	Discount        float64            `json:"discount,omitempty"`
	Tax             float64            `json:"tax,omitempty"`
	Currency        string             `json:"currency,omitempty"`
	Notes           *string            `json:"notes,omitempty"`
	DeliveryNotes   *string            `json:"delivery_notes,omitempty"`
	Items           []OrderItemRequest `json:"items"`
}

// OrderItemRequest defines an item in the create order request
type OrderItemRequest struct {
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Variant     *string `json:"variant,omitempty"`
	Notes       *string `json:"notes,omitempty"`
}

// CreateOrder creates a new order
func (h *OrderHandler) CreateOrder(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] CreateOrder - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	var req CreateOrderRequest
	if err := c.BodyParser(&req); err != nil {
		log.Printf("🔴 [ORDER] CreateOrder - Failed to parse body: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate brand ID
	brandUUID, err := ResolveBrandID(c, req.BrandID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Validate items
	if len(req.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Order must have at least one item",
		})
	}

	// Create order
	order := models.Order{
		BrandID:         brandUUID,
		UserID:          userID,
		CustomerName:    req.CustomerName,
		CustomerPhone:   req.CustomerPhone,
		CustomerAddress: req.CustomerAddress,
		CustomerEmail:   req.CustomerEmail,
		Platform:        req.Platform,
		Source:          "manual",
		Status:          models.OrderStatusPending,
		PaymentMethod:   req.PaymentMethod,
		DeliveryFee:     req.DeliveryFee,
		DiscountAmount:  req.Discount,
		TaxAmount:       req.Tax,
		Currency:        req.Currency,
		Notes:           req.Notes,
		DeliveryNotes:   req.DeliveryNotes,
	}

	if order.Currency == "" {
		order.Currency = "LAK"
	}
	if order.Platform == "" {
		order.Platform = "api"
	}
	if order.PaymentMethod == "" {
		order.PaymentMethod = "pending"
	}

	// Create order items
	var subtotal float64
	for _, item := range req.Items {
		productUUID, err := uuid.Parse(item.ProductID)
		if err != nil {
			log.Printf("⚠️ [ORDER] Invalid product ID: %s", item.ProductID)
			continue
		}

		quantity := item.Quantity
		if quantity < 1 {
			quantity = 1
		}

		totalPrice := item.UnitPrice * float64(quantity)
		subtotal += totalPrice

		order.Items = append(order.Items, models.OrderItem{
			ProductID:   &productUUID,
			ProductName: item.ProductName,
			Quantity:    quantity,
			UnitPrice:   item.UnitPrice,
			TotalPrice:  totalPrice,
			Variant:     item.Variant,
			Notes:       item.Notes,
		})
	}

	order.SubtotalAmount = subtotal
	order.TotalAmount = subtotal + order.DeliveryFee - order.DiscountAmount + order.TaxAmount

	// Save order with items
	if err := db.Create(&order).Error; err != nil {
		log.Printf("🔴 [ORDER] CreateOrder - Failed to create order: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create order",
		})
	}

	// Create initial status history
	history := models.OrderStatusHistory{
		OrderID:   order.ID,
		Status:    models.OrderStatusPending,
		ToStatus:  models.OrderStatusPending,
		ChangedBy: "system",
		Note:      "Order created",
	}
	db.Create(&history)

	log.Printf("✅ [ORDER] CreateOrder - Order %s created", order.ID)

	// Load items for response
	db.Preload("Items").First(&order, order.ID)

	return c.Status(fiber.StatusCreated).JSON(order)
}

// ListOrders returns all orders for a brand
func (h *OrderHandler) ListOrders(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] ListOrders - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Query parameters
	status := c.Query("status")
	platform := c.Query("platform")
	limit := c.QueryInt("limit", 50)
	offset := c.QueryInt("offset", 0)

	query := db.Where("brand_id = ?", brandUUID)

	if status != "" {
		query = query.Where("status = ?", status)
	}
	if platform != "" {
		query = query.Where("platform = ?", platform)
	}

	var orders []models.Order
	var count int64

	// Get count
	countQuery := db.Model(&models.Order{}).Where("brand_id = ?", brandUUID)
	if status != "" {
		countQuery = countQuery.Where("status = ?", status)
	}
	if platform != "" {
		countQuery = countQuery.Where("platform = ?", platform)
	}
	countQuery.Count(&count)

	// Get orders
	query.Preload("Items").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&orders)

	log.Printf("✅ [ORDER] ListOrders - Found %d orders for brand %s", len(orders), brandUUID)

	return c.JSON(fiber.Map{
		"data":  orders,
		"count": count,
	})
}

// GetOrder returns a specific order
func (h *OrderHandler) GetOrder(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] GetOrder - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID",
		})
	}

	db := database.GetDB()

	var order models.Order
	if err := db.Preload("Items").
		Preload("StatusHistory").
		Preload("Conversation").
		Where("id = ? AND user_id = ?", orderUUID, userID).
		First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	log.Printf("✅ [ORDER] GetOrder - Found order %s", orderUUID)
	return c.JSON(order)
}

// UpdateOrderRequest defines the request body for updating an order
type UpdateOrderRequest struct {
	CustomerName    *string  `json:"customer_name,omitempty"`
	CustomerPhone   *string  `json:"customer_phone,omitempty"`
	CustomerAddress *string  `json:"customer_address,omitempty"`
	CustomerEmail   *string  `json:"customer_email,omitempty"`
	PaymentMethod   *string  `json:"payment_method,omitempty"`
	DeliveryFee     *float64 `json:"delivery_fee,omitempty"`
	Discount        *float64 `json:"discount,omitempty"`
	Tax             *float64 `json:"tax,omitempty"`
	Notes           *string  `json:"notes,omitempty"`
	InternalNotes   *string  `json:"internal_notes,omitempty"`
	DeliveryNotes   *string  `json:"delivery_notes,omitempty"`
}

// UpdateOrder updates an order
func (h *OrderHandler) UpdateOrder(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] UpdateOrder - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID",
		})
	}

	var req UpdateOrderRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()

	var order models.Order
	if err := db.Preload("Items").Where("id = ? AND user_id = ?", orderUUID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	// Don't allow updates to delivered or cancelled orders
	if order.Status == models.OrderStatusDelivered || order.Status == models.OrderStatusCancelled {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot update delivered or cancelled orders",
		})
	}

	// Update fields
	if req.CustomerName != nil {
		order.CustomerName = req.CustomerName
	}
	if req.CustomerPhone != nil {
		order.CustomerPhone = req.CustomerPhone
	}
	if req.CustomerAddress != nil {
		order.CustomerAddress = req.CustomerAddress
	}
	if req.CustomerEmail != nil {
		order.CustomerEmail = req.CustomerEmail
	}
	if req.PaymentMethod != nil {
		order.PaymentMethod = *req.PaymentMethod
	}
	if req.DeliveryFee != nil {
		order.DeliveryFee = *req.DeliveryFee
	}
	if req.Discount != nil {
		order.DiscountAmount = *req.Discount
	}
	if req.Tax != nil {
		order.TaxAmount = *req.Tax
	}
	if req.Notes != nil {
		order.Notes = req.Notes
	}
	if req.InternalNotes != nil {
		order.InternalNotes = req.InternalNotes
	}
	if req.DeliveryNotes != nil {
		order.DeliveryNotes = req.DeliveryNotes
	}

	// Recalculate total
	order.CalculateTotal()

	if err := db.Save(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update order",
		})
	}

	log.Printf("✅ [ORDER] UpdateOrder - Order %s updated", orderUUID)
	return c.JSON(order)
}

// UpdateOrderStatusRequest defines the request for status updates
type UpdateOrderStatusRequest struct {
	Status string  `json:"status" validate:"required"`
	Notes  *string `json:"notes,omitempty"`
}

// UpdateOrderStatus updates an order's status
func (h *OrderHandler) UpdateOrderStatus(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] UpdateOrderStatus - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID",
		})
	}

	var req UpdateOrderStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	db := database.GetDB()

	var order models.Order
	if err := db.Preload("Items").Where("id = ? AND user_id = ?", orderUUID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	// Validate status transition
	newStatus := models.OrderStatus(req.Status)
	if !isValidStatusTransition(order.Status, newStatus) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid status transition from " + string(order.Status) + " to " + req.Status,
		})
	}

	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}

	// Update status
	if err := order.UpdateStatus(db, newStatus, userID.String(), notes); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update order status",
		})
	}

	log.Printf("✅ [ORDER] UpdateOrderStatus - Order %s status changed to %s", orderUUID, newStatus)
	return c.JSON(order)
}

// CancelOrder cancels an order
func (h *OrderHandler) CancelOrder(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] CancelOrder - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID",
		})
	}

	var req struct {
		Reason string `json:"reason"`
	}
	c.BodyParser(&req)

	db := database.GetDB()

	var order models.Order
	if err := db.Where("id = ? AND user_id = ?", orderUUID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	// Can only cancel pending, confirmed, or payment_pending orders
	if order.Status != models.OrderStatusPending &&
		order.Status != models.OrderStatusConfirmed &&
		order.Status != models.OrderStatusPaymentPending {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot cancel order in current status: " + string(order.Status),
		})
	}

	// Update status
	order.CancelReason = &req.Reason
	adminStr := "admin"
	order.CancelledBy = &adminStr

	if err := order.UpdateStatus(db, models.OrderStatusCancelled, userID.String(), req.Reason); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to cancel order",
		})
	}

	log.Printf("✅ [ORDER] CancelOrder - Order %s cancelled", orderUUID)
	return c.JSON(order)
}

// DeleteOrder deletes an order (soft delete or hard delete based on status)
func (h *OrderHandler) DeleteOrder(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] DeleteOrder - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	orderID := c.Params("order_id")
	orderUUID, err := uuid.Parse(orderID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid order ID",
		})
	}

	db := database.GetDB()

	var order models.Order
	if err := db.Where("id = ? AND user_id = ?", orderUUID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found or access denied",
		})
	}

	// Only allow deletion of pending or cancelled orders
	if order.Status != models.OrderStatusPending && order.Status != models.OrderStatusCancelled {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Can only delete pending or cancelled orders",
		})
	}

	// Delete order items first
	if err := db.Where("order_id = ?", orderUUID).Delete(&models.OrderItem{}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete order items",
		})
	}

	// Delete status history
	if err := db.Where("order_id = ?", orderUUID).Delete(&models.OrderStatusHistory{}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete order history",
		})
	}

	// Delete order
	if err := db.Delete(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete order",
		})
	}

	log.Printf("✅ [ORDER] DeleteOrder - Order %s deleted", orderUUID)
	return c.SendStatus(fiber.StatusNoContent)
}

// GetOrderStats returns order statistics for a brand
func (h *OrderHandler) GetOrderStats(c *fiber.Ctx) error {
	log.Printf("🔵 [ORDER] GetOrderStats - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID",
		})
	}

	db := database.GetDB()

	// Verify brand ownership
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandUUID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found or access denied",
		})
	}

	// Get stats
	var stats struct {
		TotalOrders     int64   `json:"total_orders"`
		PendingOrders   int64   `json:"pending_orders"`
		CompletedOrders int64   `json:"completed_orders"`
		CancelledOrders int64   `json:"cancelled_orders"`
		TotalRevenue    float64 `json:"total_revenue"`
		TodayOrders     int64   `json:"today_orders"`
		TodayRevenue    float64 `json:"today_revenue"`
	}

	// Total orders
	db.Model(&models.Order{}).Where("brand_id = ?", brandUUID).Count(&stats.TotalOrders)

	// Pending orders
	db.Model(&models.Order{}).Where("brand_id = ? AND status IN ?", brandUUID,
		[]models.OrderStatus{models.OrderStatusPending, models.OrderStatusConfirmed, models.OrderStatusPaymentPending}).
		Count(&stats.PendingOrders)

	// Completed orders
	db.Model(&models.Order{}).Where("brand_id = ? AND status = ?", brandUUID, models.OrderStatusDelivered).
		Count(&stats.CompletedOrders)

	// Cancelled orders
	db.Model(&models.Order{}).Where("brand_id = ? AND status = ?", brandUUID, models.OrderStatusCancelled).
		Count(&stats.CancelledOrders)

	// Total revenue (from delivered orders)
	db.Model(&models.Order{}).Where("brand_id = ? AND status = ?", brandUUID, models.OrderStatusDelivered).
		Select("COALESCE(SUM(total), 0)").Scan(&stats.TotalRevenue)

	// Today's orders
	today := time.Now().Truncate(24 * time.Hour)
	db.Model(&models.Order{}).Where("brand_id = ? AND created_at >= ?", brandUUID, today).
		Count(&stats.TodayOrders)

	// Today's revenue
	db.Model(&models.Order{}).Where("brand_id = ? AND created_at >= ? AND status = ?", brandUUID, today, models.OrderStatusDelivered).
		Select("COALESCE(SUM(total), 0)").Scan(&stats.TodayRevenue)

	log.Printf("✅ [ORDER] GetOrderStats - Stats retrieved for brand %s", brandUUID)
	return c.JSON(stats)
}

// Helper functions

func isValidStatusTransition(from, to models.OrderStatus) bool {
	// Define valid transitions
	transitions := map[models.OrderStatus][]models.OrderStatus{
		models.OrderStatusPending: {
			models.OrderStatusConfirmed,
			models.OrderStatusPaymentPending,
			models.OrderStatusCancelled,
		},
		models.OrderStatusConfirmed: {
			models.OrderStatusPaymentPending,
			models.OrderStatusPaid,
			models.OrderStatusCancelled,
		},
		models.OrderStatusPaymentPending: {
			models.OrderStatusPaid,
			models.OrderStatusCancelled,
		},
		models.OrderStatusPaid: {
			models.OrderStatusPreparing,
			models.OrderStatusRefunded,
		},
		models.OrderStatusPreparing: {
			models.OrderStatusReadyForPickup,
			models.OrderStatusInDelivery,
		},
		models.OrderStatusReadyForPickup: {
			models.OrderStatusInDelivery,
		},
		models.OrderStatusInDelivery: {
			models.OrderStatusDelivered,
			models.OrderStatusFailed,
		},
		models.OrderStatusFailed: {
			models.OrderStatusInDelivery,
			models.OrderStatusCancelled,
			models.OrderStatusRefunded,
		},
	}

	validTransitions, exists := transitions[from]
	if !exists {
		return false
	}

	for _, valid := range validTransitions {
		if valid == to {
			return true
		}
	}
	return false
}

func stringPtr(s string) *string {
	return &s
}
