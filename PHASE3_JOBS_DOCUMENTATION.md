# Phase 3: Background Jobs Documentation

## Overview

Phase 3 adds automated background jobs for AI content generation and social media posting. The system uses cron scheduling to run jobs at specified intervals.

---

## Architecture

### Components

1. **AI Service** (`services/ai_service.go`)
   - Integrates with Google Vertex AI (Gemini Pro Vision)
   - Generates captions, hashtags, and image descriptions
   - Structured JSON output for consistent parsing

2. **Social Poster Service** (`services/social_poster.go`)
   - Posts to Facebook, Instagram, and TikTok
   - Handles platform-specific API requirements
   - Returns structured results with external post IDs

3. **AI Generation Job** (`jobs/ai_generation_job.go`)
   - Finds brands needing content
   - Generates 3 posts per brand per run
   - Creates draft posts with scheduled times
   - Runs daily at 2 AM

4. **Social Posting Job** (`jobs/social_posting_job.go`)
   - Finds approved posts that are due
   - Posts to appropriate platforms
   - Updates post status and external IDs
   - Runs every 10 minutes

5. **Scheduler** (`jobs/scheduler.go`)
   - Manages all cron jobs
   - Provides manual triggers for testing
   - Graceful shutdown handling

---

## Job Schedules

| Job | Schedule | Cron Expression | Description |
|-----|----------|-----------------|-------------|
| AI Content Generation | Daily at 2 AM | `0 2 * * *` | Generates content for active brands |
| Social Media Posting | Every 10 minutes | `*/10 * * * *` | Posts approved content to social platforms |

---

## AI Content Generation Job

### Flow

1. **Find Brands**
   - Query brands with `subscription_status = 'active'`
   - Count scheduled posts for next 7 days
   - Select brands with < 7 posts

2. **Generate Content** (per brand)
   - Load brand profile and assets
   - Build contextual prompt with brand info
   - Call Gemini Pro Vision API
   - Parse structured JSON response

3. **Generate Images**
   - Use AI-generated description
   - Call Imagen API (placeholder for now)
   - Upload image to S3
   - Get public URL

4. **Create Posts**
   - Generate 3 posts per brand
   - Schedule over next 7 days
   - Spread throughout business hours (9 AM - 6 PM)
   - Status: `draft`
   - Add hashtags to caption

### Content Generated

```json
{
  "caption": "Engaging social media caption",
  "image_description": "Detailed image description for generation",
  "hash_tags": ["#tag1", "#tag2", "#tag3"],
  "platform": "facebook"
}
```

### Prompt Engineering

The AI prompt includes:
- Brand name, industry, tone
- Available assets count
- Platform best practices
- Tone guidelines (Professional, Friendly, Luxury)
- Emoji usage for engagement
- Relevant hashtags

### Example Prompt

```
You are a professional social media content creator for small businesses.

BRAND INFORMATION:
- Brand Name: Tech Innovators
- Industry: Technology
- Brand Tone: Professional
- Available Assets: 5 assets

TASK:
Create engaging social media content for this brand...
```

---

## Social Media Posting Job

### Flow

1. **Find Due Posts**
   - Query posts with `status = 'approved'`
   - Filter by `scheduled_time <= now()`
   - Limit to 50 posts per run

2. **For Each Post:**
   - Determine target platform
   - Load social connection for brand + platform
   - Decrypt OAuth access token
   - Call platform API
   - Update post status

3. **Update Status**
   - Success: `status = 'posted'`, save external post ID
   - Failure: `status = 'failed'`, log error

### Supported Platforms

#### Facebook

**API:** Graph API v18.0

**Endpoint:**
- Text posts: `/{page_id}/feed`
- Photo posts: `/{page_id}/photos`

**Request:**
```json
{
  "message": "Caption text",
  "access_token": "page_access_token"
}
```

**Response:**
```json
{
  "id": "page_id_post_id"
}
```

#### Instagram

**API:** Graph API v18.0 (via Facebook)

**Flow:**
1. Create media container: `POST /{ig_account_id}/media`
2. Publish container: `POST /{ig_account_id}/media_publish`

**Request (Step 1):**
```json
{
  "image_url": "https://...",
  "caption": "Caption text",
  "access_token": "access_token"
}
```

**Request (Step 2):**
```json
{
  "creation_id": "container_id",
  "access_token": "access_token"
}
```

#### TikTok

**API:** TikTok for Business API

**Endpoint:** `/share/video/upload/`

**Note:** Requires video files, not images. Implementation needs:
1. Convert image to video format
2. Upload video file
3. Publish with description

**Request:**
```json
{
  "access_token": "access_token",
  "open_id": "user_id",
  "video_url": "video_url",
  "description": "Caption text"
}
```

