---
title: Observability & Telemetry
description: Prometheus metrics, Grafana dashboards, structured logs, and Go pprof profiling in bitmagnet-ng
---

# Observability & Telemetry

## Prometheus & Grafana Stack

**bitmagnet-ng** exposes Prometheus metrics at `/metrics` and ships with ready-to-use observability configurations in the repository:

- See the optional observability services in [docker-compose.yml](https://github.com/bitmagnet-ng/bitmagnet-ng/blob/main/docker-compose.yml)
- See Grafana, Prometheus, Loki, and Pyroscope configuration files and provisioned dashboards in [observability/](https://github.com/bitmagnet-ng/bitmagnet-ng/tree/main/observability)

![Grafana dashboard](/images/grafana-1.png)

Included observability components:

- [Grafana](https://grafana.com/oss/grafana/) — Dashboards and visualization
- [Grafana Alloy](https://grafana.com/docs/alloy/latest/) — Metrics and log collection (configured via `observability/grafana-alloy.config.alloy`)
- [Prometheus](https://prometheus.io/) — Time-series metrics storage
- [Loki](https://grafana.com/oss/loki/) — Log aggregation (pairs with `log.file_rotator.enabled: true` or `log.json: true`)
- [Pyroscope](https://pyroscope.io/) — Continuous profiling
- [Postgres exporter](https://github.com/prometheus-community/postgres_exporter) — PostgreSQL metrics

## Profiling with `pprof`

**bitmagnet-ng** can expose Go [`net/http/pprof`](https://pkg.go.dev/net/http/pprof) endpoints at `/debug/pprof/*`.

Because profiling endpoints can expose sensitive runtime information, `pprof` is **disabled by default** and excluded from the wildcard `http_server.options: ["*"]`.

To opt in, explicitly include `pprof`:

```sh
HTTP_SERVER_OPTIONS=*,pprof
```

Or in `config.yml`:

```yaml
http_server:
  options:
    - "*"
    - pprof
```

Once enabled, collect profiles with `go tool pprof`:

```sh
go tool pprof http://localhost:3333/debug/pprof/heap
```
