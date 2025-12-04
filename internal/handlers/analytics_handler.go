package handlers

import (
	"log"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/database"
	"github.com/digital-artisan/auto-brand-api/internal/middleware"
	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/gofiber/fiber/v2"
)

// AnalyticsHandler handles analytics-related operations
type AnalyticsHandler struct{}

// NewAnalyticsHandler creates a new analytics handler
func NewAnalyticsHandler() *AnalyticsHandler {
	return &AnalyticsHandler{}
}

// ========================================
// Response Types
// ========================================

// OverviewAnalytics provides a dashboard summary
type OverviewAnalytics struct {
	// Orders
	TotalOrders     int64 `json:"total_orders"`
	TodayOrders     int64 `json:"today_orders"`
	PendingOrders   int64 `json:"pending_orders"`
	CompletedOrders int64 `json:"completed_orders"`

	// Revenue
	TotalRevenue float64 `json:"total_revenue"`
	TodayRevenue float64 `json:"today_revenue"`
	MonthRevenue float64 `json:"month_revenue"`
	Currency     string  `json:"currency"`

	// Conversations
	TotalConversations  int64 `json:"total_conversations"`
	ActiveConversations int64 `json:"active_conversations"`
	TodayConversations  int64 `json:"today_conversations"`
	TotalMessages       int64 `json:"total_messages"`

	// Content
	TotalPosts    int64 `json:"total_posts"`
	DraftPosts    int64 `json:"draft_posts"`
	ApprovedPosts int64 `json:"approved_posts"`
	PostedPosts   int64 `json:"posted_posts"`
	TotalPlans    int64 `json:"total_plans"`

	// Products
	TotalProducts  int64 `json:"total_products"`
	ActiveProducts int64 `json:"active_products"`

	// Period
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	GeneratedAt time.Time `json:"generated_at"`
}

// ConversationAnalytics provides conversation metrics
type ConversationAnalytics struct {
	// Summary
	TotalConversations  int64 `json:"total_conversations"`
	ActiveConversations int64 `json:"active_conversations"` // Messages in last 24h
	NewConversations    int64 `json:"new_conversations"`    // Created in period

	// Messages
	TotalMessages      int64   `json:"total_messages"`
	CustomerMessages   int64   `json:"customer_messages"`
	AIMessages         int64   `json:"ai_messages"`
	AvgMessagesPerConv float64 `json:"avg_messages_per_conversation"`

	// Language Distribution
	LanguageDistribution map[string]int64 `json:"language_distribution"`

	// State Distribution
	StateDistribution map[string]int64 `json:"state_distribution"`

	// Platform Distribution
	PlatformDistribution map[string]int64 `json:"platform_distribution"`

	// Time Series (last 7 days)
	DailyConversations []DailyMetric `json:"daily_conversations"`
	DailyMessages      []DailyMetric `json:"daily_messages"`

	// Period
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	GeneratedAt time.Time `json:"generated_at"`
}

// PaymentAnalytics provides payment/revenue metrics
type PaymentAnalytics struct {
	// Revenue Summary
	TotalRevenue float64 `json:"total_revenue"`
	TodayRevenue float64 `json:"today_revenue"`
	WeekRevenue  float64 `json:"week_revenue"`
	MonthRevenue float64 `json:"month_revenue"`
	Currency     string  `json:"currency"`

	// Transaction Stats
	TotalTransactions  int64   `json:"total_transactions"`
	SuccessfulPayments int64   `json:"successful_payments"`
	FailedPayments     int64   `json:"failed_payments"`
	PendingPayments    int64   `json:"pending_payments"`
	RefundedPayments   int64   `json:"refunded_payments"`
	SuccessRate        float64 `json:"success_rate"` // Percentage

	// Amounts
	AvgOrderValue float64 `json:"avg_order_value"`
	TotalRefunded float64 `json:"total_refunded"`
	TotalFees     float64 `json:"total_fees"`

	// Provider Distribution
	ProviderDistribution map[string]int64 `json:"provider_distribution"`

	// Status Distribution
	StatusDistribution map[string]int64 `json:"status_distribution"`

	// Time Series (last 7 days)
	DailyRevenue      []DailyRevenueMetric `json:"daily_revenue"`
	DailyTransactions []DailyMetric        `json:"daily_transactions"`

	// Period
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	GeneratedAt time.Time `json:"generated_at"`
}

