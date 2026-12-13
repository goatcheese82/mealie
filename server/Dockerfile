# Build context: the repository root.
#   docker build -f server/Dockerfile -t 10.0.2.166:5000/goatcheese/mealie .

# Stage 1: the Svelte UI. The Go binary embeds its output.
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
COPY server/openapi.json /src/server/openapi.json
RUN mkdir -p /src/server/internal/web/dist && npm run i18n && npm run check && npm run build

# Stage 2: the Go server. A failing vet or test stops the build.
FROM golang:1.27-alpine AS build
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/internal/web/dist ./internal/web/dist
RUN go vet ./... && go test -short ./...
ARG VERSION=dev
RUN CGO_ENABLED=0 go build \
    -ldflags "-s -w -X github.com/goatcheese82/mealie/server/internal/version.Version=${VERSION}" \
    -o /out/mealie ./cmd/mealie \
    && CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/mealie-import ./cmd/mealie-import

# Runtime. vips-tools: vipsthumbnail and vipsheader for recipe images.
# vips-heif: HEIC and AVIF input. poppler-utils: pdftotext. yt-dlp: video recipes.
FROM alpine:3.25
ARG YTDLP_VERSION=2026.12.06
RUN apk add --no-cache ca-certificates wget vips-tools vips-heif poppler-utils \
    && wget -qO /usr/local/bin/yt-dlp \
       "https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_musllinux" \
    && chmod 0755 /usr/local/bin/yt-dlp \
    && mkdir -p /mnt/data && chown 1000:1000 /mnt/data
COPY --from=build /out/mealie /mealie
# Copies a Mealie 3.33 backup into this server. See server/README.md.
COPY --from=build /out/mealie-import /mealie-import
USER 1000:1000
ENV PORT=9000 DATA_DIR=/mnt/data VIPS_BLOCK_UNTRUSTED=1
EXPOSE 9000
ENTRYPOINT ["/mealie"]
