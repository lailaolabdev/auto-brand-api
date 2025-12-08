# Test single Lao pattern
./test_webhooks/test_webhook.sh lao-simple

# Test all Lao patterns (8 different users)
./test_webhooks/test_webhook.sh lao-all

# Test 5 users ordering (creates 5 separate chats)
./test_webhooks/test_webhook.sh multi-users

# Full Lao e-commerce scenario (8 users)
./test_webhooks/test_webhook.sh scenario:lao


# Facebook Webhook Local Testing Tool

A comprehensive testing toolkit for simulating Facebook webhook events during local development.

## 🎯 Purpose

This tool allows you to test your webhook handler without relying on Facebook's test dashboard, which can be unreliable. It simulates all webhook event types that match Facebook Graph API v18.0 format.

## ✨ Features

- **Realistic Lao E-commerce Patterns**: P100=2, S67/ດຳ, etc.
- **Multi-user Testing**: 8 pre-configured Lao customer names
- **Complete Webhook Simulation**: Comments, Messages, Postbacks
- **Scenario Testing**: Order flows, inquiries, busy page simulation

## 📁 Directory Structure

```
test_webhooks/
├── test_webhook.sh          # Main test script
├── README.md                 # This documentation
└── payloads/
    ├── feed/                 # Feed event templates
    │   ├── new_post.json
    │   ├── new_comment.json
    │   ├── comment_reply.json
    │   ├── edit_comment.json
    │   ├── delete_comment.json
    │   └── reaction.json
    ├── messaging/            # Messenger event templates
    │   ├── text_message.json
    │   ├── image_message.json
    │   ├── sticker_message.json
    │   ├── postback.json
    │   ├── quick_reply.json
    │   ├── referral.json
    │   └── read_receipt.json
    ├── page/                 # Page event templates
    └── scenarios/            # Multi-step test scenarios
        ├── order_flow.json
        ├── messenger_order.json
        └── product_inquiry.json
```

## 🚀 Quick Start

### 1. Start your API server

```bash
./dev.sh
```

### 2. Run a test

```bash
# Test a simple comment
./test_webhooks/test_webhook.sh comment

# Test a comment with order intent
./test_webhooks/test_webhook.sh comment-order

# Test Messenger message
./test_webhooks/test_webhook.sh message "Hello, I want to order!"

# Run complete order scenario
./test_webhooks/test_webhook.sh scenario:order
```

## 📋 Available Commands

### Feed Events

| Command | Description |
|---------|-------------|
| `post` | New post on page |
| `comment [message]` | New comment on post |
| `comment-order` | Comment with order intent |
| `comment-reply` | Reply to a comment |
| `reaction` | Post reaction (like, love, etc.) |

### Messaging Events

| Command | Description |
|---------|-------------|
| `message [text]` | Text message via Messenger |
| `message-order` | Message with order intent |
| `message-image` | Image attachment |
| `postback [payload]` | Button click postback |
| `quick-reply` | Quick reply button |

### Scenarios

| Command | Description |
|---------|-------------|
| `scenario:order` | Complete order flow via comments |
| `scenario:messenger` | Complete order flow via Messenger |
| `scenario:inquiry` | Product inquiry conversation |
| `scenario:lao` | Realistic Lao e-commerce (8 different users) |

### Lao E-commerce Patterns

| Command | Description | Example |
|---------|-------------|---------|
| `lao-simple` | Code=Quantity pattern | P100=2 |
| `lao-color` | Code/Color pattern | S67/ດຳ |
| `lao-multi` | Multi-item pattern | S67/ດຳ2 ນ້ຳຕານ1 |
| `lao-code` | Code only (qty=1) | N44 |
| `lao-variation` | Code Color Qty | X10 ຂາວ 3ອັນ |
| `lao-all` | Test all patterns | - |
| `multi-users` | 5 different users | - |

### Other

| Command | Description |
|---------|-------------|
| `all` | Run all individual tests |
| `help` | Show help message |

