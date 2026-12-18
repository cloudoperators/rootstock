<!--
SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
SPDX-License-Identifier: Apache-2.0
-->

# rootstock Helm chart

Helm chart for [rootstock](https://github.com/cloudoperators/rootstock), a
data-center energy/power telemetry collector that scrapes Redfish targets and
exposes the cached metrics to Prometheus on `/probe`. Compatible with
[Greenhouse](https://github.com/cloudoperators/greenhouse) plugins (see
`k8s_configuration/plugindefinition.yaml`).

## Install

```bash
# Inline credentials (chart renders the Secret) — for local / self-contained runs:
helm install rootstock k8s_configuration/chart \
  --set 'redfish.access.pdu1.username=redfish' \
  --set 'redfish.access.pdu1.password=s3cr3t'

# Pre-created Secret (recommended for production):
helm install rootstock k8s_configuration/chart \
  --set rootstock.redfish.existingSecret=rootstock-redfish
```

### Local testing on kind

From the repository root the Makefile wires up a full local environment (build +
load image, deploy a DMTF Redfish mockup, create the Secret, install the chart):

```bash
make kind-up        # create cluster + deploy
make kind-validate  # port-forward and probe the pod
make kind-delete    # tear down
```

`helm test rootstock -n rootstock` runs an in-cluster smoke test against
`/healthz` and `/ready`.

## Redfish credentials

rootstock reads per-PDU credentials from a read-only mounted file at
`<rootstock.config.folder>/redfish_pdus.yaml`, watched (fsnotify) and
hot-reloaded on change. Credentials are never passed as environment variables.

Provide them one of two ways:

| Mode            | Value                                      | Use case                                        |
| --------------- | ------------------------------------------ | ----------------------------------------------- |
| Existing Secret | `rootstock.redfish.existingSecret: <name>` | Production; Secret managed externally.          |
| Inline          | `redfish.access: {pdu1: {...}}`            | Local / self-contained; chart renders a Secret. |

Either way the Secret must hold a `redfish_pdus.yaml` key in this format:

```yaml
pdu1:
  username: redfish
  password: changeThis
```

For Greenhouse, prefer `rootstock.redfish.existingSecret` (pre-create the Secret
in the namespace), or set `redfish.access` via `optionValues` if the Plugin
operator supports map values.

## Metric filters

### Redfish

The Redfish metric filter definition (which Redfish routes to scrape per
manufacturer, and how responses become metrics) is set via the `redfish.filters`
value, keyed by manufacturer. The chart wraps it under `filters.redfish`,
renders it into the `<release>-redfish-filters` ConfigMap and mounts it as
`<rootstock.config.folder>/filters_redfish.yaml`; rootstock watches the file and
reloads the rules on change.

The chart ships no rules (`redfish.filters: {}`); rootstock starts but logs a
warning until rules are provided, e.g.:

```yaml
redfish:
  filters:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
            help: "Total PDU power consumption in watts"
            labels:
              id: .Id
```

The manufacturer key (`Panduit`) must match the `manufacturer` parameter of a
probe request.

### SNMP

The SNMP translation layer is set via the `snmp.filters` value. The chart
renders it into the `<release>-snmp-filters` ConfigMap and mounts it as
`<rootstock.config.folder>/filters_snmp.yaml`; rootstock watches the file and
reloads the rules on change. Unlike the Redfish filters, the document has no
protocol or `filters` wrapper: `remove` and `rename` are top-level keys. The
`remove` part lists metrics and labels to drop; the `rename` part lists metric
keys and label keys to rename. The chart ships no rules (`snmp.filters: {}`).

```yaml
snmp:
  filters:
    remove:
      # Drop these metrics entirely, by their (pre-rename) key.
      metrics:
        - pduMonPduNumber
        - pdu_identifier

      # Drop these labels. A label under `all` is removed from every metric; a
      # label under a metric key is removed only from that metric.
      labels:
        all:
          - pduOutRS
        breaker_circuit_id:
          - breaker_circuit_id
        pduName:
          - pduName

    rename:
      # Rename metric keys: old -> new. Applied last.
      metrics:
        breaker_circuit_id: pdu_breaker_info
        pdu3PhkWhAgg: pdu_energy_kwh_total

      # Rename label keys: old -> new. `all` applies to every metric; a metric key
      # scopes the rename to that metric. Applied before metric-key renames, so the
      # scoping key below is the ORIGINAL metric key.
      labels:
        all:
          pduOutPduNumber: pdu
          pduOutNumber: outlet
        breaker_circuit_id:
          pduP2BrCktMonPduNumber: pdu
          pduP2BrCktMonBrCctNumber: breaker
          pduP2BrCktMonBrCctPhases: phases
          pduP2BrCktMonBrCctBreakerOutletMap: outlet_map
```

## Values

See [`values.yaml`](./values.yaml) for the full list. Key options:

| Key                                | Default                            | Description                                     |
| ---------------------------------- | ---------------------------------- | ----------------------------------------------- |
| `image.repository`                 | `ghcr.io/cloudoperators/rootstock` | Image repository.                               |
| `image.tag`                        | `""` (chart version)               | Image tag.                                      |
| `rootstock.redfish.existingSecret` | `""`                               | Pre-created Secret holding credentials.         |
| `redfish.access`                   | `{pdu1: {username, password}}`     | Inline per-PDU credentials (renders a Secret).  |
| `redfish.filters`                  | `{}` (no rules)                    | Redfish filters (`filters_redfish.yaml`).       |
| `snmp.filters`                     | `{}` (no rules)                    | SNMP translation layer (`filters_snmp.yaml`).   |
| `rootstock.config.folder`          | `/config`                          | Mount dir for config and credentials.           |
| `rootstock.port`                   | `9220`                             | Container port.                                 |
| `rootstock.log.level`              | `debug`                            | Log level (`debug`, `info`, `warn`, `error`).   |
| `rootstock.scrape.timeout`         | `30s`                              | Upstream Redfish scrape timeout.                |
| `service.type` / `service.port`    | `ClusterIP` / `9220`               | Service exposure.                               |
| `serviceMonitor.enabled`           | `false`                            | Create a Prometheus Operator ServiceMonitor.    |
| `rootstock.snmp.enabled`           | `true`                             | Deploy the SNMP exporter (separate Deployment). |
| `rootstock.snmp.existingSecret`    | `""`                               | Pre-created Secret holding SNMP `auths`.        |
| `snmp.auths`                       | `{public_v2: {...}}`               | Inline SNMP `auths` (renders a Secret).         |

## Endpoints

rootstock serves `/healthz`, `/ready`, `/metrics`, and `/probe` on
`rootstock.port` (default 9220). `/probe` returns the whole metric cache;
`/probe?from=<RFC3339>` drops metrics older than the given timestamp.

## SNMP exporter (optional separate deployment)

When `rootstock.snmp.enabled=true`, a Prometheus SNMP exporter is deployed as a
**separate deployment** on port `9116`, serving
`/snmp?target=<device>&module=<module>`. It has its own Service at
`<release-name>-snmp-exporter:9116`:

```bash
# Access via the Service
kubectl port-forward -n rootstock svc/rootstock-snmp-exporter 9116:9116
curl "http://localhost:9116/snmp?target=192.168.1.1&module=if_mib"
```

The exporter loads its config from two files passed via separate `--config.file`
flags (snmp_exporter merges them):

- **`modules`** — defined inline under `snmp.config` in `values.yaml`
  (non-sensitive OID/metric definitions), rendered into the `snmp-config`
  ConfigMap as `modules.yaml`.
- **`auths`** — credentials, read from a Secret (key `auths.yaml`) and never
  stored in the ConfigMap. Mirroring the Redfish credentials, supply them one of
  two ways:

  | Mode            | Value                                   | Use case                                        |
  | --------------- | --------------------------------------- | ----------------------------------------------- |
  | Existing Secret | `rootstock.snmp.existingSecret: <name>` | Production; Secret managed externally.          |
  | Inline          | `snmp.auths: {public_v2: {...}}`        | Local / self-contained; chart renders a Secret. |

  With the inline mode the chart renders `<release>-snmp-auth`. An existing
  Secret must hold a complete document with a top-level `auths` section under
  the `auths.yaml` key (snmp_exporter v0.26+ requires it):

  ```yaml
  auths:
    public_v2:
      community: public
      version: 2
  ```

  The Greenhouse dev workflow (`hack/greenhouse/plugin_control.sh`) pre-creates
  the `rootstock-snmp-auth` Secret from `.snmp.auths` in its `--values` file
  (falling back to the chart default) and sets `rootstock.snmp.existingSecret`
  accordingly.
