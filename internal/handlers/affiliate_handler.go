package handlers

import (
	"fmt"
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// AffiliateHandler handles affiliate-related requests
type AffiliateHandler struct{}

// NewAffiliateHandler creates a new affiliate handler
func NewAffiliateHandler() *AffiliateHandler {
	return &AffiliateHandler{}
}

// ==================== AFFILIATE MANAGEMENT ====================

// ListAffiliates returns all affiliates for a brand
// GET /api/v1/brands/:brand_id/affiliates
func (h *AffiliateHandler) ListAffiliates(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] ListAffiliates - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get all affiliates
	var affiliates []models.Affiliate
	query := db.Where("brand_id = ?", brandID)

	// Filter by status
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	// Sorting
	sortBy := c.Query("sort_by", "created_at")
	order := c.Query("order", "desc")
	query = query.Order(sortBy + " " + order)

	if err := query.Find(&affiliates).Error; err != nil {
		log.Printf("🔴 [AFFILIATE] ListAffiliates - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch affiliates",
		})
	}

	log.Printf("✅ [AFFILIATE] ListAffiliates - Found %d affiliates for brand: %s", len(affiliates), brandID)

	return c.JSON(fiber.Map{
		"affiliates": affiliates,
		"count":      len(affiliates),
	})
}

// GetAffiliate returns a specific affiliate
// GET /api/v1/brands/:brand_id/affiliates/:id
func (h *AffiliateHandler) GetAffiliate(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] GetAffiliate - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	affiliateID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid affiliate_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get affiliate with statistics
	var affiliate models.Affiliate
	if err := db.Where("id = ? AND brand_id = ?", affiliateID, brandID).First(&affiliate).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Affiliate not found",
		})
	}

	// Get recent referrals
	var referrals []models.Referral
	db.Where("affiliate_id = ?", affiliateID).
		Order("created_at DESC").
		Limit(10).
		Find(&referrals)

	// Get recent commissions
	var commissions []models.CommissionTransaction
	db.Where("affiliate_id = ?", affiliateID).
		Order("created_at DESC").
		Limit(10).
		Find(&commissions)

	log.Printf("✅ [AFFILIATE] GetAffiliate - Found affiliate: %s", affiliate.Name)

	return c.JSON(fiber.Map{
		"affiliate":   affiliate,
		"referrals":   referrals,
		"commissions": commissions,
	})
}

// CreateAffiliate creates a new affiliate
// POST /api/v1/brands/:brand_id/affiliates
func (h *AffiliateHandler) CreateAffiliate(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] CreateAffiliate - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Parse request
	var req models.CreateAffiliateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Check if referral code already exists for this brand
	var existingAffiliate models.Affiliate
	if err := db.Where("brand_id = ? AND referral_code = ?", brandID, req.ReferralCode).
		First(&existingAffiliate).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "Referral code already exists for this brand",
		})
	}

	// Check if email already exists for this brand
	if err := db.Where("brand_id = ? AND email = ?", brandID, req.Email).
		First(&existingAffiliate).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "Email already registered as affiliate for this brand",
		})
	}

	// Set defaults
	if req.AttributionWindowDays == 0 {
		req.AttributionWindowDays = 30
	}
	if req.MinimumPayout == 0 {
		req.MinimumPayout = 50.00
	}
	if req.Tier == "" {
		req.Tier = models.AffiliateTierStandard
	}

	// Create affiliate
	affiliate := models.Affiliate{
		BrandID:               brandID,
		Email:                 req.Email,
		Name:                  req.Name,
		Phone:                 req.Phone,
		ReferralCode:          req.ReferralCode,
		CommissionRate:        req.CommissionRate,
		CommissionType:        req.CommissionType,
		Tier:                  req.Tier,
		Status:                models.AffiliateStatusActive, // Auto-approve (can change to pending if needed)
		ApprovedAt:            ptrTime(time.Now()),
		ApprovedBy:            &userID,
		AttributionWindowDays: req.AttributionWindowDays,
		MinimumPayout:         req.MinimumPayout,
		PaymentMethod:         req.PaymentMethod,
		PaymentInfo:           req.PaymentInfo,
		Notes:                 req.Notes,
	}

	if err := db.Create(&affiliate).Error; err != nil {
		log.Printf("🔴 [AFFILIATE] CreateAffiliate - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create affiliate",
		})
	}

	log.Printf("✅ [AFFILIATE] CreateAffiliate - Affiliate created: %s (%s)", affiliate.Name, affiliate.ID)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"affiliate": affiliate,
	})
}

