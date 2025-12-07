# API Update Specification: Facebook App Environment Isolation

## 📋 Overview

This document specifies the backend changes needed to properly handle **multiple Facebook App environments** (development/staging/production). Currently, when developers switch Facebook App IDs, old connections remain visible but their tokens are invalid because Facebook tokens are tied to the App ID that generated them.

---

## 🔴 Problem Statement

### Current Behavior
```
1. Developer connects pages using Facebook App A (production)
2. Tokens stored in database
3. Developer switches to Facebook App B (test/dev)
4. Old connections still visible in UI
5. But tokens are INVALID - Facebook rejects them
6. API calls fail with confusing errors
```

### Expected Behavior
```
1. Backend tracks which Facebook App ID generated each token
2. When environment changes, mismatched connections are:
   - Either hidden from API responses
   - Or marked as "requires reconnection"
3. Clear separation between dev/prod data
```

---

## 📊 Database Schema Changes

### Table: `social_page_connections`

Add new column:

```sql
ALTER TABLE social_page_connections 
ADD COLUMN facebook_app_id VARCHAR(50);

-- Optional: Add index for filtering
CREATE INDEX idx_social_connections_fb_app_id 
ON social_page_connections(facebook_app_id);

-- Optional: Add environment column for clarity
ALTER TABLE social_page_connections 
ADD COLUMN environment VARCHAR(20) DEFAULT 'production';
-- Values: 'development', 'staging', 'production'
```

### Updated Schema

```sql
CREATE TABLE social_page_connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    brand_id UUID NOT NULL REFERENCES brands(id) ON DELETE CASCADE,
    
    -- Platform info
    platform VARCHAR(20) NOT NULL,  -- 'facebook', 'instagram'
    page_id VARCHAR(100) NOT NULL,
    page_name VARCHAR(255) NOT NULL,
    
    -- Token info
    access_token TEXT NOT NULL,  -- Encrypted
    token_expires_at TIMESTAMP,
    
    -- NEW: Environment tracking
    facebook_app_id VARCHAR(50) NOT NULL,  -- ← NEW
    environment VARCHAR(20) DEFAULT 'production',  -- ← NEW (optional)
    
    -- Settings
    ai_enabled BOOLEAN DEFAULT true,
    auto_post_enabled BOOLEAN DEFAULT true,
    
    -- Status
    status VARCHAR(20) DEFAULT 'connected',
    -- Values: 'connected', 'token_expired', 'app_mismatch', 'disconnected'
    
    -- Metadata
    picture_url TEXT,
    category VARCHAR(100),
    followers_count INTEGER DEFAULT 0,
    
    -- Timestamps
    connected_at TIMESTAMP DEFAULT NOW(),
    last_activity_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    
    -- Constraints
    UNIQUE(brand_id, platform, page_id, facebook_app_id)
);
```

---

## 🔄 API Behavior Changes

### 1. Store App ID on Connection

**Endpoint:** `POST /brands/current/social/connect-pages`

**Current Behavior:** Stores connection without tracking source app

**New Behavior:**
```go
// When saving connection
connection := SocialPageConnection{
    BrandID:       brandID,
    Platform:      "facebook",
    PageID:        pageID,
    AccessToken:   encryptedToken,
    FacebookAppID: os.Getenv("FACEBOOK_APP_ID"),  // ← Store current app ID
    Environment:   os.Getenv("APP_ENV"),          // ← Optional
    Status:        "connected",
}
```

---

### 2. Filter Connections by App ID

**Endpoint:** `GET /brands/current/social/pages`

**Current Behavior:** Returns all connections for brand

**New Behavior:** Filter by current Facebook App ID

**Option A: Only Return Matching Connections (Recommended)**

```go
func GetConnections(brandID string) []Connection {
    currentAppID := os.Getenv("FACEBOOK_APP_ID")
    
    return db.Query(`
        SELECT * FROM social_page_connections 
        WHERE brand_id = $1 
        AND facebook_app_id = $2
        AND status != 'disconnected'
    `, brandID, currentAppID)
}
```

**Response:**
```json
{
  "data": [
    {
      "connection_id": "uuid",
      "page_name": "My Page",
      "status": "connected",
      "platform": "facebook"
    }
  ],
  "meta": {
    "facebook_app_id": "1367742898343617",
    "environment": "development"
  }
}
```

**Option B: Return All with Status Indicator**

```go
func GetConnections(brandID string) []Connection {
    currentAppID := os.Getenv("FACEBOOK_APP_ID")
    
    connections := db.Query(`
        SELECT *,
            CASE WHEN facebook_app_id = $2 THEN true ELSE false END as app_id_match
        FROM social_page_connections 
        WHERE brand_id = $1 
        AND status != 'disconnected'
    `, brandID, currentAppID)
    
    // Update status for mismatched connections
    for i := range connections {
        if !connections[i].AppIDMatch {
            connections[i].Status = "app_mismatch"
        }
    }
    return connections
}
```

**Response:**
```json
{
  "data": [
    {
      "connection_id": "uuid-1",
      "page_name": "My Test Page",
      "status": "connected",
      "app_id_match": true,
      "facebook_app_id": "1367742898343617"
    },
    {
      "connection_id": "uuid-2", 
      "page_name": "Old Prod Page",
      "status": "app_mismatch",
      "app_id_match": false,
      "facebook_app_id": "694959341044795",
      "message": "Connected with different Facebook App. Please reconnect."
    }
  ]
}
```

