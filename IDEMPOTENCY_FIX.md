# Webhook Idempotency Fix

## Problem Identified

**Critical Bug**: When AI processing fails (e.g., quota exceeded), the entire webhook is requeued and reprocessed, causing:

1. ❌ **Duplicate messages in database** (same Facebook message inserted 3 times with different UUIDs)
2. ❌ **Multiple WebSocket broadcasts** (frontend receives 3 identical messages)
3. ❌ **Inflated unread counts** (incremented 3 times instead of once)

### Root Cause

The backend treated AI failures as webhook processing failures:

```
Timeline of ONE message:
1. First attempt → Insert DB → Broadcast WS → Increment unread → AI fails → REQUEUE
2. Second attempt → Insert DB AGAIN → Broadcast WS AGAIN → Increment unread AGAIN → AI fails → REQUEUE
3. Third attempt → Insert DB AGAIN → Broadcast WS AGAIN → Increment unread AGAIN → AI fails → Dead letter
```

**Result**: 1 Facebook comment = 3 database records = 3 messages on screen!

## Solution Implemented

### Fix 1: Idempotency Check ✅

Added a check before processing any message to prevent duplicates:

```go
// Check if message already exists (by platform_message_id)
if platformMessageID != "" {
    var existingMsg models.ConversationMessage
    err := db.Where("platform_message_id = ? AND conversation_id = ?", 
        platformMessageID, conv.ID).First(&existingMsg).Error
    
    if err == nil {
        // Message already processed - skip duplicate
        log.Printf("⚠️ [WORKER] Message already processed (idempotency)")
        return nil // Webhook marked as successful
    }
}
```

**Location**: `internal/jobs/webhook_worker.go` (after line 316)

**How it works**:
- Uses Facebook's `platform_message_id` (comment_id or mid) as unique identifier
- Checks database before any processing
- If message exists → skip reprocessing and return success
- If message doesn't exist → proceed with normal flow

### Fix 2: Decouple AI Processing from Webhook Success ✅

Modified AI failure handling so it doesn't block webhook processing:

```go
// AI response generation
responseResult, err = w.conversationAI.GenerateResponse(ctx, ...)

if err != nil {
    // LOG ERROR BUT DON'T RETURN IT
    log.Printf("🔴 [WORKER] Failed to generate AI response: %v", err)
    log.Printf("   → Webhook processing SUCCESSFUL (message saved)")
    log.Printf("   → AI failure will NOT cause webhook retry")
    return nil // Webhook processed successfully
}
```

**Location**: `internal/jobs/webhook_worker.go` (lines 554-568)

**Changes**:
1. AI analysis failures: Log error, continue processing
2. AI response generation failures: Log error, return success (don't requeue webhook)

## Before vs After

### Before (BROKEN):
```
1 Facebook comment + AI failure = 3 retries
→ 3 database records
→ 3 WebSocket broadcasts  
→ 3x unread count increment
→ Frontend shows 3 duplicate messages
```

### After (FIXED):
```
1 Facebook comment + AI failure = 1 database record (no retry)
→ 1 database record
→ 1 WebSocket broadcast
→ 1x unread count increment
→ Frontend shows 1 message
→ AI failure logged but doesn't affect webhook
```

## Impact

### Production Benefits:
- ✅ **No duplicate messages** in database or UI
- ✅ **Accurate unread counts**
- ✅ **AI failures don't block webhook processing**
- ✅ **Webhooks processed successfully even when AI quota exceeded**
- ✅ **Improved reliability** during high traffic or API quota limits

### Edge Cases Handled:
- AI quota exceeded
- AI service timeout
- AI service downtime
- Network issues with AI API
- Retry logic triggered for any reason

## Testing

### Test Scenario 1: AI Quota Exceeded
```bash
# Simulate webhook with AI quota exceeded
./test_webhooks/test_webhook.sh comment "Test message"

# Expected behavior:
✅ Message inserted to DB once
✅ WebSocket broadcast sent once
✅ Unread count incremented once
❌ AI fails (logged, not blocking)
✅ Webhook marked as successful (no retry)
```

### Test Scenario 2: Webhook Retry
```bash
# Simulate the same webhook being sent twice
./test_webhooks/test_webhook.sh comment "Duplicate test"
# Wait 1 second
./test_webhooks/test_webhook.sh comment "Duplicate test"

# Expected behavior:
✅ First webhook: Message inserted
✅ Second webhook: Idempotency check detects duplicate
⚠️ Second webhook: Skipped (logged)
✅ Result: Only 1 message in DB
```

## Code Changes Summary

**File**: `internal/jobs/webhook_worker.go`

**Changes**:
1. Added idempotency check (lines 318-334)
2. Modified AI analysis error handling (line 443-447)
3. Modified AI response generation error handling (lines 554-568)

**Lines Modified**: ~30 lines
**Impact**: High (fixes critical production bug)
**Breaking Changes**: None
**Database Changes**: None (uses existing `platform_message_id` field)

## Monitoring

### Success Indicators:
```
✅ Webhook processed successfully
⚠️ [WORKER] Message already processed (idempotency)
🔴 [WORKER] Failed to generate AI response: ...
   → Webhook processing SUCCESSFUL (message saved)
   → AI failure will NOT cause webhook retry
```

### Failure Indicators (should not appear):
```
❌ 🔄 [QUEUE] Requeued webhook (after AI failure)
❌ Multiple INSERT statements for same platform_message_id
❌ Unread count incremented multiple times for same message
```

## Related Issues

- Unread count WebSocket broadcast: ✅ Fixed (separate PR)
- Real-time sync for offline users: ✅ Implemented
- Message deduplication on frontend: ✅ Using message_id

## Version

- **Fix Date**: December 16, 2025
- **Backend Version**: v2.20.0
- **Status**: ✅ Deployed and Running