## ⚙️ Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `WEBHOOK_URL` | `http://localhost:8080/api/v1/webhooks/facebook` | Webhook endpoint URL |
| `PAGE_ID` | `195834383623064` | Facebook Page ID |
| `PAGE_NAME` | `Test Page` | Page display name |
| `USER_ID` | `9876543210` | Test user ID |
| `USER_PSID` | `9876543210` | Test user PSID (Messenger) |
| `USER_NAME` | `Test Customer` | Test user name |
| `POST_ID` | `111222333444` | Test post ID |

### Using with ngrok

```bash
# Set webhook URL to your ngrok tunnel
WEBHOOK_URL=https://abc123.ngrok-free.app/api/v1/webhooks/facebook ./test_webhooks/test_webhook.sh comment
```

### Using with your real Page ID

```bash
# Use your actual Facebook Page ID from the database
PAGE_ID=195834383623064 ./test_webhooks/test_webhook.sh scenario:order
```

## 📝 Examples

### Basic Testing

```bash
# Test new comment
./test_webhooks/test_webhook.sh comment

# Test comment with custom message
./test_webhooks/test_webhook.sh comment "I want to order 5 pieces of product A"

# Test Messenger message
./test_webhooks/test_webhook.sh message "Hello! Is this available?"

# Test button click
./test_webhooks/test_webhook.sh postback "VIEW_PRODUCTS"
```

### Scenario Testing

```bash
# Simulate customer ordering via comments
./test_webhooks/test_webhook.sh scenario:order

# Simulate customer ordering via Messenger
./test_webhooks/test_webhook.sh scenario:messenger

# Simulate product questions
./test_webhooks/test_webhook.sh scenario:inquiry
```

### Full Test Suite

```bash
# Run all tests
./test_webhooks/test_webhook.sh all
```

## 🔍 What to Watch For

When running tests, watch your server terminal for logs like:

```
🔵 [WEBHOOK] ═══════════════════════════════════════════════════════
🔵 [WEBHOOK] Facebook event received!
📦 [WEBHOOK] Raw body (XXX bytes): {...}
📋 [WEBHOOK] Content-Type: application/json
✅ [WEBHOOK] Parsed event - Object: page, Entries: 1
📰 [WEBHOOK] Feed event details: Item=comment, Verb=add, ...
✅ [WEBHOOK] Processing new comment...
```

## 📊 Event Types Supported

### Feed Events (v18.0)

| Item | Verb | Description |
|------|------|-------------|
| `status` | `add` | New post |
| `comment` | `add` | New comment |
| `comment` | `edited` | Comment edited |
| `comment` | `remove` | Comment deleted |
| `reaction` | `add` | Post reaction |
| `reaction` | `remove` | Reaction removed |

### Messaging Events (v18.0)

| Type | Description |
|------|-------------|
| `message.text` | Text message |
| `message.attachments` | Image/file attachment |
| `message.sticker_id` | Sticker |
| `message.quick_reply` | Quick reply click |
| `postback` | Button postback |
| `referral` | Ad/link referral |
| `read` | Read receipt |
| `delivery` | Delivery confirmation |

## 🛠️ Troubleshooting

### Command not found

```bash
chmod +x ./test_webhooks/test_webhook.sh
```

### Connection refused

Make sure your API server is running:
```bash
./dev.sh
```

### Webhook returns error

Check your server logs for detailed error messages.

### Using with Docker

If your server runs in Docker, use the container's internal URL:
```bash
WEBHOOK_URL=http://host.docker.internal:8080/api/v1/webhooks/facebook ./test_webhooks/test_webhook.sh comment
```

## 📚 Payload Templates

The `payloads/` directory contains JSON templates with placeholder variables:

- `{{PAGE_ID}}` - Facebook Page ID
- `{{USER_ID}}` - User ID (comments)
- `{{USER_PSID}}` - User PSID (Messenger)
- `{{USER_NAME}}` - User display name
- `{{POST_ID}}` - Post ID
- `{{COMMENT_ID}}` - Comment ID
- `{{MESSAGE_ID}}` - Message ID
- `{{TIMESTAMP}}` - Unix timestamp (seconds)
- `{{TIMESTAMP_MS}}` - Unix timestamp (milliseconds)
- `{{MESSAGE}}` - Message content

You can create custom payloads based on these templates for specific test cases.

---

*Compatible with Facebook Graph API v18.0*

