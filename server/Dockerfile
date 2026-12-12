# Build context: the repository root.
# docker build -f server/Dockerfile -t mealie-next .

FROM node:22-bookworm-slim AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile --ignore-scripts
COPY web/ ./
COPY server/openapi.json /src/server/openapi.json
RUN mkdir -p /src/server/internal/web/dist && pnpm build

FROM golang:1.27-trixie AS server
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/internal/web/dist ./internal/web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build \
    -ldflags "-s -w -X github.com/goatcheese82/mealie/server/internal/version.Version=${VERSION}" \
    -o /out/mealie ./cmd/mealie

FROM debian:trixie-slim
# libvips: image processing. poppler-utils: pdftotext. yt-dlp: video recipes.
ARG YTDLP_VERSION=2026.12.06
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl libvips42t64 poppler-utils \
    && curl -fsSL -o /usr/local/bin/yt-dlp \
       "https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_linux" \
    && chmod 0755 /usr/local/bin/yt-dlp \
    && apt-get purge -y curl && apt-get autoremove -y \
    && rm -rf /var/lib/apt/lists/*
RUN useradd --system --uid 911 --home-dir /app mealie \
    && mkdir -p /app/data && chown -R mealie /app
COPY --from=server /out/mealie /usr/local/bin/mealie
USER mealie
WORKDIR /app
ENV MEALIE_ADDRESS=:9000 MEALIE_DATA_DIR=/app/data
EXPOSE 9000
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s \
    CMD ["mealie", "healthcheck"]
ENTRYPOINT ["mealie"]
