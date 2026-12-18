# Prometheus Integration

## Table of Contents

- [1. Overview](#1-overview)
- [2. Probe endpoint](#2-probe-endpoint)
- [3. Usage Example](#3-usage-example)
- [4. Future Enhancements](#4-future-enhancements)

---

## 1. Overview

Rootstock scrapes PDUs in the background and stores the results in the
process-wide metric cache (`internal/metric`). Prometheus reads the cache via
`/probe`; a probe never contacts a PDU.

```
┌─────────────┐          ┌──────────────────────────────┐          ┌─────────┐
│  Prometheus │──scrape─→│ Rootstock /probe             │          │   PDU   │
│   Server    │←─────────│   ↑ reads                    │          │  Device │
└─────────────┘          │ metric cache ←── scrapers ───┼──HTTP───→│         │
                         └──────────────────────────────┘          └─────────┘
```

## 2. Probe endpoint

**Location**: `internal/communication/rest/probe.go`

```text
GET /probe[?from=<RFC3339>]
```

- No parameters: returns the whole cache.
- `from` (optional): drops metrics with a timestamp before `from`, e.g.
  `/probe?from=2026-12-18T10:00:00Z`. An invalid value returns `400`.
- `module` + `target`: proxied to the SNMP exporter, not served from the cache.
- Response: Prometheus text exposition. Metrics sharing a name are grouped into
  one family; every sample carries its scrape timestamp.

Each request registers an unchecked `prometheus.Collector` over the cache in a
fresh registry. `Cache.PrometheusMetrics` renders under the cache lock, so
probes are safe against concurrent scraper updates. Metrics that fail to render
are skipped and logged; the rest are still served.

Other endpoints:

- `GET /metrics` - exporter's own runtime metrics
- `GET /healthz` - liveness
- `GET /ready` - readiness

## 3. Usage Example

```yaml
scrape_configs:
  - job_name: "rootstock"
    scrape_interval: 30s
    metrics_path: /probe
    static_configs:
      - targets: ["rootstock:9220"]
```

## 4. Future Enhancements

- **OpenTelemetry**: OTEL exporters next to the Prometheus endpoint.
