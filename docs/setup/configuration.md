---
title: Configuration
description: Configuration options, precedence, networking, and metadata providers for bitmagnet-ng
---

# Configuration

**bitmagnet-ng** exposes comprehensive configuration through YAML files and environment variables while keeping sensible defaults so the example Docker Compose setup works out of the box.

To inspect every available configuration key, its type, current value, default, and source:

```sh
bitmagnet config show
```

::: tip Running CLI commands in Docker
If you are using the Docker Compose setup, prefix CLI commands with `docker exec -it bitmagnet`, for example `docker exec -it bitmagnet bitmagnet config show`.
:::

## Specifying Configuration Values

Configuration paths are dot-delimited. In YAML (`config.yml`), each dot represents a nesting level:

```yaml
log:
  json: true
tmdb:
  api_key: my-api-key
  language: en-US
http_server:
  base_path: /bitmagnet
  cors:
    allowed_origins:
      - https://example.com
```

With environment variables, uppercase the path and replace dots with underscores:

```sh
LOG_JSON=true \
TMDB_API_KEY=my-api-key \
HTTP_SERVER_BASE_PATH=/bitmagnet \
HTTP_SERVER_CORS_ALLOWED_ORIGINS=https://example.com \
  bitmagnet config show
```

::: warning Complex configuration types
Environment variables support scalar values (strings, numbers, booleans) and comma-separated slices. For maps and structured arrays (such as `torznab.profiles` or custom `classifier.keywords`), use `config.yml`. **bitmagnet-ng** exits on startup if a provided configuration value cannot be parsed.
:::

## Configuration Precedence

Configuration values are loaded in the following order (highest precedence first):

1. Environment variables
2. Comma-separated config file paths in `EXTRA_CONFIG_FILES`
3. `config.yml` in the current working directory
4. `config.yml` in the user's [XDG config directory](https://specifications.freedesktop.org/basedir-spec/basedir-spec-latest.html) (for example `~/.config/bitmagnet/config.yml` on Linux or `~/Library/Application Support/bitmagnet/config.yml` on macOS)
5. Built-in default values

## Key Configuration Sections

### PostgreSQL (`postgres.*`)

- `postgres.host`, `postgres.port`, `postgres.name`, `postgres.user`, `postgres.password` (defaults: `localhost`, `5432`, `bitmagnet`, `postgres`, empty)
- `postgres.dsn`: Full PostgreSQL connection string; when set, overrides all other `postgres.*` options
- `postgres.max_conns` / `postgres.min_conns` (defaults: `25` / `2`): Connection pool sizing
- `postgres.ssl_mode`, `postgres.ssl_cert_path`, `postgres.ssl_key_path`, `postgres.ssl_root_cert_path`: TLS configuration
- `postgres.statement_timeout`: Optional per-statement timeout

### HTTP Server & Reverse Proxy (`http_server.*`)

