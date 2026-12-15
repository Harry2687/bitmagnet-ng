# build webui
FROM --platform=$BUILDPLATFORM oven/bun:1-alpine AS webui-builder
RUN apk add --no-cache nodejs

WORKDIR /src/webui

COPY webui/package.json webui/bun.lock ./
RUN bun install --frozen-lockfile

COPY webui ./
RUN bun run build

# build app
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine3.24 AS app-builder
RUN apk add --no-cache git tzdata

ENV SERVICE=bitmagnet

WORKDIR /src

# Cache Go modules
COPY go.mod go.sum ./
RUN go mod download

COPY . ./
COPY --from=webui-builder /src/webui/dist ./webui/dist

ARG VERSION=dev
ARG REVISION=dev
ARG BUILDTIME
ARG TARGETOS TARGETARCH TARGETVARIANT

RUN --network=none \
export GOOS=$TARGETOS; \
export GOARCH=$TARGETARCH; \
[[ "$GOARCH" == "amd64" ]] && export GOAMD64=$TARGETVARIANT; \
[[ "$GOARCH" == "arm" ]] && [[ "$TARGETVARIANT" == "v6" ]] && export GOARM=6; \
[[ "$GOARCH" == "arm" ]] && [[ "$TARGETVARIANT" == "v7" ]] && export GOARM=7; \
echo $GOARCH $GOOS $GOARM$GOAMD64; \
go build -ldflags "-s -w -X github.com/bitmagnet-ng/bitmagnet-ng/internal/version.GitTag=${VERSION}" -o /build/bitmagnet main.go

# build runner
FROM alpine:3.24 AS runner

LABEL org.opencontainers.image.title="bitmagnet-ng"
LABEL org.opencontainers.image.description="Self-hosted BitTorrent indexer, dual-stack DHT crawler, content classifier, and torrent search engine"
LABEL org.opencontainers.image.url="https://bitmagnet-ng.github.io/"
LABEL org.opencontainers.image.documentation="https://bitmagnet-ng.github.io/"
LABEL org.opencontainers.image.source="https://github.com/bitmagnet-ng/bitmagnet-ng"
LABEL org.opencontainers.image.licenses="MIT"
LABEL org.opencontainers.image.base.name="alpine:3.24"

RUN apk --no-cache add ca-certificates curl tzdata jq iproute2-ss \
    && addgroup -g 1000 -S bitmagnet \
    && adduser -u 1000 -S -G bitmagnet -h /home/bitmagnet bitmagnet \
    && mkdir -p /home/bitmagnet/.config/bitmagnet /home/bitmagnet/.local/share/bitmagnet \
    && chown -R bitmagnet:bitmagnet /home/bitmagnet

COPY --link --from=app-builder /build/bitmagnet* /usr/local/bin/

# Preserve root by default for drop-in /root/.config/bitmagnet mount compatibility;
# deployments may opt into non-root execution with user: "1000:1000" and HOME=/home/bitmagnet.
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["curl", "-fsS", "http://127.0.0.1:3333/status"]

ENTRYPOINT ["/usr/local/bin/bitmagnet"]
