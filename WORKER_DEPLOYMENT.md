# Content Plan Worker - Production Deployment Guide

The content plan worker is responsible for processing asynchronous content generation jobs. It runs **separately** from the API server.

---

## 🏗️ Architecture

```
┌─────────────┐      ┌──────────────┐      ┌─────────────┐
│   Frontend  │─────>│  API Server  │─────>│  PostgreSQL │
└─────────────┘      └──────────────┘      └─────────────┘
                                                   ↑
                                                   │
                                            ┌──────┴──────┐
                                            │   Worker    │
                                            │  (Separate) │
                                            └─────────────┘
```

**How it works:**
1. Frontend calls `POST /brands/:id/content-plan` → API returns `202 Accepted` (instant)
2. API creates plan with `status = "queued"` in database
3. **Worker** polls database every 5 seconds for queued plans
4. Worker picks up job, sets `status = "generating"`
5. Worker generates posts one by one, updating progress
6. Worker sets `status = "completed"` when done
7. Frontend polls `GET /content-plans/:id` to see progress

---

## 🚀 Production Deployment Options

### Option 1: AWS Lambda + EventBridge (Recommended) ⭐

**Best for:** AWS deployments, serverless architecture

**Pros:**
- ✅ Fully managed, no server maintenance
- ✅ Auto-scaling
- ✅ Pay only for execution time
- ✅ Built-in monitoring via CloudWatch

**Setup:**

1. **Create Lambda function:**
```bash
# Package the worker
GOOS=linux GOARCH=amd64 go build -o bootstrap cmd/worker/main.go
zip function.zip bootstrap

# Upload to Lambda
aws lambda create-function \
  --function-name content-plan-worker \
  --runtime provided.al2 \
  --handler bootstrap \
  --zip-file fileb://function.zip \
  --role arn:aws:iam::ACCOUNT:role/lambda-role \
  --environment Variables="{DATABASE_URL=postgres://...,GEMINI_API_KEY=...}" \
  --timeout 900 \
  --memory-size 512
```

2. **Create EventBridge rule:**
```bash
# Trigger every 1 minute
aws events put-rule \
  --name content-plan-worker-trigger \
  --schedule-expression "rate(1 minute)"

aws events put-targets \
  --rule content-plan-worker-trigger \
  --targets "Id"="1","Arn"="arn:aws:lambda:REGION:ACCOUNT:function:content-plan-worker"
```

**Cost:** ~$0.20-$2/month for typical usage

---

### Option 2: Separate Worker Service (Docker)

**Best for:** Any environment, full control

**Pros:**
- ✅ Works everywhere (AWS, GCP, DigitalOcean, etc.)
- ✅ Easy to scale (run multiple instances)
- ✅ Simple deployment

**Dockerfile:**

```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o worker cmd/worker/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/worker .
CMD ["./worker"]
```

**Docker Compose:**

```yaml
version: '3.8'
services:
  api:
    build: .
    command: ./server
    ports:
      - "8080:8080"
    environment:
      - DATABASE_URL=${DATABASE_URL}
      - GEMINI_API_KEY=${GEMINI_API_KEY}
  
  worker:
    build: .
    command: ./worker
    environment:
      - DATABASE_URL=${DATABASE_URL}
      - GEMINI_API_KEY=${GEMINI_API_KEY}
    restart: always
```

**Deploy:**
```bash
docker-compose up -d
```

**Scale workers:**
```bash
docker-compose up -d --scale worker=3
```

---

### Option 3: Kubernetes CronJob

**Best for:** K8s deployments, large scale

**k8s/worker-cronjob.yaml:**

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: content-plan-worker
spec:
  schedule: "*/1 * * * *"  # Every 1 minute
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 1
  jobTemplate:
    spec:
      template:
        spec:
          containers:
          - name: worker
            image: your-registry/auto-brand-worker:latest
            env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: app-secrets
                  key: database-url
            - name: GEMINI_API_KEY
              valueFrom:
                secretKeyRef:
                  name: app-secrets
                  key: gemini-api-key
          restartPolicy: OnFailure
```

**Deploy:**
```bash
kubectl apply -f k8s/worker-cronjob.yaml
```

---

### Option 4: Systemd Service (Linux)

**Best for:** VPS, bare metal servers

**/etc/systemd/system/content-plan-worker.service:**

```ini
[Unit]
Description=Content Plan Worker
After=network.target postgresql.service

[Service]
Type=simple
User=www-data
WorkingDirectory=/opt/auto-brand-api
ExecStart=/opt/auto-brand-api/worker
Restart=always
RestartSec=10

Environment="DATABASE_URL=postgres://..."
Environment="GEMINI_API_KEY=..."