- `http_server.local_address` (default: `:3333`): Bind address and port
- `http_server.base_path` (default: empty): Subpath prefix when hosting behind a reverse proxy (for example `/bitmagnet` serves the UI at `/bitmagnet/webui/` and rewrites `<base href>` automatically)
- `http_server.security_headers` (default: `true`): Adds defensive response headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy`)
- `http_server.cors.*`: Cross-origin defaults allow `*` without credentials and restrict preflight headers to `Authorization`, `Content-Type`, `Accept`, and `X-Api-Key`. Restrict `http_server.cors.allowed_origins` when exposing directly to untrusted origins.
- `http_server.options` (default: `["*"]`): Enabled HTTP components (`cors`, `feeds`, `graphql`, `import`, `prometheus`, `torznab`, `status`, `webui`). `pprof` is opt-in and excluded from `"*"`; add `"pprof"` explicitly (for example `HTTP_SERVER_OPTIONS=*,pprof`) to enable `/debug/pprof/*`, or prefix any option with `"-"` (for example `["*", "-prometheus"]`) to disable it.

### DHT Crawler, Networking & Disk Limits (`dht_crawler.*`, `dht_server.*`, `metainfo_requester.*`)

- `dht_server.addr` (default: `0.0.0.0`) & `dht_server.port` (default: `3334`): UDP/TCP bind address and port. Dual-stack IPv6 is supported (for example `dht_server.addr: "::"`).
- `dht_server.rate_limit.*`: Configurable DHT packet rate limiting (`window_size`, `burst`, `size`, `ttl`)
- `metainfo_requester.max_concurrent_requests` (default: `256`) & `metainfo_requester.request_timeout` (default: `6s`): Bounds concurrent outgoing BEP 9 metadata connections
- `dht_crawler.scaling_factor` (default: `10`): Multiplier for crawler pipeline concurrency and channel buffers
- `dht_crawler.save_files_threshold` (default: `100`): Maximum number of file entries persisted per torrent
- `dht_crawler.save_pieces` (default: `false`): Whether to persist raw torrent piece hashes
- `dht_crawler.pre_classify_enabled` (default: `true`): Enables pre-persistence classification and malware/size-bait blocking before writing to PostgreSQL
- `dht_crawler.db_size_limit` (default: `0`, disabled): Database size cap in bytes; when exceeded, pauses DHT crawling (checked every `dht_crawler.db_size_check_interval`, default `1m`)
- `dht_crawler.db_prune_on_limit` (default: `false`) & `dht_crawler.db_prune_batch_size` (default: `1000`): Optionally prune old/unclassified torrents when the database size limit is reached
- `dht_crawler.peer_refresh_enabled` (default: `false`): Opt-in background loop that periodically re-scrapes stale DHT torrent peer counts (`peer_refresh_interval` default `5m`, `peer_refresh_batch_size` default/cap `25`, `peer_refresh_stale_after` default `168h`)
- `dht_crawler.peer_refresh_reprocess_on_change` (default: `false`): When enabled alongside `peer_refresh_enabled`, queues lightweight classifier reprocessing (`apis_enabled: false`) whenever a torrent's peer liveness or seeders validity changes

### Logging (`log.*`)

- `log.level` (default: `info`): Log verbosity (`debug`, `info`, `warn`, `error`)
- `log.development` (default: `false`): Enables stack traces and developer-friendly output
- `log.json` (default: `false`): Emit structured JSON logs
- `log.file_rotator.*`: Optional rotating log file output for forwarding to log aggregators

### Metadata Providers (`tmdb.*`, `omdb.*`, `theporndb.*`, `matchlab.*`)

- `tmdb.enabled` (default: `true`), `tmdb.api_key`, `tmdb.language` (optional BCP-47/ISO locale for localized TMDB titles/metadata), `tmdb.rate_limit`
- `omdb.enabled` (default: `false`), `omdb.api_key`: Optional OMDb enrichment for movies and TV shows
- `theporndb.enabled` (default: `false`), `theporndb.api_key`: Optional ThePornDB enrichment for adult releases
- `matchlab.enabled` (default: `false`), `matchlab.api_key`: Optional MatchLab metadata provider

### Other Subsystems

- **Authentication:** `auth.*` and `auth.proxy.*` — see [Authentication & Access Control](/setup/authentication)
- **Classifier, External Sidecars, Webhooks & LLM:** `classifier.*`, `classifier.external.*`, `classifier.webhook.*`, `classifier.llm.*` — see [Classifier & Metadata](/guides/classifier)
- **Prowlarr & RSS Ingestion:** `prowlarr.*`, `rss.*` — see [Ingestion: Prowlarr, RSS & Import](/guides/ingestion)
- **BitTorrent Clients & Torznab:** `bittorrent.qbittorrent.*`, `bittorrent.transmission.*`, `torznab.*` — see [Servarr & BitTorrent Clients](/guides/servarr-integration)

## VPN Configuration

Running **bitmagnet-ng** behind a VPN is recommended whenever the DHT crawler is enabled. For Docker deployments, [Gluetun](https://github.com/qdm12/gluetun-wiki) works well; see [docker-compose.yml](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/docker-compose.yml) for an example Gluetun configuration.

## Obtaining a Personal TMDB API Key

::: info Why configure your own TMDB API key?
**bitmagnet-ng** queries [the TMDB API](https://developer.themoviedb.org/docs) to enrich movies and TV shows. Without a personal key, requests fall back to a shared default key limited to 1 request/second, which bottlenecks bulk imports and classification queues.
:::

Registering for a personal TMDB API key is free at [themoviedb.org](https://www.themoviedb.org/). Once you set `tmdb.api_key` (or `TMDB_API_KEY`), the default rate limit increases to 20 requests/second.

If you do not want external TMDB lookups (or if TMDB is blocked in your region), set `tmdb.enabled: false` (or `TMDB_ENABLED=false`).