// UpdateAffiliate updates an affiliate
// PUT /api/v1/brands/:brand_id/affiliates/:id
func (h *AffiliateHandler) UpdateAffiliate(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] UpdateAffiliate - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	affiliateID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid affiliate_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get existing affiliate
	var affiliate models.Affiliate
	if err := db.Where("id = ? AND brand_id = ?", affiliateID, brandID).First(&affiliate).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Affiliate not found",
		})
	}

	// Parse request
	var req models.UpdateAffiliateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Update fields if provided
	if req.Name != nil {
		affiliate.Name = *req.Name
	}
	if req.Phone != nil {
		affiliate.Phone = req.Phone
	}
	if req.CommissionRate != nil {
		affiliate.CommissionRate = *req.CommissionRate
	}
	if req.CommissionType != nil {
		affiliate.CommissionType = *req.CommissionType
	}
	if req.Tier != nil {
		affiliate.Tier = *req.Tier
	}
	if req.Status != nil {
		oldStatus := affiliate.Status
		affiliate.Status = *req.Status
		
		// If suspending, record timestamp and reason
		if *req.Status == models.AffiliateStatusSuspended && oldStatus != models.AffiliateStatusSuspended {
			now := time.Now()
			affiliate.SuspendedAt = &now
			affiliate.SuspensionReason = req.SuspensionReason
		}
	}
	if req.AttributionWindowDays != nil {
		affiliate.AttributionWindowDays = *req.AttributionWindowDays
	}
	if req.MinimumPayout != nil {
		affiliate.MinimumPayout = *req.MinimumPayout
	}
	if req.PaymentMethod != nil {
		affiliate.PaymentMethod = req.PaymentMethod
	}
	if req.PaymentInfo != nil {
		affiliate.PaymentInfo = req.PaymentInfo
	}
	if req.Notes != nil {
		affiliate.Notes = req.Notes
	}

	if err := db.Save(&affiliate).Error; err != nil {
		log.Printf("🔴 [AFFILIATE] UpdateAffiliate - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update affiliate",
		})
	}

	log.Printf("✅ [AFFILIATE] UpdateAffiliate - Affiliate updated: %s", affiliate.Name)

	return c.JSON(fiber.Map{
		"affiliate": affiliate,
	})
}

// DeleteAffiliate deletes an affiliate
// DELETE /api/v1/brands/:brand_id/affiliates/:id
func (h *AffiliateHandler) DeleteAffiliate(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] DeleteAffiliate - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	affiliateID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid affiliate_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get affiliate
	var affiliate models.Affiliate
	if err := db.Where("id = ? AND brand_id = ?", affiliateID, brandID).First(&affiliate).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Affiliate not found",
		})
	}

	// Check if affiliate has pending balance
	if affiliate.Balance > 0 || affiliate.PendingBalance > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot delete affiliate with pending balance. Please pay out first.",
		})
	}

	// Delete affiliate (cascade will handle related records)
	if err := db.Delete(&affiliate).Error; err != nil {
		log.Printf("🔴 [AFFILIATE] DeleteAffiliate - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete affiliate",
		})
	}

	log.Printf("✅ [AFFILIATE] DeleteAffiliate - Affiliate deleted: %s", affiliateID)

	return c.JSON(fiber.Map{
		"message": "Affiliate deleted successfully",
	})
}

