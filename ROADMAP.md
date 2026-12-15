# bitmagnet-ng Roadmap

This roadmap tracks the consolidation of stalled upstream pull requests, downstream fork improvements, and unimplemented upstream roadmap features for `bitmagnet-ng`.

## Architectural Decisions & Scope

- **Drop-in compatibility:** Keep the `bitmagnet` binary name, CLI commands, environment variables, XDG config/data paths, PostgreSQL schema (forward-compatible from upstream `v0.10.x`), and HTTP/API endpoints (`/webui`, `/graphql`, `/torznab`, `/import`, `/metrics`).
- **Database:** PostgreSQL only. SQLite is explicitly out of scope due to deep reliance on `tsvector`/GIN search, `EXPLAIN` budgeted counts, `pg_largeobject` bloom filters, and concurrent queue locking.
- **Go module path:** `github.com/bitmagnet-ng/bitmagnet-ng` (renamed from `github.com/bitmagnet-io/bitmagnet` in Phase 4 once Phases 1–3 PR/fork consolidation completed).
- **Web UI:** Currently Angular 21 to preserve drop-in compatibility and existing CI tests; Phase 4 rewrites the frontend using React + Vite + TypeScript + Tailwind CSS / shadcn/ui + TanStack (Router, Query, Table) while keeping `/graphql` stable.
- **Documentation:** Phase 4 migrates upstream `bitmagnet.io` Jekyll docs to VitePress for `bitmagnet-ng` and deploys to GitHub Pages.
- **Extensibility / Plugins:** Stay on native Go modules (`main` architecture) with YAML/CEL workflows and webhook actions rather than rebasing onto upstream's unfinished `upstream/next` WASM (`wazero`) rewrite. Selectively port/adapt high-value components from `upstream/next` (such as auth/RBAC, pre-persistence classification, and Angular upgrades) cleanly into native Go modules.
- **Explicitly out of scope / deferred:**
  - SQLite backend (upstream #238)
  - Real-Debrid `/instantAvailability` cache checks (upstream #35 — endpoint permanently disabled by Real-Debrid)
  - I2P overlay transport (upstream #303 — deferred)
  - Generic multi-debrid UI badges (deferred; downstream tools like Comet/AIOStreams handle multi-debrid)
  - WASM plugin host (`wazero`) (deferred indefinitely; YAML/CEL workflows, webhook actions, and native Go modules cover current extensibility needs)

---

## Phase 1: Stability, Networking, Database & Quick-Win PRs

### Quick-Win Upstream PRs & Hygiene

- [x] Bump dependencies for known CVEs (`pgx/v5`, `x/text`, `mapstructure/v2` — upstream PR #524)
- [x] Redact `api_key` in TMDB request failure logs (upstream PR #530)
- [x] Exclude common padding files from `torrent_files` (upstream #166 / PR #458)
- [x] Add AV1 video codec support (upstream PR #515)
- [x] Add Polish (`pl`) Web UI translation (upstream PR #529)
- [x] Increase Postgres Docker stop grace period to `1m30s` (upstream PR #523)
- [x] Update default DHT bootstrap nodes (upstream PR #454)
- [x] Upgrade deprecated GitHub Actions (`actions/checkout`, `actions/setup-go`, `golangci-lint-action`, `codeql-action`) to Node 24-compatible versions and update `ubuntu-22.04` runners when ready

### Networking & DHT Hardening

- [x] Unmap IPv4-in-IPv6 addresses to prevent `EAFNOSUPPORT` errors (upstream #437 / PR #510)
- [x] Add dual-stack IPv6 DHT support (upstream #53 / PR #405)
- [x] Fix router DNS flooding caused by IP reverse/host lookups (upstream #305)
- [x] Add configurable DHT server rate limits and cap concurrent outgoing metadata connections (upstream #348 / PR #514)
- [x] Harden DHT crawler: dead-node pruning, seen-node filtering, incoming `announce_peer` infohash harvesting, concurrent multi-peer metadata fetch, and BEP 9 decoding safety (drawing from `Charg/bitmagnet` and `ghobs91/lodestone`)
- [x] Harden DHT UDP server: key pending queries by `{addr, transactionID}`, drop duplicate replies non-blockingly in `handleResponse`, and bound incoming packet dispatch instead of spawning a goroutine per packet (drawing from `BitTrawler/bittrawler`)
- [x] Add an expirable failed-peer LRU cache and unified per-torrent metadata timeout budget across peer attempts and scrape (drawing from `BitTrawler/bittrawler`)
- [x] Evaluate replacing the single `StableBloomFilter` (`ignoreHashes`) with a rotating two-generation bloom filter to prevent random-eviction degradation over multi-day runs (drawing from `BitTrawler/bittrawler`)

### Database & Queue Stability / Compaction

- [x] Fix recurring crashes and queue deadlocks (`context deadline exceeded` #359, `failed to hydrateHasOne` #462, stale-job reclamation, running jobs outside long DB transactions)
- [x] Guard against oversized strings / `tsvector` processing failures (upstream #410)
- [x] Refactor `torrent_files` primary key to `(info_hash, index)` for ~30% storage reduction (upstream PR #535)
- [x] Fix `queue_jobs` fetch performance and drop unused indexes (upstream #496 / PR #533)
- [x] Add database size / disk usage limit to pause DHT crawling or prune old/unclassified torrents above a configured threshold (upstream #187, #495)

---

## Phase 2: Search, Web UI & Access Control

### Authentication & Access Control

- [x] Built-in authentication with users, API keys, and read-only vs. admin roles (adapting `upstream/next` `internal/auth`)
- [x] Reverse-proxy header authentication (e.g., `Remote-User`)

### Search & Web UI Improvements (Angular)

- [x] Numeric range filters for size, seeders, and published/first-seen date (upstream #229 / PRs #406, #407)
- [x] Saved searches (and custom feeds) (upstream #228)
- [x] Bulk delete / bulk actions across all matching search results, not just the current 100-item page (upstream #441 / PR #516)
- [x] On-demand peer/seeder refresh action and `peersUpdatedAt` display
- [x] Persist "Order by" sort preference in Web UI (upstream #501)
- [x] Reverse-proxy URL prefix support (upstream #453)
- [x] Show matched file names in search results and support field-scoped / partial-match search (upstream #222, #223, #442, #478)
- [x] Update Web UI branding/links for `bitmagnet-ng` and upgrade Angular toolchain

---

## Phase 3: Classifiers, Ingestion & Ecosystem

### Ingestion & Data Exchange

- [x] Bi-directional Prowlarr crawler (ingest torrents from indexers configured in Prowlarr)
- [x] Built-in RSS feed poller with UI configuration
- [x] Improved `/import` endpoint (formal schema, file-list import, async batch progress, optional metadata fetch for bare infohashes — upstream #497)
- [x] Incremental database export/import support

### Classifier & Metadata Expansion

- [x] Pre-persistence classification and malware/bait blocking: drop deceptive executable-dominant releases (`deceptive`) and fake size-bait scams (`claimedSizeBait`) before database persistence, feeding rejected hashes into `blocking.Manager` (adapting `upstream/next` and `BitTrawler/bittrawler`)
- [x] Quick classifier rule fixes: move `.bin` out of `extensions.software` (treat as archive/disk image so `bin`/`cue` video releases aren't misclassified) and evaluate TV episode markers before weak `xxx` keywords (drawing from `BitTrawler/bittrawler`)
- [x] Webhook classifier action (upstream PR #531)
- [x] Improved deterministic release-name parsing (CJK/anime `Title - NN (1080p)` numbering, multi-language season keywords, TMDB alternative titles, TMDB language option #313, language detection #49, name-only classification for fileless imports)
- [x] Optional AI / LLM fallback classifier action (OpenAI-compatible / Ollama endpoint) targeting unclassified (`unknown`) or low-confidence torrents with batching and rate limits (upstream #474, #493)
- [x] Optional additional metadata providers (e.g., OMDb, ThePornDB, MatchLab)

### Servarr & BitTorrent Client Ecosystem

- [x] Torznab fixes: include missing `<link>` tag (upstream #349), permalinks and `<comments>` links (PR #411, `BitTrawler/bittrawler`), daily episode `MM/dd` queries, season-pack prioritization (`PacksFirst`), and ID-search query optimization
- [x] Direct BitTorrent client integrations (qBittorrent and Transmission — upstream PR #301)

---

## Phase 4: Modernization, Docs & Module Identity

- [x] Rename Go module path to `github.com/bitmagnet-ng/bitmagnet-ng` (`go.mod`, internal imports, codegen configs, Dockerfiles, Taskfile, and GoReleaser ldflags)
- [x] Replace `bitmagnet.io` Jekyll docs with VitePress documentation for `bitmagnet-ng` and deploy via GitHub Pages
- [x] Rewrite Web UI frontend with React + Vite + TypeScript + Tailwind CSS / shadcn/ui + TanStack (Router, Query, Table) while keeping `/graphql` API, embedded `/webui` serving, reverse-proxy base path, and existing i18n translations intact
