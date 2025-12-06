# Social Media Page Connection API Specification

## 📋 Overview

This document outlines the API changes needed to support **multi-page social media connections** for brands. Users can connect multiple Facebook Pages and Instagram Business accounts to a single brand.

---

## 🚨 Current Problem

When a user logs in with Facebook SDK, the backend returns an error:

```
Error: multiple pages found. Please specify page_id. 
Available pages: [GlowAuar, GlowAura AURA SSP, ...]
```

**Root Cause**: The current API doesn't support:
1. Listing available pages after Facebook login
2. Allowing users to select which page(s) to connect
3. Managing multiple connected pages per brand

---

## ✅ Requirements

### Business Rules

| Rule | Description |
|------|-------------|
| Multi-page support | 1 brand can connect to **multiple** Facebook Pages |
| Instagram linking | Instagram Business accounts are linked to Facebook Pages |
| Per-page settings | Each page has its own AI Chatbot and Auto-post settings |
| Default settings | New connections default to `ai_enabled: true`, `auto_post_enabled: true` |

### User Flow

```
1. User clicks "Connect Facebook"
2. Facebook SDK Login → Get access token
3. Frontend calls API to get available pages
4. User selects one or more pages (with checkboxes)
5. Frontend shows linked Instagram accounts for selected pages
6. User confirms selection
7. Backend saves connections with default settings (all ON)
8. User can later manage/edit page settings
```

---

## 🔌 New API Endpoints

### 1. Get Available Facebook Pages

After Facebook SDK login, get list of pages the user can manage.

```http
POST /brands/current/social/facebook/available-pages
```

**Request Headers:**
```
Authorization: Bearer <jwt_token>
Content-Type: application/json
```

**Request Body:**
```json
{
  "access_token": "EAAGm0PX4ZCpsBO..."
}
```

**Response (200 OK):**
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
      "picture_url": "https://graph.facebook.com/681834581682016/picture",
      "followers_count": 3200,
      "is_connected": true,
      "instagram_account": null
    },
    {
      "page_id": "705965905928059",
      "name": "GlowAura Extra Skin",
      "category": "Beauty, cosmetic & personal care",
      "picture_url": "https://graph.facebook.com/705965905928059/picture",
      "followers_count": 850,
      "is_connected": false,
      "instagram_account": {
        "instagram_id": "17841400987654321",
        "username": "glowaura_extraskin",
        "profile_picture_url": "https://...",
        "followers_count": 1100,
        "is_connected": false
      }
    }
  ],
  "user_name": "Muaku Kaojerpao",
  "user_id": "10228574839201234"
}
```

**Response Fields:**

| Field | Type | Description |
|-------|------|-------------|
| `page_id` | string | Facebook Page ID |
| `name` | string | Page name |
| `category` | string | Page category |
| `picture_url` | string | Page profile picture URL |
| `followers_count` | number | Number of page followers |
| `is_connected` | boolean | Whether this page is already connected to current brand |
| `instagram_account` | object/null | Linked Instagram Business account (if any) |
| `instagram_account.instagram_id` | string | Instagram Business Account ID |
| `instagram_account.username` | string | Instagram username |
| `instagram_account.profile_picture_url` | string | Instagram profile picture |
| `instagram_account.followers_count` | number | Instagram followers |
| `instagram_account.is_connected` | boolean | Whether Instagram is already connected |

**Error Responses:**

```json
// 400 Bad Request - Invalid token
{
  "error": "Invalid or expired Facebook access token"
}

