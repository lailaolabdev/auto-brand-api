-- =====================================================
-- Multi-Branch Architecture Migration
-- Version: 1.0.0
-- Date: 2025-12-16
-- Description: Implements world-standard multi-location
--              inventory management system
-- =====================================================

-- =====================================================
-- PHASE 1: CREATE NEW TABLES
-- =====================================================

-- 1. LOCATIONS TABLE (Level 3 in hierarchy)
CREATE TABLE IF NOT EXISTS locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    
    -- Basic Info
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50), -- e.g., "HQ", "BR001", "WH-VTE"
    type VARCHAR(50) NOT NULL DEFAULT 'online_only', 
    -- Types: 'online_only', 'physical_shop', 'warehouse', 'hybrid'
    
    -- Address
    address TEXT,
    city VARCHAR(100),
    province VARCHAR(100),
    postal_code VARCHAR(20),
    country VARCHAR(2) DEFAULT 'LA', -- ISO 3166-1 alpha-2
    
    -- Contact
    phone VARCHAR(50),
    email VARCHAR(255),
    
    -- Geographic Coordinates (for location-based features)
    latitude DECIMAL(10, 8),
    longitude DECIMAL(11, 8),
    
    -- Settings & Flags
    is_primary BOOLEAN DEFAULT false, -- Main location for the brand
    is_active BOOLEAN DEFAULT true,
    allow_online_orders BOOLEAN DEFAULT true,
    allow_pickup BOOLEAN DEFAULT true,
    allow_delivery BOOLEAN DEFAULT false,
    
    -- Operating Hours (JSON format)
    operating_hours JSONB DEFAULT '{}', 
    -- Format: {"mon": {"open": "09:00", "close": "18:00"}, ...}
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT unique_brand_location_code UNIQUE (brand_id, code),
    CONSTRAINT check_location_type CHECK (type IN ('online_only', 'physical_shop', 'warehouse', 'hybrid'))
);

-- Indexes for locations
CREATE INDEX idx_locations_brand_id ON locations(brand_id);
CREATE INDEX idx_locations_is_primary ON locations(brand_id, is_primary) WHERE is_primary = true;
CREATE INDEX idx_locations_is_active ON locations(is_active);
CREATE INDEX idx_locations_type ON locations(type);
CREATE INDEX idx_locations_country ON locations(country);

-- =====================================================

-- 2. INVENTORY TABLE (Location-Specific Stock Levels)
CREATE TABLE IF NOT EXISTS inventory (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id UUID REFERENCES product_variants(id) ON DELETE CASCADE, 
    -- Optional: for SKU-level tracking
    
    -- Stock Levels
    quantity_available INT NOT NULL DEFAULT 0, -- Available for sale
    quantity_reserved INT NOT NULL DEFAULT 0, -- Reserved for pending orders
    quantity_damaged INT NOT NULL DEFAULT 0, -- Damaged/unsellable
    
    -- Thresholds for Reordering
    reorder_point INT DEFAULT 10, -- Trigger reorder when below this
    reorder_quantity INT DEFAULT 50, -- How much to reorder
    max_stock_level INT, -- Maximum capacity (optional)
    
    -- Cost Tracking (for inventory valuation)
    unit_cost DECIMAL(15, 2), -- Last purchase price
    
    -- Tracking Dates
    last_counted_at TIMESTAMP, -- Last physical count/audit
    last_restocked_at TIMESTAMP, -- Last replenishment
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints: One inventory record per product per location
    CONSTRAINT unique_location_product UNIQUE (location_id, product_id, variant_id),
    CONSTRAINT check_quantities_positive CHECK (
        quantity_available >= 0 AND 
        quantity_reserved >= 0 AND 
        quantity_damaged >= 0
    )
);

-- Indexes for inventory
CREATE INDEX idx_inventory_location ON inventory(location_id);
CREATE INDEX idx_inventory_product ON inventory(product_id);
CREATE INDEX idx_inventory_variant ON inventory(variant_id) WHERE variant_id IS NOT NULL;
CREATE INDEX idx_inventory_low_stock ON inventory(location_id, quantity_available) 
    WHERE quantity_available <= reorder_point;
CREATE INDEX idx_inventory_available ON inventory(location_id) WHERE quantity_available > 0;

-- =====================================================

