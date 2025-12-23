-- =====================================================
-- Affiliate/Commission System Migration
-- Version: 2.0.0
-- Date: 2025-12-16
-- Description: Implements industry-standard affiliate/
--              referral program with commission tracking
-- =====================================================

-- =====================================================
-- PHASE 1: CREATE AFFILIATE TABLES
-- =====================================================

-- 1. AFFILIATES TABLE (Core affiliate management)
CREATE TABLE IF NOT EXISTS affiliates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL, -- Optional: if affiliate has account
    
    -- Affiliate Information
    email VARCHAR(255) NOT NULL,
    name VARCHAR(255) NOT NULL,
    phone VARCHAR(50),
    
    -- Referral Code (Unique per brand)
    referral_code VARCHAR(50) NOT NULL,
    referral_link TEXT, -- Full URL with tracking
    
    -- Commission Settings
    commission_rate DECIMAL(5, 2) NOT NULL DEFAULT 10.00, -- Percentage (10.00 = 10%)
    commission_type VARCHAR(20) NOT NULL DEFAULT 'percentage', -- 'percentage' or 'fixed'
    tier VARCHAR(20) DEFAULT 'standard', -- 'standard', 'silver', 'gold', 'platinum'
    
    -- Status & Approval
    status VARCHAR(30) NOT NULL DEFAULT 'pending', -- 'pending', 'active', 'suspended', 'rejected'
    approved_at TIMESTAMP,
    approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    suspended_at TIMESTAMP,
    suspension_reason TEXT,
    
    -- Financial Tracking
    total_earned DECIMAL(15, 2) DEFAULT 0.00, -- Lifetime earnings
    total_paid DECIMAL(15, 2) DEFAULT 0.00, -- Paid out
    balance DECIMAL(15, 2) DEFAULT 0.00, -- Current balance (earned - paid)
    pending_balance DECIMAL(15, 2) DEFAULT 0.00, -- Not yet approved
    
    -- Payout Settings
    minimum_payout DECIMAL(10, 2) DEFAULT 50.00, -- Minimum to withdraw
    payment_method VARCHAR(30), -- 'bank_transfer', 'bcel_onepay', 'qr_code', 'cash'
    payment_info JSONB, -- Bank details, QR code, etc.
    
    -- Performance Metrics
    total_clicks INT DEFAULT 0, -- Link clicks
    total_conversions INT DEFAULT 0, -- Successful orders
    total_orders INT DEFAULT 0, -- Total orders referred
    conversion_rate DECIMAL(5, 2) DEFAULT 0.00, -- Conversions / Clicks * 100
    
    -- Cookie/Tracking Settings
    attribution_window_days INT DEFAULT 30, -- Cookie duration (30 days)
    
    -- Notes & Metadata
    notes TEXT, -- Internal notes
    metadata JSONB DEFAULT '{}',
    
    -- Timestamps
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_sale_at TIMESTAMP, -- Last successful referral
    
    -- Constraints
    CONSTRAINT unique_brand_referral_code UNIQUE (brand_id, referral_code),
    CONSTRAINT unique_brand_email UNIQUE (brand_id, email),
    CONSTRAINT check_commission_rate CHECK (commission_rate >= 0 AND commission_rate <= 100),
    CONSTRAINT check_balances CHECK (
        total_earned >= 0 AND 
        total_paid >= 0 AND 
        balance >= 0 AND
        pending_balance >= 0
    ),
    CONSTRAINT check_affiliate_status CHECK (status IN ('pending', 'active', 'suspended', 'rejected'))
);

-- Indexes for affiliates
CREATE INDEX idx_affiliates_brand ON affiliates(brand_id);
CREATE INDEX idx_affiliates_user ON affiliates(user_id) WHERE user_id IS NOT NULL;
CREATE INDEX idx_affiliates_referral_code ON affiliates(referral_code);
CREATE INDEX idx_affiliates_status ON affiliates(status);
CREATE INDEX idx_affiliates_email ON affiliates(email);

-- =====================================================

