# Facebook Webhook Testing Checklist

A step-by-step guide to set up and test Facebook webhooks with your API server.

---

## Prerequisites

- [ ] Go 1.21+ installed
- [ ] PostgreSQL running
- [ ] Redis running
- [ ] Facebook Developer Account
- [ ] Facebook App created (Development or Test App)

---

## Part 1: Environment Setup

### 1.1 Install ngrok (for local development)

```bash
# macOS
brew install ngrok

# Or download from https://ngrok.com/download
```

- [ ] ngrok installed and working

### 1.2 Configure .env file

Open your `.env` file and verify these Facebook settings:

```bash
# Facebook App Configuration
FACEBOOK_APP_ID=your_facebook_app_id
FACEBOOK_APP_SECRET=your_facebook_app_secret
FACEBOOK_WEBHOOK_VERIFY_TOKEN=your_random_secret_string
FACEBOOK_GRAPH_API_VERSION=v24.0

# OAuth Settings
FACEBOOK_REDIRECT_URI=https://your-ngrok-url.ngrok-free.app/api/v1/oauth/facebook/callback
FACEBOOK_SCOPES=pages_manage_posts,pages_read_engagement,pages_messaging,pages_show_list,pages_read_user_content
```

**Important Notes:**
- `FACEBOOK_WEBHOOK_VERIFY_TOKEN`: Can be ANY random string you create (e.g., `my_secret_verify_token_123`)
- `FACEBOOK_APP_ID` and `FACEBOOK_APP_SECRET`: Get from Facebook App Dashboard → App Settings → Basic

- [ ] `FACEBOOK_APP_ID` is set correctly
- [ ] `FACEBOOK_APP_SECRET` is set correctly
- [ ] `FACEBOOK_WEBHOOK_VERIFY_TOKEN` is set (any random string)
- [ ] `FACEBOOK_GRAPH_API_VERSION` is set (e.g., `v24.0`)

---

## Part 2: Start Local Services

### 2.1 Start ngrok

Open a **NEW terminal window** and run:

```bash
ngrok http 8080
```

You should see output like:
```
Forwarding    https://abc123.ngrok-free.app -> http://localhost:8080
```

- [ ] ngrok is running
- [ ] Note down the HTTPS URL: `https://____________.ngrok-free.app`

### 2.2 Update .env with ngrok URL

Update `FACEBOOK_REDIRECT_URI` in `.env`:

```bash
FACEBOOK_REDIRECT_URI=https://YOUR_NGROK_URL.ngrok-free.app/api/v1/oauth/facebook/callback
```

- [ ] Updated `FACEBOOK_REDIRECT_URI` with ngrok URL

### 2.3 Start API Server

Open **ANOTHER terminal window** and run:

```bash
cd /path/to/auto-brand-api
./dev.sh
```

Wait for the server to start. You should see:
```
Server starting on port 8080
✅ [WEBSOCKET] Hub initialized with Redis backend
```

- [ ] API server is running on port 8080
- [ ] No startup errors

### 2.4 Verify Server is Accessible via ngrok

In a third terminal, test:

```bash
curl https://YOUR_NGROK_URL.ngrok-free.app/health
```

Should return: `{"status":"ok"}`

- [ ] Server responds through ngrok

---

## Part 3: Facebook App Configuration

### 3.1 Go to Facebook Developer Dashboard

1. Go to https://developers.facebook.com/apps
2. Select your app (or create a Test App for development)

- [ ] Facebook App Dashboard is open

### 3.2 Verify App Mode

Look at the top of the page:
- **Development Mode**: Only app admins/developers/testers can trigger webhooks
- **Live Mode**: All users can trigger webhooks

For testing, **Development Mode is fine**, but only use test accounts or admin accounts.

- [ ] Noted the App Mode (Development/Live)

### 3.3 Configure Webhooks

1. Click **"Webhooks"** in the left sidebar (under Products)
2. If not added, click **"Add Product"** and add **Webhooks**

- [ ] Webhooks product is added to the app

