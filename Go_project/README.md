# JobPulse REST API

A lightweight, containerized Go REST service for tracking job applications, pipeline metrics, and match scores. Built with Go 1.23 standard library (`net/http`, `log/slog`, `sync`) with zero external runtime dependencies.

## Features

- **RESTful CRUD API** (`POST/GET/PATCH/DELETE /v1/applications`) with strict JSON decoding, field validation, filtering (`?status=`, `?q=`), and pagination (`?limit=`, `?offset=`).
- **Per-IP Token-Bucket Rate Limiter** (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`) with `X-RateLimit-*` and `Retry-After` headers plus background stale-bucket eviction.
- **Thread-Safe Storage & Atomic Persistence** (`sync.RWMutex` + temp-file/rename JSON snapshots when `DATA_FILE` is set).
- **Production Middleware & Probes**: request ID correlation (`X-Request-ID`), structured JSON access logs (`log/slog`), panic recovery, `/healthz` and `/readyz` probes, `/v1/stats` metrics, and graceful `SIGINT`/`SIGTERM` shutdown.
- **Containerized Build**: multi-stage `Dockerfile` producing a stripped static binary running as a non-root user on Alpine Linux.

## Quick Start (Docker)

```bash
docker compose up --build -d
```

Or build and run directly:

```bash
docker build -t jobpulse:latest .
docker run --rm -p 8080:8080 --name jobpulse jobpulse:latest
```

Run Go unit and integration tests inside a container (no local Go install required):

```bash
docker run --rm -v "${PWD}:/src" -w /src golang:1.23 go test -race -v ./...
```

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/healthz` | Liveness probe with uptime |
| `GET` | `/readyz` | Readiness probe |
| `GET` | `/v1/stats` | Pipeline counts, average match score, request & rate-limit counters |
| `GET` | `/v1/applications` | List applications (`status`, `q`, `limit`, `offset`) |
| `POST` | `/v1/applications` | Create application (`201 Created`) |
| `GET` | `/v1/applications/{id}` | Fetch application by ID |
| `PATCH` | `/v1/applications/{id}` | Partial update |
| `DELETE` | `/v1/applications/{id}` | Delete application (`204 No Content`) |

## Example Requests

```bash
curl -s -X POST http://localhost:8080/v1/applications \
  -H "Content-Type: application/json" \
  -d '{"company":"Hevo Data","role":"SDE I (Backend)","status":"applied","match_score":91,"link":"https://jobs.lever.co/hevodata/example"}'

curl -s "http://localhost:8080/v1/applications?status=applied"
curl -s http://localhost:8080/v1/stats
```
