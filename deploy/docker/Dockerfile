# syntax=docker/dockerfile:1

# Base images are pinned to multi-arch index digests (linux/amd64 + linux/arm64).
# Dependabot (.github/dependabot.yml) opens PRs that bump tag and digest together.
# The Go tag must match the go directive in go.mod (checked by scripts/check_go_version.sh).
FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/cuearr ./cmd/cuearr

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates cuetools ffmpeg flac shntool \
    && rm -rf /var/lib/apt/lists/*
RUN useradd --create-home --uid 1000 --home-dir /data --shell /usr/sbin/nologin cuearr
COPY --from=build /out/cuearr /usr/local/bin/cuearr
COPY deploy/docker/cuearr.yaml /etc/cuearr/cuearr.yaml
RUN chown -R cuearr:cuearr /etc/cuearr
USER cuearr
EXPOSE 8787
VOLUME ["/data"]
# The probe is the binary itself (no curl/wget in the slim image). It reads
# http_addr from the config (or CUEARR_HTTP_ADDR) and GETs /api/v1/health.
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 \
    CMD ["/usr/local/bin/cuearr", "healthcheck", "--config", "/etc/cuearr/cuearr.yaml"]
ENTRYPOINT ["/usr/local/bin/cuearr", "serve", "--config", "/etc/cuearr/cuearr.yaml"]
