# Product Category System Documentation

**Version:** 1.0.0  
**Date:** December 23, 2025  
**Status:** ✅ Implemented & Ready

---

## Overview

The Product Category System provides **multi-level hierarchical categories** for organizing products within a brand. Categories are brand-specific, optional, and support up to **3 levels of depth**.

### Key Features

✅ **Multi-level hierarchy** (max 3 levels: Level 0, 1, 2)  
✅ **Brand-specific** (each brand has its own category tree)  
✅ **Optional** (products can exist without categories)  
✅ **Automatic path generation** (breadcrumb trails)  
✅ **Deletion protection** (prevents deleting categories with products or children)  
✅ **Flexible structure** (move categories, reorganize hierarchy)  
✅ **Legacy compatibility** (old string-based `category` field preserved)

---

## Database Schema

### Table: `product_categories`

```sql
CREATE TABLE product_categories (
    id UUID PRIMARY KEY,
    brand_id UUID NOT NULL,
    parent_id UUID,  -- NULL for root categories
    
    -- Basic Info
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    description TEXT,
    image_url TEXT,
    icon VARCHAR(100),
    
    -- Hierarchy
    level INT NOT NULL DEFAULT 0,  -- 0, 1, or 2 (max 3 levels)
    path TEXT,  -- e.g., "Electronics > Phones > iPhones"
    
    -- Settings
    status VARCHAR(50) DEFAULT 'active',
    is_visible BOOLEAN DEFAULT true,
    is_featured BOOLEAN DEFAULT false,
    sort_order INT DEFAULT 0,
    
    -- Metadata
    metadata JSONB DEFAULT '{}',
    created_at TIMESTAMP,
    updated_at TIMESTAMP
);
```

### Updates to `products` Table

```sql
ALTER TABLE products 
ADD COLUMN category_id UUID REFERENCES product_categories(id) ON DELETE SET NULL;

-- Keep old category field for backward compatibility
-- category VARCHAR(100)  -- Still exists, optional string-based
```

---

## Category Hierarchy Example

```
Electronics (Level 0) ← Root Category
├── Phones (Level 1) ← Subcategory
│   ├── iPhones (Level 2) ← Max depth
│   └── Android (Level 2)
├── Laptops (Level 1)
│   ├── MacBooks (Level 2)
│   └── Windows (Level 2)
└── Accessories (Level 1)

Fashion (Level 0) ← Another root category
├── Men's Clothing (Level 1)
│   ├── T-Shirts (Level 2)
│   └── Jeans (Level 2)
└── Women's Clothing (Level 1)
    ├── Dresses (Level 2)
    └── Skirts (Level 2)

Food & Beverages (Level 0)
├── Beverages (Level 1)
│   ├── Coffee (Level 2)
│   └── Tea (Level 2)
└── Snacks (Level 1)
```

**Notes:**
- Maximum 3 levels (0, 1, 2)
- Cannot add children to Level 2 categories
- Each brand has its own independent category tree

---

## API Endpoints

All endpoints require authentication via `Authorization: Bearer <token>` header.

### 1. Create Category

Create a new category for a brand.

**Endpoint:** `POST /api/v1/brands/:id/categories`

**Path Parameters:**
- `id` - Brand ID (UUID) or `current` for current brand

**Request Body:**
```json
{
  "name": "Electronics",
  "parent_id": null,  // NULL for root category, or parent UUID
  "description": "Electronic devices and gadgets",
  "image_url": "https://example.com/electronics.jpg",
  "icon": "📱",
  "slug": "electronics",  // Auto-generated if not provided
  "status": "active",  // "active" or "inactive"
  "is_visible": true,
  "is_featured": true,
  "sort_order": 1,
  "metadata": {
    "custom_field": "value"
  }
}
```

