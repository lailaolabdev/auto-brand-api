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
| 2025-12-07 | 1.1 | Added Real-Time Chat & WebSocket specification |

---

## 🤝 Contact

For questions about this specification:
- Frontend: [Your contact]
- Backend: [Backend team contact]

---
---

# 🔴 PART 2: Real-Time Chat & WebSocket API Specification

## 📋 Overview

This specification outlines the APIs needed for **real-time chat functionality** in the mobile app. When customers send messages via Facebook Messenger or Instagram DM, the messages should appear **instantly** in the mobile app without manual refresh.

---

## 🎯 Requirements

### Features Needed

| Feature | Description | Priority |
|---------|-------------|----------|
| **Real-time Messages** | New messages appear instantly | 🔴 High |
| **Push Notifications** | Alert users when app is in background | 🔴 High |
| **Typing Indicators** | Show "Customer is typing..." | 🟡 Medium |
| **Read Receipts** | Show "Seen ✓✓" when message is read | 🟡 Medium |
| **Unread Badge** | Show unread count on Chat tab | 🔴 High |
| **Online Status** | Show if brand owner is online | 🟢 Low |

### User Flow

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         REAL-TIME CHAT FLOW                                 │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  Customer sends message on Facebook Messenger                               │
│                          │                                                  │
│                          ▼                                                  │
│  ┌─────────────────────────────────────┐                                   │
│  │  Facebook Webhook → Backend         │                                   │
│  │  POST /webhooks/facebook            │                                   │
│  └─────────────────────────────────────┘                                   │
│                          │                                                  │
│           ┌──────────────┼──────────────┐                                  │
│           │              │              │                                  │
│           ▼              ▼              ▼                                  │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐                        │
│  │ Save to DB  │  │ WebSocket   │  │ Push (FCM)  │                        │
│  │             │  │ Broadcast   │  │ Notification│                        │
│  └─────────────┘  └─────────────┘  └─────────────┘                        │
│                          │              │                                  │
│                          ▼              ▼                                  │
│                   ┌─────────────────────────┐                              │
│                   │    Mobile App           │                              │
│                   │    (Instant Update!)    │                              │
│                   └─────────────────────────┘                              │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 🔌 WebSocket Server Specification

### 1. WebSocket Connection

**Endpoint:** `WSS /ws/chat`

**URL Format:**
```
wss://api.yourapp.com/api/v1/ws/chat?token=JWT_ACCESS_TOKEN
```

**Connection Headers:**
```
Authorization: Bearer JWT_ACCESS_TOKEN
```

**Connection Response (Success):**
```json
{
  "type": "connected",
  "user_id": "user-uuid",
  "brand_id": "brand-uuid",
  "connected_at": "2025-12-07T10:00:00Z",
  "message": "WebSocket connected successfully"
}
```

**Connection Response (Error):**
```json
{
  "type": "error",
  "code": "AUTH_FAILED",
  "message": "Invalid or expired token"
}
```

**Error Codes:**

| Code | Description |
|------|-------------|
| `AUTH_FAILED` | Invalid or expired JWT token |
| `BRAND_NOT_FOUND` | User has no brand selected |
| `CONNECTION_LIMIT` | Max connections exceeded (default: 5 per user) |
| `SERVER_ERROR` | Internal server error |

---

### 2. WebSocket Events (Server → Client)

#### 2.1 New Message Event

Sent when a customer sends a message via Facebook/Instagram.

```json
{
  "type": "new_message",
  "conversation_id": "conv-uuid-123",
  "message": {
    "id": "msg-uuid-456",
    "conversation_id": "conv-uuid-123",
    "sender": "customer",
    "sender_name": "John Doe",
    "sender_avatar": "https://graph.facebook.com/.../picture",
    "content": "Hello, I want to order the red bag",
    "type": "text",
    "platform": "facebook",
    "timestamp": "2025-12-07T10:05:00Z",
    "detected_intent": "order_inquiry",
    "detected_language": "en",
    "sentiment_score": 0.8
  },
  "conversation": {
    "id": "conv-uuid-123",
    "customer_name": "John Doe",
    "customer_avatar": "https://...",
    "platform": "facebook",
    "page_id": "667910949745335",
    "page_name": "GlowAuar",
    "state": "active",
    "unread_count": 3,
    "ai_enabled": true,
    "last_message_at": "2025-12-07T10:05:00Z"
  }
}
```

#### 2.2 AI Response Event

Sent when AI auto-replies to a customer.