### 3.4 Select Product Type

1. In the Webhooks section, find **"Select product"** dropdown
2. Select **"Page"**

- [ ] "Page" is selected as the product type

### 3.5 Configure Callback URL

1. Click **"Configure a webhook"** or **"Edit"**
2. Fill in:
   - **Callback URL**: `https://YOUR_NGROK_URL.ngrok-free.app/api/v1/webhooks/facebook`
   - **Verify token**: Same value as `FACEBOOK_WEBHOOK_VERIFY_TOKEN` in your `.env`

3. **IMPORTANT**: Make sure "Attach a client certificate to Webhook requests" is **OFF** (toggle should be gray/disabled)

- [ ] Callback URL is set correctly
- [ ] Verify token matches `.env` value
- [ ] "Attach a client certificate" is **OFF**

### 3.6 Verify Webhook

1. Click **"Verify and Save"**
2. Watch your API server terminal for:
   ```
   🔵 [WEBHOOK] Facebook verification request received
   ✅ [WEBHOOK] Facebook webhook verified successfully
   ```
3. Facebook should show a green checkmark

- [ ] Verification succeeded (green checkmark in Facebook)
- [ ] Server logs show verification success

### 3.7 Subscribe to Webhook Fields

After verification, you need to subscribe to specific fields:

1. Find the **"Page"** section
2. Click **"Subscribe"** next to these fields:
   - [ ] `feed` - For posts and comments
   - [ ] `messages` - For Messenger messages (if needed)
   - [ ] `messaging_postbacks` - For Messenger button clicks (if needed)

---

## Part 4: Connect Facebook Pages

### 4.1 Connect Pages via Your Flutter App

1. Open your Flutter app
2. Go to Brand Settings → Social Connections
3. Connect a Facebook Page

When you connect a page, the API server will automatically:
- Store the page access token
- Subscribe the page to webhooks (via `subscribed_apps` API)

Watch your server logs for:
```
✅ [SOCIAL-PAGE] Page "Your Page Name" subscribed to webhooks (fields: [messages feed])
```

- [ ] At least one Facebook Page is connected
- [ ] Server logs show page webhook subscription success

### 4.2 Verify Page Webhook Subscription (Optional)

You can manually check if a page is subscribed:

```bash
# Using curl (replace with your page access token)
curl "https://graph.facebook.com/v24.0/PAGE_ID/subscribed_apps?access_token=PAGE_ACCESS_TOKEN"
```

Or use the API endpoint:
```
GET /api/v1/brands/current/social/pages/{connection_id}/webhook-status
```

- [ ] Page webhook subscription is active

---

## Part 5: Test Webhooks

### 5.1 Test from Facebook Dashboard

1. Go back to **Webhooks** in Facebook App Dashboard
2. Under "Page" subscriptions, find the **"feed"** row
3. Click **"Test"** button
4. A dialog will appear with sample JSON data
5. Click **"Send to server vXX.0"**

Watch your API server terminal for:
```
🔵 [WEBHOOK] ═══════════════════════════════════════════════════════
🔵 [WEBHOOK] Facebook event received!
📦 [WEBHOOK] Raw body (XXX bytes): {"object":"page","entry":[...]}
✅ [WEBHOOK] Parsed event - Object: page, Entries: 1
```

- [ ] Test webhook from dashboard shows logs in server terminal

### 5.2 Test with Real Page Activity

**Note**: This only works if:
- App is in **Live Mode**, OR
- You're using an admin/developer/tester account in **Development Mode**

1. Go to your connected Facebook Page
2. Create a new post
3. Comment on the post (as yourself or page)

Watch server logs for webhook events.

- [ ] Real page activity triggers webhook logs

### 5.3 Test with curl (Simulated Webhook)

You can simulate a Facebook webhook directly:

