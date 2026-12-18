---
title: Classifier & Metadata
description: Configure YAML/CEL torrent classification rules, scam blocking, TMDB/OMDb/ThePornDB/MatchLab metadata, webhooks, and OpenAI/Ollama LLM fallback.
---

# Classifier & Metadata

After a torrent is discovered by the DHT crawler, Prowlarr, RSS, or `/import`, the classifier determines its content type, extracts video/release attributes, attaches metadata from local and external providers, applies custom tags, or rejects unwanted releases.

## Pre-Persistence Filtering & Bait Blocking

When `dht_crawler.pre_classify_enabled` is enabled (the default), **bitmagnet-ng** evaluates discovered torrents **before** persisting them to PostgreSQL:

- Drops deceptive executable-dominant releases (`deceptive`) and fake size-bait scams (`claimedSizeBait`)
- Feeds rejected infohashes into the blocking manager so they are not repeatedly re-fetched or stored
- Prevents unwanted bloat from entering the database and job queue in the first place

## YAML/CEL Classifier DSL

The classifier is declared in YAML using [CEL (Common Expression Language)](https://cel.dev/) expressions. **bitmagnet-ng** ships with a [core classifier](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/internal/classifier/classifier.core.yml) that you can extend or override.

### Source Precedence

Classifier sources are loaded and merged in order:

1. Built-in [core classifier](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/internal/classifier/classifier.core.yml)
2. `classifier.yml` in the user's XDG config directory (e.g. `~/.config/bitmagnet/classifier.yml`)
3. `classifier.yml` in the current working directory
4. Inline classifier overrides in `config.yml` / environment variables

Inspect the effective merged classifier with:

```sh
bitmagnet classifier show
```

### JSON Schema

A [JSON Schema for the classifier](https://bitmagnet-ng.github.io/schemas/classifier-1.0.json) is published for editor validation:

```yaml
$schema: https://bitmagnet-ng.github.io/schemas/classifier-1.0.json
```

(The compatibility aliases `https://bitmagnet-ng.github.io/schemas/classifier-0.1.json` and `https://bitmagnet.io/schemas/classifier-0.1.json` remain published and accepted.)

You can also print the schema directly via CLI:

```sh
bitmagnet classifier schema --format json
```

## Workflows, Actions & Conditions

A **workflow** is an ordered list of **actions** executed on each torrent (`default` unless overridden by `classifier.workflow`). Core built-in actions include:

- `set_content_type`, `add_tag`, `delete`, `unmatched`
- `if_else`, `find_match`, `run_workflow`
- `parse_video_content`, `parse_date`
- `attach_local_content_by_id`, `attach_local_content_by_search`
- `attach_tmdb_content_by_id`, `attach_tmdb_content_by_search`
- `attach_omdb_content_by_id`, `attach_omdb_content_by_search`
- `attach_theporndb_content_by_search`
- `attach_matchlab_content_by_search`
- `webhook` — invoke an external HTTP classifier/enricher service
- `classify_external` — invoke one or more pluggable batched external HTTP classifiers (e.g. Armiger or custom sidecars)
- `classify_llm` — invoke an OpenAI-compatible or Ollama LLM fallback

### CEL Environment

Conditions evaluate CEL expressions (or boolean combinators `and`, `or`, `not`) with these variables:

- `torrent`: Current torrent (`bitmagnet.Torrent` protobuf — see [bitmagnet.proto](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/internal/protobuf/bitmagnet.proto))
- `result`: Current classification result (`bitmagnet.Classification`)
- `keywords`: Map of keyword lists compiled to boundary-aware regexes
- `extensions`: Map of file extension lists
- `contentType` / `fileType`: Content and file type enums
- `flags`: Map of configured workflow flags
- `kb`, `mb`, `gb`: Byte-size constants

## Additional Metadata Providers

Beyond TMDB (which supports `tmdb.language` and alternative-title matching), **bitmagnet-ng** supports optional metadata providers that are disabled by default and enabled via `config.yml` or environment variables:

```yaml
omdb:
  enabled: true
  api_key: your-omdb-key

theporndb:
  enabled: true
  api_key: your-tpdb-key

matchlab:
  enabled: true
  api_key: your-matchlab-key
```

When enabled, the core classifier workflow automatically uses OMDb, MatchLab, and ThePornDB alongside local search and TMDB.

## Webhook Classifier Action

Use the `webhook` action in a custom workflow to run arbitrary classification or tagging logic in any language out-of-process over HTTP:

```yaml
$schema: https://bitmagnet-ng.github.io/schemas/classifier-1.0.json
workflows:
  custom:
    - run_workflow: default
    - if_else:
        condition: "result.contentType == contentType.unknown"
        if_action:
          webhook:
            url: "http://classifier-helper:8080/classify"
            method: POST
            timeout: 3s
            on_error: ignore
            apply_response: true
```

Global webhook safety settings in `config.yml`:

- `classifier.webhook.timeout` (default: `5s`)
- `classifier.webhook.max_body_bytes` (default: `65536`)
- `classifier.webhook.allow_private` (default: `true`)
- `classifier.webhook.allowed_hosts`: Optional allowlist of permitted webhook hostnames

## External Classifiers (Armiger & Custom HTTP Sidecars)

Use `classify_external` to integrate fast, batched local or remote HTTP classifiers (such as [Armiger](https://github.com/spencernorton/armiger), custom ONNX/Python sidecars, or release-name parsers) directly into the classification pipeline.

Unlike `classify_llm` (which is a slow, rate-limited fallback at the end of the workflow for remaining `unknown` torrents), `classify_external` runs **early** — right after deterministic rules and `parse_video_content`, and **before** TMDB/OMDb/MatchLab lookups and delete rules. That means:

- Tags and content types are persisted atomically in a single workflow pass without out-of-band GraphQL polling or synthetic `/import` re-ingestion
- Misclassified releases (for example `movie` vs `xxx` or `music`) are corrected or deleted before wasting TMDB requests
- Extracted titles/years/episodes feed directly into local and TMDB matching when `parse_video_content` could not parse them
- Fast local classifiers can optionally opt into pre-persistence filtering (`allow_pre_persist: true`) to block malware or unwanted categories before PostgreSQL insertion

### Single-Provider Setup via Environment Variables (Armiger)

When running Armiger alongside **bitmagnet-ng** in Docker, switch Armiger to stateless HTTP mode (`ARMIGER_CONNECTOR_MODE=http`, `ARMIGER_ENABLE_TORZNAB_PROXY=false`) and point `bitmagnet` at it:

```sh
CLASSIFIER_EXTERNAL_ENABLED=true
CLASSIFIER_EXTERNAL_NAME=armiger
CLASSIFIER_EXTERNAL_PROTOCOL=armiger
CLASSIFIER_EXTERNAL_URL=http://armiger-ultra:8096/v1/bitmagnet/classify
CLASSIFIER_EXTERNAL_BATCH_SIZE=32
CLASSIFIER_EXTERNAL_MAX_BATCH_WAIT=100ms
CLASSIFIER_EXTERNAL_ALLOW_PRE_PERSIST=false
```

The `armiger` protocol adapter supports both the Armiger Bitmagnet connector batch endpoint (`/v1/bitmagnet/classify`, sending `applyMutations: false` with `torrents` including `files`, `seeders`, and `leechers`, and surfacing `mondrianPassed: false` as `armiger-mondrian-failed`) and the standalone Armiger HTTP server (`/v1/classify`, also surfacing `junk: "junk"` as `armiger-junk` and deleting `disguised_executable: true`). It automatically emits `remove_tag_prefixes: ["armiger-"]` so stale `armiger-*` tags (such as viability transitions) are replaced cleanly on reprocess.

External providers also support:

- `delete_tags` (env `CLASSIFIER_EXTERNAL_DELETE_TAGS`): Automatically delete/pre-block any torrent receiving a matching tag (for example `armiger-mondrian-failed,armiger-junk`).
- `replace_tag_prefixes` (env `CLASSIFIER_EXTERNAL_REPLACE_TAG_PREFIXES`): Replace existing tags matching the given prefix(es) when a provider classifies successfully without error.

### Multi-Provider Configuration (`config.yml`)

Configure multiple external classifiers in execution order under `classifier.external.providers`:

```yaml
classifier:
  external:
    timeout: 5s
    batch_size: 32
    max_batch_wait: 100ms
    max_concurrent_requests: 4
    allow_private: true
    providers:
      - name: armiger
        protocol: armiger
        url: http://armiger-ultra:8096/v1/bitmagnet/classify
        allow_pre_persist: true
        overwrite_content_type: true
        overwrite_base_title: false
      - name: custom_parser
        protocol: bitmagnet
        url: http://custom-classifier:8080/classify
        api_key: optional-bearer-token
        min_confidence: 0.7
        on_error: ignore
```

Supported protocols:

- `bitmagnet` (default): Batched JSON protocol (`{"items": [{"index": 0, "torrent": ..., "classification": ...}]}` -> `{"results": [{"index": 0, ...}]}`), also accepting a flat single-object response when `batch_size: 1`.
- `armiger`: Native adapter for Armiger `/v1/bitmagnet/classify` (batched) and `/v1/classify` (single-item).
- `webhook`: Single-item legacy webhook request/response shape.

### Workflow Action (`classify_external`)

The core workflow runs all enabled external classifiers automatically when `flags.external_classifiers_enabled` is `true`. In custom workflows, `classify_external` supports three forms:

```yaml
workflows:
  custom:
    - classify_external # run all configured providers in order
    - classify_external: armiger # run a specific named provider
    - classify_external:
        provider: custom_parser
        on_error: ignore
        min_confidence: 0.75
        overwrite_content_type: true
        overwrite_base_title: false
        allow_pre_persist: false
```

### Standard `bitmagnet` Batch Request & Response Contract

Each `POST` request with `protocol: bitmagnet` sends:

```json
{
  "items": [
    {
      "index": 0,
      "torrent": {
        "info_hash": "0123456789abcdef0123456789abcdef01234567",
        "name": "Example.Movie.2024.1080p.mkv",
        "base_name": "Example.Movie.2024.1080p",
        "size": 2000000000,
        "files_status": "single",
        "extension": "mkv",
        "seeders": 42,
        "leechers": 5
      },
      "classification": {
        "content_type": "movie",
        "base_title": "Example Movie",
        "year": 2024
      }
    }
  ]
}
```

Respond with `{"results": [...]}` containing any subset of fields to apply per index:

```json
{
  "results": [
    {
      "index": 0,
      "content_type": "movie",
      "base_title": "Example Movie",
      "year": 2024,
      "episodes": "S01E01",
      "languages": ["en"],
      "add_tags": ["verified-release"],
      "remove_tags": ["needs-review"],
      "remove_tag_prefixes": ["custom-prefix-"],
      "delete": false,
      "unmatched": false,
      "confidence": 0.95
    }
  ]
}
```

## Optional AI / LLM Fallback Classifier

**bitmagnet-ng** includes an opt-in `classify_llm` action that calls any OpenAI-compatible chat completions endpoint (including local Ollama instances). In the core workflow, it runs **only** as a fallback on unclassified (`unknown`) or low-confidence torrents — never on the hot path of every crawled torrent.

```yaml
classifier:
  llm:
    enabled: true
    base_url: http://localhost:11434/v1
    api_key: ""
    model: llama3.2
    min_confidence: 0.7
    batch_size: 8
    max_batch_wait: 250ms
    max_concurrent_requests: 2
    rate_limit: 500ms
    timeout: 30s
```

## Practical Examples

### Auto-Delete Specific Content Types

```yaml
flags:
  delete_content_types:
    - comic
    - software
    - xxx
```

To auto-delete adult content quickly via environment variable:

```sh
CLASSIFIER_DELETE_XXX=true
```

### Auto-Delete by Banned Keywords

```yaml
keywords:
  banned:
    - my-banned-keyword
```

### Add Custom Tags by File Extension & Keyword

```yaml
$schema: https://bitmagnet-ng.github.io/schemas/classifier-1.0.json
extensions:
  interesting_documents:
    - doc
    - docx
    - pdf
keywords:
  interesting_documents:
    - manual
    - handbook
workflows:
  custom:
    - run_workflow: default
    - if_else:
        condition: "torrent.files.filter(f, f.extension in extensions.interesting_documents && f.basePath.matches(keywords.interesting_documents)).size() > 0"
        if_action:
          add_tag: interesting-documents
```

Activate the custom workflow with `CLASSIFIER_WORKFLOW=custom` (or `classifier.workflow: custom`).

To apply classifier changes to existing torrents, see [Reprocess & Reclassify](/guides/reprocess-reclassify).
