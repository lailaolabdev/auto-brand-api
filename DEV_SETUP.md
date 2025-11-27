# Development Setup - Auto-Restart & Debug Logs

This guide shows you how to run the project with:
- ✅ Full debug logging visible
- ✅ Auto-restart on code changes (hot reload)
- ✅ Fast development workflow

## Quick Setup (2 minutes)

### Step 1: Install Air (Hot Reload Tool)

```bash
go install github.com/air-verse/air@latest
```

Make sure `$GOPATH/bin` is in your PATH. Add this to your `~/.zshrc` or `~/.bashrc`:

```bash
export PATH=$PATH:$(go env GOPATH)/bin
```

Then reload your shell:

```bash
source ~/.zshrc  # or source ~/.bashrc
```

### Step 2: Create Environment File

Create a `.env` file in the project root:

```bash
cat > .env << 'EOF'
# Server Configuration
SERVER_PORT=8080
ENV=development

# Database Configuration
DATABASE_URL=postgresql://autobrand:autobrand123@localhost:5432/autobrand_db?sslmode=disable

# Redis Configuration
REDIS_URL=redis://localhost:6380/0

# JWT Configuration
JWT_SECRET=dev-secret-key-change-in-production
JWT_EXPIRY=24h
REFRESH_EXPIRY=168h

# AWS S3 Configuration (optional - can be empty for local dev)
S3_ACCESS_KEY=
S3_SECRET_KEY=
S3_BUCKET=
S3_REGION=us-east-1

# SMS Service Configuration (optional - logs to console if empty)
SMS_API_KEY=

# Google Gemini AI Configuration (optional - can be empty for local dev)
# Get your free API key from: https://makersuite.google.com/app/apikey
GEMINI_API_KEY=

# Security Configuration (production-ready defaults)
OTP_LENGTH=6
OTP_EXPIRY_MINUTES=5
OTP_MAX_ATTEMPTS=3
OTP_RATE_LIMIT_COUNT=5
OTP_RATE_LIMIT_HOURS=1
ENABLE_RATE_LIMITING=true

# Phajay Payment Configuration (optional - can be empty for local dev)
PHAJAY_API_KEY=
PHAJAY_API_SECRET=
PHAJAY_WEBHOOK_SECRET=
EOF
```

### Step 3: Start Infrastructure

```bash
docker-compose up -d
```

This starts PostgreSQL and Redis in the background.

### Step 4: Run with Auto-Restart

```bash
air
```

That's it! 🎉

## Optional: Enable AI Features

To enable AI content generation, you'll need a free Gemini API key:

### Get Your Gemini API Key (Free)

1. Go to [Google AI Studio](https://makersuite.google.com/app/apikey)
2. Sign in with your Google account
3. Click "Create API Key"
4. Copy the key

### Add to .env

```bash
# Open .env and add your key
GEMINI_API_KEY=AIzaSyXXXXXXXXXXXXXXXXXXXXXXXXX
```

### Restart Server

If the server is running, stop it (Ctrl+C) and run `air` again. You should see:

```
✅ AI service initialized with Gemini API
```

Now AI features will work! 🎉

## What You'll See

When you run `air`, you'll see:

```
  __    _   ___  
 / /\  | | | |_) 
/_/--\ |_| |_| \_ , built with Go

watching .
!exclude tmp
building...
✅ Database connection established
🔄 Running database migrations...
✅ Database migrations completed
✅ Redis connection established
⚠️  S3 initialization failed: missing credentials (optional)
✅ AI service initialization skipped
🚀 Server starting on port 8080
📝 Environment: development
🌐 Health check: http://localhost:8080/health
📚 API Base: http://localhost:8080/api/v1
[2025-11-27 10:30:00] 200 - GET /health (1.2ms)
```

## Development Workflow

### Edit Code
Just save any `.go` file, and Air will:
1. Detect the change
2. Rebuild the project
3. Restart the server
4. Show all logs in real-time

Example:
```
watching .
building...
✅ Build finished successfully
🚀 Server restarting...
```

### View Debug Logs

All requests are logged:
```
[2025-11-27 10:30:15] 200 - POST /api/v1/auth/request-otp (45ms)
📱 [SMS] Sending OTP to +1234567890: 123456
[2025-11-27 10:30:20] 200 - POST /api/v1/auth/verify-otp (12ms)
[2025-11-27 10:30:25] 201 - POST /api/v1/brands (23ms)
```

### Stop Server

Press `Ctrl+C` to stop the server gracefully.

## Testing the API

### Test Health Check
```bash
curl http://localhost:8080/health
```

### Test Authentication
```bash
# Request OTP
curl -X POST http://localhost:8080/api/v1/auth/request-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890"}'

# Check the terminal for the OTP code (look for: 📱 [SMS] Sending OTP...)
# Then verify with:
curl -X POST http://localhost:8080/api/v1/auth/verify-otp \
  -H "Content-Type: application/json" \
  -d '{"phone_number": "+1234567890", "code": "123456"}'
```

### Test Creating a Brand
```bash
# Replace TOKEN with your access token from the verify-otp response
TOKEN="your_access_token_here"

curl -X POST http://localhost:8080/api/v1/brands \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Test Brand",
    "industry": "Technology",
    "tone": "Professional"
  }'
```

## Configuration

### Air Configuration

The `.air.toml` file is already configured with:
- Auto-rebuild on `.go` file changes
- Excludes test files and tmp directory
- Fast rebuild with 1 second delay
- Color-coded output

### Customize Behavior

Edit `.air.toml` to change:
- `delay`: Time to wait before rebuilding (default: 1000ms)
- `exclude_dir`: Directories to ignore
- `include_ext`: File extensions to watch

## Troubleshooting

### Air command not found
```bash
# Check if air is installed
which air

# If not found, install it:
go install github.com/air-verse/air@latest

# Add Go bin to PATH:
export PATH=$PATH:$(go env GOPATH)/bin
```

### Port already in use
```bash
# Kill process on port 8080
lsof -ti:8080 | xargs kill -9

# Or change port in .env
SERVER_PORT=8081
```

### Database connection failed
```bash
# Check if containers are running
docker-compose ps

# Restart containers if needed
docker-compose restart

# View container logs
docker-compose logs postgres
```

### Build errors
Air will show build errors in the terminal and in `build-errors.log`:
```bash
# View build error log
cat build-errors.log
```

## Alternative: Run Without Air

If you prefer to run without auto-restart:

```bash
# Standard Go run
go run cmd/server/main.go

# Or build and run
go build -o bin/server cmd/server/main.go
./bin/server
```

## Production vs Development

### Development (current setup)
- Full debug logs
- Auto-restart on changes
- Detailed error messages
- `ENV=development` in `.env`

### Production (when deploying)
- Set `ENV=production`
- Use compiled binary
- Configure proper logging
- Set real credentials

## Next Steps

1. ✅ Server is running with auto-restart
2. ✅ Debug logs are visible
3. 📖 Read [API_DOCUMENTATION.md](./API_DOCUMENTATION.md) for all endpoints
4. 🧪 Test the API with the examples above
5. 🚀 Start building your features!

## Quick Reference

| Command | Description |
|---------|-------------|
| `air` | Run with auto-restart |
| `go run cmd/server/main.go` | Run without auto-restart |
| `docker-compose up -d` | Start infrastructure |
| `docker-compose down` | Stop infrastructure |
| `docker-compose logs -f` | View container logs |
| `curl http://localhost:8080/health` | Check API health |

---

**Happy coding! 🎉**

The server will now auto-restart whenever you save code changes, and all debug logs will be visible in your terminal.

