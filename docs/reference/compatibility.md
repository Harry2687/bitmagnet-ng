---
title: Compatibility & Support Policy
description: 1.x Semantic Versioning guarantees, frozen public contracts, and supported PostgreSQL versions for bitmagnet-ng
---

# Compatibility & Support Policy

**bitmagnet-ng** follows [Semantic Versioning 2.0.0](https://semver.org/). Throughout the `1.x` release line, public contracts and existing database deployments remain backward-compatible across minor and patch upgrades.

## Supported PostgreSQL Versions

**bitmagnet-ng** requires PostgreSQL and officially supports and tests:

- **PostgreSQL 16** (CI-tested, including upgrade path from upstream `v0.10.x`)
- **PostgreSQL 17** (CI-tested, including upgrade path from upstream `v0.10.x`)

Older PostgreSQL releases that have reached upstream PostgreSQL EOL are not tested in CI. SQLite is explicitly out of scope.

## Public Contracts Guaranteed in 1.x

### Binary, CLI & Environment Configuration

- Binary name: `bitmagnet`
- Top-level CLI commands and documented flags (`worker`, `reprocess`, `process`, `export`, `restore`, `auth`, `classifier`, `config`, `--help`, `--version`)
- XDG configuration and data paths (`~/.config/bitmagnet`, `~/.local/share/bitmagnet`)
- Documented configuration keys (`config.yml` and corresponding uppercase environment variables)

### HTTP Endpoints & Reverse-Proxy Routing

All documented HTTP endpoints and `http_server.base_path` prefix rewriting remain stable across `1.x`:

- `/webui` (embedded React Web UI)
- `/graphql` (GraphQL API and playground)
- `/torznab` (Torznab XML API)
- `/feeds/:slug` (Custom Saved Search RSS/Torznab feeds)
- `/import` (NDJSON batch import and async batch status)
- `/auth/logout` (Bearer JWT session revocation)
- `/metrics` (Prometheus metrics)
- `/status` (JSON health check)

### GraphQL API Evolution

GraphQL schema changes within `1.x` are strictly **additive**. Existing types, query fields, mutation names, and documented input fields will not be removed or renamed incompatibly prior to a major `2.0.0` release.

### JSON Schemas

- **Classifier configuration:** [`classifier-1.0.json`](https://bitmagnet-ng.github.io/bitmagnet-ng/schemas/classifier-1.0.json)
- **Batch import NDJSON:** [`import-1.0.json`](https://bitmagnet-ng.github.io/bitmagnet-ng/schemas/import-1.0.json)

Both `0.1` URLs (`classifier-0.1.json`, `import-0.1.json`) and the legacy upstream `https://bitmagnet.io/schemas/classifier-0.1.json` identifier remain published and accepted as compatibility aliases throughout `1.x`.

### Database Migrations & Exports

- All PostgreSQL migrations (`migrations/*.sql`) are strictly forward-only and tested end-to-end from upstream `v0.10.x` (`00020_bloom_filters_large_object.sql`) through current `1.x` schemas.
- `bitmagnet export` / `bitmagnet restore` NDJSON export formats maintain backward compatibility for restores across `1.x`.

## Deprecation Policy

Any public configuration key, CLI flag, or API field slated for removal in a future `2.0.0` release will first be deprecated in a `1.x` minor release (with release-note notice and compatibility aliases where practical) before removal in `2.0.0`.
