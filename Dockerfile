FROM oven/bun:1-alpine AS webui-builder
RUN apk add --no-cache nodejs

WORKDIR /src/webui

COPY webui/package.json webui/bun.lock ./
RUN bun install --frozen-lockfile

COPY webui ./
RUN bun run build

FROM golang:1.27.5-alpine3.24 AS build

RUN apk --update add \
    gcc \
    musl-dev \
    git

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . /build
COPY --from=webui-builder /src/webui/dist /build/webui/dist

RUN go build -o /build/bitmagnet -ldflags "-s -w -X github.com/bitmagnet-ng/bitmagnet-ng/internal/version.GitTag=$(git describe --tags --always --dirty)"

FROM alpine:3.25

LABEL org.opencontainers.image.title="bitmagnet-ng"
LABEL org.opencontainers.image.description="Self-hosted BitTorrent indexer, dual-stack DHT crawler, content classifier, and torrent search engine"
LABEL org.opencontainers.image.url="https://bitmagnet-ng.github.io/"
LABEL org.opencontainers.image.documentation="https://bitmagnet-ng.github.io/"
LABEL org.opencontainers.image.source="https://github.com/bitmagnet-ng/bitmagnet-ng"
LABEL org.opencontainers.image.licenses="MIT"
LABEL org.opencontainers.image.base.name="alpine:3.25"

RUN apk --update add \
    ca-certificates \
    curl \
    iproute2-ss \
    tzdata \
    && rm -rf /var/cache/apk/* \
    && addgroup -g 1000 -S bitmagnet \
    && adduser -u 1000 -S -G bitmagnet -h /home/bitmagnet bitmagnet \
    && mkdir -p /home/bitmagnet/.config/bitmagnet /home/bitmagnet/.local/share/bitmagnet \
    && chown -R bitmagnet:bitmagnet /home/bitmagnet

COPY --from=build /build/bitmagnet /usr/bin/bitmagnet

# Preserve root by default for drop-in /root/.config/bitmagnet mount compatibility;
# deployments may opt into non-root execution with user: "1000:1000" and HOME=/home/bitmagnet.
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["curl", "-fsS", "http://127.0.0.1:3333/status"]

ENTRYPOINT ["bitmagnet"]
