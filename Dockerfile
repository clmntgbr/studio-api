# ============================================
# Base stage - Common dependencies
# ============================================
FROM golang:1.26-alpine AS base

WORKDIR /app

RUN apk add --no-cache git \
    && git config --global --add safe.directory '*'

COPY go.mod go.sum ./
RUN go mod download

COPY . .


# ============================================
# Development stage - With Air hot reload
# ============================================
FROM base AS development

RUN apk add --no-cache ffmpeg curl ca-certificates python3 fontconfig ttf-dejavu \
    && curl -fsSL -o /usr/local/bin/yt-dlp \
      https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp \
    && chmod a+rx /usr/local/bin/yt-dlp \
    && mkdir -p /usr/share/fonts/studio \
    && cp /usr/share/fonts/dejavu/*.ttf /usr/share/fonts/studio/ \
    && cp fonts/captions/*.ttf /usr/share/fonts/studio/ \
    && fc-cache -f
ENV FONTS_DIR=/usr/share/fonts/studio

RUN go install github.com/air-verse/air@v1.67.1
RUN go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
ENV PATH="/go/bin:${PATH}"

EXPOSE 3000

CMD ["air", "-c", ".air.toml"]


# ============================================
# Builder stage - Build binaries
# ============================================
FROM base AS builder

RUN CGO_ENABLED=0 GOOS=linux go build \
    -a -installsuffix cgo \
    -ldflags="-w -s" \
    -o api \
    ./cmd/api

RUN CGO_ENABLED=0 GOOS=linux go build \
    -a -installsuffix cgo \
    -ldflags="-w -s" \
    -o worker \
    ./cmd/worker

RUN CGO_ENABLED=0 GOOS=linux go build \
    -a -installsuffix cgo \
    -ldflags="-w -s" \
    -o cli \
    ./cmd/cli

RUN set -eu; \
    for name in fetch media silence denoise transcribe text llm scenes detect analyze render translate; do \
      CGO_ENABLED=0 GOOS=linux go build \
        -a -installsuffix cgo \
        -ldflags="-w -s" \
        -o "worker-${name}" \
        "./cmd/worker-${name}"; \
    done


# ============================================
# Runtime base - shared by every production image
# ============================================
# Pin alpine minor so Trivy/CI don't float on :latest CVE churn.
FROM alpine:3.21 AS runtime

RUN apk upgrade --no-cache \
    && apk --no-cache add ca-certificates tzdata

RUN addgroup -g 1000 appuser && \
    adduser -D -u 1000 -G appuser appuser

WORKDIR /home/appuser
USER appuser


# ============================================
# Production: all binaries in one image.
# Compose selects the process via command: ["./worker-fetch"], etc.
# ============================================
FROM runtime AS production

COPY --from=builder --chown=appuser:appuser /app/api .
COPY --from=builder --chown=appuser:appuser /app/worker .
COPY --from=builder --chown=appuser:appuser /app/cli .
COPY --from=builder --chown=appuser:appuser /app/worker-fetch .
COPY --from=builder --chown=appuser:appuser /app/worker-media .
COPY --from=builder --chown=appuser:appuser /app/worker-silence .
COPY --from=builder --chown=appuser:appuser /app/worker-denoise .
COPY --from=builder --chown=appuser:appuser /app/worker-transcribe .
COPY --from=builder --chown=appuser:appuser /app/worker-text .
COPY --from=builder --chown=appuser:appuser /app/worker-llm .
COPY --from=builder --chown=appuser:appuser /app/worker-scenes .
COPY --from=builder --chown=appuser:appuser /app/worker-detect .
COPY --from=builder --chown=appuser:appuser /app/worker-analyze .
COPY --from=builder --chown=appuser:appuser /app/worker-render .
COPY --from=builder --chown=appuser:appuser /app/worker-translate .

EXPOSE 3000
CMD ["./api"]

# Fetch needs ffmpeg + yt-dlp (Python zipapp).
FROM production AS worker-fetch
USER root
RUN apk --no-cache add ffmpeg curl ca-certificates python3 \
    && curl -fsSL -o /usr/local/bin/yt-dlp \
      https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp \
    && chmod a+rx /usr/local/bin/yt-dlp
USER appuser
CMD ["./worker-fetch"]

# Media needs ffmpeg (probe / audio / proxy / waveform).
FROM production AS worker-media
USER root
RUN apk --no-cache add ffmpeg ca-certificates
USER appuser
CMD ["./worker-media"]

# Silence needs ffmpeg (volumedetect / silencedetect).
FROM production AS worker-silence
USER root
RUN apk --no-cache add ffmpeg ca-certificates
USER appuser
CMD ["./worker-silence"]


# Render master encode needs ffmpeg + caption fonts (DejaVu + OFL heavies).
FROM production AS worker-render
USER root
COPY fonts/captions/*.ttf /tmp/caption-fonts/
RUN apk --no-cache add ffmpeg ca-certificates fontconfig ttf-dejavu \
    && mkdir -p /usr/share/fonts/studio \
    && cp /usr/share/fonts/dejavu/*.ttf /usr/share/fonts/studio/ \
    && cp /tmp/caption-fonts/*.ttf /usr/share/fonts/studio/ \
    && rm -rf /tmp/caption-fonts \
    && fc-cache -f
ENV FONTS_DIR=/usr/share/fonts/studio
USER appuser
CMD ["./worker-render"]

FROM production AS api
CMD ["./api"]

FROM production AS worker
CMD ["./worker"]

FROM production AS cli
CMD ["./cli"]
