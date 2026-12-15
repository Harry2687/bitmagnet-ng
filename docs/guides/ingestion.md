---
title: "Ingestion: Prowlarr, RSS & Import"
description: Ingesting torrents via bi-directional Prowlarr crawling, built-in RSS polling, and the /import API
---

# Ingestion: Prowlarr, RSS & Import

In addition to passive DHT crawling, **bitmagnet-ng** supports three active ingestion methods:

1. **Bi-directional Prowlarr crawler** (`prowlarr_crawler` worker)
2. **Built-in RSS / Atom feed poller** (`rss_poller` worker, configurable in the Web UI)
3. **Structured HTTP `/import` API** (synchronous or asynchronous batches with file lists and optional DHT metadata fetching)

---

## Bi-Directional Prowlarr Crawler

While Prowlarr can query **bitmagnet-ng** as a Torznab indexer, **bitmagnet-ng** can also crawl indexers configured inside Prowlarr to ingest releases automatically.

Enable the `prowlarr_crawler` worker and configure `prowlarr.*`:

```yaml
prowlarr:
  enabled: true
  url: http://prowlarr:9696
  api_key: your-prowlarr-api-key
  poll_interval: 15m
  limit: 100
  rate_limit: 1s
  skip_bitmagnet_self: true
  fetch_metadata: true
  # Optional scoping:
  indexer_ids: []
  exclude_indexer_ids: []
  categories: []
```

Key behaviors:

- `prowlarr.skip_bitmagnet_self` (default: `true`) prevents feedback loops if **bitmagnet-ng** is also registered as an indexer in Prowlarr.
- `prowlarr.fetch_metadata` (default: `true`) queues BEP 9 metadata fetching for bare infohashes/magnets when file lists are not available from the indexer.
- Includes a per-indexer download circuit breaker, magnet redirect handling, and an on-demand **Sync Now** trigger in the Web UI dashboard.

---

## Built-In RSS Feed Poller

The `rss_poller` worker polls configured RSS and Atom torrent feeds on a schedule and ingests discovered `.torrent` links and magnet URIs.

- Manage feeds directly in the Web UI under **Dashboard -> Feeds** (create, edit, enable/disable, test URL, and trigger immediate poll).
- Global limits and safety settings live under `rss.*`:

```yaml
rss:
  enabled: true
  tick_interval: 1m
  default_timeout: 30s
  allow_private: false
  max_feed_bytes: 10485760
  max_torrent_bytes: 10485760
```

Set `rss.allow_private: true` only if you intentionally poll feeds hosted on private/LAN IP addresses.

---

## HTTP `/import` Endpoint

`POST /import` accepts newline-delimited JSON (NDJSON) conforming to [import-1.0.json](https://bitmagnet-ng.github.io/bitmagnet-ng/schemas/import-1.0.json) (with [import-0.1.json](https://bitmagnet-ng.github.io/bitmagnet-ng/schemas/import-0.1.json) preserved as a compatibility alias).

### Supported Fields

Each JSON object requires `source` plus either `infoHash` (40-char hex) or `magnetUri`:

```json
{
  "source": "my-archive",
  "infoHash": "0123456789abcdef0123456789abcdef01234567",
  "name": "Example.Movie.2024.1080p.BluRay.x265.mkv",
  "size": 1500000000,
  "files": [
    { "path": "Example.Movie.2024.1080p.BluRay.x265.mkv", "size": 1500000000 }
  ],
  "tags": ["1080p", "bluray"],
  "seeders": 12,
  "leechers": 3,
  "contentType": "movie",
  "contentSource": "imdb",
  "contentId": "tt1234567",
  "publishedAt": "2024-05-01T12:00:00Z",
  "fetchMetadata": false
}
```

- **File lists:** Supply `files` (`[{ "path", "size" }]`) directly; `size` is computed automatically when omitted.
- **Bare infohashes / magnets:** Set `"fetchMetadata": true` when omitting `files` (or `name`) to enqueue asynchronous BEP 9 metadata fetching from DHT peers.
- **Async batch mode:** Pass `?async=true` on `POST /import` to receive `202 Accepted` with a batch ID, then poll `GET /import/:id` for live progress and error counts.

### Example: Importing the RARBG SQLite Backup

::: tip Configure TMDB before large imports
Configure a personal `tmdb.api_key` (or set `tmdb.enabled: false`) before importing hundreds of thousands of records so the classification queue is not throttled to 1 req/s.
:::

Save the following query as `rarbg-import.sql`:

```sql
select
  hash as infoHash,
  title as name,
  size,
  case
    when cat like 'ebooks%' then 'ebook'
    when cat like 'games%' then 'game'
    when cat like 'movies%' then 'movie'
    when cat like 'tv%' then 'tv_show'
    when cat like 'music%' then 'music'
    when cat like 'software%' then 'software'
    when cat = 'xxx' then 'xxx'
  end as contentType,
  case
    when cat like '%_4k' then 'V2160p'
    when cat like '%_720' then 'V720p'
    when cat like '%_SD' then 'V480p'
  end as videoResolution,
  case when cat like '%_bd_%' then 'BluRay' end as videoSource,
  case
    when cat like '%_bd_full' then 'BRDISK'
    when cat like '%_bd_remux' then 'REMUX'
  end as videoModifier,
  case
    when cat like '%_av1%' then 'AV1'
    when cat like '%_x264%' then 'x264'
    when cat like '%_x265%' then 'x265'
    when cat like '%_xvid%' then 'XviD'
  end as videoCodec,
  case when cat like '%_3D' then 'V3D' end as video3D,
  imdb,
  (substr(dt, 0, 11) || 'T' || substr(dt, 12) || '.000Z') as publishedAt
from items
where cat != 'xxx'
order by infoHash
```

Pipe the results through `jq` into `/import`:

```sh
sqlite3 -json -batch /path/to/rarbg_db.sqlite "$(cat rarbg-import.sql)" \
  | jq -c '.[] | . * { source: "rarbg" } | . + if .imdb != null then { contentSource: "imdb", contentId: .imdb } else {} end | del(.imdb) | del(..|nulls)' \
  | curl -H "Content-Type: application/json" --data-binary @- http://localhost:3333/import
```

If authentication is enabled, add `-H "X-Api-Key: <your-api-key>"`.
