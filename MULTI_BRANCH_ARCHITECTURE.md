# Multi-Branch Architecture Implementation

**Date:** December 16, 2025  
**Status:** 🚧 Implementation In Progress  
**Standard:** World-Class Multi-Branch Retail Architecture

---

## 🎯 Architecture Overview

### **Hierarchy (5 Levels)**

```
┌─────────────────────────────────────────────────────────┐
│ Level 1: USER (Owner/Person)                            │
│ - Authentication entity                                  │
│ - Can own multiple brands                                │
└──────────────────┬──────────────────────────────────────┘
                   │ 1:N
                   ▼
┌─────────────────────────────────────────────────────────┐
│ Level 2: BRAND (Business Entity)                        │
│ - Legal business identity                                │
│ - Can have multiple locations                            │
└──────────────────┬──────────────────────────────────────┘
                   │ 1:N
                   ▼
┌─────────────────────────────────────────────────────────┐
│ Level 3: LOCATION (Physical Place)                      │
│ - Branch, warehouse, shop, or virtual                    │
│ - Has its own inventory                                  │
│ - Can process orders                                     │
└──────────────────┬──────────────────────────────────────┘
                   │ N:M
                   ▼
┌─────────────────────────────────────────────────────────┐
│ Level 4: PRODUCTS & INVENTORY                           │
│ Products: Master catalog (brand-level)                   │
│ Inventory: Location-specific stock levels                │
└──────────────────┬──────────────────────────────────────┘
                   │ 1:N
                   ▼
┌─────────────────────────────────────────────────────────┐
│ Level 5: ORDERS (Transactions)                          │
│ - Linked to specific location                            │
│ - Reduces inventory at that location                     │
└─────────────────────────────────────────────────────────┘
```

---

## 📊 Database Schema Design

### **New Tables**

#### **1. locations**
```sql
CREATE TABLE locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    
    -- Basic Info
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50) UNIQUE, -- e.g., "HQ", "BR001", "WH-VTE"
    type VARCHAR(50) NOT NULL, -- 'online_only', 'physical_shop', 'warehouse', 'hybrid'
    
    -- Address
    address TEXT,
    city VARCHAR(100),
    province VARCHAR(100),
    postal_code VARCHAR(20),
    country VARCHAR(2) DEFAULT 'LA', -- ISO 3166-1 alpha-2
    
    -- Contact
    phone VARCHAR(50),
    email VARCHAR(255),
    
    -- Geographic (for multi-location features)
    latitude DECIMAL(10, 8),
    longitude DECIMAL(11, 8),
    
    -- Settings
    is_primary BOOLEAN DEFAULT false, -- Main location for the brand
    is_active BOOLEAN DEFAULT true,
    allow_online_orders BOOLEAN DEFAULT true,
    allow_pickup BOOLEAN DEFAULT true,
    allow_delivery BOOLEAN DEFAULT false,
    
    -- Operating Hours (JSON)
    operating_hours JSONB, -- {mon: {open: "09:00", close: "18:00"}, ...}
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT unique_brand_location_code UNIQUE (brand_id, code)
);

CREATE INDEX idx_locations_brand_id ON locations(brand_id);
CREATE INDEX idx_locations_is_primary ON locations(brand_id, is_primary) WHERE is_primary = true;
CREATE INDEX idx_locations_is_active ON locations(is_active);
CREATE INDEX idx_locations_type ON locations(type);
```

