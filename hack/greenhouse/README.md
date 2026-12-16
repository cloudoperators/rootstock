<!--
SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
SPDX-License-Identifier: Apache-2.0
-->

# Greenhouse local dev environment

Scripts to manage a local Greenhouse-in-kind environment for rootstock:

| Script              | Purpose                                                      |
| ------------------- | ------------------------------------------------------------ |
| `control.sh`        | Create or delete the Greenhouse dev environment              |
| `plugin_control.sh` | Create or delete the rootstock PluginDefinition (and Plugin) |

Makefile targets wrap the scripts:

```bash
make greenhouse-create        # control.sh create
make greenhouse-plugin        # plugin_control.sh create
make greenhouse-plugin-full   # plugin_control.sh create --with-plugin
make greenhouse-plugin-delete # plugin_control.sh delete
make greenhouse-up            # greenhouse-create + greenhouse-plugin-full
make greenhouse-delete        # control.sh delete
```

## Quick start

```bash
# 1. Bootstrap Greenhouse-in-kind (admin + remote clusters, zot registry, demo org).
make greenhouse-create

# 2. Apply the PluginDefinition (chart only, no image needed).
make greenhouse-plugin

# 3. Full end-to-end: also deploy the Plugin (needs the image and tmp/local_values.yaml).
make docker-build
make greenhouse-plugin-full

# 4. Tear down when done.
make greenhouse-plugin-delete
make greenhouse-delete
```

## control.sh

Bootstraps or tears down the local Greenhouse dev environment.

```text
Usage: control.sh [--debug] <command> [OPTIONS]

Commands:
  create    Clone Greenhouse and run its make setup targets.
  delete    Delete the kind clusters, registry container, and workdir.
```

### create

Runs these steps in order:

1. **Preflight** — checks that `docker`, `kind`, `kubectl`, `git`, `make` are
   available and the Docker daemon is reachable.
2. **Port check** — ensures host port 5000 is free for the local registry. A
   stale `registry` container from a previous run is removed automatically. On
   macOS, AirPlay Receiver occupies port 5000 by default; the script detects
   this and prints instructions to disable it.
3. **Fetch Greenhouse** — shallow-clones the pinned ref into
   `tmp/greenhouse/setup/`. Reuses an existing clone if it is already at the
   right ref.
4. **Bootstrap** — runs the Greenhouse make setup targets (default
   `setup-manager setup-demo`, see `--setup-targets`) inside the clone, bringing
   up the admin + remote kind clusters, cert-manager, Flux, the Greenhouse
   manager, the local zot registry, and the demo Organization. The
   `setup-dashboard` target is skipped by default — it is not needed for
   PluginDefinition verification and is flaky locally.

```bash
# Override the pinned Greenhouse version:
GREENHOUSE_REF=v0.18.0 hack/greenhouse/control.sh create
hack/greenhouse/control.sh create --ref v0.18.0
```

### delete

Deletes both kind clusters, the `registry` Docker container, and the
`tmp/greenhouse/setup/` workdir.

```bash
hack/greenhouse/control.sh delete
```

## plugin_control.sh

Creates or deletes the rootstock
[`PluginDefinition`](../../k8s_configuration/plugindefinition.yaml) (and
optionally the `Plugin`) in a running Greenhouse dev environment. Run
`control.sh create` first.

```text
Usage: plugin_control.sh <create|delete> [OPTIONS]
```

### create

Runs these phases in order:

0. **Preflight** — checks required tools (`docker`, `kind`, `kubectl`, `helm`,
   `yq`, `go`, `git`, `jq`), the local registry container, and the source files.
1. **Publish chart** — runs `make helm-release` to push the chart at `VERSION`
   to `oci://localhost:5000/cloudoperators/rootstock/charts`, then invalidates
   the Flux HelmChart cache so re-runs pull the fresh artifact.
2. **Apply PluginDefinition** — applies a temp copy of `plugindefinition.yaml`,
   pointed at the in-cluster registry and pinned to `VERSION`, to the `demo`
   namespace and waits for `READY=True`. This is the primary pass/fail signal.
