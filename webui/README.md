# bitmagnet-ng Web UI

The bitmagnet-ng web interface is built with React, Vite, TypeScript, Tailwind CSS v4, shadcn/ui, TanStack (Router, Query, Table), Recharts, and i18next.

## Development

```bash
bun install --frozen-lockfile
bun run start
```

The dev server listens on `http://localhost:3334` and proxies `/graphql` and `/feeds` to `http://localhost:3333`.

## Commands

- `bun run build` — Type-check and build production static bundle into `dist/` (embedded by Go via `embed.go`).
- `bun run test` — Run unit and component tests with Vitest.
- `bun run lint` — Run ESLint.
- `bun run graphql:codegen` — Regenerate TypeScript GraphQL types and typed documents from `../graphql/`.
- `bun run i18n:extract` — Validate translation JSON files under `src/lib/i18n/translations/`.