// 400 Bad Request - No pages found
{
  "error": "No Facebook Pages found. Please create a Facebook Page first.",
  "help_url": "https://www.facebook.com/pages/create"
}
```

---

### 2. Connect Selected Pages

Connect one or more Facebook Pages and their linked Instagram accounts.

```http
POST /brands/current/social/connect-pages
```

**Request Body:**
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

**Request Fields:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `access_token` | string | Yes | Facebook user access token from SDK |
| `pages` | array | Yes | Array of pages to connect |
| `pages[].page_id` | string | Yes | Facebook Page ID |
| `pages[].connect_instagram` | boolean | No | Whether to also connect linked Instagram (default: true) |

**Response (201 Created):**
```json
{
  "data": [
    {
      "connection_id": "conn-fb-uuid-1",
      "platform": "facebook",
      "page_id": "667910949745335",
      "page_name": "GlowAuar",
      "picture_url": "https://graph.facebook.com/667910949745335/picture",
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
      "picture_url": "https://...",
      "linked_facebook_page_id": "667910949745335",
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z"
    },
    {
      "connection_id": "conn-fb-uuid-2",
      "platform": "facebook",
      "page_id": "705965905928059",
      "page_name": "GlowAura Extra Skin",
      "picture_url": "https://graph.facebook.com/705965905928059/picture",
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z"
    },
    {
      "connection_id": "conn-ig-uuid-2",
      "platform": "instagram",
      "page_id": "17841400987654321",
      "page_name": "glowaura_extraskin",
      "picture_url": "https://...",
      "linked_facebook_page_id": "705965905928059",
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

**Error Responses:**

```json
// 400 Bad Request - Page already connected to another brand
{
  "error": "Page 'GlowAuar' is already connected to another brand",
  "page_id": "667910949745335"
}

// 400 Bad Request - Invalid page access
{
  "error": "You don't have admin access to page: 667910949745335"
}
```

---

### 3. List Connected Pages

Get all connected social media pages for the current brand.

```http
GET /brands/current/social/pages
```

**Query Parameters:**

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `platform` | string | all | Filter by platform: `facebook`, `instagram`, or `all` |

**Response (200 OK):**
```json
{
  "data": [
    {
      "connection_id": "conn-fb-uuid-1",
      "platform": "facebook",
      "page_id": "667910949745335",
      "page_name": "GlowAuar",
      "picture_url": "https://graph.facebook.com/667910949745335/picture",
      "category": "Beauty, cosmetic & personal care",
      "followers_count": 1500,
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z",
      "last_activity_at": "2025-12-06T15:45:00Z",
      "stats": {
        "messages_today": 45,
        "posts_scheduled": 3,
        "orders_from_chat": 12
      }
    },
    {
      "connection_id": "conn-ig-uuid-1",
      "platform": "instagram",
      "page_id": "17841400123456789",
      "page_name": "glowauar_official",
      "picture_url": "https://...",
      "linked_facebook_page_id": "667910949745335",
      "followers_count": 2300,
      "status": "connected",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-06T10:30:00Z",
      "last_activity_at": "2025-12-06T14:20:00Z",
      "stats": {
        "messages_today": 28,
        "posts_scheduled": 2,
        "orders_from_chat": 5
      }
    },
    {
      "connection_id": "conn-fb-uuid-2",
      "platform": "facebook",
      "page_id": "705965905928059",
      "page_name": "GlowAura Extra Skin",
      "picture_url": "https://...",
      "category": "Beauty, cosmetic & personal care",
      "followers_count": 850,
      "status": "token_expired",
      "ai_enabled": true,
      "auto_post_enabled": true,
      "connected_at": "2025-12-01T08:00:00Z",
      "token_expires_at": "2025-12-05T08:00:00Z",
      "stats": null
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
| `disconnected` | Manually disconnected |
| `error` | Connection error, check logs |

---

### 4. Get Single Page Details

Get detailed information about a specific connected page.

```http
GET /brands/current/social/pages/:connection_id
```

**Response (200 OK):**
```json
{
  "connection_id": "conn-fb-uuid-1",
  "platform": "facebook",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "picture_url": "https://graph.facebook.com/667910949745335/picture",
  "category": "Beauty, cosmetic & personal care",
  "followers_count": 1500,
  "status": "connected",
  "ai_enabled": true,
  "auto_post_enabled": true,
  "connected_at": "2025-12-06T10:30:00Z",
  "token_expires_at": "2025-03-06T10:30:00Z",
  "permissions": [
    "pages_messaging",
    "pages_manage_posts",
    "pages_read_engagement"
  ],
  "webhook_status": "active",
  "linked_instagram": {
    "connection_id": "conn-ig-uuid-1",
    "page_name": "glowauar_official",
    "status": "connected"
  },
  "stats": {
    "total_messages": 1250,
    "total_posts": 45,
    "total_orders": 89,
    "ai_responses": 1100,
    "human_takeovers": 150
  }
}
```

---

### 5. Update Page Settings

Update settings for a specific connected page.

```http
PATCH /brands/current/social/pages/:connection_id
```

**Request Body:**
```json
{
  "ai_enabled": false,
  "auto_post_enabled": true
}
```

**Request Fields:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `ai_enabled` | boolean | No | Enable/disable AI chatbot for this page |
| `auto_post_enabled` | boolean | No | Enable/disable auto-posting for this page |

**Response (200 OK):**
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

Remove a connected page from the brand.

```http
DELETE /brands/current/social/pages/:connection_id
```

**Response (204 No Content)**

**Note:** If disconnecting a Facebook page that has a linked Instagram, include option to disconnect both:

**Request Body (Optional):**
```json
{
  "disconnect_linked_instagram": true
}
```

---

### 7. Reconnect Page (Refresh Token)

When a page's token expires, user needs to re-authenticate.

```http
POST /brands/current/social/pages/:connection_id/reconnect
```

**Request Body:**
```json
{
  "access_token": "EAAGm0PX4ZCpsBO..."
}
```

**Response (200 OK):**
```json
{
  "connection_id": "conn-fb-uuid-1",
  "platform": "facebook",
  "page_id": "667910949745335",
  "page_name": "GlowAuar",
  "status": "connected",
  "token_expires_at": "2025-03-06T10:30:00Z",
  "reconnected_at": "2025-12-06T16:30:00Z"
}
```

---

### 8. Bulk Update Page Settings

Update settings for multiple pages at once.

```http
PATCH /brands/current/social/pages/bulk-update
```

**Request Body:**
```json
{
  "connection_ids": ["conn-fb-uuid-1", "conn-ig-uuid-1", "conn-fb-uuid-2"],
  "settings": {
    "ai_enabled": true,
    "auto_post_enabled": false
  }
}
```

**Response (200 OK):**
```json
{
  "updated_count": 3,
  "data": [
    {
      "connection_id": "conn-fb-uuid-1",
      "ai_enabled": true,
      "auto_post_enabled": false
    },
    {
      "connection_id": "conn-ig-uuid-1",
      "ai_enabled": true,
      "auto_post_enabled": false
    },
    {
      "connection_id": "conn-fb-uuid-2",
      "ai_enabled": true,
      "auto_post_enabled": false
    }
  ]
}
```

---

## 📊 Database Schema Changes

### Table: `social_connections`

```sql
CREATE TABLE social_connections (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  brand_id UUID NOT NULL REFERENCES brands(id),
  platform VARCHAR(20) NOT NULL, -- 'facebook', 'instagram', 'tiktok'
  page_id VARCHAR(100) NOT NULL,
  page_name VARCHAR(255) NOT NULL,
  picture_url TEXT,
  category VARCHAR(100),
  
  -- For Instagram linked to Facebook
  linked_facebook_connection_id UUID REFERENCES social_connections(id),
  
  -- Token management
  access_token TEXT NOT NULL,
  token_expires_at TIMESTAMP,
  
  -- Settings (default ON)
  ai_enabled BOOLEAN DEFAULT true,
  auto_post_enabled BOOLEAN DEFAULT true,
  
  -- Status
  status VARCHAR(20) DEFAULT 'connected', -- connected, token_expired, error
  webhook_subscription_id VARCHAR(100),
  
  -- Timestamps
  connected_at TIMESTAMP DEFAULT NOW(),
  updated_at TIMESTAMP DEFAULT NOW(),
  last_activity_at TIMESTAMP,
  
  -- Constraints
  UNIQUE(brand_id, platform, page_id)
);

-- Index for fast lookups
CREATE INDEX idx_social_connections_brand ON social_connections(brand_id);
CREATE INDEX idx_social_connections_platform ON social_connections(platform);
CREATE INDEX idx_social_connections_status ON social_connections(status);
```

---

## 🔄 Webhook Updates

When connecting a page, backend should:

1. **Subscribe to Facebook Webhooks** for the page:
   - `messages` - For Messenger conversations
   - `feed` - For comments on posts
   - `mention` - For page mentions

2. **Subscribe to Instagram Webhooks** (if connected):
   - `messages` - For Instagram DMs
   - `comments` - For post comments
   - `mentions` - For story/post mentions

### Webhook Payload Structure

The existing webhook handler should route messages based on `page_id`:

```json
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

---

## 📱 Frontend Implementation Notes

### Flow Diagram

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

## 🔐 Facebook Permissions Required

Update Facebook App permissions request:

```dart
final result = await FacebookAuth.instance.login(
  permissions: [
    'pages_show_list',           // List user's pages
    'pages_messaging',           // Messenger conversations
    'pages_manage_posts',        // Create/manage posts
    'pages_read_engagement',     // Read comments, reactions
    'pages_manage_engagement',   // Reply to comments
    'instagram_basic',           // Basic Instagram info
    'instagram_manage_messages', // Instagram DMs
    'instagram_content_publish', // Post to Instagram
    'instagram_manage_comments', // Reply to IG comments
  ],
);
```

---

## ⚠️ Important Notes for Backend Team

1. **Token Storage**: Store page access tokens securely (encrypted)

2. **Token Refresh**: Facebook page tokens can be long-lived but should be refreshed periodically

3. **Webhook Verification**: Each page needs its own webhook subscription

4. **Rate Limiting**: Facebook API has rate limits - implement proper queuing

5. **Error Handling**: Handle cases where:
   - User revokes page access
   - Page is deleted
   - Token expires

6. **Multi-tenant**: Ensure page_id can only be connected to ONE brand at a time

---

## 📅 Implementation Priority

| Priority | Endpoint | Reason |
|----------|----------|--------|
| 🔴 High | `POST /available-pages` | Core - needed to show page list |
| 🔴 High | `POST /connect-pages` | Core - needed to connect pages |
| 🔴 High | `GET /pages` | Core - needed to show connected pages |
| 🟡 Medium | `PATCH /pages/:id` | Settings management |
| 🟡 Medium | `DELETE /pages/:id` | Disconnect functionality |
| 🟡 Medium | `POST /pages/:id/reconnect` | Token refresh |
| 🟢 Low | `PATCH /pages/bulk-update` | Convenience feature |

---

## 📝 Changelog

| Date | Version | Changes |
|------|---------|---------|
| 2025-12-06 | 1.0 | Initial specification |

---

## 🤝 Contact

For questions about this specification:
- Frontend: [Your contact]
- Backend: [Backend team contact]

