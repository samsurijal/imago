# =============================================================================
# Imago — Dockerfile
# Multi-stage build: stage 1 compile Go binary, stage 2 runtime minimal.
# =============================================================================

# ── Stage 1: Build ────────────────────────────────────────────────────────────
FROM golang:1.21-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    libvips-dev pkg-config gcc libc6-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o imago ./cmd/imago

# ── Stage 2: Runtime ──────────────────────────────────────────────────────────
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    libvips42 ffmpeg ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=builder /build/imago /app/imago

# User non-root
RUN useradd -r -u 1001 imago && chown -R imago:imago /app
USER imago

EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=5s \
    CMD wget -qO- http://localhost:8080/health || exit 1

CMD ["/app/imago"]
