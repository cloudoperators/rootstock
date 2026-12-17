# Prometheus integration

## Table of contents

- [1. Overview](#1-overview)
  - [Architecture](#architecture)
  - [Design principles](#design-principles)
- [2. Components](#2-components)
  - [2.1 Prometheus collector](#21-prometheus-collector)
  - [2.2 Metric definitions](#22-metric-definitions)
  - [2.3 Redfish client integration](#23-redfish-client-integration)
  - [2.4 HTTP server](#24-http-server)
- [3. Prometheus configuration](#3-prometheus-configuration)
- [4. Future enhancements](#4-future-enhancements)

---

## 1. Overview

Rootstock acts as a **Prometheus exporter** that probes PDUs on demand for power
and energy metrics (multi-target probe pattern).

### Architecture

```
┌─────────────┐         ┌──────────────┐         ┌───────────────┐         ┌─────────┐
│  Prometheus │──scrape→│   Rootstock  │──probe─→│ Redfish Client│──HTTP──→│   PDU   │
│   Server    │←────────│   /probe     │←────────│   (on-demand) │←────────│  Device │
└─────────────┘         └──────────────┘         └───────────────┘         └─────────┘
                            ↓
                      Custom Collector
                      (prometheus.Collector)
```

### Design principles

- **Active probing**: each scrape queries the PDU; no background collection in
  the POC.
- **Custom collector**: implements `prometheus.Collector` for on-demand metric
  generation.
- **Redfish**: queries PDU power metrics via the Redfish API.
- **OpenTelemetry (planned)**: OTel Collector integration for broader vendor
  support.

## 2. Components

### 2.1 Prometheus collector

**Location**: `internal/collectors/prometheus/collector.go`

- `Describe(ch chan<- *prometheus.Desc)` — sends the metric descriptors; called
  on registration.
- `Collect(ch chan<- prometheus.Metric)` — probes the PDU and sends fresh
  metrics; called on **every scrape**.

**Probe flow** (per `/probe` request):

```
1. Server looks up credentials for the `labels` PDU ID
2. Server creates a redfish.Client and a Collector, registers it in a temporary registry
3. Registry calls collector.Collect(); mutex acquired
4. redfishClient.GetPERackPDUMetrics(ctx, pduID)   (25s collector timeout)
5. redfishClient.GetPERackPDU(ctx, pduID)
6. NewConstMetric() per non-zero reading, sent via channel
7. Mutex released; registry renders the exposition format
```

Planned: a cache in front of steps 4–5.

**Characteristics**:

- **Stateless**: no caching between scrapes.
- **Synchronous**: scrape duration includes PDU query time.
- **Thread-safe**: mutex serializes `Collect` calls on a collector.

### 2.2 Metric definitions

All metrics are gauges labeled with `pdu_id`; zero readings are skipped.

| Metric name         | Source endpoint         | Description                     | Unit                        |
| ------------------- | ----------------------- | ------------------------------- | --------------------------- |
| `pdu_power_watts`   | `RackPDUs/{id}/Metrics` | Real power consumption          | Watts (W)                   |
| `apparent_va`       | `RackPDUs/{id}/Metrics` | Apparent power                  | Volt-Amperes (VA)           |
| `reactive_var`      | `RackPDUs/{id}/Metrics` | Reactive power                  | Volt-Amperes Reactive (VAR) |
| `power_factor`      | `RackPDUs/{id}/Metrics` | Power factor (efficiency ratio) | Dimensionless (0-1)         |
| `power_capacity_va` | `RackPDUs/{id}`         | Rated maximum apparent power    | Volt-Amperes (VA)           |

### 2.3 Redfish client integration

**Location**: `internal/redfish/client.go` (see [redfish.md](./redfish.md))

- Session management (login/logout) with `X-Auth-Token`
- HTTP requests to Redfish endpoints, JSON decoding
- TLS certificate verification skipped (PDUs ship self-signed certs)

### 2.4 HTTP server

**Location**: `internal/communication/rest/server.go` (chi router, default port
`9220`)

- `GET /probe?target=<pdu-url>&labels=<pdu-id>` — probes one PDU via Redfish
- `GET /probe?target=<host>&module=<module>` — proxied to the SNMP exporter
  (`--snmp-exporter-url`)
- `GET /metrics` — rootstock's own metrics (Go runtime, process)
- `GET /healthz` — liveness probe (200 OK)
- `GET /ready` — readiness probe

## 3. Prometheus configuration

Excerpt of `prometheus.yaml` at the repo root (one of its PDU targets):

```yaml
scrape_configs:
  - job_name: "rootstock"
    scrape_interval: 30s
    metrics_path: /probe
    static_configs:
      - targets: [http://localhost:8000]
        labels:
          pdu_id: "1"
    relabel_configs:
      - source_labels: [__address__]
        target_label: __param_target
      - source_labels: [pdu_id]
        target_label: __param_labels
      - target_label: __address__
        replacement: host.docker.internal:9220
```

## 4. Future enhancements

- **Caching**: part of the design, not in the POC.
- **Concurrent collection**: worker pool for multi-PDU deployments.
- **Context timeouts**: propagate scrape deadlines instead of the fixed
  collector timeout.