-- 3. INVENTORY_TRANSACTIONS TABLE (Audit Trail)
CREATE TABLE IF NOT EXISTS inventory_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inventory_id UUID NOT NULL REFERENCES inventory(id) ON DELETE CASCADE,
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id UUID REFERENCES product_variants(id) ON DELETE SET NULL,
    
    -- Transaction Details
    type VARCHAR(50) NOT NULL, 
    -- Types: 'purchase', 'sale', 'adjustment', 'transfer_in', 'transfer_out', 'return', 'damage'
    quantity_change INT NOT NULL, -- Positive = increase, Negative = decrease
    quantity_before INT NOT NULL,
    quantity_after INT NOT NULL,
    
    -- Reference to Source Transaction
    reference_type VARCHAR(50), -- 'order', 'transfer', 'manual', 'purchase_order'
    reference_id UUID, -- ID of related entity
    
    -- Cost/Value Tracking
    unit_cost DECIMAL(15, 2),
    total_cost DECIMAL(15, 2),
    
    -- Details & Notes
    notes TEXT,
    performed_by UUID REFERENCES users(id) ON DELETE SET NULL, -- Staff member
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT check_transaction_type CHECK (type IN (
        'purchase', 'sale', 'adjustment', 'transfer_in', 'transfer_out', 
        'return', 'damage', 'initial_stock', 'recount'
    ))
);

-- Indexes for inventory_transactions
CREATE INDEX idx_inv_trans_inventory ON inventory_transactions(inventory_id);
CREATE INDEX idx_inv_trans_location ON inventory_transactions(location_id);
CREATE INDEX idx_inv_trans_product ON inventory_transactions(product_id);
CREATE INDEX idx_inv_trans_type ON inventory_transactions(type);
CREATE INDEX idx_inv_trans_reference ON inventory_transactions(reference_type, reference_id);
CREATE INDEX idx_inv_trans_created_at ON inventory_transactions(created_at DESC);
CREATE INDEX idx_inv_trans_performed_by ON inventory_transactions(performed_by);

-- =====================================================

-- 4. INVENTORY_TRANSFERS TABLE (Inter-Branch Stock Movement)
CREATE TABLE IF NOT EXISTS inventory_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    transfer_number VARCHAR(50) UNIQUE NOT NULL, -- e.g., "TRF-2025-001"
    
    -- Transfer Route
    from_location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    to_location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    
    -- Status Tracking
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    -- Statuses: 'pending', 'approved', 'in_transit', 'completed', 'cancelled'
    
    -- Timeline
    requested_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    approved_at TIMESTAMP,
    shipped_at TIMESTAMP,
    received_at TIMESTAMP,
    cancelled_at TIMESTAMP,
    
    -- Responsible People
    requested_by UUID REFERENCES users(id) ON DELETE SET NULL,
    approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    shipped_by UUID REFERENCES users(id) ON DELETE SET NULL,
    received_by UUID REFERENCES users(id) ON DELETE SET NULL,
    
    -- Notes & Reason
    notes TEXT,
    reason VARCHAR(255), -- e.g., "Restock low inventory", "Seasonal demand"
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT different_locations CHECK (from_location_id != to_location_id),
    CONSTRAINT check_transfer_status CHECK (status IN (
        'pending', 'approved', 'in_transit', 'completed', 'cancelled'
    ))
);

-- Indexes for inventory_transfers
CREATE INDEX idx_inv_transfers_brand ON inventory_transfers(brand_id);
CREATE INDEX idx_inv_transfers_from ON inventory_transfers(from_location_id);
CREATE INDEX idx_inv_transfers_to ON inventory_transfers(to_location_id);
CREATE INDEX idx_inv_transfers_status ON inventory_transfers(status);
CREATE INDEX idx_inv_transfers_number ON inventory_transfers(transfer_number);
CREATE INDEX idx_inv_transfers_requested_at ON inventory_transfers(requested_at DESC);

-- =====================================================

-- 5. INVENTORY_TRANSFER_ITEMS TABLE (Transfer Line Items)
CREATE TABLE IF NOT EXISTS inventory_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id UUID NOT NULL REFERENCES inventory_transfers(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    variant_id UUID REFERENCES product_variants(id) ON DELETE SET NULL,
    
    -- Quantities (may differ at each stage)
    quantity_requested INT NOT NULL,
    quantity_approved INT, -- Manager may approve different amount
    quantity_shipped INT, -- May differ from approved (availability)
    quantity_received INT, -- May differ from shipped (damage/loss in transit)
    
    -- Cost Tracking
    unit_cost DECIMAL(15, 2),
    
    -- Discrepancy Notes
    notes TEXT, -- For explaining discrepancies
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT check_quantities_positive_transfer CHECK (
        quantity_requested > 0 AND
        (quantity_approved IS NULL OR quantity_approved >= 0) AND
        (quantity_shipped IS NULL OR quantity_shipped >= 0) AND
        (quantity_received IS NULL OR quantity_received >= 0)
    )
);

