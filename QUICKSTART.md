# Quick Start Guide - Digital Artisan API

Get the API running in 5 minutes! 🚀

## Prerequisites

- Go 1.21+
- Docker & Docker Compose
- curl (for testing)

## Step-by-Step Setup

### 1. Navigate to Project
```bash
cd /Users/maxbookpro/workspace/project/appzap-project-premium/auto-brand-api
```

### 2. Start Infrastructure
```bash
docker-compose up -d
```
This starts PostgreSQL and Redis containers.

### 3. Configure Environment
```bash
cp .env.example .env
```

The default `.env` works for local development! Just ensure these are set:
```env
DATABASE_URL=postgresql://autobrand:autobrand123@localhost:5432/autobrand_db?sslmode=disable
JWT_SECRET=your-super-secret-jwt-key-change-this-in-production
REDIS_URL=redis://localhost:6380/0
```

### 4. Install Dependencies
```bash
go mod download
```

### 5. Build & Run
```bash
go run cmd/server/main.go
```

**Expected Output:**
```
✅ Database connection established
🔄 Running database migrations...
✅ Database migrations completed
✅ Redis connection established
✅ S3 service initialized
🚀 Server starting on port 8080
📝 Environment: development
🌐 Health check: http://localhost:8080/health
📚 API Base: http://localhost:8080/api/v1
```

### 6. Test It Works
```bash
curl http://localhost:8080/health
```

**Expected Response:**
```json
{
  "status": "healthy",
  "database": "connected",
  "service": "Digital Artisan API"
}
```

## Quick API Test

### Test Authentication Flow

```bash
# 1. Request OTP
curl -X POST http://localhost:8080/api/v1/auth/request-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890"}'

# 2. Check server logs for OTP code
# Look for: "📱 [SMS] Sending OTP to +1234567890: 123456"

# 3. Verify OTP (replace with actual code from logs)
curl -X POST http://localhost:8080/api/v1/auth/verify-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890", "code": "123456"}'

# Save the access_token from response
```

### Test Creating a Brand

```bash
TOKEN="your_access_token_here"

curl -X POST http://localhost:8080/api/v1/brands \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "My First Brand", "industry": "Technology", "tone": "Professional"}'
```

### Test Creating a Post

```bash
curl -X POST http://localhost:8080/api/v1/posts \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "brand_id": "brand_id_from_previous_step",
    "scheduled_time": "2025-12-01T10:00:00Z",
    "caption": "My first post!",
    "platform_target": "facebook"
  }'
```

## What's Available?

✅ **25 API Endpoints** across 6 categories:
- Authentication (OTP + JWT)
- Brand Management (CRUD)
- Asset Upload (S3)
- Post Management (Workflow)
- Social Connections (OAuth structure)
- Payments (Phajay integration)

## Folder Structure

```
auto-brand-api/
├── cmd/server/main.go          # Start here
├── internal/                    # Application code
│   ├── handlers/               # API endpoints
│   ├── models/                 # Database models
│   ├── services/               # Business logic
│   └── middleware/             # Auth middleware
├── docker-compose.yml          # Infrastructure
├── .env                        # Configuration
└── API_DOCUMENTATION.md        # Full API docs
```

## Troubleshooting

### Port Already in Use
```bash
# Kill process on port 8080
lsof -ti:8080 | xargs kill -9

# Or use different port in .env
SERVER_PORT=8081
```

### Docker Containers Not Running
```bash
docker-compose ps
docker-compose logs
```

### Database Connection Failed
```bash
# Check Postgres is running
docker exec -it autobrand-postgres psql -U autobrand -d autobrand_db
```

## Next Steps

1. **Read Full Docs:** [API_DOCUMENTATION.md](./API_DOCUMENTATION.md)
2. **Review Implementation:** [IMPLEMENTATION_SUMMARY.md](./IMPLEMENTATION_SUMMARY.md)
3. **Configure S3:** Add AWS credentials to `.env` for asset uploads
4. **Setup SMS:** Add SMS provider credentials for real OTP delivery
5. **Deploy:** Follow README deployment section

## Development Tips

### Hot Reload
```bash
# Install Air
go install github.com/air-verse/air@latest

# Run with auto-reload
air
```

### View Database
```bash
docker exec -it autobrand-postgres psql -U autobrand -d autobrand_db

# List tables
\dt

# View brand data
SELECT * FROM brand_profiles;
```

### Check Redis
```bash
docker exec -it autobrand-redis redis-cli

# List OTP keys
KEYS otp:*

# Get OTP value
GET otp:+1234567890
```

## Need Help?

- **API Reference:** [API_DOCUMENTATION.md](./API_DOCUMENTATION.md)
- **Full README:** [README.md](./README.md)
- **Project Status:** [IMPLEMENTATION_SUMMARY.md](./IMPLEMENTATION_SUMMARY.md)

---

**You're all set! 🎉**

The API is now running and ready to accept requests. Start building your client app!


