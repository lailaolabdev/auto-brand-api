# Category System - Quick Start Guide 🚀

**Ready to use in 5 minutes!**

---

## ✅ What You Got

- **Multi-level categories** (max 3 levels deep)
- **Brand-specific** (each brand has own categories)
- **Optional** (products can have no category)
- **Protected deletion** (can't delete if products exist)
- **Backward compatible** (old `category` string field still works)

---

## 📊 Example Structure

```
Electronics (Level 0)
├── Phones (Level 1)
│   ├── iPhones (Level 2)
│   └── Android (Level 2)
└── Laptops (Level 1)
    ├── MacBooks (Level 2)
    └── Windows (Level 2)
```

---

## 🔧 Quick Setup

### 1. Start Server (Migration Runs Automatically)

```bash
./server
# Migration 003_product_categories.sql runs automatically
```

### 2. Create Root Category

```bash
curl -X POST http://localhost:8080/api/v1/brands/current/categories \
  -H "Authorization: Bearer YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Electronics"}'
```

### 3. Create Subcategory

```bash
curl -X POST http://localhost:8080/api/v1/brands/current/categories \
  -H "Authorization: Bearer YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Phones", "parent_id": "ELECTRONICS_UUID"}'
```

### 4. Link Product to Category

```bash
curl -X POST http://localhost:8080/api/v1/brands/current/products \
  -H "Authorization: Bearer YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "iPhone 15", "price": 999, "category_id": "PHONES_UUID"}'
```

---

## 📱 API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/brands/:id/categories` | Create category |
| GET | `/brands/:id/categories` | List all categories |
| GET | `/brands/:id/categories?tree=true` | Get tree structure |
| GET | `/categories/:id` | Get category details |
| PUT | `/categories/:id` | Update category |
| DELETE | `/categories/:id` | Delete (if no products) |
| GET | `/categories/:id/products` | Products in category |

---

## 🎯 Common Use Cases

### Get Category Tree
```bash
GET /api/v1/brands/current/categories?tree=true
```

### Filter Products by Category
```bash
GET /api/v1/brands/current/products?category_id=CATEGORY_UUID
```

### Get Products Without Category
```bash
GET /api/v1/brands/current/products?category_id=null
```

### Get Category with Product Count
```bash
GET /api/v1/brands/current/categories?include_counts=true
```

---

## ⚠️ Important Rules

1. **Max 3 Levels:** Root (0) → Sub (1) → Sub-sub (2)
2. **Can't Delete with Products:** Remove products first
3. **Can't Delete with Children:** Delete children first
4. **Parent Must Exist:** Verify parent_id before creating

---

## 📚 Documentation Files

- **Full API Docs:** `CATEGORY_SYSTEM_DOCUMENTATION.md`
- **Implementation Details:** `CATEGORY_IMPLEMENTATION_SUMMARY.md`
- **Quick Start:** This file

---

## 🧪 Testing Commands

```bash
# Create root
curl -X POST .../categories -d '{"name": "Electronics"}'

# Create sub
curl -X POST .../categories -d '{"name": "Phones", "parent_id": "UUID"}'

# Get tree
curl .../categories?tree=true

# Link product
curl -X POST .../products -d '{"name": "iPhone", "category_id": "UUID"}'

# Filter products
curl .../products?category_id=UUID
```

---

## ✅ System Status

| Component | Status |
|-----------|--------|
| Database Schema | ✅ Ready |
| Models | ✅ Created |
| Handlers | ✅ Implemented |
| Routes | ✅ Registered |
| Migration | ✅ Available |
| Documentation | ✅ Complete |

---

## 🚀 You're Ready!

Everything is implemented and ready to use. Just start your server and begin creating categories!

**Need help?** Check `CATEGORY_SYSTEM_DOCUMENTATION.md` for detailed API docs.

