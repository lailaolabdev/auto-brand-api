# WebSocket Real-Time API Documentation

## Overview

The Auto-Brand API uses WebSocket connections for real-time communication between the server and frontend applications. This enables instant delivery of messages, notifications, and updates without polling.

**Connection URL:** `wss://{host}/ws`

**Authentication:** WebSocket connections require a valid JWT token passed as a query parameter.

---

## Connection

### Establishing Connection

```
GET /ws?token={jwt_token}
```

**Query Parameters:**
| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `token` | string | Yes | Valid JWT access token |

**Connection Flow:**
1. Frontend obtains JWT token via login
2. Frontend connects to WebSocket endpoint with token
3. Server validates token and establishes connection
4. Server sends `connected` event with client info
5. Frontend subscribes to brands for updates

### Authentication Errors

If authentication fails, the server will close the connection with one of these codes:

| Code | Reason | Description |
|------|--------|-------------|
| 4001 | `NO_TOKEN` | No token provided in query |
| 4002 | `TOKEN_EXPIRED` | Token has expired |
| 4003 | `INVALID_SIGNATURE` | Token signature invalid |
| 4004 | `MALFORMED_TOKEN` | Token format invalid |
| 4005 | `INVALID_USER` | User not found or inactive |

---

## Message Format

All WebSocket messages use JSON format:

```json
{
  "type": "message_type",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    // type-specific data
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `type` | string | Event type identifier |
| `timestamp` | string (ISO 8601) | Server timestamp when event was generated |
| `brand_id` | string (UUID) | Brand ID this event belongs to (optional for some events) |
| `data` | object | Event-specific payload |

---

## Server → Client Events

### `connected`

Sent immediately after successful WebSocket connection.

```json
{
  "type": "connected",
  "timestamp": "2025-01-01T00:00:00Z",
  "data": {
    "client_id": "abc123",
    "user_id": "uuid-string",
    "brands": ["brand-uuid-1", "brand-uuid-2"],
    "message": "Connected successfully",
    "sync_required": true,
    "conversations_to_sync": ["conv-uuid-1", "conv-uuid-2"]
  }
}
```

**Sync Fields (v2.20.0+):**

| Field | Type | Description |
|-------|------|-------------|
| `sync_required` | boolean | `true` if messages were missed while offline |
| `conversations_to_sync` | string[] | Conversation IDs that have new data |

**Frontend Action on Sync:**

```dart
void _handleConnected(Map<String, dynamic> data) {
  final syncRequired = data['sync_required'] ?? false;
  final conversationsToSync = data['conversations_to_sync'] ?? [];
  
  if (syncRequired && conversationsToSync.isNotEmpty) {
    for (final convId in conversationsToSync) {
      _syncConversation(convId);
    }
  }
}

