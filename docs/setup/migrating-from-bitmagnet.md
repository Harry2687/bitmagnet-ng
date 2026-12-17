---
title: Migrating from bitmagnet to bitmagnet-ng
description: Step-by-step drop-in migration guide from upstream bitmagnet-io/bitmagnet to bitmagnet-ng, including Docker Compose upgrades, PostgreSQL compatibility, and key improvements.
---

# Migrating from bitmagnet to bitmagnet-ng

**bitmagnet-ng** is a community-maintained, drop-in continuation of [bitmagnet-io/bitmagnet](https://github.com/bitmagnet-io/bitmagnet). It preserves the `bitmagnet` binary name, CLI flags, environment variables, configuration paths (`~/.config/bitmagnet`), HTTP endpoints (`/webui`, `/graphql`, `/torznab`, `/feeds`, `/import`, `/metrics`, `/status`), and forward-compatible PostgreSQL migrations from upstream `v0.10.x`.

## What Changes Compared to Upstream bitmagnet

| Area                     | Upstream `bitmagnet` (`v0.10.x`)                          | `bitmagnet-ng`                                                                                                                                                       |
| ------------------------ | --------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Container Image**      | `ghcr.io/bitmagnet-io/bitmagnet`                          | `ghcr.io/bitmagnet-ng/bitmagnet-ng`                                                                                                                                  |
| **DHT & Networking**     | IPv4 DHT only; no outgoing metadata cap                   | Dual-stack IPv4/IPv6 DHT, IPv4-in-IPv6 unmapping, rate limits, failed-peer cache, rotating bloom filters, DB size limits                                             |
| **Database & Queue**     | Larger `torrent_files` PK; occasional queue lock timeouts | Compact `(info_hash, index)` `torrent_files` PK, padding-file exclusion, lock-safe stale-job reclamation, PostgreSQL 16 & 17 tested                                  |
| **Web UI**               | Legacy Angular frontend                                   | Rewritten React 19 + TypeScript + Tailwind CSS v4 interface with 15 locales                                                                                          |
| **Search & Auth**        | Basic text search; no built-in auth                       | Numeric range filters, matched-file search, saved searches + custom feeds, bulk actions, built-in RBAC/API keys & `Remote-User` header auth                          |
| **Ingestion**            | Passive DHT + basic `/import`                             | DHT + bi-directional Prowlarr crawler + built-in RSS feed poller + schema-validated `/import` batches + incremental `export`/`restore`                               |
| **Classifier & Clients** | YAML/CEL rules + TMDB                                     | Pre-persistence scam/bait blocking, CJK/anime parsing, OMDb/ThePornDB/MatchLab, webhooks, opt-in OpenAI/Ollama LLM fallback, qBittorrent/Transmission send-to-client |

## Before You Upgrade

1. **Verify PostgreSQL version:** **bitmagnet-ng** supports **PostgreSQL 16** and **PostgreSQL 17** (see [Compatibility & Support Policy](/reference/compatibility)). If your existing instance runs an older PostgreSQL major version, upgrade PostgreSQL first.
2. **Back up your database:** Take a `pg_dump` snapshot or export your data before switching images. See [Backup, Export & Restore](/guides/backup-restore-merge).

```sh
docker compose exec postgres pg_dump -U postgres bitmagnet > bitmagnet-backup.sql
```

## Step-by-Step Migration (Docker Compose)

1. Stop the running `bitmagnet` container (leave `postgres` running or stop both cleanly):

```sh
docker compose stop bitmagnet
```

2. Update the image in your `compose.yaml` from `ghcr.io/bitmagnet-io/bitmagnet` to `ghcr.io/bitmagnet-ng/bitmagnet-ng:latest`:

```yaml
services:
  bitmagnet:
    image: ghcr.io/bitmagnet-ng/bitmagnet-ng:latest
```

3. Pull the new image and start **bitmagnet-ng**:

```sh
docker compose pull bitmagnet
docker compose up -d bitmagnet
```

4. Check container logs to confirm forward-only PostgreSQL migrations applied cleanly and workers started:

```sh
docker compose logs -f bitmagnet
```

Your existing `./config:/root/.config/bitmagnet` bind mount, environment variables, `classifier.yml`, Prowlarr/Sonarr/Radarr Torznab URLs, and indexed torrents remain intact.

## Migrating Native Binary Deployments

Download the latest release archive or Linux package (`deb`, `rpm`, `apk`, `archlinux`) from [GitHub Releases](https://github.com/bitmagnet-ng/bitmagnet-ng/releases) and replace your existing `bitmagnet` binary.

Because the binary name, XDG paths (`~/.config/bitmagnet`, `~/.local/share/bitmagnet`), and CLI subcommands (`worker run`, `reprocess`, `config show`) are unchanged, existing systemd units and scripts continue working without flag changes.

## Next Steps After Upgrading

- Review [Authentication & Access Control](/setup/authentication) if you expose **bitmagnet-ng** on a LAN or reverse proxy.
- Explore [Ingestion: Prowlarr, RSS & Import](/guides/ingestion) to index active feeds alongside passive DHT crawling.
- Configure [Servarr & BitTorrent Clients](/guides/servarr-integration) for season-pack prioritization (`packs_first`) and direct qBittorrent/Transmission integration.
- Optionally run [Reprocess & Reclassify](/guides/reprocess-reclassify) on existing `unknown` torrents if you enable new metadata providers or the LLM fallback classifier.