```json
{
  "type": "ai_response",
  "conversation_id": "conv-uuid-123",
  "message": {
    "id": "msg-uuid-789",
    "conversation_id": "conv-uuid-123",
    "sender": "ai",
    "content": "Hello John! Yes, we have the red bag in stock. It's priced at 250,000 LAK. Would you like me to create an order for you?",
    "type": "text",
    "platform": "facebook",
    "timestamp": "2025-12-07T10:05:02Z",
    "ai_model": "gemini-1.5-flash",
    "ai_latency_ms": 1250
  }
}
```

#### 2.3 Typing Indicator Event

Sent when customer starts/stops typing.

```json
{
  "type": "typing",
  "conversation_id": "conv-uuid-123",
  "customer_name": "John Doe",
  "is_typing": true,
  "timestamp": "2025-12-07T10:06:00Z"
}
```

```json
{
  "type": "typing",
  "conversation_id": "conv-uuid-123",
  "customer_name": "John Doe",
  "is_typing": false,
  "timestamp": "2025-12-07T10:06:05Z"
}
```

#### 2.4 Message Read Event (Read Receipt)

Sent when customer reads brand's message.

```json
{
  "type": "message_read",
  "conversation_id": "conv-uuid-123",
  "message_ids": ["msg-uuid-789", "msg-uuid-790"],
  "read_by": "customer",
  "read_at": "2025-12-07T10:07:00Z"
}
```

#### 2.5 Conversation Updated Event

Sent when conversation state changes.

```json
{
  "type": "conversation_updated",
  "conversation_id": "conv-uuid-123",
  "changes": {
    "state": "interested",
    "ai_enabled": false,
    "unread_count": 0
  },
  "updated_at": "2025-12-07T10:08:00Z"
}
```

#### 2.6 Order Created Event

Sent when AI creates an order from chat.

```json
{
  "type": "order_created",
  "conversation_id": "conv-uuid-123",
  "order": {
    "id": "order-uuid-456",
    "order_number": "ORD-20251207-001",
    "customer_name": "John Doe",
    "total_amount": 250000,
    "currency": "LAK",
    "status": "pending_payment",
    "items": [
      {
        "product_name": "Red Bag",
        "quantity": 1,
        "price": 250000
      }
    ],
    "created_at": "2025-12-07T10:10:00Z"
  }
}
```

#### 2.7 Unread Count Update Event

Sent when total unread count changes.

```json
{
  "type": "unread_count_update",
  "total_unread": 15,
  "conversations_with_unread": 5,
  "by_platform": {
    "facebook": 10,
    "instagram": 5,
    "tiktok": 0
  }
}
```

#### 2.8 Connection Status Event

Periodic heartbeat/status event.

```json
{
  "type": "heartbeat",
  "timestamp": "2025-12-07T10:15:00Z",
  "server_time": "2025-12-07T10:15:00Z"
}
```

---

### 3. WebSocket Events (Client → Server)

#### 3.1 Mark Messages as Read

Client sends when user opens a conversation.

