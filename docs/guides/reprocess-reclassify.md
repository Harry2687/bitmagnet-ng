---
title: Reprocess & Reclassify
description: Reprocessing and reclassifying indexed torrents in bitmagnet-ng
---

# Reprocess & Reclassify Torrents

When you update classifier rules, enable new metadata providers (such as OMDb, MatchLab, ThePornDB, or LLM fallback), or upgrade **bitmagnet-ng**, you can reprocess existing torrents to refresh their classification and metadata records.

## How Processing Works

Newly discovered or imported torrents enter the PostgreSQL job queue and are processed asynchronously:

1. The classifier determines content type, release attributes, and tags (and runs any configured webhooks or LLM fallback).
2. Local and external metadata providers attach content records (movies, TV shows, etc.).
3. The full-text search index and `torrent_contents` record are updated.

## Reprocess Individual or Bulk Torrents

- **Single torrent:** Open the **Classification** tab on any torrent detail view in the Web UI to reprocess that torrent immediately.
- **Bulk search results:** Use the bulk actions bar in Torrent Search to enqueue reprocessing for selected rows or all torrents matching your current search filters.

Available classification options:

- **Match content by local search:** Query existing local `content` rows before making external API calls.
- **Match content by external API search:** Allow calls to configured external APIs (TMDB, OMDb, MatchLab, ThePornDB). Existing metadata is preserved unless forced to rematch.
- **Force rematch of already matched content:** Ignore previous content matches and reclassify from scratch.

## Enqueue a Batch Reprocess from the Admin Dashboard

In the Web UI **Dashboard**, open **Enqueue torrent processing batch** to reprocess part or all of your catalog:

![Enqueue torrent processing batch](/images/webui-reprocess.png)

Options include:

- **Purge queue jobs:** Clear existing queued jobs before enqueuing a full batch.
- **Match content by local search / external API search / force rematch**
- **Process orphaned torrents only:** Target only torrents without an existing `torrent_contents` record.
- **Content types:** Restrict reprocessing to specific content types (for example `unknown` torrents after enabling the LLM fallback classifier).

You can also enqueue reprocessing from the CLI:

```sh
bitmagnet reprocess --help
```
