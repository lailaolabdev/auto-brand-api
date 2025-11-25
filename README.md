# Digital Artisan - AutoBrand API

Backend API server for the Digital Artisan mobile application. A professional platform for small business owners to automate their branded social media presence.

## 🏗️ Architecture

**Stack:**
- **Language:** Go 1.21+
- **Web Framework:** Fiber v2
- **Database:** PostgreSQL 15 (via GORM)
- **Cache:** Redis 7
- **Cloud Storage:** AWS S3
- **AI Services:** Google Vertex AI (Gemini Pro Vision, Imagen)
- **Payment:** Phajay Gateway

## 📁 Project Structure

```
auto-brand-api/
├── cmd/
│   └── server/
│       └── main.go              # Application entry point
├── internal/
│   ├── models/                  # GORM database models
│   │   ├── user.go
│   │   ├── brand_profile.go
│   │   ├── brand_asset.go
│   │   ├── social_connection.go
│   │   ├── post.go
│   │   └── payment_tx.go
│   ├── handlers/                # HTTP request handlers (Phase 2)
│   ├── services/                # Business logic (Phase 2)
│   ├── middleware/              # Auth, CORS, etc. (Phase 2)
│   ├── config/                  # Configuration loader
│   │   └── config.go
│   └── database/                # Database connection
│       └── database.go
├── pkg/                         # Shared utilities
├── docker-compose.yml           # Postgres + Redis containers
├── Dockerfile                   # API server container
├── .env.example                 # Environment variables template
├── go.mod
├── go.sum
└── README.md
```

## 🗃️ Database Schema

### 6 Core Models:

1. **User** - Phone-based authentication
2. **BrandProfile** - Brand details + subscription status
3. **BrandAsset** - Logos and product images (S3 references)
4. **SocialConnection** - OAuth tokens for Facebook/TikTok (encrypted)
5. **Post** - Scheduled content with AI-generated images
6. **PaymentTx** - Phajay payment transaction records

### Entity Relationships:
- User → BrandProfiles (1:N)
- BrandProfile → BrandAssets (1:N)
- BrandProfile → SocialConnections (1:N)
- BrandProfile → Posts (1:N)
- BrandProfile → PaymentTxs (1:N)

## 🚀 Getting Started

### Prerequisites

- Go 1.21 or higher
- Docker & Docker Compose
- Make (optional)

### 1. Clone the Repository

```bash
git clone <repository-url>
cd auto-brand-api
```

### 2. Setup Environment Variables

```bash
cp .env.example .env
```

Edit `.env` and update the following required fields:
- `JWT_SECRET` - Generate a strong secret key
- `DATABASE_URL` - Use default for local Docker setup
- Other fields can be configured later for specific features

### 3. Start Database Services

```bash
docker-compose up -d
```

This will start:
- PostgreSQL on port `5432`
- Redis on port `6379`

Verify containers are running:
```bash
docker-compose ps
```

### 4. Install Dependencies

```bash
go mod download
```

### 5. Run the Application

```bash
go run cmd/server/main.go
```

The server will:
- ✅ Load configuration from `.env`
- ✅ Connect to PostgreSQL
- ✅ Run database migrations (auto-create tables)
- ✅ Start Fiber server on port `8080`

### 6. Test the Server

**Health Check:**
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

**API Version Check:**
```bash
curl http://localhost:8080/api/v1/
```

## 🐳 Docker Compose Services

### PostgreSQL
- **Container:** `autobrand-postgres`
- **Port:** 5432
- **User:** `autobrand`
- **Password:** `autobrand123`
- **Database:** `autobrand_db`

### Redis
- **Container:** `autobrand-redis`
- **Port:** 6379

### Useful Commands

```bash
# Start services
docker-compose up -d

# Stop services
docker-compose down

# View logs
docker-compose logs -f

# Stop and remove volumes (⚠️ deletes data)
docker-compose down -v

# Connect to Postgres
docker exec -it autobrand-postgres psql -U autobrand -d autobrand_db

# Connect to Redis
docker exec -it autobrand-redis redis-cli
```

## 🔧 Development

### Running with Hot Reload

Install Air for live reloading:
```bash
go install github.com/cosmtrek/air@latest
air
```

### Database Migrations

Migrations run automatically on startup via GORM's `AutoMigrate`. Schema changes are detected and applied.

To manually trigger:
```bash
# Just restart the server
go run cmd/server/main.go
```

### Build for Production

```bash
go build -o bin/server cmd/server/main.go
./bin/server
```

### Docker Build

```bash
docker build -t auto-brand-api:latest .
docker run -p 8080:8080 --env-file .env auto-brand-api:latest
```

## 📚 API Documentation

### Available Endpoints (Phase 2 - Complete)