// ContentAnalytics provides content performance metrics
type ContentAnalytics struct {
	// Posts Summary
	TotalPosts    int64 `json:"total_posts"`
	DraftPosts    int64 `json:"draft_posts"`
	ApprovedPosts int64 `json:"approved_posts"`
	PostedPosts   int64 `json:"posted_posts"`
	FailedPosts   int64 `json:"failed_posts"`
	PausedPosts   int64 `json:"paused_posts"`

	// Content Plans
	TotalPlans      int64 `json:"total_plans"`
	CompletedPlans  int64 `json:"completed_plans"`
	GeneratingPlans int64 `json:"generating_plans"`
	QueuedPlans     int64 `json:"queued_plans"`
	FailedPlans     int64 `json:"failed_plans"`

	// AI Generated
	AIGeneratedPosts int64   `json:"ai_generated_posts"`
	ManualPosts      int64   `json:"manual_posts"`
	AIPercentage     float64 `json:"ai_percentage"`

	// Platform Distribution
	PlatformDistribution map[string]int64 `json:"platform_distribution"`

	// Theme Distribution (for AI posts)
	ThemeDistribution map[string]int64 `json:"theme_distribution"`

	// Status Distribution
	StatusDistribution map[string]int64 `json:"status_distribution"`

	// Time Series (last 7 days)
	DailyPosts []DailyMetric `json:"daily_posts"`

	// Period
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	GeneratedAt time.Time `json:"generated_at"`
}

// DailyMetric represents a daily count metric
type DailyMetric struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// DailyRevenueMetric represents daily revenue
type DailyRevenueMetric struct {
	Date    string  `json:"date"`
	Revenue float64 `json:"revenue"`
	Count   int64   `json:"count"`
}

// ========================================
// Endpoints
// ========================================