-- 2. REFERRALS TABLE (Track who referred whom)
CREATE TABLE IF NOT EXISTS referrals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    affiliate_id UUID NOT NULL REFERENCES affiliates(id) ON DELETE CASCADE,
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    
    -- Customer Information
    customer_platform_id VARCHAR(255) NOT NULL, -- Facebook user ID
    customer_name VARCHAR(255),
    customer_phone VARCHAR(50),
    customer_email VARCHAR(255),
    
    -- Tracking Information
    referred_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    referral_source VARCHAR(50), -- 'facebook', 'instagram', 'tiktok', 'direct_link'
    click_id VARCHAR(100), -- Unique click identifier
    ip_address VARCHAR(45), -- For fraud prevention
    user_agent TEXT,
    
    -- Conversion Tracking
    first_order_id UUID REFERENCES orders(id) ON DELETE SET NULL,
    first_order_at TIMESTAMP,
    total_orders INT DEFAULT 0,
    total_order_value DECIMAL(15, 2) DEFAULT 0.00,
    total_commission_earned DECIMAL(15, 2) DEFAULT 0.00,
    
    -- Status
    status VARCHAR(30) DEFAULT 'pending', -- 'pending', 'converted', 'inactive'
    converted_at TIMESTAMP, -- When first order was placed
    
    -- Cookie Expiration
    cookie_expires_at TIMESTAMP, -- Attribution window
    
    -- Timestamps
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_order_at TIMESTAMP,
    
    -- Constraints
    CONSTRAINT unique_affiliate_customer UNIQUE (affiliate_id, customer_platform_id),
    CONSTRAINT check_referral_status CHECK (status IN ('pending', 'converted', 'inactive'))
);

-- Indexes for referrals
CREATE INDEX idx_referrals_affiliate ON referrals(affiliate_id);
CREATE INDEX idx_referrals_brand ON referrals(brand_id);
CREATE INDEX idx_referrals_customer ON referrals(customer_platform_id);
CREATE INDEX idx_referrals_status ON referrals(status);
CREATE INDEX idx_referrals_cookie_expires ON referrals(cookie_expires_at);

-- =====================================================

-- 3. COMMISSION_TRANSACTIONS TABLE (Audit trail)
CREATE TABLE IF NOT EXISTS commission_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    affiliate_id UUID NOT NULL REFERENCES affiliates(id) ON DELETE CASCADE,
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    referral_id UUID REFERENCES referrals(id) ON DELETE SET NULL,
    order_id UUID REFERENCES orders(id) ON DELETE SET NULL,
    
    -- Transaction Details
    type VARCHAR(30) NOT NULL, -- 'earned', 'approved', 'paid', 'refunded', 'clawed_back', 'adjusted'
    amount DECIMAL(15, 2) NOT NULL,
    
    -- Commission Calculation Details
    rate_applied DECIMAL(5, 2), -- What rate was used
    commission_type VARCHAR(20), -- 'percentage' or 'fixed'
    order_subtotal DECIMAL(15, 2), -- Order amount (for percentage calc)
    
    -- Status & Approval
    status VARCHAR(30) NOT NULL DEFAULT 'pending', -- 'pending', 'approved', 'paid', 'cancelled', 'clawed_back'
    approved_at TIMESTAMP,
    approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    paid_at TIMESTAMP,
    paid_by UUID REFERENCES users(id) ON DELETE SET NULL,
    cancelled_at TIMESTAMP,
    
    -- Payment Details
    payment_method VARCHAR(30), -- 'bank_transfer', 'bcel_onepay', 'qr_code', 'cash'
    payment_reference VARCHAR(255), -- Bank transfer reference, receipt number, etc.
    payment_proof_url VARCHAR(500), -- Receipt/proof image
    
    -- Notes
    notes TEXT,
    cancellation_reason TEXT,
    
    -- Timestamps
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT check_commission_type CHECK (type IN (
        'earned', 'approved', 'paid', 'refunded', 'clawed_back', 'adjusted'
    )),
    CONSTRAINT check_commission_status CHECK (status IN (
        'pending', 'approved', 'paid', 'cancelled', 'clawed_back'
    ))
);