// ==================== COMMISSION TRACKING ====================

// GetAffiliateCommissions returns commissions for an affiliate
// GET /api/v1/brands/:brand_id/affiliates/:id/commissions
func (h *AffiliateHandler) GetAffiliateCommissions(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] GetAffiliateCommissions - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	affiliateID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid affiliate_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Verify affiliate belongs to brand
	var affiliate models.Affiliate
	if err := db.Where("id = ? AND brand_id = ?", affiliateID, brandID).First(&affiliate).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Affiliate not found",
		})
	}

	// Get commissions
	var commissions []models.CommissionTransaction
	query := db.Where("affiliate_id = ?", affiliateID).
		Preload("Order").
		Preload("Referral")

	// Filter by status
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	// Filter by type
	if txType := c.Query("type"); txType != "" {
		query = query.Where("type = ?", txType)
	}

	query = query.Order("created_at DESC")

	if err := query.Find(&commissions).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch commissions",
		})
	}

	log.Printf("✅ [AFFILIATE] GetAffiliateCommissions - Found %d commissions", len(commissions))

	return c.JSON(fiber.Map{
		"affiliate":   affiliate,
		"commissions": commissions,
		"count":       len(commissions),
	})
}

// ApproveCommissions approves pending commissions
// POST /api/v1/brands/:brand_id/affiliates/:id/commissions/approve
func (h *AffiliateHandler) ApproveCommissions(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] ApproveCommissions - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	affiliateID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid affiliate_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get affiliate
	var affiliate models.Affiliate
	if err := db.Where("id = ? AND brand_id = ?", affiliateID, brandID).First(&affiliate).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Affiliate not found",
		})
	}

	// Parse request (optional: specific commission IDs)
	var req struct {
		CommissionIDs []uuid.UUID `json:"commission_ids"` // Optional: approve specific commissions
	}
	c.BodyParser(&req)

	// Start transaction
	tx := db.Begin()

	// Get pending commissions
	query := tx.Where("affiliate_id = ? AND status = ?", affiliateID, models.CommissionTransactionStatusPending)
	if len(req.CommissionIDs) > 0 {
		query = query.Where("id IN ?", req.CommissionIDs)
	}

	var commissions []models.CommissionTransaction
	if err := query.Find(&commissions).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch commissions",
		})
	}

	if len(commissions) == 0 {
		tx.Rollback()
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No pending commissions found",
		})
	}

	// Approve commissions
	now := time.Now()
	var totalApproved float64
	for _, comm := range commissions {
		comm.Status = models.CommissionTransactionStatusApproved
		comm.ApprovedAt = &now
		comm.ApprovedBy = &userID
		
		if err := tx.Save(&comm).Error; err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to approve commission",
			})
		}
		
		totalApproved += comm.Amount
	}

	// Update affiliate balance
	affiliate.Balance += totalApproved
	affiliate.PendingBalance -= totalApproved
	if err := tx.Save(&affiliate).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update affiliate balance",
		})
	}

	tx.Commit()

	log.Printf("✅ [AFFILIATE] ApproveCommissions - Approved %d commissions totaling %.2f", len(commissions), totalApproved)

	return c.JSON(fiber.Map{
		"message":        "Commissions approved successfully",
		"count":          len(commissions),
		"total_approved": totalApproved,
		"affiliate":      affiliate,
	})
}

// ==================== PAYOUT MANAGEMENT ====================

