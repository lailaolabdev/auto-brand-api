-- =====================================================
-- Product Categories System Migration
-- Version: 1.0.0
-- Date: 2025-12-23
-- Description: Implements multi-level category system
--              with max 3 levels depth (brand-specific)
-- =====================================================

-- =====================================================
-- PHASE 1: CREATE CATEGORIES TABLE
-- =====================================================

CREATE TABLE IF NOT EXISTS product_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    parent_id UUID REFERENCES product_categories(id) ON DELETE RESTRICT,
    
    -- Basic Info
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    description TEXT,
    image_url TEXT,
    icon VARCHAR(100), -- Icon name or emoji
    
    -- Hierarchy
    level INT NOT NULL DEFAULT 0, -- 0 = root, 1 = level 1, 2 = level 2 (max 3 levels)
    path TEXT, -- Breadcrumb path (e.g., "Electronics > Phones > iPhones")
    
    -- Settings
    status VARCHAR(50) NOT NULL DEFAULT 'active', -- active, inactive
    is_visible BOOLEAN DEFAULT true,
    is_featured BOOLEAN DEFAULT false,
    sort_order INT DEFAULT 0,
    
    -- Metadata
    metadata JSONB DEFAULT '{}',
    
    -- Timestamps
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    CONSTRAINT check_category_status CHECK (status IN ('active', 'inactive')),
    CONSTRAINT check_category_level CHECK (level >= 0 AND level <= 2), -- Max 3 levels (0, 1, 2)
    CONSTRAINT unique_brand_category_slug UNIQUE (brand_id, slug)
);