#### **2. inventory (Location-Specific Stock)**
```sql
CREATE TABLE inventory (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id UUID REFERENCES product_variants(id) ON DELETE CASCADE, -- Optional, for SKU-level tracking
    
    -- Stock Levels
    quantity_available INT NOT NULL DEFAULT 0, -- Available for sale
    quantity_reserved INT NOT NULL DEFAULT 0, -- Reserved for pending orders
    quantity_damaged INT NOT NULL DEFAULT 0, -- Damaged/unsellable
    
    -- Calculated (available = total - reserved - damaged)
    quantity_total INT GENERATED ALWAYS AS (quantity_available + quantity_reserved + quantity_damaged) STORED,
    
    -- Thresholds
    reorder_point INT DEFAULT 10, -- When to reorder
    reorder_quantity INT DEFAULT 50, -- How much to reorder
    max_stock_level INT, -- Maximum capacity
    
    -- Cost (for inventory valuation)
    unit_cost DECIMAL(15, 2), -- Last purchase price
    total_value DECIMAL(15, 2) GENERATED ALWAYS AS (quantity_available * COALESCE(unit_cost, 0)) STORED,
    
    -- Tracking
    last_counted_at TIMESTAMP, -- Last physical count
    last_restocked_at TIMESTAMP, -- Last replenishment
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- One inventory record per product per location
    CONSTRAINT unique_location_product UNIQUE (location_id, product_id, variant_id)
);

CREATE INDEX idx_inventory_location ON inventory(location_id);
CREATE INDEX idx_inventory_product ON inventory(product_id);
CREATE INDEX idx_inventory_variant ON inventory(variant_id);
CREATE INDEX idx_inventory_low_stock ON inventory(location_id, quantity_available) WHERE quantity_available <= reorder_point;
```

#### **3. inventory_transactions (Audit Trail)**
```sql
CREATE TABLE inventory_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inventory_id UUID NOT NULL REFERENCES inventory(id) ON DELETE CASCADE,
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id UUID REFERENCES product_variants(id) ON DELETE SET NULL,
    
    -- Transaction Details
    type VARCHAR(50) NOT NULL, -- 'purchase', 'sale', 'adjustment', 'transfer', 'return', 'damage'
    quantity_change INT NOT NULL, -- Positive = increase, Negative = decrease
    quantity_before INT NOT NULL,
    quantity_after INT NOT NULL,
    
    -- Reference
    reference_type VARCHAR(50), -- 'order', 'transfer', 'manual', 'purchase_order'
    reference_id UUID, -- ID of related entity
    
    -- Cost/Value
    unit_cost DECIMAL(15, 2),
    total_cost DECIMAL(15, 2),
    
    -- Details
    notes TEXT,
    performed_by UUID REFERENCES users(id), -- Staff member who did this
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_inv_trans_inventory ON inventory_transactions(inventory_id);
CREATE INDEX idx_inv_trans_location ON inventory_transactions(location_id);
CREATE INDEX idx_inv_trans_product ON inventory_transactions(product_id);
CREATE INDEX idx_inv_trans_type ON inventory_transactions(type);
CREATE INDEX idx_inv_trans_reference ON inventory_transactions(reference_type, reference_id);
CREATE INDEX idx_inv_trans_created_at ON inventory_transactions(created_at DESC);
```

#### **4. inventory_transfers (Inter-Branch Stock Movement)**
```sql
CREATE TABLE inventory_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brand_profiles(id) ON DELETE CASCADE,
    
    -- Transfer Details
    from_location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    to_location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    
    transfer_number VARCHAR(50) UNIQUE, -- e.g., "TRF-2025-001"
    
    -- Status
    status VARCHAR(50) NOT NULL DEFAULT 'pending', -- 'pending', 'in_transit', 'completed', 'cancelled'
    
    -- Dates
    requested_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    shipped_at TIMESTAMP,
    received_at TIMESTAMP,
    
    -- People
    requested_by UUID REFERENCES users(id),
    shipped_by UUID REFERENCES users(id),
    received_by UUID REFERENCES users(id),
    
    -- Notes
    notes TEXT,
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT different_locations CHECK (from_location_id != to_location_id)
);

CREATE INDEX idx_inv_transfers_brand ON inventory_transfers(brand_id);
CREATE INDEX idx_inv_transfers_from ON inventory_transfers(from_location_id);
CREATE INDEX idx_inv_transfers_to ON inventory_transfers(to_location_id);
CREATE INDEX idx_inv_transfers_status ON inventory_transfers(status);
CREATE INDEX idx_inv_transfers_number ON inventory_transfers(transfer_number);
```

#### **5. inventory_transfer_items**
```sql
CREATE TABLE inventory_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id UUID NOT NULL REFERENCES inventory_transfers(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    variant_id UUID REFERENCES product_variants(id) ON DELETE SET NULL,
    
    -- Quantities
    quantity_requested INT NOT NULL,
    quantity_shipped INT, -- May differ from requested
    quantity_received INT, -- May differ from shipped (damage/loss)
    
    -- Cost (for accounting)
    unit_cost DECIMAL(15, 2),
    
    -- Notes
    notes TEXT, -- For discrepancies
    
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_inv_transfer_items_transfer ON inventory_transfer_items(transfer_id);
CREATE INDEX idx_inv_transfer_items_product ON inventory_transfer_items(product_id);
```