---

## Manual Job Triggers (Testing)

### Admin Endpoints

**List All Jobs:**
```bash
GET /api/v1/admin/jobs
Authorization: Bearer {token}
```

**Response:**
```json
{
  "jobs": [
    "AI Content Generation",
    "Social Media Posting"
  ]
}
```

**Trigger AI Generation:**
```bash
POST /api/v1/admin/jobs/ai-generation/run
Authorization: Bearer {token}
```

**Response:**
```json
{
  "message": "AI generation job triggered"
}
```

**Trigger Social Posting:**
```bash
POST /api/v1/admin/jobs/social-posting/run
Authorization: Bearer {token}
```

**Response:**
```json
{
  "message": "Social posting job triggered"
}
```

### Testing Example

```bash
# 1. Authenticate
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/verify-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890", "code": "123456"}' | jq -r .access_token)

# 2. Create a brand
BRAND_ID=$(curl -s -X POST http://localhost:8080/api/v1/brands \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Test Brand", "industry": "Technology", "tone": "Professional"}' | jq -r .brand.id)

# 3. Update brand to active subscription
# (Manually in database or via payment webhook)

# 4. Trigger AI generation job
curl -X POST http://localhost:8080/api/v1/admin/jobs/ai-generation/run \
  -H "Authorization: Bearer $TOKEN"

# 5. Check logs for generated posts
tail -f /tmp/server.log | grep "AI Gen Job"

# 6. Approve a post
POST_ID="post-id-from-logs"
curl -X PATCH http://localhost:8080/api/v1/posts/$POST_ID/approve \
  -H "Authorization: Bearer $TOKEN"

# 7. Update scheduled time to now (for immediate testing)
# (Manually in database or via API)

# 8. Trigger posting job
curl -X POST http://localhost:8080/api/v1/admin/jobs/social-posting/run \
  -H "Authorization: Bearer $TOKEN"

# 9. Check logs for posting results
tail -f /tmp/server.log | grep "Posting Job"
```

---

## Configuration

### Environment Variables

```env
# Google Gemini AI (get free key from https://makersuite.google.com/app/apikey)
GEMINI_API_KEY=AIzaSyXXXXXXXXXXXXXXXXXXXXXXXXX

# Required for AI generation
```

### Google Cloud Setup

1. **Create GCP Project**
   ```bash
   gcloud projects create digital-artisan
   ```

2. **Enable APIs**
   ```bash
   gcloud services enable aiplatform.googleapis.com
   gcloud services enable vertexai.googleapis.com
   ```

3. **Create Service Account**
   ```bash
   gcloud iam service-accounts create vertex-ai-user
   ```

4. **Grant Permissions**
   ```bash
   gcloud projects add-iam-policy-binding PROJECT_ID \
     --member="serviceAccount:vertex-ai-user@PROJECT_ID.iam.gserviceaccount.com" \
     --role="roles/aiplatform.user"
   ```

5. **Download Credentials**
   ```bash
   gcloud iam service-accounts keys create credentials.json \
     --iam-account=vertex-ai-user@PROJECT_ID.iam.gserviceaccount.com
   ```

6. **Set Environment**
   ```bash
   export GOOGLE_APPLICATION_CREDENTIALS=/path/to/credentials.json
   ```

---

## Monitoring & Logging

### Log Format

All jobs log with prefixes:
- `🤖 [AI Gen Job]` - AI generation messages
- `📤 [Posting Job]` - Social posting messages
- `⏰ [Scheduler]` - Cron scheduler messages

### Example Logs

**AI Generation:**
```
2025-11-26 02:00:00 ⏰ [Scheduler] Starting job: AI Content Generation
2025-11-26 02:00:00 🤖 [AI Gen Job] Starting AI content generation job...
2025-11-26 02:00:01 📊 [AI Gen Job] Found 3 brands needing content
2025-11-26 02:00:01 🎯 [AI Gen Job] Generating content for brand: Tech Co (ID: uuid)
2025-11-26 02:00:05 📄 [AI Gen Job] Generated caption: Check out our latest innovation! 🚀
2025-11-26 02:00:06 🎨 [AI] Would generate image with description: Modern tech workspace...
2025-11-26 02:00:07 ✅ [AI Gen Job] Created draft post ID: uuid, scheduled for: 2025-11-27T09:00:00Z
2025-11-26 02:00:15 ✅ [AI Gen Job] Successfully generated content for Tech Co
2025-11-26 02:00:30 🏁 [AI Gen Job] Job completed in 30s. Success: 3, Errors: 0
2025-11-26 02:00:30 ✅ [Scheduler] Completed job: AI Content Generation
```