Future<void> _syncConversation(String convId) async {
  final messages = await api.get('/conversations/$convId/messages?after=$lastTimestamp');
  for (final msg in messages['data']) {
    // Deduplicate by message_id before adding to UI
    if (!_seenMessageIds.contains(msg['id'])) {
      _seenMessageIds.add(msg['id']);
      _addMessageToUI(msg);
    }
  }
}
```

---

### `new_message`

Sent when a new chat message is received from a customer via Messenger.

```json
{
  "type": "new_message",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "conversation_id": "uuid-string",
    "message_id": "uuid-string",
    "platform_message_id": "m_abc123xyz",
    "message": "Hello, I want to order 2 pieces!",
    "customer_name": "ມາວ ນ້ຳວິພາວ",
    "customer_avatar": "https://example.com/avatar.jpg",
    "platform": "messenger",
    "sender": "customer"
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `conversation_id` | string (UUID) | Our conversation ID |
| `message_id` | string (UUID) | Our message ID (for syncing with DB) |
| `platform_message_id` | string | Facebook's `mid` (Message ID) |
| `message` | string | Message content |
| `customer_name` | string | Customer's display name |
| `customer_avatar` | string \| null | Customer's profile photo URL |
| `platform` | string | Source platform (`messenger`) |
| `sender` | string | Message sender (`customer`, `ai`, `human`) |

---

### `new_comment`

Sent when a new comment is posted on a Facebook page post.

```json
{
  "type": "new_comment",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "conversation_id": "uuid-string",
    "message_id": "uuid-string",
    "platform_message_id": "195834383623064_268539518",
    "post_id": "195834383623064_111222333444",
    "message": "P100=2",
    "customer_name": "ມາວ ນ້ຳວິພາວ",
    "customer_avatar": "https://example.com/avatar.jpg",
    "platform": "facebook",
    "sender": "customer"
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `conversation_id` | string (UUID) | Our conversation ID |
| `message_id` | string (UUID) | Our message ID (for syncing with DB) |
| `platform_message_id` | string | Facebook's `comment_id` |
| `post_id` | string | Facebook's post ID the comment belongs to |
| `message` | string | Comment content (note: matches Facebook's naming) |
| `customer_name` | string | Commenter's name |
| `customer_avatar` | string \| null | Commenter's profile photo URL |
| `platform` | string | Source platform (`facebook`) |
| `sender` | string | Message sender (`customer`, `ai`, `human`) |

---

### `ai_response`

Sent when AI generates an auto-reply to a customer message.

```json
{
  "type": "ai_response",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "conversation_id": "uuid-string",
    "message_id": "uuid-string",
    "content": "ສະບາຍດີ! ສິນຄ້າ P100 ລາຄາ 50,000 ກີບ...",
    "ai_model": "gemini-2.5-flash",
    "ai_latency_ms": 450
  }
}
```

---

### `new_order`

Sent when a new order is created (either manually or via auto-order).

```json
{
  "type": "new_order",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "order_id": "uuid-string",
    "order_number": "ORD-20250101-001",
    "total_amount": 150000,
    "is_auto_order": true,
    "customer_name": "ມາວ ນ້ຳວິພາວ"
  }
}
```

---

### `order_update`

Sent when an order status changes.

```json
{
  "type": "order_update",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "order_id": "uuid-string",
    "order_number": "ORD-20250101-001",
    "status": "confirmed"
  }
}
```

---

### `typing`

Sent when a customer is typing in a conversation.

```json
{
  "type": "typing",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "conversation_id": "uuid-string",
    "customer_name": "ມາວ ນ້ຳວິພາວ",
    "is_typing": true
  }
}
```

---

### `message_read`

Sent when a customer reads brand's messages.

```json
{
  "type": "message_read",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "conversation_id": "uuid-string",
    "message_ids": ["uuid-1", "uuid-2"],
    "read_by": "customer"
  }
}
```

---

### `conversation_updated`

Sent when a conversation's state or details change.

```json
{
  "type": "conversation_updated",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "conversation_id": "uuid-string",
    "changes": {
      "state": "collecting_address",
      "customer_phone": "02012345678"
    }
  }
}
```

---

### `unread_count_update`

Sent when unread message counts change.

```json
{
  "type": "unread_count_update",
  "timestamp": "2025-01-01T00:00:00Z",
  "brand_id": "uuid-string",
  "data": {
    "total_unread": 15,
    "conversations_with_unread": 5,
    "by_platform": {
      "messenger": 10,
      "facebook": 5
    }
  }
}
```

---

### `heartbeat`

Server sends periodic heartbeats to keep connection alive.

```json
{
  "type": "heartbeat",
  "timestamp": "2025-01-01T00:00:00Z",
  "data": {}
}
```

---

### `error`

Sent when an error occurs.

```json
{
  "type": "error",
  "timestamp": "2025-01-01T00:00:00Z",
  "data": {
    "code": "SUBSCRIPTION_FAILED",
    "message": "Brand not found or access denied"
  }
}
```

---

## Client → Server Events

### `ping`

Client sends ping to keep connection alive and verify connectivity.

```json
{
  "type": "ping"
}
```

**Response:** Server sends `pong`

```json
{
  "type": "pong",
  "timestamp": "2025-01-01T00:00:00Z"
}
```

---

### `subscribe`

Subscribe to receive events for a specific brand.

```json
{
  "type": "subscribe",
  "data": {
    "brand_id": "uuid-string"
  }
}
```

---

### `unsubscribe`

Unsubscribe from a brand's events.

```json
{
  "type": "unsubscribe",
  "data": {
    "brand_id": "uuid-string"
  }
}
```

---

### `mark_read`

Mark messages as read in a conversation.

```json
{
  "type": "mark_read",
  "data": {
    "conversation_id": "uuid-string",
    "message_ids": ["uuid-1", "uuid-2"]
  }
}
```

---

### `typing_start`

Notify that brand owner started typing.

```json
{
  "type": "typing_start",
  "data": {
    "conversation_id": "uuid-string"
  }
}
```

---

### `typing_stop`

Notify that brand owner stopped typing.

```json
{
  "type": "typing_stop",
  "data": {
    "conversation_id": "uuid-string"
  }
}
```

---

## Chat List API (REST)

### Get Conversations List

`GET /api/v1/brands/{brand_id}/conversations`

Returns conversations with `latest_message` preview for chat list display.

**Response:**
```json
{
  "data": [
    {
      "id": "uuid-string",
      "brand_id": "uuid-string",
      "platform": "messenger",
      "customer_platform_id": "1001234567890",
      "customer_name": "ມາວ ນ້ຳວິພາວ",
      "customer_profile_photo": "https://example.com/avatar.jpg",
      "state": "new",
      "unread_count": 3,
      "message_count": 15,
      "last_message_at": "2025-01-01T00:00:00Z",
      "latest_message": {
        "id": "uuid-string",
        "content": "P100=2",
        "sender": "customer",
        "type": "text",
        "created_at": "2025-01-01T00:00:00Z",
        "is_read": false
      }
    }
  ],
  "count": 25
}
```

**`latest_message` Fields:**

| Field | Type | Description |
|-------|------|-------------|
| `id` | string (UUID) | Message ID |
| `content` | string | Truncated message preview (max 100 chars) |
| `sender` | string | `customer`, `ai`, or `human` |
| `type` | string | `text`, `image`, `product`, etc. |
| `created_at` | string (ISO 8601) | When message was sent |
| `is_read` | boolean | Whether brand has read this message |

---

## Implementation Notes

### Message ID Consistency

The system uses **pre-generated UUIDs** for messages:

1. When a webhook is received, a UUID is generated **before** broadcasting
2. The WebSocket event is sent **immediately** with this UUID
3. The message is then saved to the database with the **same UUID**

This ensures:
- ✅ Frontend receives updates instantly
- ✅ Message IDs are consistent between WebSocket and database
- ✅ Frontend can match incoming events to existing data

### Platform Message IDs

| Platform | Field Name | Example |
|----------|------------|---------|
| Facebook Comments | `comment_id` | `195834383623064_268539518` |
| Messenger | `mid` | `m_abc123xyz...` |

These are stored in `platform_message_id` for reference but your app should use `message_id` (our UUID) for all operations.

### Field Naming

We use `message` instead of `comment` for consistency with Facebook's own webhook format:
- Facebook sends `message` field for both comments and DMs
- Our WebSocket uses `message` for both `new_comment` and `new_message` events

---

## Flutter Integration Example

### Connecting to WebSocket

```dart
import 'package:web_socket_channel/web_socket_channel.dart';

