<img src="docs/public/images/logo.svg" alt="bitmagnet-ng logo" width="56" height="56" />

# bitmagnet-ng

[![Documentation](https://img.shields.io/badge/docs-bitmagnet--ng.github.io-blue)](https://bitmagnet-ng.github.io/)
[![GitHub Release](https://img.shields.io/github/v/release/bitmagnet-ng/bitmagnet-ng?include_prereleases)](https://github.com/bitmagnet-ng/bitmagnet-ng/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

**bitmagnet-ng** is a community-maintained, drop-in continuation of [bitmagnet](https://github.com/bitmagnet-io/bitmagnet) — a self-hosted BitTorrent indexer, dual-stack DHT crawler, content classifier, and torrent search engine with a React Web UI, GraphQL API, Torznab endpoint, and Servarr stack integration.

This fork consolidates stalled community pull requests, stability and performance fixes from downstream forks, and unimplemented upstream roadmap features while maintaining drop-in compatibility with existing `bitmagnet` deployments and PostgreSQL 16/17 databases.

| Component              | Details                                                                                                                   |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| **Container Image**    | `ghcr.io/bitmagnet-ng/bitmagnet-ng:latest` (multi-arch Alpine)                                                            |
| **Backend & Database** | Go (`github.com/bitmagnet-ng/bitmagnet-ng`) + PostgreSQL 16 / 17                                                          |
| **Web UI**             | Embedded React 19 + TypeScript + Tailwind CSS v4 (15 locales)                                                             |
| **APIs & Protocols**   | `/webui`, `/graphql`, `/torznab`, `/feeds/:slug`, `/import`, `/metrics`, `/status`                                        |
| **Integrations**       | Prowlarr, Sonarr, Radarr, qBittorrent, Transmission, TMDB, OMDb, ThePornDB, MatchLab, OpenAI / Ollama                     |
| **AI / Agent Docs**    | [`llms.txt`](https://bitmagnet-ng.github.io/llms.txt) and [`llms-full.txt`](https://bitmagnet-ng.github.io/llms-full.txt) |

## Features

- **Hardened Dual-Stack DHT Crawler:** IPv4 and IPv6 DHT support, unmapped IPv4-in-IPv6 handling, rate limits, outgoing metadata connection caps, dead-node pruning, failed-peer caching, rotating bloom filters, and configurable database size controls.
- **Database & Queue Efficiency:** Compact `(info_hash, index)` `torrent_files` storage, padding-file exclusion, lock-safe background job reclamation, and forward-only PostgreSQL migrations.
- **Search, Feeds & Access Control:** Full-text and field-scoped file search, numeric range filters (size, seeders, date), saved searches with custom RSS/Torznab feeds, bulk actions, on-demand peer refresh, reverse-proxy URL prefix (`http_server.base_path`), built-in users/API keys, and reverse-proxy header authentication (`Remote-User`).
- **Extensible Classification & Ingestion:** Pre-persistence scam and bait blocking, deterministic CJK/anime/multi-language release parsing, TMDB/OMDb/ThePornDB/MatchLab metadata providers, webhook and optional OpenAI/Ollama LLM fallback classifiers, bi-directional Prowlarr crawling, built-in RSS feed poller, NDJSON `/import` batches, and incremental database export/restore.
- **Servarr & BitTorrent Client Integrations:** Torznab API for Prowlarr, Sonarr, and Radarr with season-pack prioritization and ID searches, plus direct send-to-client support for qBittorrent and Transmission.
- **Modern Web UI:** Embedded React 19 + TypeScript + Tailwind CSS v4 interface with 15 locales and Prometheus/Grafana/Loki/Alloy observability support.

## Quickstart

Create a `compose.yaml` file and start **bitmagnet-ng** alongside PostgreSQL 16:

```yaml
services:
  bitmagnet:
    image: ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
    container_name: bitmagnet
    ports:
      - "3333:3333"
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
      - --keys=dht_crawler
    depends_on:
      postgres:
        condition: service_healthy

  postgres:
    image: postgres:16-alpine
    container_name: bitmagnet-postgres
    volumes:
      - ./data/postgres:/var/lib/postgresql/data
    restart: unless-stopped
    stop_grace_period: 1m30s
    environment:
      - POSTGRES_PASSWORD=postgres
      - POSTGRES_DB=bitmagnet
      - PGUSER=postgres
    shm_size: 1g
    healthcheck:
      test: ["CMD-SHELL", "pg_isready"]
      interval: 10s
      start_period: 20s
```

Start the stack and open the Web UI at `http://localhost:3333`:

```sh
docker compose up -d
```

See [docker-compose.yml](docker-compose.yml) for an expanded deployment example with Gluetun VPN routing and Prometheus/Grafana/Loki observability.

## Drop-In Migration from bitmagnet

`bitmagnet-ng` keeps the `bitmagnet` binary name, CLI flags, environment variables, configuration paths, database schema (forward-compatible from `v0.10.x`), and API endpoints (`/webui`, `/graphql`, `/torznab`, `/import`, `/metrics`).

To switch an existing Docker deployment, back up your PostgreSQL database first and replace the image reference:

```yaml
services:
  bitmagnet:
    image: ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
```

## Documentation, Roadmap & Contributing

- **Documentation site:** [bitmagnet-ng.github.io](https://bitmagnet-ng.github.io/) (source in [`docs/`](docs/))
- **Quick links:** [Installation](https://bitmagnet-ng.github.io/setup/installation) | [Migrating from bitmagnet](https://bitmagnet-ng.github.io/setup/migrating-from-bitmagnet) | [Configuration](https://bitmagnet-ng.github.io/setup/configuration) | [Servarr Integration](https://bitmagnet-ng.github.io/guides/servarr-integration) | [FAQ](https://bitmagnet-ng.github.io/faq)
- **LLM-friendly docs:** [`llms.txt`](https://bitmagnet-ng.github.io/llms.txt) | [`llms-full.txt`](https://bitmagnet-ng.github.io/llms-full.txt)
- **Compatibility & PostgreSQL policy:** [Compatibility & Support Policy](docs/reference/compatibility.md) (PostgreSQL 16 & 17)
- **Release history:** [CHANGELOG.md](CHANGELOG.md)
- **Active roadmap:** [ROADMAP.md](ROADMAP.md)
- **Contributing:** [CONTRIBUTING.md](CONTRIBUTING.md)

## Attribution & License

`bitmagnet-ng` is derived from [bitmagnet-io/bitmagnet](https://github.com/bitmagnet-io/bitmagnet) and remains licensed under the [MIT License](LICENSE). All original copyright notices and contributor attribution are preserved.
