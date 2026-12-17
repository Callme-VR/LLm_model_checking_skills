# Resume Entry: JobPulse (Go + Docker)

No existing resume file was found in this workspace. Paste the section below into your resume's **Projects** section (or share your resume file path and I can insert it directly).

## Suggested Project Block

**JobPulse — Containerized Job Pipeline REST API** | *Go 1.23, Docker, REST, net/http, slog*
- Built a RESTful backend service in Go 1.23 (`net/http`) with zero external runtime dependencies, exposing 8 endpoints for application CRUD, filtered pagination, pipeline analytics (`/v1/stats`), and Kubernetes-style `/healthz` and `/readyz` probes.
- Implemented a per-IP token-bucket rate limiter (`sync.Mutex`) with configurable burst/RPS limits, standard `X-RateLimit-*` / `Retry-After` headers, and background eviction of stale client buckets.
- Designed thread-safe storage (`sync.RWMutex`) with atomic temp-file-and-rename JSON snapshot persistence, strict unknown-field JSON validation, 1 MiB payload limits, structured JSON request logging (`log/slog`), and graceful `SIGINT`/`SIGTERM` shutdown.
- Packaged as a multi-stage Alpine Docker build running a stripped static binary (`CGO_ENABLED=0`) under a non-root user (`UID 10001`) with a built-in container healthcheck and `docker-compose` persistence volume, backed by unit and `httptest` integration tests.

## Skills Line Additions

Add these keywords if they are missing from your Technical Skills section:
`Go (Golang)`, `REST APIs`, `Docker`, `Docker Compose`, `Concurrency (sync.RWMutex)`, `Rate Limiting`, `Structured Logging (slog)`, `Graceful Shutdown`
