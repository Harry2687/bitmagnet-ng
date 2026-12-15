# bitmagnet-ng

**bitmagnet-ng** is a community-maintained, drop-in continuation of [bitmagnet](https://github.com/bitmagnet-io/bitmagnet) — a self-hosted BitTorrent indexer, DHT crawler, content classifier, and torrent search engine with a Web UI, GraphQL API, and Servarr stack integration.

This fork consolidates stalled community pull requests, stability and performance fixes from downstream forks, and unimplemented roadmap features while maintaining drop-in compatibility with existing `bitmagnet` deployments and PostgreSQL databases.

## Drop-In Migration from bitmagnet

`bitmagnet-ng` keeps the `bitmagnet` binary name, CLI flags, environment variables, configuration paths, database schema (forward-compatible from `v0.10.x`), and API endpoints (`/webui`, `/graphql`, `/torznab`, `/import`, `/metrics`).

To switch an existing Docker deployment, replace the image reference (back up your PostgreSQL database first):

```yaml
services:
  bitmagnet:
    image: ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
```

## Planned Consolidation Roadmap

### Phase 1: Stability, Networking & Database Efficiency

- Fix long-running crashes, queue deadlocks, and router DNS flooding
- Outgoing connection caps, DHT rate limits, dead-node pruning, and IPv6 support
- Database size controls and storage compaction (e.g., `torrent_files` primary key refactor, padding-file exclusion, queue index tuning)
- Security dependency updates and CI modernization

### Phase 2: Search, Web UI & Access Control

- Authentication, API keys, and reverse-proxy header auth
- Numeric range filters (size, seeders, date), saved searches, and persistent sort order
- Bulk actions across all matching results and on-demand peer/seeder refresh
- Reverse-proxy URL prefix support

### Phase 3: Classifiers, Ingestion & Ecosystem

- Bi-directional Prowlarr crawling, RSS feed ingestion, and improved `/import` schema
- Expanded metadata enrichment and optional external/AI classifiers (TMDB improvements, AV1, language detection, webhooks)
- BitTorrent client integrations (qBittorrent, Transmission) and Torznab fixes
- Evaluating the upstream `v0.11.0` plugin architecture

## Documentation & Attribution

Full documentation for **bitmagnet-ng** (installation, configuration, authentication, classifier, ingestion, Servarr/BitTorrent integrations, and export/restore) is available at [bitmagnet-ng.github.io/bitmagnet-ng](https://bitmagnet-ng.github.io/bitmagnet-ng/) (source in [`docs/`](docs/)).

`bitmagnet-ng` is derived from [bitmagnet-io/bitmagnet](https://github.com/bitmagnet-io/bitmagnet) and remains licensed under the [MIT License](LICENSE). All original copyright notices and contributor attribution are preserved.
