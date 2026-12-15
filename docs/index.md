---
layout: home

hero:
  name: bitmagnet-ng
  text: Self-hosted BitTorrent indexer and DHT crawler
  tagline: A community-maintained, drop-in continuation of bitmagnet with content classification, Web UI, GraphQL API, Torznab, Prowlarr, RSS, and BitTorrent client integrations.
  image:
    src: /images/webui-1.png
    alt: bitmagnet-ng Web UI
  actions:
    - theme: brand
      text: Get Started
      link: /setup/installation
    - theme: alt
      text: Configuration
      link: /setup/configuration
    - theme: alt
      text: GitHub
      link: https://github.com/bitmagnet-ng/bitmagnet-ng

features:
  - title: Hardened DHT Crawler
    details: Dual-stack IPv4/IPv6 DHT crawling, configurable rate limits, outgoing connection caps, dead-node pruning, and database size controls.
  - title: Multi-Source Ingestion
    details: Index from DHT, bi-directional Prowlarr crawling, built-in RSS feed polling, or the structured /import API with async metadata fetch.
  - title: Extensible Classifier
    details: YAML/CEL rule engine with pre-persistence scam blocking, TMDB/OMDb/ThePornDB/MatchLab metadata, webhooks, and optional OpenAI/Ollama LLM fallback.
  - title: Search, Feeds & Auth
    details: Full-text and field-scoped search, numeric range filters, saved searches with custom RSS/Torznab feeds, bulk actions, and built-in or reverse-proxy auth.
  - title: Servarr & Client Integrations
    details: Torznab endpoint for Prowlarr, Sonarr, and Radarr with season-pack prioritization, plus direct send-to-client support for qBittorrent and Transmission.
  - title: Drop-In Compatible
    details: Keeps the bitmagnet binary name, CLI flags, environment variables, XDG config paths, HTTP endpoints, and forward-compatible PostgreSQL migrations.
---

## Drop-in continuation of bitmagnet

**bitmagnet-ng** consolidates stalled community pull requests, stability and performance fixes from downstream forks, and unimplemented upstream roadmap features while remaining a drop-in replacement for existing `bitmagnet` deployments and PostgreSQL databases.

To migrate an existing Docker Compose deployment from upstream `bitmagnet`, back up your PostgreSQL database and switch the container image:

```yaml
services:
  bitmagnet:
    image: ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
```

## How the DHT crawler works

Enabling DHT in a BitTorrent client allows finding peers announcing an infohash to the Distributed Hash Table rather than a centralized tracker. **bitmagnet-ng** crawls that DHT network directly, discovers infohashes, fetches torrent metadata via BEP 9, scrapes approximate seeder/leecher counts via BEP 33, runs pre-persistence filtering and content classification, and indexes results into PostgreSQL.

This allows **bitmagnet-ng** to operate as a self-contained BitTorrent indexer without depending on external public trackers, while also supporting active ingestion from Prowlarr, RSS feeds, and bulk imports.

## Attribution & License

`bitmagnet-ng` is derived from [bitmagnet-io/bitmagnet](https://github.com/bitmagnet-io/bitmagnet) and remains licensed under the [MIT License](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/LICENSE). All original copyright notices and contributor attributions are preserved.