**Response:** `201 Created`
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "brand_id": "660e8400-e29b-41d4-a716-446655440000",
  "parent_id": null,
  "name": "Electronics",
  "slug": "electronics",
  "description": "Electronic devices and gadgets",
  "image_url": "https://example.com/electronics.jpg",
  "icon": "📱",
  "level": 0,
  "path": "Electronics",
  "status": "active",
  "is_visible": true,
  "is_featured": true,
  "sort_order": 1,
  "metadata": {},
  "created_at": "2025-12-23T10:00:00Z",
  "updated_at": "2025-12-23T10:00:00Z"
}
```

**Create Subcategory Example:**
```json
{
  "name": "Phones",
  "parent_id": "550e8400-e29b-41d4-a716-446655440000",  // Electronics ID
  "description": "Smartphones and feature phones"
}
```

**Response:**
```json
{
  "id": "770e8400-e29b-41d4-a716-446655440000",
  "brand_id": "660e8400-e29b-41d4-a716-446655440000",
  "parent_id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Phones",
  "slug": "phones",
  "level": 1,
  "path": "Electronics > Phones",
  "status": "active",
  ...
}
```

---

### 2. List Categories

Get all categories for a brand (flat list or tree structure).

**Endpoint:** `GET /api/v1/brands/:id/categories`

**Query Parameters:**
- `tree` - Set to `true` for hierarchical tree structure (default: flat list)
- `status` - Filter by status: `active`, `inactive`
- `level` - Filter by level: `0`, `1`, `2`
- `parent_id` - Filter by parent: UUID, `null`/`root` for root categories
- `visible` - Filter visible categories: `true`, `false`
- `include_counts` - Include product counts: `true`, `false`

**Response (Flat List):** `200 OK`
```json
{
  "data": [
    {
      "id": "550e8400-...",
      "name": "Electronics",
      "level": 0,
      "path": "Electronics",
      "parent_id": null,
      "product_count": 45
    },
    {
      "id": "770e8400-...",
      "name": "Phones",
      "level": 1,
      "path": "Electronics > Phones",
      "parent_id": "550e8400-...",
      "product_count": 20
    }
  ],
  "count": 2
}
```

**Response (Tree Structure with ?tree=true):**
```json
{
  "data": [
    {
      "id": "550e8400-...",
      "name": "Electronics",
      "level": 0,
      "children": [
        {
          "id": "770e8400-...",
          "name": "Phones",
          "level": 1,
          "children": [
            {
              "id": "880e8400-...",
              "name": "iPhones",
              "level": 2,
              "children": []
            }
          ]
        }
      ]
    }
  ],
  "count": 1,
  "view": "tree"
}
```

---

### 3. Get Category

Get details of a specific category.

**Endpoint:** `GET /api/v1/brands/:id/categories/:category_id`

**Query Parameters:**
- `include_children` - Include child categories: `true`, `false`
- `include_parent` - Include parent category: `true`, `false`

**Response:** `200 OK`
```json
{
  "id": "770e8400-...",
  "brand_id": "660e8400-...",
  "parent_id": "550e8400-...",
  "name": "Phones",
  "slug": "phones",
  "description": "Smartphones and feature phones",
  "level": 1,
  "path": "Electronics > Phones",
  "status": "active",
  "product_count": 20,
  "breadcrumbs": ["Electronics", "Phones"],
  "parent": {
    "id": "550e8400-...",
    "name": "Electronics"
  },
  "children": [
    {
      "id": "880e8400-...",
      "name": "iPhones"
    }
  ]
}
```

---

### 4. Update Category

Update an existing category.

**Endpoint:** `PUT /api/v1/categories/:category_id`

**Request Body:** (All fields optional)
```json
{
  "name": "Smartphones",
  "description": "Updated description",
  "parent_id": "new-parent-id",  // Move to different parent
  "status": "inactive",
  "is_visible": false,
  "sort_order": 5
}
```

**Response:** `200 OK`
```json
{
  "id": "770e8400-...",
  "name": "Smartphones",
  "path": "Electronics > Smartphones",
  ...
}
```

---

### 5. Delete Category

Delete a category (only if no products or children exist).

**Endpoint:** `DELETE /api/v1/categories/:category_id`

**Response:** `204 No Content` (success)

**Error Response (if products exist):** `400 Bad Request`
```json
{
  "error": "Cannot delete category: 20 product(s) are using this category"
}
```

**Error Response (if children exist):** `400 Bad Request`
```json
{
  "error": "Cannot delete category: 3 subcategory(ies) exist"
}
```

---

### 6. Get Category Children

Get direct children of a category.

**Endpoint:** `GET /api/v1/categories/:category_id/children`

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "880e8400-...",
      "name": "iPhones",
      "level": 2
    },
    {
      "id": "990e8400-...",
      "name": "Android",
      "level": 2
    }
  ],
  "count": 2
}
```

---

### 7. Get Category Products

Get all products in a category.

**Endpoint:** `GET /api/v1/categories/:category_id/products`