---

### **Updated Tables**

#### **1. products (No Schema Change Needed)**
```sql
-- Products remain at BRAND level (master catalog)
-- No location_id needed here
-- Inventory is tracked separately in the inventory table
```

#### **2. orders (Add location_id)**
```sql
ALTER TABLE orders ADD COLUMN location_id UUID REFERENCES locations(id) ON DELETE SET NULL;
ALTER TABLE orders ADD COLUMN fulfillment_type VARCHAR(50) DEFAULT 'delivery'; -- 'delivery', 'pickup', 'online'

CREATE INDEX idx_orders_location ON orders(location_id);
```

#### **3. conversations (Add location_id for multi-location support)**
```sql
ALTER TABLE conversations ADD COLUMN location_id UUID REFERENCES locations(id) ON DELETE SET NULL;

CREATE INDEX idx_conversations_location ON conversations(location_id);
```

---

## 🔄 Migration Strategy

### **Phase 1: Schema Migration (Zero Downtime)**

1. **Create new tables** (locations, inventory, etc.)
2. **Add nullable columns** to existing tables (orders.location_id, conversations.location_id)
3. **Create indexes**
4. **No data migration yet** (system still works with NULL values)

### **Phase 2: Default Location Creation**

For each existing brand without locations:
```sql
-- Auto-create a default "Primary Location"
INSERT INTO locations (brand_id, name, code, type, is_primary, is_active)
SELECT 
    id,
    name || ' - Main Location',
    'PRIMARY',
    'online_only',
    true,
    true
FROM brand_profiles
WHERE id NOT IN (SELECT brand_id FROM locations WHERE is_primary = true);
```

### **Phase 3: Inventory Migration**

Migrate existing product stock to inventory table:
```sql
-- For each product, create inventory record at primary location
INSERT INTO inventory (location_id, product_id, quantity_available)
SELECT 
    l.id AS location_id,
    p.id AS product_id,
    COALESCE(p.stock_quantity, 0) AS quantity_available
FROM products p
JOIN brand_profiles b ON p.brand_id = b.id
JOIN locations l ON l.brand_id = b.id AND l.is_primary = true
WHERE NOT EXISTS (
    SELECT 1 FROM inventory i 
    WHERE i.location_id = l.id AND i.product_id = p.id
);
```

### **Phase 4: Order Location Assignment**

Assign existing orders to primary location:
```sql
UPDATE orders o
SET location_id = (
    SELECT l.id 
    FROM locations l 
    WHERE l.brand_id = o.brand_id AND l.is_primary = true
    LIMIT 1
)
WHERE location_id IS NULL;
```

### **Phase 5: Rollback Script**

```sql
-- Rollback steps (if needed)
ALTER TABLE orders DROP COLUMN IF EXISTS location_id;
ALTER TABLE orders DROP COLUMN IF EXISTS fulfillment_type;
ALTER TABLE conversations DROP COLUMN IF EXISTS location_id;
DROP TABLE IF EXISTS inventory_transfer_items;
DROP TABLE IF EXISTS inventory_transfers;
DROP TABLE IF EXISTS inventory_transactions;
DROP TABLE IF EXISTS inventory;
DROP TABLE IF EXISTS locations;
```

---

## 🎯 Real-World Examples

### **Example 1: ປ້າ ນ້ອຍ (Single Location Seller)**
```
User: noy@gmail.com
 └── Brand: "ປ້າ ນ້ອຍ Fashion"
      └── Location: "Online Store" (type: online_only)
           ├── Products: 150 items
           ├── Inventory: All stock at this location
           └── Orders: All assigned to this location
```

### **Example 2: Multi-Branch Shop**
```
User: somchai@gmail.com
 └── Brand: "Somchai Electronics"
      ├── Location 1: "Vientiane HQ" (primary)
      │    ├── Inventory: 5,000 items
      │    └── Orders: 50/day
      ├── Location 2: "Luang Prabang Branch"
      │    ├── Inventory: 2,000 items
      │    └── Orders: 20/day
      └── Location 3: "Central Warehouse"
           ├── Inventory: 10,000 items (bulk storage)
           └── Transfers: Supplies branches
```