```json
{
  "type": "mark_read",
  "conversation_id": "conv-uuid-123",
  "message_ids": ["msg-uuid-456", "msg-uuid-457"]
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

#### 3.2 Send Typing Indicator

Client sends when brand owner starts typing.

```json
{
  "type": "typing_start",
  "conversation_id": "conv-uuid-123"
}
```

```json
{
  "type": "typing_stop",
  "conversation_id": "conv-uuid-123"
}
```

#### 3.3 Subscribe to Conversations

Subscribe to specific conversations for updates.

```json
{
  "type": "subscribe",
  "conversation_ids": ["conv-uuid-123", "conv-uuid-456"]
}
```

**Server Response:**
```json
{
  "type": "subscribe_ack",
  "subscribed": ["conv-uuid-123", "conv-uuid-456"],
  "success": true
}
```

#### 3.4 Unsubscribe from Conversations

```json
{
  "type": "unsubscribe",
  "conversation_ids": ["conv-uuid-123"]
}
```

#### 3.5 Ping (Keep Alive)

```json
{
  "type": "ping",
  "timestamp": "2025-12-07T10:20:00Z"
}
```

**Server Response:**
```json
{
  "type": "pong",
  "timestamp": "2025-12-07T10:20:00Z"
}
```

---

## 📱 Push Notification Triggers

### When to Send Push Notifications

Backend should send FCM push notification when:

| Event | Send Push? | Condition |
|-------|------------|-----------|
| New customer message | ✅ Yes | Always |
| AI auto-reply | ❌ No | Don't notify for AI responses |
| Order created from chat | ✅ Yes | Always |
| Payment received | ✅ Yes | Always |
| Customer reads message | ❌ No | Just update via WebSocket |

### Push Notification Payload Structure

#### New Message Notification

```json
{
  "notification": {
    "title": "New message from John Doe",
    "body": "Hello, I want to order the red bag",
    "sound": "default",
    "badge": 15
  },
  "data": {
    "type": "new_message",
    "conversation_id": "conv-uuid-123",
    "message_id": "msg-uuid-456",
    "sender_name": "John Doe",
    "sender_avatar": "https://...",
    "platform": "facebook",
    "page_name": "GlowAuar",
    "deep_link": "autobrand://chat/conv-uuid-123",
    "click_action": "FLUTTER_NOTIFICATION_CLICK"
  },
  "android": {
    "priority": "high",
    "notification": {
      "channel_id": "chat_messages",
      "icon": "ic_notification",
      "color": "#4F46E5"
    }
  },
  "apns": {
    "payload": {
      "aps": {
        "alert": {
          "title": "New message from John Doe",
          "body": "Hello, I want to order the red bag"
        },
        "badge": 15,
        "sound": "default",
        "category": "CHAT_MESSAGE"
      }
    }
  }
}
```

#### Order Created Notification

```json
{
  "notification": {
    "title": "🛒 New Order Created!",
    "body": "Order #ORD-20251207-001 - 250,000 LAK from John Doe",
    "sound": "default"
  },
  "data": {
    "type": "order_created",
    "order_id": "order-uuid-456",
    "order_number": "ORD-20251207-001",
    "conversation_id": "conv-uuid-123",
    "customer_name": "John Doe",
    "total_amount": "250000",
    "currency": "LAK",
    "deep_link": "autobrand://order/order-uuid-456"
  }
}
```

---

## 📡 REST API Additions

### 1. Mark Conversation as Read

Mark all messages in a conversation as read.

**Endpoint:** `POST /conversations/:conversation_id/read`

**Response (200 OK):**
```json
{
  "conversation_id": "conv-uuid-123",
  "messages_marked": 5,
  "read_at": "2025-12-07T10:30:00Z"
}
```

---

### 2. Mark Specific Messages as Read

**Endpoint:** `POST /conversations/:conversation_id/messages/read`

**Request:**
```json
{
  "message_ids": ["msg-uuid-456", "msg-uuid-457"]
}
```

**Response (200 OK):**
```json
{
  "conversation_id": "conv-uuid-123",
  "messages_marked": 2,
  "read_at": "2025-12-07T10:30:00Z"
}
```

---

### 3. Get Unread Summary

Get total unread counts for badge display.

**Endpoint:** `GET /conversations/unread-summary`

**Response (200 OK):**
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
    "active": 8,
    "interested": 5,
    "completed": 2
  },
  "oldest_unread_at": "2025-12-07T08:00:00Z"
}
```

---

### 4. Send Read Receipt to Customer

Optionally send "seen" status back to Facebook/Instagram.

**Endpoint:** `POST /conversations/:conversation_id/send-read-receipt`

**Response (200 OK):**
```json
{
  "success": true,
  "platform": "facebook",
  "sent_at": "2025-12-07T10:35:00Z"
}
```

---

### 5. Send Typing Indicator to Customer

Show "typing" status on customer's Messenger.

**Endpoint:** `POST /conversations/:conversation_id/typing`

**Request:**
```json
{
  "is_typing": true
}
```

**Response (200 OK):**
```json
{
  "success": true,
  "platform": "facebook",
  "sent_at": "2025-12-07T10:36:00Z"
}
```

---

## 📊 Database Schema Additions

### Messages Table Updates

```sql
ALTER TABLE messages ADD COLUMN read_at TIMESTAMP;
ALTER TABLE messages ADD COLUMN read_by VARCHAR(50); -- 'customer', 'brand', 'ai'
ALTER TABLE messages ADD COLUMN delivered_at TIMESTAMP;
ALTER TABLE messages ADD COLUMN delivery_status VARCHAR(20); -- 'sent', 'delivered', 'read', 'failed'
```

### Conversation Updates

```sql
ALTER TABLE conversations ADD COLUMN last_read_at TIMESTAMP;
ALTER TABLE conversations ADD COLUMN last_read_message_id UUID;
ALTER TABLE conversations ADD COLUMN brand_last_seen_at TIMESTAMP;
ALTER TABLE conversations ADD COLUMN customer_last_seen_at TIMESTAMP;
```

### WebSocket Connections Table (NEW)

