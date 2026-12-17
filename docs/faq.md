---
title: FAQ
description: Frequently asked questions about bitmagnet-ng, upstream bitmagnet migration, VPN/Gluetun setup, PostgreSQL requirements, DHT scraping, and classification.
---

# Frequently Asked Questions

## What is the relationship between bitmagnet-ng and bitmagnet?

**bitmagnet-ng** is a community-maintained, drop-in continuation of [bitmagnet-io/bitmagnet](https://github.com/bitmagnet-io/bitmagnet) under the same MIT license. It consolidates stalled community PRs, stability and networking fixes from downstream forks, and roadmap features (authentication, Prowlarr crawler, RSS poller, BitTorrent clients, LLM/webhook classification, incremental export/restore) while keeping the `bitmagnet` binary name, CLI flags, environment variables, HTTP routes, and forward-compatible PostgreSQL migrations.

## Does bitmagnet-ng download or distribute copyrighted files?

No. **bitmagnet-ng** never downloads or seeds torrent payload data. It only indexes torrent **metadata** (infohash, name, file list, sizes, and scrape counts). Pre-persistence filtering and banned-keyword rules also drop deceptive malware, size-bait scams, and harmful content before storage.

## Should I run bitmagnet-ng behind a VPN?

Yes, running behind a VPN (such as Gluetun in Docker) is recommended whenever the DHT crawler is enabled, as metadata requests communicate directly with public BitTorrent peers.

## Can I expose bitmagnet-ng beyond localhost?

**bitmagnet-ng** is designed primarily for self-hosted personal or small-group use. If you expose it over a network or reverse proxy, enable [Authentication & Access Control](/setup/authentication) (either built-in users/API keys or reverse-proxy SSO headers) and configure `http_server.base_path` if hosting under a subpath.

## What are the system requirements?

Plan for at least 300 MB RAM for **bitmagnet-ng** and 1 GB+ RAM for PostgreSQL on fast SSD storage. Storage usage depends on crawl volume and `dht_crawler.save_files_threshold` (roughly ~50–60 GB per 10 million torrents after the `torrent_files` primary-key compaction). You can enforce a hard disk cap using `dht_crawler.db_size_limit` and optional automatic pruning (`dht_crawler.db_prune_on_limit: true`).

## I started bitmagnet-ng and don't see torrents right away. What should I check?

Check the health indicator in the Web UI toolbar first to verify that PostgreSQL, the queue server, and the DHT crawler are healthy:

![Web UI health check screenshot](/images/webui-health-check.png)

Common causes:

- **Query cache:** Search results are cached for up to 10 minutes (`gorm_cache.ttl`); click the refresh button in the Web UI to bust the cache.
- **Networking / VPN / Firewall:** Ensure UDP and TCP port `3334` (or your configured `dht_server.port`) can reach the internet through your firewall or VPN.
- **TMDB rate limits or regional blocks:** Configure a personal `tmdb.api_key` or set `tmdb.enabled: false` if TMDB is unreachable.
- **Queue backlog:** Inspect the Web UI Dashboard to check pending, processed, and failed queue jobs.

## Why does the UI show an approximate count (`~`)?

Counting millions of rows accurately in PostgreSQL is expensive. **bitmagnet-ng** uses a budgeted count strategy: when PostgreSQL's query planner estimates the exact count exceeds the cost budget, it returns the planner estimate prefixed with `~`.

## How are seeder and leecher counts obtained?

The DHT crawler uses [BEP 33 scrape requests](https://www.bittorrent.org/beps/bep_0033.html) for approximate swarm counts. You can also trigger an on-demand peer refresh for individual or selected torrents in the Web UI and see when counts were last refreshed (`peersUpdatedAt`).

## Can I index specific torrents instead of waiting for random DHT discovery?

Yes. Use any of the active ingestion mechanisms described in [Ingestion: Prowlarr, RSS & Import](/guides/ingestion):

- Bi-directional **Prowlarr crawler**
- Built-in **RSS feed poller**
- **`POST /import`** (including bare infohashes or magnet URIs with `"fetchMetadata": true`)

## Many torrents appear as "Unknown". How can I improve classification?

1. Ensure `tmdb.api_key` is configured (and optionally enable `omdb`, `matchlab`, or `theporndb`).
2. Optionally enable the [AI / LLM fallback classifier](/guides/classifier#optional-ai-llm-fallback-classifier) (OpenAI-compatible or local Ollama) for `unknown` / low-confidence torrents.
3. Add custom YAML/CEL rules or a `webhook` action in `classifier.yml`, then [reprocess](/guides/reprocess-reclassify) `unknown` torrents.

## Can I run multiple bitmagnet-ng instances?

Pointing multiple instances at one PostgreSQL database works but increases database contention. Alternatively, run separate instances and synchronize them periodically using [incremental `bitmagnet export` and `bitmagnet restore`](/guides/backup-restore-merge).
