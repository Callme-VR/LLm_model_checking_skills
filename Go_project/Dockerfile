FROM golang:1.23-alpine AS builder

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN go test ./... && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/jobpulse ./cmd/api

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 appuser \
    && mkdir -p /data \
    && chown appuser:appuser /data

COPY --from=builder /out/jobpulse /usr/local/bin/jobpulse

USER appuser
EXPOSE 8080

ENV PORT=8080 \
    DATA_FILE=/data/applications.json \
    RATE_LIMIT_RPS=20 \
    RATE_LIMIT_BURST=40

HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/jobpulse"]
