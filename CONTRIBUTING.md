# Contributing to bitmagnet-ng

Thank you for helping improve **bitmagnet-ng**.

## Drop-In Compatibility Principles

All contributions must preserve drop-in compatibility with existing `bitmagnet` deployments:

- Keep the binary name `bitmagnet`, CLI commands/flags, environment variable names, XDG paths, and HTTP endpoints (`/webui`, `/graphql`, `/torznab`, `/feeds`, `/import`, `/metrics`, `/status`).
- Keep PostgreSQL migrations strictly forward-compatible from upstream `v0.10.x` (PostgreSQL only; SQLite is out of scope).
- Preserve existing upstream MIT copyright notices and credit original upstream PR or fork authors when porting changes.
- Do not use emojis in code, documentation, pull requests, or commit messages.

## Development Prerequisites

- **Go:** version matching [go.mod](go.mod)
- **Bun:** for building and testing the Web UI (`webui/`) and VitePress documentation (`docs/`)
- **PostgreSQL:** version 16 or 17 for database migrations, codegen, and integration tests
- Optional: [Nix](https://nixos.org/) flake (`flake.nix`) and [Task](https://taskfile.dev/) (`Taskfile.yml`)

## Common Verification Commands

Run these checks locally before opening a pull request:

```sh
# Go tests
go test ./...

# Go linter (matches CI version)
golangci-lint run --timeout=10m

# Web UI lint, unit tests, build, and E2E suite
cd webui
bun install --frozen-lockfile
bun run lint
bun run test
bun run build
bun run test:e2e
cd ..

# Documentation build
cd docs
bun install --frozen-lockfile
bun run build
cd ..

# Formatting check across Markdown, YAML, and TypeScript
./webui/node_modules/.bin/prettier --check .
```

If you change GraphQL schemas, GORM models, protobuf definitions, classifier JSON schemas, or Web UI GraphQL queries/translations, regenerate derived outputs:

```sh
task gen
task i18n-extract
```

Note that `webui/dist/` is gitignored and compiled at release/Docker build time.

## Pull Request Process

1. Check [ROADMAP.md](ROADMAP.md) when planning feature work, and update any completed checklist items in the same PR.
2. Keep commits focused, well-scoped, and free of unrelated formatting noise.
3. Open a pull request against `main` and ensure all CI checks (`lint`, `test`, `e2e`, `docs`, `generated`, and CodeQL) pass cleanly.
