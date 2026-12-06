FROM oven/bun:1-alpine AS webui-builder
RUN apk add --no-cache nodejs

WORKDIR /src/webui

COPY webui/package.json webui/bun.lock ./
RUN PUPPETEER_SKIP_DOWNLOAD=true bun install --frozen-lockfile

COPY webui ./
RUN bun run build

FROM golang:1.25.14-alpine3.24 AS build

RUN apk --update add \
    gcc \
    musl-dev \
    git

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . /build
COPY --from=webui-builder /src/webui/dist/bitmagnet/browser /build/webui/dist/bitmagnet/browser

RUN go build -ldflags "-s -w -X github.com/bitmagnet-io/bitmagnet/internal/version.GitTag=$(git describe --tags --always --dirty)"

FROM alpine:3.24

RUN apk --update add \
    curl \
    iproute2-ss \
    && rm -rf /var/cache/apk/*

COPY --from=build /build/bitmagnet /usr/bin/bitmagnet

ENTRYPOINT ["bitmagnet"]