-- Indexes for inventory_transfer_items
CREATE INDEX idx_inv_transfer_items_transfer ON inventory_transfer_items(transfer_id);
CREATE INDEX idx_inv_transfer_items_product ON inventory_transfer_items(product_id);
CREATE INDEX idx_inv_transfer_items_variant ON inventory_transfer_items(variant_id) WHERE variant_id IS NOT NULL;

-- =====================================================
-- PHASE 2: UPDATE EXISTING TABLES
-- =====================================================

-- Add location_id to orders table
ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE SET NULL;

ALTER TABLE orders 
ADD COLUMN IF NOT EXISTS fulfillment_type VARCHAR(50) DEFAULT 'delivery';

ALTER TABLE orders 
ADD CONSTRAINT check_fulfillment_type CHECK (fulfillment_type IN ('delivery', 'pickup', 'online'));

CREATE INDEX IF NOT EXISTS idx_orders_location ON orders(location_id);
CREATE INDEX IF NOT EXISTS idx_orders_fulfillment_type ON orders(fulfillment_type);

-- Add location_id to conversations (for multi-location chat routing)
ALTER TABLE conversations 
ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_conversations_location ON conversations(location_id);

-- =====================================================
-- PHASE 3: DATA MIGRATION
-- =====================================================

-- Step 1: Create default primary location for each brand
INSERT INTO locations (brand_id, name, code, type, is_primary, is_active, allow_online_orders)
SELECT 
    id,
    name || ' - Main Location',
    'PRIMARY',
    'online_only',
    true,
    true,
    true
FROM brand_profiles
WHERE NOT EXISTS (
    SELECT 1 FROM locations l 
    WHERE l.brand_id = brand_profiles.id AND l.is_primary = true
);

-- Step 2: Migrate existing product stock to inventory table
-- (Only if products table has stock_quantity column)
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'products' AND column_name = 'stock_quantity'
    ) THEN
        INSERT INTO inventory (location_id, product_id, quantity_available)
        SELECT 
            l.id AS location_id,
            p.id AS product_id,
            COALESCE(p.stock_quantity, 0) AS quantity_available
        FROM products p
        JOIN locations l ON l.brand_id = p.brand_id AND l.is_primary = true
        WHERE NOT EXISTS (
            SELECT 1 FROM inventory i 
            WHERE i.location_id = l.id AND i.product_id = p.id
        );
    END IF;
END $$;

-- Step 3: Assign existing orders to primary location
UPDATE orders o
SET location_id = (
    SELECT l.id 
    FROM locations l 
    WHERE l.brand_id = o.brand_id AND l.is_primary = true
    LIMIT 1
)
WHERE location_id IS NULL;

-- Step 4: Assign existing conversations to primary location
UPDATE conversations c
SET location_id = (
    SELECT l.id 
    FROM locations l 
    WHERE l.brand_id = c.brand_id AND l.is_primary = true
    LIMIT 1
)
WHERE location_id IS NULL;

-- =====================================================
-- PHASE 4: CREATE HELPER FUNCTIONS
-- =====================================================

-- Function to generate next transfer number
CREATE OR REPLACE FUNCTION generate_transfer_number(p_brand_id UUID)
RETURNS VARCHAR(50) AS $$
DECLARE
    v_count INT;
    v_number VARCHAR(50);
BEGIN
    SELECT COUNT(*) + 1 INTO v_count
    FROM inventory_transfers
    WHERE brand_id = p_brand_id 
    AND DATE_PART('year', created_at) = DATE_PART('year', CURRENT_TIMESTAMP);
    
    v_number := 'TRF-' || DATE_PART('year', CURRENT_TIMESTAMP) || '-' || LPAD(v_count::TEXT, 4, '0');
    RETURN v_number;
END;
$$ LANGUAGE plpgsql;

-- Function to get available stock at a location
CREATE OR REPLACE FUNCTION get_available_stock(
    p_location_id UUID,
    p_product_id UUID,
    p_variant_id UUID DEFAULT NULL
)
RETURNS INT AS $$
DECLARE
    v_available INT;
BEGIN
    SELECT quantity_available INTO v_available
    FROM inventory
    WHERE location_id = p_location_id 
    AND product_id = p_product_id
    AND (variant_id = p_variant_id OR (variant_id IS NULL AND p_variant_id IS NULL));
    
    RETURN COALESCE(v_available, 0);
END;
$$ LANGUAGE plpgsql;

