# Security Policy

## Supported Versions

Security fixes and dependency updates are published on the latest stable release series:

| Version    | Supported |
| ---------- | --------- |
| `1.x`      | Yes       |
| `0.14.x`   | Critical  |
| `< 0.14.0` | No        |

## Reporting a Vulnerability

Please **do not** report security vulnerabilities in public GitHub issues.

Report potential security issues privately through GitHub Security Advisories:

- [Open a private security advisory](https://github.com/bitmagnet-ng/bitmagnet-ng/security/advisories/new)

Include as much detail as possible to reproduce the issue (affected version, configuration, proof-of-concept request/payload, and potential impact). We aim to acknowledge reports within 72 hours and coordinate a fix before public disclosure.

## Deployment Hardening Recommendations

- Enable built-in authentication (`auth.enabled: true`) or reverse-proxy authentication (`auth.proxy.enabled: true`) before exposing the HTTP server beyond localhost.
- Set an explicit `auth.jwt_secret` and restrict `http_server.cors.allowed_origins` on internet-facing deployments.
- Leave `/debug/pprof` disabled (excluded from `http_server.options: ["*"]` by default) in production environments.