```sql
CREATE TABLE websocket_connections (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id),
  brand_id UUID NOT NULL REFERENCES brands(id),
  connection_id VARCHAR(100) NOT NULL UNIQUE,
  device_id VARCHAR(100),
  device_type VARCHAR(20), -- 'ios', 'android', 'web'
  ip_address INET,
  connected_at TIMESTAMP DEFAULT NOW(),
  last_ping_at TIMESTAMP DEFAULT NOW(),
  disconnected_at TIMESTAMP,
  status VARCHAR(20) DEFAULT 'connected', -- 'connected', 'disconnected'
  
  INDEX idx_ws_user ON websocket_connections(user_id, status),
  INDEX idx_ws_brand ON websocket_connections(brand_id, status)
);
```

---

## 🔄 WebSocket Server Implementation Notes

### Connection Management

```go
// Connection Manager (Redis-backed for multiple server instances)
type ConnectionManager struct {
    connections map[string]*Connection  // connectionID -> Connection
    userConnections map[string][]string // userID -> []connectionID
    brandConnections map[string][]string // brandID -> []connectionID
    redis *redis.Client
}

// When user connects:
func (m *ConnectionManager) AddConnection(userID, brandID, connID string, conn *websocket.Conn) {
    // Store in local map
    m.connections[connID] = &Connection{
        ID: connID,
        UserID: userID,
        BrandID: brandID,
        Conn: conn,
        ConnectedAt: time.Now(),
    }
    
    // Store in Redis for cross-server communication
    m.redis.SAdd("ws:user:"+userID, connID)
    m.redis.SAdd("ws:brand:"+brandID, connID)
    m.redis.Set("ws:conn:"+connID, serverID, 0)
}

// When new message arrives (from Facebook webhook):
func (m *ConnectionManager) BroadcastToUser(brandID string, event Event) {
    // Get all connections for this brand
    connIDs, _ := m.redis.SMembers("ws:brand:" + brandID).Result()
    
    for _, connID := range connIDs {
        // Check if connection is on this server
        if conn, ok := m.connections[connID]; ok {
            conn.Send(event)
        } else {
            // Connection is on another server, publish to Redis
            m.redis.Publish("ws:events", EventMessage{
                ConnectionID: connID,
                Event: event,
            })
        }
    }
}
```

### Heartbeat & Cleanup

```go
// Ping every 30 seconds, timeout after 60 seconds
const (
    PingInterval = 30 * time.Second
    PongTimeout = 60 * time.Second
)

func (c *Connection) StartHeartbeat() {
    ticker := time.NewTicker(PingInterval)
    defer ticker.Stop()
    
    for {
        select {
        case <-ticker.C:
            c.Conn.WriteMessage(websocket.PingMessage, nil)
            c.LastPingAt = time.Now()
        case <-c.done:
            return
        }
    }
}

// Cleanup stale connections every minute
func (m *ConnectionManager) CleanupStaleConnections() {
    for connID, conn := range m.connections {
        if time.Since(conn.LastPingAt) > PongTimeout {
            m.RemoveConnection(connID)
        }
    }
}
```

---

## 📱 Frontend WebSocket Integration

### Flutter WebSocket Service

```dart
// lib/features/chat/data/services/chat_websocket_service.dart

class ChatWebSocketService {
  WebSocketChannel? _channel;
  StreamController<ChatEvent>? _eventController;
  Timer? _pingTimer;
  Timer? _reconnectTimer;
  bool _isConnected = false;
  int _reconnectAttempts = 0;
  static const int maxReconnectAttempts = 5;
  
  Stream<ChatEvent> get events => _eventController!.stream;
  bool get isConnected => _isConnected;
  
  Future<void> connect(String accessToken) async {
    _eventController = StreamController<ChatEvent>.broadcast();
    
    final uri = Uri.parse(
      '${ApiConfig.wsBaseUrl}/ws/chat?token=$accessToken'
    );
    
    try {
      _channel = WebSocketChannel.connect(uri);
      _isConnected = true;
      _reconnectAttempts = 0;
      
      // Start heartbeat
      _startPingTimer();
      
      // Listen to messages
      _channel!.stream.listen(
        _handleMessage,
        onError: _handleError,
        onDone: _handleDisconnect,
      );
    } catch (e) {
      _handleError(e);
    }
  }
  
  void _handleMessage(dynamic data) {
    final json = jsonDecode(data as String);
    final event = ChatEvent.fromJson(json);
    _eventController?.add(event);
  }
  
  void _handleDisconnect() {
    _isConnected = false;
    _pingTimer?.cancel();
    
    // Auto-reconnect with exponential backoff
    if (_reconnectAttempts < maxReconnectAttempts) {
      final delay = Duration(seconds: pow(2, _reconnectAttempts).toInt());
      _reconnectTimer = Timer(delay, () {
        _reconnectAttempts++;
        connect(_lastToken);
      });
    }
  }
  
  // Send events
  void markAsRead(String conversationId, List<String> messageIds) {
    _send({
      'type': 'mark_read',
      'conversation_id': conversationId,
      'message_ids': messageIds,
    });
  }
  
  void sendTyping(String conversationId, bool isTyping) {
    _send({
      'type': isTyping ? 'typing_start' : 'typing_stop',
      'conversation_id': conversationId,
    });
  }
  
  void _send(Map<String, dynamic> data) {
    if (_isConnected && _channel != null) {
      _channel!.sink.add(jsonEncode(data));
    }
  }
  
  void _startPingTimer() {
    _pingTimer = Timer.periodic(Duration(seconds: 30), (_) {
      _send({'type': 'ping', 'timestamp': DateTime.now().toIso8601String()});
    });
  }
  
  void disconnect() {
    _pingTimer?.cancel();
    _reconnectTimer?.cancel();
    _channel?.sink.close();
    _eventController?.close();
    _isConnected = false;
  }
}
```