| Category | Method | Endpoint | Description |
|----------|--------|----------|-------------|
| **Health** | GET | `/health` | Health check with database status |
| **Info** | GET | `/api/v1/` | API version info |
| **Auth** | POST | `/api/v1/auth/request-otp` | Send OTP to phone |
| **Auth** | POST | `/api/v1/auth/verify-otp` | Verify OTP & get JWT tokens |
| **Auth** | POST | `/api/v1/auth/refresh-token` | Refresh access token |
| **Brands** | GET | `/api/v1/brands` | List user's brands |
| **Brands** | POST | `/api/v1/brands` | Create new brand |
| **Brands** | GET | `/api/v1/brands/:id` | Get brand details |
| **Brands** | PUT | `/api/v1/brands/:id` | Update brand |
| **Brands** | DELETE | `/api/v1/brands/:id` | Delete brand |
| **Assets** | POST | `/api/v1/brands/:id/assets` | Upload brand asset |
| **Assets** | GET | `/api/v1/brands/:id/assets` | List brand assets |
| **Assets** | DELETE | `/api/v1/brands/:id/assets/:asset_id` | Delete asset |
| **Posts** | GET | `/api/v1/posts` | List posts (with filters) |
| **Posts** | POST | `/api/v1/posts` | Create new post |
| **Posts** | GET | `/api/v1/posts/:id` | Get post details |
| **Posts** | PUT | `/api/v1/posts/:id` | Update post |
| **Posts** | PATCH | `/api/v1/posts/:id/approve` | Approve post |
| **Posts** | POST | `/api/v1/posts/:id/regenerate` | Regenerate AI content |
| **Posts** | DELETE | `/api/v1/posts/:id` | Delete post |
| **Social** | GET | `/api/v1/brands/:id/social/:platform/connect` | Get OAuth URL |
| **Social** | POST | `/api/v1/brands/:id/social/:platform/callback` | OAuth callback |
| **Social** | GET | `/api/v1/brands/:id/social` | List connections |
| **Social** | DELETE | `/api/v1/brands/:id/social/:connection_id` | Disconnect |
| **Payment** | POST | `/api/v1/brands/:id/checkout` | Create payment session |
| **Payment** | GET | `/api/v1/brands/:id/subscription` | Get subscription status |
| **Webhooks** | POST | `/api/v1/webhooks/phajay` | Payment webhook (public) |
| **Admin** | GET | `/api/v1/admin/jobs` | List all cron jobs |
| **Admin** | POST | `/api/v1/admin/jobs/ai-generation/run` | Trigger AI generation |
| **Admin** | POST | `/api/v1/admin/jobs/social-posting/run` | Trigger social posting |

📖 **Full Documentation:** See [API_DOCUMENTATION.md](./API_DOCUMENTATION.md) for detailed request/response examples.

## 🔐 Environment Variables

See `.env.example` for all available configuration options.

**Required for startup:**
- `DATABASE_URL`
- `JWT_SECRET`

**Optional (for specific features):**
- S3 credentials (asset uploads)
- GCP credentials (AI generation)
- Phajay keys (payments)
- SMS API key (OTP)

## 🧪 Testing

```bash
# Run all tests
go test ./...

# Run with coverage
go test -cover ./...

# Run specific package
go test ./internal/models/
```

## 📝 Project Status

### ✅ Phase 1: Foundation (COMPLETE)
- [x] Project structure
- [x] Docker environment (Postgres + Redis)
- [x] GORM models with relationships
- [x] Database connection & migrations
- [x] Basic Fiber server
- [x] Health check endpoint
- [x] Configuration management

### ✅ Phase 2: Backend APIs (COMPLETE)
- [x] **Auth API** - Phone OTP with Redis + JWT authentication
- [x] **Brand API** - Full CRUD operations for brand management
- [x] **Asset Upload** - S3 integration for logos and product photos (10MB limit)
- [x] **Social Connect API** - OAuth flow structure for Facebook/TikTok
- [x] **Payment API** - Phajay integration with webhooks
- [x] **Posts API** - Complete workflow (create, update, approve, delete)
- [x] **JWT Middleware** - Protected routes with Bearer token authentication
- [x] **Token Encryption** - AES-GCM encryption for OAuth tokens

📄 **API Documentation:** See [API_DOCUMENTATION.md](./API_DOCUMENTATION.md) for complete endpoint documentation with examples.

### ✅ Phase 3: Background Jobs (COMPLETE)
- [x] **AI Service** - Google Vertex AI integration (Gemini Pro Vision)
- [x] **Content Generation** - Automated caption, hashtag, and image description generation
- [x] **Image Generation** - Imagen API integration structure (placeholder for now)
- [x] **Social Poster** - Facebook, Instagram, and TikTok posting services
- [x] **AI Generation Job** - Runs daily at 2 AM, generates content for active brands
- [x] **Social Posting Job** - Runs every 10 minutes, posts approved content
- [x] **Cron Scheduler** - Robust job scheduling with manual triggers
- [x] **Admin Endpoints** - Manual job triggers for testing

🤖 **Jobs Documentation:** See [PHASE3_JOBS_DOCUMENTATION.md](./PHASE3_JOBS_DOCUMENTATION.md) for complete background jobs documentation.

## 🤝 Contributing

1. Create a feature branch
2. Make your changes
3. Run tests
4. Submit a pull request

## 📄 License

Proprietary - All rights reserved

---

**Built with ❤️ for Digital Artisan**