// GetOverview returns dashboard overview analytics
func (h *AnalyticsHandler) GetOverview(c *fiber.Ctx) error {
	log.Printf("🔵 [ANALYTICS] GetOverview - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID format",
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

	now := time.Now().UTC()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	analytics := OverviewAnalytics{
		Currency:    "LAK",
		PeriodStart: monthStart,
		PeriodEnd:   now,
		GeneratedAt: now,
	}

	// Orders
	db.Model(&models.Order{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalOrders)
	db.Model(&models.Order{}).Where("brand_id = ? AND created_at >= ?", brandUUID, todayStart).Count(&analytics.TodayOrders)
	db.Model(&models.Order{}).Where("brand_id = ? AND status = ?", brandUUID, "pending").Count(&analytics.PendingOrders)
	db.Model(&models.Order{}).Where("brand_id = ? AND status = ?", brandUUID, "delivered").Count(&analytics.CompletedOrders)

	// Revenue
	var totalRevenue, todayRevenue, monthRevenue float64
	db.Model(&models.Order{}).Where("brand_id = ? AND status IN ?", brandUUID, []string{"paid", "delivered"}).
		Select("COALESCE(SUM(total), 0)").Row().Scan(&totalRevenue)
	db.Model(&models.Order{}).Where("brand_id = ? AND status IN ? AND created_at >= ?", brandUUID, []string{"paid", "delivered"}, todayStart).
		Select("COALESCE(SUM(total), 0)").Row().Scan(&todayRevenue)
	db.Model(&models.Order{}).Where("brand_id = ? AND status IN ? AND created_at >= ?", brandUUID, []string{"paid", "delivered"}, monthStart).
		Select("COALESCE(SUM(total), 0)").Row().Scan(&monthRevenue)
	analytics.TotalRevenue = totalRevenue
	analytics.TodayRevenue = todayRevenue
	analytics.MonthRevenue = monthRevenue

	// Conversations
	db.Model(&models.Conversation{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalConversations)
	db.Model(&models.Conversation{}).Where("brand_id = ? AND last_message_at >= ?", brandUUID, todayStart.Add(-24*time.Hour)).Count(&analytics.ActiveConversations)
	db.Model(&models.Conversation{}).Where("brand_id = ? AND created_at >= ?", brandUUID, todayStart).Count(&analytics.TodayConversations)
	db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversation_messages.conversation_id = conversations.id").
		Where("conversations.brand_id = ?", brandUUID).Count(&analytics.TotalMessages)

	// Content
	db.Model(&models.Post{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "draft").Count(&analytics.DraftPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "approved").Count(&analytics.ApprovedPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "posted").Count(&analytics.PostedPosts)
	db.Model(&models.ContentPlan{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalPlans)

	// Products
	db.Model(&models.Product{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalProducts)
	db.Model(&models.Product{}).Where("brand_id = ? AND status = ?", brandUUID, "active").Count(&analytics.ActiveProducts)

	log.Printf("✅ [ANALYTICS] Overview generated for brand %s", brandUUID)
	return c.Status(fiber.StatusOK).JSON(analytics)
}

// GetConversationAnalytics returns conversation metrics
func (h *AnalyticsHandler) GetConversationAnalytics(c *fiber.Ctx) error {
	log.Printf("🔵 [ANALYTICS] GetConversationAnalytics - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID format",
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

	now := time.Now().UTC()
	weekAgo := now.AddDate(0, 0, -7)
	dayAgo := now.Add(-24 * time.Hour)

	analytics := ConversationAnalytics{
		LanguageDistribution: make(map[string]int64),
		StateDistribution:    make(map[string]int64),
		PlatformDistribution: make(map[string]int64),
		DailyConversations:   []DailyMetric{},
		DailyMessages:        []DailyMetric{},
		PeriodStart:          weekAgo,
		PeriodEnd:            now,
		GeneratedAt:          now,
	}

	// Summary counts
	db.Model(&models.Conversation{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalConversations)
	db.Model(&models.Conversation{}).Where("brand_id = ? AND last_message_at >= ?", brandUUID, dayAgo).Count(&analytics.ActiveConversations)
	db.Model(&models.Conversation{}).Where("brand_id = ? AND created_at >= ?", brandUUID, weekAgo).Count(&analytics.NewConversations)

	// Message counts
	db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversation_messages.conversation_id = conversations.id").
		Where("conversations.brand_id = ?", brandUUID).Count(&analytics.TotalMessages)
	db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversation_messages.conversation_id = conversations.id").
		Where("conversations.brand_id = ? AND conversation_messages.sender = ?", brandUUID, "customer").Count(&analytics.CustomerMessages)
	db.Model(&models.ConversationMessage{}).
		Joins("JOIN conversations ON conversation_messages.conversation_id = conversations.id").
		Where("conversations.brand_id = ? AND conversation_messages.sender = ?", brandUUID, "ai").Count(&analytics.AIMessages)

	if analytics.TotalConversations > 0 {
		analytics.AvgMessagesPerConv = float64(analytics.TotalMessages) / float64(analytics.TotalConversations)
	}

	// Language distribution
	type LangCount struct {
		Language string
		Count    int64
	}
	var langCounts []LangCount
	db.Model(&models.Conversation{}).
		Select("detected_language as language, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("detected_language").
		Scan(&langCounts)
	for _, lc := range langCounts {
		if lc.Language != "" {
			analytics.LanguageDistribution[lc.Language] = lc.Count
		}
	}

	// State distribution
	type StateCount struct {
		State string
		Count int64
	}
	var stateCounts []StateCount
	db.Model(&models.Conversation{}).
		Select("state, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("state").
		Scan(&stateCounts)
	for _, sc := range stateCounts {
		analytics.StateDistribution[sc.State] = sc.Count
	}

	// Platform distribution
	type PlatformCount struct {
		Platform string
		Count    int64
	}
	var platformCounts []PlatformCount
	db.Model(&models.Conversation{}).
		Select("platform, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("platform").
		Scan(&platformCounts)
	for _, pc := range platformCounts {
		analytics.PlatformDistribution[pc.Platform] = pc.Count
	}

	// Daily conversations (last 7 days)
	for i := 6; i >= 0; i-- {
		date := now.AddDate(0, 0, -i)
		dayStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		dayEnd := dayStart.Add(24 * time.Hour)

		var count int64
		db.Model(&models.Conversation{}).
			Where("brand_id = ? AND created_at >= ? AND created_at < ?", brandUUID, dayStart, dayEnd).
			Count(&count)
		analytics.DailyConversations = append(analytics.DailyConversations, DailyMetric{
			Date:  dayStart.Format("2006-01-02"),
			Count: count,
		})

		var msgCount int64
		db.Model(&models.ConversationMessage{}).
			Joins("JOIN conversations ON conversation_messages.conversation_id = conversations.id").
			Where("conversations.brand_id = ? AND conversation_messages.created_at >= ? AND conversation_messages.created_at < ?", brandUUID, dayStart, dayEnd).
			Count(&msgCount)
		analytics.DailyMessages = append(analytics.DailyMessages, DailyMetric{
			Date:  dayStart.Format("2006-01-02"),
			Count: msgCount,
		})
	}

	log.Printf("✅ [ANALYTICS] Conversation analytics generated for brand %s", brandUUID)
	return c.Status(fiber.StatusOK).JSON(analytics)
}

// GetPaymentAnalytics returns payment/revenue metrics
func (h *AnalyticsHandler) GetPaymentAnalytics(c *fiber.Ctx) error {
	log.Printf("🔵 [ANALYTICS] GetPaymentAnalytics - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID format",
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

	now := time.Now().UTC()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	weekAgo := now.AddDate(0, 0, -7)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	analytics := PaymentAnalytics{
		Currency:             "LAK",
		ProviderDistribution: make(map[string]int64),
		StatusDistribution:   make(map[string]int64),
		DailyRevenue:         []DailyRevenueMetric{},
		DailyTransactions:    []DailyMetric{},
		PeriodStart:          weekAgo,
		PeriodEnd:            now,
		GeneratedAt:          now,
	}

	// Revenue summary
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ?", brandUUID, "paid").
		Select("COALESCE(SUM(amount), 0)").Row().Scan(&analytics.TotalRevenue)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ? AND paid_at >= ?", brandUUID, "paid", todayStart).
		Select("COALESCE(SUM(amount), 0)").Row().Scan(&analytics.TodayRevenue)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ? AND paid_at >= ?", brandUUID, "paid", weekAgo).
		Select("COALESCE(SUM(amount), 0)").Row().Scan(&analytics.WeekRevenue)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ? AND paid_at >= ?", brandUUID, "paid", monthStart).
		Select("COALESCE(SUM(amount), 0)").Row().Scan(&analytics.MonthRevenue)

	// Transaction counts
	db.Model(&models.PaymentTx{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalTransactions)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ?", brandUUID, "paid").Count(&analytics.SuccessfulPayments)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ?", brandUUID, "failed").Count(&analytics.FailedPayments)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ?", brandUUID, "pending").Count(&analytics.PendingPayments)
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status IN ?", brandUUID, []string{"refunded", "partial"}).Count(&analytics.RefundedPayments)

	// Success rate
	totalAttempts := analytics.SuccessfulPayments + analytics.FailedPayments
	if totalAttempts > 0 {
		analytics.SuccessRate = float64(analytics.SuccessfulPayments) / float64(totalAttempts) * 100
	}

	// Average order value
	if analytics.SuccessfulPayments > 0 {
		analytics.AvgOrderValue = analytics.TotalRevenue / float64(analytics.SuccessfulPayments)
	}

	// Total refunded
	db.Model(&models.PaymentTx{}).Where("brand_id = ?", brandUUID).
		Select("COALESCE(SUM(refund_amount), 0)").Row().Scan(&analytics.TotalRefunded)

	// Total fees
	db.Model(&models.PaymentTx{}).Where("brand_id = ? AND status = ?", brandUUID, "paid").
		Select("COALESCE(SUM(fee), 0)").Row().Scan(&analytics.TotalFees)

	// Provider distribution
	type ProviderCount struct {
		Provider string
		Count    int64
	}
	var providerCounts []ProviderCount
	db.Model(&models.PaymentTx{}).
		Select("provider, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("provider").
		Scan(&providerCounts)
	for _, pc := range providerCounts {
		analytics.ProviderDistribution[pc.Provider] = pc.Count
	}

	// Status distribution
	type StatusCount struct {
		Status string
		Count  int64
	}
	var statusCounts []StatusCount
	db.Model(&models.PaymentTx{}).
		Select("status, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("status").
		Scan(&statusCounts)
	for _, sc := range statusCounts {
		analytics.StatusDistribution[sc.Status] = sc.Count
	}

	// Daily revenue (last 7 days)
	for i := 6; i >= 0; i-- {
		date := now.AddDate(0, 0, -i)
		dayStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		dayEnd := dayStart.Add(24 * time.Hour)

		var revenue float64
		var count int64
		db.Model(&models.PaymentTx{}).
			Where("brand_id = ? AND status = ? AND paid_at >= ? AND paid_at < ?", brandUUID, "paid", dayStart, dayEnd).
			Select("COALESCE(SUM(amount), 0)").Row().Scan(&revenue)
		db.Model(&models.PaymentTx{}).
			Where("brand_id = ? AND status = ? AND paid_at >= ? AND paid_at < ?", brandUUID, "paid", dayStart, dayEnd).
			Count(&count)

		analytics.DailyRevenue = append(analytics.DailyRevenue, DailyRevenueMetric{
			Date:    dayStart.Format("2006-01-02"),
			Revenue: revenue,
			Count:   count,
		})

		var txCount int64
		db.Model(&models.PaymentTx{}).
			Where("brand_id = ? AND created_at >= ? AND created_at < ?", brandUUID, dayStart, dayEnd).
			Count(&txCount)
		analytics.DailyTransactions = append(analytics.DailyTransactions, DailyMetric{
			Date:  dayStart.Format("2006-01-02"),
			Count: txCount,
		})
	}

	log.Printf("✅ [ANALYTICS] Payment analytics generated for brand %s", brandUUID)
	return c.Status(fiber.StatusOK).JSON(analytics)
}

// GetContentAnalytics returns content performance metrics
func (h *AnalyticsHandler) GetContentAnalytics(c *fiber.Ctx) error {
	log.Printf("🔵 [ANALYTICS] GetContentAnalytics - Request received")

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return err
	}

	brandIDParam := c.Params("id")
	brandUUID, err := ResolveBrandID(c, brandIDParam)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid brand ID format",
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

	now := time.Now().UTC()
	weekAgo := now.AddDate(0, 0, -7)

	analytics := ContentAnalytics{
		PlatformDistribution: make(map[string]int64),
		ThemeDistribution:    make(map[string]int64),
		StatusDistribution:   make(map[string]int64),
		DailyPosts:           []DailyMetric{},
		PeriodStart:          weekAgo,
		PeriodEnd:            now,
		GeneratedAt:          now,
	}

	// Post counts
	db.Model(&models.Post{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "draft").Count(&analytics.DraftPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "approved").Count(&analytics.ApprovedPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "posted").Count(&analytics.PostedPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "failed").Count(&analytics.FailedPosts)
	db.Model(&models.Post{}).Where("brand_id = ? AND status = ?", brandUUID, "paused").Count(&analytics.PausedPosts)

	// Content plans
	db.Model(&models.ContentPlan{}).Where("brand_id = ?", brandUUID).Count(&analytics.TotalPlans)
	db.Model(&models.ContentPlan{}).Where("brand_id = ? AND status = ?", brandUUID, "completed").Count(&analytics.CompletedPlans)
	db.Model(&models.ContentPlan{}).Where("brand_id = ? AND status = ?", brandUUID, "generating").Count(&analytics.GeneratingPlans)
	db.Model(&models.ContentPlan{}).Where("brand_id = ? AND status = ?", brandUUID, "queued").Count(&analytics.QueuedPlans)
	db.Model(&models.ContentPlan{}).Where("brand_id = ? AND status = ?", brandUUID, "failed").Count(&analytics.FailedPlans)

	// AI vs Manual posts
	db.Model(&models.Post{}).Where("brand_id = ? AND auto_generated = ?", brandUUID, true).Count(&analytics.AIGeneratedPosts)
	analytics.ManualPosts = analytics.TotalPosts - analytics.AIGeneratedPosts
	if analytics.TotalPosts > 0 {
		analytics.AIPercentage = float64(analytics.AIGeneratedPosts) / float64(analytics.TotalPosts) * 100
	}

	// Platform distribution
	type PlatformCount struct {
		Platform string
		Count    int64
	}
	var platformCounts []PlatformCount
	db.Model(&models.Post{}).
		Select("platform_target as platform, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("platform_target").
		Scan(&platformCounts)
	for _, pc := range platformCounts {
		if pc.Platform != "" {
			analytics.PlatformDistribution[pc.Platform] = pc.Count
		}
	}

	// Theme distribution
	type ThemeCount struct {
		Theme string
		Count int64
	}
	var themeCounts []ThemeCount
	db.Model(&models.Post{}).
		Select("theme, COUNT(*) as count").
		Where("brand_id = ? AND theme IS NOT NULL AND theme != ''", brandUUID).
		Group("theme").
		Scan(&themeCounts)
	for _, tc := range themeCounts {
		analytics.ThemeDistribution[tc.Theme] = tc.Count
	}

	// Status distribution
	type StatusCount struct {
		Status string
		Count  int64
	}
	var statusCounts []StatusCount
	db.Model(&models.Post{}).
		Select("status, COUNT(*) as count").
		Where("brand_id = ?", brandUUID).
		Group("status").
		Scan(&statusCounts)
	for _, sc := range statusCounts {
		analytics.StatusDistribution[sc.Status] = sc.Count
	}

	// Daily posts (last 7 days)
	for i := 6; i >= 0; i-- {
		date := now.AddDate(0, 0, -i)
		dayStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		dayEnd := dayStart.Add(24 * time.Hour)

		var count int64
		db.Model(&models.Post{}).
			Where("brand_id = ? AND created_at >= ? AND created_at < ?", brandUUID, dayStart, dayEnd).
			Count(&count)
		analytics.DailyPosts = append(analytics.DailyPosts, DailyMetric{
			Date:  dayStart.Format("2006-01-02"),
			Count: count,
		})
	}

	log.Printf("✅ [ANALYTICS] Content analytics generated for brand %s", brandUUID)
	return c.Status(fiber.StatusOK).JSON(analytics)
}

// Note: ResolveBrandID is defined in brand_handler.go and reused here
