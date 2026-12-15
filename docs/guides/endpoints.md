---
title: Endpoints
description: HTTP endpoints exposed by bitmagnet-ng
---

# Endpoints

**bitmagnet-ng** exposes the following HTTP endpoints on `http_server.local_address` (default `:3333`). If `http_server.base_path` is set (for example `/bitmagnet`), all routes are served beneath that prefix.

| Endpoint         | Option Key   | Description                                                                                       |
| ---------------- | ------------ | ------------------------------------------------------------------------------------------------- |
| `/`              | `webui`      | Redirects to `/webui/`                                                                            |
| `/webui`         | `webui`      | Main Web UI application                                                                           |
| `/graphql`       | `graphql`    | GraphQL API and interactive GraphiQL playground                                                   |
| `/torznab/*`     | `torznab`    | Torznab API for Prowlarr, Sonarr, Radarr, and compatible apps                                     |
| `/feeds/:slug`   | `feeds`      | Custom RSS/Atom feeds backed by [Saved Searches](/guides/text-search#saved-searches-custom-feeds) |
| `/import`        | `import`     | Batch torrent import endpoint (`POST /import`, async status via `GET /import/:id`)                |
| `/auth/logout`   | _(auth)_     | Revokes the presented Bearer JWT session token (`POST /auth/logout` -> `204 No Content`)          |
| `/metrics`       | `prometheus` | Prometheus metrics endpoint                                                                       |
| `/debug/pprof/*` | `pprof`      | Go pprof profiling endpoints (opt-in; disabled by default)                                        |
| `/status`        | `status`     | Health check and worker status endpoint                                                           |

## Enabling or Disabling Endpoints

Control which HTTP components are mounted via `http_server.options` (default `["*"]`):

- Every standard component above except `pprof` is included in `"*"`.
- To enable `pprof`: `HTTP_SERVER_OPTIONS=*,pprof` or `http_server.options: ["*", "pprof"]`.
- To disable a specific component: prefix it with `-`, for example `HTTP_SERVER_OPTIONS=*,-prometheus,-import`.