class WebSocketService {
  WebSocketChannel? _channel;
  
  Future<void> connect(String token) async {
    final wsUrl = 'wss://your-api.com/ws?token=$token';
    _channel = WebSocketChannel.connect(Uri.parse(wsUrl));
    
    _channel!.stream.listen(
      _handleMessage,
      onError: _handleError,
      onDone: _handleDisconnect,
    );
  }
  
  void _handleMessage(dynamic data) {
    final message = jsonDecode(data);
    
    switch (message['type']) {
      case 'new_message':
        _handleNewMessage(message);
        break;
      case 'new_comment':
        _handleNewComment(message);
        break;
      case 'new_order':
        _handleNewOrder(message);
        break;
      // ... handle other events
    }
  }
  
  void _handleNewMessage(Map<String, dynamic> event) {
    final data = event['data'];
    
    // Update chat list
    final conversationId = data['conversation_id'];
    final messageId = data['message_id'];  // Use this for DB sync
    final content = data['message'];
    final customerName = data['customer_name'];
    final customerAvatar = data['customer_avatar'];
    
    // Update UI...
  }
  
  void subscribe(String brandId) {
    _channel?.sink.add(jsonEncode({
      'type': 'subscribe',
      'data': {'brand_id': brandId}
    }));
  }
}
```

### Handling Chat List

```dart
// Fetch conversations with latest_message
final response = await dio.get('/api/v1/brands/current/conversations');
final conversations = response.data['data'];

for (var conv in conversations) {
  final latestMessage = conv['latest_message'];
  if (latestMessage != null) {
    // Display preview in chat list
    print('${conv['customer_name']}: ${latestMessage['content']}');
  }
}
```

---

## Changelog

### v2.19.0 (2025-01-08)
- **BREAKING:** Updated `new_comment` event to include `conversation_id`, `message_id`
- **BREAKING:** Renamed `comment` field to `message` in `new_comment` event (matches Facebook)
- Added `platform_message_id` to both `new_message` and `new_comment` events
- Added `customer_avatar` field to message events
- Added `sender` field to identify message source
- Added `latest_message` to conversation list API
- Implemented pre-generated UUID for instant message delivery