**Query Parameters:**
- `status` - Filter by product status: `active`, `inactive`, `draft`

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "product-uuid-1",
      "name": "iPhone 15 Pro",
      "category_id": "880e8400-...",
      "price": 999.99
    }
  ],
  "count": 1,
  "category": {
    "id": "880e8400-...",
    "name": "iPhones",
    "path": "Electronics > Phones > iPhones"
  }
}
```

---

## Product API Updates

### Create Product with Category

**Endpoint:** `POST /api/v1/brands/:id/products`

**Request Body:**
```json
{
  "name": "iPhone 15 Pro",
  "price": 999.99,
  "category_id": "880e8400-...",  // NEW: Link to category
  "category": "Phones",  // LEGACY: Still works (optional string)
  "sku": "IP15P"
}
```

### Update Product Category

**Endpoint:** `PUT /api/v1/products/:product_id`

**Request Body:**
```json
{
  "category_id": "new-category-id",  // Change category
  // OR
  "category_id": "",  // Remove category (set to null)
}
```

### Filter Products by Category

**Endpoint:** `GET /api/v1/brands/:id/products`

**Query Parameters:**
- `category_id` - Filter by category ID (UUID)
- `category_id=null` - Get products without category
- `category` - Filter by legacy string-based category (still works)

**Examples:**
```
GET /api/v1/brands/current/products?category_id=880e8400-...
GET /api/v1/brands/current/products?category_id=null
GET /api/v1/brands/current/products?category=Phones
```

---

## Business Rules

### ✅ Validation Rules

1. **Maximum Depth:** Cannot create more than 3 levels (0, 1, 2)
2. **Parent Validation:** Parent must exist and belong to same brand
3. **Circular Reference:** Category cannot be its own parent
4. **Name Required:** Category name is mandatory
5. **Unique Slug:** Slug must be unique within brand

### 🚫 Deletion Rules

1. **Cannot delete if products exist:** Must remove all products first
2. **Cannot delete if children exist:** Must delete all subcategories first
3. **Database triggers enforce these rules**

### 🔄 Automatic Behaviors

1. **Auto-generate slug:** If not provided, generated from name
2. **Auto-calculate level:** Based on parent's level
3. **Auto-generate path:** Breadcrumb trail (e.g., "Electronics > Phones")
4. **Cascade updates:** Changing parent updates level and path
5. **SET NULL on delete:** Products lose category link if category deleted (though protected)

---

## Migration Guide

### For Existing Products

The old `category` string field is **preserved** and still works:

```json
// OLD WAY (still works)
{
  "name": "Product",
  "category": "Electronics"
}

// NEW WAY (recommended)
{
  "name": "Product",
  "category_id": "550e8400-..."
}

// BOTH (transitional period)
{
  "name": "Product",
  "category": "Electronics",  // Legacy apps
  "category_id": "550e8400-..."  // New apps
}
```

### Migration Strategy

1. **Create category structure** using new API
2. **Link existing products** to new categories
3. **Gradually migrate** frontend to use `category_id`
4. **Keep `category` field** for backward compatibility
5. **Deprecate later** (optional, not required)

---

## Use Cases & Examples

### Use Case 1: E-commerce Store

```
Electronics
├── Computers
│   ├── Laptops
│   └── Desktops
├── Phones
│   ├── iPhones
│   └── Android
└── Accessories

Fashion
├── Men
│   ├── Shirts
│   └── Pants
└── Women
    ├── Dresses
    └── Shoes
```

### Use Case 2: Restaurant Menu

```
Drinks
├── Hot Drinks
│   ├── Coffee
│   └── Tea
└── Cold Drinks
    ├── Soft Drinks
    └── Juices

Food
├── Main Dishes
│   ├── Pasta
│   └── Pizza
└── Desserts
    ├── Ice Cream
    └── Cakes
```

### Use Case 3: Service Business

```
Services
├── Consulting
│   ├── Business Strategy
│   └── IT Consulting
├── Development
│   ├── Web Development
│   └── Mobile Apps
└── Design
    ├── UI/UX Design
    └── Branding
```

---

## Error Codes

| Code | Message | Solution |
|------|---------|----------|
| 400 | "Maximum category depth reached" | Cannot add children to Level 2 |
| 400 | "Category cannot be its own parent" | Choose different parent |
| 400 | "Cannot delete category: X products exist" | Remove products first |
| 400 | "Cannot delete category: X subcategories exist" | Delete children first |
| 404 | "Category not found" | Check category ID |
| 404 | "Parent category not found" | Check parent ID |

---

## Performance Considerations

### Indexes Created

- `brand_id` - Fast brand queries
- `parent_id` - Fast child lookups
- `level` - Level-based filtering
- `slug` - URL-friendly lookups
- `status` - Active/inactive filtering
- Product `category_id` - Fast product filtering

### Query Optimization

- **Flat list:** Single query, O(n) time
- **Tree structure:** Single query + in-memory tree building
- **Product filtering:** Indexed for fast lookups
- **Breadcrumbs:** Cached in `path` field (no joins needed)

---

## Testing Checklist

- [ ] Create root category (Level 0)
- [ ] Create subcategory (Level 1)
- [ ] Create third-level category (Level 2)
- [ ] Try creating fourth level (should fail)
- [ ] Move category to different parent
- [ ] Try deleting category with products (should fail)
- [ ] Try deleting category with children (should fail)
- [ ] Create product with category
- [ ] Update product category
- [ ] Remove product category
- [ ] Filter products by category
- [ ] Get category tree
- [ ] Get breadcrumbs
- [ ] Test with multiple brands (isolation)

---

## Summary

✅ **Multi-level categories** (max 3 levels)  
✅ **Brand-specific** (isolated per brand)  
✅ **Optional** (products can have no category)  
✅ **Protected deletion** (prevents data loss)  
✅ **Automatic hierarchy** (levels, paths, breadcrumbs)  
✅ **Backward compatible** (legacy `category` field preserved)  
✅ **Production ready** (triggers, indexes, validation)

🚀 **Ready to use!**

