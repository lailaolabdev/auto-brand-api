# ✅ AI Setup Simplified!

## What Changed?

Your project has been updated from the **complex Vertex AI** approach to the **simple Gemini API** approach.

### Before (Complex ❌)
```env
# Required:
GCP_PROJECT_ID=your-gcp-project-id
GOOGLE_APPLICATION_CREDENTIALS=/path/to/service-account.json

# Had to:
- Create GCP project
- Enable Vertex AI API
- Create service account
- Download JSON key file
- Set up Application Default Credentials
```

### After (Simple ✅)
```env
# Just one line:
GEMINI_API_KEY=AIzaSyXXXXXXXXXXXXXXXXXXXXXXXXX

# Get it from:
# https://makersuite.google.com/app/apikey
```

## Benefits

| Feature | Vertex AI (Old) | Gemini API (New) |
|---------|----------------|------------------|
| Setup Time | 30+ minutes | 2 minutes |
| Complexity | High | Low |
| Requirements | GCP account, service account, ADC | Just API key |
| Cost | Requires GCP billing | Free tier available |
| Perfect for | Production/Enterprise | Development & Small projects |

## How to Enable AI Features

### Step 1: Get Your Free API Key

1. Visit [Google AI Studio](https://makersuite.google.com/app/apikey)
2. Sign in with your Google account
3. Click **"Create API Key"**
4. Copy the key (starts with `AIzaSy...`)

### Step 2: Add to Your .env File

```bash
# Open or create .env in project root
nano .env

# Add this line (replace with your actual key):
GEMINI_API_KEY=AIzaSyXXXXXXXXXXXXXXXXXXXXXXXXX
```

### Step 3: Restart the Server

If your server is already running with Air:
- Press **Ctrl+C** to stop
- Run `./dev.sh` or `air` again

You should see:
```
✅ AI service initialized with Gemini API
```

## What AI Features Are Now Available?

### 1. Automatic Content Generation
The AI job runs daily at 2 AM to generate social media content:
- Captions tailored to your brand tone
- Image descriptions for AI image generation
- Relevant hashtags
- Platform selection (Facebook, Instagram, TikTok)

### 2. Manual Generation (API Endpoints)
```bash
# Trigger AI generation manually
curl -X POST http://localhost:8080/api/v1/admin/jobs/ai-generation/run \
  -H "Authorization: Bearer YOUR_TOKEN"
```

### 3. Post Regeneration
```bash
# Regenerate content for a specific post
curl -X POST http://localhost:8080/api/v1/posts/POST_ID/regenerate \
  -H "Authorization: Bearer YOUR_TOKEN"
```

## Files Changed

✅ `internal/config/config.go` - Uses GEMINI_API_KEY
✅ `internal/services/ai_service.go` - Simplified client
✅ `cmd/server/main.go` - Updated initialization
✅ `go.mod` - Added google/generative-ai-go package
✅ `DEV_SETUP.md` - Updated documentation
✅ `PHASE3_COMPLETE.md` - Updated requirements
✅ `PHASE3_JOBS_DOCUMENTATION.md` - Updated env vars

## Testing AI Features

### 1. Check Server Logs
When server starts, look for:
```
✅ AI service initialized with Gemini API
```

If you see:
```
⚠️ GEMINI_API_KEY not configured. AI generation will not work.
```
Then add your API key to `.env`

### 2. Test Content Generation
```bash
# 1. Get authenticated (request OTP, verify)
# 2. Create a brand
# 3. Trigger AI generation job

curl -X POST http://localhost:8080/api/v1/admin/jobs/ai-generation/run \
  -H "Authorization: Bearer YOUR_TOKEN"
```

Check server logs for:
```
✨ [AI] Generated content for brand: YourBrand (platform: instagram)
```

## Troubleshooting

### "AI service not configured"
**Solution:** Add `GEMINI_API_KEY` to your `.env` file

### "Invalid API key"
**Solution:** 
1. Check the key is copied correctly (no extra spaces)
2. Verify the key is active in [Google AI Studio](https://makersuite.google.com/app/apikey)
3. Make sure it starts with `AIzaSy`

### "Quota exceeded"
**Solution:**
- Free tier: 60 requests/minute
- If you hit the limit, wait a minute or upgrade to paid tier

### Server shows warning but doesn't crash
This is **normal**! The AI service is optional. All other features (auth, brands, posts, payments) work without it.

## Cost & Limits

### Free Tier (Gemini API)
- ✅ **60 requests per minute**
- ✅ **1,500 requests per day**
- ✅ Perfect for development and testing
- ✅ No credit card required

### Paid Tier
If you need more:
- See [Gemini API Pricing](https://ai.google.dev/pricing)
- Much cheaper than you think!

## Migration Complete! 🎉

Your API now uses the simpler, faster, easier Gemini API approach. 

- ✅ Less complex setup
- ✅ Faster to get started
- ✅ Free tier available
- ✅ Same powerful AI features
- ✅ Can upgrade to Vertex AI later if needed

## Need Help?

- **Gemini API Docs:** https://ai.google.dev/docs
- **Get API Key:** https://makersuite.google.com/app/apikey
- **Pricing:** https://ai.google.dev/pricing

---

**Ready to test?** Get your API key and add it to `.env` now! 🚀

