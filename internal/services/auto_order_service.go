package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AutoOrderService handles automatic order detection and creation from chat messages
type AutoOrderService struct {
	db *gorm.DB
}

// NewAutoOrderService creates a new AutoOrderService
func NewAutoOrderService() *AutoOrderService {
	return &AutoOrderService{
		db: database.GetDB(),
	}
}

// ProductCodeMatch represents a detected product code with quantity
type ProductCodeMatch struct {
	Code     string          `json:"code"`
	Quantity int             `json:"quantity"`
	Product  *models.Product `json:"product,omitempty"`
}

// AutoOrderResult is the result of processing a message for auto-order
type AutoOrderResult struct {
	// Detection
	ProductCodesFound []ProductCodeMatch `json:"product_codes_found"`
	MatchedProducts   []models.Product   `json:"matched_products"`
	UnmatchedCodes    []string           `json:"unmatched_codes"`

	// State Changes
	NewState         models.ConversationState `json:"new_state"`
	ShouldAskConfirm bool                     `json:"should_ask_confirm"`
	ShouldAskAddress bool                     `json:"should_ask_address"`
	ShouldAskPhone   bool                     `json:"should_ask_phone"`
	ShouldAskPayment bool                     `json:"should_ask_payment"`

	// Order Creation
	OrderCreated bool          `json:"order_created"`
	Order        *models.Order `json:"order,omitempty"`

	// Response
	ResponseMessage string `json:"response_message"`
	Language        string `json:"language"` // "lo", "th", "en"
}

// Common product code patterns:
// - Alphanumeric codes: AA01, B02, SKU123, PROD-001
// - Simple codes: A1, B2, 001
// - With quantity: AA01 2ອັນ, B02 x3, SKU123 3 ชิ้น, AA01*2
var productCodePattern = regexp.MustCompile(`(?i)([A-Z]{1,4}[\-_]?[0-9]{1,4}|[0-9]{1,4}[\-_]?[A-Z]{1,4})`)

// Quantity patterns for Lao, Thai, and English
var quantityPatterns = []*regexp.Regexp{
	// Lao: 2ອັນ, 3 ອັນ
	regexp.MustCompile(`(\d+)\s*ອັນ`),
	// Thai: 2ชิ้น, 3 ชิ้น, 2อัน
	regexp.MustCompile(`(\d+)\s*(?:ชิ้น|อัน)`),
	// English/Universal: x2, *3, 2pcs, 3 pcs
	regexp.MustCompile(`[xX\*]\s*(\d+)`),
	regexp.MustCompile(`(\d+)\s*(?:pcs?|pieces?|units?|items?)`),
	// Number before code: 2 AA01
	regexp.MustCompile(`^(\d+)\s+[A-Za-z]`),
}

// Confirmation words in different languages
var confirmationWords = map[string][]string{
	"lo": {"ຖືກ", "ຖືກຕ້ອງ", "ແມ່ນ", "ເອົາ", "ສັ່ງ", "ຕົກລົງ", "ໂອເຄ", "ok", "yes", "ใช่"},
	"th": {"ใช่", "ถูก", "ถูกต้อง", "เอา", "สั่ง", "ตกลง", "โอเค", "ok", "yes"},
	"en": {"yes", "ok", "okay", "confirm", "correct", "right", "sure", "yep", "yeah"},
}

// Cancellation words
var cancellationWords = map[string][]string{
	"lo": {"ບໍ່", "ຍົກເລີກ", "ເຊົາ", "ປ່ຽນໃຈ", "no", "cancel"},
	"th": {"ไม่", "ยกเลิก", "เลิก", "ไม่เอา", "no", "cancel"},
	"en": {"no", "cancel", "nevermind", "stop", "wrong", "nope"},
}

// COD words (Cash on Delivery)
var codWords = []string{"cod", "ເກັບປາຍທາງ", "ເກັບເງິນປາຍທາງ", "เก็บปลายทาง", "เก็บเงินปลายทาง", "cash on delivery"}

