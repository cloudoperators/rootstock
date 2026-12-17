# Design

- [Design](#design)
  - [1. Overview](#1-overview)
    - [1.1 Background](#11-background)
    - [1.2 Problem statement](#12-problem-statement)
    - [1.3 Scope](#13-scope)
  - [2. Requirements](#2-requirements)
    - [2.1 Functional requirements](#21-functional-requirements)
    - [2.2 Scalability](#22-scalability)
    - [2.3 Security](#23-security)
      - [2.3.1 Device access (PDUs)](#231-device-access-pdus)
      - [2.3.2 SCI Prometheus access](#232-sci-prometheus-access)
      - [2.3.3 SCI Netbox access](#233-sci-netbox-access)
      - [2.3.4 Other consumer access](#234-other-consumer-access)
    - [2.4 SLOs, validations, metrics \& alerts](#24-slos-validations-metrics--alerts)
      - [2.4.1 SLOs](#241-slos)
      - [2.4.2 Performance testsuites](#242-performance-testsuites)
      - [2.4.3 Health \& readiness probes](#243-health--readiness-probes)
      - [2.4.4 Observability metrics](#244-observability-metrics)
      - [2.4.5 Alerts](#245-alerts)
  - [3. Service structure](#3-service-structure)
    - [3.1 Scraping layer](#31-scraping-layer)
      - [3.1.1 Redfish manager](#311-redfish-manager)
      - [3.1.2 Redfish scraper](#312-redfish-scraper)
      - [3.1.3 SNMP collector](#313-snmp-collector)
    - [3.2 Processing layer](#32-processing-layer)
      - [3.2.1 Ingestion queue](#321-ingestion-queue)
      - [3.2.2 Processor](#322-processor)
    - [3.3 Emissions layer](#33-emissions-layer)
      - [3.3.1 Result queue](#331-result-queue)
      - [3.3.2 Prometheus collector](#332-prometheus-collector)
      - [3.3.3 OTel exporters](#333-otel-exporters)
  - [4. Communication interfaces](#4-communication-interfaces)
    - [4.1 HTTP server endpoints (rootstock)](#41-http-server-endpoints-rootstock)
      - [4.1.1 Probe](#411-probe)
      - [4.1.2 Metrics, health and readiness](#412-metrics-health-and-readiness)
    - [4.2 Redfish server interface](#42-redfish-server-interface)

## 1. Overview

### 1.1 Background

EU legislation and sustainability goals require real-time datacenter energy
consumption data, broken down to individual consumers.

### 1.2 Problem statement

Rootstock collects sustainability metrics across devices and vendors to track
datacenter sustainability targets:

- energy consumption [kWh]
- power [VA] ([wiki](https://en.wikipedia.org/wiki/AC_power#Apparent_power))
  - apparent
  - reactive
  - active
  - power factor

### 1.3 Scope

Initial scope: energy consumption data from power distribution units (PDUs),
exposed to Prometheus.

Possible future scope:

- per-machine energy consumption (direct measurement or weighted by CPU
  utilisation)
- datacenter-wide consumption, to distribute losses across all devices
- energy consumption for VMs, if possible
- energy consumption for containers, if possible
- all-in-one service from raw-data collection to metric exposure via
  OpenTelemetry (OTel) collectors
- additional OTel collectors for metric emission

## 2. Requirements

### 2.1 Functional requirements

- **PDU discovery and configuration**: static PDU targets; dynamic discovery if
  possible.
- **Asynchronous scraping**: periodically scrape all PDUs via the
  [Redfish protocol](https://redfish.dmtf.org/redfish/schema_index).
- **Ingestion endpoint**: accept metrics from non-Redfish PDUs.
- **Metric processing**: map raw metrics to a standard rootstock schema and
  enrich where possible.
- **Metric exposition**: expose results via Prometheus and further OTel
  collectors.

### 2.2 Scalability

- One rootstock instance per datacenter must handle all its devices.
- Long term: hundreds of devices of various types (PDUs, servers, routers, …).
- Assumption until proven wrong: vertical scaling suffices.
- Concurrency: `scrapers` and `data-processors` run as workers in dedicated
  goroutines.

TODO: implement

### 2.3 Security

#### 2.3.1 Device access (PDUs)

TODO: specify

- credential injection via vault
- current state: credentials per PDU ID in `redfish_pdus.yaml`

#### 2.3.2 SCI Prometheus access

A Kubernetes role restricts the pull-scrape endpoints to requests from the
Prometheus namespace.

TODO: implement

#### 2.3.3 SCI Netbox access

TODO: specify

#### 2.3.4 Other consumer access

TODO: specify

- access keys
- certificates

### 2.4 SLOs, validations, metrics & alerts

SLOs plus validation instruments (testsuites, runtime metrics, alerts).

#### 2.4.1 SLOs

See [SLOs.md](./SLOs.md).

#### 2.4.2 Performance testsuites

TODO (`make test-performance` is a placeholder)

#### 2.4.3 Health & readiness probes

TODO (endpoints exist, see [4.1.2](#412-metrics-health-and-readiness))

#### 2.4.4 Observability metrics

TODO: update

Planned self-monitoring metrics:

- \# monitored Redfish PDUs
- processing time
- queue length

#### 2.4.5 Alerts

TODO

## 3. Service structure

![design](package_architecture.svg)

Rootstock is a cobra CLI with 3 layers: scraping, processing, and metric
emission.

### 3.1 Scraping layer

TODO: add details on implementation

#### 3.1.1 Redfish manager

TODO: add details on implementation (`internal/manager`, not yet wired into
`run`)

#### 3.1.2 Redfish scraper

TODO: add details on implementation (`internal/redfish/scraper.go`, implemented
but not yet wired into `run`)

#### 3.1.3 SNMP collector

TODO: add details on implementation

Current state:

- `/probe` with `module` proxies to an external SNMP exporter.
- `filters_snmp.yaml` (`internal/filters/snmp`) defines metric removals and
  renames; loaded and live-reloaded, not yet applied to proxied responses.

### 3.2 Processing layer

TODO: add details on implementation

#### 3.2.1 Ingestion queue

TODO: add details on implementation

#### 3.2.2 Processor

TODO: add details on implementation

### 3.3 Emissions layer

TODO: add details on implementation

#### 3.3.1 Result queue

TODO: add details on implementation

#### 3.3.2 Prometheus collector

See [prometheus.md](./prometheus.md).

- TODO: consolidate into this section

#### 3.3.3 OTel exporters

TODO: add details on implementation

## 4. Communication interfaces

### 4.1 HTTP server endpoints (rootstock)

Default port `9220` (`--port`).

#### 4.1.1 Probe

```text
GET /probe?target=<pdu-url>&labels=<pdu-id>   # Redfish
GET /probe?target=<host>&module=<module>      # SNMP (proxied)
```

- Prometheus multi-target scrape endpoint.
- `labels` must match a PDU ID key in `redfish_pdus.yaml`.
- Response: Prometheus exposition format with PDU metrics.

#### 4.1.2 Metrics, health and readiness

```text
GET /metrics   # rootstock's own metrics
GET /healthz   # liveness probe
GET /ready     # readiness probe
```

### 4.2 Redfish server interface

Expected REST interface on the Redfish device side.

TODO (current calls: [redfish.md](./redfish.md#session-based-authentication))
