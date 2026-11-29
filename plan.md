# NeonOps - Build & Run Plan

## Overview
NeonOps adalah command center web untuk mengelola PostgreSQL di Neon.

## Stack
- Backend: Go 1.23 + pgx/v5 + net/http
- Frontend: HTML + CSS + Vanilla JS (embedded via embed.FS)
- Database: PostgreSQL (Neon)

## File Structure

```
neonops/
├── main.go
├── go.mod
├── go.sum
├── Dockerfile
├── .env.example
├── plan.md
├── PRD.md
├── TODO.md
├── web/
│   ├── index.html
│   ├── app.js
│   ├── styles.css
│   └── manus-routes.json
└── public/
    └── manus-routes.json
```

## Local Development

### Prerequisites
- Go 1.23+
- PostgreSQL (atau Neon connection)

### Setup
```bash
# Copy environment
cp .env.example .env

# Edit .env with your DATABASE_URL
# DATABASE_URL=postgresql://user:password@host/dbname?sslmode=require

# Run
go run .
```

### Build
```bash
go build -o neonops .
./neonops
```

Server akan listening di `0.0.0.0:3000` (atau PORT dari environment).

### Test
```bash
gofmt -w .
go vet ./...
go test ./...
go build .
```

### Health Checks
- `GET /livez` - selalu 200 jika server hidup
- `GET /healthz` - cek koneksi database (connected/unreachable/not-configured)

## Deployment

### Docker
```bash
docker build -t neonops .
docker run -p 3000:3000 --env-file .env neonops
```

### Container Deployment
Pastikan `DATABASE_URL` tersedia sebagai environment secret.
Jangan expose tanpa authentication.

## Configuration
- `DATABASE_URL` - connection string PostgreSQL (wajib)
- `PORT` - port server (default: 3000)
- `AUTH_SECRET` - secret untuk session/CSRF
- `CORS_ORIGINS` - comma-separated allowed origins

## API Endpoints

### Health
- `GET /livez` - liveness, selalu 200
- `GET /healthz` - database health check

### API
- `GET /api/overview` - PostgreSQL version dan metrics
- `GET /api/schemas` - daftar schema non-system
- `GET /api/tables?schema=...` - daftar base table
- `GET /api/table?schema=...&table=...` - metadata kolom dan PK
- `GET /api/rows?...` - rows dengan pagination, search, filter
- `POST /api/rows` - insert row
- `PUT /api/rows` - update row berdasarkan PK
- `DELETE /api/rows` - delete row berdasarkan PK
- `GET /api/export?...` - export tabel ke CSV
- `POST /api/query` - query read-only

Lihat kode handler untuk detail parameter dan response.
