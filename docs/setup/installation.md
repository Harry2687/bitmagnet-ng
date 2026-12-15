---
title: Installation
description: Installation and drop-in migration instructions for bitmagnet-ng
---

# Installation

## Docker Compose

The fastest way to run **bitmagnet-ng** is with [Docker Compose](https://docs.docker.com/compose/). The minimal configuration below starts **bitmagnet-ng** with PostgreSQL 16. For a fuller example including VPN routing (Gluetun) and observability services, see [docker-compose.yml in the GitHub repository](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/docker-compose.yml).

```yaml
services:
  bitmagnet:
    image: ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
    container_name: bitmagnet
    ports:
      # API and Web UI port:
      - "3333:3333"
      # BitTorrent / DHT ports:
      - "3334:3334/tcp"
      - "3334:3334/udp"
    restart: unless-stopped
    environment:
      - POSTGRES_HOST=postgres
      - POSTGRES_PASSWORD=postgres
      # - TMDB_API_KEY=your_api_key
    volumes:
      - ./config:/root/.config/bitmagnet
    command:
      - worker
      - run
      - --keys=http_server
      - --keys=queue_server
      # disable the next line to run without the DHT crawler
      - --keys=dht_crawler
      # optional additional ingestion workers:
      # - --keys=rss_poller
      # - --keys=prowlarr_crawler
    depends_on:
      postgres:
        condition: service_healthy

  postgres:
    image: postgres:16-alpine
    container_name: bitmagnet-postgres
    volumes:
      - ./data/postgres:/var/lib/postgresql/data
    # ports:
    #   - "5432:5432"
    restart: unless-stopped
    stop_grace_period: 1m30s
    environment:
      - POSTGRES_PASSWORD=postgres
      - POSTGRES_DB=bitmagnet
      - PGUSER=postgres
    shm_size: 1g
    healthcheck:
      test:
        - CMD-SHELL
        - pg_isready
      start_period: 20s
      interval: 10s
```

After running `docker compose up -d`, open the Web UI at `http://localhost:3333`. The DHT crawler starts immediately and discovered torrents begin appearing after initial queue processing.

To upgrade an existing Docker deployment:

```sh
docker compose down bitmagnet
docker pull ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
docker compose up -d bitmagnet
```

## Drop-In Migration from Upstream bitmagnet

**bitmagnet-ng** preserves drop-in compatibility with upstream `bitmagnet` (`v0.10.x`):

- Same binary name (`bitmagnet`), CLI flags, environment variables, and XDG config paths (`~/.config/bitmagnet`)
- Same HTTP endpoints (`/webui`, `/graphql`, `/torznab`, `/import`, `/metrics`, `/status`)
- Forward-compatible PostgreSQL migrations (new migrations apply automatically on startup)

Before upgrading from upstream `bitmagnet`, take a database backup (see [Backup, Export & Restore](/guides/backup-restore-merge)), then replace the image reference with `ghcr.io/bitmagnet-ng/bitmagnet-ng:latest`.

## Native Installation (`go install` / Release Binaries)

Prebuilt archives and Linux packages (`deb`, `rpm`, `apk`, `archlinux`) are published on [GitHub Releases](https://github.com/bitmagnet-ng/bitmagnet-ng/releases).

You can also install from source with Go:

```sh
go install github.com/bitmagnet-ng/bitmagnet-ng@latest
```

When running natively, ensure a PostgreSQL instance is running and configured as described in [Configuration](/setup/configuration).

## Running the CLI

The `bitmagnet` binary is the entrypoint for both server workers and administrative commands:

- **Docker Compose:** `docker exec -it bitmagnet bitmagnet <command>`
- **Native installation:** `bitmagnet <command>`

Throughout these docs, CLI examples use `bitmagnet` for brevity:

```sh
bitmagnet --help
```

## Starting Workers

**bitmagnet-ng** runs modular worker processes that can be started together or individually:

```sh
# Start all configured workers:
bitmagnet worker run --all

# Or start specific workers:
bitmagnet worker run --keys=http_server,queue_server,dht_crawler,rss_poller,prowlarr_crawler
```

Available worker keys:

- `http_server`: Web UI, GraphQL API, Torznab, `/feeds`, `/import`, `/metrics`, and `/status`
- `queue_server`: Background job processor (classification, metadata fetching, peer refresh, reprocessing)
- `dht_crawler`: DHT node routing, infohash crawling, BEP 9 metadata fetching, and BEP 33 scraping
- `rss_poller`: Polls configured RSS/Atom feeds (enabled by default when started)
- `prowlarr_crawler`: Periodically crawls indexers configured in Prowlarr (inactive unless `prowlarr.enabled=true` with URL and API key)