-- Indexes for product_categories
CREATE INDEX idx_categories_brand_id ON product_categories(brand_id);
CREATE INDEX idx_categories_parent_id ON product_categories(parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX idx_categories_level ON product_categories(level);
CREATE INDEX idx_categories_status ON product_categories(status);
CREATE INDEX idx_categories_slug ON product_categories(brand_id, slug);
CREATE INDEX idx_categories_featured ON product_categories(brand_id, is_featured) WHERE is_featured = true;
CREATE INDEX idx_categories_visible ON product_categories(is_visible) WHERE is_visible = true;

-- =====================================================
-- PHASE 2: UPDATE PRODUCTS TABLE
-- =====================================================

-- Add category_id to products table (keep old category string for backward compatibility)
ALTER TABLE products 
ADD COLUMN IF NOT EXISTS category_id UUID REFERENCES product_categories(id) ON DELETE SET NULL;

-- Create index for category_id
CREATE INDEX IF NOT EXISTS idx_products_category_id ON products(category_id) WHERE category_id IS NOT NULL;

-- =====================================================
-- PHASE 3: CREATE HELPER FUNCTIONS
-- =====================================================

-- Function to validate category depth before insert/update
CREATE OR REPLACE FUNCTION validate_category_depth()
RETURNS TRIGGER AS $$
DECLARE
    parent_level INT;
BEGIN
    -- If has parent, check parent's level
    IF NEW.parent_id IS NOT NULL THEN
        SELECT level INTO parent_level
        FROM product_categories
        WHERE id = NEW.parent_id;
        
        IF parent_level IS NULL THEN
            RAISE EXCEPTION 'Parent category not found';
        END IF;
        
        -- Max level is 2 (0, 1, 2 = 3 levels total)
        IF parent_level >= 2 THEN
            RAISE EXCEPTION 'Maximum category depth reached (max 3 levels)';
        END IF;
        
        -- Set level based on parent
        NEW.level := parent_level + 1;
    ELSE
        -- Root category
        NEW.level := 0;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_validate_category_depth
BEFORE INSERT OR UPDATE ON product_categories
FOR EACH ROW
EXECUTE FUNCTION validate_category_depth();

-- Function to update category path
CREATE OR REPLACE FUNCTION update_category_path()
RETURNS TRIGGER AS $$
DECLARE
    parent_path TEXT;
BEGIN
    IF NEW.parent_id IS NOT NULL THEN
        SELECT path INTO parent_path
        FROM product_categories
        WHERE id = NEW.parent_id;
        
        NEW.path := parent_path || ' > ' || NEW.name;
    ELSE
        NEW.path := NEW.name;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_update_category_path
BEFORE INSERT OR UPDATE ON product_categories
FOR EACH ROW
EXECUTE FUNCTION update_category_path();

-- Function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_category_timestamp()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_category_updated_at
BEFORE UPDATE ON product_categories
FOR EACH ROW
EXECUTE FUNCTION update_category_timestamp();

-- Function to prevent deletion if products exist
CREATE OR REPLACE FUNCTION prevent_category_deletion_with_products()
RETURNS TRIGGER AS $$
DECLARE
    product_count INT;
    child_count INT;
BEGIN
    -- Check if category has products
    SELECT COUNT(*) INTO product_count
    FROM products
    WHERE category_id = OLD.id;
    
    IF product_count > 0 THEN
        RAISE EXCEPTION 'Cannot delete category: % product(s) are using this category', product_count;
    END IF;
    
    -- Check if category has children
    SELECT COUNT(*) INTO child_count
    FROM product_categories
    WHERE parent_id = OLD.id;
    
    IF child_count > 0 THEN
        RAISE EXCEPTION 'Cannot delete category: % subcategory(ies) exist', child_count;
    END IF;
    
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_prevent_category_deletion
BEFORE DELETE ON product_categories
FOR EACH ROW
EXECUTE FUNCTION prevent_category_deletion_with_products();

-- =====================================================
-- PHASE 4: SAMPLE DATA (OPTIONAL - FOR TESTING)
-- =====================================================

-- You can insert sample categories for testing
-- Uncomment the following to create sample categories for existing brands:

/*
-- Get first brand for testing
DO $$
DECLARE
    v_brand_id UUID;
BEGIN
    SELECT id INTO v_brand_id FROM brand_profiles LIMIT 1;
    
    IF v_brand_id IS NOT NULL THEN
        -- Root category: Electronics
        INSERT INTO product_categories (brand_id, name, slug, description, level, path, status)
        VALUES (v_brand_id, 'Electronics', 'electronics', 'Electronic devices and gadgets', 0, 'Electronics', 'active')
        RETURNING id INTO v_electronics_id;
        
        -- Root category: Fashion
        INSERT INTO product_categories (brand_id, name, slug, description, level, path, status)
        VALUES (v_brand_id, 'Fashion', 'fashion', 'Clothing and accessories', 0, 'Fashion', 'active');
        
        -- Subcategory: Electronics > Phones
        INSERT INTO product_categories (brand_id, parent_id, name, slug, level, status)
        VALUES (v_brand_id, v_electronics_id, 'Phones', 'phones', 1, 'active');
    END IF;
END $$;
*/

-- =====================================================
-- VERIFICATION QUERIES
-- =====================================================

-- Verify categories table created
SELECT 
    COUNT(*) as category_count
FROM product_categories;

-- Verify products table updated
SELECT 
    COUNT(*) as products_with_category_id
FROM products
WHERE category_id IS NOT NULL;

-- =====================================================
-- ROLLBACK SCRIPT (Use only if migration fails)
-- =====================================================

/*
-- To rollback this migration, execute the following:

-- Drop triggers
DROP TRIGGER IF EXISTS trigger_prevent_category_deletion ON product_categories;
DROP TRIGGER IF EXISTS trigger_category_updated_at ON product_categories;
DROP TRIGGER IF EXISTS trigger_update_category_path ON product_categories;
DROP TRIGGER IF EXISTS trigger_validate_category_depth ON product_categories;

-- Drop functions
DROP FUNCTION IF EXISTS prevent_category_deletion_with_products();
DROP FUNCTION IF EXISTS update_category_timestamp();
DROP FUNCTION IF EXISTS update_category_path();
DROP FUNCTION IF EXISTS validate_category_depth();

-- Remove category_id from products
ALTER TABLE products DROP COLUMN IF EXISTS category_id;

-- Drop categories table
DROP TABLE IF EXISTS product_categories CASCADE;
*/

-- =====================================================
-- MIGRATION COMPLETE
-- =====================================================

-- Log migration completion
DO $$
BEGIN
    RAISE NOTICE '✅ Product Categories System Migration Complete';
    RAISE NOTICE '📊 Summary:';
    RAISE NOTICE '   - New tables: 1 (product_categories)';
    RAISE NOTICE '   - Updated tables: 1 (products - added category_id)';
    RAISE NOTICE '   - Max category depth: 3 levels (0, 1, 2)';
    RAISE NOTICE '   - Triggers: 4 (depth validation, path update, timestamp, deletion prevention)';
    RAISE NOTICE '   - Category scope: Brand-specific';
    RAISE NOTICE '🎯 Features:';
    RAISE NOTICE '   ✓ Multi-level categories (max 3 levels)';
    RAISE NOTICE '   ✓ Optional (products can have no category)';
    RAISE NOTICE '   ✓ Prevent deletion if products exist';
    RAISE NOTICE '   ✓ Automatic path/breadcrumb generation';
    RAISE NOTICE '   ✓ Old string-based category field preserved';
END $$;