-- Indexes for commission_transactions
CREATE INDEX idx_commission_affiliate ON commission_transactions(affiliate_id);
CREATE INDEX idx_commission_brand ON commission_transactions(brand_id);
CREATE INDEX idx_commission_order ON commission_transactions(order_id);
CREATE INDEX idx_commission_type ON commission_transactions(type);
CREATE INDEX idx_commission_status ON commission_transactions(status);
CREATE INDEX idx_commission_created_at ON commission_transactions(created_at DESC);

-- =====================================================

-- 4. AFFILIATE_CLICKS TABLE (Track link clicks)
CREATE TABLE IF NOT EXISTS affiliate_clicks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    affiliate_id UUID NOT NULL REFERENCES affiliates(id) ON DELETE CASCADE,
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    
    -- Click Details
    click_id VARCHAR(100) UNIQUE NOT NULL, -- Unique identifier
    referral_code VARCHAR(50) NOT NULL,
    
    -- Visitor Information
    ip_address VARCHAR(45),
    user_agent TEXT,
    referrer_url TEXT, -- Where they came from
    landing_page TEXT, -- Where they landed
    
    -- Device/Browser Info
    device_type VARCHAR(20), -- 'mobile', 'tablet', 'desktop'
    browser VARCHAR(50),
    os VARCHAR(50),
    country VARCHAR(2), -- ISO country code
    
    -- Conversion Tracking
    converted BOOLEAN DEFAULT false,
    conversion_id UUID REFERENCES referrals(id) ON DELETE SET NULL,
    converted_at TIMESTAMP,
    
    -- Timestamps
    clicked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT check_device_type CHECK (device_type IN ('mobile', 'tablet', 'desktop', 'unknown'))
);

-- Indexes for affiliate_clicks
CREATE INDEX idx_clicks_affiliate ON affiliate_clicks(affiliate_id);
CREATE INDEX idx_clicks_brand ON affiliate_clicks(brand_id);
CREATE INDEX idx_clicks_click_id ON affiliate_clicks(click_id);
CREATE INDEX idx_clicks_clicked_at ON affiliate_clicks(clicked_at DESC);
CREATE INDEX idx_clicks_converted ON affiliate_clicks(converted);

-- =====================================================

-- 5. AFFILIATE_PAYOUTS TABLE (Payout requests & history)
CREATE TABLE IF NOT EXISTS affiliate_payouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    affiliate_id UUID NOT NULL REFERENCES affiliates(id) ON DELETE CASCADE,
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    payout_number VARCHAR(50) UNIQUE NOT NULL, -- e.g., "PAY-2025-001"
    
    -- Payout Details
    amount DECIMAL(15, 2) NOT NULL,
    currency VARCHAR(10) DEFAULT 'LAK',
    
    -- Status & Workflow
    status VARCHAR(30) NOT NULL DEFAULT 'pending', -- 'pending', 'approved', 'processing', 'completed', 'rejected', 'cancelled'
    requested_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    approved_at TIMESTAMP,
    approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    processed_at TIMESTAMP,
    completed_at TIMESTAMP,
    rejected_at TIMESTAMP,
    rejection_reason TEXT,
    
    -- Payment Details
    payment_method VARCHAR(30) NOT NULL,
    payment_info JSONB, -- Bank details, QR code, etc.
    payment_reference VARCHAR(255),
    payment_proof_url VARCHAR(500),
    
    -- Transaction IDs (references to commission_transactions that were paid)
    commission_transaction_ids UUID[], -- Array of transaction IDs included in this payout
    
    -- Notes
    notes TEXT,
    
    -- Timestamps
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT check_payout_amount CHECK (amount > 0),
    CONSTRAINT check_payout_status CHECK (status IN (
        'pending', 'approved', 'processing', 'completed', 'rejected', 'cancelled'
    ))
);

-- Indexes for affiliate_payouts
CREATE INDEX idx_payouts_affiliate ON affiliate_payouts(affiliate_id);
CREATE INDEX idx_payouts_brand ON affiliate_payouts(brand_id);
CREATE INDEX idx_payouts_status ON affiliate_payouts(status);
CREATE INDEX idx_payouts_number ON affiliate_payouts(payout_number);
CREATE INDEX idx_payouts_requested_at ON affiliate_payouts(requested_at DESC);

