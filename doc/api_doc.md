# Digital Artisan API Documentation

**Version:** 2.18.0  
**Base URL:** `http://localhost:8080/api/v1` (Development)  
**Production URL:** `https://your-domain.com/api/v1`

**🎯 REST API Standard:** This API follows industry-standard REST patterns used by Stripe, GitHub, and Shopify.

> 🚀 **v2.18.0 Highlights:** Automatic Webhook Subscription! Connected Facebook Pages now auto-subscribe to receive messages and comments. Manual subscription endpoints for existing pages. Without this, pages won't receive any webhooks!

---

## Table of Contents

1. [Authentication](#authentication)
2. [User](#user)
3. [Brands](#brands)
4. [Brand Logo](#brand-logo)
5. [Products](#products) ⭐ **Auto-Order Support**
6. [Posts](#posts)
7. [Content Plans (AI Marketing Consultant)](#content-plans)
8. [Social Connections](#social-connections) ⭐ **MULTI-PAGE SUPPORT**
9. [AI Chatbot & Webhooks](#ai-chatbot--webhooks)
10. [Conversations](#conversations)
11. [Orders (E-Commerce)](#orders-e-commerce) ⭐ **Auto-Order from Chat**
12. [Payments](#payments)
13. [Analytics Dashboard](#analytics-dashboard)
14. [Notifications (Push)](#notifications-push) ⭐ **Granular Settings**
15. [WebSocket (Real-time)](#websocket-real-time) 🚀 **Redis-Backed, Horizontally Scalable**
16. [Read/Unread Management](#readunread-management) 🆕
17. [Error Codes](#error-codes)
18. [Rate Limiting](#rate-limiting)

---

## 🌟 Response Format Standards

### Success Responses

**Single Resource (POST, PUT, PATCH, GET):**
```json
{
  "id": "uuid",
  "name": "...",
  "created_at": "..."
}
```

**Collections (GET list):**
```json
{
  "data": [...],
  "count": 10
}
```

**Deletions (DELETE):**
```
Status: 204 No Content
(no body)
```

### Error Responses

```json
{
  "error": "Clear error message"
}
```

---

## Authentication

All authenticated endpoints require a Bearer token in the Authorization header:

```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

### 1. Request OTP

Send an OTP code to user's phone number.

**Endpoint:** `POST /auth/request-otp`

**Request:**
```json
{
  "phone_number": "+8562058635474"
}
```

**Supported phone formats:**
- `+8562058635474`
- `+856 20 58635474`
- `856-20-58635474`
- `(856) 20-586-3547`

All formats are normalized to E.164 standard.

**Response:** `200 OK`
```json
{
  "message": "OTP sent successfully",
  "expires_in": "5 minutes",
  "normalized_phone": "+8562058635474"
}
```

**Rate Limiting:**
- Default: 5 requests per hour per phone number
- Status: `429 Too Many Requests` if exceeded

**Response:** `429 Too Many Requests`
```json
{
  "error": "rate limit exceeded: maximum 5 OTP requests per 1 hours",
  "reset_in": "45 minutes"
}
```

**Errors:**
- `400` - Invalid phone number format
- `429` - Rate limit exceeded
- `500` - Failed to send OTP

---

### 2. Verify OTP

Verify OTP code and receive JWT tokens.

**Endpoint:** `POST /auth/verify-otp`

**Request:**
```json
{
  "phone_number": "+8562058635474",
  "code": "161894"
}
```

**Response:** `200 OK`
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "message": "Authentication successful"
}
```

**Token Expiry:**
- Access Token: 60 minutes (default)
- Refresh Token: 720 hours / 30 days (default)

**Attempt Limiting:**
- Default: 3 wrong attempts maximum
- After 3 wrong attempts, OTP is invalidated

**Response:** `401 Unauthorized` (wrong code)
```json
{
  "error": "Invalid OTP code. 2 attempts remaining."
}
```

**Response:** `401 Unauthorized` (max attempts)
```json
{
  "error": "Maximum attempts exceeded. OTP invalidated. Please request a new one."
}
```

**Errors:**
- `400` - Invalid request body or phone format
- `401` - Invalid or expired OTP
- `429` - Maximum attempts exceeded
- `500` - Failed to create user or generate tokens

---

### 3. Refresh Token

Get a new access token using refresh token.

**Endpoint:** `POST /auth/refresh-token`

**Request:**
```json
{
  "refresh_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

**Response:** `200 OK`
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "message": "Token refreshed successfully"
}
```

**Errors:**
- `400` - Invalid request body
- `401` - Invalid or expired refresh token
- `500` - Failed to generate tokens

---

## User

### Get User Context

Get current user information, current brand, and all brands.

**Endpoint:** `GET /me`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "user": {
    "id": "32b84601-0324-4f6e-8222-eea39690c7f7",
    "phone_number": "+8562058635474",
    "current_brand_id": "550e8400-e29b-41d4-a716-446655440000",
    "created_at": "2025-11-27T14:01:10Z",
    "updated_at": "2025-11-27T14:01:10Z"
  },
  "current_brand": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My Coffee Shop",
    "industry": "Food & Beverage",
    "tone": "Friendly",
    "logo_url": "https://s3.amazonaws.com/...",
    "subscription_status": "trial",
    "created_at": "2025-11-27T14:05:00Z",
    "updated_at": "2025-11-27T14:05:00Z"
  },
  "brands": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "name": "My Coffee Shop",
      ...
    },
    {
      "id": "660f9511-f39c-52e5-b827-557766551111",
      "name": "My Bakery",
      ...
    }
  ],
  "total_brands": 2
}
```

**Use Case:**
- Get all user context in one call
- Initialize app with user data
- Show current brand in UI

**Errors:**
- `401` - Unauthorized (missing or invalid token)
- `404` - User not found

---

## Brands

### List Brands

Get all brands for authenticated user.

**Endpoint:** `GET /brands`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
      "name": "My Coffee Shop",
      "industry": "Food & Beverage",
      "tone": "Friendly",
      "logo_url": "https://s3.amazonaws.com/...",
      "subscription_status": "trial",
      "created_at": "2025-11-27T14:05:00Z",
      "updated_at": "2025-11-27T14:05:00Z"
    }
  ],
  "count": 1
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands');
const { data, count } = await response.json();
data.forEach(brand => console.log(brand.id, brand.name));
```

**Errors:**
- `401` - Unauthorized
- `500` - Failed to fetch brands

---

### Get Brand

Get a specific brand by ID.

**Endpoint:** `GET /brands/:id`

**Parameters:**
- `:id` - Brand UUID or "current"

**Examples:**
```bash
# Using specific UUID
GET /brands/550e8400-e29b-41d4-a716-446655440000

# Using "current" keyword (gets user's currently selected brand)
GET /brands/current
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "name": "My Coffee Shop",
  "industry": "Food & Beverage",
  "tone": "Friendly",
  "logo_url": "https://s3.amazonaws.com/...",
  "subscription_status": "trial",
  "created_at": "2025-11-27T14:05:00Z",
  "updated_at": "2025-11-27T14:05:00Z",
  "social_connections": [...]
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current');
const brand = await response.json();
console.log(brand.id, brand.name); // Direct access!
```

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found or access denied

---

### Get Current Brand

Get user's currently selected brand.

**Endpoint:** `GET /brands/current`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "My Coffee Shop",
  "industry": "Food & Beverage",
  "tone": "Friendly",
  "logo_url": "https://s3.amazonaws.com/...",
  "subscription_status": "trial",
  "created_at": "2025-11-27T14:05:00Z",
  "social_connections": [...]
}
```

**Errors:**
- `401` - Unauthorized
- `404` - No current brand selected (user has no brands)

---

### Create Brand

Create a new brand profile.

**Endpoint:** `POST /brands`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "name": "My Coffee Shop",
  "industry": "Food & Beverage",
  "tone": "Friendly",
  "logo_url": "https://example.com/logo.png"
}
```

**Required Fields:**
- `name` (string) - Brand name

**Optional Fields:**
- `industry` (string) - Business industry
- `tone` (string) - Brand tone/voice
- `logo_url` (string) - Logo URL

**Response:** `201 Created` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "name": "My Coffee Shop",
  "industry": "Food & Beverage",
  "tone": "Friendly",
  "logo_url": "https://example.com/logo.png",
  "subscription_status": "trial",
  "created_at": "2025-11-27T14:05:00Z",
  "updated_at": "2025-11-27T14:05:00Z",
  "is_current": true
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands', {
  method: 'POST',
  body: JSON.stringify({ name: 'My Coffee Shop' })
});
const brand = await response.json();
console.log(brand.id); // ✅ Direct access to ID!
console.log(brand.is_current); // ✅ Know if auto-selected
```

**Note:** First brand is automatically selected as current brand (`is_current: true`).

**Errors:**
- `400` - Invalid request body or missing name
- `401` - Unauthorized
- `500` - Failed to create brand

---

### Update Brand

Update an existing brand.

**Endpoint:** `PUT /brands/:id`

**Parameters:**
- `:id` - Brand UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "name": "Updated Coffee Shop Name",
  "industry": "Coffee & Tea",
  "tone": "Professional",
  "logo_url": "https://example.com/new-logo.png"
}
```

**All fields are optional** - only include fields you want to update.

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "name": "Updated Coffee Shop Name",
  "industry": "Coffee & Tea",
  "tone": "Professional",
  "logo_url": "https://example.com/new-logo.png",
  "subscription_status": "trial",
  "created_at": "2025-11-27T14:05:00Z",
  "updated_at": "2025-11-27T14:10:00Z"
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/brands/${brandId}`, {
  method: 'PUT',
  body: JSON.stringify({ name: 'New Name' })
});
const brand = await response.json();
console.log(brand.updated_at); // ✅ See latest timestamp
```

**Errors:**
- `400` - Invalid brand ID or request body
- `401` - Unauthorized
- `404` - Brand not found or access denied
- `500` - Failed to update brand

---

### Delete Brand

Delete a brand and all related data.

**Endpoint:** `DELETE /brands/:id`

**Parameters:**
- `:id` - Brand UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content` ✨ **NO BODY (REST STANDARD)**

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/brands/${brandId}`, {
  method: 'DELETE'
});
if (response.status === 204) {
  console.log('✅ Brand deleted successfully');
}
```

**Cascade Deletion:**
- Brand logo is removed (if set)
- All social connections are removed
- All posts are deleted
- All products are deleted
- All content plans are deleted
- All payment transactions are preserved (for audit)

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found or access denied
- `500` - Failed to delete brand

---

### Select Brand as Current

Set a brand as the user's currently selected brand.

**Endpoint:** `POST /brands/:id/select`

**Parameters:**
- `:id` - Brand UUID to select

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "name": "My Coffee Shop",
  "industry": "Food & Beverage",
  "tone": "Friendly",
  "logo_url": "https://s3.amazonaws.com/...",
  "subscription_status": "trial",
  "created_at": "2025-11-27T14:05:00Z",
  "updated_at": "2025-11-27T14:05:00Z"
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/brands/${brandId}/select`, {
  method: 'POST'
});
const brand = await response.json();
console.log(brand.name); // ✅ Direct access to selected brand
```

**Use Case:**
- User switches between multiple brands (like Facebook Pages)
- Selection persists across all devices
- All `/brands/current/*` calls now use this brand

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found or access denied
- `500` - Failed to select brand

---

## Brand Logo

### 📸 Brand Logo Management (Simplified)

> ⚠️ **BREAKING CHANGE (v2.11.0):** The old Assets API has been **removed**. Use the new simplified Logo endpoints below. For product images, use the [Products API](#products) with `image_url` and `images` fields.

**Why the change?**
- 🎯 **Clearer API** - Logo upload is separate from product images
- 🚀 **Simpler** - No confusion between "assets" and "products"
- ✅ **Product images** - Now stored directly on products (where they belong)

| Old API (REMOVED) | New API |
|-------------------|---------|
| `POST /brands/:id/assets` (type=logo) | `POST /brands/:id/logo` |
| `POST /brands/:id/assets` (type=product) | Use `POST /brands/:id/products` with `image_url` |
| `GET /brands/:id/assets` | Logo: `GET /brands/:id` (check `logo_url`) |
| `DELETE /brands/:id/assets/:id` | `DELETE /brands/:id/logo` |

---

### Upload Logo

Upload or replace a brand's logo.

**Endpoint:** `POST /brands/:id/logo`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: multipart/form-data
```

**Form Data:**
- `file` (file) - Image file (required, max 5MB)

**Example using cURL:**
```bash
curl -X POST http://localhost:8080/api/v1/brands/current/logo \
  -H "Authorization: Bearer YOUR_TOKEN" \
  -F "file=@/path/to/logo.png"
```

**Response:** `200 OK`
```json
{
  "message": "Logo uploaded successfully",
  "logo_url": "https://s3.amazonaws.com/bucket/brands/brand-uuid/logo/logo.png",
  "brand": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My Coffee Shop",
    "industry": "Food & Beverage",
    "tone": "friendly",
    "logo_url": "https://s3.amazonaws.com/bucket/brands/brand-uuid/logo/logo.png",
    "subscription_status": "trial",
    "created_at": "2025-11-27T14:05:00Z",
    "updated_at": "2025-12-05T10:30:00Z"
  }
}
```

**Frontend access:**
```javascript
const formData = new FormData();
formData.append('file', logoFile);

const response = await fetch('/api/v1/brands/current/logo', {
  method: 'POST',
  headers: { 'Authorization': `Bearer ${token}` },
  body: formData
});
const { logo_url, brand } = await response.json();
console.log('New logo URL:', logo_url);
```

**File Requirements:**
- Max size: 5MB
- Supported formats: JPG, PNG, GIF, WebP

**Behavior:**
- Brand's `logo_url` is updated with new URL
- Old logo is replaced (old file cleaned up from S3)
- Files stored in S3: `brands/{brand_id}/logo/`

**Errors:**
- `400` - No file uploaded, invalid brand ID, or file too large
- `401` - Unauthorized
- `404` - Brand not found
- `500` - Failed to upload to S3 or update brand
- `503` - S3 service not available

---

### Delete Logo

Remove a brand's logo.

**Endpoint:** `DELETE /brands/:id/logo`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content` ✨ **NO BODY (REST STANDARD)**

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current/logo', {
  method: 'DELETE',
  headers: { 'Authorization': `Bearer ${token}` }
});
if (response.status === 204) {
  console.log('✅ Logo deleted successfully');
}
```

**Behavior:**
- Brand's `logo_url` is cleared (set to empty string)
- S3 file is cleaned up

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found or brand has no logo
- `500` - Failed to delete logo

---

### Get Brand Logo

To get the current logo URL, simply fetch the brand:

```javascript
// Get logo from brand object
const response = await fetch('/api/v1/brands/current', {
  headers: { 'Authorization': `Bearer ${token}` }
});
const brand = await response.json();
console.log('Logo URL:', brand.logo_url); // May be empty string if no logo
```

---

### Migration Guide (Assets → Logo + Products)

**Before (Old Assets API):**
```javascript
// ❌ OLD - No longer works
const formData = new FormData();
formData.append('file', logoFile);
formData.append('type', 'logo');
await fetch('/api/v1/brands/current/assets', { method: 'POST', body: formData });

// ❌ OLD - No longer works
const formData = new FormData();
formData.append('file', productImage);
formData.append('type', 'product');
await fetch('/api/v1/brands/current/assets', { method: 'POST', body: formData });
```

**After (New Simplified API):**
```javascript
// ✅ NEW - Upload logo
const formData = new FormData();
formData.append('file', logoFile);
await fetch('/api/v1/brands/current/logo', { 
  method: 'POST', 
  headers: { 'Authorization': `Bearer ${token}` },
  body: formData 
});

// ✅ NEW - Add product with image URL
// (Upload image to S3 first or use external URL)
await fetch('/api/v1/brands/current/products', {
  method: 'POST',
  headers: { 
    'Authorization': `Bearer ${token}`,
    'Content-Type': 'application/json'
  },
  body: JSON.stringify({
    name: 'Caramel Latte',
    price: 35000,
    image_url: 'https://your-cdn.com/product.jpg',
    images: ['https://cdn.com/img1.jpg', 'https://cdn.com/img2.jpg']
  })
});
```

---

## Products

### 🛍️ Product Catalog Management

Manage your brand's product catalog. All fields are **OPTIONAL** - add as much or as little information as you want. Perfect for brands that want to:
- Quickly add products with just images
- Create detailed product listings with prices
- Let AI generate product-specific content
- **🆕 Enable auto-order from chat using product codes**

**Key Features:**
- ✅ All fields optional (name, price, description, images)
- ✅ Fast product creation (just upload image if you want)
- ✅ AI automatically uses products in content generation
- ✅ Support for multiple currencies
- ✅ Product categories and tags
- ✅ **🆕 Product codes (SKU) for auto-order system**
- ✅ **🆕 Stock/inventory management**
- ✅ **🆕 Low stock alerts**

---

### Create Product

Add a new product to your brand's catalog.

**Endpoint:** `POST /brands/:id/products`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "name": "Caramel Latte",
  "description": "Our signature caramel latte made with premium espresso and real caramel",
  "price": 4.50,
  "currency": "USD",
  "image_url": "https://s3.amazonaws.com/.../caramel-latte.jpg",
  "images": [
    "https://s3.amazonaws.com/.../latte-1.jpg",
    "https://s3.amazonaws.com/.../latte-2.jpg"
  ],
  "category": "Beverages",
  "sku": "LAT-CAR-001",
  "status": "active",
  "tags": ["coffee", "latte", "caramel", "hot-drinks"],
  "metadata": {
    "calories": "240",
    "size": "16oz"
  }
}
```

**ALL Fields are Optional:**
- `name` (string) - Product name (OPTIONAL)
- `description` (string) - Product details (OPTIONAL)
- `price` (number) - Product price (OPTIONAL)
- `currency` (string) - Currency code: USD, LAK, THB, etc. (default: LAK)
- `image_url` (string) - Main product image URL (OPTIONAL)
- `images` (array) - Additional product images (OPTIONAL)
- `category` (string) - Product category (OPTIONAL)
- `sku` (string) - 🆕 **Product code for auto-order** (e.g., "AA01", "SKU-123")
- `product_code` (string) - 🆕 Alias for SKU
- `barcode` (string) - EAN/UPC barcode (OPTIONAL)
- `status` (string) - "active", "inactive", "draft", "out_of_stock" (default: active)
- `tags` (array) - Tags for filtering (OPTIONAL)
- `metadata` (object) - Custom data (OPTIONAL)

**🆕 Inventory Fields:**
- `stock_quantity` (int) - Current stock quantity (default: 0 = unlimited)
- `track_inventory` (bool) - Enable stock tracking (default: false)
- `low_stock_alert` (int) - Alert when stock below this (default: 5)
- `allow_backorder` (bool) - Allow orders when out of stock (default: false)

**Minimal Example (just an image):**
```json
{
  "image_url": "https://s3.amazonaws.com/.../product.jpg"
}
```

**Response:** `201 Created` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "product-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Caramel Latte",
  "description": "Our signature caramel latte...",
  "price": 4.50,
  "currency": "USD",
  "image_url": "https://s3.amazonaws.com/.../caramel-latte.jpg",
  "images": ["https://s3.amazonaws.com/.../latte-1.jpg"],
  "category": "Beverages",
  "sku": "LAT-CAR-001",
  "status": "active",
  "tags": ["coffee", "latte", "caramel"],
  "metadata": {"calories": "240"},
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T14:40:00Z"
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current/products', {
  method: 'POST',
  body: JSON.stringify({ 
    name: 'Caramel Latte',
    price: 4.50
  })
});
const product = await response.json();
console.log(product.id); // ✅ Direct access to ID!
```

**Use Cases:**
1. **Quick Add** - Just upload image for fast promotion
2. **Full Details** - Add complete product information
3. **E-commerce** - Include prices for promotional content
4. **AI Content** - Products automatically used in post generation

**Errors:**
- `400` - Invalid brand ID or request body
- `401` - Unauthorized
- `404` - Brand not found
- `500` - Failed to create product

---

### List Products

Get all products for a brand.

**Endpoint:** `GET /brands/:id/products`

**Parameters:**
- `:id` - Brand UUID or "current"

**Query Parameters:**
- `status` (optional) - Filter by status: "active", "inactive", "draft"
- `category` (optional) - Filter by category

**Examples:**
```bash
# Get all products for current brand
GET /brands/current/products

# Get only active products
GET /brands/current/products?status=active

# Get products by category
GET /brands/current/products?category=Beverages
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **USES "data" KEY**
```json
{
  "data": [
    {
      "id": "product-uuid-1",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "name": "Caramel Latte",
      "description": "Our signature caramel latte...",
      "price": 4.50,
      "currency": "USD",
      "image_url": "https://s3.amazonaws.com/.../latte.jpg",
      "category": "Beverages",
      "status": "active",
      "created_at": "2025-11-27T14:40:00Z"
    },
    {
      "id": "product-uuid-2",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "name": "Chocolate Muffin",
      "price": 3.00,
      "currency": "USD",
      "image_url": "https://s3.amazonaws.com/.../muffin.jpg",
      "category": "Bakery",
      "status": "active",
      "created_at": "2025-11-27T14:45:00Z"
    }
  ],
  "count": 2
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current/products');
const { data, count } = await response.json();
console.log(`Found ${count} products`);
data.forEach(product => {
  if (product.price) {
    console.log(`${product.name}: $${product.price}`);
  }
});
```

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found
- `500` - Failed to fetch products

---

### Get Product

Get details of a specific product.

**Endpoint:** `GET /products/:product_id`

**Parameters:**
- `:product_id` - Product UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "product-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Caramel Latte",
  "description": "Our signature caramel latte made with premium espresso and real caramel",
  "price": 4.50,
  "currency": "USD",
  "image_url": "https://s3.amazonaws.com/.../latte.jpg",
  "images": ["https://s3.amazonaws.com/.../latte-1.jpg"],
  "category": "Beverages",
  "sku": "LAT-CAR-001",
  "status": "active",
  "tags": ["coffee", "latte", "caramel"],
  "metadata": {"calories": "240"},
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T14:40:00Z",
  "brand": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My Coffee Shop"
  }
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/products/${productId}`);
const product = await response.json();
console.log(product.name, product.price);
```

**Errors:**
- `400` - Invalid product ID
- `401` - Unauthorized
- `403` - Access denied (not your brand's product)
- `404` - Product not found
- `500` - Internal error

---

### Update Product

Update an existing product.

**Endpoint:** `PUT /products/:product_id`

**Parameters:**
- `:product_id` - Product UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "name": "Caramel Latte Supreme",
  "price": 5.00,
  "description": "Updated description",
  "status": "active"
}
```

**All fields are optional** - only include fields you want to update.

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "product-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Caramel Latte Supreme",
  "description": "Updated description",
  "price": 5.00,
  "currency": "USD",
  "image_url": "https://s3.amazonaws.com/.../latte.jpg",
  "category": "Beverages",
  "status": "active",
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T15:00:00Z"
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/products/${productId}`, {
  method: 'PUT',
  body: JSON.stringify({ price: 5.00 })
});
const product = await response.json();
console.log(product.updated_at); // ✅ See latest timestamp
```

**Errors:**
- `400` - Invalid product ID or request body
- `401` - Unauthorized
- `403` - Access denied
- `404` - Product not found
- `500` - Failed to update product

---

### Delete Product

Delete a product from the catalog.

**Endpoint:** `DELETE /products/:product_id`

**Parameters:**
- `:product_id` - Product UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content` ✨ **NO BODY (REST STANDARD)**

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/products/${productId}`, {
  method: 'DELETE'
});
if (response.status === 204) {
  console.log('✅ Product deleted successfully');
}
```

**Behavior:**
- Product is permanently deleted
- AI will no longer reference this product in content generation
- Does not affect existing posts that mention the product

---

### Get Product by Code 🆕

Find a product by its SKU or product_code. **Used by the auto-order system.**

**Endpoint:** `GET /brands/:id/products/by-code/:code`

**Parameters:**
- `:id` - Brand UUID or "current"
- `:code` - Product SKU or product_code (case insensitive)

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "product-uuid",
  "brand_id": "brand-uuid",
  "name": "Caramel Latte",
  "sku": "AA01",
  "product_code": "AA01",
  "price": 15000,
  "currency": "LAK",
  "stock_quantity": 50,
  "track_inventory": true,
  "...": "other fields"
}
```

**Error:** `404 Not Found`
```json
{
  "error": "Product not found with code: XYZ99"
}
```

---

### Search Products 🆕

Search products by name, SKU, or product_code.

**Endpoint:** `GET /brands/:id/products/search?q=search_term`

**Parameters:**
- `:id` - Brand UUID or "current"
- `q` (required) - Search query

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "product-uuid",
      "name": "Caramel Latte",
      "sku": "AA01",
      "price": 15000,
      "...": "other fields"
    }
  ],
  "count": 1,
  "query": "AA01"
}
```

---

### Update Stock 🆕

Update product stock quantity.

**Endpoint:** `PATCH /products/:product_id/stock`

**Parameters:**
- `:product_id` - Product UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "quantity": 10,
  "operation": "add"
}
```

**Operations:**
- `"set"` - Set stock to exact quantity
- `"add"` - Add to current stock
- `"subtract"` - Subtract from current stock

**Response:** `200 OK`
```json
{
  "id": "product-uuid",
  "name": "Caramel Latte",
  "stock_quantity": 60,
  "status": "active",
  "...": "other fields"
}
```

**Notes:**
- Stock cannot go below 0 (will be set to 0)
- If stock reaches 0 and `track_inventory=true` and `allow_backorder=false`, status changes to `"out_of_stock"`
- If stock is restored, status changes back to `"active"`

**Errors:**
- `400` - Invalid product ID
- `401` - Unauthorized
- `403` - Access denied
- `404` - Product not found
- `500` - Failed to delete product

---

### 🤖 AI Integration with Products

When you have products in your catalog:

1. **Automatic Product Mentions**
   - AI automatically references products in captions
   - Product names and prices are naturally incorporated
   - Especially effective for "product_highlights" theme

2. **Smart Product Selection**
   - AI selects relevant products based on content theme
   - Rotates products to give each one exposure
   - Considers product status (only uses "active" products)

3. **Price Integration**
   - Promotional posts can include pricing
   - AI formats prices based on currency
   - Works well for sales and special offers

4. **Example Generated Content**

**Without Products:**
```
"Start your day right with our amazing coffee! ☕
Perfect for coffee lovers everywhere.
#Coffee #MorningCoffee"
```

**With Products (Caramel Latte - $4.50):**
```
"Try our Caramel Latte for just $4.50! ☕✨
Made with premium espresso and real caramel.
Your perfect morning pick-me-up!
#CaramelLatte #CoffeeLovers #MorningCoffee"
```

---

### Real-World Product Examples

**Example 1: Coffee Shop (Full Details)**
```json
{
  "name": "Caramel Latte",
  "description": "Premium espresso with caramel syrup",
  "price": 4.50,
  "currency": "USD",
  "image_url": "https://...",
  "category": "Beverages",
  "tags": ["coffee", "latte", "caramel"]
}
```

**Example 2: Restaurant (Quick Add)**
```json
{
  "image_url": "https://.../new-dish.jpg",
  "name": "Special of the Day"
}
```

**Example 3: Retail (E-commerce Ready)**
```json
{
  "name": "Summer Dress",
  "description": "Floral print, 100% cotton",
  "price": 89.99,
  "currency": "USD",
  "image_url": "https://.../dress-front.jpg",
  "images": [
    "https://.../dress-back.jpg",
    "https://.../dress-detail.jpg"
  ],
  "category": "Women's Clothing",
  "sku": "DRESS-SUM-001",
  "tags": ["summer", "dress", "floral", "cotton"],
  "metadata": {
    "sizes": ["XS", "S", "M", "L", "XL"],
    "colors": ["Blue", "Pink", "Yellow"]
  }
}
```

**Example 4: Service Business (No Price)**
```json
{
  "name": "Hair Cut & Style",
  "description": "Professional haircut with styling",
  "image_url": "https://.../haircut.jpg",
  "category": "Services"
}
```

---

## Posts

### List Posts

Get all posts for authenticated user.

**Endpoint:** `GET /posts`

**Query Parameters:**
- `brand_id` (optional) - Filter by brand UUID
- `status` (optional) - Filter by status: "draft", "approved", "posted", "failed", "paused"
- `platform` (optional) - Filter by platform: "facebook", "instagram", "tiktok"
- `content_plan_id` (optional) - Filter by content plan UUID ⭐ **NEW**

**Examples:**
```bash
# Get all posts
GET /posts

# Get only draft posts
GET /posts?status=draft

# Get posts for specific brand
GET /posts?brand_id=550e8400-e29b-41d4-a716-446655440000

# Get approved Facebook posts
GET /posts?status=approved&platform=facebook

# ⭐ NEW: Get all posts from a specific content plan
GET /posts?content_plan_id=plan-uuid
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **USES "data" KEY**
```json
{
  "data": [
    {
      "id": "post-uuid",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "scheduled_time": "2025-12-01T10:00:00Z",
      "status": "draft",
      "image_url": "https://s3.amazonaws.com/.../post-image.jpg",
      "caption": "Check out our new coffee blend!",
      "platform_target": "facebook",
      "external_post_id": null,
      "created_at": "2025-11-27T14:20:00Z",
      "updated_at": "2025-11-27T14:20:00Z",
      "brand": {
        "id": "550e8400-e29b-41d4-a716-446655440000",
        "name": "My Coffee Shop"
      }
    }
  ],
  "count": 1
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/posts?status=draft');
const { data, count } = await response.json();
data.forEach(post => console.log(post.id, post.caption));
```

**Post Status:**
- `draft` - Created but not approved
- `approved` - Approved, waiting for scheduled time
- `posted` - Successfully posted to social media
- `failed` - Failed to post

**Errors:**
- `401` - Unauthorized
- `500` - Failed to fetch posts

---

### Create Post

Create a new social media post.

**Endpoint:** `POST /posts`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "scheduled_time": "2025-12-01T10:00:00Z",
  "caption": "Check out our new coffee blend!",
  "platform_target": "facebook",
  "image_url": "https://s3.amazonaws.com/.../image.jpg"
}
```

**Required Fields:**
- `brand_id` (string) - Brand UUID
- `scheduled_time` (string) - ISO 8601 datetime (must be in future)
- `platform_target` (string) - "facebook", "instagram", or "tiktok"

**Optional Fields:**
- `caption` (string) - Post caption
- `image_url` (string) - Image URL

**Response:** `201 Created` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "post-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "scheduled_time": "2025-12-01T10:00:00Z",
  "status": "draft",
  "caption": "Check out our new coffee blend!",
  "platform_target": "facebook",
  "image_url": "https://s3.amazonaws.com/.../image.jpg",
  "created_at": "2025-11-27T14:20:00Z",
  "updated_at": "2025-11-27T14:20:00Z",
  "brand": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My Coffee Shop"
  }
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/posts', {
  method: 'POST',
  body: JSON.stringify(postData)
});
const post = await response.json();
console.log(post.id); // ✅ Direct access to ID!
```

**Validation:**
- Scheduled time must be in the future
- Platform must be "facebook", "instagram", or "tiktok"
- Brand must belong to authenticated user

**Errors:**
- `400` - Invalid request or validation failed
- `401` - Unauthorized
- `404` - Brand not found
- `500` - Failed to create post

---

### Get Post

Get a specific post by ID.

**Endpoint:** `GET /posts/:id`

**Parameters:**
- `:id` - Post UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "post-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "scheduled_time": "2025-12-01T10:00:00Z",
  "status": "draft",
  "caption": "Check out our new coffee blend!",
  "platform_target": "facebook",
  "image_url": "https://s3.amazonaws.com/.../image.jpg",
  "external_post_id": null,
  "created_at": "2025-11-27T14:20:00Z",
  "updated_at": "2025-11-27T14:20:00Z",
  "brand": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My Coffee Shop"
  }
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/posts/${postId}`);
const post = await response.json();
console.log(post.caption, post.status); // ✅ Direct access
```

**Errors:**
- `400` - Invalid post ID
- `401` - Unauthorized
- `404` - Post not found or access denied
- `500` - Internal error

---

### Update Post

Update an existing post.

**Endpoint:** `PUT /posts/:id`

**Parameters:**
- `:id` - Post UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "scheduled_time": "2025-12-02T10:00:00Z",
  "caption": "Updated caption!",
  "platform_target": "instagram",
  "image_url": "https://s3.amazonaws.com/.../new-image.jpg",
  "status": "draft"
}
```

**All fields are optional** - only include fields to update.

**Restrictions:**
- Cannot update posts with status "posted"
- Scheduled time must be in future if provided

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "post-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "scheduled_time": "2025-12-02T10:00:00Z",
  "caption": "Updated caption!",
  "platform_target": "instagram",
  "image_url": "https://s3.amazonaws.com/.../new-image.jpg",
  "status": "draft",
  "created_at": "2025-11-27T14:20:00Z",
  "updated_at": "2025-11-27T14:25:00Z",
  "brand": {...}
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/posts/${postId}`, {
  method: 'PUT',
  body: JSON.stringify({ caption: 'New caption' })
});
const post = await response.json();
console.log(post.updated_at); // ✅ See latest timestamp
```

**Errors:**
- `400` - Invalid request or cannot update posted post
- `401` - Unauthorized
- `404` - Post not found
- `500` - Failed to update post

---

### Approve Post

Approve a draft post for publishing.

**Endpoint:** `PATCH /posts/:id/approve`

**Parameters:**
- `:id` - Post UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "post-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "scheduled_time": "2025-12-01T10:00:00Z",
  "status": "approved",
  "caption": "Check out our new coffee blend!",
  "platform_target": "facebook",
  "image_url": "https://s3.amazonaws.com/.../image.jpg",
  "created_at": "2025-11-27T14:20:00Z",
  "updated_at": "2025-11-27T14:30:00Z",
  "brand": {...}
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/posts/${postId}/approve`, {
  method: 'PATCH'
});
const post = await response.json();
console.log(post.status); // ✅ "approved"
```

**Behavior:**
- Changes status from "draft" to "approved"
- Post will be published at scheduled_time by background job
- Only draft posts can be approved

**Errors:**
- `400` - Post is not in draft status
- `401` - Unauthorized
- `404` - Post not found
- `500` - Failed to approve post

---

### Regenerate Post (AI)

Trigger AI to regenerate content for a post.

**Endpoint:** `POST /posts/:id/regenerate`

**Parameters:**
- `:id` - Post UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "message": "Post regeneration queued. AI will generate new content shortly.",
  "post": {
    "id": "post-uuid",
    ...
  }
}
```

**Behavior:**
- Only works for draft posts
- Queues AI job to regenerate content
- New caption and image will be generated

**Requires:**
- GEMINI_API_KEY must be configured
- Brand must have proper context (industry, tone)

**Errors:**
- `400` - Post is not in draft status
- `401` - Unauthorized
- `404` - Post not found
- `500` - Failed to queue regeneration

---

### Delete Post

Delete a post.

**Endpoint:** `DELETE /posts/:id`

**Parameters:**
- `:id` - Post UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content` ✨ **NO BODY (REST STANDARD)**

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/posts/${postId}`, {
  method: 'DELETE'
});
if (response.status === 204) {
  console.log('✅ Post deleted successfully');
}
```

**Errors:**
- `400` - Invalid post ID
- `401` - Unauthorized
- `404` - Post not found
- `500` - Failed to delete post

---

### Bulk Approve Posts ⭐ **NEW**

Approve multiple posts at once.

**Endpoint:** `POST /posts/bulk-approve`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "post_ids": [
    "post-uuid-1",
    "post-uuid-2",
    "post-uuid-3"
  ]
}
```

**Response:** `200 OK`
```json
{
  "success": ["post-uuid-1", "post-uuid-3"],
  "failed": ["post-uuid-2"],
  "total": 3,
  "approved": 2
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/posts/bulk-approve', {
  method: 'POST',
  body: JSON.stringify({
    post_ids: selectedPostIds
  })
});
const result = await response.json();
console.log(`✅ Approved ${result.approved}/${result.total} posts`);
```

**Behavior:**
- Only draft posts can be approved
- Posts are approved individually
- Failed posts are reported in response
- Partial success is allowed (some succeed, some fail)

**Common Failure Reasons:**
- Post not found
- Access denied (not your post)
- Post not in draft status
- Invalid UUID format

**Errors:**
- `400` - Invalid request body or empty post_ids
- `401` - Unauthorized

---

### Bulk Delete Posts ⭐ **NEW**

Delete multiple posts at once.

**Endpoint:** `POST /posts/bulk-delete`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "post_ids": [
    "post-uuid-1",
    "post-uuid-2",
    "post-uuid-3"
  ]
}
```

**Response:** `200 OK`
```json
{
  "success": ["post-uuid-1", "post-uuid-2", "post-uuid-3"],
  "failed": [],
  "total": 3,
  "deleted": 3
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/posts/bulk-delete', {
  method: 'POST',
  body: JSON.stringify({
    post_ids: selectedPostIds
  })
});
const result = await response.json();
console.log(`✅ Deleted ${result.deleted}/${result.total} posts`);
if (result.failed.length > 0) {
  console.log(`⚠️ Failed to delete: ${result.failed.join(', ')}`);
}
```

**Behavior:**
- Posts can be deleted in any status
- Posts are deleted individually
- Failed deletions are reported in response
- Partial success is allowed

**Warning:** Bulk deletion is permanent and cannot be undone!

**Errors:**
- `400` - Invalid request body or empty post_ids
- `401` - Unauthorized

---

## Content Plans

### 🎨 AI-Powered Marketing Consultant

Content Plans allow you to generate complete content strategies with AI. Think of it as hiring a professional social media manager - you provide your goals and target audience, AI creates a complete posting schedule with captions and images.

⚡ **NEW: Asynchronous Generation** - No more timeouts! Plans are processed in the background with real-time progress tracking.

**Use Cases:**
- Launch new product campaigns
- Maintain consistent brand presence
- Scale content creation without hiring
- Test different marketing strategies

**Packages:**
- **7 Days** - Quick campaigns (7-14 posts) → ~30-45 seconds
- **1 Month** - Monthly strategy (30 posts) → ~1.5-2 minutes
- **3 Months** - Quarterly plan (90 posts) → ~4-5 minutes
- **6 Months** - Long-term strategy (180 posts) → ~8-10 minutes

**How It Works:**
1. **POST** to create plan → Returns `202 Accepted` instantly (< 1 second)
2. **Poll** for progress → Get real-time updates every 2 seconds
3. **Complete** → Review and approve 30+ AI-generated posts

✅ **No frontend timeout issues!** The API returns immediately and processing happens in the background.

---

### Create Content Plan ⚡ **ASYNC API**

Generate an AI-powered content strategy with bulk posts. **This is an asynchronous operation** - the endpoint returns immediately with status `queued`, and posts are generated in the background.

**Endpoint:** `POST /brands/:id/content-plan`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "goals": ["increase_awareness", "drive_sales"],
  "content_themes": ["product_highlights", "brand_story", "tips"],
  "target_audience": "Young professionals, 25-35, coffee enthusiasts",
  "posting_times": ["08:00", "14:00"],
  "duration": "1_month",
  "posts_count": 30
}
```

**Required Fields:**
- `goals` (array) - Marketing goals
  - Options: `"increase_awareness"`, `"drive_sales"`, `"engage_community"`, `"educate_audience"`, `"showcase_products"`
- `content_themes` (array) - Content types to include
  - Options: `"product_highlights"`, `"brand_story"`, `"tips"`, `"behind_the_scenes"`, `"customer_testimonials"`, `"promotional"`, `"educational"`, `"community"`
- `target_audience` (string) - Description of target audience
- `posting_times` (array) - Times to post (format: "HH:MM" in 24-hour)
- `duration` (string) - Campaign duration
  - Options: `"7_days"`, `"1_month"`, `"3_months"`, `"6_months"`
- `posts_count` (number) - Number of posts to generate (1-200)

**Response:** `202 Accepted` ⚡ **IMMEDIATE RESPONSE (< 1 second)**
```json
{
  "id": "plan-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "queued",
  "posts_count": 30,
  "estimated_duration_seconds": 90,
  "start_date": "2025-11-28T00:00:00Z",
  "end_date": "2025-12-27T23:59:59Z",
  "created_at": "2025-11-27T14:40:00Z",
  "message": "Content plan queued for generation. Poll status endpoint for updates."
}
```

**Frontend access:**
```javascript
// Step 1: Create plan (returns immediately!)
const response = await fetch('/api/v1/brands/current/content-plan', {
  method: 'POST',
  headers: {
    'Authorization': `Bearer ${token}`,
    'Content-Type': 'application/json'
  },
  body: JSON.stringify({
    goals: ['increase_awareness', 'drive_sales'],
    content_themes: ['product_highlights', 'tips'],
    target_audience: 'Young professionals, 25-35',
    posting_times: ['10:00', '15:00'],
    duration: '1_month',
    posts_count: 30
  })
});

const plan = await response.json();
console.log(plan.id); // ✅ Plan ID
console.log(plan.status); // ✅ "queued"
console.log(plan.estimated_duration_seconds); // ✅ 90 seconds

// Step 2: Poll for progress every 2 seconds
const pollProgress = async (planId) => {
  const response = await fetch(`/api/v1/content-plans/${planId}`, {
    headers: { 'Authorization': `Bearer ${token}` }
  });
  const plan = await response.json();
  
  console.log(`Status: ${plan.status}`);
  console.log(`Progress: ${plan.posts_generated}/${plan.posts_count} (${plan.progress_percentage}%)`);
  
  if (plan.status === 'generating') {
    console.log(`ETA: ${plan.estimated_seconds_remaining} seconds`);
    console.log(`Current theme: ${plan.current_theme}`);
  }
  
  if (plan.status === 'completed') {
    console.log('✅ Generation complete!');
    return plan;
  }
  
  if (plan.status === 'failed') {
    console.error('❌ Generation failed:', plan.error_message);
    return null;
  }
  
  // Continue polling
  await new Promise(resolve => setTimeout(resolve, 2000));
  return pollProgress(planId);
};

await pollProgress(plan.id);
```

**Asynchronous Flow:**

1. **POST Request** → Returns `202 Accepted` immediately (< 1 second)
   - Plan created with status: `"queued"`
   - Returns plan ID and estimated duration
   - No timeout issues!

2. **Background Processing** → Worker picks up job
   - Status changes to `"generating"`
   - Posts generated one by one
   - Progress updated after each post

3. **Poll for Updates** → Frontend checks progress
   - Poll `GET /content-plans/:plan_id` every 2 seconds
   - See real-time progress: `13/30 (43%)`
   - Get ETA: `estimated_seconds_remaining`
   - Know current theme being generated

4. **Completion** → Status becomes `"completed"`
   - All posts generated successfully
   - Ready to review and approve
   - Total generation time recorded

**Status Values:**
- `queued` - Waiting for worker to pick up (initial state)
- `generating` - AI is currently generating posts
- `completed` - All posts generated successfully ✅
- `failed` - Generation failed (check `error_message`)
- `cancelled` - Plan was cancelled by user
- `paused` - Plan was paused (see pause endpoint)

**Progress Tracking Fields:**

When polling `GET /content-plans/:plan_id`, you'll receive:

```json
{
  "id": "plan-uuid",
  "status": "generating",
  "posts_count": 30,
  "posts_generated": 13,
  "progress_percentage": 43,
  "current_theme": "product_highlights",
  "estimated_seconds_remaining": 68,
  "started_at": "2025-11-27T14:40:05Z",
  "generation_duration_seconds": null
}
```

**Estimated Generation Time:**
- **7-14 posts:** ~30-45 seconds
- **30 posts:** ~1.5-2 minutes
- **90 posts:** ~4-5 minutes
- **180 posts:** ~8-10 minutes

⚡ **Frontend never experiences timeout!** The API returns instantly and you poll for progress.

**Generated Posts:**
- All start with status: "draft"
- Can be edited individually
- Can be approved individually or in bulk
- Can be deleted if not needed

**Error Handling:**

If generation fails, plan will have:
```json
{
  "status": "failed",
  "error_message": "AI service rate limit exceeded",
  "error_code": "AI_RATE_LIMIT",
  "failed_at": "2025-11-27T14:42:00Z",
  "retry_count": 1,
  "max_retries": 3
}
```

**Auto Retry:** Failed plans are automatically retried up to 3 times for transient errors.

**Errors:**
- `400` - Invalid request, duration, or posts count
- `401` - Unauthorized
- `404` - Brand not found

---

### List Content Plans

Get all content plans for a brand.

**Endpoint:** `GET /brands/:id/content-plans`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **USES "data" KEY**
```json
{
  "data": [
    {
      "id": "plan-uuid-1",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "goals": ["increase_awareness"],
      "content_themes": ["product_highlights", "tips"],
      "duration": "1_month",
      "posts_count": 30,
      "start_date": "2025-11-01T00:00:00Z",
      "end_date": "2025-11-30T23:59:59Z",
      "status": "completed",
      "created_at": "2025-11-01T10:00:00Z"
    },
    {
      "id": "plan-uuid-2",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "goals": ["drive_sales"],
      "content_themes": ["promotional", "product_highlights"],
      "duration": "7_days",
      "posts_count": 14,
      "start_date": "2025-12-01T00:00:00Z",
      "end_date": "2025-12-07T23:59:59Z",
      "status": "completed",
      "created_at": "2025-12-01T09:00:00Z"
    }
  ],
  "count": 2
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current/content-plans');
const { data, count } = await response.json();
console.log(`Found ${count} content plans`);
data.forEach(plan => {
  console.log(`${plan.duration}: ${plan.posts_count} posts`);
});
```

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found
- `500` - Failed to fetch plans

---

### Get Content Plan

Get details of a specific content plan, including real-time progress.

**Endpoint:** `GET /content-plans/:plan_id`

**Parameters:**
- `:plan_id` - Plan UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**

**Example 1: Queued Plan**
```json
{
  "id": "plan-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "goals": ["increase_awareness", "drive_sales"],
  "content_themes": ["product_highlights", "brand_story", "tips"],
  "target_audience": "Young professionals, 25-35",
  "posting_times": ["08:00", "14:00"],
  "duration": "1_month",
  "posts_count": 30,
  "posts_generated": 0,
  "progress_percentage": 0,
  "start_date": "2025-11-28T00:00:00Z",
  "end_date": "2025-12-27T23:59:59Z",
  "status": "queued",
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T14:40:00Z"
}
```

**Example 2: Generating Plan (In Progress)**
```json
{
  "id": "plan-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "goals": ["increase_awareness", "drive_sales"],
  "content_themes": ["product_highlights", "brand_story", "tips"],
  "target_audience": "Young professionals, 25-35",
  "posting_times": ["08:00", "14:00"],
  "duration": "1_month",
  "posts_count": 30,
  "posts_generated": 13,
  "progress_percentage": 43,
  "current_theme": "product_highlights",
  "estimated_seconds_remaining": 68,
  "start_date": "2025-11-28T00:00:00Z",
  "end_date": "2025-12-27T23:59:59Z",
  "status": "generating",
  "started_at": "2025-11-27T14:40:05Z",
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T14:41:30Z"
}
```

**Example 3: Completed Plan**
```json
{
  "id": "plan-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "32b84601-0324-4f6e-8222-eea39690c7f7",
  "goals": ["increase_awareness", "drive_sales"],
  "content_themes": ["product_highlights", "brand_story", "tips"],
  "target_audience": "Young professionals, 25-35",
  "posting_times": ["08:00", "14:00"],
  "duration": "1_month",
  "posts_count": 30,
  "posts_generated": 30,
  "progress_percentage": 100,
  "start_date": "2025-11-28T00:00:00Z",
  "end_date": "2025-12-27T23:59:59Z",
  "status": "completed",
  "started_at": "2025-11-27T14:40:05Z",
  "completed_at": "2025-11-27T14:42:15Z",
  "generation_duration_seconds": 130,
  "content_mix_map": {
    "product_highlights": 12,
    "brand_story": 10,
    "tips": 8
  },
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T14:42:15Z",
  "brand": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My Coffee Shop"
  }
}
```

**Example 4: Failed Plan**
```json
{
  "id": "plan-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "failed",
  "posts_count": 30,
  "posts_generated": 8,
  "progress_percentage": 26,
  "error_message": "AI service rate limit exceeded. Please try again in 1 hour.",
  "error_code": "AI_RATE_LIMIT",
  "retry_count": 3,
  "max_retries": 3,
  "failed_at": "2025-11-27T14:41:30Z",
  "created_at": "2025-11-27T14:40:00Z"
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}`);
const plan = await response.json();

// Check status
if (plan.status === 'queued') {
  console.log('⏳ Waiting for worker to pick up...');
}

if (plan.status === 'generating') {
  console.log(`⚙️ Generating: ${plan.posts_generated}/${plan.posts_count}`);
  console.log(`📊 Progress: ${plan.progress_percentage}%`);
  console.log(`⏱️ ETA: ${plan.estimated_seconds_remaining} seconds`);
  console.log(`🎨 Current theme: ${plan.current_theme}`);
}

if (plan.status === 'completed') {
  console.log('✅ Generation complete!');
  console.log(`📝 ${plan.posts_generated} posts created`);
  console.log(`⏱️ Total time: ${plan.generation_duration_seconds} seconds`);
  console.log('📊 Content mix:', plan.content_mix_map);
}

if (plan.status === 'failed') {
  console.error('❌ Generation failed:', plan.error_message);
  console.error('🔧 Error code:', plan.error_code);
  console.log(`📝 Generated ${plan.posts_generated} posts before failure`);
}
```

**Progress Fields:**
- `status` - Current status (queued, generating, completed, failed, cancelled, paused)
- `posts_generated` - Number of posts created so far (0-30)
- `progress_percentage` - Progress (0-100%)
- `current_theme` - Theme currently being generated (only during `generating`)
- `estimated_seconds_remaining` - ETA for completion (only during `generating`)
- `started_at` - When generation started
- `completed_at` - When generation completed successfully
- `failed_at` - When generation failed
- `generation_duration_seconds` - Total time taken (only when completed)

**Error Fields:**
- `error_message` - User-friendly error description
- `error_code` - Machine-readable error code (AI_SERVICE_ERROR, DB_ERROR, etc.)
- `retry_count` - How many times plan was retried (0-3)
- `max_retries` - Maximum retry attempts (default: 3)

**Status Values:**
- `queued` - Waiting for background worker to pick up
- `generating` - AI is currently generating posts (poll for progress!)
- `completed` - All posts generated successfully ✅
- `failed` - Generation failed (check `error_message`)
- `cancelled` - Plan was cancelled by user
- `paused` - Plan was paused (see pause endpoint)

**Polling Strategy:**

```javascript
// Poll every 2 seconds while generating
const pollUntilComplete = async (planId) => {
  while (true) {
    const response = await fetch(`/api/v1/content-plans/${planId}`);
    const plan = await response.json();
    
    if (plan.status === 'completed' || plan.status === 'failed') {
      return plan; // Done!
    }
    
    // Update UI with progress
    updateProgressBar(plan.progress_percentage);
    
    // Wait 2 seconds before next poll
    await new Promise(resolve => setTimeout(resolve, 2000));
  }
};
```

**Errors:**
- `400` - Invalid plan ID
- `401` - Unauthorized
- `404` - Plan not found or access denied
- `500` - Internal error

---

### Get Plan Posts

Get all posts generated for a content plan.

**Endpoint:** `GET /content-plans/:plan_id/posts`

**Parameters:**
- `:plan_id` - Plan UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK` ✨ **USES "data" KEY**
```json
{
  "data": [
    {
      "id": "post-uuid-1",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "content_plan_id": "plan-uuid",
      "theme": "product_highlights",
      "auto_generated": true,
      "scheduled_time": "2025-11-28T08:00:00Z",
      "status": "draft",
      "caption": "Start your morning right with our premium coffee blend! ☕\n\nFreshly roasted, ethically sourced, and crafted for coffee lovers.\n\n#CoffeeLovers #MorningCoffee #PremiumBlend",
      "image_url": "https://s3.amazonaws.com/.../logo.jpg",
      "platform_target": "facebook",
      "created_at": "2025-11-27T14:41:00Z"
    },
    {
      "id": "post-uuid-2",
      "brand_id": "550e8400-e29b-41d4-a716-446655440000",
      "content_plan_id": "plan-uuid",
      "theme": "tips",
      "auto_generated": true,
      "scheduled_time": "2025-11-28T14:00:00Z",
      "status": "draft",
      "caption": "☕ Pro Tip: The perfect water temperature for brewing coffee is 195-205°F (90-96°C).\n\nThis brings out the best flavors without burning the beans!\n\n#CoffeeTips #BaristaSecrets",
      "image_url": "https://s3.amazonaws.com/.../logo.jpg",
      "platform_target": "facebook",
      "created_at": "2025-11-27T14:41:05Z"
    }
  ],
  "count": 30
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}/posts`);
const { data, count } = await response.json();

console.log(`Plan has ${count} posts`);
data.forEach(post => {
  console.log(`${post.theme}: ${post.caption.substring(0, 50)}...`);
  console.log(`Scheduled: ${post.scheduled_time}`);
});
```

**Post Fields:**
- `content_plan_id` - Links post to plan
- `theme` - Which theme this post represents
- `auto_generated` - True (AI generated)
- `status` - Always "draft" when created
- All standard post fields

**What You Can Do:**
- Review all generated posts
- Edit captions individually
- Change scheduled times
- Approve posts individually or in bulk
- Delete posts you don't want
- Regenerate specific posts

**Errors:**
- `400` - Invalid plan ID
- `401` - Unauthorized
- `404` - Plan not found
- `500` - Failed to fetch posts

---

### Update Content Plan ⭐ **NEW**

Update metadata for an existing content plan.

**Endpoint:** `PUT /content-plans/:plan_id`

**Parameters:**
- `:plan_id` - Plan UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "name": "Holiday Campaign 2025",
  "target_audience": "Updated target audience",
  "goals": ["drive_sales", "increase_engagement"],
  "content_themes": ["promotional", "holiday_specials"]
}
```

**All fields are optional** - only include fields you want to update.

**Response:** `200 OK` ✨ **RETURNS RESOURCE DIRECTLY**
```json
{
  "id": "plan-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Holiday Campaign 2025",
  "goals": ["drive_sales", "increase_engagement"],
  "content_themes": ["promotional", "holiday_specials"],
  "target_audience": "Updated target audience",
  "duration": "1_month",
  "posts_count": 30,
  "status": "completed",
  "created_at": "2025-11-27T14:40:00Z",
  "updated_at": "2025-11-27T15:00:00Z"
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}`, {
  method: 'PUT',
  body: JSON.stringify({ name: 'Holiday Campaign 2025' })
});
const plan = await response.json();
console.log(plan.updated_at); // ✅ See latest timestamp
```

**Use Cases:**
- Add custom name to organize plans
- Update target audience description
- Modify goals or themes for reference

**Note:** This updates plan metadata only, not the generated posts.

**Errors:**
- `400` - Invalid plan ID or no fields to update
- `401` - Unauthorized
- `404` - Plan not found
- `500` - Failed to update plan

---

### Pause Content Plan ⭐ **NEW**

Pause a content plan and its posts.

**Endpoint:** `PATCH /content-plans/:plan_id/pause`

**Parameters:**
- `:plan_id` - Plan UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "message": "Plan paused successfully",
  "plan_id": "plan-uuid",
  "posts_affected": 25
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}/pause`, {
  method: 'PATCH'
});
const result = await response.json();
console.log(`✅ Paused plan - ${result.posts_affected} posts affected`);
```

**Behavior:**
- Plan status changes to "paused"
- All draft and approved posts change to "paused" status
- Paused posts will not be published automatically
- Posted posts are not affected

**Use Cases:**
- Temporarily stop content campaign
- Hold posts for review
- Adjust strategy before continuing

**Errors:**
- `400` - Invalid plan ID
- `401` - Unauthorized
- `404` - Plan not found
- `500` - Failed to pause plan

---

### Resume Content Plan ⭐ **NEW**

Resume a paused content plan.

**Endpoint:** `PATCH /content-plans/:plan_id/resume`

**Parameters:**
- `:plan_id` - Plan UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "message": "Plan resumed successfully",
  "plan_id": "plan-uuid",
  "posts_affected": 25
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}/resume`, {
  method: 'PATCH'
});
const result = await response.json();
console.log(`✅ Resumed plan - ${result.posts_affected} posts back to draft`);
```

**Behavior:**
- Plan status changes to "completed"
- All paused posts change back to "draft" status
- Posts can now be approved and published
- Schedule times remain unchanged

**Use Cases:**
- Continue paused campaign
- Resume after strategy adjustment
- Restart content flow

**Errors:**
- `400` - Invalid plan ID
- `401` - Unauthorized
- `404` - Plan not found
- `500` - Failed to resume plan

---

### Duplicate Content Plan ⭐ **NEW**

Create a copy of an existing content plan with all posts.

**Endpoint:** `POST /content-plans/:plan_id/duplicate`

**Parameters:**
- `:plan_id` - Plan UUID to duplicate

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `201 Created`
```json
{
  "message": "Plan duplicated successfully",
  "original_plan_id": "plan-uuid-1",
  "new_plan_id": "plan-uuid-2",
  "posts_duplicated": 30,
  "new_plan": {
    "id": "plan-uuid-2",
    "brand_id": "550e8400-e29b-41d4-a716-446655440000",
    "goals": ["increase_awareness", "drive_sales"],
    "content_themes": ["product_highlights", "tips"],
    "duration": "1_month",
    "posts_count": 30,
    "start_date": "2025-12-01T00:00:00Z",
    "end_date": "2025-12-31T23:59:59Z",
    "status": "completed",
    "created_at": "2025-11-27T15:30:00Z"
  }
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}/duplicate`, {
  method: 'POST'
});
const result = await response.json();
console.log(`✅ Duplicated plan: ${result.new_plan_id}`);
console.log(`📝 ${result.posts_duplicated} posts created`);
```

**Behavior:**
- Creates exact copy of plan with new UUID
- Copies all posts with new UUIDs
- New posts start as "draft" status
- Scheduled times are adjusted based on new start date
- New plan starts immediately (today)
- Duration remains the same as original

**Time Adjustment Example:**
- Original plan: Start Nov 1, post scheduled Nov 5 (4 days after start)
- Duplicated plan: Start Dec 1, same post scheduled Dec 5 (4 days after start)

**Use Cases:**
- Repeat successful campaigns
- Create template from existing plan
- Test variations of content strategy
- Run same campaign for different time periods

**Errors:**
- `400` - Invalid plan ID
- `401` - Unauthorized
- `404` - Plan not found
- `500` - Failed to duplicate plan

---

### Delete Content Plan

Delete a content plan and all its generated posts.

**Endpoint:** `DELETE /content-plans/:plan_id`

**Parameters:**
- `:plan_id` - Plan UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content` ✨ **NO BODY (REST STANDARD)**

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/content-plans/${planId}`, {
  method: 'DELETE'
});
if (response.status === 204) {
  console.log('✅ Content plan and all posts deleted');
}
```

**Cascade Deletion:**
- All posts in this plan are deleted
- Plan record is removed
- Posts cannot be recovered

**Warning:** This deletes ALL generated posts, including approved ones. Use with caution.

**Errors:**
- `400` - Invalid plan ID
- `401` - Unauthorized
- `404` - Plan not found
- `500` - Failed to delete plan

---

### Content Themes Reference

**Available Themes:**

| Theme | Description | Best For |
|-------|-------------|----------|
| `product_highlights` | Showcase products, features, benefits | Product launches, sales |
| `brand_story` | Share mission, values, journey | Building emotional connection |
| `tips` | Educational content, how-tos | Establishing expertise |
| `behind_the_scenes` | Show team, process, authenticity | Transparency, trust |
| `customer_testimonials` | Social proof, reviews | Building credibility |
| `promotional` | Sales, offers, events | Driving conversions |
| `educational` | Industry insights, teaching | Thought leadership |
| `community` | Engagement, conversations | Building community |

**Content Mix Algorithm:**

For 30 posts with 3 themes:
- Primary theme (first): 40% = 12 posts
- Secondary themes: Split remaining 60% = 9-10 posts each

AI automatically:
- ✅ Distributes themes evenly across duration
- ✅ Avoids 3+ consecutive posts of same theme
- ✅ Shuffles for natural variety
- ✅ Schedules at specified times

---

### Example: Complete Content Plan Workflow

```javascript
// Step 1: Create content plan
const createContentPlan = async () => {
  const response = await fetch('/api/v1/brands/current/content-plan', {
    method: 'POST',
    headers: {
      'Authorization': `Bearer ${token}`,
      'Content-Type': 'application/json'
    },
    body: JSON.stringify({
      goals: ['increase_awareness', 'drive_sales'],
      content_themes: ['product_highlights', 'tips', 'brand_story'],
      target_audience: 'Young professionals, 25-35, coffee enthusiasts',
      posting_times: ['08:00', '14:00', '18:00'],
      duration: '1_month',
      posts_count: 30
    })
  });

  const plan = await response.json();
  console.log('✅ Plan created:', plan.id);
  console.log('✅ Posts generated:', plan.posts_generated);
  console.log('✅ Content mix:', plan.content_mix_map);
  
  return plan;
};

// Step 2: Review generated posts
const reviewPosts = async (planId) => {
  const response = await fetch(`/api/v1/content-plans/${planId}/posts`);
  const { data, count } = await response.json();
  
  console.log(`📝 Reviewing ${count} posts:`);
  data.forEach((post, index) => {
    console.log(`\n${index + 1}. ${post.theme}`);
    console.log(`   Caption: ${post.caption.substring(0, 100)}...`);
    console.log(`   Scheduled: ${post.scheduled_time}`);
  });
  
  return data;
};

// Step 3: Approve posts (individually or in bulk)
const approvePost = async (postId) => {
  const response = await fetch(`/api/v1/posts/${postId}/approve`, {
    method: 'PATCH',
    headers: { 'Authorization': `Bearer ${token}` }
  });
  
  const post = await response.json();
  console.log('✅ Post approved:', post.id);
  return post;
};

// Step 4: Monitor plan
const getStats = async (planId) => {
  const response = await fetch(`/api/v1/content-plans/${planId}`);
  const plan = await response.json();
  
  const postsResponse = await fetch(`/api/v1/content-plans/${planId}/posts`);
  const { data: posts } = await postsResponse.json();
  
  const stats = {
    total: posts.length,
    draft: posts.filter(p => p.status === 'draft').length,
    approved: posts.filter(p => p.status === 'approved').length,
    posted: posts.filter(p => p.status === 'posted').length
  };
  
  console.log('📊 Plan Stats:', stats);
  return stats;
};
```

---

### Real-World Examples

**Example 1: Product Launch Campaign (7 days)**
```json
{
  "goals": ["showcase_products", "drive_sales"],
  "content_themes": ["product_highlights", "promotional"],
  "target_audience": "Existing customers, coffee enthusiasts",
  "posting_times": ["09:00", "15:00"],
  "duration": "7_days",
  "posts_count": 14
}
```

**Result:** 14 posts over 7 days, 2 per day, focused on new product

---

**Example 2: Brand Awareness Campaign (1 month)**
```json
{
  "goals": ["increase_awareness", "engage_community"],
  "content_themes": ["brand_story", "behind_the_scenes", "community"],
  "target_audience": "New potential customers, 20-40 years old",
  "posting_times": ["10:00"],
  "duration": "1_month",
  "posts_count": 30
}
```

**Result:** 30 posts over 30 days, 1 per day, building brand connection

---

**Example 3: Educational Campaign (3 months)**
```json
{
  "goals": ["educate_audience", "establish_expertise"],
  "content_themes": ["tips", "educational", "product_highlights"],
  "target_audience": "Coffee beginners and enthusiasts",
  "posting_times": ["08:00", "16:00"],
  "duration": "3_months",
  "posts_count": 90
}
```

**Result:** 90 posts over 3 months, establishing thought leadership

---

## Social Connections

### 🔗 OAuth Connection Flow (v2.12.0)

Connect your brand to Facebook, Instagram, or TikTok for automated posting and AI chatbot.

> ⚠️ **UPDATED:** Real OAuth implementation with proper token exchange, state validation, and mobile app deep links.

**Supported Platforms:**
| Platform | OAuth | AI Chatbot | Auto Posting |
|----------|-------|------------|--------------|
| Facebook | ✅ | ✅ | ✅ |
| Instagram | ✅ | ✅ | ✅ |
| TikTok | ✅ | ⏳ Coming | ✅ |

---

### Complete OAuth Flow

```
┌─────────────────────────────────────────────────────────────────────┐
│  MOBILE APP FLOW                                                    │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  1. User taps "Connect Facebook" button                             │
│            ↓                                                        │
│  2. App calls: GET /brands/current/social/facebook/connect          │
│            ↓                                                        │
│  3. API returns OAuth URL with state token                          │
│     {                                                               │
│       "url": "https://facebook.com/v18.0/dialog/oauth?...",         │
│       "state": "abc123...",                                         │
│       "platform": "facebook"                                        │
│     }                                                               │
│            ↓                                                        │
│  4. App opens URL in browser/WebView                                │
│            ↓                                                        │
│  5. User logs into Facebook, authorizes app                         │
│            ↓                                                        │
│  6. Facebook redirects to:                                          │
│     https://your-api.com/api/v1/oauth/facebook/callback?code=XYZ    │
│            ↓                                                        │
│  7. Backend exchanges code for access token (automatic)             │
│            ↓                                                        │
│  8. Backend stores encrypted token, creates connection              │
│            ↓                                                        │
│  9. Backend redirects to: myapp://oauth-callback?status=success     │
│            ↓                                                        │
│  10. App handles deep link, shows "Connected" ✅                    │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

### ⭐ RECOMMENDED: Connect with SDK Token

Use native Facebook/TikTok SDK in your mobile app for the best user experience. This is the **recommended** method.

**Endpoint:** `POST /brands/:id/social/:platform/connect-sdk`

**Parameters:**
- `:id` - Brand UUID or "current"
- `:platform` - `facebook`, `instagram`, or `tiktok`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "access_token": "SDK_OBTAINED_ACCESS_TOKEN",
  "page_id": "facebook-page-id",           // Optional: For Facebook, specify which page
  "page_access_token": "page-access-token", // Optional: If SDK provides page token
  "account_name": "My Business Page"       // Optional: Display name
}
```

**Response:** `201 Created`
```json
{
  "id": "connection-uuid",
  "brand_id": "brand-uuid",
  "platform": "facebook",
  "provider_account_id": "page-id-12345",
  "account_name": "My Business Page",
  "status": "connected",
  "token_expires_at": "2026-02-01T00:00:00Z",
  "created_at": "2025-12-05T10:30:00Z"
}
```

**Flutter Example:**
```dart
// 1. Use Facebook Login SDK
final LoginResult result = await FacebookAuth.instance.login(
  permissions: ['pages_manage_posts', 'pages_read_engagement', 'pages_show_list'],
);

if (result.status == LoginStatus.success) {
  final accessToken = result.accessToken!.token;
  
  // 2. Send to backend
  final response = await api.post('/brands/current/social/facebook/connect-sdk', {
    'access_token': accessToken,
    // 'page_id': 'specific-page-id', // Optional
  });
  
  // 3. Connection created!
  print('Connected: ${response.data['account_name']}');
}
```

**JavaScript Example:**
```javascript
// Using Facebook SDK
FB.login(function(response) {
  if (response.authResponse) {
    const accessToken = response.authResponse.accessToken;
    
    // Send to backend
    await api.post('/brands/current/social/facebook/connect-sdk', {
      access_token: accessToken
    });
  }
}, { scope: 'pages_manage_posts,pages_read_engagement,pages_show_list' });
```

**Errors:**
- `400` - Invalid token, missing access_token, or multiple pages (specify page_id)
- `401` - Unauthorized
- `404` - Brand not found
- `503` - OAuth not configured

---

### ⭐ NEW: Multi-Page Connection (v2.14.0)

Support for connecting **multiple Facebook Pages** and their **linked Instagram accounts**. Each page has individual settings for AI Chatbot and Auto Posting.

---

### 1. Get Available Pages

After Facebook SDK login, get list of pages the user can manage.

**Endpoint:** `POST /brands/:id/social/facebook/available-pages`

**Request:**
```json
{
  "access_token": "EAAGm0PX4ZCpsBO..."
}
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "page_id": "667910949745335",
      "name": "GlowAuar",
      "category": "Beauty, cosmetic & personal care",
      "picture_url": "https://graph.facebook.com/667910949745335/picture",
      "followers_count": 1500,
      "is_connected": false,
      "instagram_account": {
        "instagram_id": "17841400123456789",
        "username": "glowauar_official",
        "profile_picture_url": "https://...",
        "followers_count": 2300,
        "is_connected": false
      }
    },
    {
      "page_id": "681834581682016",
      "name": "GlowAura AURA SSP",
      "category": "Health/beauty",
      "picture_url": "https://...",
      "followers_count": 3200,
      "is_connected": true,
      "instagram_account": null
    }
  ],
  "user_name": "Muaku Kaojerpao",
  "user_id": "10228574839201234"
}
```

---

### 2. Connect Selected Pages

Connect one or more Facebook Pages and their linked Instagram accounts.

**Endpoint:** `POST /brands/:id/social/connect-pages`

**Request:**
```json
{
  "access_token": "EAAGm0PX4ZCpsBO...",
  "pages": [
    {
      "page_id": "667910949745335",
      "connect_instagram": true
    },
    {
      "page_id": "705965905928059",
      "connect_instagram": true
    }
  ]
}
```

**Response:** `201 Created`
```json
{
  "data": [
    {
      "connection_id": "conn-fb-uuid-1",
      "platform": "facebook",
      "page_id": "667910949745335",
      "page_name": "GlowAuar",
      "picture_url": "https://...",
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z"
    },
    {
      "connection_id": "conn-ig-uuid-1",
      "platform": "instagram",
      "page_id": "17841400123456789",
      "page_name": "glowauar_official",
      "linked_facebook_page_id": "667910949745335",
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z"
    }
  ],
  "summary": {
    "facebook_pages_connected": 2,
    "instagram_accounts_connected": 2
  }
}
```

---

### 3. List Connected Pages

Get all connected social media pages for the current brand.

**Endpoint:** `GET /brands/:id/social/pages`

**Query Parameters:**
| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `platform` | string | `all` | Filter: `facebook`, `instagram`, or `all` |

**Response:** `200 OK`
```json
{
  "data": [
    {
      "connection_id": "conn-fb-uuid-1",
      "platform": "facebook",
      "page_id": "667910949745335",
      "page_name": "GlowAuar",
      "picture_url": "https://...",
      "category": "Beauty, cosmetic & personal care",
      "followers_count": 1500,
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z",
      "last_activity_at": "2025-12-06T15:45:00Z"
    },
    {
      "connection_id": "conn-fb-uuid-2",
      "platform": "facebook",
      "page_id": "705965905928059",
      "page_name": "GlowAura Extra Skin",
      "status": "token_expired",
      "token_expires_at": "2025-12-05T08:00:00Z"
    }
  ],
  "summary": {
    "total_connections": 3,
    "facebook_pages": 2,
    "instagram_accounts": 1,
    "needs_reconnection": 1
  }
}
```

**Connection Status Values:**
| Status | Description |
|--------|-------------|
| `connected` | Active and working |
| `token_expired` | Token expired, needs re-authentication |
| `error` | Connection error |

---

### 4. Get Single Page Details

**Endpoint:** `GET /brands/:id/social/pages/:connection_id`

**Response:** `200 OK`
```json
{
  "connection_id": "conn-fb-uuid-1",
  "platform": "facebook",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "picture_url": "https://...",
  "category": "Beauty, cosmetic & personal care",
  "followers_count": 1500,
  "status": "connected",
  "ai_enabled": true,
  "auto_post_enabled": true,
  "connected_at": "2025-12-06T10:30:00Z",
  "token_expires_at": "2026-03-06T10:30:00Z"
}
```

---

### 5. Update Page Settings

**Endpoint:** `PATCH /brands/:id/social/pages/:connection_id`

**Request:**
```json
{
  "ai_enabled": false,
  "auto_post_enabled": true
}
```

**Response:** `200 OK`
```json
{
  "connection_id": "conn-fb-uuid-1",
  "platform": "facebook",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "ai_enabled": false,
  "auto_post_enabled": true,
  "updated_at": "2025-12-06T16:00:00Z"
}
```

---

### 6. Disconnect Page

**Endpoint:** `DELETE /brands/:id/social/pages/:connection_id`

**Optional Request Body:**
```json
{
  "disconnect_linked_instagram": true
}
```

**Response:** `204 No Content`

---

### 7. Reconnect Page (Refresh Token)

**Endpoint:** `POST /brands/:id/social/pages/:connection_id/reconnect`

**Request:**
```json
{
  "access_token": "EAAGm0PX4ZCpsBO..."
}
```

**Response:** `200 OK`
```json
{
  "connection_id": "conn-fb-uuid-1",
  "platform": "facebook",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "status": "connected",
  "token_expires_at": "2026-03-06T10:30:00Z",
  "reconnected_at": "2025-12-06T16:30:00Z"
}
```

---

### 8. Bulk Update Page Settings

**Endpoint:** `PATCH /brands/:id/social/pages/bulk-update`

**Request:**
```json
{
  "connection_ids": ["conn-fb-uuid-1", "conn-ig-uuid-1", "conn-fb-uuid-2"],
  "settings": {
    "ai_enabled": true,
    "auto_post_enabled": false
  }
}
```

**Response:** `200 OK`
```json
{
  "updated_count": 3,
  "data": [
    { "connection_id": "conn-fb-uuid-1", "ai_enabled": true, "auto_post_enabled": false },
    { "connection_id": "conn-ig-uuid-1", "ai_enabled": true, "auto_post_enabled": false },
    { "connection_id": "conn-fb-uuid-2", "ai_enabled": true, "auto_post_enabled": false }
  ]
}
```

---

### 9. Webhook Subscription (v2.18.0) 🆕

Facebook Pages must be **subscribed to webhooks** to receive messages and comments. This is done automatically when connecting pages, but you can also manage it manually.

> ⚠️ **IMPORTANT:** Without webhook subscription, your connected pages will NOT receive any messages or comments from customers!

---

#### 9.1 Subscribe Page to Webhooks

Manually subscribe a connected Facebook Page to receive webhooks.

**Endpoint:** `POST /brands/:id/social/pages/:connection_id/subscribe-webhooks`

**Response:** `200 OK`
```json
{
  "connection_id": "conn-fb-uuid-1",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "webhook_subscribed": true,
  "subscribed_fields": ["messages", "feed"],
  "message": "Page successfully subscribed to webhooks. You should now receive messages and feed events."
}
```

**Errors:**
- `400` - Facebook API error (e.g., invalid token, insufficient permissions)
- `404` - Connection not found

---

#### 9.2 Get Webhook Subscription Status

Check if a connected page is subscribed to webhooks.

**Endpoint:** `GET /brands/:id/social/pages/:connection_id/webhook-status`

**Response:** `200 OK`
```json
{
  "connection_id": "conn-fb-uuid-1",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "is_subscribed": true,
  "subscribed_fields": ["messages", "feed"],
  "subscribed_apps": [
    {
      "id": "1367742898343617",
      "name": "lailaolink-autobrand (Test)",
      "subscribed_fields": ["messages", "feed"]
    }
  ],
  "current_app_id": "1367742898343617"
}
```

**Not Subscribed Example:**
```json
{
  "connection_id": "conn-fb-uuid-1",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "is_subscribed": false,
  "subscribed_fields": [],
  "subscribed_apps": [],
  "current_app_id": "1367742898343617"
}
```

---

#### 9.3 Subscribe All Pages to Webhooks

Subscribe all connected Facebook Pages for a brand to webhooks in one request. Useful for fixing pages connected before webhook subscription was implemented.

**Endpoint:** `POST /brands/:id/social/subscribe-all-webhooks`

**Response:** `200 OK`
```json
{
  "total_pages": 3,
  "success_count": 3,
  "failure_count": 0,
  "results": [
    {
      "page_id": "667910949745335",
      "page_name": "GlowAuar",
      "success": true,
      "subscribed_fields": ["messages", "feed"]
    },
    {
      "page_id": "705965905928059",
      "page_name": "GlowAura Extra Skin",
      "success": true,
      "subscribed_fields": ["messages", "feed"]
    },
    {
      "page_id": "123456789012345",
      "page_name": "Another Page",
      "success": true,
      "subscribed_fields": ["messages", "feed"]
    }
  ],
  "message": "Subscribed 3 of 3 pages to webhooks"
}
```

**Partial Failure Example:**
```json
{
  "total_pages": 3,
  "success_count": 2,
  "failure_count": 1,
  "results": [
    { "page_id": "667910949745335", "page_name": "GlowAuar", "success": true },
    { "page_id": "705965905928059", "page_name": "GlowAura Extra Skin", "success": false, "error": "Token expired" },
    { "page_id": "123456789012345", "page_name": "Another Page", "success": true }
  ],
  "message": "Subscribed 2 of 3 pages to webhooks"
}
```

---

#### Webhook Subscription Architecture

```
┌──────────────────────────────────────────────────────────────────┐
│                 HOW WEBHOOKS WORK                                │
├──────────────────────────────────────────────────────────────────┤
│                                                                  │
│  1. User connects Facebook Page → Token stored in DB             │
│                                                                  │
│  2. API calls: POST /{page-id}/subscribed_apps                   │
│     → Tells Facebook: "Send webhooks for this page to my app"    │
│                                                                  │
│  3. Customer sends message/comment on Facebook Page              │
│                                                                  │
│  4. Facebook sends POST to your webhook URL:                     │
│     POST /api/v1/webhooks/facebook                               │
│                                                                  │
│  5. Your server processes the webhook → AI replies               │
│                                                                  │
└──────────────────────────────────────────────────────────────────┘
```

**Without subscription (broken):**
```
Customer Message → Facebook → ❌ Nothing happens (webhooks not configured)
```

**With subscription (working):**
```
Customer Message → Facebook → ✅ POST /webhooks/facebook → AI Reply → Customer
```

---

### Flutter Example: Complete Flow

```dart
// 1. User logs in with Facebook SDK
final LoginResult result = await FacebookAuth.instance.login(
  permissions: [
    'pages_show_list',
    'pages_messaging',
    'pages_manage_posts',
    'pages_read_engagement',
    'instagram_basic',
    'instagram_manage_messages',
  ],
);

if (result.status == LoginStatus.success) {
  final accessToken = result.accessToken!.token;
  
  // 2. Get available pages
  final pagesResponse = await api.post('/brands/current/social/facebook/available-pages', {
    'access_token': accessToken,
  });
  
  final pages = pagesResponse.data['data'];
  
  // 3. Show page selection UI
  final selectedPages = await showPageSelectionDialog(pages);
  
  // 4. Connect selected pages
  final connectResponse = await api.post('/brands/current/social/connect-pages', {
    'access_token': accessToken,
    'pages': selectedPages.map((p) => {
      'page_id': p['page_id'],
      'connect_instagram': true,
    }).toList(),
  });
  
  // 5. Done! Show success
  print('Connected ${connectResponse.data['summary']['facebook_pages_connected']} pages');
}
```

---

### Fallback: Get OAuth Connect URL

Alternative method using OAuth redirect (for web or when SDK is unavailable).

**Endpoint:** `GET /brands/:id/social/:platform/connect`

**Parameters:**
- `:id` - Brand UUID or "current"
- `:platform` - `facebook`, `instagram`, or `tiktok`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "url": "https://www.facebook.com/v18.0/dialog/oauth?client_id=123456&redirect_uri=https://api.example.com/api/v1/oauth/facebook/callback&state=abc123-def456&scope=pages_manage_posts,pages_read_engagement,pages_show_list&response_type=code",
  "state": "abc123-def456-789",
  "platform": "facebook",
  "message": "Complete authentication in the browser. You will be redirected back to the app."
}
```

**Frontend Implementation:**
```dart
// Flutter Example
Future<void> connectFacebook() async {
  final response = await api.get('/brands/current/social/facebook/connect');
  final oauthUrl = response.data['url'];
  
  // Open in browser - user will be redirected back to app after auth
  await launchUrl(Uri.parse(oauthUrl), mode: LaunchMode.externalApplication);
}
```

```javascript
// React Native / JavaScript
const connectFacebook = async () => {
  const { data } = await api.get('/brands/current/social/facebook/connect');
  
  // Open OAuth URL in browser
  await Linking.openURL(data.url);
  
  // App will receive deep link: myapp://oauth-callback?status=success&connection_id=...
};
```

**Errors:**
- `400` - Invalid brand ID or unsupported platform
- `401` - Unauthorized
- `404` - Brand not found
- `503` - OAuth not configured (contact admin)

---

### Step 2: OAuth Callback (Automatic)

> 📝 This is handled **automatically** by the backend. The user is redirected here by Facebook/TikTok after authorization.

**Public Endpoint:** `GET /api/v1/oauth/:platform/callback`

**Query Parameters (from OAuth provider):**
- `code` - Authorization code
- `state` - State token for CSRF protection
- `error` - Error code if authorization failed
- `error_description` - Error description

**Success Flow:**
1. Backend validates state token (CSRF protection)
2. Backend exchanges code for access token
3. Backend gets Facebook Pages or TikTok user info
4. Backend stores encrypted token
5. Backend redirects to: `myapp://oauth-callback?status=success&platform=facebook&connection_id=uuid`

**Error Flow:**
- Redirects to: `myapp://oauth-callback?status=error&platform=facebook&error=User%20cancelled`

---

### Step 2 (Alternative): Mobile Callback

If your mobile app receives the OAuth callback directly (custom URL scheme), use this endpoint:

**Endpoint:** `POST /brands/:id/social/:platform/callback`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "code": "authorization-code-from-redirect",
  "state": "state-token-from-step-1"
}
```

**Response:** `200 OK`
```json
{
  "id": "connection-uuid",
  "brand_id": "550e8400-e29b-41d4-a716-446655440000",
  "platform": "facebook",
  "provider_account_id": "page-id-12345",
  "account_name": "My Coffee Shop",
  "status": "connected",
  "token_expires_at": "2026-02-01T00:00:00Z",
  "created_at": "2025-12-05T10:30:00Z"
}
```

---

### List Social Connections

Get all social media connections for a brand.

**Endpoint:** `GET /brands/:id/social`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "conn-uuid-1",
      "brand_id": "brand-uuid",
      "platform": "facebook",
      "provider_account_id": "page-12345",
      "account_name": "My Coffee Shop",
      "status": "connected",
      "token_expires_at": "2026-02-01T00:00:00Z",
      "created_at": "2025-12-05T10:30:00Z",
      "updated_at": "2025-12-05T10:30:00Z"
    },
    {
      "id": "conn-uuid-2",
      "brand_id": "brand-uuid",
      "platform": "tiktok",
      "provider_account_id": "user-67890",
      "account_name": "@mycoffeeshop",
      "status": "connected",
      "token_expires_at": "2025-12-12T10:30:00Z",
      "created_at": "2025-12-05T11:00:00Z",
      "updated_at": "2025-12-05T11:00:00Z"
    }
  ],
  "count": 2
}
```

**Connection Status:**
- `connected` - Token is valid, can post
- `expired` - Token expired, needs re-authentication

**Frontend Implementation:**
```javascript
const { data: connections } = await api.get('/brands/current/social');

connections.data.forEach(conn => {
  console.log(`${conn.platform}: ${conn.account_name} (${conn.status})`);
  
  if (conn.status === 'expired') {
    // Show "Reconnect" button
  }
});
```

---

### Disconnect Social Account

Remove a social media connection.

**Endpoint:** `DELETE /brands/:id/social/:connection_id`

**Parameters:**
- `:id` - Brand UUID or "current"
- `:connection_id` - Connection UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content`

**Frontend:**
```javascript
await api.delete(`/brands/current/social/${connectionId}`);
// Connection removed, refresh list
```

---

### Refresh Expired Connection

Refresh an expired OAuth token.

**Endpoint:** `POST /brands/:id/social/:connection_id/refresh`

**Response:** `200 OK`
```json
{
  "message": "Please re-authenticate to refresh the connection",
  "connect_url": "/api/v1/brands/current/social/facebook/connect"
}
```

> 💡 Facebook Page tokens (from long-lived user tokens) don't expire. TikTok tokens need periodic refresh.

---

### Environment Variables Required

```bash
# Facebook/Meta
FACEBOOK_APP_ID=your_facebook_app_id
FACEBOOK_APP_SECRET=your_facebook_app_secret
FACEBOOK_REDIRECT_URI=https://your-api.com/api/v1/oauth/facebook/callback
FACEBOOK_SCOPES=pages_manage_posts,pages_read_engagement,pages_show_list,business_management

# TikTok
TIKTOK_CLIENT_KEY=your_tiktok_client_key
TIKTOK_CLIENT_SECRET=your_tiktok_client_secret
TIKTOK_REDIRECT_URI=https://your-api.com/api/v1/oauth/tiktok/callback
TIKTOK_SCOPES=user.info.basic,video.upload,video.publish

# Mobile App Deep Link Scheme
MOBILE_APP_SCHEME=autobrand
```

---

### Handle Deep Links (Mobile App)

After OAuth, the backend redirects to your app using a custom URL scheme:

**Success:**
```
myapp://oauth-callback?status=success&platform=facebook&connection_id=uuid
```

**Error:**
```
myapp://oauth-callback?status=error&platform=facebook&error=User+cancelled
```

**Flutter Implementation:**
```dart
// main.dart - Handle deep links
void _handleDeepLink(Uri uri) {
  if (uri.path == '/oauth-callback') {
    final status = uri.queryParameters['status'];
    final platform = uri.queryParameters['platform'];
    
    if (status == 'success') {
      final connectionId = uri.queryParameters['connection_id'];
      showSnackBar('$platform connected successfully!');
      refreshConnections();
    } else {
      final error = uri.queryParameters['error'];
      showSnackBar('Connection failed: $error');
    }
  }
}
```

---

### Security Notes

1. **State Token (CSRF Protection)**
   - Generated and stored in Redis (10-minute TTL)
   - One-time use (deleted after validation)
   - Prevents cross-site request forgery

2. **Token Encryption**
   - OAuth tokens encrypted with AES-256-GCM
   - Encryption key: JWT_SECRET (32 bytes)
   - Tokens never returned in API responses

3. **Token Expiry**
   - Facebook Page tokens: Never expire (if from long-lived user token)
   - TikTok tokens: Expire in 24 hours (refresh token: 365 days)

**Errors:**
- `400` - Invalid brand or connection ID
- `401` - Unauthorized
- `404` - Connection not found
- `500` - Failed to disconnect

---

### 📱 Frontend Implementation Notes

#### Complete User Flow

```
┌─────────────────────────────────────────────────────────────┐
│                    Connect Accounts Screen                   │
│                                                             │
│  [Facebook - Not Connected] ──────► Click "Connect"         │
│                                           │                 │
└───────────────────────────────────────────┼─────────────────┘
                                            │
                                            ▼
┌─────────────────────────────────────────────────────────────┐
│                    Facebook SDK Login                        │
│                                                             │
│  • Request permissions:                                     │
│    - pages_show_list                                        │
│    - pages_messaging                                        │
│    - pages_manage_posts                                     │
│    - instagram_basic                                        │
│    - instagram_manage_messages                              │
│                                                             │
└─────────────────────────────────────────────────────────────┘
                                            │
                                            ▼
┌─────────────────────────────────────────────────────────────┐
│              POST /social/facebook/available-pages          │
│                                                             │
│  Send: { access_token: "..." }                              │
│  Receive: List of pages with Instagram accounts             │
│                                                             │
└─────────────────────────────────────────────────────────────┘
                                            │
                                            ▼
┌─────────────────────────────────────────────────────────────┐
│                   Page Selection Screen                      │
│                                                             │
│  ☑️ GlowAuar                    ☑️ Include Instagram        │
│     Beauty, cosmetic               @glowauar_official       │
│                                                             │
│  ☑️ GlowAura Extra Skin         ☑️ Include Instagram        │
│     Beauty, cosmetic               @glowaura_extraskin      │
│                                                             │
│  ☐ Restaurant 2020              ☐ No Instagram linked       │
│     Restaurant                                              │
│                                                             │
│              [Connect 2 Pages + 2 Instagram]                │
│                                                             │
└─────────────────────────────────────────────────────────────┘
                                            │
                                            ▼
┌─────────────────────────────────────────────────────────────┐
│                POST /social/connect-pages                    │
│                                                             │
│  Send: {                                                    │
│    access_token: "...",                                     │
│    pages: [                                                 │
│      { page_id: "667910949745335", connect_instagram: true },│
│      { page_id: "705965905928059", connect_instagram: true } │
│    ]                                                        │
│  }                                                          │
│                                                             │
└─────────────────────────────────────────────────────────────┘
                                            │
                                            ▼
┌─────────────────────────────────────────────────────────────┐
│                      Success Screen                          │
│                                                             │
│  ✅ Connected Successfully!                                 │
│                                                             │
│  • 2 Facebook Pages connected                               │
│  • 2 Instagram accounts connected                           │
│                                                             │
│  AI Chatbot is now active on all pages!                     │
│                                                             │
│              [Manage Pages]    [Done]                       │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

---

### 🔐 Facebook Permissions Required

Update Facebook SDK permissions request for full functionality:

```dart
final result = await FacebookAuth.instance.login(
  permissions: [
    // Core permissions
    'pages_show_list',           // List user's pages
    'pages_messaging',           // Messenger conversations
    'pages_manage_posts',        // Create/manage posts
    'pages_read_engagement',     // Read comments, reactions
    'pages_manage_engagement',   // Reply to comments
    
    // Instagram permissions
    'instagram_basic',           // Basic Instagram info
    'instagram_manage_messages', // Instagram DMs
    'instagram_content_publish', // Post to Instagram
    'instagram_manage_comments', // Reply to IG comments
  ],
);
```

---

### 📊 Database Schema: social_connections

```sql
CREATE TABLE social_connections (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  brand_id UUID NOT NULL REFERENCES brands(id),
  platform VARCHAR(20) NOT NULL, -- 'facebook', 'instagram', 'tiktok'
  provider_account_id VARCHAR(100) NOT NULL, -- Page ID or User ID
  account_name VARCHAR(255) NOT NULL,
  picture_url TEXT,
  category VARCHAR(100),
  
  -- For Instagram linked to Facebook
  linked_facebook_connection_id UUID REFERENCES social_connections(id),
  
  -- Token management
  encrypted_token BYTEA NOT NULL, -- AES-256-GCM encrypted
  token_expiry TIMESTAMP,
  
  -- Settings (default ON)
  ai_enabled BOOLEAN DEFAULT true,
  auto_post_enabled BOOLEAN DEFAULT true,
  
  -- Status
  status VARCHAR(20) DEFAULT 'connected', -- connected, token_expired, error
  webhook_subscription_id VARCHAR(100),
  
  -- Metrics
  followers_count INTEGER DEFAULT 0,
  
  -- Timestamps
  created_at TIMESTAMP DEFAULT NOW(),
  updated_at TIMESTAMP DEFAULT NOW(),
  last_activity_at TIMESTAMP,
  
  -- Constraints
  UNIQUE(brand_id, platform, provider_account_id)
);

-- Indexes for fast lookups
CREATE INDEX idx_social_connections_brand ON social_connections(brand_id);
CREATE INDEX idx_social_connections_platform ON social_connections(platform);
CREATE INDEX idx_social_connections_status ON social_connections(status);
CREATE INDEX idx_social_connections_linked_fb ON social_connections(linked_facebook_connection_id) 
  WHERE linked_facebook_connection_id IS NOT NULL;
```

---

### 🔄 Webhook Routing

When a webhook is received, the backend routes messages based on `page_id`:

```json
// Facebook Webhook Payload
{
  "object": "page",
  "entry": [
    {
      "id": "667910949745335",  // page_id - use this to find brand
      "messaging": [
        {
          "sender": { "id": "user_id" },
          "message": { "text": "Hello!" }
        }
      ]
    }
  ]
}
```

**Webhook Subscriptions per Page:**
- `messages` - Messenger conversations
- `feed` - Comments on posts
- `mention` - Page mentions

**Instagram Webhooks (if connected):**
- `messages` - Instagram DMs
- `comments` - Post comments
- `mentions` - Story/post mentions

---

### 📋 API Endpoints Summary

| Priority | Endpoint | Description |
|----------|----------|-------------|
| 🔴 High | `POST /social/facebook/available-pages` | Get available pages after SDK login |
| 🔴 High | `POST /social/connect-pages` | Connect selected pages |
| 🔴 High | `GET /social/pages` | List connected pages |
| 🟡 Medium | `GET /social/pages/:id` | Get single page details |
| 🟡 Medium | `PATCH /social/pages/:id` | Update AI/auto-post settings |
| 🟡 Medium | `DELETE /social/pages/:id` | Disconnect page |
| 🟡 Medium | `POST /social/pages/:id/reconnect` | Refresh expired token |
| 🟢 Low | `PATCH /social/pages/bulk-update` | Bulk update settings |

---

### ⚠️ Important Implementation Notes

1. **Token Storage**: All OAuth tokens are encrypted with AES-256-GCM before storage

2. **Token Lifecycle**: 
   - Facebook Page tokens (from long-lived user tokens) are permanent
   - TikTok tokens expire in 24 hours but have 365-day refresh tokens

3. **Multi-tenant Protection**: A page can only be connected to ONE brand at a time

4. **Error Handling**: Handle cases where:
   - User revokes page access
   - Page is deleted
   - Token expires
   - Rate limits are hit

5. **Rate Limiting**: Facebook API has rate limits - implement proper queuing for high-volume operations

---

## AI Chatbot & Webhooks

### 🤖 AI-Powered Sales Assistant

The AI Chatbot system automatically responds to customer comments and messages on Facebook, Instagram, and TikTok. It acts as a 24/7 sales assistant that can:

- **Understand customer intent** (inquiries, orders, complaints)
- **Respond in multiple languages** (Lao, Thai, English)
- **Guide customers through the purchase process**
- **Create orders automatically** (Phase 2)
- **Send payment links** (Phase 2)
- **Track deliveries** (Phase 2)

**Key Features:**
- ✅ Multi-language support (ລາວ, ไทย, English)
- ✅ Intent recognition (price inquiry, order, tracking, etc.)
- ✅ Context-aware responses
- ✅ Product catalog integration
- ✅ Conversation history tracking
- ✅ Sentiment analysis

---

### Facebook Webhook Verification

Facebook requires webhook verification before sending events. This endpoint handles the verification challenge.

**Endpoint:** `GET /webhooks/facebook`

**Query Parameters:**
- `hub.mode` - Should be "subscribe"
- `hub.verify_token` - Your configured verify token
- `hub.challenge` - Challenge string to return

**Example:**
```bash
GET /api/v1/webhooks/facebook?hub.mode=subscribe&hub.verify_token=YOUR_TOKEN&hub.challenge=CHALLENGE_STRING
```

**Response:** `200 OK`
```
CHALLENGE_STRING
```

**Response (Failed):** `403 Forbidden`
```json
{
  "error": "Verification failed"
}
```

**Setup Instructions:**
1. Create a Facebook App at [developers.facebook.com](https://developers.facebook.com)
2. Add the Messenger product
3. Configure webhook URL: `https://your-domain.com/api/v1/webhooks/facebook`
4. Set verify token (same as `FACEBOOK_WEBHOOK_VERIFY_TOKEN` env var)
5. Subscribe to: `messages`, `messaging_postbacks`, `feed`

---

### Facebook Webhook Events

Receives and processes Facebook events (messages, comments, postbacks).

**Endpoint:** `POST /webhooks/facebook`

**Headers:**
```
Content-Type: application/json
X-Hub-Signature-256: sha256=<signature>
```

**Request Body (Messenger Message):**
```json
{
  "object": "page",
  "entry": [
    {
      "id": "PAGE_ID",
      "time": 1234567890,
      "messaging": [
        {
          "sender": { "id": "USER_ID" },
          "recipient": { "id": "PAGE_ID" },
          "timestamp": 1234567890,
          "message": {
            "mid": "MESSAGE_ID",
            "text": "ສົນໃຈອັນນີ້ລາຄາເທົ່າໃດ?"
          }
        }
      ]
    }
  ]
}
```

**Request Body (Page Comment):**
```json
{
  "object": "page",
  "entry": [
    {
      "id": "PAGE_ID",
      "time": 1234567890,
      "changes": [
        {
          "field": "feed",
          "value": {
            "from": { "id": "USER_ID", "name": "Customer Name" },
            "item": "comment",
            "comment_id": "COMMENT_ID",
            "post_id": "POST_ID",
            "message": "ລາຄາເທົ່າໃດ?",
            "verb": "add",
            "created_time": 1234567890
          }
        }
      ]
    }
  ]
}
```

**Response:** `200 OK`

**What Happens:**
1. Webhook verifies signature (security)
2. Identifies the brand from Page ID
3. Finds or creates conversation
4. Analyzes message with AI (intent, language, entities)
5. Generates AI response based on context
6. Sends reply via Facebook API
7. Stores conversation history

---

### Conversation Flow

```
Customer comments: "ສົນໃຈອັນນີ້"
         ↓
AI detects: Intent=product_inquiry, Language=lo
         ↓
AI generates response in Lao
         ↓
Auto-reply: "ຂອບໃຈທີ່ສົນໃຈ! ອັນນີ້ລາຄາ 50,000 ກີບ ☕ ສົນໃຈສັ່ງເລີຍບໍ?"
```

---

### Supported Customer Intents

| Intent | Triggers (Lao/Thai/English) | AI Action |
|--------|----------------------------|-----------|
| `greeting` | ສະບາຍດີ, สวัสดี, hello | Welcome message |
| `price_inquiry` | ລາຄາເທົ່າໃດ, ราคาเท่าไหร่, how much | Reply with price |
| `product_inquiry` | ສົນໃຈ, สนใจ, interested | Product details |
| `variant_inquiry` | ມີສີອື່ນບໍ, มีสีอื่นไหม, other colors | Show variants |
| `stock_inquiry` | ມີບໍ, มีไหม, available | Check stock |
| `delivery_inquiry` | ສົ່ງໄດ້ບໍ, ส่งได้ไหม, can deliver | Delivery info |
| `order_intent` | ສັ່ງເລີຍ, สั่งเลย, order | Start order process |
| `payment_confirm` | ຈ່າຍແລ້ວ, จ่ายแล้ว, paid | Confirm payment |
| `tracking_inquiry` | ສົ່ງຮອດໃສ, ส่งถึงไหน, where is order | Tracking info |
| `thanks` | ຂອບໃຈ, ขอบคุณ, thank you | Appreciation |
| `cancel` | ຍົກເລີກ, ยกเลิก, cancel | Cancel order |

---

### Conversation States

| State | Description | Next Actions |
|-------|-------------|--------------|
| `new` | Just started | → `browsing` or `inquiry` |
| `browsing` | Looking at products | → `interested` |
| `inquiry` | Asking questions | → `interested` |
| `interested` | Shows interest | → `collecting_info` |
| `collecting_info` | Getting address/phone | → `order_created` |
| `order_created` | Order created | → `payment_sent` |
| `payment_sent` | Payment link sent | → `paid` |
| `paid` | Payment confirmed | → `delivering` |
| `delivering` | Being delivered | → `completed` |
| `completed` | Delivered | Done! |
| `cancelled` | Customer cancelled | End |
| `abandoned` | No response 24h+ | Can restart |

---

### Environment Variables

```bash
# Facebook/Meta Configuration
FACEBOOK_APP_ID=your_app_id
FACEBOOK_APP_SECRET=your_app_secret
FACEBOOK_WEBHOOK_VERIFY_TOKEN=your_custom_verify_token
FACEBOOK_GRAPH_API_VERSION=v18.0
```

---

### Database Tables

**conversations**
- Tracks ongoing chat conversations
- Links to brand and customer
- Stores state and context

**conversation_messages**
- Individual messages in conversation
- AI analysis results (intent, sentiment)
- Delivery status tracking

---

### Example: Complete Chatbot Conversation

```
📱 Customer: "ກາເຟນີ້ລາຄາເທົ່າໃດ?"
   AI Intent: price_inquiry
   AI Language: lo (Lao)

🤖 AI Reply: "ກາເຟນີ້ລາຄາ 35,000 ກີບ ☕ 
             ເຮັດຈາກເມັດກາເຟຄຸນນະພາບສູງ!
             ສົນໃຈສັ່ງບໍ?"

📱 Customer: "ສັ່ງ 2 ແກ້ວ"
   AI Intent: order_intent
   AI Entities: quantity=2

🤖 AI Reply: "ຂອບໃຈ! ສັ່ງ 2 ແກ້ວ = 70,000 ກີບ
             ກະລຸນາສົ່ງທີ່ຢູ່ ແລະ ເບີໂທ 📍📱"

📱 Customer: "ບ້ານດົງໂດກ 020xxxxxxxx"
   AI Intent: address_provide
   AI Entities: address="ບ້ານດົງໂດກ", phone="020xxxxxxxx"

🤖 AI Reply: "ຮັບແລ້ວ! 📦
             - 2 ແກ້ວ = 70,000 ກີບ
             - ຄ່າສົ່ງ = 15,000 ກີບ  
             - ລວມ = 85,000 ກີບ
             
             ຈ່າຍເງິນຜ່ານ BCEL OnePay:
             [QR CODE LINK]"

📱 Customer: "ຈ່າຍແລ້ວ"
   AI Intent: payment_confirm

🤖 AI Reply: "ຂອບໃຈ! ✅ ກຳລັງກວດສອບການຈ່າຍເງິນ..."
```

---

### Frontend Integration

The chatbot works automatically once webhooks are configured. For a custom chat interface:

```javascript
// Customer support dashboard - see full API in "Conversations" section

// Get conversations for brand (with filters)
const response = await fetch('/api/v1/brands/current/conversations?active=true', {
  headers: { 'Authorization': `Bearer ${token}` }
});
const { data: conversations, count } = await response.json();
console.log(`Found ${count} active conversations`);

// Get full conversation with messages
const convResponse = await fetch(`/api/v1/conversations/${conversationId}`, {
  headers: { 'Authorization': `Bearer ${token}` }
});
const conversation = await convResponse.json();

// Display in UI
console.log(`Customer: ${conversation.customer_name}`);
console.log(`State: ${conversation.state}`);
conversation.messages.forEach(msg => {
  const sender = msg.sender === 'customer' ? '👤' : '🤖';
  console.log(`${sender} ${msg.content}`);
});
```

**📚 See full [Conversations API](#conversations) section for all endpoints.**

---

### Security

- ✅ **Signature Verification** - All webhooks verified with `X-Hub-Signature-256`
- ✅ **Token Encryption** - Access tokens stored encrypted (AES-GCM)
- ✅ **No Token Exposure** - Tokens never returned in API responses
- ✅ **Rate Limiting** - Prevents abuse (recommended: use Cloudflare)

---

### Scalability: Redis Message Queue

The webhook system uses **Redis Message Queue** for handling millions of messages:

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│  Facebook   │────>│   Webhook   │────>│  Redis      │────>│   Worker    │
│  Webhook    │     │   Handler   │     │  Queue      │     │  (3 threads)│
└─────────────┘     └─────────────┘     └─────────────┘     └─────────────┘
                          │                    │                    │
                    Return 200 OK         Enqueue              Process
                    immediately           message              message
                    (< 100ms)             (< 10ms)            (async)
```

**Benefits:**
- ✅ **No Timeouts** - Returns 200 OK immediately
- ✅ **Handles Millions** - Queue can buffer millions of messages
- ✅ **Retry Logic** - Failed messages automatically retried (3 attempts)
- ✅ **Dead Letter Queue** - Failed messages stored for analysis
- ✅ **Scalable Workers** - Multiple worker goroutines process in parallel

**Queue Stats Endpoint:**
```bash
GET /api/v1/webhooks/stats

Response:
{
  "queue_length": 150,
  "dead_letter_length": 2,
  "delayed_length": 5,
  "timestamp": "2025-12-04T10:00:00Z"
}
```

---

## Conversations

### 💬 Conversation Management

Manage AI chatbot conversations with your customers. View conversation history, update customer info, and track conversation states.

**Key Features:**
- 📋 **List Conversations** - View all customer conversations
- 🔍 **Filter & Search** - Find by state, platform, language, or customer
- 📜 **Message History** - Full conversation with AI analysis
- ✏️ **Update Info** - Edit customer details and state
- 📊 **Statistics** - Conversion rates, language distribution

---

### List Conversations

Get all conversations for a brand with filtering and pagination.

**Endpoint:** `GET /brands/:id/conversations`

**Parameters:**
- `:id` - Brand UUID or "current"

**Query Parameters:**
- `state` (optional) - Filter by state: "new", "browsing", "inquiry", "interested", "collecting_info", "order_created", "payment_sent", "paid", "delivering", "completed", "cancelled", "abandoned"
- `platform` (optional) - Filter by platform: "facebook", "instagram", "tiktok", "messenger", "line"
- `language` (optional) - Filter by detected language: "lo", "th", "en"
- `converted` (optional) - Filter by conversion status: "true" or "false"
- `search` (optional) - Search by customer name, phone, or platform ID
- `active` (optional) - Filter active conversations (message in last 24h): "true"
- `since` (optional) - Filter conversations created after date (RFC3339)
- `page` (optional) - Page number (default: 1)
- `limit` (optional) - Results per page (default: 20, max: 100)

**Examples:**
```bash
# Get all conversations for current brand
GET /brands/current/conversations

# Get active conversations only
GET /brands/current/conversations?active=true

# Get conversations from Facebook
GET /brands/current/conversations?platform=facebook

# Get Lao language conversations
GET /brands/current/conversations?language=lo

# Search by customer name
GET /brands/current/conversations?search=John

# Get conversations that converted to orders
GET /brands/current/conversations?converted=true

# Combine filters
GET /brands/current/conversations?platform=facebook&state=interested&active=true
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "conv-uuid",
      "brand_id": "brand-uuid",
      "user_id": "user-uuid",
      "platform": "facebook",
      "platform_thread_id": "FB_THREAD_123",
      "customer_platform_id": "FB_USER_456",
      "customer_name": "ສົມຈິດ ວິໄລພັນ",
      "customer_profile_photo": "https://...",
      "state": "interested",
      "last_intent": "product_inquiry",
      "current_product": "product-uuid",
      "customer_phone": "+8562098765432",
      "customer_address": "ບ້ານດົງໂດກ, ນະຄອນຫຼວງວຽງຈັນ",
      "message_count": 12,
      "last_message_at": "2025-12-04T10:30:00Z",
      "detected_language": "lo",
      "converted_to_order": false,
      "created_at": "2025-12-04T09:00:00Z",
      "updated_at": "2025-12-04T10:30:00Z"
    }
  ],
  "count": 25
}
```

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current/conversations', {
  headers: { 'Authorization': `Bearer ${token}` }
});
const { data, count } = await response.json();
console.log(`Found ${count} conversations`);
data.forEach(conv => {
  console.log(`${conv.customer_name}: ${conv.state}`);
});
```

**Errors:**
- `401` - Unauthorized
- `404` - Brand not found or access denied
- `500` - Failed to fetch conversations

---

### Get Conversation

Get a specific conversation with its messages.

**Endpoint:** `GET /conversations/:id`

**Parameters:**
- `:id` - Conversation UUID

**Query Parameters:**
- `messages_limit` (optional) - Max messages to include (default: 50, max: 200)

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "conv-uuid",
  "brand_id": "brand-uuid",
  "user_id": "user-uuid",
  "platform": "facebook",
  "platform_thread_id": "FB_THREAD_123",
  "customer_platform_id": "FB_USER_456",
  "customer_name": "ສົມຈິດ ວິໄລພັນ",
  "customer_profile_photo": "https://...",
  "state": "interested",
  "last_intent": "product_inquiry",
  "current_product": "product-uuid",
  "order_id": null,
  "context": {
    "products_discussed": ["product-uuid-1", "product-uuid-2"],
    "quantity": 2,
    "preferred_color": "blue"
  },
  "customer_phone": "+8562098765432",
  "customer_address": "ບ້ານດົງໂດກ",
  "message_count": 12,
  "last_message_at": "2025-12-04T10:30:00Z",
  "first_response_at": "2025-12-04T09:00:05Z",
  "detected_language": "lo",
  "converted_to_order": false,
  "created_at": "2025-12-04T09:00:00Z",
  "updated_at": "2025-12-04T10:30:00Z",
  "brand": {
    "id": "brand-uuid",
    "name": "My Coffee Shop"
  },
  "messages": [
    {
      "id": "msg-uuid-1",
      "conversation_id": "conv-uuid",
      "sender": "customer",
      "type": "text",
      "content": "ສະບາຍດີ ສົນໃຈກາເຟລາຄາເທົ່າໃດ?",
      "detected_intent": "price_inquiry",
      "intent_confidence": 0.95,
      "detected_language": "lo",
      "sentiment_score": 0.6,
      "created_at": "2025-12-04T09:00:00Z"
    },
    {
      "id": "msg-uuid-2",
      "conversation_id": "conv-uuid",
      "sender": "ai",
      "type": "text",
      "content": "ສະບາຍດີ! ກາເຟຂອງເຮົາລາຄາ 35,000 ກີບ ☕ ເຮັດຈາກເມັດກາເຟຄຸນນະພາບສູງ! ສົນໃຈສັ່ງບໍ?",
      "delivery_status": "delivered",
      "delivered_at": "2025-12-04T09:00:03Z",
      "created_at": "2025-12-04T09:00:02Z"
    }
  ]
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/conversations/${conversationId}`, {
  headers: { 'Authorization': `Bearer ${token}` }
});
const conversation = await response.json();
console.log(`Customer: ${conversation.customer_name}`);
console.log(`State: ${conversation.state}`);
conversation.messages.forEach(msg => {
  const sender = msg.sender === 'customer' ? '👤' : '🤖';
  console.log(`${sender} ${msg.content}`);
});
```

**Errors:**
- `400` - Invalid conversation ID format
- `401` - Unauthorized
- `404` - Conversation not found or access denied

---

### Get Conversation Messages

Get messages for a conversation with full pagination.

**Endpoint:** `GET /conversations/:id/messages`

**Parameters:**
- `:id` - Conversation UUID

**Query Parameters:**
- `sender` (optional) - Filter by sender: "customer", "ai", "human"
- `type` (optional) - Filter by type: "text", "image", "product", "payment"
- `after` (optional) - Messages after timestamp (RFC3339)
- `before` (optional) - Messages before timestamp (RFC3339)
- `order` (optional) - Sort order: "asc" (oldest first, default), "desc" (newest first)
- `page` (optional) - Page number (default: 1)
- `limit` (optional) - Results per page (default: 50, max: 200)

**Examples:**
```bash
# Get all messages for conversation
GET /conversations/conv-uuid/messages

# Get only customer messages
GET /conversations/conv-uuid/messages?sender=customer

# Get messages after specific time (for polling new messages)
GET /conversations/conv-uuid/messages?after=2025-12-04T10:00:00Z

# Get newest messages first
GET /conversations/conv-uuid/messages?order=desc&limit=10
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "msg-uuid-1",
      "conversation_id": "conv-uuid",
      "sender": "customer",
      "type": "text",
      "content": "ສະບາຍດີ ສົນໃຈກາເຟລາຄາເທົ່າໃດ?",
      "platform_message_id": "FB_MSG_789",
      "detected_intent": "price_inquiry",
      "intent_confidence": 0.95,
      "extracted_entities": {
        "products": [{"product_id": "prod-uuid", "name": "Coffee", "confidence": 0.9}]
      },
      "detected_language": "lo",
      "sentiment_score": 0.6,
      "delivery_status": null,
      "created_at": "2025-12-04T09:00:00Z"
    },
    {
      "id": "msg-uuid-2",
      "conversation_id": "conv-uuid",
      "sender": "ai",
      "type": "text",
      "content": "ສະບາຍດີ! ກາເຟຂອງເຮົາລາຄາ 35,000 ກີບ ☕",
      "platform_message_id": "FB_MSG_790",
      "delivery_status": "delivered",
      "delivered_at": "2025-12-04T09:00:03Z",
      "ai_model": "gemini-2.5-flash",
      "ai_latency_ms": 450,
      "created_at": "2025-12-04T09:00:02Z"
    }
  ],
  "count": 12
}
```

**Message Fields:**
| Field | Description |
|-------|-------------|
| `sender` | Who sent: "customer", "ai", "human" |
| `type` | Message type: "text", "image", "product", "payment", "quick_reply" |
| `detected_intent` | AI-detected customer intent |
| `intent_confidence` | Confidence score (0-1) |
| `extracted_entities` | Products, quantities, phone, address extracted |
| `detected_language` | Detected language code |
| `sentiment_score` | Sentiment (-1 to 1) |
| `delivery_status` | For AI/human messages: "sent", "delivered", "read", "failed" |

**Errors:**
- `400` - Invalid conversation ID format
- `401` - Unauthorized
- `404` - Conversation not found or access denied

---

### Update Conversation

Update conversation details (state, customer info).

**Endpoint:** `PATCH /conversations/:id`

**Parameters:**
- `:id` - Conversation UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "state": "collecting_info",
  "customer_name": "ສົມຈິດ ວິໄລພັນ",
  "customer_phone": "+8562098765432",
  "customer_address": "ບ້ານດົງໂດກ, ນະຄອນຫຼວງວຽງຈັນ"
}
```

**All fields are optional** - only include fields to update.

**Valid State Values:**
- `new` - Just started
- `browsing` - Looking at products
- `inquiry` - Asking questions
- `interested` - Shows interest
- `collecting_info` - Getting address/phone
- `order_created` - Order created
- `payment_sent` - Payment link sent
- `paid` - Payment confirmed
- `delivering` - Being delivered
- `completed` - Delivered successfully
- `cancelled` - Customer cancelled
- `abandoned` - No response 24h+

**Response:** `200 OK`
```json
{
  "id": "conv-uuid",
  "state": "collecting_info",
  "customer_name": "ສົມຈິດ ວິໄລພັນ",
  "customer_phone": "+8562098765432",
  "customer_address": "ບ້ານດົງໂດກ, ນະຄອນຫຼວງວຽງຈັນ",
  ...
}
```

**Frontend access:**
```javascript
const response = await fetch(`/api/v1/conversations/${conversationId}`, {
  method: 'PATCH',
  headers: {
    'Authorization': `Bearer ${token}`,
    'Content-Type': 'application/json'
  },
  body: JSON.stringify({
    state: 'collecting_info',
    customer_phone: '+8562098765432'
  })
});
const conversation = await response.json();
```

**Errors:**
- `400` - Invalid request body or state value
- `401` - Unauthorized
- `404` - Conversation not found or access denied
- `500` - Failed to update conversation

---

### Close Conversation

Mark a conversation as completed.

**Endpoint:** `POST /conversations/:id/close`

**Parameters:**
- `:id` - Conversation UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "message": "Conversation closed successfully",
  "conversation": {
    "id": "conv-uuid",
    "state": "completed",
    ...
  }
}
```

**Errors:**
- `400` - Invalid conversation ID
- `401` - Unauthorized
- `404` - Conversation not found or access denied
- `500` - Failed to close conversation

---

### Get Conversation Statistics

Get conversation statistics for a brand.

**Endpoint:** `GET /brands/:id/conversations/stats`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "total_conversations": 450,
  "active_conversations": 25,
  "today_conversations": 15,
  "converted_to_order": 120,
  "conversion_rate": 26.67,
  "total_messages": 2500,
  "state_distribution": {
    "new": 50,
    "browsing": 80,
    "interested": 100,
    "order_created": 60,
    "completed": 120,
    "cancelled": 20,
    "abandoned": 20
  },
  "platform_distribution": {
    "facebook": 380,
    "messenger": 50,
    "tiktok": 20
  },
  "language_distribution": {
    "lo": 250,
    "th": 120,
    "en": 80
  },
  "generated_at": "2025-12-04T14:00:00Z"
}
```

**Metrics Explained:**
| Metric | Description |
|--------|-------------|
| `total_conversations` | All-time conversation count |
| `active_conversations` | Conversations with message in last 24h |
| `today_conversations` | Conversations started today |
| `converted_to_order` | Conversations that resulted in orders |
| `conversion_rate` | % of conversations that converted |
| `state_distribution` | Conversations by current state |
| `platform_distribution` | Conversations by platform |
| `language_distribution` | Conversations by detected language |

**Frontend access:**
```javascript
const response = await fetch('/api/v1/brands/current/conversations/stats', {
  headers: { 'Authorization': `Bearer ${token}` }
});
const stats = await response.json();
console.log(`Conversion rate: ${stats.conversion_rate.toFixed(2)}%`);
console.log(`Active: ${stats.active_conversations}`);
```

**Errors:**
- `401` - Unauthorized
- `404` - Brand not found or access denied
- `500` - Failed to fetch statistics

---

## Orders (E-Commerce)

### 🛒 Order Management System

Orders can be created automatically by the AI chatbot or manually via API. The system supports the full order lifecycle from creation to delivery.

**Order Sources:**
- 🤖 **AI Chatbot** - Auto-created when customer confirms order via chat
- 📱 **API** - Created manually through the API
- 🌐 **Website** - Future integration

**Order States:**
```
pending → confirmed → payment_pending → paid → preparing → ready_for_pickup → in_delivery → delivered
                                    ↓                                              ↓
                              cancelled                                        failed
```

---

### List Orders

Get all orders for a brand.

**Endpoint:** `GET /brands/:id/orders`

**Parameters:**
- `:id` - Brand UUID or "current"

**Query Parameters:**
- `status` (optional) - Filter by status
- `platform` (optional) - Filter by platform (facebook, api, etc.)
- `limit` (optional) - Max results (default: 50)
- `offset` (optional) - Pagination offset

**Examples:**
```bash
# Get all orders
GET /brands/current/orders

# Get only pending orders
GET /brands/current/orders?status=pending

# Get orders from Facebook chatbot
GET /brands/current/orders?platform=facebook
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "order-uuid",
      "order_number": "ORD-20251204-a1b2c",
      "brand_id": "brand-uuid",
      "customer_name": "John Doe",
      "customer_phone": "+8562099999999",
      "customer_address": "123 Main St, Vientiane",
      "platform": "facebook",
      "status": "pending",
      "payment_method": "cod",
      "subtotal": 70000,
      "delivery_fee": 15000,
      "total": 85000,
      "currency": "LAK",
      "items": [
        {
          "id": "item-uuid",
          "product_name": "Caramel Latte",
          "quantity": 2,
          "unit_price": 35000,
          "total_price": 70000
        }
      ],
      "created_at": "2025-12-04T10:00:00Z"
    }
  ],
  "count": 15
}
```

---

### Get Order Statistics

Get order statistics for a brand.

**Endpoint:** `GET /brands/:id/orders/stats`

**Response:** `200 OK`
```json
{
  "total_orders": 150,
  "pending_orders": 12,
  "completed_orders": 120,
  "cancelled_orders": 18,
  "total_revenue": 12500000,
  "today_orders": 8,
  "today_revenue": 680000
}
```

---

### Create Order

Create a new order manually.

**Endpoint:** `POST /orders`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "brand_id": "brand-uuid",
  "customer_name": "John Doe",
  "customer_phone": "+8562099999999",
  "customer_address": "123 Main St, Vientiane",
  "platform": "api",
  "payment_method": "cod",
  "delivery_fee": 15000,
  "currency": "LAK",
  "items": [
    {
      "product_id": "product-uuid",
      "product_name": "Caramel Latte",
      "quantity": 2,
      "unit_price": 35000
    }
  ],
  "notes": "Extra sugar please"
}
```

**Response:** `201 Created`
```json
{
  "id": "order-uuid",
  "order_number": "ORD-20251204-a1b2c",
  "status": "pending",
  "total": 85000,
  "currency": "LAK",
  "items": [...],
  "created_at": "2025-12-04T10:00:00Z"
}
```

---

### Get Order

Get details of a specific order.

**Endpoint:** `GET /orders/:order_id`

**Response:** `200 OK`
```json
{
  "id": "order-uuid",
  "order_number": "ORD-20251204-a1b2c",
  "brand_id": "brand-uuid",
  "conversation_id": "conv-uuid",
  "customer_name": "John Doe",
  "customer_phone": "+8562099999999",
  "customer_address": "123 Main St, Vientiane",
  "platform": "facebook",
  "status": "paid",
  "payment_method": "bcel_onepay",
  "subtotal": 70000,
  "delivery_fee": 15000,
  "discount": 0,
  "tax": 0,
  "total": 85000,
  "currency": "LAK",
  "payment_reference": "BCEL123456",
  "paid_at": "2025-12-04T10:15:00Z",
  "delivery_provider": "lalamove",
  "delivery_tracking_id": "LAL123456",
  "estimated_delivery": "2025-12-04T11:00:00Z",
  "items": [...],
  "status_history": [
    {
      "from_status": "",
      "to_status": "pending",
      "changed_by": "system",
      "created_at": "2025-12-04T10:00:00Z"
    },
    {
      "from_status": "pending",
      "to_status": "paid",
      "changed_by": "system",
      "notes": "Payment confirmed via BCEL OnePay",
      "created_at": "2025-12-04T10:15:00Z"
    }
  ],
  "created_at": "2025-12-04T10:00:00Z"
}
```

---

### Update Order

Update order details.

**Endpoint:** `PUT /orders/:order_id`

**Request:**
```json
{
  "customer_address": "456 New Address, Vientiane",
  "delivery_fee": 20000,
  "notes": "Updated notes"
}
```

**Response:** `200 OK` - Returns updated order

**Note:** Cannot update delivered or cancelled orders.

---

### Update Order Status

Change order status (with validation).

**Endpoint:** `PATCH /orders/:order_id/status`

**Request:**
```json
{
  "status": "paid",
  "notes": "Payment confirmed via BCEL OnePay"
}
```

**Valid Status Transitions:**
```
pending → confirmed, payment_pending, cancelled
confirmed → payment_pending, paid, cancelled
payment_pending → paid, cancelled
paid → preparing, refunded
preparing → ready_for_pickup, in_delivery
ready_for_pickup → in_delivery
in_delivery → delivered, failed
failed → in_delivery, cancelled, refunded
```

**Response:** `200 OK`
```json
{
  "id": "order-uuid",
  "status": "paid",
  "paid_at": "2025-12-04T10:15:00Z",
  ...
}
```

**Errors:**
- `400` - Invalid status transition

---

### Cancel Order

Cancel an order.

**Endpoint:** `POST /orders/:order_id/cancel`

**Request:**
```json
{
  "reason": "Customer requested cancellation"
}
```

**Response:** `200 OK`
```json
{
  "id": "order-uuid",
  "status": "cancelled",
  "cancel_reason": "Customer requested cancellation",
  "cancelled_by": "admin",
  "cancelled_at": "2025-12-04T10:30:00Z"
}
```

**Note:** Can only cancel pending, confirmed, or payment_pending orders.

---

### Delete Order

Delete an order (only pending or cancelled).

**Endpoint:** `DELETE /orders/:order_id`

**Response:** `204 No Content`

**Note:** Can only delete pending or cancelled orders.

---

### Order Status Values

| Status | Description |
|--------|-------------|
| `pending` | Order created, awaiting confirmation |
| `confirmed` | Order confirmed by customer |
| `payment_pending` | Awaiting payment |
| `paid` | Payment received |
| `preparing` | Being prepared |
| `ready_for_pickup` | Ready for delivery pickup |
| `in_delivery` | Out for delivery |
| `delivered` | Successfully delivered |
| `cancelled` | Cancelled by customer or admin |
| `refunded` | Payment refunded |
| `failed` | Delivery failed |

---

### Payment Methods

| Method | Description |
|--------|-------------|
| `cod` | Cash on Delivery |
| `bcel_onepay` | BCEL OnePay (Laos) |
| `promptpay` | PromptPay (Thailand) |
| `bank_transfer` | Bank transfer |
| `qr` | Generic QR payment |
| `pending` | Not yet selected |

---

### AI Chatbot Order Flow

When a customer orders via AI chatbot:

```
1. Customer: "ສັ່ງ 2 ແກ້ວ" (Order 2 cups)
   AI: Detects order intent
   
2. AI: "ກະລຸນາສົ່ງທີ່ຢູ່ ແລະ ເບີໂທ"
   (Please send address and phone)
   
3. Customer: "ບ້ານດົງໂດກ 020xxxxxxxx"
   AI: Extracts address and phone
   
4. AI creates order automatically:
   {
     "conversation_id": "conv-uuid",
     "customer_phone": "020xxxxxxxx",
     "customer_address": "ບ້ານດົງໂດກ",
     "platform": "facebook",
     "status": "pending",
     "items": [...]
   }
   
5. AI: "ສັ່ງແລ້ວ! ລວມ 85,000 ກີບ
        ຈ່າຍເງິນຜ່ານ BCEL OnePay: [link]"
```

---

## Payments

### 💳 Payment Integration - Phapay (Laos)

The payment system integrates with **Phapay** payment gateway for Laos, supporting:
- **BCEL OnePay** - Most popular in Laos
- **LDB** - Lao Development Bank
- **JDB** - Joint Development Bank
- **APB** - Agricultural Promotion Bank
- **LVB** - Lao-Viet Bank
- **Phongsavanh Bank**
- **BIC Lao**

**Payment Flow:**
1. Create payment request for order
2. Redirect customer to payment URL or show QR code
3. Customer completes payment on Phapay
4. Phapay sends webhook notification
5. Order status automatically updated to "paid"

---

### Create Order Payment ⭐ **NEW**

Create a payment request for an order. Returns payment URL and QR code for customer.

**Endpoint:** `POST /orders/:order_id/payments`

**Parameters:**
- `:order_id` - Order UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request (Optional):**
```json
{
  "provider": "phapay"
}
```

**Provider Options:**
- `phapay` (default) - Phapay payment gateway
- `bcel_onepay` - BCEL OnePay direct
- `cod` - Cash on delivery (no payment URL)

**Response:** `201 Created`
```json
{
  "payment_id": "550e8400-e29b-41d4-a716-446655440001",
  "transaction_ref": "PAY-20251204-143025-a1b2c3d4",
  "order_id": "550e8400-e29b-41d4-a716-446655440000",
  "order_number": "ORD-20251204-abc12",
  "amount": 125000.00,
  "currency": "LAK",
  "payment_url": "https://api.phajay.co/pay/INV_a1b2c3d4",
  "qr_code_url": "https://api.phajay.co/qr/INV_a1b2c3d4.png",
  "qr_code_data": "00020101021229390016...",
  "expires_at": "2025-12-04T15:00:25Z",
  "status": "pending",
  "provider": "phapay"
}
```

**Usage:**
1. Call this endpoint to get payment URL
2. Redirect customer to `payment_url` or display `qr_code_url`
3. Customer completes payment
4. Webhook updates order status automatically
5. Or poll `GET /payments/:payment_id` for status

**Re-using Existing Payment:**
If a pending payment exists for the order (not expired), it returns the existing payment instead of creating a new one.

**Errors:**
- `400` - Order cannot accept payment in current status
- `401` - Unauthorized
- `404` - Order not found or access denied
- `500` - Failed to create payment

---

### Get Payment Status ⭐ **NEW**

Get current status of a payment. Checks real-time status with Phapay if payment is pending.

**Endpoint:** `GET /payments/:payment_id`

**Parameters:**
- `:payment_id` - Payment UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440001",
  "transaction_ref": "PAY-20251204-143025-a1b2c3d4",
  "order_id": "550e8400-e29b-41d4-a716-446655440000",
  "provider": "phapay",
  "invoice_id": "INV_a1b2c3d4",
  "amount": 125000.00,
  "currency": "LAK",
  "status": "paid",
  "payment_url": "https://api.phajay.co/pay/INV_a1b2c3d4",
  "paid_at": "2025-12-04T14:35:00Z",
  "fee": 1250.00,
  "customer_name": "ສົມຈິດ ວິໄລພັນ",
  "customer_phone": "+8562098765432",
  "created_at": "2025-12-04T14:30:25Z",
  "updated_at": "2025-12-04T14:35:00Z"
}
```

**Payment Statuses:**
| Status | Description |
|--------|-------------|
| `pending` | Payment created, waiting for customer |
| `processing` | Payment being processed |
| `paid` | Payment successful ✅ |
| `failed` | Payment failed |
| `expired` | Payment link expired (30 min default) |
| `cancelled` | Payment cancelled by user or admin |
| `refunded` | Payment fully refunded |
| `partial` | Payment partially refunded |

**Errors:**
- `400` - Invalid payment ID format
- `401` - Unauthorized
- `404` - Payment not found or access denied

---

### List Order Payments ⭐ **NEW**

List all payment attempts for an order.

**Endpoint:** `GET /orders/:order_id/payments`

**Parameters:**
- `:order_id` - Order UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440002",
      "transaction_ref": "PAY-20251204-143025-a1b2c3d4",
      "provider": "phapay",
      "amount": 125000.00,
      "currency": "LAK",
      "status": "paid",
      "paid_at": "2025-12-04T14:35:00Z",
      "created_at": "2025-12-04T14:30:25Z"
    },
    {
      "id": "550e8400-e29b-41d4-a716-446655440001",
      "transaction_ref": "PAY-20251204-140000-x1y2z3w4",
      "provider": "phapay",
      "amount": 125000.00,
      "currency": "LAK",
      "status": "expired",
      "created_at": "2025-12-04T14:00:00Z"
    }
  ],
  "count": 2
}
```

**Errors:**
- `400` - Invalid order ID format
- `401` - Unauthorized
- `404` - Order not found or access denied

---

### Refund Payment ⭐ **NEW**

Refund a payment (full or partial).

**Endpoint:** `POST /payments/:payment_id/refund`

**Parameters:**
- `:payment_id` - Payment UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "amount": 50000.00,
  "reason": "Customer returned item"
}
```

**Fields:**
| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `amount` | number | No | Refund amount. Omit for full refund |
| `reason` | string | Yes | Reason for refund |

**Response:** `200 OK`
```json
{
  "message": "Refund processed successfully",
  "refund_ref": "REF_e5f6g7h8",
  "refund_amount": 50000.00,
  "payment": {
    "id": "550e8400-e29b-41d4-a716-446655440001",
    "status": "partial",
    "amount": 125000.00,
    "refund_amount": 50000.00,
    "refund_reason": "Customer returned item",
    "refunded_at": "2025-12-04T15:00:00Z"
  }
}
```

**Refund Rules:**
- Can only refund `paid` payments
- Partial refunds allowed (specify `amount`)
- Full refund if `amount` is omitted
- Cannot refund more than original amount
- Order status updated to `refunded` after full refund

**Errors:**
- `400` - Cannot refund in current status / amount exceeds available
- `401` - Unauthorized
- `404` - Payment not found or access denied
- `500` - Refund processing failed

---

### Cancel Payment ⭐ **NEW**

Cancel a pending payment.

**Endpoint:** `POST /payments/:payment_id/cancel`

**Parameters:**
- `:payment_id` - Payment UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "message": "Payment cancelled successfully",
  "payment": {
    "id": "550e8400-e29b-41d4-a716-446655440001",
    "status": "cancelled",
    "cancelled_at": "2025-12-04T14:45:00Z"
  }
}
```

**Cancel Rules:**
- Can only cancel `pending` or `processing` payments
- Order status reverts to `pending` after cancellation
- Customer can create new payment request

**Errors:**
- `400` - Cannot cancel in current status
- `401` - Unauthorized
- `404` - Payment not found or access denied

---

### Phapay Webhook ⭐ **UPDATED**

Handle payment webhooks from Phapay (server-to-server). Called automatically when payment status changes.

**Endpoint:** `POST /webhooks/phapay`

**Headers:**
```
X-Phapay-Signature: hmac-sha256-signature
Content-Type: application/json
```

**Request:**
```json
{
  "event": "payment.success",
  "invoice_id": "INV_a1b2c3d4",
  "transaction_id": "TXN_123456789",
  "order_id": "550e8400-e29b-41d4-a716-446655440000",
  "merchant_id": "your-merchant-id",
  "amount": 125000.00,
  "currency": "LAK",
  "status": "paid",
  "paid_amount": 125000.00,
  "paid_at": "2025-12-04T14:35:00Z",
  "payment_method": "bcel_onepay",
  "fee": 1250.00,
  "timestamp": "2025-12-04T14:35:01Z",
  "signature": "hmac-sha256-signature"
}
```

**Response:** `200 OK`
```json
{
  "message": "Webhook processed successfully"
}
```

**Webhook Events:**
| Event | Description | Action |
|-------|-------------|--------|
| `payment.success` | Payment completed | Order → `paid` |
| `payment.failed` | Payment failed | Payment → `failed` |
| `payment.expired` | Payment link expired | Payment → `expired` |
| `payment.cancelled` | Payment cancelled | Payment → `cancelled` |
| `refund.completed` | Refund processed | Payment → `refunded`/`partial` |

**Security:**
- Signature verified using HMAC-SHA256 with webhook secret
- Idempotent (duplicate webhooks safely ignored)
- Stores raw webhook payload for audit

**Automatic Actions on Payment Success:**
1. Payment status → `paid`
2. Order status → `paid`
3. Order `paid_at` timestamp set
4. Status history entry created
5. Ready for preparation/delivery

---

### Get Subscription Status (Legacy)

Get current subscription status for a brand.

**Endpoint:** `GET /brands/:id/subscription`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "subscription_status": "active",
  "subscription_expiry": "2025-12-27T00:00:00Z",
  "payments": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440001",
      "transaction_ref": "PAY-20251127-100000-abcd1234",
      "provider": "phapay",
      "amount": 29.00,
      "currency": "USD",
      "status": "paid",
      "created_at": "2025-11-27T10:00:00Z",
      "paid_at": "2025-11-27T10:05:00Z"
    }
  ]
}
```

---

### Payment Configuration

**Environment Variables:**
```bash
# Phapay Configuration
PHAPAY_BASE_URL=https://api.phajay.co/v1
PHAPAY_MERCHANT_ID=your-merchant-id
PHAPAY_API_KEY=your-api-key
PHAPAY_API_SECRET=your-api-secret
PHAPAY_WEBHOOK_SECRET=your-webhook-secret
PHAPAY_CALLBACK_URL=https://your-api.com/api/v1/webhooks/phapay
PHAPAY_SUCCESS_URL=https://your-app.com/payment/success
PHAPAY_CANCEL_URL=https://your-app.com/payment/cancel
```

**Testing Without Phapay:**
If Phapay is not configured, the system automatically creates mock payments:
- Mock payment URLs (sandbox)
- Mock QR codes
- Use `GET /payments/:payment_id` to manually check status
- Update order status manually for testing

---

## Analytics Dashboard

### 📊 Business Intelligence & Metrics

The Analytics API provides comprehensive business metrics for your dashboard. Track conversations, revenue, content performance, and more.

**Available Analytics:**
- 🎯 **Overview** - Dashboard summary with key metrics
- 💬 **Conversations** - AI chatbot performance metrics
- 💰 **Payments** - Revenue and transaction analytics
- 📝 **Content** - Posts and content plan metrics

---

### Get Overview Analytics ⭐ **NEW**

Get a comprehensive dashboard summary with all key metrics.

**Endpoint:** `GET /brands/:id/analytics/overview`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "total_orders": 150,
  "today_orders": 12,
  "pending_orders": 8,
  "completed_orders": 120,
  "total_revenue": 12500000,
  "today_revenue": 850000,
  "month_revenue": 8500000,
  "currency": "LAK",
  "total_conversations": 450,
  "active_conversations": 25,
  "today_conversations": 15,
  "total_messages": 2500,
  "total_posts": 180,
  "draft_posts": 30,
  "approved_posts": 50,
  "posted_posts": 100,
  "total_plans": 6,
  "total_products": 25,
  "active_products": 20,
  "period_start": "2025-12-01T00:00:00Z",
  "period_end": "2025-12-04T14:00:00Z",
  "generated_at": "2025-12-04T14:00:00Z"
}
```

**Use Case:**
- Main dashboard cards
- Quick business overview
- Real-time KPIs

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found

---

### Get Conversation Analytics ⭐ **NEW**

Get detailed AI chatbot and conversation metrics.

**Endpoint:** `GET /brands/:id/analytics/conversations`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "total_conversations": 450,
  "active_conversations": 25,
  "new_conversations": 85,
  "total_messages": 2500,
  "customer_messages": 1400,
  "ai_messages": 1100,
  "avg_messages_per_conversation": 5.56,
  "language_distribution": {
    "lo": 250,
    "th": 120,
    "en": 80
  },
  "state_distribution": {
    "new": 50,
    "browsing": 80,
    "interested": 120,
    "order_created": 100,
    "paid": 60,
    "completed": 40
  },
  "platform_distribution": {
    "facebook": 380,
    "messenger": 50,
    "tiktok": 20
  },
  "daily_conversations": [
    {"date": "2025-11-28", "count": 15},
    {"date": "2025-11-29", "count": 18},
    {"date": "2025-11-30", "count": 12},
    {"date": "2025-12-01", "count": 20},
    {"date": "2025-12-02", "count": 22},
    {"date": "2025-12-03", "count": 25},
    {"date": "2025-12-04", "count": 18}
  ],
  "daily_messages": [
    {"date": "2025-11-28", "count": 85},
    {"date": "2025-11-29", "count": 92},
    {"date": "2025-11-30", "count": 78},
    {"date": "2025-12-01", "count": 105},
    {"date": "2025-12-02", "count": 112},
    {"date": "2025-12-03", "count": 130},
    {"date": "2025-12-04", "count": 95}
  ],
  "period_start": "2025-11-28T00:00:00Z",
  "period_end": "2025-12-04T14:00:00Z",
  "generated_at": "2025-12-04T14:00:00Z"
}
```

**Metrics Explained:**
| Metric | Description |
|--------|-------------|
| `active_conversations` | Conversations with messages in last 24h |
| `new_conversations` | Conversations created in period (7 days) |
| `avg_messages_per_conversation` | Average messages per conversation |
| `language_distribution` | Messages by detected language (lo, th, en) |
| `state_distribution` | Conversations by current state |
| `platform_distribution` | Conversations by source platform |
| `daily_conversations` | New conversations per day (7 days) |
| `daily_messages` | Messages sent per day (7 days) |

**Use Case:**
- AI chatbot performance dashboard
- Language support planning
- Customer engagement tracking
- Platform ROI analysis

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found

---

### Get Payment Analytics ⭐ **NEW**

Get detailed revenue and payment transaction metrics.

**Endpoint:** `GET /brands/:id/analytics/payments`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "total_revenue": 12500000,
  "today_revenue": 850000,
  "week_revenue": 4500000,
  "month_revenue": 8500000,
  "currency": "LAK",
  "total_transactions": 180,
  "successful_payments": 150,
  "failed_payments": 20,
  "pending_payments": 8,
  "refunded_payments": 2,
  "success_rate": 88.24,
  "avg_order_value": 83333.33,
  "total_refunded": 250000,
  "total_fees": 125000,
  "provider_distribution": {
    "phapay": 120,
    "bcel_onepay": 40,
    "cod": 20
  },
  "status_distribution": {
    "paid": 150,
    "pending": 8,
    "failed": 20,
    "refunded": 2
  },
  "daily_revenue": [
    {"date": "2025-11-28", "revenue": 650000, "count": 8},
    {"date": "2025-11-29", "revenue": 720000, "count": 9},
    {"date": "2025-11-30", "revenue": 580000, "count": 7},
    {"date": "2025-12-01", "revenue": 850000, "count": 10},
    {"date": "2025-12-02", "revenue": 920000, "count": 11},
    {"date": "2025-12-03", "revenue": 780000, "count": 9},
    {"date": "2025-12-04", "revenue": 850000, "count": 10}
  ],
  "daily_transactions": [
    {"date": "2025-11-28", "count": 10},
    {"date": "2025-11-29", "count": 12},
    {"date": "2025-11-30", "count": 8},
    {"date": "2025-12-01", "count": 13},
    {"date": "2025-12-02", "count": 15},
    {"date": "2025-12-03", "count": 11},
    {"date": "2025-12-04", "count": 12}
  ],
  "period_start": "2025-11-28T00:00:00Z",
  "period_end": "2025-12-04T14:00:00Z",
  "generated_at": "2025-12-04T14:00:00Z"
}
```

**Metrics Explained:**
| Metric | Description |
|--------|-------------|
| `total_revenue` | All-time revenue from successful payments |
| `today_revenue` | Revenue from today's payments |
| `week_revenue` | Revenue from last 7 days |
| `month_revenue` | Revenue from current month |
| `success_rate` | Percentage of successful payments |
| `avg_order_value` | Average payment amount |
| `total_refunded` | Total amount refunded |
| `total_fees` | Payment gateway fees |
| `provider_distribution` | Payments by provider (phapay, bcel, cod) |
| `daily_revenue` | Revenue per day with transaction count |

**Use Case:**
- Revenue dashboard
- Payment success monitoring
- Provider performance comparison
- Financial reporting

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found

---

### Get Content Analytics ⭐ **NEW**

Get detailed content and post performance metrics.

**Endpoint:** `GET /brands/:id/analytics/content`

**Parameters:**
- `:id` - Brand UUID or "current"

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "total_posts": 180,
  "draft_posts": 30,
  "approved_posts": 50,
  "posted_posts": 100,
  "failed_posts": 0,
  "paused_posts": 0,
  "total_plans": 6,
  "completed_plans": 5,
  "generating_plans": 0,
  "queued_plans": 0,
  "failed_plans": 1,
  "ai_generated_posts": 150,
  "manual_posts": 30,
  "ai_percentage": 83.33,
  "platform_distribution": {
    "facebook": 100,
    "instagram": 50,
    "tiktok": 30
  },
  "theme_distribution": {
    "product_highlights": 60,
    "tips": 45,
    "brand_story": 30,
    "promotional": 15
  },
  "status_distribution": {
    "draft": 30,
    "approved": 50,
    "posted": 100
  },
  "daily_posts": [
    {"date": "2025-11-28", "count": 5},
    {"date": "2025-11-29", "count": 8},
    {"date": "2025-11-30", "count": 3},
    {"date": "2025-12-01", "count": 10},
    {"date": "2025-12-02", "count": 12},
    {"date": "2025-12-03", "count": 7},
    {"date": "2025-12-04", "count": 6}
  ],
  "period_start": "2025-11-28T00:00:00Z",
  "period_end": "2025-12-04T14:00:00Z",
  "generated_at": "2025-12-04T14:00:00Z"
}
```

**Metrics Explained:**
| Metric | Description |
|--------|-------------|
| `total_posts` | All posts for the brand |
| `draft_posts` | Posts awaiting approval |
| `approved_posts` | Posts approved, waiting to be posted |
| `posted_posts` | Successfully published posts |
| `ai_generated_posts` | Posts created by AI content plans |
| `manual_posts` | Posts created manually |
| `ai_percentage` | % of posts that are AI-generated |
| `platform_distribution` | Posts by target platform |
| `theme_distribution` | AI posts by content theme |
| `daily_posts` | Posts created per day (7 days) |

**Use Case:**
- Content calendar overview
- AI vs manual content ratio
- Platform content distribution
- Content plan performance

**Errors:**
- `400` - Invalid brand ID
- `401` - Unauthorized
- `404` - Brand not found

---

### Frontend Dashboard Example

```javascript
// Fetch all analytics for dashboard
const fetchDashboardData = async (brandId = 'current') => {
  const headers = { 'Authorization': `Bearer ${token}` };
  
  // Fetch all analytics in parallel
  const [overview, conversations, payments, content] = await Promise.all([
    fetch(`/api/v1/brands/${brandId}/analytics/overview`, { headers }).then(r => r.json()),
    fetch(`/api/v1/brands/${brandId}/analytics/conversations`, { headers }).then(r => r.json()),
    fetch(`/api/v1/brands/${brandId}/analytics/payments`, { headers }).then(r => r.json()),
    fetch(`/api/v1/brands/${brandId}/analytics/content`, { headers }).then(r => r.json())
  ]);
  
  return { overview, conversations, payments, content };
};

// Example: Display revenue chart
const displayRevenueChart = (payments) => {
  const chartData = payments.daily_revenue.map(d => ({
    date: d.date,
    revenue: d.revenue,
    transactions: d.count
  }));
  
  // Render chart with your favorite library (Chart.js, Recharts, etc.)
  renderChart(chartData);
};

// Example: Display key metrics cards
const displayMetricCards = (overview) => {
  console.log(`💰 Total Revenue: ${overview.total_revenue.toLocaleString()} ${overview.currency}`);
  console.log(`📦 Today Orders: ${overview.today_orders}`);
  console.log(`💬 Active Chats: ${overview.active_conversations}`);
  console.log(`📝 Posts: ${overview.total_posts} (${overview.posted_posts} published)`);
};
```

---

## Notifications (Push)

### 🔔 Push Notification System

The notification system provides real-time push notifications to mobile Flutter apps using Firebase Cloud Messaging (FCM). It handles:

- **Order Notifications** - New orders, status updates
- **Payment Notifications** - Payment success, failed, refunds
- **Chat Notifications** - New conversations, customer messages
- **Content Notifications** - Content plan complete, posts published
- **System Notifications** - Account alerts, subscription updates

**Key Features:**
- ✅ **FCM Integration** - Works with iOS, Android, and Web
- ✅ **Notification Inbox** - Stores all notifications for later viewing
- ✅ **Preferences** - Users control which notifications they receive
- ✅ **Quiet Hours** - Respect user's rest time
- ✅ **Multi-device** - Send to all user's registered devices
- ✅ **Retry Logic** - Automatic retries for failed deliveries
- ✅ **Dead Letter Queue** - Failed notifications stored for analysis

---

### Register Device

Register a device for push notifications. Called from Flutter app after getting FCM token.

**Endpoint:** `POST /notifications/register-device`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "device_id": "unique-device-id-from-flutter",
  "fcm_token": "fcm-registration-token-from-firebase",
  "platform": "ios",
  "device_name": "iPhone 15 Pro",
  "app_version": "1.0.0",
  "os_version": "iOS 17.0"
}
```

**Required Fields:**
- `device_id` (string) - Unique device identifier (use Flutter's device_info package)
- `fcm_token` (string) - FCM registration token from Firebase
- `platform` (string) - "ios", "android", or "web"

**Optional Fields:**
- `device_name` (string) - Human-readable device name
- `app_version` (string) - App version number
- `os_version` (string) - OS version string

**Response:** `201 Created`
```json
{
  "id": "device-token-uuid",
  "user_id": "user-uuid",
  "device_id": "unique-device-id-from-flutter",
  "fcm_token": "fcm-registration-token...",
  "platform": "ios",
  "device_name": "iPhone 15 Pro",
  "app_version": "1.0.0",
  "os_version": "iOS 17.0",
  "is_active": true,
  "last_used_at": "2025-12-04T10:00:00Z",
  "created_at": "2025-12-04T10:00:00Z"
}
```

**Flutter Example:**
```dart
// Get FCM token from Firebase
final fcmToken = await FirebaseMessaging.instance.getToken();

// Get device ID
final deviceInfo = await DeviceInfoPlugin().androidInfo; // or iosInfo
final deviceId = deviceInfo.id;

// Register with backend
final response = await http.post(
  Uri.parse('$baseUrl/notifications/register-device'),
  headers: {
    'Authorization': 'Bearer $accessToken',
    'Content-Type': 'application/json',
  },
  body: jsonEncode({
    'device_id': deviceId,
    'fcm_token': fcmToken,
    'platform': Platform.isIOS ? 'ios' : 'android',
    'device_name': deviceInfo.model,
    'app_version': '1.0.0',
  }),
);
```

**Behavior:**
- If device already registered, updates the FCM token
- Creates default notification preferences if not exist
- Multiple devices per user supported

**Errors:**
- `400` - Invalid request body or missing required fields
- `401` - Unauthorized
- `500` - Failed to register device

---

### Unregister Device

Remove a device from push notifications (on logout or app uninstall).

**Endpoint:** `DELETE /notifications/unregister-device/:device_id`

**Parameters:**
- `:device_id` - The unique device identifier

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content`

**Flutter Example:**
```dart
// On logout
await http.delete(
  Uri.parse('$baseUrl/notifications/unregister-device/$deviceId'),
  headers: {'Authorization': 'Bearer $accessToken'},
);
```

**Errors:**
- `400` - Invalid device ID
- `401` - Unauthorized
- `404` - Device not found
- `500` - Failed to unregister device

---

### List Notifications

Get notification inbox for the authenticated user.

**Endpoint:** `GET /notifications`

**Query Parameters:**
- `is_read` (optional) - Filter by read status: "true" or "false"
- `type` (optional) - Filter by type: "order", "payment", "chat", "content", "system"
- `page` (optional) - Page number (default: 1)
- `limit` (optional) - Results per page (default: 20, max: 100)

**Examples:**
```bash
# Get all notifications
GET /notifications

# Get unread notifications only
GET /notifications?is_read=false

# Get order notifications
GET /notifications?type=order

# Paginated results
GET /notifications?page=2&limit=20
```

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "notif-uuid-1",
      "user_id": "user-uuid",
      "brand_id": "brand-uuid",
      "type": "order",
      "priority": "high",
      "title": "🛒 New Order!",
      "body": "Order ORD-20251204-abc12 - LAK 85,000.00",
      "data": {
        "order_id": "order-uuid",
        "deep_link": "/orders/order-uuid",
        "action": "view_order"
      },
      "is_read": false,
      "is_sent": true,
      "sent_at": "2025-12-04T10:00:05Z",
      "created_at": "2025-12-04T10:00:00Z"
    },
    {
      "id": "notif-uuid-2",
      "user_id": "user-uuid",
      "brand_id": "brand-uuid",
      "type": "payment",
      "priority": "high",
      "title": "💰 Payment Received!",
      "body": "Order ORD-20251204-abc12 paid - LAK 85,000.00",
      "data": {
        "order_id": "order-uuid",
        "deep_link": "/orders/order-uuid"
      },
      "is_read": true,
      "read_at": "2025-12-04T10:05:00Z",
      "is_sent": true,
      "sent_at": "2025-12-04T10:01:00Z",
      "created_at": "2025-12-04T10:00:55Z"
    }
  ],
  "count": 50
}
```

**Notification Types:**
| Type | Description | Priority |
|------|-------------|----------|
| `order` | New orders, status changes | high |
| `payment` | Payment success, failed, refunds | high |
| `chat` | New conversations, messages | normal |
| `content` | Content plan complete, posts | normal |
| `system` | Account alerts, subscription | low |
| `delivery` | Delivery updates | high |
| `marketing` | Promotional notifications | low |

**Errors:**
- `401` - Unauthorized
- `500` - Failed to fetch notifications

---

### Get Unread Count

Get count of unread notifications (for badge display).

**Endpoint:** `GET /notifications/unread-count`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "unread_count": 5
}
```

**Flutter Example:**
```dart
// Fetch unread count for badge
final response = await http.get(
  Uri.parse('$baseUrl/notifications/unread-count'),
  headers: {'Authorization': 'Bearer $accessToken'},
);
final data = jsonDecode(response.body);
final badgeCount = data['unread_count'];
```

**Errors:**
- `401` - Unauthorized
- `500` - Failed to get count

---

### Mark Notification as Read

Mark a single notification as read.

**Endpoint:** `PATCH /notifications/:id/read`

**Parameters:**
- `:id` - Notification UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "notif-uuid",
  "is_read": true,
  "read_at": "2025-12-04T10:10:00Z",
  ...
}
```

**Errors:**
- `400` - Invalid notification ID
- `401` - Unauthorized
- `404` - Notification not found
- `500` - Failed to mark as read

---

### Mark All as Read

Mark all notifications as read.

**Endpoint:** `PATCH /notifications/read-all`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "message": "All notifications marked as read"
}
```

**Errors:**
- `401` - Unauthorized
- `500` - Failed to mark as read

---

### Delete Notification

Delete a notification from inbox.

**Endpoint:** `DELETE /notifications/:id`

**Parameters:**
- `:id` - Notification UUID

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `204 No Content`

**Errors:**
- `400` - Invalid notification ID
- `401` - Unauthorized
- `404` - Notification not found
- `500` - Failed to delete

---

### Get Notification Preferences

Get user's notification preferences.

**Endpoint:** `GET /notifications/preferences`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "id": "pref-uuid",
  "user_id": "user-uuid",
  "order_notifications": true,
  "payment_notifications": true,
  "chat_notifications": true,
  "content_notifications": true,
  "system_notifications": true,
  "marketing_notifications": false,
  "push_enabled": true,
  "email_enabled": false,
  "sms_enabled": false,
  "quiet_hours_enabled": true,
  "quiet_hours_start": "22:00",
  "quiet_hours_end": "08:00",
  "quiet_hours_timezone": "Asia/Vientiane",
  "language": "lo",
  "created_at": "2025-12-04T10:00:00Z",
  "updated_at": "2025-12-04T10:00:00Z"
}
```

**Preference Fields:**
| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `order_notifications` | bool | true | New orders, status changes |
| `payment_notifications` | bool | true | Payment updates |
| `chat_notifications` | bool | true | New messages |
| `content_notifications` | bool | true | Content plan updates |
| `system_notifications` | bool | true | Account alerts |
| `marketing_notifications` | bool | false | Promotional content |
| `push_enabled` | bool | true | Master push switch |
| `email_enabled` | bool | false | Email notifications |
| `sms_enabled` | bool | false | SMS notifications |
| `quiet_hours_enabled` | bool | false | Enable quiet hours |
| `quiet_hours_start` | string | null | Start time (HH:MM) |
| `quiet_hours_end` | string | null | End time (HH:MM) |
| `quiet_hours_timezone` | string | null | User's timezone |
| `language` | string | "en" | Notification language |

**Errors:**
- `401` - Unauthorized
- `500` - Failed to get preferences

---

### Update Notification Preferences

Update notification preferences.

**Endpoint:** `PUT /notifications/preferences`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json
```

**Request:**
```json
{
  "order_notifications": true,
  "payment_notifications": true,
  "chat_notifications": true,
  "content_notifications": false,
  "marketing_notifications": false,
  "push_enabled": true,
  "quiet_hours_enabled": true,
  "quiet_hours_start": "22:00",
  "quiet_hours_end": "08:00",
  "quiet_hours_timezone": "Asia/Vientiane",
  "language": "lo"
}
```

**All fields are optional** - only include fields to update.

**Response:** `200 OK`
```json
{
  "id": "pref-uuid",
  "order_notifications": true,
  "payment_notifications": true,
  "chat_notifications": true,
  "content_notifications": false,
  ...
  "updated_at": "2025-12-04T10:15:00Z"
}
```

**Flutter Example:**
```dart
// Update preferences
await http.put(
  Uri.parse('$baseUrl/notifications/preferences'),
  headers: {
    'Authorization': 'Bearer $accessToken',
    'Content-Type': 'application/json',
  },
  body: jsonEncode({
    'quiet_hours_enabled': true,
    'quiet_hours_start': '22:00',
    'quiet_hours_end': '08:00',
    'quiet_hours_timezone': 'Asia/Vientiane',
  }),
);
```

**Errors:**
- `400` - Invalid request body
- `401` - Unauthorized
- `500` - Failed to update preferences

---

### List Registered Devices

Get all devices registered for push notifications.

**Endpoint:** `GET /notifications/devices`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "data": [
    {
      "id": "device-token-uuid-1",
      "device_id": "iphone-15-pro-uuid",
      "platform": "ios",
      "device_name": "iPhone 15 Pro",
      "app_version": "1.0.0",
      "os_version": "iOS 17.0",
      "is_active": true,
      "last_used_at": "2025-12-04T10:00:00Z"
    },
    {
      "id": "device-token-uuid-2",
      "device_id": "samsung-s24-uuid",
      "platform": "android",
      "device_name": "Samsung S24",
      "app_version": "1.0.0",
      "os_version": "Android 14",
      "is_active": true,
      "last_used_at": "2025-12-03T15:30:00Z"
    }
  ],
  "count": 2
}
```

**Errors:**
- `401` - Unauthorized
- `500` - Failed to fetch devices

---

### Flutter Integration Guide

#### 1. Setup Firebase Messaging

```dart
// main.dart
import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await Firebase.initializeApp();
  
  // Request notification permissions
  final messaging = FirebaseMessaging.instance;
  await messaging.requestPermission(
    alert: true,
    badge: true,
    sound: true,
  );
  
  runApp(MyApp());
}
```

#### 2. Register Device Token

```dart
class NotificationService {
  final String baseUrl;
  String? accessToken;
  
  Future<void> registerDevice() async {
    // Get FCM token
    final fcmToken = await FirebaseMessaging.instance.getToken();
    if (fcmToken == null) return;
    
    // Get device info
    final deviceInfo = await DeviceInfoPlugin().deviceInfo;
    final deviceId = Platform.isIOS 
      ? (deviceInfo as IosDeviceInfo).identifierForVendor
      : (deviceInfo as AndroidDeviceInfo).id;
    
    // Register with backend
    await http.post(
      Uri.parse('$baseUrl/notifications/register-device'),
      headers: {
        'Authorization': 'Bearer $accessToken',
        'Content-Type': 'application/json',
      },
      body: jsonEncode({
        'device_id': deviceId,
        'fcm_token': fcmToken,
        'platform': Platform.isIOS ? 'ios' : 'android',
        'device_name': Platform.isIOS 
          ? (deviceInfo as IosDeviceInfo).name
          : (deviceInfo as AndroidDeviceInfo).model,
        'app_version': '1.0.0',
      }),
    );
  }
  
  // Handle token refresh
  void setupTokenRefresh() {
    FirebaseMessaging.instance.onTokenRefresh.listen((newToken) async {
      await registerDevice(); // Re-register with new token
    });
  }
}
```

#### 3. Handle Incoming Notifications

```dart
class NotificationHandler {
  void setupNotificationHandlers() {
    // Foreground notifications
    FirebaseMessaging.onMessage.listen((RemoteMessage message) {
      showLocalNotification(message);
    });
    
    // Background notification tap
    FirebaseMessaging.onMessageOpenedApp.listen((RemoteMessage message) {
      handleNotificationTap(message);
    });
    
    // App opened from terminated state via notification
    FirebaseMessaging.instance.getInitialMessage().then((message) {
      if (message != null) {
        handleNotificationTap(message);
      }
    });
  }
  
  void handleNotificationTap(RemoteMessage message) {
    final data = message.data;
    final deepLink = data['deep_link'];
    
    if (deepLink != null) {
      // Navigate to the deep link
      Navigator.pushNamed(context, deepLink);
    }
  }
}
```

#### 4. Update Badge Count

```dart
class BadgeService {
  int unreadCount = 0;
  
  Future<void> updateBadgeCount() async {
    final response = await http.get(
      Uri.parse('$baseUrl/notifications/unread-count'),
      headers: {'Authorization': 'Bearer $accessToken'},
    );
    
    final data = jsonDecode(response.body);
    unreadCount = data['unread_count'];
    
    // Update app badge (iOS/Android)
    FlutterAppBadger.updateBadgeCount(unreadCount);
  }
}
```

---

### Environment Variables

```bash
# Firebase Cloud Messaging (FCM)
FCM_SERVER_KEY=your-firebase-server-key          # Legacy server key (simpler)
FCM_PROJECT_ID=your-firebase-project-id           # For v1 API
FCM_SERVICE_ACCOUNT_PATH=/path/to/service-account.json  # For v1 API
```

**Getting FCM Server Key:**
1. Go to [Firebase Console](https://console.firebase.google.com/)
2. Select your project
3. Go to Project Settings → Cloud Messaging
4. Copy the Server Key (Legacy)

---

### Notification Queue Statistics (Admin)

Get notification queue statistics for monitoring.

**Endpoint:** `GET /admin/notifications/queue-stats`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "pending": 15,
  "delayed": 5,
  "dead_letter": 2
}
```

**Metrics:**
- `pending` - Notifications waiting to be sent
- `delayed` - Notifications delayed (quiet hours, retry backoff)
- `dead_letter` - Failed notifications after max retries

---

### Automatic Notifications

The system automatically sends notifications for these events:

| Event | Type | Recipients |
|-------|------|------------|
| New order created | `order` | Brand owner |
| Order status changed | `order` | Brand owner |
| Payment received | `payment` | Brand owner |
| Payment failed | `payment` | Brand owner |
| Refund processed | `payment` | Brand owner |
| Content plan complete | `content` | User who created |
| New conversation | `chat` | Brand owner |
| Customer message | `chat` | Brand owner |
| **New: Chat Message** 🆕 | `chat_message` | Brand owner (social platforms) |
| **New: Comment** 🆕 | `comment` | Brand owner (post comments) |
| **New: Auto-Order Created** 🆕 | `auto_order` | Brand owner |

---

## WebSocket (Real-time)

Connect to receive real-time updates for your brands: new messages, comments, and orders.

### 🏗️ Production Architecture (Redis-backed)

The WebSocket system is designed for **horizontal scaling** using Redis as the central coordination layer.

```
┌─────────────────────────────────────────────────────────────────────────┐
│                    PRODUCTION ARCHITECTURE                               │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                         │
│                         ┌─────────────────┐                             │
│                         │     Redis       │                             │
│                         │  ┌───────────┐  │                             │
│                         │  │ Sessions  │  │  ← Client → Server mapping  │
│                         │  │ Pub/Sub   │  │  ← Cross-server messaging   │
│                         │  │ Streams   │  │  ← Message queue            │
│                         │  └───────────┘  │                             │
│                         └────────┬────────┘                             │
│                                  │                                      │
│          ┌───────────────────────┼───────────────────────┐              │
│          │                       │                       │              │
│          ▼                       ▼                       ▼              │
│   ┌─────────────┐         ┌─────────────┐         ┌─────────────┐      │
│   │  Server A   │         │  Server B   │         │  Server C   │      │
│   │  WS Clients │         │  WS Clients │         │  WS Clients │      │
│   │  1,2,4      │         │  3,5,6      │         │  7,8,9      │      │
│   └─────────────┘         └─────────────┘         └─────────────┘      │
│                                                                         │
└─────────────────────────────────────────────────────────────────────────┘
```

#### Key Features

| Feature | Description |
|---------|-------------|
| **Cross-Server Broadcasting** | Messages sent to any server reach all connected clients |
| **Session Persistence** | Client sessions survive server restarts via Redis |
| **Auto Cleanup** | Stale sessions from crashed servers are automatically cleaned |
| **Server Heartbeat** | Each server registers with Redis and sends heartbeats |
| **Horizontal Scaling** | Add more server instances without code changes |
| **High Availability** | No single point of failure (when using Redis Cluster) |

#### Redis Key Patterns

| Key | Purpose |
|-----|---------|
| `ws:server:{serverID}` | Server heartbeat registration |
| `ws:client:{clientID}` | Client session data (JSON) |
| `ws:user:{userID}:clients` | Set of client IDs for a user |
| `ws:brand:{brandID}:clients` | Set of client IDs subscribed to a brand |
| `ws:pubsub:all` | Global broadcast channel |

#### Admin Stats Endpoint

```
GET /api/v1/admin/websocket/stats
Authorization: Bearer <token>
```

**Response:**
```json
{
  "server_id": "hostname-a1b2c3d4",
  "local_clients": 150,
  "total_clients": 500,
  "active_servers": 3,
  "servers": ["server-a", "server-b", "server-c"],
  "redis_enabled": true
}
```

### Connection

**Endpoint:** `ws://localhost:8080/ws?token=YOUR_JWT_TOKEN`

| Environment | URL |
|-------------|-----|
| Development | `ws://localhost:8080/ws?token=<JWT>` |
| Production (HTTP) | `ws://your-domain.com/ws?token=<JWT>` |
| Production (HTTPS) | `wss://your-domain.com/ws?token=<JWT>` |

⚠️ **Important:** 
- The `token` query parameter is **REQUIRED**
- Use `ws://` for HTTP servers, `wss://` for HTTPS servers
- Token must be a valid JWT access token (not refresh token)
- Token is the same one used in `Authorization: Bearer <token>` for REST APIs

### Connection Response

**Success:**
```json
{
  "type": "connected",
  "message": "WebSocket connected successfully",
  "user_id": "user-uuid",
  "brands": 3,
  "sync_required": true,
  "conversations_to_sync": ["conv-uuid-1", "conv-uuid-2"]
}
```

**Sync Fields (v2.20.0+):**
| Field | Type | Description |
|-------|------|-------------|
| `sync_required` | boolean | `true` if user missed messages while offline |
| `conversations_to_sync` | string[] | List of conversation IDs that have new data |

**Frontend Action:**
If `sync_required` is `true`, call `GET /conversations/:id/messages?after={lastTimestamp}` for each conversation in `conversations_to_sync` to fetch missed messages. Use client-side deduplication by `message_id` to prevent duplicates.

**Success (No Sync Needed):**
```json
{
  "type": "connected",
  "message": "WebSocket connected successfully",
  "user_id": "user-uuid",
  "brands": 3,
  "sync_required": false,
  "conversations_to_sync": []
}
```

**Error (No Token):**
```json
{
  "type": "error",
  "code": "NO_TOKEN",
  "message": "Authorization token required",
  "hint": "Pass JWT access token as query parameter: ws://host/ws?token=YOUR_TOKEN"
}
```

**Error (Token Expired):**
```json
{
  "type": "error",
  "code": "TOKEN_EXPIRED",
  "message": "Invalid or expired token",
  "hint": "Token has expired. Get a new token from /auth/refresh-token"
}
```

**Error (Invalid Signature):**
```json
{
  "type": "error",
  "code": "INVALID_SIGNATURE",
  "message": "Invalid or expired token",
  "hint": "Token signature is invalid. Ensure using correct JWT secret"
}
```

**Error (Malformed Token):**
```json
{
  "type": "error",
  "code": "MALFORMED_TOKEN",
  "message": "Invalid or expired token",
  "hint": "Token format is invalid. Ensure passing a valid JWT"
}
```

### Error Codes Reference

| Code | Meaning | Solution |
|------|---------|----------|
| `NO_TOKEN` | No token in URL | Add `?token=YOUR_JWT` to WebSocket URL |
| `TOKEN_EXPIRED` | JWT has expired | Call `/auth/refresh-token` to get new tokens |
| `INVALID_SIGNATURE` | Wrong JWT secret | Ensure backend JWT_SECRET matches token |
| `MALFORMED_TOKEN` | Invalid JWT format | Check token is a valid JWT string |
| `INVALID_TOKEN` | Token validation failed | Get fresh token from auth flow |
| `INVALID_USER` | User ID missing in token | Re-authenticate user |

### Flutter/Dart Example

```dart
import 'dart:convert';
import 'package:web_socket_channel/web_socket_channel.dart';

class ChatWebSocketService {
  WebSocketChannel? _channel;
  String? _accessToken;
  
  // Connect to WebSocket
  Future<void> connect(String accessToken) async {
    _accessToken = accessToken;
    
    // Build URL with token as query parameter
    final uri = Uri.parse(
      'ws://localhost:8080/ws?token=$accessToken'  // or wss:// for production
    );
    
    try {
      _channel = WebSocketChannel.connect(uri);
      
      // Listen to messages
      _channel!.stream.listen(
        (data) {
          final message = jsonDecode(data);
          print('Received: $message');
          _handleMessage(message);
        },
        onError: (error) {
          print('WebSocket error: $error');
        },
        onDone: () {
          print('WebSocket closed');
          _reconnect();  // Auto-reconnect
        },
      );
    } catch (e) {
      print('Failed to connect: $e');
    }
  }
  
  void _handleMessage(Map<String, dynamic> message) {
    switch (message['type']) {
      case 'connected':
        print('✅ Connected! Brands: ${message['brands']}');
        break;
      case 'new_message':
        // Handle new customer message
        final data = message['data'];
        print('New message from ${data['customer_name']}: ${data['message']}');
        break;
      case 'new_order':
        // Handle new order
        break;
      case 'error':
        print('❌ Error: ${message['message']}');
        break;
    }
  }
  
  // Send message to server
  void send(Map<String, dynamic> data) {
    if (_channel != null) {
      _channel!.sink.add(jsonEncode(data));
    }
  }
  
  // Mark messages as read
  void markAsRead(String conversationId, [List<String>? messageIds]) {
    send({
      'type': 'mark_read',
      'conversation_id': conversationId,
      if (messageIds != null) 'message_ids': messageIds,
    });
  }
  
  // Send typing indicator
  void sendTyping(String conversationId, bool isTyping) {
    send({
      'type': isTyping ? 'typing_start' : 'typing_stop',
      'conversation_id': conversationId,
    });
  }
  
  // Ping to keep connection alive
  void ping() {
    send({
      'type': 'ping',
      'timestamp': DateTime.now().toIso8601String(),
    });
  }
  
  void _reconnect() {
    Future.delayed(Duration(seconds: 3), () {
      if (_accessToken != null) {
        connect(_accessToken!);
      }
    });
  }
  
  void disconnect() {
    _channel?.sink.close();
  }
}
```

### JavaScript Example

```javascript
// JavaScript Example
const accessToken = 'your-jwt-access-token';
const ws = new WebSocket('ws://localhost:8080/ws?token=' + accessToken);

ws.onopen = () => {
  console.log('Connected to real-time updates');
};

ws.onmessage = (event) => {
  const message = JSON.parse(event.data);
  console.log('Received:', message);
  
  if (message.type === 'connected') {
    console.log('✅ Connected! Brands:', message.brands);
  }
};

ws.onerror = (error) => {
  console.error('WebSocket error:', error);
};

ws.onclose = () => {
  console.log('Disconnected');
};

// Send mark_read event
ws.send(JSON.stringify({
  type: 'mark_read',
  conversation_id: 'conv-uuid-123'
}));
```

### Troubleshooting

| Error Code | Cause | Solution |
|------------|-------|----------|
| `NO_TOKEN` | Missing `?token=` parameter | Add `?token=YOUR_JWT` to URL |
| `TOKEN_EXPIRED` | JWT access token expired | Call `/auth/refresh-token` first |
| `INVALID_SIGNATURE` | Token signed with different secret | Check JWT_SECRET env var |
| `MALFORMED_TOKEN` | Token is not valid JWT | Check token format, no extra spaces |
| `INVALID_TOKEN` | Token validation failed | Get fresh token from auth flow |
| Connection closes immediately | Server rejected connection | Check server logs for detailed error |
| `ws://` connection fails | Server uses HTTPS | Change to `wss://` for secure connections |

### Debug Checklist

```dart
// 1. First verify token works with REST API
final testResponse = await http.get(
  Uri.parse('$baseUrl/api/v1/me'),
  headers: {'Authorization': 'Bearer $accessToken'},
);
print('Token test: ${testResponse.statusCode}');  // Should be 200

// 2. Check token is not empty
print('Token length: ${accessToken.length}');  // Should be ~200+ chars

// 3. Check token format (should start with "eyJ")
print('Token prefix: ${accessToken.substring(0, 10)}');

// 4. Connect WebSocket with logging
print('Connecting to: ws://localhost:8080/ws?token=${accessToken.substring(0, 20)}...');
```

### Server Log Examples

When debugging, check your server logs for detailed error messages:

```
# ✅ Success
🔵 [WEBSOCKET] Validating token: eyJhbGciOi...iIsInR5cCI (length: 245)
✅ [WEBSOCKET] Token validated for user: 550e8400-e29b-41d4-a716-446655440000
✅ [WEBSOCKET] Client registered: abc123 (user: 550e84..., brands: 2)

# ❌ No token
🔴 [WEBSOCKET] Connection rejected: no token provided in query parameter
   💡 Frontend should connect with: ws://host/ws?token=<JWT_ACCESS_TOKEN>

# ❌ Expired token
🔴 [WEBSOCKET] Connection rejected: token EXPIRED
   📝 Token preview: eyJhbGciOi...iIsInR5cCI
   💡 Hint: Token has expired. Get a new token from /auth/refresh-token

# ❌ Invalid signature
🔴 [WEBSOCKET] Connection rejected: invalid SIGNATURE (wrong secret?)
   📝 Token preview: eyJhbGciOi...iIsInR5cCI
   💡 Hint: Token signature is invalid. Ensure using correct JWT secret
```

### Testing Connection

```bash
# Test with wscat (install: npm install -g wscat)
wscat -c "ws://localhost:8080/ws?token=YOUR_JWT_TOKEN"

# You should see:
# Connected (press CTRL+C to quit)
# < {"type":"connected","message":"WebSocket connected successfully",...}
```

### Message Types

#### New Message (`new_message`)

Received when a customer sends a message via Messenger/DM.

```json
{
  "type": "new_message",
  "timestamp": "2025-12-06T10:30:00Z",
  "brand_id": "uuid",
  "data": {
    "conversation_id": "uuid",
    "customer_name": "John Doe",
    "message": "AA01 2ອັນ",
    "platform": "messenger"
  }
}
```

#### New Comment (`new_comment`)

Received when a customer comments on a post.

```json
{
  "type": "new_comment",
  "timestamp": "2025-12-06T10:30:00Z",
  "brand_id": "uuid",
  "data": {
    "post_id": "uuid",
    "customer_name": "Jane Doe",
    "comment": "ราคาเท่าไหร่",
    "platform": "facebook"
  }
}
```

#### New Order (`new_order`)

Received when a new order is created (manual or auto).

```json
{
  "type": "new_order",
  "timestamp": "2025-12-06T10:30:00Z",
  "brand_id": "uuid",
  "data": {
    "order_id": "uuid",
    "order_number": "ORD-20251206-a1b2c",
    "total_amount": 150000,
    "is_auto_order": true,
    "customer_name": "John Doe"
  }
}
```

#### Order Update (`order_update`)

Received when an order status changes.

```json
{
  "type": "order_update",
  "timestamp": "2025-12-06T10:35:00Z",
  "brand_id": "uuid",
  "data": {
    "order_id": "uuid",
    "order_number": "ORD-20251206-a1b2c",
    "status": "paid"
  }
}
```

#### AI Response (`ai_response`) 🆕

Received when AI auto-replies to a customer.

```json
{
  "type": "ai_response",
  "timestamp": "2025-12-06T10:30:02Z",
  "brand_id": "uuid",
  "data": {
    "conversation_id": "uuid",
    "message_id": "uuid",
    "content": "ສະບາຍດີ! ແມ່ນແລ້ວ, ສິນຄ້າ AA01 ລາຄາ ₭30,000. ຕ້ອງການສັ່ງບໍ?",
    "ai_model": "gemini-2.5-flash",
    "ai_latency_ms": 1250
  }
}
```

#### Typing Indicator (`typing`) 🆕

Received when customer starts/stops typing.

```json
{
  "type": "typing",
  "timestamp": "2025-12-06T10:31:00Z",
  "brand_id": "uuid",
  "data": {
    "conversation_id": "uuid",
    "customer_name": "John Doe",
    "is_typing": true
  }
}
```

#### Message Read (`message_read`) 🆕

Received when customer reads brand's messages.

```json
{
  "type": "message_read",
  "timestamp": "2025-12-06T10:32:00Z",
  "brand_id": "uuid",
  "data": {
    "conversation_id": "uuid",
    "message_ids": ["msg-uuid-1", "msg-uuid-2"],
    "read_by": "customer"
  }
}
```

#### Conversation Updated (`conversation_updated`) 🆕

Received when conversation state changes.

```json
{
  "type": "conversation_updated",
  "timestamp": "2025-12-06T10:33:00Z",
  "brand_id": "uuid",
  "data": {
    "conversation_id": "uuid",
    "changes": {
      "state": "collecting_address",
      "unread_count": 0
    }
  }
}
```

#### Unread Count Update (`unread_count_update`) 🆕

Received when total unread count changes.

```json
{
  "type": "unread_count_update",
  "timestamp": "2025-12-06T10:34:00Z",
  "brand_id": "uuid",
  "data": {
    "total_unread": 15,
    "conversations_with_unread": 5,
    "by_platform": {
      "facebook": 10,
      "instagram": 5,
      "tiktok": 0
    }
  }
}
```

---

### Client → Server Events (Bidirectional) 🆕

The WebSocket now supports bidirectional communication. Clients can send events to the server.

#### Mark Messages as Read (`mark_read`)

Client sends when user opens a conversation.

```json
{
  "type": "mark_read",
  "conversation_id": "conv-uuid-123",
  "message_ids": ["msg-uuid-1", "msg-uuid-2"]
}
```

**Server Response:**
```json
{
  "type": "mark_read_ack",
  "conversation_id": "conv-uuid-123",
  "marked_count": 2,
  "success": true
}
```

> **Note:** If `message_ids` is empty or omitted, all unread messages in the conversation will be marked as read.

#### Typing Start (`typing_start`)

Client sends when brand owner starts typing.

```json
{
  "type": "typing_start",
  "conversation_id": "conv-uuid-123"
}
```

#### Typing Stop (`typing_stop`)

Client sends when brand owner stops typing.

```json
{
  "type": "typing_stop",
  "conversation_id": "conv-uuid-123"
}
```

#### Subscribe (`subscribe`)

Subscribe to specific conversations for updates.

```json
{
  "type": "subscribe",
  "conversation_ids": ["conv-uuid-1", "conv-uuid-2"]
}
```

**Server Response:**
```json
{
  "type": "subscribe_ack",
  "subscribed": ["conv-uuid-1", "conv-uuid-2"],
  "success": true
}
```

#### Ping (`ping`)

Keep-alive ping message.

```json
{
  "type": "ping",
  "timestamp": "2025-12-06T10:35:00Z"
}
```

**Server Response:**
```json
{
  "type": "pong",
  "timestamp": "2025-12-06T10:35:00Z",
  "server_time": "2025-12-06T10:35:00Z"
}
```

---

### WebSocket Stats (Admin)

**Endpoint:** `GET /admin/websocket/stats`  
**Auth:** Required

**Response:**
```json
{
  "total_clients": 5,
  "total_users": 3,
  "total_brand_subs": 4,
  "broadcast_queue": 0
}
```

---

## Read/Unread Management 🆕

Manage message read status and unread counts for conversation badge display.

### Mark Conversation as Read

Mark all unread messages in a conversation as read.

**Endpoint:** `POST /conversations/:id/read`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Request (Optional):**
```json
{
  "message_ids": ["msg-uuid-1", "msg-uuid-2"]
}
```

> If `message_ids` is omitted, all unread customer messages will be marked as read.

**Response:** `200 OK`
```json
{
  "conversation_id": "conv-uuid-123",
  "messages_marked": 5,
  "read_at": "2025-12-06T10:30:00Z"
}
```

---

### Mark Specific Messages as Read

Mark specific messages as read.

**Endpoint:** `POST /conversations/:id/messages/read`

**Request:**
```json
{
  "message_ids": ["msg-uuid-1", "msg-uuid-2"]
}
```

**Response:** `200 OK`
```json
{
  "conversation_id": "conv-uuid-123",
  "messages_marked": 2,
  "read_at": "2025-12-06T10:30:00Z"
}
```

---

### Get Unread Summary

Get total unread counts for badge display.

**Endpoint:** `GET /conversations/unread-summary`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "total_unread": 15,
  "conversations_with_unread": 5,
  "by_platform": {
    "facebook": 10,
    "instagram": 5,
    "tiktok": 0
  },
  "by_state": {
    "new": 8,
    "collecting_address": 5,
    "order_created": 2
  },
  "oldest_unread_at": "2025-12-06T08:00:00Z"
}
```

---

### Send Typing Indicator

Send typing indicator to customer on the platform.

**Endpoint:** `POST /conversations/:id/typing`

**Request:**
```json
{
  "is_typing": true
}
```

**Response:** `200 OK`
```json
{
  "success": true,
  "platform": "facebook",
  "is_typing": true,
  "sent_at": "2025-12-06T10:30:00Z"
}
```

---

### Send Read Receipt

Send read receipt to customer (shows "Seen ✓✓" on their Messenger).

**Endpoint:** `POST /conversations/:id/send-read-receipt`

**Headers:**
```
Authorization: Bearer YOUR_ACCESS_TOKEN
```

**Response:** `200 OK`
```json
{
  "success": true,
  "platform": "facebook",
  "sent_at": "2025-12-06T10:30:00Z"
}
```

---

## Auto-Order System 🆕

The auto-order system automatically detects product codes in customer messages and creates orders.

### How It Works

1. **Customer types:** `AA01 2ອັນ` (Product code AA01, 2 pieces)
2. **System detects:** Product code "AA01", quantity 2
3. **System looks up:** Product with SKU/ProductCode "AA01"
4. **System asks:** "ກະລຸນາຢືນຢັນອໍເດີ: AA01 x2 = ₭30,000. ພິມ 'ຖືກ' ເພື່ອຢືນຢັນ"
5. **Customer confirms:** "ຖືກ"
6. **System asks:** Address, then phone, then payment method
7. **Order created:** Automatically with stock reduced

### Supported Product Code Formats

| Format | Example | Notes |
|--------|---------|-------|
| Letters + Numbers | `AA01`, `B02`, `SKU123` | Most common |
| Numbers + Letters | `123ABC`, `001A` | Also supported |
| With separator | `SKU-001`, `PROD_123` | Dashes and underscores |

### Supported Quantity Formats

| Language | Example | Parsed As |
|----------|---------|-----------|
| Lao | `AA01 2ອັນ`, `AA01 3 ອັນ` | Quantity: 2, 3 |
| Thai | `AA01 2ชิ้น`, `AA01 3 อัน` | Quantity: 2, 3 |
| English | `AA01 x2`, `AA01 *3`, `AA01 2pcs` | Quantity: 2, 3, 2 |
| Number after code | `AA01 2` | Quantity: 2 |

### Confirmation Words

| Language | Words |
|----------|-------|
| Lao | ຖືກ, ແມ່ນ, ເອົາ, ສັ່ງ, ຕົກລົງ, ໂອເຄ |
| Thai | ใช่, ถูก, เอา, สั่ง, ตกลง, โอเค |
| English | yes, ok, confirm, correct, sure |

### Cancellation Words

| Language | Words |
|----------|-------|
| Lao | ບໍ່, ຍົກເລີກ, ເຊົາ |
| Thai | ไม่, ยกเลิก, ไม่เอา |
| English | no, cancel, stop |

---

## Error Codes

All error responses follow this format:

```json
{
  "error": "Error message describing what went wrong"
}
```

### HTTP Status Codes

| Code | Meaning | When it happens |
|------|---------|----------------|
| 200 | OK | Request successful |
| 201 | Created | Resource created successfully |
| 204 | No Content | Resource deleted successfully (no body) |
| 400 | Bad Request | Invalid request data or validation failed |
| 401 | Unauthorized | Missing, invalid, or expired token |
| 404 | Not Found | Resource doesn't exist or access denied |
| 429 | Too Many Requests | Rate limit exceeded |
| 500 | Internal Server Error | Server-side error occurred |

### Common Error Examples

**Invalid Token:**
```json
{
  "error": "missing or invalid token"
}
```

**Validation Error:**
```json
{
  "error": "Brand name is required"
}
```

**Resource Not Found:**
```json
{
  "error": "Brand not found"
}
```

**Rate Limited:**
```json
{
  "error": "rate limit exceeded: maximum 5 OTP requests per 1 hours",
  "reset_in": "45 minutes"
}
```

---

## Rate Limiting

### OTP Rate Limiting

**Limits:**
- 5 OTP requests per hour per phone number (configurable)
- 3 verification attempts per OTP (configurable)

**Headers in Response:**
```
X-RateLimit-Limit: 5
X-RateLimit-Remaining: 2
X-RateLimit-Reset: 1701097200
```

**When Limited:**
```json
{
  "error": "rate limit exceeded: maximum 5 OTP requests per 1 hours",
  "reset_in": "45 minutes"
}
```

### Global Rate Limiting

**Recommended (implement in reverse proxy):**
- 100 requests per minute per IP
- 1000 requests per hour per user

---

## 🚀 Quick Start Examples

### Complete Workflow

```bash
# 1. Request OTP
curl -X POST http://localhost:8080/api/v1/auth/request-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+8562058635474"}'

# 2. Check server logs for OTP code
# Look for: 📱 [SMS] Sending OTP to +8562058635474: 161894

# 3. Verify OTP
curl -X POST http://localhost:8080/api/v1/auth/verify-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+8562058635474", "code": "161894"}'

# Response includes access_token - save it!
TOKEN="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."

# 4. Get user context
curl http://localhost:8080/api/v1/me \
  -H "Authorization: Bearer $TOKEN"

# 5. Create a brand (ID returned directly!)
curl -X POST http://localhost:8080/api/v1/brands \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "My Coffee Shop", "industry": "Food & Beverage", "tone": "Friendly"}'

# Response: { "id": "550e8400-...", "name": "...", "is_current": true }
# ✅ ID is directly accessible!

# 6. Get current brand (auto-selected)
curl http://localhost:8080/api/v1/brands/current \
  -H "Authorization: Bearer $TOKEN"

# 7. Upload logo for current brand
curl -X POST http://localhost:8080/api/v1/brands/current/logo \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/logo.png"

# Response: { "data": [...], "count": 5 }
# ✅ Use "data" key to iterate!

# 8. Create a post (ID returned directly!)
curl -X POST http://localhost:8080/api/v1/posts \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "brand_id": "YOUR_BRAND_ID",
    "scheduled_time": "2025-12-01T10:00:00Z",
    "caption": "Test post",
    "platform_target": "facebook"
  }'

# Response: { "id": "post-uuid", "caption": "...", "status": "draft" }
# ✅ ID is directly accessible!

# 9. 🛍️ NEW! Add a product to catalog
curl -X POST http://localhost:8080/api/v1/brands/current/products \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Caramel Latte",
    "price": 4.50,
    "currency": "USD",
    "image_url": "https://example.com/latte.jpg"
  }'

# Response: { "id": "product-uuid", "name": "Caramel Latte", "price": 4.50 }
# ✅ ID is directly accessible!

# 10. List products
curl http://localhost:8080/api/v1/brands/current/products \
  -H "Authorization: Bearer $TOKEN"

# Response: { "data": [...], "count": 5 }

# 11. Delete a product (204 No Content)
curl -X DELETE http://localhost:8080/api/v1/products/PRODUCT_ID \
  -H "Authorization: Bearer $TOKEN"

# Response: 204 No Content (empty body)
# ✅ Check status code only!

# 12. ⚡ Create AI-powered content plan (ASYNC - no timeout!)
curl -X POST http://localhost:8080/api/v1/brands/current/content-plan \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "goals": ["increase_awareness", "drive_sales"],
    "content_themes": ["product_highlights", "tips"],
    "target_audience": "Young professionals, 25-35",
    "posting_times": ["10:00", "15:00"],
    "duration": "1_month",
    "posts_count": 30
  }'

# Response: 202 Accepted (instant response!)
# { "id": "plan-uuid", "status": "queued", "estimated_duration_seconds": 90 }
# ✅ No timeout! Plan queued for background processing

# 13. Poll for progress (every 2 seconds)
curl http://localhost:8080/api/v1/content-plans/PLAN_ID \
  -H "Authorization: Bearer $TOKEN"

# Response while generating:
# { 
#   "status": "generating", 
#   "posts_generated": 13, 
#   "progress_percentage": 43,
#   "estimated_seconds_remaining": 68
# }

# Response when complete:
# { 
#   "status": "completed", 
#   "posts_generated": 30,
#   "generation_duration_seconds": 95
# }

# 14. Get all generated posts
curl http://localhost:8080/api/v1/content-plans/PLAN_ID/posts \
  -H "Authorization: Bearer $TOKEN"

# Response: { "data": [...30 posts], "count": 30 }
# All posts have AI-generated captions with product details!

# 15. ⭐ Filter posts by content plan
curl "http://localhost:8080/api/v1/posts?content_plan_id=PLAN_ID" \
  -H "Authorization: Bearer $TOKEN"

# Response: Only posts from that specific plan

# 16. ⭐ Bulk approve multiple posts
curl -X POST http://localhost:8080/api/v1/posts/bulk-approve \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"post_ids": ["post-1", "post-2", "post-3"]}'

# Response: { "success": [...], "failed": [...], "total": 3, "approved": 2 }

# 17. ⭐ Pause a content plan
curl -X PATCH http://localhost:8080/api/v1/content-plans/PLAN_ID/pause \
  -H "Authorization: Bearer $TOKEN"

# Response: { "message": "Plan paused", "posts_affected": 25 }

# 18. ⭐ Duplicate a successful plan
curl -X POST http://localhost:8080/api/v1/content-plans/PLAN_ID/duplicate \
  -H "Authorization: Bearer $TOKEN"

# Response: { "new_plan_id": "new-uuid", "posts_duplicated": 30 }
# Creates exact copy with new schedule!
```

### Frontend Integration Examples

```javascript
// ✅ Create Brand - Direct ID Access
const createBrand = async (name) => {
  const response = await fetch('/api/v1/brands', {
    method: 'POST',
    headers: {
      'Authorization': `Bearer ${token}`,
      'Content-Type': 'application/json'
    },
    body: JSON.stringify({ name })
  });
  
  const brand = await response.json();
  console.log(brand.id); // ✅ Direct access!
  console.log(brand.is_current); // ✅ Know if auto-selected
  return brand;
};

// ✅ Upload Logo - Simple file upload
const uploadLogo = async (logoFile) => {
  const formData = new FormData();
  formData.append('file', logoFile);
  
  const response = await fetch('/api/v1/brands/current/logo', {
    method: 'POST',
    headers: { 'Authorization': `Bearer ${token}` },
    body: formData
  });
  
  const { logo_url, brand } = await response.json();
  console.log('Logo uploaded:', logo_url);
  return brand;
};

// ✅ Delete Brand - Check status code
const deleteBrand = async (brandId) => {
  const response = await fetch(`/api/v1/brands/${brandId}`, {
    method: 'DELETE',
    headers: { 'Authorization': `Bearer ${token}` }
  });
  
  if (response.status === 204) {
    console.log('✅ Brand deleted successfully');
    return true;
  }
  return false;
};

// ✅ Create Post - Direct ID Access
const createPost = async (postData) => {
  const response = await fetch('/api/v1/posts', {
    method: 'POST',
    headers: {
      'Authorization': `Bearer ${token}`,
      'Content-Type': 'application/json'
    },
    body: JSON.stringify(postData)
  });
  
  const post = await response.json();
  console.log(post.id); // ✅ Direct access!
  console.log(post.status); // ✅ "draft"
  return post;
};
```

---

## 📝 Changelog

### 📱 Version 2.14.0 - Multi-Page Social Connection

**🎯 NEW FEATURE: Connect Multiple Facebook Pages & Instagram Accounts**

Complete multi-page social connection system! Users can now connect multiple Facebook Pages and their linked Instagram Business accounts, with per-page AI Chatbot and Auto Posting settings.

**New Endpoints:**
- `POST /brands/:id/social/facebook/available-pages` - Get available pages after SDK login
- `POST /brands/:id/social/connect-pages` - Connect multiple pages at once
- `GET /brands/:id/social/pages` - List all connected pages with status
- `GET /brands/:id/social/pages/:id` - Get single page details
- `PATCH /brands/:id/social/pages/:id` - Update AI/auto-post settings per page
- `DELETE /brands/:id/social/pages/:id` - Disconnect page (optionally with linked Instagram)
- `POST /brands/:id/social/pages/:id/reconnect` - Refresh expired token
- `PATCH /brands/:id/social/pages/bulk-update` - Bulk update settings

**Features:**
- 📄 **Multi-Page Support** - Connect unlimited Facebook Pages per brand
- 📸 **Instagram Linking** - Auto-detect and connect linked Instagram Business accounts
- ⚙️ **Per-Page Settings** - Enable/disable AI Chatbot and Auto Posting per page
- 🔗 **Page Status Tracking** - Monitor token expiry and connection health
- 🔄 **Token Refresh** - Easy reconnection when tokens expire
- 📊 **Connection Summary** - Dashboard-ready statistics

**Page Selection Flow:**
```
1. User logs in with Facebook SDK
2. Call /available-pages → Get list with Instagram accounts
3. Show page selection UI with checkboxes
4. Call /connect-pages → Connect selected pages
5. ✅ All pages active with AI Chatbot enabled!
```

**Database Updates:**
- New fields: `ai_enabled`, `auto_post_enabled`, `linked_facebook_connection_id`
- New status tracking: `connected`, `token_expired`, `error`
- Indexes for fast lookups by brand, platform, status

---

### 💬 Version 2.10.0 - Conversation Management API

**🎯 NEW FEATURE: Full Conversation Management Endpoints**

Now you can access and manage AI chatbot conversations via API! Previously, conversations were only accessible through analytics, but now you have full CRUD access.

**New Endpoints:**
- `GET /brands/:id/conversations` - List all conversations with filtering
- `GET /brands/:id/conversations/stats` - Conversation statistics
- `GET /conversations/:id` - Get conversation with messages
- `GET /conversations/:id/messages` - Get messages (paginated)
- `PATCH /conversations/:id` - Update conversation
- `POST /conversations/:id/close` - Close conversation

**Features:**
- 📋 **List & Filter** - Filter by state, platform, language, customer search
- 📜 **Message History** - Full conversation with AI analysis
- 🔍 **AI Insights** - Intent detection, sentiment, extracted entities
- ✏️ **Manual Updates** - Edit customer info, change state
- 📊 **Statistics** - Conversion rates, language & platform distribution
- ⏰ **Active Filter** - Find conversations with recent activity

**Filter Examples:**
```bash
# Active Facebook conversations in Lao
GET /brands/current/conversations?platform=facebook&language=lo&active=true

# Conversations that converted to orders
GET /brands/current/conversations?converted=true

# Search by customer name
GET /brands/current/conversations?search=ສົມຈິດ
```

**Use Cases:**
- Customer support dashboard
- Manual intervention in chatbot conversations
- Analytics and reporting
- Export conversation data

---

### 🔔 Version 2.9.0 - Push Notifications (Phase 5 - Partial)

**🎯 NEW FEATURE: Push Notification System for Flutter Mobile Apps**

Complete push notification system using Firebase Cloud Messaging (FCM) to keep users informed in real-time.

**Core Features:**
- 📱 **FCM Integration** - Push notifications to iOS, Android, and Web
- 📥 **Notification Inbox** - Store all notifications for in-app viewing
- ⚙️ **User Preferences** - Control which notifications to receive
- 🌙 **Quiet Hours** - Respect user's rest time (22:00 - 08:00)
- 📲 **Multi-device** - Send to all user's registered devices
- 🔄 **Retry Logic** - Automatic retries with exponential backoff
- 💀 **Dead Letter Queue** - Store failed notifications for analysis
- 🔐 **Secure** - FCM tokens never exposed in responses

**Automatic Notifications:**
- 🛒 New order received → Brand owner
- 💰 Payment received → Brand owner
- ✨ Content plan complete → User who created
- 💬 New conversation/message → Brand owner

**New Endpoints:**
- `POST /notifications/register-device` - Register FCM token
- `DELETE /notifications/unregister-device/:device_id` - Remove device
- `GET /notifications` - List notification inbox
- `GET /notifications/unread-count` - Badge count
- `PATCH /notifications/:id/read` - Mark as read
- `PATCH /notifications/read-all` - Mark all as read
- `DELETE /notifications/:id` - Delete notification
- `GET /notifications/preferences` - Get preferences
- `PUT /notifications/preferences` - Update preferences
- `GET /notifications/devices` - List registered devices
- `GET /admin/notifications/queue-stats` - Queue statistics

**New Database Tables:**
- `device_tokens` - FCM tokens per user/device
- `notifications` - Notification inbox/history
- `notification_preferences` - User notification settings

**New Environment Variables:**
```bash
FCM_SERVER_KEY=your-firebase-server-key
FCM_PROJECT_ID=your-firebase-project-id
FCM_SERVICE_ACCOUNT_PATH=/path/to/service-account.json
```

**Architecture:**
```
Event → NotificationService → Redis Queue → Worker (3 threads) → FCM → Device
```

**Benefits:**
- ✅ Non-blocking API responses
- ✅ Handles millions of notifications
- ✅ Automatic retry on failures
- ✅ Respects user preferences
- ✅ Works with Flutter `firebase_messaging` package

---

### 📊 Version 2.8.0 - Analytics Dashboard

**🎯 NEW FEATURE: Business Intelligence & Analytics Dashboard**

**Analytics Endpoints:**
- 📊 **Overview** - Dashboard summary with all key metrics
- 💬 **Conversations** - AI chatbot performance metrics
- 💰 **Payments** - Revenue and transaction analytics
- 📝 **Content** - Posts and content plan metrics

**New Endpoints:**
- `GET /brands/:id/analytics/overview` - Dashboard summary
- `GET /brands/:id/analytics/conversations` - Conversation metrics
- `GET /brands/:id/analytics/payments` - Revenue metrics
- `GET /brands/:id/analytics/content` - Content performance

**Features:**
- 📈 Real-time metrics calculation
- 📅 7-day time series data
- 🌍 Language distribution (Lao, Thai, English)
- 💳 Payment provider breakdown
- 🎯 Platform distribution
- 📊 Daily trends for charts

---

### 💳 Version 2.7.0 - Payment Integration (Phase 3)

**🎯 MAJOR UPDATE: Phapay Payment Gateway Integration for Laos!**

**Payment Features:**
- 💳 **Phapay Integration** - Full payment gateway for Laos
- 🏦 **Multiple Banks** - BCEL, LDB, JDB, APB, LVB, Phongsavanh, BIC
- 📱 **QR Payments** - Generate QR codes for mobile payments
- 🔗 **Payment Links** - Redirect customers to secure payment page
- 💵 **Multi-Currency** - LAK, THB, USD support
- 🔄 **Refunds** - Full and partial refund support
- ❌ **Cancellation** - Cancel pending payments
- 📡 **Webhooks** - Automatic order status updates

**New Endpoints:**
- `POST /orders/:order_id/payments` - Create payment for order
- `GET /payments/:payment_id` - Get payment status (real-time)
- `GET /orders/:order_id/payments` - List all payments for order
- `POST /payments/:payment_id/refund` - Refund payment
- `POST /payments/:payment_id/cancel` - Cancel pending payment
- `POST /webhooks/phapay` - Receive payment notifications

**Payment Flow:**
1. Create payment → Get URL + QR code
2. Customer pays via bank app
3. Webhook received automatically
4. Order status → `paid`
5. Ready for fulfillment

**Auto-Order Integration:**
- 🤖 AI Chatbot creates order → Customer receives payment link
- 📱 Customer scans QR or clicks link
- ✅ Payment confirmed via webhook
- 📦 Order ready for preparation

---

### 🛒 Version 2.6.0 - E-Commerce Orders (Phase 2)

**🎯 MAJOR UPDATE: Order System + Redis Queue for Millions of Messages!**

**Order Management:**
- 📦 **Order Model** - Complete order lifecycle management
- 🛍️ **Order Items** - Line items with product snapshots
- 📜 **Status History** - Full audit trail of status changes
- 💰 **Pricing** - Subtotal, delivery, tax, discount, total
- 🌍 **Multi-currency** - LAK, THB, USD support

**Scalability (Redis Message Queue):**
- ⚡ **Redis Queue** - Handle millions of webhooks
- 🔄 **Async Processing** - Non-blocking webhook handling
- ♻️ **Auto Retry** - Failed messages retried 3 times
- 💀 **Dead Letter Queue** - Failed messages stored for analysis
- 📊 **Queue Stats** - Monitor queue health

**AI Chatbot Integration:**
- 🤖 **Auto Order Creation** - Orders created from chat conversations
- 📍 **Address Extraction** - AI extracts customer info
- 📱 **Phone Extraction** - AI extracts phone numbers
- 🔄 **State Machine** - Conversation flows through order states

**New Endpoints:**
- `GET /brands/:id/orders` - List orders for brand
- `GET /brands/:id/orders/stats` - Order statistics
- `POST /orders` - Create order manually
- `GET /orders/:id` - Get order details
- `PUT /orders/:id` - Update order
- `PATCH /orders/:id/status` - Update status
- `POST /orders/:id/cancel` - Cancel order
- `DELETE /orders/:id` - Delete order
- `GET /webhooks/stats` - Queue statistics

**New Database Tables:**
- `orders` - Customer orders
- `order_items` - Items in orders
- `order_status_history` - Status change audit

**Architecture:**
```
Webhook → Enqueue (< 100ms) → Redis → Worker (3 threads) → Process
```

---

### 🤖 Version 2.5.0 - AI Chatbot (Phase 1)

**🎯 NEW FEATURE: AI Sales Assistant Chatbot**

The system now includes an AI-powered chatbot that automatically responds to customer messages and comments on Facebook!

**What's New:**
- 🤖 **AI Conversation Engine** - Understands customer intent and generates contextual responses
- 🌐 **Multi-language Support** - Lao (ລາວ), Thai (ไทย), English
- 💬 **Facebook Integration** - Responds to Messenger messages and page comments
- 📊 **Intent Recognition** - Detects price inquiries, orders, complaints, etc.
- 📝 **Conversation Tracking** - Full history with AI analysis
- 🎯 **Product Awareness** - AI uses your product catalog in responses
- 😊 **Sentiment Analysis** - Understands customer mood

**New Endpoints:**
- `GET /webhooks/facebook` - Webhook verification
- `POST /webhooks/facebook` - Receive Facebook events

**New Database Tables:**
- `conversations` - Track customer conversations
- `conversation_messages` - Store all messages with AI analysis

**Environment Variables:**
```bash
FACEBOOK_APP_ID=your_app_id
FACEBOOK_APP_SECRET=your_app_secret
FACEBOOK_WEBHOOK_VERIFY_TOKEN=your_verify_token
FACEBOOK_GRAPH_API_VERSION=v18.0
```

**Coming in Phase 2:**
- 📦 Automatic order creation
- 💳 Payment link integration (BCEL OnePay, PromptPay)
- 🚚 Delivery system integration (Lalamove, Kerry)
- 📱 TikTok & Instagram support

---

### ⚡ Version 2.4.0 - Asynchronous Content Generation

**🚀 MAJOR UPDATE: No More Timeouts!**

**Async Content Plan Generation:**
- ⚡ Instant API response (< 1 second) - Returns `202 Accepted`
- 🔄 Background worker processes jobs asynchronously
- 📊 Real-time progress tracking (13/30 posts, 43%)
- ⏱️ Dynamic ETA calculation
- 🎯 No frontend timeout issues!
- ♻️ Automatic retry on transient failures (up to 3 times)
- 🔒 Database row locking prevents race conditions

**New Response Pattern:**
```javascript
// Step 1: Create plan (instant!)
POST /brands/:id/content-plan → 202 Accepted
{ "status": "queued", "id": "...", "estimated_duration_seconds": 90 }

// Step 2: Poll for progress
GET /content-plans/:id → 200 OK
{ "status": "generating", "progress_percentage": 43, "posts_generated": 13 }

// Step 3: Complete
GET /content-plans/:id → 200 OK
{ "status": "completed", "posts_generated": 30 }
```

**New Status Values:**
- `queued` - Waiting for worker (initial state)
- `generating` - AI generating posts (poll for progress!)
- `completed` - All done! ✅
- `failed` - Error occurred (check `error_message`)
- `cancelled` - User cancelled
- `paused` - Plan paused

**New Progress Fields:**
- `posts_generated` - Posts created so far (0-30)
- `progress_percentage` - Progress (0-100%)
- `current_theme` - Theme being generated
- `estimated_seconds_remaining` - ETA
- `started_at` - Generation start time
- `completed_at` - Generation complete time
- `generation_duration_seconds` - Total time taken
- `error_message` - Error description (if failed)
- `error_code` - Machine-readable error code
- `retry_count` - Retry attempts (0-3)

**Technical Implementation:**
- Background worker using goroutines
- Polls database every 5 seconds for queued jobs
- `FOR UPDATE SKIP LOCKED` prevents duplicate processing
- Progress updated after each post generation
- Parallel-safe for multiple server instances

**Migration Impact:**
- ⚠️ Breaking change: `POST /brands/:id/content-plan` now returns `202` instead of `201`
- Frontend must implement polling pattern
- Old synchronous behavior removed
- Database schema updated with new fields

---

### ✨ Version 2.3.0 - Advanced Plan & Post Management

**NEW FEATURES: Plan & Post Operations**
- 📝 Update plan metadata (name, audience, goals, themes)
- ⏸️ Pause/Resume content plans
- 📋 Duplicate existing plans (with posts!)
- ✅ Bulk approve multiple posts at once
- 🗑️ Bulk delete multiple posts at once
- 🔍 Filter posts by content plan ID

**New Endpoints:**
- `PUT /content-plans/:plan_id` - Update plan metadata
- `PATCH /content-plans/:plan_id/pause` - Pause plan
- `PATCH /content-plans/:plan_id/resume` - Resume plan
- `POST /content-plans/:plan_id/duplicate` - Duplicate plan
- `POST /posts/bulk-approve` - Bulk approve posts
- `POST /posts/bulk-delete` - Bulk delete posts
- `GET /posts?content_plan_id=uuid` - Filter posts by plan

**Use Cases:**
- Name and organize your content plans
- Pause campaigns temporarily
- Duplicate successful campaigns
- Manage posts in bulk for efficiency
- Filter and review plan-specific posts

---

### ✨ Version 2.2.0 - Product Catalog Management

**NEW FEATURE: Product Management**
- 🛍️ Complete product catalog management
- ✅ All fields optional (add just image or full details)
- 🤖 AI automatically uses products in content generation
- 💰 Price integration for promotional posts
- 🏷️ Categories, tags, and custom metadata
- 🌍 Multi-currency support (USD, LAK, THB, etc.)

**New Endpoints:**
- `POST /brands/:id/products` - Create product
- `GET /brands/:id/products` - List products for brand
- `GET /products/:product_id` - Get product details
- `PUT /products/:product_id` - Update product
- `DELETE /products/:product_id` - Delete product

**AI Integration:**
- Products are automatically included in AI-generated content
- Product names, descriptions, and prices are naturally incorporated
- Perfect for "product_highlights" content theme
- Smart product selection based on theme and context

---

### ✨ Version 2.18.0 - Automatic Webhook Subscription 🆕

**🔔 CRITICAL FIX FOR FACEBOOK WEBHOOKS:**

This release fixes the critical issue where connected Facebook Pages would not receive any webhook events (messages, comments). Pages must be subscribed to your app's webhooks via the Facebook Graph API.

📡 **Automatic Subscription:**
- Pages are now automatically subscribed to webhooks when connected via `POST /brands/:id/social/connect-pages`
- Pages are re-subscribed when reconnected via `POST /brands/:id/social/pages/:connection_id/reconnect`
- Subscribes to `messages` and `feed` fields for full coverage

🔧 **Manual Subscription Endpoints:**
- `POST /brands/:id/social/pages/:connection_id/subscribe-webhooks` - Subscribe single page
- `GET /brands/:id/social/pages/:connection_id/webhook-status` - Check subscription status
- `POST /brands/:id/social/subscribe-all-webhooks` - Subscribe all pages (batch)

🐛 **Bug Fix:**
- **CRITICAL:** Pages connected before this version will NOT receive webhooks!
- Use `POST /brands/:id/social/subscribe-all-webhooks` to fix existing pages

📝 **API Response Updates:**
- `POST /reconnect` now returns `webhook_subscribed: true/false`
- Detailed logging for webhook subscription success/failure

---

### ✨ Version 2.17.0 - Production-Ready Redis WebSocket

**🚀 MAJOR INFRASTRUCTURE UPGRADE:**

This release transforms the WebSocket system from a single-server implementation to a production-ready, horizontally scalable architecture using Redis.

📡 **Redis-Backed Session Store:**
- Client sessions stored in Redis (survives server restarts)
- Cross-server session discovery and management
- Automatic TTL-based session expiry (1 hour default)
- Graceful cleanup of stale sessions

🔄 **Redis Pub/Sub Broadcasting:**
- Messages broadcast to all server instances via Redis Pub/Sub
- User connected to Server A receives messages sent from Server B
- Brand-scoped subscriptions work across all servers
- Zero message loss during normal operations

⚡ **Server Coordination:**
- Each server registers with unique ID
- 30-second heartbeat keeps registration alive
- Dead servers detected and cleaned up automatically
- No single point of failure (with Redis Cluster)

📊 **Enhanced Admin Stats:**
- `GET /admin/websocket/stats` shows cluster-wide statistics
- `server_id` - This server's unique identifier
- `local_clients` - Clients connected to this server
- `total_clients` - Clients across all servers
- `active_servers` - Number of healthy servers
- `servers` - List of all server IDs

**Industry Standard Architecture:**
- Inspired by Slack, Discord, Socket.IO patterns
- Supports millions of concurrent connections
- Ready for Kubernetes/ECS horizontal scaling
- No code changes needed to add servers

**Redis Key Patterns:**
```
ws:server:{serverID}           → Server heartbeat
ws:client:{clientID}           → Client session JSON
ws:user:{userID}:clients       → Set of user's clients
ws:brand:{brandID}:clients     → Set of brand subscribers
ws:pubsub:all                  → Global broadcast channel
```

---

### ✨ Version 2.16.0 - Full Real-Time Chat System

**NEW FEATURES:**

📡 **Bidirectional WebSocket:**
- Client → Server: `mark_read`, `typing_start`, `typing_stop`, `subscribe`, `ping`
- Server → Client: `ai_response`, `typing`, `message_read`, `conversation_updated`, `unread_count_update`
- Real-time acknowledgments for all client events

💬 **Read/Unread Management:**
- `POST /conversations/:id/read` - Mark conversation as read
- `POST /conversations/:id/messages/read` - Mark specific messages
- `GET /conversations/unread-summary` - Get unread counts (badge)
- Automatic unread count tracking per conversation

⌨️ **Typing Indicators:**
- `POST /conversations/:id/typing` - Send typing to customer
- WebSocket broadcast when customer is typing
- Facebook Messenger integration

✅ **Read Receipts:**
- `POST /conversations/:id/send-read-receipt` - Send "Seen ✓✓" to customer
- Facebook Messenger mark_seen action

📊 **Database Enhancements:**
- `unread_count` field on Conversation model
- `is_read`, `read_at`, `read_by` fields on Message model
- `last_read_at`, `brand_last_seen_at` tracking

---

### ✨ Version 2.15.0 - Real-time Chat + Auto-Order System

**FEATURES:**

🤖 **Auto-Order System:**
- Automatic product code detection (AA01, B02, SKU-001)
- Multi-language support (Lao, Thai, English)
- Quantity parsing (2ອັນ, 3ชิ้น, x5)
- Automatic order creation from chat
- Stock management with auto-reduction

📡 **WebSocket Real-time Updates:**
- `ws://host/ws?token=JWT` connection
- Real-time new message notifications
- Real-time new comment notifications
- Real-time order notifications
- Brand-scoped subscriptions

🔔 **Granular Notification Preferences:**
- `chat_message_notifications` - Messenger/DM messages (default: OFF)
- `comment_notifications` - Post comments (default: OFF)
- `auto_order_notifications` - Auto-orders (default: ON)
- Separate from social platform notifications

📦 **Product Enhancements:**
- `sku` - Product code for auto-order
- `product_code` - Alias for SKU
- `stock_quantity` - Inventory tracking
- `track_inventory` - Enable/disable stock tracking
- `allow_backorder` - Allow orders when out of stock
- `GET /brands/:id/products/by-code/:code` - Lookup by code
- `GET /brands/:id/products/search?q=term` - Search products
- `PATCH /products/:id/stock` - Update stock

📋 **Order Model Updates:**
- `source` - manual, auto_chat, website, api
- `is_auto_order` - Boolean flag for auto-orders

---

### ✨ Version 2.1.0 - AI Marketing Consultant

**NEW FEATURE: Content Plans**
- 🎨 AI-powered content strategy and planning
- 📅 Generate 7-180 posts automatically
- 🤖 AI creates captions based on brand context
- 📊 Smart content mix distribution
- ⏰ Automatic scheduling across duration
- 🎯 Marketing packages (7 days to 6 months)

**New Endpoints:**
- `POST /brands/:id/content-plan` - Create AI content plan
- `GET /brands/:id/content-plans` - List all plans
- `GET /content-plans/:plan_id` - Get plan details
- `GET /content-plans/:plan_id/posts` - Get generated posts
- `DELETE /content-plans/:plan_id` - Delete plan

---

### ✨ Version 2.0.0 - REST Standard Compliance

1. **Resource Creation (POST)** - Returns resource directly (no wrappers)
   - `POST /brands` → Returns brand with `id` directly accessible
   - `POST /posts` → Returns post with `id` directly accessible
   - `POST /brands/:id/logo` → Returns updated brand with `logo_url`

2. **Resource Updates (PUT/PATCH)** - Returns updated resource directly
   - `PUT /brands/:id` → Returns updated brand
   - `PUT /posts/:id` → Returns updated post
   - `PATCH /posts/:id/approve` → Returns approved post

3. **Resource Deletion (DELETE)** - Returns 204 No Content
   - `DELETE /brands/:id` → 204 (no body)
   - `DELETE /posts/:id` → 204 (no body)
   - `DELETE /brands/:id/logo` → 204 (no body)
   - `DELETE /brands/:id/social/:connection_id` → 204 (no body)

4. **Collections (GET list)** - Uses `data` key consistently
   - `GET /brands` → `{ "data": [...], "count": N }`
   - `GET /posts` → `{ "data": [...], "count": N }`
   - `GET /brands/:id/products` → `{ "data": [...], "count": N }`
   - `GET /brands/:id/social` → `{ "data": [...], "count": N }`

5. **Frontend Benefits**
   - ✅ Consistent access pattern: `response.id`, `response.name`
   - ✅ Consistent lists: `response.data.forEach(item => ...)`
   - ✅ Consistent deletes: `response.status === 204`
   - ✅ No more nested wrappers: No `response.brand.id`, just `response.id`

---

## WebSocket Real-Time API

For comprehensive WebSocket documentation, see **[websocket_api_doc.md](websocket_api_doc.md)**.

### Quick Reference

| Event | Direction | Description |
|-------|-----------|-------------|
| `new_message` | Server → Client | New Messenger chat message |
| `new_comment` | Server → Client | New Facebook comment |
| `new_order` | Server → Client | Order created (auto or manual) |
| `order_update` | Server → Client | Order status changed |
| `ai_response` | Server → Client | AI generated a reply |
| `typing` | Server → Client | Customer typing indicator |
| `unread_count_update` | Server → Client | Unread counts changed |
| `ping` / `pong` | Bidirectional | Keep-alive heartbeat |
| `subscribe` | Client → Server | Subscribe to brand events |
| `mark_read` | Client → Server | Mark messages as read |

---

## Support

**Documentation:** https://docs.yourapp.com  
**API Status:** https://status.yourapp.com  
**Support:** support@yourapp.com

---

**Last Updated:** 2025-01-08  
**Version:** 2.19.0 - Enhanced WebSocket Real-Time Events  
**Follows:** Stripe, GitHub, Shopify patterns

### What's New in v2.19.0

🚀 **Enhanced WebSocket Events:**
- `new_comment` now includes `conversation_id`, `message_id`, `customer_avatar`
- `new_message` now includes `message_id`, `platform_message_id`
- Renamed `comment` → `message` in `new_comment` (matches Facebook's format)
- Added `sender` field to identify message source

📱 **Chat List Improvements:**
- `GET /brands/:id/conversations` now includes `latest_message` preview
- Shows truncated content, sender, type, and read status

⚡ **Performance:**
- Pre-generated UUIDs for instant message delivery
- Messages broadcast immediately, then saved to DB
- Consistent IDs between WebSocket events and database