-- Function to get total stock across all locations for a brand
CREATE OR REPLACE FUNCTION get_total_brand_stock(
    p_brand_id UUID,
    p_product_id UUID,
    p_variant_id UUID DEFAULT NULL
)
RETURNS INT AS $$
DECLARE
    v_total INT;
BEGIN
    SELECT SUM(i.quantity_available) INTO v_total
    FROM inventory i
    JOIN locations l ON l.id = i.location_id
    WHERE l.brand_id = p_brand_id
    AND i.product_id = p_product_id
    AND (i.variant_id = p_variant_id OR (i.variant_id IS NULL AND p_variant_id IS NULL));
    
    RETURN COALESCE(v_total, 0);
END;
$$ LANGUAGE plpgsql;

-- =====================================================
-- PHASE 5: CREATE TRIGGERS
-- =====================================================

-- Trigger to update inventory.updated_at
CREATE OR REPLACE FUNCTION update_inventory_timestamp()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_inventory_updated_at
BEFORE UPDATE ON inventory
FOR EACH ROW
EXECUTE FUNCTION update_inventory_timestamp();

-- Trigger to update locations.updated_at
CREATE TRIGGER trigger_locations_updated_at
BEFORE UPDATE ON locations
FOR EACH ROW
EXECUTE FUNCTION update_inventory_timestamp();

-- Trigger to update inventory_transfers.updated_at
CREATE TRIGGER trigger_transfers_updated_at
BEFORE UPDATE ON inventory_transfers
FOR EACH ROW
EXECUTE FUNCTION update_inventory_timestamp();

-- =====================================================
-- VERIFICATION QUERIES
-- =====================================================

-- Verify locations created
SELECT 
    brand_id,
    COUNT(*) as location_count,
    COUNT(*) FILTER (WHERE is_primary = true) as primary_count
FROM locations
GROUP BY brand_id;

-- Verify inventory migrated
SELECT 
    l.brand_id,
    l.name as location_name,
    COUNT(DISTINCT i.product_id) as product_count,
    SUM(i.quantity_available) as total_stock
FROM inventory i
JOIN locations l ON l.id = i.location_id
GROUP BY l.brand_id, l.name;

-- =====================================================
-- ROLLBACK SCRIPT (Use only if migration fails)
-- =====================================================

/*
-- To rollback this migration, execute the following:

-- Drop triggers
DROP TRIGGER IF EXISTS trigger_transfers_updated_at ON inventory_transfers;
DROP TRIGGER IF EXISTS trigger_locations_updated_at ON locations;
DROP TRIGGER IF EXISTS trigger_inventory_updated_at ON inventory;

-- Drop functions
DROP FUNCTION IF EXISTS get_total_brand_stock(UUID, UUID, UUID);
DROP FUNCTION IF EXISTS get_available_stock(UUID, UUID, UUID);
DROP FUNCTION IF EXISTS generate_transfer_number(UUID);
DROP FUNCTION IF EXISTS update_inventory_timestamp();

-- Remove columns from existing tables
ALTER TABLE conversations DROP COLUMN IF EXISTS location_id;
ALTER TABLE orders DROP COLUMN IF EXISTS fulfillment_type;
ALTER TABLE orders DROP COLUMN IF EXISTS location_id;

-- Drop new tables (in reverse order of dependencies)
DROP TABLE IF EXISTS inventory_transfer_items CASCADE;
DROP TABLE IF EXISTS inventory_transfers CASCADE;
DROP TABLE IF EXISTS inventory_transactions CASCADE;
DROP TABLE IF EXISTS inventory CASCADE;
DROP TABLE IF EXISTS locations CASCADE;
*/

-- =====================================================
-- MIGRATION COMPLETE
-- =====================================================

-- Log migration completion
DO $$
BEGIN
    RAISE NOTICE '✅ Multi-Branch Architecture Migration Complete';
    RAISE NOTICE '📊 Summary:';
    RAISE NOTICE '   - New tables: 5 (locations, inventory, inventory_transactions, inventory_transfers, inventory_transfer_items)';
    RAISE NOTICE '   - Updated tables: 2 (orders, conversations)';
    RAISE NOTICE '   - Helper functions: 4';
    RAISE NOTICE '   - Triggers: 3';
    RAISE NOTICE '🎯 Next Steps:';
    RAISE NOTICE '   1. Verify data migration with verification queries';
    RAISE NOTICE '   2. Deploy updated Go models and handlers';
    RAISE NOTICE '   3. Update API documentation';
    RAISE NOTICE '   4. Train users on multi-location features';
END $$;