-- =====================================================
-- PHASE 2: UPDATE EXISTING TABLES
-- =====================================================

-- Add affiliate tracking to orders table
ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS affiliate_id UUID REFERENCES affiliates(id) ON DELETE SET NULL;

ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS referral_id UUID REFERENCES referrals(id) ON DELETE SET NULL;

ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS affiliate_commission DECIMAL(15, 2) DEFAULT 0.00;

ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS commission_status VARCHAR(30) DEFAULT 'pending';

ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS commission_paid_at TIMESTAMP;

ALTER TABLE orders 
ADD CONSTRAINT check_commission_status CHECK (commission_status IN (
    'pending', 'approved', 'paid', 'cancelled', 'clawed_back'
));

CREATE INDEX IF NOT EXISTS idx_orders_affiliate ON orders(affiliate_id);
CREATE INDEX IF NOT EXISTS idx_orders_referral ON orders(referral_id);
CREATE INDEX IF NOT EXISTS idx_orders_commission_status ON orders(commission_status);

-- =====================================================
-- PHASE 3: CREATE HELPER FUNCTIONS
-- =====================================================

-- Function to generate payout number
CREATE OR REPLACE FUNCTION generate_payout_number(p_brand_id UUID)
RETURNS VARCHAR(50) AS $$
DECLARE
    v_count INT;
    v_number VARCHAR(50);
BEGIN
    SELECT COUNT(*) + 1 INTO v_count
    FROM affiliate_payouts
    WHERE brand_id = p_brand_id 
    AND DATE_PART('year', created_at) = DATE_PART('year', CURRENT_TIMESTAMP);
    
    v_number := 'PAY-' || DATE_PART('year', CURRENT_TIMESTAMP) || '-' || LPAD(v_count::TEXT, 4, '0');
    RETURN v_number;
END;
$$ LANGUAGE plpgsql;

