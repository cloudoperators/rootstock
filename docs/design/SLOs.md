# Service level objectives (draft — indicators only, targets pending)

> **Status:** defines the _indicators_ (SLIs) for the planned asynchronous,
> cache-backed collection architecture. SLO targets (percentages, latency
> budgets, evaluation windows) are undecided and required before these become
> actionable SLOs.
>
> Not implemented yet: performance tests, runtime SLO instrumentation,
> cache-backed probe serving.

## Table of contents

- [Service level objectives (draft — indicators only, targets pending)](#service-level-objectives-draft--indicators-only-targets-pending)
  - [Table of contents](#table-of-contents)
  - [Monitoring during development](#monitoring-during-development)
  - [Monitoring during runtime](#monitoring-during-runtime)
  - [Concrete SLOs](#concrete-slos)
    - [Metric freshness](#metric-freshness)
    - [Collection success rate](#collection-success-rate)
    - [Device coverage](#device-coverage)
    - [Probe endpoint availability](#probe-endpoint-availability)
    - [Probe response latency (p95)](#probe-response-latency-p95)

## Monitoring during development

Standardised performance tests run before every release to catch regressions.
They replay load and PDU response patterns and check processing logic and
latency.

## Monitoring during runtime

All [SLOs](#concrete-slos) are monitored at runtime and exposed as Prometheus
metrics on rootstock's `/metrics` endpoint.

## Concrete SLOs

Cover asynchronous collection, ideally each aspect separately for cleaner
debugging signals:

- metrics scraping
- temporary storage
- metrics serving

### Metric freshness

`The percentage of configured devices whose cached metrics are no older than 2 × collection_interval.`

> **Pending:** target percentage, evaluation window, and the config key /
> default value for `collection_interval`.

Detects a collection loop that silently breaks or falls behind (which indirectly
breaks availability).

### Collection success rate

`The percentage of collection attempts (per device, per interval) that complete without error.`

> **Pending:** target percentage, evaluation window.

Per-device scraping reliability; identifies problematic devices in the fleet.

### Device coverage

`The percentage of configured devices that have had at least one successful collection in the last N × collection_interval.`

> **Pending:** value of N, target percentage, evaluation window, and the config
> key / default value for `collection_interval`.

Identifies permanently unavailable devices.

### Probe endpoint availability

`The percentage of /probe requests that return HTTP 200 with well-formed Prometheus text exposition.`

> **Pending:** target percentage, evaluation window.

Serving side. Responses come from cache, so expect a value close to 1.

### Probe response latency (p95)

`The p95 latency of /probe responses is below T ms.`

> **Pending:** value of T (ms), evaluation window.

Serving side. Cache-backed responses should be very fast; spikes point to
serialization pressure, GC pauses, or lock contention on the in-memory store —
distinct from collection latency.