// RequestPayout creates a payout request
// POST /api/v1/brands/:brand_id/affiliates/:id/payouts
func (h *AffiliateHandler) RequestPayout(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] RequestPayout - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	affiliateID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid affiliate_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get affiliate
	var affiliate models.Affiliate
	if err := db.Where("id = ? AND brand_id = ?", affiliateID, brandID).First(&affiliate).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Affiliate not found",
		})
	}

	// Parse request
	var req models.RequestPayoutRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate payout amount
	if req.Amount > affiliate.Balance {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Payout amount exceeds available balance",
		})
	}

	if req.Amount < affiliate.MinimumPayout {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Payout amount below minimum payout threshold",
		})
	}

	// Generate payout number
	var count int64
	db.Model(&models.AffiliatePayout{}).
		Where("brand_id = ? AND EXTRACT(YEAR FROM created_at) = ?", brandID, time.Now().Year()).
		Count(&count)
	
	payoutNumber := time.Now().Format("PAY-2006-") + padLeft(int(count+1), 4)

	// Create payout request
	payout := models.AffiliatePayout{
		AffiliateID:  affiliateID,
		BrandID:      brandID,
		PayoutNumber: payoutNumber,
		Amount:       req.Amount,
		Currency:     "LAK",
		Status:       models.PayoutStatusPending,
		PaymentMethod: req.PaymentMethod,
		PaymentInfo:  req.PaymentInfo,
		Notes:        req.Notes,
	}

	if err := db.Create(&payout).Error; err != nil {
		log.Printf("🔴 [AFFILIATE] RequestPayout - Database error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create payout request",
		})
	}

	log.Printf("✅ [AFFILIATE] RequestPayout - Payout requested: %s (%.2f)", payout.PayoutNumber, payout.Amount)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"payout": payout,
	})
}

// ListPayouts returns payouts for a brand or affiliate
// GET /api/v1/brands/:brand_id/payouts
// GET /api/v1/brands/:brand_id/affiliates/:id/payouts
func (h *AffiliateHandler) ListPayouts(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] ListPayouts - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Build query
	query := db.Where("brand_id = ?", brandID).Preload("Affiliate")

	// Filter by affiliate if specified
	if affiliateIDStr := c.Params("id"); affiliateIDStr != "" {
		affiliateID, err := uuid.Parse(affiliateIDStr)
		if err == nil {
			query = query.Where("affiliate_id = ?", affiliateID)
		}
	}

	// Filter by status
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	query = query.Order("created_at DESC")

	var payouts []models.AffiliatePayout
	if err := query.Find(&payouts).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch payouts",
		})
	}

	log.Printf("✅ [AFFILIATE] ListPayouts - Found %d payouts", len(payouts))

	return c.JSON(fiber.Map{
		"payouts": payouts,
		"count":   len(payouts),
	})
}

// ApprovePayout approves a payout request
// POST /api/v1/brands/:brand_id/payouts/:payout_id/approve
func (h *AffiliateHandler) ApprovePayout(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] ApprovePayout - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	payoutID, err := uuid.Parse(c.Params("payout_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid payout_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Get payout
	var payout models.AffiliatePayout
	if err := db.Where("id = ? AND brand_id = ?", payoutID, brandID).
		Preload("Affiliate").
		First(&payout).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payout not found",
		})
	}

	if payout.Status != models.PayoutStatusPending {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Only pending payouts can be approved",
		})
	}

	// Parse request
	var req models.ApprovePayoutRequest
	c.BodyParser(&req)

	// Start transaction
	tx := db.Begin()

	// Update payout status
	now := time.Now()
	payout.Status = models.PayoutStatusCompleted
	payout.ApprovedAt = &now
	payout.ApprovedBy = &userID
	payout.CompletedAt = &now
	payout.PaymentReference = req.PaymentReference
	payout.PaymentProofURL = req.PaymentProofURL
	
	if req.Notes != nil {
		payout.Notes = req.Notes
	}

	if err := tx.Save(&payout).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to approve payout",
		})
	}

	// Update affiliate balance
	payout.Affiliate.Balance -= payout.Amount
	payout.Affiliate.TotalPaid += payout.Amount
	
	if err := tx.Save(payout.Affiliate).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update affiliate balance",
		})
	}

	// Mark related commissions as paid
	if err := tx.Model(&models.CommissionTransaction{}).
		Where("affiliate_id = ? AND status = ? AND created_at <= ?", 
			payout.AffiliateID, models.CommissionTransactionStatusApproved, payout.RequestedAt).
		Updates(map[string]interface{}{
			"status":   models.CommissionTransactionStatusPaid,
			"paid_at":  &now,
			"paid_by":  &userID,
		}).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update commission status",
		})
	}

	tx.Commit()

	log.Printf("✅ [AFFILIATE] ApprovePayout - Payout approved: %s (%.2f)", payout.PayoutNumber, payout.Amount)

	return c.JSON(fiber.Map{
		"payout":  payout,
		"message": "Payout approved and completed successfully",
	})
}

