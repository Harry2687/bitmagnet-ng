# Changelog

All notable changes to **bitmagnet-ng** are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

- Phase 5 release readiness work in progress (see [ROADMAP.md](ROADMAP.md)).

## [0.14.0] - 2026-12-14

### Changed

- Replaced the legacy Angular Web UI with a rewritten React 19 + TypeScript + Tailwind CSS v4 / shadcn/ui + TanStack + Recharts frontend served at `/webui`, while preserving the GraphQL API, `http_server.base_path` support, and existing i18n translations.
- Replaced the legacy Jekyll documentation site with a VitePress site deployed to GitHub Pages.
- Renamed the Go module path to `github.com/bitmagnet-ng/bitmagnet-ng` while preserving the `bitmagnet` binary name, CLI flags, environment variables, and XDG paths.

### Added

- Playwright E2E smoke test suite for the React Web UI.

## [0.13.3] - 2026-12-13

### Fixed

- Used a fresh short-timeout context for DHT crawler metadata fallback and batch cleanup (#57).

## [0.13.2] - 2026-12-13

### Fixed

- Handled `magnet:` HTTP redirects in RSS and Prowlarr feed ingestion and logged item resolution failures (#56).

## [0.13.1] - 2026-12-13

### Fixed

- Made `/debug/pprof` opt-in rather than enabled under the wildcard `http_server.options: ["*"]` and added negative option exclusions (#55).

## [0.13.0] - 2026-12-13

### Added

- Bi-directional Prowlarr crawler with GraphQL status, circuit breaker, and Web UI sync controls.
- Built-in RSS feed poller with persistent feed management and UI configuration.
- Upgraded `/import` API with formal JSON Schema, file-list import, async batch tracking, and on-demand DHT metadata fetch for bare infohashes.
- Incremental NDJSON database export and restore CLI commands.
- Pre-persistence classification and malware/size-bait blocking feeding rejected hashes into the blocking manager.
- Webhook classifier action and opt-in OpenAI-compatible / Ollama LLM fallback classifier for unclassified torrents.
- Optional metadata providers: OMDb, ThePornDB, and MatchLab.
- Direct qBittorrent and Transmission client integrations (`--keys`/Web UI send-to-client).

### Fixed

- Normalized `qbittorrent` and `*_ids` configuration keys with legacy aliases.
- Torznab `<link>`, permalink, `<comments>`, daily episode `MM/dd` queries, season-pack prioritization (`PacksFirst`), and ID-search optimization.
- Deterministic release-name parsing for CJK/anime numbering, multi-language season keywords, TMDB alternative titles/language options, and language detection.

## [0.12.1] - 2026-12-05

### Fixed

- Hardened authentication startup, role enforcement, and proxy configuration validation.

## [0.12.0] - 2026-12-05

### Added

- Built-in authentication with users, API keys, read-only vs. admin roles, and reverse-proxy header authentication (`Remote-User`).
- Numeric range filters for size, seeders, and published/first-seen date.
- Saved searches and custom `/feeds` RSS/Torznab endpoints.
- Bulk delete/reprocess actions across all matching search results.
- On-demand peer/seeder refresh action, persistent sort preference, reverse-proxy `http_server.base_path` support, and matched-file / field-scoped search.

## [0.11.0] - 2026-12-02

### Added

- Dual-stack IPv6 DHT support, unmapped IPv4-in-IPv6 socket handling, DHT rate limits, outgoing connection caps, dead-node pruning, incoming `announce_peer` infohash harvesting, failed-peer caching, and rotating two-generation bloom filters.
- Database size / disk usage threshold controls to pause crawling or prune old/unclassified torrents.
- AV1 video codec detection, Polish (`pl`) Web UI translation, padding-file exclusion, and TMDB `api_key` log redaction.

### Changed

- Refactored `torrent_files` primary key to `(info_hash, index)` for reduced storage footprint.
- Improved `queue_jobs` fetch performance and reclaimed stale queue jobs outside long DB transactions.

## [0.10.1-beta.1] & Prior Upstream History

- Forked from `bitmagnet-io/bitmagnet` (`v0.10.x`). All upstream migrations from `00001` through `00020` remain intact and forward-compatible.
