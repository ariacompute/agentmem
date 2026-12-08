# syntax=docker/dockerfile:1
# Rebuild (and re-pull the base images) after the eMudhra/emSign CA key
# compromise (2026-10) so the shipped trust store no longer trusts those roots.
# Go 1.27.3 carries the crypto/x509 blocklist for the eight weak intermediates.
#
# The console is compiled into the binary (internal/webui, `//go:embed all:dist`),
# so the frontend stage must finish before the Go build: one binary serves the
# API and the page, and the runtime image carries no static directory.

FROM oven/bun:alpine AS frontend
# The Vite build writes to ../internal/webui/dist, i.e. /src/internal/webui/dist
# below, which is exactly where the embed directive looks.
WORKDIR /src/web
# Bun only has an outbound TLS surface while bun install runs; the built console
# is static and has no runtime trust store. Refresh the build-stage CA bundle.
RUN apk add --no-cache --upgrade ca-certificates
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ .
RUN bun run build

FROM golang:1.27.3-alpine AS backend
# WSL2/CN networks often cannot reach proxy.golang.org. Default to a mirror
# that is reachable on those hosts; override with
# `--build-arg GOPROXY=https://proxy.golang.org,direct` where direct access works.
ARG GOPROXY=https://goproxy.cn,direct
# .git is excluded by .dockerignore, so the footer stamp has to be passed in.
# Defaults are deliberately visible: dev/unknown means the image was built
# without release metadata.
ARG VERSION=dev
ARG COMMIT=unknown
ENV GOTOOLCHAIN=local \
    GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download || \
    { echo "go mod download failed: pass --build-arg GOPROXY=<mirror> (e.g. https://goproxy.cn,direct)"; exit 1; }
COPY . .
# Replace the committed embed output with the fresh build, so the image can
# never ship a stale console.
COPY --from=frontend /src/internal/webui/dist ./internal/webui/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X agentmem/internal/config.Version=${VERSION} -X agentmem/internal/config.Commit=${COMMIT}" \
    -o /out/agentmem ./cmd/agentmem

FROM alpine:3.21
RUN apk add --no-cache --upgrade ca-certificates tzdata \
    && addgroup -S agentmem \
    && adduser -S -D -H -G agentmem agentmem \
    && mkdir -p /app/data \
    && chown -R agentmem:agentmem /app
WORKDIR /app
COPY --from=backend /out/agentmem /usr/local/bin/agentmem
# Configuration comes from the environment (compose env_file: .env). The image
# deliberately contains no config file and no credentials. The service runs as
# an unprivileged user; only /app/data is writable.
ENV AGENTMEM_ADDR=0.0.0.0:8080
USER agentmem
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["agentmem"]
CMD ["serve"]