// ==================== STATISTICS & REPORTING ====================

// GetAffiliateStats returns statistics for a brand's affiliate program
// GET /api/v1/brands/:brand_id/affiliates/stats
func (h *AffiliateHandler) GetAffiliateStats(c *fiber.Ctx) error {
	log.Printf("🔵 [AFFILIATE] GetAffiliateStats - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandID, err := uuid.Parse(c.Params("brand_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand_id format",
		})
	}

	db := database.GetDB()

	// Verify brand belongs to user
	var brand models.BrandProfile
	if err := db.Where("id = ? AND user_id = ?", brandID, userID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Brand not found",
		})
	}

	// Calculate statistics
	type Stats struct {
		TotalAffiliates      int64   `json:"total_affiliates"`
		ActiveAffiliates     int64   `json:"active_affiliates"`
		TotalReferrals       int64   `json:"total_referrals"`
		TotalOrders          int64   `json:"total_orders"`
		TotalRevenue         float64 `json:"total_revenue"`
		TotalCommissionPaid  float64 `json:"total_commission_paid"`
		TotalCommissionPending float64 `json:"total_commission_pending"`
		AverageConversionRate float64 `json:"average_conversion_rate"`
	}

	var stats Stats

	// Count affiliates
	db.Model(&models.Affiliate{}).Where("brand_id = ?", brandID).Count(&stats.TotalAffiliates)
	db.Model(&models.Affiliate{}).Where("brand_id = ? AND status = ?", brandID, models.AffiliateStatusActive).Count(&stats.ActiveAffiliates)

	// Count referrals
	db.Model(&models.Referral{}).Where("brand_id = ?", brandID).Count(&stats.TotalReferrals)

	// Count orders from affiliates
	db.Model(&models.Order{}).Where("brand_id = ? AND affiliate_id IS NOT NULL", brandID).Count(&stats.TotalOrders)

	// Calculate revenue from affiliate orders
	db.Model(&models.Order{}).
		Select("COALESCE(SUM(total_amount), 0)").
		Where("brand_id = ? AND affiliate_id IS NOT NULL", brandID).
		Scan(&stats.TotalRevenue)

	// Calculate commission paid
	db.Model(&models.CommissionTransaction{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("brand_id = ? AND status = ?", brandID, models.CommissionTransactionStatusPaid).
		Scan(&stats.TotalCommissionPaid)

	// Calculate pending commission
	db.Model(&models.CommissionTransaction{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("brand_id = ? AND status IN (?)", brandID, []string{
			string(models.CommissionTransactionStatusPending),
			string(models.CommissionTransactionStatusApproved),
		}).
		Scan(&stats.TotalCommissionPending)

	// Average conversion rate
	db.Model(&models.Affiliate{}).
		Select("COALESCE(AVG(conversion_rate), 0)").
		Where("brand_id = ? AND status = ?", brandID, models.AffiliateStatusActive).
		Scan(&stats.AverageConversionRate)

	log.Printf("✅ [AFFILIATE] GetAffiliateStats - Stats calculated for brand: %s", brandID)

	return c.JSON(fiber.Map{
		"brand": brand,
		"stats": stats,
	})
}

// ==================== HELPER FUNCTIONS ====================

func ptrTime(t time.Time) *time.Time {
	return &t
}

func padLeft(num int, width int) string {
	return fmt.Sprintf("%0*d", width, num)
}