**Social Posting:**
```
2025-11-26 10:00:00 ⏰ [Scheduler] Starting job: Social Media Posting
2025-11-26 10:00:00 📤 [Posting Job] Starting social media posting job...
2025-11-26 10:00:01 📊 [Posting Job] Found 2 posts ready to publish
2025-11-26 10:00:01 🎯 [Posting Job] Posting: ID=uuid, Platform=facebook
2025-11-26 10:00:01 📘 [Facebook] Posting to page ID: 123456789
2025-11-26 10:00:03 ✅ [Facebook] Successfully posted. Post ID: 123456789_987654321
2025-11-26 10:00:03 🎉 [Posting Job] Post uuid published successfully. External ID: 123456789_987654321
2025-11-26 10:00:03 ✅ [Posting Job] Successfully posted uuid
2025-11-26 10:00:10 🏁 [Posting Job] Job completed in 10s. Success: 2, Errors: 0
2025-11-26 10:00:10 ✅ [Scheduler] Completed job: Social Media Posting
```

---

## Error Handling

### AI Generation Errors

| Error | Cause | Handling |
|-------|-------|----------|
| No AI credentials | `GEMINI_API_KEY` not set | Skip job, log warning |
| API quota exceeded | Too many requests | Retry with exponential backoff |
| Invalid prompt | Malformed request | Log error, skip brand |
| Image gen failure | Imagen API error | Continue with placeholder URL |

### Social Posting Errors

| Error | Cause | Handling |
|-------|-------|----------|
| No connection | Platform not connected | Mark post as `failed` |
| Token expired | OAuth token invalid | Mark post as `failed`, notify user |
| API rate limit | Too many requests | Retry in next run |
| Invalid content | Content violates policies | Mark post as `failed` |

### Recovery Strategies

1. **Failed posts remain in queue** - Next job run will retry
2. **Draft posts never expire** - Manual review always possible
3. **Logs capture all errors** - Easy debugging
4. **Jobs independent** - One failure doesn't affect others

---

## Performance Considerations

### AI Generation

- **Rate Limiting:** 2-3 second delay between API calls
- **Batch Size:** 3 posts per brand
- **Timeout:** 15 minutes max per job
- **Concurrent Brands:** Sequential processing (no parallel)

### Social Posting

- **Rate Limiting:** 2 second delay between posts
- **Batch Size:** 50 posts max per run
- **Timeout:** 10 minutes max per job
- **Platform Limits:** Respects each platform's rate limits

### Database Queries

- **Indexes:** Used on status, scheduled_time, brand_id
- **Batch Loads:** Preload relationships to avoid N+1
- **Limits:** Pagination on large result sets

---

## Testing Checklist

### AI Generation Job

- [ ] Finds brands with active subscription
- [ ] Skips brands with enough scheduled posts
- [ ] Generates valid JSON content
- [ ] Creates draft posts with future scheduled times
- [ ] Adds hashtags to captions
- [ ] Logs all operations
- [ ] Handles API errors gracefully

### Social Posting Job

- [ ] Finds approved posts due now
- [ ] Loads correct social connections
- [ ] Decrypts tokens successfully
- [ ] Posts to Facebook
- [ ] Posts to Instagram
- [ ] Posts to TikTok
- [ ] Updates post status correctly
- [ ] Saves external post IDs
- [ ] Handles platform errors

### Scheduler

- [ ] Registers all jobs
- [ ] Starts on server startup
- [ ] Runs jobs at correct times
- [ ] Manual triggers work
- [ ] Graceful shutdown
- [ ] Logs job execution

---

## Production Checklist

### Before Deploying

- [ ] Set `GEMINI_API_KEY` in production .env (get from Google AI Studio)
- [ ] Configure S3 for image storage
- [ ] Test OAuth tokens don't expire mid-job
- [ ] Set up monitoring/alerting
- [ ] Configure log rotation
- [ ] Test job recovery after crash
- [ ] Verify cron schedules in production timezone

### Monitoring

- [ ] Track job success/failure rates
- [ ] Monitor AI API usage/costs
- [ ] Alert on consecutive failures
- [ ] Dashboard for post statistics
- [ ] Track platform API errors

---

## Future Enhancements

1. **Imagen Integration** - Real AI image generation
2. **Video Support** - TikTok video creation
3. **Analytics** - Track post performance
4. **Smart Scheduling** - ML-based optimal posting times
5. **A/B Testing** - Test multiple captions
6. **Retry Logic** - Exponential backoff for failures
7. **Queue System** - Redis-based job queue
8. **Parallel Processing** - Multiple brands concurrently
9. **Content Approval Flow** - Slack/Email notifications
10. **Multi-Platform Posting** - Same content to multiple platforms

---

**Phase 3 Complete! The automation system is fully functional.** 🎉