[Install]
WantedBy=multi-user.target
```

**Deploy:**
```bash
sudo systemctl daemon-reload
sudo systemctl enable content-plan-worker
sudo systemctl start content-plan-worker
sudo systemctl status content-plan-worker
```

---

### Option 5: Cloud Run Jobs (GCP)

**Best for:** Google Cloud deployments

```bash
# Build container
gcloud builds submit --tag gcr.io/PROJECT/content-plan-worker

# Create Cloud Run Job
gcloud run jobs create content-plan-worker \
  --image gcr.io/PROJECT/content-plan-worker \
  --set-env-vars DATABASE_URL="postgres://...",GEMINI_API_KEY="..." \
  --region us-central1

# Schedule with Cloud Scheduler
gcloud scheduler jobs create http content-plan-worker-trigger \
  --location us-central1 \
  --schedule "*/1 * * * *" \
  --uri "https://run.googleapis.com/v1/projects/PROJECT/locations/us-central1/jobs/content-plan-worker:run" \
  --http-method POST
```

---

## 🧪 Local Development

For local development/testing, you can run the worker directly:

### Option A: Run standalone worker

```bash
# Terminal 1: API Server
./dev.sh

# Terminal 2: Worker
go run cmd/worker/main.go
```

### Option B: Enable in-process worker (not recommended)

Uncomment lines in `cmd/server/main.go`:

```go
contentPlanWorker := jobs.NewContentPlanWorker(strategyService, aiService)
contentPlanWorker.Start()
defer contentPlanWorker.Stop()
```

---

## 📊 Monitoring

### Health Checks

The worker logs progress:
```
🔵 [WORKER] Processing content plan: plan-uuid
⚙️ [WORKER] Generating post 1/30...
⚙️ [WORKER] Progress: 13/30 (43%)
✅ [WORKER] Plan completed in 95 seconds
```

### Metrics to Monitor

1. **Queue Length**
```sql
SELECT COUNT(*) FROM content_plans WHERE status = 'queued';
```

2. **Active Jobs**
```sql
SELECT COUNT(*) FROM content_plans WHERE status = 'generating';
```

3. **Failed Jobs**
```sql
SELECT COUNT(*) FROM content_plans WHERE status = 'failed';
```

4. **Average Processing Time**
```sql
SELECT AVG(generation_duration_seconds) 
FROM content_plans 
WHERE status = 'completed';
```

---

## 🔧 Configuration

### Environment Variables

- `DATABASE_URL` - PostgreSQL connection string (required)
- `GEMINI_API_KEY` - Google Gemini API key (required)
- `WORKER_POLL_INTERVAL` - Poll interval in seconds (default: 5)
- `WORKER_MAX_RETRIES` - Max retry attempts (default: 3)

### Database Indexes

Ensure these indexes exist for optimal performance:

```sql
CREATE INDEX IF NOT EXISTS idx_content_plans_status ON content_plans(status);
CREATE INDEX IF NOT EXISTS idx_content_plans_queued ON content_plans(status, created_at) WHERE status = 'queued';
```

---

## 🚨 Troubleshooting

### Plans stuck in "queued" status

**Cause:** Worker not running

**Fix:**
1. Check if worker is running
2. Check worker logs for errors
3. Verify `DATABASE_URL` and `GEMINI_API_KEY`

### Plans stuck in "generating" status

**Cause:** Worker crashed mid-generation

**Fix:**
1. Restart worker
2. Plan will auto-retry on next poll
3. After 3 retries, status changes to "failed"

### Worker picking up same job twice

**Cause:** Database locking not working

**Fix:**
- Worker uses `FOR UPDATE SKIP LOCKED` - should not happen
- Check PostgreSQL version (needs 9.5+)
- Verify transaction isolation level

---

## 💡 Best Practices

1. **Run 1-3 worker instances** (more is usually unnecessary)
2. **Monitor queue length** - scale workers if queue grows
3. **Set up alerting** for failed jobs
4. **Use CloudWatch/Datadog** for production monitoring
5. **Test worker independently** before deploying
6. **Graceful shutdown** - worker completes current job before stopping

---

## 📈 Scaling Guidelines

| Plans/Day | Workers | Recommendation |
|-----------|---------|----------------|
| < 100 | 1 | Single worker, Lambda |
| 100-500 | 2-3 | Multiple workers, K8s |
| 500-2000 | 3-5 | K8s with auto-scaling |
| 2000+ | 5+ | Dedicated worker cluster |

---

## 🔒 Security

- ✅ Worker uses same database credentials as API
- ✅ No public endpoints exposed
- ✅ Runs in private network
- ✅ Environment variables for secrets
- ✅ Database row locking prevents race conditions

---

## ✅ Summary

**For most production deployments:**
- Use **AWS Lambda + EventBridge** (easiest, cheapest)
- Or **separate Docker container** (most flexible)

**The worker is:**
- Safe to run multiple instances (DB locking)
- Independent from API server
- Scalable and monitorable
- Production-ready

**Next steps:**
1. Choose deployment option
2. Set up monitoring
3. Test with sample plans
4. Scale as needed

