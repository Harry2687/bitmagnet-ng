---
title: Text Search & Saved Searches
description: Search syntax, field-scoped queries, numeric filters, bulk actions, and custom feeds in bitmagnet-ng
---

# Text Search & Saved Searches

**bitmagnet-ng** uses PostgreSQL full-text search paired with faceted filtering, numeric range constraints, matched-file highlighting, and saved search feeds.

## Text Search Operators

### Quotes (Exact Phrase)

Unquoted terms match records containing all terms in any order. Wrap terms in quotes to require exact order:

- `"fat cats and sad rats"` matches that exact phrase
- `"steamboat willie" 1928` matches the phrase along with the year `1928`

### Followed By (`.`)

The `.` operator specifies word order without quotes: `apple . orange` matches records where `apple` is followed by `orange`.

### OR (`|`)

`apple | orange` matches records containing either `apple` or `orange`.

### Negation (`!`)

`orange !apple` matches records containing `orange` and excluding `apple`.

### Wildcard Suffix (`*`)

`appl*` matches terms starting with `appl` (`apple`, `application`, `appliance`). Wildcards apply as suffixes only.

### Parentheses

Group operators to control precedence, for example `"banana split" | (apple !toffee)`.

### Normalization & Forgiving Parsing

Search is case-insensitive and ASCII-normalized (for example `cafe` matches `café`, and simplified/traditional Chinese variants normalize consistently). Unclosed quotes or incomplete operators are handled gracefully rather than throwing syntax errors.

## Field-Scoped Search, Partial Match & Matched Files

In the Web UI and GraphQL API, searches can target specific fields and display which torrent files matched your query:

- **Search scopes:** Restrict queries to torrent names, file paths, or full combined metadata, with optional partial-match search mode.
- **Matched file names:** Search results highlight matching file paths directly inside each result row so multi-file releases are easy to verify without expanding every file list.

## Numeric Range Filters & Sort Persistence

Beyond categorical facets (content type, source, language, resolution, video source, codec, tags), **bitmagnet-ng** supports numeric range filters in both the Web UI and GraphQL API:

- **Size range** (min/max bytes)
- **Seeders range** (min/max seeders)
- **Published / first-seen date range**

The Web UI also persists your selected **Order by** sort preference across sessions.

## Bulk Actions & On-Demand Peer Refresh

- **Cross-page bulk actions:** Apply tag additions/removals, reprocessing, deletion, or send-to-BitTorrent-client actions across **all results matching the current search**, not just the visible page.
- **On-demand peer refresh:** Trigger an immediate BEP 33 scrape refresh for selected torrents and inspect `peersUpdatedAt` timestamps directly in the Web UI.

## Saved Searches & Custom Feeds

Any search query and filter combination can be saved as a **Saved Search** in the Web UI (or via GraphQL):

- Re-run saved searches in one click from the Web UI.
- Optionally expose a saved search as a custom RSS feed at `/feeds/:slug` (enabled by the `feeds` HTTP server option).
- When authentication is enabled, feed endpoints accept API keys via `?apikey=<key>` or `X-Api-Key` headers.