---

### 3. Validate App ID Before API Calls

**All endpoints that use Facebook tokens:**

```go
func ValidateConnectionForUse(connectionID string) error {
    connection := db.GetConnection(connectionID)
    currentAppID := os.Getenv("FACEBOOK_APP_ID")
    
    if connection.FacebookAppID != currentAppID {
        return errors.New("TOKEN_APP_MISMATCH: This connection was made with a different Facebook App. Please disconnect and reconnect.")
    }
    
    return nil
}
```

**Apply to these endpoints:**
- `POST /posts` (when posting to Facebook)
- `GET /brands/current/conversations` (when fetching messages)
- `POST /conversations/:id/messages` (when sending messages)
- Any endpoint that calls Facebook Graph API

---

### 4. New Endpoint: Get Environment Info

**Endpoint:** `GET /system/environment`

**Purpose:** Let frontend know which environment is active

**Response:**
```json
{
  "environment": "development",
  "facebook_app_id": "1367742898343617",
  "facebook_app_name": "lailaolink-autobrand-mk",
  "features": {
    "facebook_login": true,
    "instagram_login": true,
    "tiktok_login": false
  }
}
```

---

### 5. Bulk Disconnect Mismatched Connections

**Endpoint:** `DELETE /brands/current/social/cleanup-mismatched`

**Purpose:** Clean up connections from different Facebook Apps

**Request:**
```json
{
  "confirm": true
}
```

**Response:**
```json
{
  "deleted_count": 3,
  "message": "Removed 3 connections from different Facebook App environments"
}
```

---

## 📝 Migration Strategy

### Step 1: Add Column (Non-breaking)

```sql
-- Add column with NULL allowed initially
ALTER TABLE social_page_connections 
ADD COLUMN facebook_app_id VARCHAR(50);

ALTER TABLE social_page_connections 
ADD COLUMN environment VARCHAR(20) DEFAULT 'production';
```

### Step 2: Backfill Existing Data

```sql
-- Mark all existing connections with production app ID
UPDATE social_page_connections 
SET facebook_app_id = '694959341044795',  -- Your production App ID
    environment = 'production'
WHERE facebook_app_id IS NULL;
```

### Step 3: Make Column Required

```sql
ALTER TABLE social_page_connections 
ALTER COLUMN facebook_app_id SET NOT NULL;
```

### Step 4: Update Application Code

Deploy new code that:
1. Stores `facebook_app_id` on new connections
2. Filters by `facebook_app_id` on queries

---

## 🔒 Security Considerations

### Token Validation

Always validate the App ID before using a stored token:

```go
func CallFacebookAPI(connectionID string, endpoint string) (*Response, error) {
    connection := db.GetConnection(connectionID)
    
    // Security check: Ensure token matches current app
    if connection.FacebookAppID != os.Getenv("FACEBOOK_APP_ID") {
        log.Warn("Attempted to use token from different FB app",
            "stored_app": connection.FacebookAppID,
            "current_app": os.Getenv("FACEBOOK_APP_ID"))
        return nil, ErrAppIDMismatch
    }
    
    // Proceed with API call
    return facebook.Call(connection.AccessToken, endpoint)
}
```

### Audit Logging

Log environment switches for debugging:

```go
func LogConnectionAttempt(userID, brandID, appID, environment string) {
    log.Info("Social connection attempt",
        "user_id": userID,
        "brand_id": brandID,
        "facebook_app_id": appID,
        "environment": environment,
        "timestamp": time.Now())
}
```

---

## 📊 Status Values

Update the `status` enum to include new value:

| Status | Description |
|--------|-------------|
| `connected` | Active and working |
| `token_expired` | Token needs refresh |
| `app_mismatch` | Token from different FB App (NEW) |
| `disconnected` | User disconnected |
| `error` | General error state |

---

## 🧪 Testing Checklist

### Development Environment

- [ ] Connect pages with test Facebook App
- [ ] Verify `facebook_app_id` stored correctly
- [ ] Switch to production App ID in env
- [ ] Verify old connections show as `app_mismatch`
- [ ] Verify new connections work with new App ID
- [ ] Test cleanup endpoint removes old connections

### Production Environment

- [ ] Existing connections still work (backfilled with prod App ID)
- [ ] New connections include App ID
- [ ] No disruption to existing users

---

## 📅 Implementation Priority

| Priority | Task | Effort |
|----------|------|--------|
| P0 | Add `facebook_app_id` column | 30 min |
| P0 | Store App ID on new connections | 1 hour |
| P1 | Filter connections by App ID | 2 hours |
| P1 | Validate before Facebook API calls | 2 hours |
| P2 | Add environment info endpoint | 1 hour |
| P2 | Add cleanup endpoint | 1 hour |
| P3 | Add `app_id_match` to response | 1 hour |

**Total Estimated Effort:** 8-10 hours

---

## 🔗 Related Documentation

- [Facebook App Development vs Production Mode](https://developers.facebook.com/docs/development/build-and-test)
- [Facebook Access Token Debugging](https://developers.facebook.com/tools/debug/accesstoken/)

---

## ✅ Summary

After implementing these changes:

1. **Developers can safely switch** between Facebook Apps
2. **Old connections are clearly marked** as needing reconnection
3. **No invalid API calls** - validation prevents using wrong tokens
4. **Clean separation** between environments
5. **Easy cleanup** of mismatched connections

This follows **industry best practices** for multi-environment OAuth token management.