### **Example 3: Enterprise (Franchises)**
```
User: admin@bigbrand.com
 └── Brand: "Coffee King Laos"
      ├── Location 1: "Vientiane Central" (franchise_owned)
      ├── Location 2: "Morning Market" (franchise_owned)
      ├── Location 3: "Airport Branch" (corporate)
      ├── Location 4: "Warehouse" (corporate)
      └── Location 5: "Online Store" (virtual)
           └── Orders: Routes to nearest location
```

---

## 🚀 API Endpoints (To Be Implemented)

### **Location Management**
```
GET    /api/v1/brands/:brand_id/locations          # List all locations
POST   /api/v1/brands/:brand_id/locations          # Create location
GET    /api/v1/brands/:brand_id/locations/:id      # Get location details
PUT    /api/v1/brands/:brand_id/locations/:id      # Update location
DELETE /api/v1/brands/:brand_id/locations/:id      # Delete location
PATCH  /api/v1/brands/:brand_id/locations/:id/primary # Set as primary
```

### **Inventory Management**
```
GET    /api/v1/locations/:location_id/inventory              # List inventory
GET    /api/v1/locations/:location_id/inventory/:product_id  # Get stock level
PUT    /api/v1/locations/:location_id/inventory/:product_id  # Update stock
POST   /api/v1/locations/:location_id/inventory/adjust       # Manual adjustment
GET    /api/v1/locations/:location_id/inventory/low-stock    # Low stock alert
```

### **Inventory Transfers**
```
GET    /api/v1/brands/:brand_id/transfers                # List transfers
POST   /api/v1/brands/:brand_id/transfers                # Create transfer
GET    /api/v1/brands/:brand_id/transfers/:id            # Transfer details
PATCH  /api/v1/brands/:brand_id/transfers/:id/ship       # Mark as shipped
PATCH  /api/v1/brands/:brand_id/transfers/:id/receive    # Mark as received
DELETE /api/v1/brands/:brand_id/transfers/:id            # Cancel transfer
```

### **Reporting**
```
GET    /api/v1/brands/:brand_id/inventory/summary        # Multi-location summary
GET    /api/v1/brands/:brand_id/inventory/valuation      # Total inventory value
GET    /api/v1/locations/:location_id/inventory/report   # Location report
```

---

## ✅ Benefits of This Architecture

### **1. Scalability**
- ✅ Seller starts with 1 location → can expand to unlimited locations
- ✅ No database changes needed when adding locations
- ✅ Each location operates independently

### **2. Accurate Inventory**
- ✅ Real-time stock levels per location
- ✅ Prevents overselling
- ✅ Enables stock transfers
- ✅ Full audit trail

### **3. Multi-Channel Sales**
- ✅ Online orders (assign to primary location or nearest)
- ✅ In-store sales (POS at physical branch)
- ✅ Marketplace sales (route to fulfillment center)

### **4. Business Intelligence**
- ✅ Performance per location
- ✅ Inventory turnover by branch
- ✅ Transfer patterns
- ✅ Profitability analysis

### **5. Future-Proof**
- ✅ Supports franchising
- ✅ Supports dropshipping (virtual locations)
- ✅ Supports 3PL warehouses
- ✅ Supports dark stores (micro-fulfillment)

---

## 📚 Industry Standards Compliance

This architecture matches:
- ✅ **Shopify POS** (locations + inventory)
- ✅ **Square** (multi-location inventory)
- ✅ **Lightspeed** (branch management)
- ✅ **SAP Retail** (enterprise multi-site)
- ✅ **NetSuite** (ERP inventory management)

---

## 🔄 Next Steps

1. ✅ Create Location model (`internal/models/location.go`)
2. ✅ Create Inventory model (`internal/models/inventory.go`)
3. ✅ Create Transfer models
4. ✅ Create migration SQL
5. ✅ Implement Location handlers
6. ✅ Implement Inventory handlers
7. ✅ Update Order handler to be location-aware
8. ✅ Update Product handler for multi-location inventory
9. ✅ Add unit tests
10. ✅ Update API documentation

**Estimated Time:** 2-3 days for full implementation
**Breaking Changes:** None (backward compatible with default location)

