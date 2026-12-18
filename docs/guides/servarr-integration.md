---
title: Servarr & BitTorrent Clients
description: Connect bitmagnet-ng to Prowlarr, Sonarr, Radarr, qBittorrent, and Transmission via Torznab profiles, season-pack prioritization, and send-to-client actions.
---

# Servarr & BitTorrent Clients

## Torznab / Servarr Integration

**bitmagnet-ng** exposes a Torznab API at `/torznab` compatible with [Prowlarr](https://prowlarr.com/), Sonarr, Radarr, Readarr, Lidarr, and other \*arr applications.

### Adding bitmagnet-ng to Prowlarr

1. Open Prowlarr, click **Add Indexer**, and select **Generic Torznab**.

   ![Prowlarr Add Indexer](/images/prowlarr-1.png)

2. Set the URL to `http://bitmagnet:3333/torznab` (assuming Prowlarr shares the Docker network; otherwise use your reachable host and optional `http_server.base_path`).
3. If [Authentication](/setup/authentication) is enabled, enter a generated user API key in the **API Key** field.
4. Click **Test** and save.

   ![Prowlarr configure bitmagnet](/images/prowlarr-2.png)

### Torznab Enhancements & Profiles

**bitmagnet-ng** includes several Torznab improvements over upstream:

- Valid `<link>` tags, `<comments>` links, and Web UI torrent permalinks (configure `torznab.external_url` so `<comments>` points at your external URL)
- Daily episode `MM/dd` query support
- Optimized IMDb/TMDB ID-search queries
- Configurable named Torznab profiles (`torznab.profiles`) with season-pack prioritization (`packs_first`), compound tag/seeder filtering (`tags`, `required_tags`, `excluded_tags`, `min_seeders`), native unlinked ID-search fallback (`fallback_title_search`), and optional `<torznab:attr name="tag">` output (`include_tags`)

```yaml
torznab:
  external_url: https://bitmagnet.example.com
  profiles:
    - id: packs
      packs_first: true
    - id: clean
      required_tags:
        - armiger-viability-alive-viable
      excluded_tags:
        - armiger-mondrian-failed
        - armiger-dub-raw-or-vernacular
      tags:
        - armiger-lang-english
        - armiger-eng-subs
      min_seeders: 1
      fallback_title_search: true
      include_tags: false
```

Profile filter fields:

- `tags`: OR filter — torrent must match at least one listed tag.
- `required_tags`: AND filter — torrent must carry every listed tag.
- `excluded_tags`: NOT filter — torrent must carry none of the listed tags.
- `min_seeders`: Minimum denormalized seeder count required in `torrent_contents`.
- `fallback_title_search`: On ID queries (`imdbid`/`tmdbid`/`tvdbid`) returning fewer than `limit` items, query unlinked torrents by canonical title/year/`SxxExx` and promote matching `Unknown` (`8000`) items to the target category.
- `include_tags`: Emit sorted `<torznab:attr name="tag" value="..."/>` elements on each `<item>`.

---

## Direct BitTorrent Client Integrations

You can send individual or bulk-selected torrents directly from the **bitmagnet-ng** Web UI (or GraphQL API) to **qBittorrent** or **Transmission**.

### qBittorrent

```yaml
bittorrent:
  timeout: 15s
  qbittorrent:
    enabled: true
    url: http://qbittorrent:8080
    username: admin
    password: your-password
    category: bitmagnet
    save_path: ""
    paused: false
```

### Transmission

```yaml
bittorrent:
  transmission:
    enabled: true
    url: http://transmission:9091/transmission/rpc
    username: transmission
    password: your-password
    download_dir: ""
    paused: false
```

Once configured, configured clients appear in the Web UI action menus and bulk action bar, and you can test connectivity via GraphQL (`bittorrentTestClient`) or the Web UI.