// QR/Transfer words
var qrWords = []string{"qr", "ໂອນ", "ໂອນເງິນ", "โอน", "โอนเงิน", "transfer", "bank"}

// DetectProductCodes extracts product codes and quantities from a message
func (s *AutoOrderService) DetectProductCodes(message string) []ProductCodeMatch {
	message = strings.TrimSpace(message)
	matches := []ProductCodeMatch{}

	// Find all potential product codes
	codeMatches := productCodePattern.FindAllString(message, -1)
	if len(codeMatches) == 0 {
		return matches
	}

	// Deduplicate codes
	seen := make(map[string]bool)
	for _, code := range codeMatches {
		code = strings.ToUpper(code)
		if seen[code] {
			continue
		}
		seen[code] = true

		// Try to find quantity
		quantity := s.extractQuantity(message, code)
		if quantity == 0 {
			quantity = 1 // Default to 1
		}

		matches = append(matches, ProductCodeMatch{
			Code:     code,
			Quantity: quantity,
		})
	}

	return matches
}

// extractQuantity tries to extract quantity for a specific product code
func (s *AutoOrderService) extractQuantity(message, code string) int {
	// Look for quantity near the code
	message = strings.ToLower(message)
	code = strings.ToLower(code)

	// Find code position
	codeIdx := strings.Index(message, code)
	if codeIdx == -1 {
		return 1
	}

	// Check context around the code (before and after)
	beforeCode := ""
	if codeIdx > 0 {
		start := codeIdx - 20
		if start < 0 {
			start = 0
		}
		beforeCode = message[start:codeIdx]
	}

	afterCode := ""
	if codeIdx+len(code) < len(message) {
		end := codeIdx + len(code) + 20
		if end > len(message) {
			end = len(message)
		}
		afterCode = message[codeIdx+len(code) : end]
	}

	context := beforeCode + " " + afterCode

	// Try each quantity pattern
	for _, pattern := range quantityPatterns {
		if match := pattern.FindStringSubmatch(context); len(match) > 1 {
			if qty, err := strconv.Atoi(match[1]); err == nil && qty > 0 && qty <= 100 {
				return qty
			}
		}
	}

	// Check for simple number after code: "AA01 2"
	simpleQty := regexp.MustCompile(`\s+(\d{1,2})(?:\s|$)`)
	if match := simpleQty.FindStringSubmatch(afterCode); len(match) > 1 {
		if qty, err := strconv.Atoi(match[1]); err == nil && qty > 0 && qty <= 100 {
			return qty
		}
	}

	return 1
}

// LookupProducts looks up products by their codes for a specific brand
func (s *AutoOrderService) LookupProducts(brandID uuid.UUID, codes []ProductCodeMatch) ([]ProductCodeMatch, []string) {
	matched := []ProductCodeMatch{}
	unmatched := []string{}

	for _, codeMatch := range codes {
		product, err := models.FindProductByCode(s.db, brandID, codeMatch.Code)
		if err != nil {
			unmatched = append(unmatched, codeMatch.Code)
			continue
		}

		// Check if product is in stock
		if !product.CanFulfill(codeMatch.Quantity) {
			// Still include but with warning
			log.Printf("⚠️ [AUTO-ORDER] Product %s low/no stock: %d requested, %d available",
				codeMatch.Code, codeMatch.Quantity, product.StockQuantity)
		}

		codeMatch.Product = product
		matched = append(matched, codeMatch)
	}

	return matched, unmatched
}

// IsConfirmation checks if a message is a confirmation
func (s *AutoOrderService) IsConfirmation(message string, language string) bool {
	message = strings.ToLower(strings.TrimSpace(message))

	// Check all language variants
	languages := []string{language, "lo", "th", "en"}
	for _, lang := range languages {
		for _, word := range confirmationWords[lang] {
			if strings.Contains(message, strings.ToLower(word)) {
				return true
			}
		}
	}
	return false
}

