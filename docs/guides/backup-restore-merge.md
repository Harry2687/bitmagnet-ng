---
title: Backup, Export & Restore
description: Incremental NDJSON export/restore and PostgreSQL pg_dump backup, restore, and merge for bitmagnet-ng
---

# Backup, Export & Restore

**bitmagnet-ng** supports two ways to back up, migrate, or merge torrent catalogs:

1. **Built-in incremental NDJSON `export` / `restore` CLI** (recommended for cross-instance sync, incremental backups, and selective restores)
2. **PostgreSQL `pg_dump` / `psql`** (for low-level SQL backups and full database snapshots)

---

## Incremental Export & Restore CLI (Recommended)

### Exporting the Catalog

`bitmagnet export` streams torrents, files, sources, tags, and (by default) `torrent_contents` classification records as NDJSON:

```sh
# Full gzipped export
bitmagnet export --output catalog.ndjson.gz

# Incremental export using a watermark file (tracks the last exported timestamp automatically)
bitmagnet export --output incremental.ndjson.gz --watermarkFile ./export.watermark

# Export records updated since an explicit RFC3339 timestamp
bitmagnet export --since 2026-01-01T00:00:00Z --output delta.ndjson.gz
```

Useful flags:

- `--output, -o`: Output path (defaults to stdout; `.gz` enables gzip automatically)
- `--since`: Export records updated at or after this RFC3339 timestamp
- `--watermarkFile`: Reads previous watermark when `--since` is omitted and updates it after a successful export
- `--gzip`: Force gzip compression (useful when writing to stdout)
- `--includeContents` (default: `true`): Include `torrent_contents` classification rows
- `--includePieces` (default: `false`): Include raw `torrent_pieces` binary data
- `--batchSize` (default: `200`): Cursor batch size

### Restoring or Merging an Export

`bitmagnet restore` upserts records cleanly into any target **bitmagnet-ng** instance and automatically detects gzip compression:

```sh
# Restore or merge from an export archive
bitmagnet restore --input catalog.ndjson.gz

# Restore and re-queue imported torrents for reclassification
bitmagnet restore --input catalog.ndjson.gz --reclassify

# Skip classification rows if you only want raw torrent metadata
bitmagnet restore --input catalog.ndjson.gz --skipContents
```

---

## PostgreSQL `pg_dump` & `psql`

For a full SQL-level snapshot (recommended before major PostgreSQL or schema upgrades), use `pg_dump`:

::: warning Matching versions for data-only SQL dumps
When importing a data-only `pg_dump` into another instance, ensure both instances run the same **bitmagnet-ng** version so table schemas match.
:::

```sh
pg_dump \
  --column-inserts \
  --data-only \
  --on-conflict-do-nothing \
  --rows-per-insert=1000 \
  --table=metadata_sources \
  --table=content \
  --table=content_attributes \
  --table=content_collections \
  --table=content_collections_content \
  --table=torrent_sources \
  --table=torrents \
  --table=torrent_files \
  --table=torrent_hints \
  --table=torrent_contents \
  --table=torrent_tags \
  --table=torrents_torrent_sources \
  --table=key_values \
  bitmagnet \
  > backup.sql
```

Restore or merge into a target database (after migrations have run):

```sh
psql bitmagnet < backup.sql
```
