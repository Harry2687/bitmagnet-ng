---
title: Authentication & Access Control
description: Built-in users, API keys, RBAC roles, and reverse-proxy header authentication in bitmagnet-ng
---

# Authentication & Access Control

**bitmagnet-ng** includes optional built-in authentication with role-based access control (`read_only` and `admin`), user-scoped API keys for Torznab/GraphQL/import clients, and reverse-proxy header authentication for SSO providers such as Authelia, Authentik, or Traefik ForwardAuth.

Authentication is disabled by default (`auth.enabled: false`) to preserve drop-in compatibility with existing local deployments.

## Enabling Built-In Authentication

Configure `auth.*` in `config.yml` or via environment variables:

```yaml
auth:
  enabled: true
  jwt_secret: replace-with-a-long-random-secret
  token_duration: 168h
  allow_anonymous_read: false
  initial_admin_username: admin
  initial_admin_password: change-me
```

Key options:

- `auth.enabled` (default: `false`): Enables authentication across the Web UI, GraphQL API, Torznab, `/import`, and `/feeds`.
- `auth.jwt_secret`: HMAC signing secret for session tokens. Always set a persistent random secret in production so sessions survive restarts.
- `auth.token_duration` (default: `168h`): Lifetime of issued JWT session tokens.
- `auth.allow_anonymous_read` (default: `false`): When `true`, unauthenticated requests may perform read-only queries while mutations and admin actions still require authentication.
- `auth.initial_admin_username` / `auth.initial_admin_password`: Bootstraps an initial admin account on startup when no users exist yet. If left unset, the Web UI prompts you to create the initial admin user on first visit.

## Session Storage & Token Revocation

When signing in via the Web UI, the issued HS256 JWT is stored in browser `localStorage` and sent as `Authorization: Bearer <token>`.

Previously issued JWTs are invalidated immediately in the following events:

- **Sign out (`POST /auth/logout`):** The Web UI calls `POST /auth/logout` with the active bearer token before clearing local storage, revoking that token's unique `jti` on the server until expiration.
- **Password change / admin password reset:** Updating a user's password advances `updated_at` and invalidates all earlier JWTs for that user.
- **Role change or account disable/deletion:** Disabling or changing a user's role immediately invalidates prior tokens on the next authenticated request.

For stateless headless integrations (Prowlarr, Sonarr, Radarr, `/import`), use revocable scoped **API Keys** rather than short-lived login JWTs.

## Roles & Permissions

- **`read_only`**: Can browse/search torrents, view files and details, and use read-only API/Torznab endpoints.
- **`admin`**: Full access, including deleting/reprocessing/tagging torrents, managing saved searches, RSS feeds, Prowlarr sync, BitTorrent client actions, bulk operations, and managing users and API keys.

## Managing Users & API Keys via CLI

Use `bitmagnet auth` subcommands to manage accounts directly from the command line:

```sh
# Create a user
bitmagnet auth create-user --username alice --password secret --role read_only

# List users
bitmagnet auth list-users

# Update a user's password or role
bitmagnet auth set-password --username alice --password new-secret
bitmagnet auth set-role --username alice --role admin

# Create an API key for Torznab / scripts
bitmagnet auth create-api-key --username alice --name prowlarr

# Delete a user
bitmagnet auth delete-user --username alice
```

Users and API keys can also be managed from the Web UI when signed in as an admin.

## Using API Keys

API keys authenticate headless clients (Prowlarr, Sonarr, Radarr, `/import` scripts, and GraphQL clients):

- **HTTP Header:** `X-Api-Key: <key>` or `Authorization: Bearer <key>`
- **Torznab / Feeds query parameter:** `?apikey=<key>` (standard for Prowlarr/Sonarr/Radarr)

## Reverse-Proxy Header Authentication

If you already terminate authentication in a reverse proxy (Authelia, Authentik, Caddy, Nginx, Traefik), you can delegate user identity to trusted proxy headers:

```yaml
auth:
  enabled: true
  proxy:
    enabled: true
    trusted_proxies:
      - 127.0.0.1/32
      - 172.18.0.0/16
    user_header: Remote-User
    groups_header: Remote-Groups
    role_header: Remote-Role
    default_role: read_only
    admin_users:
      - harry
    admin_groups:
      - admins
    auto_provision: true
```

::: warning Always restrict `trusted_proxies`
Only requests arriving from CIDRs listed in `auth.proxy.trusted_proxies` have their proxy headers honored. Never trust proxy headers from untrusted networks or open ports.
:::

Proxy options:

- `auth.proxy.user_header` (default: `Remote-User`): Header supplying the authenticated username.
- `auth.proxy.groups_header` / `auth.proxy.role_header`: Optional headers used to determine role assignment.
- `auth.proxy.admin_users` / `auth.proxy.admin_groups`: Usernames or groups granted the `admin` role.
- `auth.proxy.default_role` (default: `read_only`): Role assigned when a user does not match admin criteria.
- `auth.proxy.auto_provision` (default: `false`): Automatically create local user records for newly seen proxy-authenticated users.
