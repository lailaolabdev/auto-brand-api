# Digital Artisan API Documentation

**Version:** 1.0.0  
**Base URL:** `http://localhost:8080/api/v1`  
**Authentication:** Bearer JWT Token

---

## Table of Contents

1. [Authentication](#authentication)
2. [Brand Management](#brand-management)
3. [Brand Assets](#brand-assets)
4. [Posts](#posts)
5. [Social Connections](#social-connections)
6. [Payments](#payments)
7. [Error Responses](#error-responses)

---

## Authentication

### Request OTP

Send a 6-digit OTP to a phone number.

**Endpoint:** `POST /auth/request-otp`

**Request Body:**
```json
{
  "phone_number": "+1234567890"
}
```

**Response:**
```json
{
  "message": "OTP sent successfully",
  "expires_in": "5 minutes"
}
```

### Verify OTP

Verify OTP and receive JWT tokens.

**Endpoint:** `POST /auth/verify-otp`

**Request Body:**
```json
{
  "phone_number": "+1234567890",
  "code": "123456"
}
```

**Response:**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIsInR...",
  "user_id": "uuid",
  "message": "Authentication successful"
}
```

### Refresh Token

Get a new access token using a refresh token.

**Endpoint:** `POST /auth/refresh-token`

**Request Body:**
```json
{
  "refresh_token": "eyJhbGciOiJIUzI1NiIsInR..."
}
```

**Response:**
```json
{
  "access_token": "new_access_token",
  "refresh_token": "new_refresh_token",
  "user_id": "uuid",
  "message": "Token refreshed successfully"
}
```

---

## Brand Management

All brand endpoints require authentication via `Authorization: Bearer <token>` header.

### List Brands

Get all brands for the authenticated user.

**Endpoint:** `GET /brands`

**Response:**
```json
{
  "brands": [
    {
      "id": "uuid",
      "user_id": "uuid",
      "name": "My Brand",
      "industry": "Technology",
      "tone": "Professional",
      "logo_url": "https://...",
      "subscription_status": "trial",
      "subscription_expiry": null,
      "created_at": "2025-11-25T18:00:00Z",
      "updated_at": "2025-11-25T18:00:00Z"
    }
  ],
  "count": 1
}
```

### Get Brand

Get a specific brand by ID.

**Endpoint:** `GET /brands/:id`

**Response:**
```json
{
  "id": "uuid",
  "user_id": "uuid",
  "name": "My Brand",
  "industry": "Technology",
  "tone": "Professional",
  "logo_url": "https://...",
  "subscription_status": "active",
  "subscription_expiry": "2025-12-25T18:00:00Z",
  "created_at": "2025-11-25T18:00:00Z",
  "updated_at": "2025-11-25T18:00:00Z",
  "assets": [...],
  "social_connections": [...]
}
```

### Create Brand

Create a new brand profile.

**Endpoint:** `POST /brands`

**Request Body:**
```json
{
  "name": "My Brand",
  "industry": "Technology",
  "tone": "Professional"
}
```

**Response:**
```json
{
  "message": "Brand created successfully",
  "brand": {...}
}
```

### Update Brand

Update an existing brand.

**Endpoint:** `PUT /brands/:id`

**Request Body:**
```json
{
  "name": "Updated Name",
  "industry": "New Industry",
  "tone": "Friendly"
}
```

**Response:**
```json
{
  "message": "Brand updated successfully",
  "brand": {...}
}
```

### Delete Brand

Delete a brand (cascades to all related data).

**Endpoint:** `DELETE /brands/:id`

**Response:**
```json
{
  "message": "Brand deleted successfully"
}
```

---

## Brand Assets

### Upload Asset

Upload a logo or product photo to S3.

**Endpoint:** `POST /brands/:id/assets`

**Content-Type:** `multipart/form-data`

**Form Fields:**
- `file` - The image file (max 10MB)
- `type` - Asset type: `logo` or `product`

**Response:**
```json
{
  "message": "Asset uploaded successfully",
  "asset": {
    "id": "uuid",
    "brand_id": "uuid",
    "s3_key": "brands/uuid/logo/filename.jpg",
    "url": "https://bucket.s3.region.amazonaws.com/...",
    "type": "logo",
    "created_at": "2025-11-25T18:00:00Z"
  }
}
```

### List Assets

Get all assets for a brand.

**Endpoint:** `GET /brands/:id/assets`

**Query Parameters:**
- `type` (optional) - Filter by type: `logo` or `product`

**Response:**
```json
{
  "assets": [...],
  "count": 5
}
```

### Delete Asset

Delete an asset from S3 and database.

**Endpoint:** `DELETE /brands/:id/assets/:asset_id`

**Response:**
```json
{
  "message": "Asset deleted successfully"
}
```

---

## Posts

### List Posts

Get posts with optional filters.

**Endpoint:** `GET /posts`

**Query Parameters:**
- `brand_id` (optional) - Filter by brand
- `status` (optional) - Filter by status: `draft`, `approved`, `posted`, `failed`
- `start_date` (optional) - Filter by scheduled_time >= date
- `end_date` (optional) - Filter by scheduled_time <= date

**Response:**
```json
{
  "posts": [
    {
      "id": "uuid",
      "brand_id": "uuid",
      "scheduled_time": "2025-12-01T10:00:00Z",
      "status": "draft",
      "image_url": "https://...",
      "caption": "Post caption",
      "platform_target": "facebook",
      "external_post_id": null,
      "created_at": "2025-11-25T18:00:00Z",
      "updated_at": "2025-11-25T18:00:00Z"
    }
  ],
  "count": 1
}
```

### Get Post

Get a specific post by ID.

**Endpoint:** `GET /posts/:id`

**Response:**
```json
{
  "id": "uuid",
  "brand_id": "uuid",
  "scheduled_time": "2025-12-01T10:00:00Z",
  "status": "approved",
  "image_url": "https://...",
  "caption": "Post caption",
  "platform_target": "facebook",
  "external_post_id": null,
  "created_at": "2025-11-25T18:00:00Z",
  "updated_at": "2025-11-25T18:00:00Z"
}
```

### Create Post

Create a new post (typically used by AI generation service).

**Endpoint:** `POST /posts`

**Request Body:**
```json
{
  "brand_id": "uuid",
  "scheduled_time": "2025-12-01T10:00:00Z",
  "caption": "Post caption",
  "image_url": "https://...",
  "platform_target": "facebook"
}
```

**Response:**
```json
{
  "message": "Post created successfully",
  "post": {...}
}
```

### Update Post

Update a draft or approved post (cannot edit posted posts).

**Endpoint:** `PUT /posts/:id`

**Request Body:**
```json
{
  "caption": "Updated caption",
  "scheduled_time": "2025-12-02T10:00:00Z"
}
```

**Response:**
```json
{
  "message": "Post updated successfully",
  "post": {...}
}
```

### Approve Post

Approve a draft post for publishing.

**Endpoint:** `PATCH /posts/:id/approve`

**Response:**
```json
{
  "message": "Post approved successfully",
  "post": {
    "status": "approved",
    ...
  }
}
```

### Regenerate Post

Request AI to regenerate the image/caption.

**Endpoint:** `POST /posts/:id/regenerate`

**Response:**
```json
{
  "message": "Regeneration request queued",
  "post": {...}
}
```

### Delete Post

Delete a post (cannot delete posted posts).

**Endpoint:** `DELETE /posts/:id`

**Response:**
```json
{
  "message": "Post deleted successfully"
}
```

---

## Social Connections

### Get Connect URL

Initiate OAuth flow for a social platform.

**Endpoint:** `GET /brands/:id/social/:platform/connect`

**Path Parameters:**
- `platform` - `facebook` or `tiktok`

**Response:**
```json
{
  "url": "https://facebook.com/oauth/authorize?...",
  "state": "uuid",
  "platform": "facebook",
  "message": "Complete authentication in the browser"
}
```

### Handle Callback

Complete OAuth connection (called after OAuth redirect).

**Endpoint:** `POST /brands/:id/social/:platform/callback`

**Request Body:**
```json
{
  "brand_id": "uuid",
  "platform": "facebook",
  "code": "oauth_code",
  "provider_account_id": "facebook_page_id",
  "access_token": "token_from_provider"
}
```

**Response:**
```json
{
  "message": "Social account connected successfully",
  "connection": {
    "id": "uuid",
    "brand_id": "uuid",
    "platform": "facebook",
    "provider_account_id": "page_id",
    "created_at": "2025-11-25T18:00:00Z"
  }
}
```

### List Connections

Get all social connections for a brand.

**Endpoint:** `GET /brands/:id/social`

**Response:**
```json
{
  "connections": [
    {
      "id": "uuid",
      "brand_id": "uuid",
      "platform": "facebook",
      "provider_account_id": "page_id",
      "token_expiry": "2026-11-25T18:00:00Z",
      "created_at": "2025-11-25T18:00:00Z"
    }
  ],
  "count": 1
}
```

### Disconnect Account

Remove a social connection.

**Endpoint:** `DELETE /brands/:id/social/:connection_id`

**Response:**
```json
{
  "message": "Account disconnected successfully"
}
```

---

## Payments

### Create Checkout

Initiate a Phajay payment session.

**Endpoint:** `POST /brands/:id/checkout`

**Response:**
```json
{
  "payment_url": "https://checkout.phajay.com/invoice/INV_...",
  "invoice_id": "INV_uuid",
  "amount": 29.00,
  "currency": "USD",
  "message": "Complete payment in the browser"
}
```

### Get Subscription Status

Get subscription status and payment history.

**Endpoint:** `GET /brands/:id/subscription`

**Response:**
```json
{
  "subscription_status": "active",
  "subscription_expiry": "2025-12-25T18:00:00Z",
  "payments": [
    {
      "id": "uuid",
      "brand_id": "uuid",
      "phajay_invoice_id": "INV_...",
      "amount": 29.00,
      "status": "paid",
      "created_at": "2025-11-25T18:00:00Z"
    }
  ]
}
```

### Phajay Webhook (Public)

Webhook endpoint for payment status updates.

**Endpoint:** `POST /webhooks/phajay`

**Headers:**
- `X-Phajay-Signature` - HMAC signature for verification

**Request Body:**
```json
{
  "invoice_id": "INV_...",
  "status": "paid",
  "amount": 29.00,
  "paid_at": "2025-11-25T18:00:00Z"
}
```

**Response:**
```json
{
  "message": "Webhook processed successfully"
}
```

---

## Error Responses

All error responses follow this format:

```json
{
  "error": "Error message description"
}
```

### Common HTTP Status Codes

- `200` - Success
- `201` - Created
- `400` - Bad Request (invalid input)
- `401` - Unauthorized (missing/invalid token)
- `404` - Not Found
- `500` - Internal Server Error

### Example Error Response

```json
{
  "error": "Brand not found"
}
```

---

## Testing Examples

### Complete Authentication Flow

```bash
# 1. Request OTP
curl -X POST http://localhost:8080/api/v1/auth/request-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890"}'

# 2. Verify OTP (check server logs for OTP code)
curl -X POST http://localhost:8080/api/v1/auth/verify-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890", "code": "123456"}'

# Save the access_token from response
```

### Using Protected Endpoints

```bash
TOKEN="your_access_token_here"

# Create a brand
curl -X POST http://localhost:8080/api/v1/brands \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "My Brand", "industry": "Technology", "tone": "Professional"}'

# List brands
curl -X GET http://localhost:8080/api/v1/brands \
  -H "Authorization: Bearer $TOKEN"

# Create a post
curl -X POST http://localhost:8080/api/v1/posts \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"brand_id": "brand_uuid", "scheduled_time": "2025-12-01T10:00:00Z", "caption": "Test post", "platform_target": "facebook"}'

# Approve post
curl -X PATCH http://localhost:8080/api/v1/posts/post_uuid/approve \
  -H "Authorization: Bearer $TOKEN"
```

---

## Notes

- **OTP Development Mode:** When `SMS_API_KEY` is not configured, OTP codes are logged to the server console.
- **S3 Configuration:** Asset upload requires valid AWS S3 credentials in `.env`.
- **OAuth Placeholders:** Social connection endpoints return placeholder URLs. Implement actual OAuth flows for production.
- **Payment Integration:** Phajay API calls are stubbed. Implement actual Phajay SDK integration for production.

---

**API Version:** 1.0.0  
**Last Updated:** November 25, 2025