// IsCancellation checks if a message is a cancellation
func (s *AutoOrderService) IsCancellation(message string, language string) bool {
	message = strings.ToLower(strings.TrimSpace(message))

	languages := []string{language, "lo", "th", "en"}
	for _, lang := range languages {
		for _, word := range cancellationWords[lang] {
			if strings.Contains(message, strings.ToLower(word)) {
				return true
			}
		}
	}
	return false
}

// DetectPaymentMethod detects payment method from message
func (s *AutoOrderService) DetectPaymentMethod(message string) string {
	message = strings.ToLower(message)

	for _, word := range codWords {
		if strings.Contains(message, word) {
			return "cod"
		}
	}

	for _, word := range qrWords {
		if strings.Contains(message, word) {
			return "qr"
		}
	}

	return ""
}

// ExtractPhoneNumber extracts a phone number from a message
func (s *AutoOrderService) ExtractPhoneNumber(message string) string {
	// Lao phone patterns: 020xxxxxxxx, +85620xxxxxxxx
	// Thai phone patterns: 08xxxxxxxx, 09xxxxxxxx, +668xxxxxxxx
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?:\+?856)?0?20[0-9]{8}`),   // Lao mobile
		regexp.MustCompile(`(?:\+?66)?0?[689][0-9]{8}`), // Thai mobile
		regexp.MustCompile(`[0-9]{8,12}`),               // Generic
	}

	for _, pattern := range patterns {
		if match := pattern.FindString(message); match != "" {
			// Clean up
			match = regexp.MustCompile(`[^0-9+]`).ReplaceAllString(match, "")
			if len(match) >= 8 {
				return match
			}
		}
	}

	return ""
}

// ProcessMessage processes a customer message and returns auto-order results
func (s *AutoOrderService) ProcessMessage(
	ctx context.Context,
	conversation *models.Conversation,
	message string,
	language string,
) (*AutoOrderResult, error) {
	result := &AutoOrderResult{
		Language: language,
	}

	// Get current conversation context
	var convContext models.ConversationContext
	if conversation.Context != nil {
		json.Unmarshal(conversation.Context, &convContext)
	}

	// Handle based on current conversation state
	switch conversation.State {
	case models.StateWaitingConfirmation:
		return s.handleConfirmation(ctx, conversation, message, &convContext, result)

	case models.StateCollectingAddress:
		return s.handleAddress(ctx, conversation, message, &convContext, result)

	case models.StateCollectingPhone:
		return s.handlePhone(ctx, conversation, message, &convContext, result)

	case models.StateCollectingPayment:
		return s.handlePaymentMethod(ctx, conversation, message, &convContext, result)

	default:
		// Check for new product codes
		return s.handleNewOrder(ctx, conversation, message, &convContext, result)
	}
}

// handleNewOrder handles a potential new order from product codes
func (s *AutoOrderService) handleNewOrder(
	ctx context.Context,
	conversation *models.Conversation,
	message string,
	convContext *models.ConversationContext,
	result *AutoOrderResult,
) (*AutoOrderResult, error) {
	// Detect product codes in message
	codeMatches := s.DetectProductCodes(message)
	result.ProductCodesFound = codeMatches

	if len(codeMatches) == 0 {
		// No product codes found, continue normal AI conversation
		return result, nil
	}

	// Look up products
	matched, unmatched := s.LookupProducts(conversation.BrandID, codeMatches)
	result.UnmatchedCodes = unmatched

	if len(matched) == 0 {
		// All codes unmatched
		result.ResponseMessage = s.buildUnmatchedCodesMessage(unmatched, result.Language)
		return result, nil
	}

	// Build pending order
	convContext.PendingOrder = &models.PendingOrderContext{
		Items:    []models.ConversationOrderItem{},
		Currency: "LAK",
	}

	for _, m := range matched {
		convContext.AddItemToPendingOrder(m.Product, m.Quantity)
		result.MatchedProducts = append(result.MatchedProducts, *m.Product)
	}

	// Build confirmation message
	result.ResponseMessage = s.buildOrderConfirmationMessage(convContext.PendingOrder, result.Language)
	result.NewState = models.StateWaitingConfirmation
	result.ShouldAskConfirm = true

	// Save context
	s.saveConversationContext(conversation, convContext, result.NewState)

	return result, nil
}

// handleConfirmation handles confirmation of order items
func (s *AutoOrderService) handleConfirmation(
	ctx context.Context,
	conversation *models.Conversation,
	message string,
	convContext *models.ConversationContext,
	result *AutoOrderResult,
) (*AutoOrderResult, error) {
	if s.IsCancellation(message, result.Language) {
		// Customer cancelled
		convContext.ClearPendingOrder()
		result.ResponseMessage = s.getMessage("order_cancelled", result.Language)
		result.NewState = models.StateNew
		s.saveConversationContext(conversation, convContext, result.NewState)
		return result, nil
	}

	if s.IsConfirmation(message, result.Language) {
		// Customer confirmed - ask for address
		if convContext.PendingOrder != nil {
			convContext.PendingOrder.IsConfirmed = true
		}
		result.ResponseMessage = s.getMessage("ask_address", result.Language)
		result.NewState = models.StateCollectingAddress
		result.ShouldAskAddress = true
		s.saveConversationContext(conversation, convContext, result.NewState)
		return result, nil
	}

	// Check if customer is adding more items
	newCodes := s.DetectProductCodes(message)
	if len(newCodes) > 0 {
		matched, _ := s.LookupProducts(conversation.BrandID, newCodes)
		for _, m := range matched {
			convContext.AddItemToPendingOrder(m.Product, m.Quantity)
		}
		result.ResponseMessage = s.buildOrderConfirmationMessage(convContext.PendingOrder, result.Language)
		s.saveConversationContext(conversation, convContext, conversation.State)
		return result, nil
	}

	// Customer didn't confirm or cancel - ask again
	result.ResponseMessage = s.getMessage("ask_confirm_again", result.Language)
	return result, nil
}

// handleAddress handles address collection
func (s *AutoOrderService) handleAddress(
	ctx context.Context,
	conversation *models.Conversation,
	message string,
	convContext *models.ConversationContext,
	result *AutoOrderResult,
) (*AutoOrderResult, error) {
	if s.IsCancellation(message, result.Language) {
		convContext.ClearPendingOrder()
		result.ResponseMessage = s.getMessage("order_cancelled", result.Language)
		result.NewState = models.StateNew
		s.saveConversationContext(conversation, convContext, result.NewState)
		return result, nil
	}

	// Store address (any text that's not too short)
	message = strings.TrimSpace(message)
	if len(message) < 5 {
		result.ResponseMessage = s.getMessage("address_too_short", result.Language)
		return result, nil
	}

	if convContext.PendingOrder != nil {
		convContext.PendingOrder.CustomerAddress = &message
		convContext.PendingOrder.HasAddress = true
	}

	// Check if phone is already in conversation
	if conversation.CustomerPhone != nil && *conversation.CustomerPhone != "" {
		if convContext.PendingOrder != nil {
			convContext.PendingOrder.CustomerPhone = conversation.CustomerPhone
			convContext.PendingOrder.HasPhone = true
		}
		// Skip to payment method
		result.ResponseMessage = s.getMessage("ask_payment_method", result.Language)
		result.NewState = models.StateCollectingPayment
		result.ShouldAskPayment = true
	} else {
		// Ask for phone
		result.ResponseMessage = s.getMessage("ask_phone", result.Language)
		result.NewState = models.StateCollectingPhone
		result.ShouldAskPhone = true
	}

	s.saveConversationContext(conversation, convContext, result.NewState)
	return result, nil
}

// handlePhone handles phone number collection
func (s *AutoOrderService) handlePhone(
	ctx context.Context,
	conversation *models.Conversation,
	message string,
	convContext *models.ConversationContext,
	result *AutoOrderResult,
) (*AutoOrderResult, error) {
	if s.IsCancellation(message, result.Language) {
		convContext.ClearPendingOrder()
		result.ResponseMessage = s.getMessage("order_cancelled", result.Language)
		result.NewState = models.StateNew
		s.saveConversationContext(conversation, convContext, result.NewState)
		return result, nil
	}

	// Extract phone number
	phone := s.ExtractPhoneNumber(message)
	if phone == "" {
		result.ResponseMessage = s.getMessage("invalid_phone", result.Language)
		return result, nil
	}

	if convContext.PendingOrder != nil {
		convContext.PendingOrder.CustomerPhone = &phone
		convContext.PendingOrder.HasPhone = true
	}

	// Also save to conversation
	conversation.CustomerPhone = &phone

	// Ask for payment method
	result.ResponseMessage = s.getMessage("ask_payment_method", result.Language)
	result.NewState = models.StateCollectingPayment
	result.ShouldAskPayment = true

	s.saveConversationContext(conversation, convContext, result.NewState)
	return result, nil
}

// handlePaymentMethod handles payment method selection and creates the order
func (s *AutoOrderService) handlePaymentMethod(
	ctx context.Context,
	conversation *models.Conversation,
	message string,
	convContext *models.ConversationContext,
	result *AutoOrderResult,
) (*AutoOrderResult, error) {
	if s.IsCancellation(message, result.Language) {
		convContext.ClearPendingOrder()
		result.ResponseMessage = s.getMessage("order_cancelled", result.Language)
		result.NewState = models.StateNew
		s.saveConversationContext(conversation, convContext, result.NewState)
		return result, nil
	}

	// Detect payment method
	paymentMethod := s.DetectPaymentMethod(message)
	if paymentMethod == "" {
		// Default to COD if can't detect
		paymentMethod = "cod"
	}

	if convContext.PendingOrder != nil {
		convContext.PendingOrder.PaymentMethod = paymentMethod
		convContext.PendingOrder.HasPaymentMethod = true
	}

	// Now create the order!
	order, err := s.CreateOrder(ctx, conversation, convContext)
	if err != nil {
		log.Printf("🔴 [AUTO-ORDER] Failed to create order: %v", err)
		result.ResponseMessage = s.getMessage("order_failed", result.Language)
		return result, err
	}

	result.Order = order
	result.OrderCreated = true
	result.NewState = models.StateOrderCreated

	// Build success message
	result.ResponseMessage = s.buildOrderSuccessMessage(order, paymentMethod, result.Language)

	// Link order to conversation
	conversation.OrderID = &order.ID
	conversation.ConvertedToOrder = true

	// Clear pending order
	convContext.ClearPendingOrder()
	s.saveConversationContext(conversation, convContext, result.NewState)

	return result, nil
}

// CreateOrder creates an order from the pending order in conversation
func (s *AutoOrderService) CreateOrder(
	ctx context.Context,
	conversation *models.Conversation,
	convContext *models.ConversationContext,
) (*models.Order, error) {
	if convContext.PendingOrder == nil || len(convContext.PendingOrder.Items) == 0 {
		return nil, fmt.Errorf("no pending order items")
	}

	pending := convContext.PendingOrder

	// Start transaction
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Create order
	order := &models.Order{
		BrandID:         conversation.BrandID,
		ConversationID:  &conversation.ID,
		CustomerName:    conversation.CustomerName,
		CustomerPhone:   pending.CustomerPhone,
		CustomerAddress: pending.CustomerAddress,
		Platform:        string(conversation.Platform),
		Source:          "auto_chat", // Auto-created from chat
		IsAutoOrder:     true,
		Status:          models.OrderStatusPending,
		PaymentMethod:   pending.PaymentMethod,
		Currency:        pending.Currency,
		SubtotalAmount:  pending.TotalAmount,
		TotalAmount:     pending.TotalAmount, // No fees for now
	}

	if err := tx.Create(order).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	// Create order items and reduce stock
	for _, item := range pending.Items {
		orderItem := &models.OrderItem{
			OrderID:     order.ID,
			ProductID:   &item.ProductID,
			ProductName: item.ProductName,
			ProductSKU:  &item.ProductCode,
			Quantity:    item.Quantity,
			UnitPrice:   item.UnitPrice,
			TotalPrice:  item.TotalPrice,
		}

		if err := tx.Create(orderItem).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("failed to create order item: %w", err)
		}

		// Reduce stock
		var product models.Product
		if err := tx.First(&product, item.ProductID).Error; err == nil {
			if err := product.ReduceStock(tx, item.Quantity); err != nil {
				log.Printf("⚠️ [AUTO-ORDER] Failed to reduce stock for %s: %v", item.ProductCode, err)
				// Don't fail the order, just log
			}
		}
	}

	// Create order status history
	history := &models.OrderStatusHistory{
		OrderID:   order.ID,
		Status:    models.OrderStatusPending,
		Note:      "Order created automatically from chat",
		ChangedBy: "system",
	}
	tx.Create(history)

	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("failed to commit order: %w", err)
	}

	log.Printf("✅ [AUTO-ORDER] Order created: %s (conversation: %s)", order.OrderNumber, conversation.ID)

	return order, nil
}

// saveConversationContext saves the conversation context and state
func (s *AutoOrderService) saveConversationContext(
	conversation *models.Conversation,
	convContext *models.ConversationContext,
	newState models.ConversationState,
) {
	contextBytes, _ := json.Marshal(convContext)
	conversation.Context = contextBytes
	conversation.State = newState

	s.db.Model(conversation).Updates(map[string]interface{}{
		"context": contextBytes,
		"state":   newState,
	})
}

// getMessage returns a localized message
func (s *AutoOrderService) getMessage(key, language string) string {
	messages := map[string]map[string]string{
		"order_cancelled": {
			"lo": "ຍົກເລີກການສັ່ງຊື້ແລ້ວ ✖️ ຖ້າຕ້ອງການສັ່ງໃໝ່ ກະລຸນາພິມລະຫັດສິນຄ້າ",
			"th": "ยกเลิกการสั่งซื้อแล้ว ✖️ หากต้องการสั่งใหม่ กรุณาพิมพ์รหัสสินค้า",
			"en": "Order cancelled ✖️ If you want to order again, please type the product code",
		},
		"ask_address": {
			"lo": "📍 ກະລຸນາສົ່ງທີ່ຢູ່ຈັດສົ່ງ\n(ບ້ານ, ເມືອງ, ແຂວງ)",
			"th": "📍 กรุณาส่งที่อยู่จัดส่ง\n(บ้าน, ตำบล, อำเภอ, จังหวัด)",
			"en": "📍 Please send your delivery address",
		},
		"ask_phone": {
			"lo": "📱 ກະລຸນາສົ່ງເບີໂທລະສັບ",
			"th": "📱 กรุณาส่งเบอร์โทรศัพท์",
			"en": "📱 Please send your phone number",
		},
		"ask_payment_method": {
			"lo": "💳 ເລືອກວິທີຊຳລະເງິນ:\n- ພິມ 'COD' = ເກັບເງິນປາຍທາງ\n- ພິມ 'QR' = ໂອນເງິນ/ສະແກນ QR",
			"th": "💳 เลือกวิธีชำระเงิน:\n- พิมพ์ 'COD' = เก็บเงินปลายทาง\n- พิมพ์ 'QR' = โอนเงิน/สแกน QR",
			"en": "💳 Choose payment method:\n- Type 'COD' for Cash on Delivery\n- Type 'QR' for Bank Transfer/QR",
		},
		"ask_confirm_again": {
			"lo": "ກະລຸນາພິມ 'ຖືກ' ເພື່ອຢືນຢັນ ຫຼື 'ບໍ່' ເພື່ອຍົກເລີກ",
			"th": "กรุณาพิมพ์ 'ใช่' เพื่อยืนยัน หรือ 'ไม่' เพื่อยกเลิก",
			"en": "Please type 'yes' to confirm or 'no' to cancel",
		},
		"address_too_short": {
			"lo": "ທີ່ຢູ່ສັ້ນເກີນໄປ ກະລຸນາລະບຸໃຫ້ລະອຽດກວ່ານີ້",
			"th": "ที่อยู่สั้นเกินไป กรุณาระบุให้ละเอียดกว่านี้",
			"en": "Address is too short. Please provide more details",
		},
		"invalid_phone": {
			"lo": "ເບີໂທບໍ່ຖືກຕ້ອງ ກະລຸນາພິມເບີໂທໃໝ່",
			"th": "เบอร์โทรไม่ถูกต้อง กรุณาพิมพ์เบอร์โทรใหม่",
			"en": "Invalid phone number. Please try again",
		},
		"order_failed": {
			"lo": "ຂໍອະໄພ ເກີດຂໍ້ຜິດພາດໃນການສ້າງອໍເດີ ກະລຸນາລອງໃໝ່",
			"th": "ขออภัย เกิดข้อผิดพลาดในการสร้างออเดอร์ กรุณาลองใหม่",
			"en": "Sorry, there was an error creating your order. Please try again",
		},
	}

	if msgMap, ok := messages[key]; ok {
		if msg, ok := msgMap[language]; ok {
			return msg
		}
		return msgMap["en"]
	}
	return key
}

// buildUnmatchedCodesMessage builds a message for unmatched product codes
func (s *AutoOrderService) buildUnmatchedCodesMessage(codes []string, language string) string {
	codeStr := strings.Join(codes, ", ")

	messages := map[string]string{
		"lo": fmt.Sprintf("❌ ບໍ່ພົບສິນຄ້າລະຫັດ: %s\nກະລຸນາກວດສອບລະຫັດໃຫ້ຖືກຕ້ອງ", codeStr),
		"th": fmt.Sprintf("❌ ไม่พบสินค้ารหัส: %s\nกรุณาตรวจสอบรหัสให้ถูกต้อง", codeStr),
		"en": fmt.Sprintf("❌ Product codes not found: %s\nPlease check the codes", codeStr),
	}

	if msg, ok := messages[language]; ok {
		return msg
	}
	return messages["en"]
}

// buildOrderConfirmationMessage builds the order confirmation message
func (s *AutoOrderService) buildOrderConfirmationMessage(pending *models.PendingOrderContext, language string) string {
	if pending == nil || len(pending.Items) == 0 {
		return ""
	}

	var sb strings.Builder

	// Header
	headers := map[string]string{
		"lo": "🛒 ກະລຸນາຢືນຢັນອໍເດີ:\n",
		"th": "🛒 กรุณายืนยันออเดอร์:\n",
		"en": "🛒 Please confirm your order:\n",
	}
	sb.WriteString(headers[language])
	if sb.Len() == 0 {
		sb.WriteString(headers["en"])
	}

	// Items
	sb.WriteString("━━━━━━━━━━━━━━━\n")
	for _, item := range pending.Items {
		sb.WriteString(fmt.Sprintf("• %s x%d = %s\n",
			item.ProductName,
			item.Quantity,
			formatPrice(item.TotalPrice, item.Currency),
		))
	}
	sb.WriteString("━━━━━━━━━━━━━━━\n")

	// Total
	totals := map[string]string{
		"lo": fmt.Sprintf("💰 ລວມ: %s\n", formatPrice(pending.TotalAmount, pending.Currency)),
		"th": fmt.Sprintf("💰 รวม: %s\n", formatPrice(pending.TotalAmount, pending.Currency)),
		"en": fmt.Sprintf("💰 Total: %s\n", formatPrice(pending.TotalAmount, pending.Currency)),
	}
	sb.WriteString(totals[language])

	// Confirmation prompt
	prompts := map[string]string{
		"lo": "\n✅ ພິມ 'ຖືກ' ເພື່ອຢືນຢັນ\n❌ ພິມ 'ບໍ່' ເພື່ອຍົກເລີກ",
		"th": "\n✅ พิมพ์ 'ใช่' เพื่อยืนยัน\n❌ พิมพ์ 'ไม่' เพื่อยกเลิก",
		"en": "\n✅ Type 'yes' to confirm\n❌ Type 'no' to cancel",
	}
	sb.WriteString(prompts[language])

	return sb.String()
}

// buildOrderSuccessMessage builds the order success message
func (s *AutoOrderService) buildOrderSuccessMessage(order *models.Order, paymentMethod, language string) string {
	var sb strings.Builder

	headers := map[string]string{
		"lo": fmt.Sprintf("✅ ສັ່ງຊື້ສຳເລັດ!\n📋 ເລກອໍເດີ: %s\n", order.OrderNumber),
		"th": fmt.Sprintf("✅ สั่งซื้อสำเร็จ!\n📋 เลขออเดอร์: %s\n", order.OrderNumber),
		"en": fmt.Sprintf("✅ Order placed successfully!\n📋 Order number: %s\n", order.OrderNumber),
	}
	sb.WriteString(headers[language])

	// Total
	totals := map[string]string{
		"lo": fmt.Sprintf("💰 ລວມ: %s\n", formatPrice(order.TotalAmount, order.Currency)),
		"th": fmt.Sprintf("💰 รวม: %s\n", formatPrice(order.TotalAmount, order.Currency)),
		"en": fmt.Sprintf("💰 Total: %s\n", formatPrice(order.TotalAmount, order.Currency)),
	}
	sb.WriteString(totals[language])

	// Payment info
	if paymentMethod == "cod" {
		codMsgs := map[string]string{
			"lo": "💵 ຊຳລະເງິນ: ເກັບເງິນປາຍທາງ\n",
			"th": "💵 ชำระเงิน: เก็บเงินปลายทาง\n",
			"en": "💵 Payment: Cash on Delivery\n",
		}
		sb.WriteString(codMsgs[language])
	} else {
		qrMsgs := map[string]string{
			"lo": "💳 ຊຳລະເງິນ: ໂອນເງິນ/QR (ຈະສົ່ງລິ້ງຊຳລະເງິນໃຫ້)\n",
			"th": "💳 ชำระเงิน: โอนเงิน/QR (จะส่งลิงก์ชำระเงินให้)\n",
			"en": "💳 Payment: Bank Transfer/QR (payment link will be sent)\n",
		}
		sb.WriteString(qrMsgs[language])
	}

	// Delivery estimate
	deliveryMsgs := map[string]string{
		"lo": "🚚 ຈັດສົ່ງພາຍໃນ 1-3 ມື້\n\nຂອບໃຈທີ່ສັ່ງຊື້! 🙏",
		"th": "🚚 จัดส่งภายใน 1-3 วัน\n\nขอบคุณที่สั่งซื้อ! 🙏",
		"en": "🚚 Delivery within 1-3 days\n\nThank you for your order! 🙏",
	}
	sb.WriteString(deliveryMsgs[language])

	return sb.String()
}

// formatPrice formats a price with currency symbol
func formatPrice(amount float64, currency string) string {
	switch currency {
	case "LAK":
		return fmt.Sprintf("₭%.0f", amount)
	case "THB":
		return fmt.Sprintf("฿%.2f", amount)
	case "USD":
		return fmt.Sprintf("$%.2f", amount)
	default:
		return fmt.Sprintf("%s %.2f", currency, amount)
	}
}

// GetBrandOwnerID gets the owner user ID for a brand
func (s *AutoOrderService) GetBrandOwnerID(brandID uuid.UUID) (uuid.UUID, error) {
	var brand models.BrandProfile
	if err := s.db.Select("user_id").First(&brand, brandID).Error; err != nil {
		return uuid.Nil, err
	}
	return brand.UserID, nil
}