### Riverpod Provider for WebSocket

```dart
// lib/features/chat/data/providers/chat_realtime_provider.dart

final chatWebSocketProvider = Provider<ChatWebSocketService>((ref) {
  final service = ChatWebSocketService();
  ref.onDispose(() => service.disconnect());
  return service;
});

final chatEventsProvider = StreamProvider<ChatEvent>((ref) {
  final wsService = ref.watch(chatWebSocketProvider);
  return wsService.events;
});

final unreadCountProvider = StateProvider<int>((ref) => 0);

final typingIndicatorsProvider = StateProvider<Map<String, bool>>((ref) => {});
```

---

## 🔐 Security Considerations

### WebSocket Security

1. **JWT Validation** - Validate token on every connection
2. **Connection Limits** - Max 5 connections per user (prevent abuse)
3. **Rate Limiting** - Max 100 messages/minute per connection
4. **Message Size** - Max 64KB per message
5. **Origin Validation** - Only allow connections from your app

### Push Notification Security

1. **Sensitive Data** - Never include sensitive data in notification body (visible on lock screen)
2. **Deep Links** - Validate deep links before navigation
3. **Token Rotation** - Rotate FCM tokens periodically

---

## 📅 Implementation Priority

| Priority | Component | Effort |
|----------|-----------|--------|
| 🔴 **P0** | WebSocket Server Setup | 2-3 days |
| 🔴 **P0** | New Message Broadcast | 1 day |
| 🔴 **P0** | Push Notification on New Message | 1 day |
| 🟡 **P1** | Typing Indicators | 1 day |
| 🟡 **P1** | Read Receipts | 1 day |
| 🟡 **P1** | Unread Count API | 0.5 day |
| 🟢 **P2** | Connection Management (Redis) | 1-2 days |
| 🟢 **P2** | Auto-Reconnect Logic | 0.5 day |

**Total Estimated Effort:** 7-10 days

---

## 🧪 Testing Checklist

### WebSocket Tests

- [ ] Connection with valid token succeeds
- [ ] Connection with invalid token fails
- [ ] Connection with expired token fails
- [ ] Max connections per user enforced
- [ ] Ping/Pong heartbeat works
- [ ] Auto-disconnect on timeout
- [ ] Message broadcast to correct users
- [ ] Mark as read updates correctly

### Push Notification Tests

- [ ] Notification sent on new customer message
- [ ] Notification NOT sent for AI responses
- [ ] Deep link navigates to correct screen
- [ ] Badge count updates correctly
- [ ] Notification sound plays

### Integration Tests

- [ ] Facebook webhook → WebSocket broadcast works
- [ ] Facebook webhook → Push notification works
- [ ] Read receipt syncs to Facebook
- [ ] Typing indicator shows on Messenger

---

## 📝 Environment Variables

```bash
# WebSocket Configuration
WS_PORT=8081
WS_PING_INTERVAL=30
WS_PONG_TIMEOUT=60
WS_MAX_CONNECTIONS_PER_USER=5
WS_MAX_MESSAGE_SIZE=65536

# Redis (for WebSocket scaling)
REDIS_URL=redis://localhost:6379
REDIS_WS_DB=1

# FCM (Push Notifications)
FCM_SERVER_KEY=your-firebase-server-key
FCM_PROJECT_ID=your-firebase-project-id
```

---

## 🔄 Changelog

| Date | Version | Changes |
|------|---------|---------|
| 2025-12-07 | 1.0 | Initial WebSocket & Real-Time Chat specification |