-- Function to calculate affiliate balance
CREATE OR REPLACE FUNCTION calculate_affiliate_balance(p_affiliate_id UUID)
RETURNS TABLE (
    total_earned DECIMAL,
    total_paid DECIMAL,
    balance DECIMAL,
    pending_balance DECIMAL
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        COALESCE(SUM(CASE WHEN status IN ('approved', 'paid') THEN amount ELSE 0 END), 0) as total_earned,
        COALESCE(SUM(CASE WHEN status = 'paid' THEN amount ELSE 0 END), 0) as total_paid,
        COALESCE(SUM(CASE WHEN status = 'approved' THEN amount ELSE 0 END), 0) as balance,
        COALESCE(SUM(CASE WHEN status = 'pending' THEN amount ELSE 0 END), 0) as pending_balance
    FROM commission_transactions
    WHERE affiliate_id = p_affiliate_id
    AND type IN ('earned', 'approved', 'paid')
    AND status != 'clawed_back';
END;
$$ LANGUAGE plpgsql;

-- Function to update affiliate statistics
CREATE OR REPLACE FUNCTION update_affiliate_statistics(p_affiliate_id UUID)
RETURNS VOID AS $$
DECLARE
    v_stats RECORD;
BEGIN
    -- Calculate statistics
    SELECT 
        COUNT(DISTINCT ac.id) as total_clicks,
        COUNT(DISTINCT CASE WHEN r.status = 'converted' THEN r.id END) as total_conversions,
        COUNT(DISTINCT o.id) as total_orders,
        CASE 
            WHEN COUNT(DISTINCT ac.id) > 0 
            THEN (COUNT(DISTINCT CASE WHEN r.status = 'converted' THEN r.id END)::DECIMAL / COUNT(DISTINCT ac.id) * 100)
            ELSE 0 
        END as conversion_rate
    INTO v_stats
    FROM affiliates a
    LEFT JOIN affiliate_clicks ac ON ac.affiliate_id = a.id
    LEFT JOIN referrals r ON r.affiliate_id = a.id
    LEFT JOIN orders o ON o.affiliate_id = a.id
    WHERE a.id = p_affiliate_id;
    
    -- Update affiliate record
    UPDATE affiliates
    SET 
        total_clicks = v_stats.total_clicks,
        total_conversions = v_stats.total_conversions,
        total_orders = v_stats.total_orders,
        conversion_rate = v_stats.conversion_rate,
        updated_at = CURRENT_TIMESTAMP
    WHERE id = p_affiliate_id;
END;
$$ LANGUAGE plpgsql;

-- =====================================================
-- PHASE 4: CREATE TRIGGERS
-- =====================================================

-- Trigger to update affiliates.updated_at
CREATE OR REPLACE FUNCTION update_affiliate_timestamp()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_affiliates_updated_at
BEFORE UPDATE ON affiliates
FOR EACH ROW
EXECUTE FUNCTION update_affiliate_timestamp();

-- Trigger to update referrals.updated_at
CREATE TRIGGER trigger_referrals_updated_at
BEFORE UPDATE ON referrals
FOR EACH ROW
EXECUTE FUNCTION update_affiliate_timestamp();

-- Trigger to update affiliate_payouts.updated_at
CREATE TRIGGER trigger_payouts_updated_at
BEFORE UPDATE ON affiliate_payouts
FOR EACH ROW
EXECUTE FUNCTION update_affiliate_timestamp();

-- =====================================================
-- VERIFICATION QUERIES
-- =====================================================

-- Verify affiliates created
SELECT 
    brand_id,
    COUNT(*) as affiliate_count,
    COUNT(*) FILTER (WHERE status = 'active') as active_count
FROM affiliates
GROUP BY brand_id;

-- =====================================================
-- ROLLBACK SCRIPT (Use only if migration fails)
-- =====================================================

/*
-- To rollback this migration, execute the following:

-- Drop triggers
DROP TRIGGER IF EXISTS trigger_payouts_updated_at ON affiliate_payouts;
DROP TRIGGER IF EXISTS trigger_referrals_updated_at ON referrals;
DROP TRIGGER IF EXISTS trigger_affiliates_updated_at ON affiliates;

-- Drop functions
DROP FUNCTION IF EXISTS update_affiliate_statistics(UUID);
DROP FUNCTION IF EXISTS calculate_affiliate_balance(UUID);
DROP FUNCTION IF EXISTS generate_payout_number(UUID);
DROP FUNCTION IF EXISTS update_affiliate_timestamp();

-- Remove columns from orders table
ALTER TABLE orders DROP COLUMN IF EXISTS commission_paid_at;
ALTER TABLE orders DROP COLUMN IF EXISTS commission_status;
ALTER TABLE orders DROP COLUMN IF EXISTS affiliate_commission;
ALTER TABLE orders DROP COLUMN IF EXISTS referral_id;
ALTER TABLE orders DROP COLUMN IF EXISTS affiliate_id;

-- Drop new tables (in reverse order of dependencies)
DROP TABLE IF EXISTS affiliate_payouts CASCADE;
DROP TABLE IF EXISTS affiliate_clicks CASCADE;
DROP TABLE IF EXISTS commission_transactions CASCADE;
DROP TABLE IF EXISTS referrals CASCADE;
DROP TABLE IF EXISTS affiliates CASCADE;
*/

-- =====================================================
-- MIGRATION COMPLETE
-- =====================================================

DO $$
BEGIN
    RAISE NOTICE '✅ Affiliate System Migration Complete';
    RAISE NOTICE '📊 Summary:';
    RAISE NOTICE '   - New tables: 5 (affiliates, referrals, commission_transactions, affiliate_clicks, affiliate_payouts)';
    RAISE NOTICE '   - Updated tables: 1 (orders)';
    RAISE NOTICE '   - Helper functions: 4';
    RAISE NOTICE '   - Triggers: 3';
    RAISE NOTICE '🎯 Next Steps:';
    RAISE NOTICE '   1. Deploy Affiliate Go models';
    RAISE NOTICE '   2. Deploy Affiliate API handlers';
    RAISE NOTICE '   3. Update Order handler for affiliate tracking';
    RAISE NOTICE '   4. Test affiliate registration and commission flow';
END $$;

