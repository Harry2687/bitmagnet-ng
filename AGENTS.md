# AGENTS.md — bitmagnet-ng

## Project Identity

- **Repository:** `bitmagnet-ng/bitmagnet-ng` (standalone continuation of `bitmagnet-io/bitmagnet`, MIT licensed)
- **Git remotes:** `origin` -> `bitmagnet-ng/bitmagnet-ng`, `upstream` -> `bitmagnet-io/bitmagnet`
- **Goal:** Consolidate stalled community PRs, downstream fork stability/performance fixes, and unimplemented upstream roadmap features while remaining a **drop-in replacement** for `bitmagnet`.

## Drop-In Compatibility Rules

- Keep the binary name `bitmagnet`, CLI flags, XDG config/data paths (`~/.config/bitmagnet`, `~/.local/share/bitmagnet`), environment variable names, and HTTP endpoints (`/webui`, `/graphql`, `/torznab`, `/import`, `/metrics`).
- Keep PostgreSQL migrations forward-compatible from upstream `v0.10.x`.
- Go module path is `github.com/bitmagnet-ng/bitmagnet-ng` (renamed from `github.com/bitmagnet-io/bitmagnet` in Phase 4); binary name remains `bitmagnet`.
- Keep `REGISTRY_IMAGE` in `.github/workflows/ghcr.yml` explicitly lowercase (`ghcr.io/bitmagnet-ng/bitmagnet-ng`).

## Architecture & Scope Decisions

- **Database:** PostgreSQL only (do not add SQLite).
- **Web UI:** React 19 + Vite + TypeScript + Tailwind CSS v4 / shadcn/ui + TanStack (Router, Query, Table) + Recharts + i18next + Vitest, built with Bun into `webui/dist` and embedded into the Go binary.
- **Plugins:** Stay on native Go modules (`main` architecture) with YAML/CEL workflows and webhook actions. WASM (`wazero`) plugin hosting is deferred indefinitely.
- **Out of scope:** SQLite, Real-Debrid `/instantAvailability` (disabled upstream by RD), I2P overlay transport.
- **AI / LLM classifiers:** Opt-in Phase 3 fallback action (OpenAI-compatible / Ollama) scoped to `unknown`/low-confidence torrents, never on the hot path of every crawled torrent.

## Roadmap Tracking

- The full phased feature checklist lives in `ROADMAP.md`.
- Always check `ROADMAP.md` before planning new features, and update its checkboxes (`[x]`) and notes when completing roadmap items.

## Development & Verification

- Use `Taskfile.yml` / Nix dev shell conventions matching `.github/workflows/checks.yml`:
  - Go tests: `go test ./...`
  - Go lint: `golangci-lint run --timeout=10m` (must use Go version from `go.mod` when using `golangci-lint v2.4.0`)
  - Formatting: Prettier checks Markdown/YAML/TS files (`prettier --check .`); ensure blank lines after Markdown headings before lists.
  - Codegen & Web UI: if GraphQL schema, GORM models, protobufs, classifier schema, or `webui/src/` change, regenerate outputs (`graphql:codegen`, `i18n:extract`, etc.) so the `generated` CI job stays clean. Compiled `webui/dist/` bundles are gitignored and built via Bun at Docker/release time.
- Preserve upstream MIT copyright notices and credit original PR/fork authors when porting changes.
- Do not use emojis in code, docs, PRs, or commit messages.