```bash
curl -X POST "https://YOUR_NGROK_URL.ngrok-free.app/api/v1/webhooks/facebook" \
  -H "Content-Type: application/json" \
  -d '{
    "object": "page",
    "entry": [{
      "id": "123456789",
      "time": 1733620000,
      "changes": [{
        "field": "feed",
        "value": {
          "item": "comment",
          "verb": "add",
          "comment_id": "123_456",
          "post_id": "123_789",
          "message": "Test comment!",
          "from": {"id": "user123", "name": "Test User"},
          "created_time": 1733620000
        }
      }]
    }]
  }'
```

- [ ] Simulated webhook shows in server logs

---

## Part 6: Troubleshooting

### Issue: "Verify and Save" fails

**Check these:**
1. Is the API server running? (`./dev.sh`)
2. Is ngrok running and URL correct?
3. Is "Attach a client certificate" turned **OFF**?
4. Does `FACEBOOK_WEBHOOK_VERIFY_TOKEN` match?

**Debug**: Check ngrok web interface at http://127.0.0.1:4040 to see incoming requests.

### Issue: No logs appear when clicking "Test"

**Check these:**
1. Is the correct ngrok URL in Facebook?
2. Is the API server terminal visible and scrolled to bottom?
3. Check ngrok interface for incoming requests

**Debug command:**
```bash
curl -s "http://127.0.0.1:4040/api/requests/http" | python3 -c "
import json, sys
data = json.load(sys.stdin)
for req in data.get('requests', [])[:5]:
    print(f\"{req.get('start', '')[:19]} | {req.get('request', {}).get('method', '')} | {req.get('response', {}).get('status', '')}\")
"
```

### Issue: Dashboard test works but real comments don't trigger webhooks

**Check these:**
1. Is the Facebook App in **Live Mode**? (Development mode only works for admins/testers)
2. Is the page connected via the app? (Check database)
3. Is the page subscribed to webhooks? (Use webhook-status endpoint)
4. Are you using an admin/developer account for testing?

### Issue: Token expired errors on WebSocket

This is unrelated to webhooks. The Flutter app needs to refresh the JWT token:
1. Call `POST /auth/refresh-token` with the refresh token
2. Use the new access token for WebSocket connection

---

## Quick Reference

### Key URLs

| Purpose | URL |
|---------|-----|
| Webhook Callback | `https://YOUR_NGROK.ngrok-free.app/api/v1/webhooks/facebook` |
| OAuth Callback | `https://YOUR_NGROK.ngrok-free.app/api/v1/oauth/facebook/callback` |
| ngrok Inspector | http://127.0.0.1:4040 |
| Facebook App Dashboard | https://developers.facebook.com/apps |

### Key .env Variables

```bash
FACEBOOK_APP_ID=your_app_id
FACEBOOK_APP_SECRET=your_app_secret
FACEBOOK_WEBHOOK_VERIFY_TOKEN=any_random_string
FACEBOOK_GRAPH_API_VERSION=v24.0
```

### Server Log Patterns to Watch For

| Log | Meaning |
|-----|---------|
| `🔵 [WEBHOOK] Facebook verification request received` | Facebook is verifying your endpoint |
| `✅ [WEBHOOK] Facebook webhook verified successfully` | Verification passed |
| `🔵 [WEBHOOK] Facebook event received!` | Webhook event received |
| `📦 [WEBHOOK] Raw body` | Shows the actual webhook payload |
| `✅ [SOCIAL-PAGE] Page subscribed to webhooks` | Page is registered for events |

---

## Summary Checklist

- [ ] ngrok running with HTTPS URL
- [ ] API server running (./dev.sh)
- [ ] .env configured with Facebook credentials
- [ ] Facebook App → Webhooks → Page selected
- [ ] Callback URL and Verify Token configured
- [ ] "Attach client certificate" is OFF
- [ ] Webhook verified (green checkmark)
- [ ] Subscribed to `feed` field
- [ ] Facebook Page connected via Flutter app
- [ ] Page subscribed to app webhooks
- [ ] Test from dashboard shows logs
- [ ] Real activity triggers webhooks (Live mode or admin account)

---

*Last updated: December 2024*