3. **Full E2E** _(only with `--with-plugin`)_:
   - pushes the rootstock, test-connection (curl), and SNMP exporter images to
     the registry as OCI artifacts;
   - waits for the remote cluster to be ready in Greenhouse;
   - creates the `rootstock-redfish` and `rootstock-snmp-auth` Secrets in the
     `rootstock` namespace of the remote cluster from `--values`;
   - applies a temp copy of
     [`plugin.yaml`](../../k8s_configuration/greenhouse-test/plugin.yaml) with
     SNMP enabled, forces a HelmRelease rollout, waits for `Ready`, and restarts
     the deployment to pull the fresh image.

The `/probe` endpoint is not checked (no Redfish target is deployed). Workdir
and OCI buildx builder are always removed on exit. The committed
`plugindefinition.yaml` and `plugin.yaml` are **never mutated**.

### delete

Removes the Plugin, PluginDefinition, and Flux HelmChart cache (admin cluster,
`demo` namespace) and the two credential Secrets (remote cluster, `rootstock`
namespace).

### Values file (`--with-plugin`)

`tmp/local_values.yaml` supplies the Secret contents:

```yaml
redfish:
  access: # required; becomes redfish_pdus.yaml
    pdu1:
      username: redfish
      password: secret
snmp:
  auths: {} # optional; falls back to the chart default
```

### Why images are pushed to the registry (not `kind load`ed)

Greenhouse resolves images referenced by a rendered HelmRelease from an OCI
registry, not from node containerd. The script therefore pushes to zot via a
throwaway `docker-container` buildx builder on the host network — zot only
accepts OCI manifests (plain `docker push` emits Docker v2 schema and is
rejected with `manifest invalid`). Image refs use the `registry:5000/...` path
because Greenhouse rewrites images on known upstream domains (`docker.io`,
`ghcr.io`, etc.) through its on-demand mirror; a `registry:5000/...` ref with a
port is treated as a plain registry and passes through un-rewritten.

## Environment overrides

### control.sh overrides

| Variable                   | Flag              | Default                    | Purpose                             |
| -------------------------- | ----------------- | -------------------------- | ----------------------------------- |
| `GREENHOUSE_REF`           | `--ref`           | `v0.18.0`                  | Greenhouse git tag/commit to clone. |
| `GREENHOUSE_SETUP_TARGETS` | `--setup-targets` | `setup-manager setup-demo` | Greenhouse make targets to run.     |
| `DEBUG`                    | `--debug`         | `false`                    | Verbose debug logging.              |

### plugin_control.sh overrides

| Variable         | Flag               | Default                 | Purpose                                      |
| ---------------- | ------------------ | ----------------------- | -------------------------------------------- |
| `VERSION`        | `--version`        | `0.0.0-dev-$USER`       | Image tag and Helm chart version (SemVer).   |
| `READY_TIMEOUT`  | `--ready-timeout`  | `60`                    | Seconds to wait for `READY=True`.            |
| `POLL_INTERVAL`  | `--poll-interval`  | `5`                     | Seconds between readiness polls.             |
| `BUILD_PLATFORM` | `--build-platform` | `linux/arm64`           | Platform used when re-publishing images.     |
| `VALUES_FILE`    | `--values`         | `tmp/local_values.yaml` | Source of the Redfish and SNMP auth Secrets. |
| `DEBUG`          | `--debug`          | `false`                 | Verbose debug logging.                       |

## Caveats

- **`control.sh create` is slow and can be flaky on first run** — image pulls,
  cert issuance, and Flux reconciliation all take time. The script fails loudly
  on error; re-run on transient failures.
- **Host port 5000 must be free.** Greenhouse hard-codes the local registry on
  port 5000. On macOS this collides with AirPlay Receiver; the `create` command
  detects this and prints instructions to disable it.
- **`--with-plugin` requires `ghcr.io/cloudoperators/rootstock:<VERSION>`
  locally.** `make docker-build` builds it with the matching default tag.
- **`BUILD_PLATFORM` defaults to `linux/arm64`**; set `linux/amd64` on x86
  hosts.
- **`VERSION` repackages the current chart source**, not a historical checkout.
  To reproduce an old chart faithfully, check out the matching git tag first.
