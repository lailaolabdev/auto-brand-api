#!/bin/bash
# Development setup and run script

set -e

echo "🚀 Digital Artisan API - Development Setup"
echo ""

# Colors for output
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check if air is installed
if ! command -v air &> /dev/null; then
    echo -e "${YELLOW}⚠️  Air not found. Installing...${NC}"
    go install github.com/air-verse/air@latest
    echo -e "${GREEN}✅ Air installed${NC}"
fi

# Check if .env exists
if [ ! -f .env ]; then
    echo -e "${YELLOW}⚠️  .env file not found. Creating from template...${NC}"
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
    echo -e "${GREEN}✅ .env file created${NC}"
fi

# Check if Docker containers are running
echo ""
echo "🐳 Checking Docker containers..."
if ! docker ps | grep -q autobrand-postgres; then
    echo -e "${YELLOW}⚠️  Starting Docker containers...${NC}"
    docker compose up -d
    echo "⏳ Waiting for services to be ready..."
    sleep 5
else
    echo -e "${GREEN}✅ Docker containers running${NC}"
fi

# Download dependencies
echo ""
echo "📦 Checking Go dependencies..."
go mod download
echo -e "${GREEN}✅ Dependencies ready${NC}"

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "${GREEN}✨ Starting development server with Air...${NC}"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "📝 Server will auto-restart when you edit code"
echo "🔍 All debug logs will be visible below"
echo "🛑 Press Ctrl+C to stop"
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

# Run with air
air

