---
title: Tech Stack & Architecture
description: Technology stack, design decisions, and BitTorrent protocol specifications behind bitmagnet-ng
---

# Tech Stack & Architecture

## PostgreSQL

PostgreSQL is the sole supported database backend. **bitmagnet-ng** relies deeply on PostgreSQL-specific capabilities:

- `tsvector` and GIN full-text search indexes
- `EXPLAIN`-based budgeted counts for fast large-table pagination
- `pg_largeobject` storage for bloom filters
- Concurrent job-queue locking (`SKIP LOCKED`)

Because of these dependencies, SQLite is explicitly out of scope.

## Go Backend

The backend is implemented in Go (`github.com/Harry2687/bitmagnet-ng`) with native modular `fx` packages:

- [anacrolix/torrent](https://github.com/anacrolix/torrent) & `anacrolix/dht` — BitTorrent & DHT primitives
- [uber-go/fx](https://uber-go.github.io/fx/) — Dependency injection and worker lifecycle management
- [gin](https://gin-gonic.com/) — HTTP server routing
- [goose](https://pressly.github.io/goose/) — Forward-compatible PostgreSQL migrations
- [gorm](https://gorm.io/) & `pgx/v5` — Database access and code-generated DAOs
- [gqlgen](https://gqlgen.com/) — Schema-first GraphQL server
- [cel-go](https://github.com/google/cel-go) — Common Expression Language runtime for classifier rules
- [urfave/cli](https://cli.urfave.org/) — CLI framework
- [uber-go/zap](https://github.com/uber-go/zap) — Structured logging

## Web UI

The Web UI is compiled as static assets with [Bun](https://bun.sh/) and embedded directly into the Go binary via `go:embed`, served by Gin under `/webui` (with automatic `<base href>` rewriting when `http_server.base_path` is set).

- Currently implemented in Angular 21 with GraphQL codegen and 15 translation locales.
- Phase 4 of [ROADMAP.md](https://github.com/Harry2687/bitmagnet-ng/blob/main/ROADMAP.md) transitions the Web UI to **React + Vite + TypeScript + Tailwind CSS / shadcn/ui + TanStack** while keeping the `/graphql` API stable.

## Extensibility

**bitmagnet-ng** stays on native Go modules rather than introducing a WASM runtime host, combining:

- Declarative YAML + CEL classifier workflows
- Out-of-process HTTP `webhook` classifier actions
- Optional OpenAI-compatible / Ollama `classify_llm` fallback classification

## Development Tooling

- **Taskfile:** Common build, test, lint, and codegen tasks live in `Taskfile.yml`.
- **Nix dev shell:** `flake.nix` provides a reproducible development environment (`nix develop`).
- **CI:** GitHub Actions runs Go tests, `golangci-lint`, Prettier, Web UI tests/lint, codegen drift checks, CodeQL, GHCR multi-arch container builds, and VitePress GitHub Pages deploys.

## BitTorrent & DHT Specifications

The DHT crawler implements and builds on:

- [BEP 5: DHT Protocol](https://www.bittorrent.org/beps/bep_0005.html)
- [BEP 9: Extension for Peers to Send Metadata Files](https://www.bittorrent.org/beps/bep_0009.html)
- [BEP 10: Extension Protocol](https://www.bittorrent.org/beps/bep_0010.html)
- [BEP 33: DHT Scrapes](https://www.bittorrent.org/beps/bep_0033.html)
- [BEP 51: DHT Infohash Indexing](https://www.bittorrent.org/beps/bep_0051.html)
- [Kademlia: A Peer-to-Peer Information System Based on the XOR Metric](https://pdos.csail.mit.edu/~petar/papers/maymounkov-kademlia-lncs.pdf)
