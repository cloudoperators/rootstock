#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
#
# plugin_control.sh — start/stop the rootstock Greenhouse Plugin.
#
# Requires a running Greenhouse-in-kind environment (run setup_greenhouse.sh first).
#
# Commands:
#   create   preflight → helm package+push → apply PluginDefinition and assert
#            READY=True. --with-plugin also loads the image, pre-creates the
#            Redfish and SNMP auth Secrets, applies the Plugin, and starts the
#            deployment.
#   delete   remove all resources that `create` added/updated (Plugin,
#            PluginDefinition, and the Flux HelmChart cache on the admin cluster,
#            plus the Redfish and SNMP auth Secrets on the greenhouse-remote
#            cluster's rootstock namespace).
#
# Environment (all also settable via --flag; see --help):
#   VERSION, READY_TIMEOUT, POLL_INTERVAL,
#   BUILD_PLATFORM, VALUES_FILE, DEBUG
# Committed plugindefinition.yaml is NEVER mutated; all rewrites happen on temp copies.
set -euo pipefail

# shellcheck source=../_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../_helper.sh"

# DEBUG toggles log_debug (defined in _helper.sh); exported so the --debug flag
# assignment below is recognized as used.
export DEBUG="${DEBUG:-false}"


# --- Variables ------------------------------------------------------------
rootstock_image="ghcr.io/cloudoperators/rootstock"   # fixed repo; tag is ${VERSION}
# curl_image / snmp_exp_image are sourced from the chart values.yaml (see below,
# after the chart path is resolved) so this script stays in sync with the chart.


# --- Greenhouse setup ------------------------------------------------------------
# Cluster / org / context names (must match what setup_greenhouse.sh created).
# Greenhouse onboards the remote cluster under its kube-context name
# ("kind-<cluster>"), which is what Plugin spec.clusterName must reference.
admin_cluster="greenhouse-admin"
remote_cluster="greenhouse-remote"
admin_context="kind-${admin_cluster}"
remote_context="kind-${remote_cluster}"

demo_org="demo"                       # greenhouse organisation

# Plugin release namespace on the remote cluster and the pre-created credential
# Secrets living there (referenced by the Plugin via the *.existingSecret values).
release_ns="rootstock"
redfish_secret="rootstock-redfish"
snmp_auth_secret="rootstock-snmp-auth"

registry_host="localhost:5000"        # local registry (zot) from Greenhouse's hack/registry/setup.sh.
registry_in_cluster="registry:5000"   # host-visible (helm push); registry_in_cluster: in-cluster (Flux).
# OCI sub-path the chart is pushed under (sans oci://). Must match hack/helm_release.sh,
# which publishes to oci://<registry>/cloudoperators/rootstock/charts/<chart>.
registry_chart_repo="cloudoperators/rootstock/charts"

oci_builder="rootstock-ghverify-oci"  # buildx builder name used to push OCI images (thowaway)

# --- Paths --------------------------------------------------------------------
rootstock_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
chart_dir="${rootstock_root}/k8s_configuration/chart"
chart_values="${chart_dir}/values.yaml"
plugin_def="${rootstock_root}/k8s_configuration/plugindefinition.yaml"
greenhouse_test_dir="${rootstock_root}/k8s_configuration/greenhouse-test"
workdir="${rootstock_root}/tmp/greenhouse/verify"
# Local values file supplying the per-PDU Redfish access map (.redfish.access)
# and, optionally, the SNMP exporter auths map (.snmp.exporter.auths; falls back
# to the chart default when absent).
VALUES_FILE="${VALUES_FILE:-${rootstock_root}/tmp/local_values.yaml}"


# --- Images sourced from the chart values.yaml --------------------------------
# curl_image / snmp_exp_image are looked up from the chart's testConnection.image
# and snmp.exporter.image blocks so this script tracks whatever the chart ships.
curl_image="$(yq -r '.testConnection.image.repository + ":" + .testConnection.image.tag' "${chart_values}")"
snmp_exp_image="$(yq -r '.snmp.exporter.image.repository + ":" + .snmp.exporter.image.tag' "${chart_values}")"

# zot image refs (quay.io and local docker images don't work in the in-cluster registry).
# images are overwritten in Plugin helm values as well.
# zot_reg_rootstock_image is computed in main() after VERSION is resolved.
zot_reg_curl_image="${registry_in_cluster}/${curl_image}"
zot_reg_snmp_exp_image="${registry_in_cluster}/${snmp_exp_image#*/}"



# =============================================================================
# main
# =============================================================================
main() {
    # Greenhouse derives Kubernetes object names from the version (e.g. the Flux
    # HelmChart "rootstock-<version>"), which must be a lowercase RFC 1123 name.
    # Lowercase ${USER} so a mixed-case login (e.g. "I503834") is still valid.
    local user_lc
    user_lc="$(printf '%s' "${USER}" | tr '[:upper:]' '[:lower:]')"
    VERSION="${VERSION:-0.0.0-dev-${user_lc}}"
    READY_TIMEOUT="${READY_TIMEOUT:-60}"
    POLL_INTERVAL="${POLL_INTERVAL:-5}"
    BUILD_PLATFORM="${BUILD_PLATFORM:-linux/arm64}"
    DEBUG="${DEBUG:-false}"
    WITH_PLUGIN=false
    COMMAND=""

    parse_args "$@"
    # Single VERSION drives both the image tag and the deployed Helm chart version.
    zot_reg_rootstock_image="${registry_in_cluster}/rootstock:${VERSION}"
    chart_version="${VERSION}"
    workdir="$(mktemp -d "${TMPDIR:-/tmp}/rootstock-ghverify.XXXXXX")"
    trap teardown EXIT

    case "$COMMAND" in
        create) create ;;
        delete) delete ;;
        *)      usage; die "unknown or missing command: ${COMMAND:-<none>}" ;;
    esac
}

# =============================================================================
# create: apply/update all rootstock resources
# =============================================================================
create() {
    preflight

    log_info "version ${VERSION} (image tag + Helm chart version)"
    log_info "registry image ${zot_reg_rootstock_image} (derived)"
    log_info "test-connection image ${zot_reg_curl_image} (derived)"
    log_info "snmp-exporter image ${zot_reg_snmp_exp_image} (derived)"

    publish_chart
    apply_plugindefinition
    if $WITH_PLUGIN; then
        run_plugin_e2e
    else
        log_info "skipping Plugin E2E (pass --with-plugin to enable)"
    fi

    log_info "VERIFICATION PASSED"
}

# =============================================================================
# delete: remove everything create added/updated
# =============================================================================
delete() {
    log_info "deleting rootstock resources from ns ${demo_org}"

    # Reverse order of creation: Plugin → Secret → PluginDefinition → HelmChart cache.
    # The Redfish Secret lives on the remote cluster (rootstock ns); everything
    # else lives on the admin cluster in the org namespace.
    delete_resource "$admin_context" plugin rootstock "$demo_org"
    delete_resource "$remote_context" secret "$redfish_secret" "$release_ns"
    delete_resource "$remote_context" secret "$snmp_auth_secret" "$release_ns"
    delete_resource "$admin_context" plugindefinition rootstock "$demo_org"
    delete_resource "$admin_context" helmchart "rootstock-${chart_version}" "$demo_org"

    log_info "DELETE COMPLETE"
}

# delete_resource <context> <kind> <name> <namespace-or-empty>
delete_resource() {
    local context="$1" kind="$2" name="$3" ns="${4:-}"
    local nsargs=()
    [[ -n "$ns" ]] && nsargs=(-n "$ns")

    if kubectl --context "$context" "${nsargs[@]}" delete "$kind" "$name" --ignore-not-found \
        >/dev/null; then
        log_info "removed or already absent: ${kind}/${name}${ns:+ (ns ${ns})}"
    else
        log_warn "failed to delete ${kind}/${name}${ns:+ (ns ${ns})}"
    fi
}

usage() {
    cat <<EOF
Usage: $(basename "$0") <create|delete> [OPTIONS] [-h|--help]

Commands:
  create          Package + push the chart, apply the PluginDefinition and
                  assert READY=True. With --with-plugin, also load the image,
                  pre-create the Redfish and SNMP auth Secrets, apply the
                  Plugin and assert it is Ready, deploy the bundled DMTF
                  Redfish mockup.
  delete          Remove all resources create added/updated: the Plugin, the
                  PluginDefinition, and the Flux HelmChart cache (in the
                  ${demo_org} namespace on the admin cluster), plus the Redfish
                  and SNMP auth Secrets (rootstock namespace on the remote
                  cluster).

Options:
  --with-plugin                 (create only) Run the full E2E described above.
  --version VERSION             version used for both the rootstock image tag
                                (ghcr.io/cloudoperators/rootstock:VERSION) and
                                the deployed Helm chart version; must be valid
                                SemVer (Helm requirement)
                                (env: VERSION, default: 0.0.0-dev-\$USER)
  --ready-timeout SECONDS       timeout waiting for resources to become Ready
                                (env: READY_TIMEOUT, default: 60)
  --poll-interval SECONDS       polling interval for Ready checks
                                (env: POLL_INTERVAL, default: 5)
  --build-platform PLATFORM     target platform for OCI image re-publishing
                                (env: BUILD_PLATFORM, default: linux/arm64)
  --values FILE                 values file supplying the per-PDU Redfish access
                                map (.redfish.access) used for the Redfish Secret
                                and the SNMP exporter auths map
                                (.snmp.exporter.auths, falls back to the chart
                                default) used for the rootstock-snmp-auth Secret
                                (env: VALUES_FILE, default: tmp/local_values.yaml)
  --debug                       Verbose debug logging (env: DEBUG, default: false)
  -h, --help                    Show this help.
EOF
}

parse_args() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            create|delete)
                [[ -n "$COMMAND" ]] && { usage; die "multiple commands given: ${COMMAND}, $1"; }
                COMMAND="$1" ;;
            --with-plugin)       WITH_PLUGIN=true ;;
            --version)           VERSION="$2"; shift ;;
            --ready-timeout)     READY_TIMEOUT="$2"; shift ;;
            --poll-interval)     POLL_INTERVAL="$2"; shift ;;
            --build-platform)    BUILD_PLATFORM="$2"; shift ;;
            --values)            VALUES_FILE="$2"; shift ;;
            --debug)             DEBUG=true ;;
            -h|--help)           usage; exit 0 ;;
            *)                   usage; die "unknown argument: $1" ;;
        esac
        shift
    done
    [[ -n "$COMMAND" ]] || { usage; die "no command given (expected 'create' or 'delete')"; }
}

# =============================================================================
# Phase 0: preflight
# =============================================================================
preflight() {
    log_info "Phase 0: preflight tool checks"
    local missing=()
    local t
    for t in docker kind kubectl helm yq go git jq; do
        command -v "$t" >/dev/null 2>&1 || missing+=("$t")
    done
    if ((${#missing[@]})); then
        die "missing required tools: ${missing[*]}"
    fi
    _exec "docker info >/dev/null 2>&1"
    [[ -d "$chart_dir" ]] || die "rootstock chart not found at ${chart_dir}"
    [[ -f "$plugin_def" ]] || die "plugindefinition.yaml not found at ${plugin_def}"
    _exec "docker inspect registry >/dev/null 2>&1" \
        || die "local registry container not running; run \"make greenhouse-create\" first"
    log_info "all tools present and docker daemon reachable"
}

# =============================================================================
# Phase 1: publish the rootstock chart to the local registry
# =============================================================================
publish_chart() {
    local oci_target="oci://${registry_host}/${registry_chart_repo}"
    log_info "Phase 1: package + push rootstock chart via 'make helm-release' to ${oci_target}"

    local pkgdir="${workdir}/chart"
    _exec mkdir -p "$pkgdir"

    # --plain-http targets the insecure local zot; --force re-pushes the pinned
    # dev chart version that the Greenhouse verify flow reuses on every run.
    local args=""
      args+="--registry ${registry_host} --chart-folder ${chart_dir} "
      args+="--version ${chart_version} --out-dir ${pkgdir} --plain-http --force"
    make -C "$rootstock_root" helm-release ARGS="${args}" \
        || die "make helm-release failed"
    log_info "pushed chart to oci://${registry_host}/${registry_chart_repo}/rootstock:${chart_version}"

    # Flux keys its OCI chart cache by version; re-pushing the same version without
    # invalidating the HelmChart causes Greenhouse to render the stale artifact.
    # Nudge the HelmRepository and delete the HelmChart to force a fresh pull.
    local hr_names
    hr_names="$(kubectl --context "$admin_context" -n "$demo_org" get helmrepository \
        -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || true)"
    if [[ -n "$hr_names" ]]; then
        local hr
        for hr in $hr_names; do
            kubectl --context "$admin_context" -n "$demo_org" annotate helmrepository "$hr" \
                "reconcile.fluxcd.io/requestedAt=$(date +%s)" --overwrite >/dev/null 2>&1 || true
        done
    fi
    if kubectl --context "$admin_context" -n "$demo_org" \
            get helmchart "rootstock-${chart_version}" >/dev/null 2>&1; then
        kubectl --context "$admin_context" -n "$demo_org" \
            delete helmchart "rootstock-${chart_version}" >/dev/null 2>&1 || true
        log_info "invalidated stale Flux HelmChart cache (rootstock-${chart_version})"
    fi
}

# Force the Greenhouse-managed HelmRelease to reconcile the freshly-pushed chart.
#
# The dev chart version is a fixed string, so re-pushing new content under the
# same version leaves the HelmRelease's desired state unchanged: Flux sees
# "nothing to do" and keeps the previously deployed artifact, even though the
# HelmChart was just re-pulled. Worse, a prior failed install can leave the
# release "Stalled" (RetriesExceeded), so it never retries on its own.
#
# This clears that state and forces a fresh apply: suspend/resume resets the
# retry counter, and the reconcile/force annotations make Flux re-run the
# upgrade against the new chart content. Greenhouse owns the HelmRelease, so it
# is addressed by the Plugin name in the org namespace.
force_helmrelease_rollout() {
    local hr="rootstock"
    # Greenhouse creates the HelmRelease asynchronously after the Plugin is
    # applied; wait briefly for it to appear before forcing a reconcile.
    local deadline=$(( $(date +%s) + 60 ))
    while (( $(date +%s) < deadline )); do
        kubectl --context "$admin_context" -n "$demo_org" \
            get helmrelease "$hr" >/dev/null 2>&1 && break
        sleep 2
    done
    if ! kubectl --context "$admin_context" -n "$demo_org" \
            get helmrelease "$hr" >/dev/null 2>&1; then
        log_warn "HelmRelease ${hr} did not appear within 60s; skipping forced rollout"
        return 0
    fi
    log_info "forcing HelmRelease ${hr} to reconcile the freshly-pushed chart"
    # Clear any Stalled/RetriesExceeded state so Flux is willing to retry.
    _exec "kubectl --context '$admin_context' -n '$demo_org' patch helmrelease '$hr' \
        --type=merge -p '{\"spec\":{\"suspend\":true}}' >/dev/null"
    _exec "kubectl --context '$admin_context' -n '$demo_org' patch helmrelease '$hr' \
        --type=merge -p '{\"spec\":{\"suspend\":false}}' >/dev/null"
    # Request an immediate, forced reconcile of the current revision.
    local now
    now="$(date +%s)"
    _exec "kubectl --context '$admin_context' -n '$demo_org' annotate helmrelease '$hr' \
        'reconcile.fluxcd.io/requestedAt=${now}' 'reconcile.fluxcd.io/forceAt=${now}' \
        --overwrite >/dev/null"
}

# =============================================================================
# Phase 2: apply PluginDefinition and assert READY=True  (primary signal)
# =============================================================================
wait_ready() {
    # wait_ready <kind> <name> <namespace-or-empty>
    local kind="$1" name="$2" ns="${3:-}"
    local nsargs=()
    [[ -n "$ns" ]] && nsargs=(-n "$ns")
    local deadline=$(( $(date +%s) + READY_TIMEOUT ))
    local status=""
    while (( $(date +%s) < deadline )); do
        status="$(kubectl --context "$admin_context" "${nsargs[@]}" get "$kind" "$name" \
            -o jsonpath='{.status.statusConditions.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)"
        if [[ "$status" == "True" ]]; then
            return 0
        fi
        printf '    waiting for %s/%s Ready (current: %s)\n' "$kind" "$name" "${status:-<none>}"
        sleep "$POLL_INTERVAL"
    done
    log_warn "timed out waiting for ${kind}/${name} Ready; last status: ${status:-<none>}"
    kubectl --context "$admin_context" "${nsargs[@]}" get "$kind" "$name" -o yaml 2>/dev/null \
        | yq '.status' - || true
    return 1
}

# Echo the status (True/False) of a Greenhouse cluster status condition.
cluster_condition() {
    local type="$1"
    kubectl --context "$admin_context" get cluster "$remote_context" -n "$demo_org" \
        -o jsonpath="{.status.statusConditions.conditions[?(@.type==\"${type}\")].status}" \
        2>/dev/null || echo "False"
}

apply_plugindefinition() {
    log_info "Phase 2: apply PluginDefinition and assert READY=True"

    # Operate on a TEMP COPY — never mutate the committed plugindefinition.yaml.
    # Rewrite helmChart.repository to the in-cluster address, pin versions to chart_version.
    # NOTE: PluginDefinition is namespaced in Greenhouse; it must live in the org namespace
    # (${demo_org}) or the reconciler won't find the org and will never become Ready.
    local pd="${workdir}/plugindefinition.yaml"
    local repo="oci://${registry_in_cluster}/${registry_chart_repo}"
    _exec cp "$plugin_def" "$pd"
    _exec yq -i "
      .metadata.namespace = \"${demo_org}\" |
      .spec.version = \"${chart_version}\" |
      .spec.helmChart.repository = \"${repo}\" |
      .spec.helmChart.version = \"${chart_version}\"
    " "$pd"
    log_info "temp PluginDefinition: namespace=${demo_org}, version=${chart_version}, repository=${repo}"

    _exec kubectl --context "$admin_context" -n "$demo_org" apply -f "$pd"
    log_info "applied PluginDefinition 'rootstock' in ns ${demo_org}"

    if wait_ready plugindefinition rootstock "$demo_org"; then
        log_info "PluginDefinition rootstock is READY=True"
    else
        die "PluginDefinition rootstock did not become READY within ${READY_TIMEOUT}s"
    fi
}

# =============================================================================
# OCI image publishing into the local registry (zot).
#
# Greenhouse resolves the HelmRelease image from zot, so the image must live
# there (a `kind load` is not enough). zot only accepts OCI manifests, so we
# push via a docker-container buildx builder on the host network (the plain
# `docker` driver can't push to an insecure registry, and network=host is
# needed to reach localhost:5000).

# Create the shared OCI builder once; safe to call repeatedly.
ensure_oci_builder() {
    if docker buildx inspect "${oci_builder}" >/dev/null 2>&1; then
        return
    fi
    _exec "docker buildx create --name '${oci_builder}' \
        --driver docker-container \
        --driver-opt network=host \
        --buildkitd-flags '--allow-insecure-entitlement network.host' \
        >/dev/null 2>&1"
    _exec "docker buildx inspect --bootstrap '${oci_builder}' >/dev/null 2>&1" \
        || { docker buildx rm "${oci_builder}" >/dev/null 2>&1 || true; \
             die "failed to bootstrap buildx builder ${oci_builder}"; }
}

# Re-publish an image from the local docker-daemon to the OCI registry without rebuilding.
#
# The docker-container builder has its own image store and can't read daemon
# images, so we bridge the two with `docker save` (Docker >=25 writes an
# OCI-layout tarball) and feed the extracted layout to the builder as a build
# context. Missing images are pulled so that upstream refs work too.
#
#   push_local_image_oci <dest_host> <local_image>
push_local_image_oci() {
    local dest_host="$1"
    local local_image="$2"
    local ctx layout

    [[ -n "$local_image" ]] || die "push_local_image_oci: local_image is required"
    if ! docker image inspect "$local_image" >/dev/null 2>&1; then
        log_info "image ${local_image} not present locally; pulling"
        _exec "docker pull '$local_image' >/dev/null 2>&1" \
            || die "image ${local_image} not found locally and could not be pulled;" \
                   "build it first (e.g. 'make docker-build')"
    fi

    log_info "re-publishing local image ${local_image} as OCI ${dest_host} (no rebuild)"
    ensure_oci_builder

    ctx="$(mktemp -d "${TMPDIR:-/tmp}/ghverify-oci.XXXXXX")"
    layout="${ctx}/layout"
    mkdir -p "$layout"

    # `docker save` streams an OCI-layout tarball; extract it into $layout.
    _exec "docker save '$local_image' | tar -x -C '$layout'" \
        || { rm -rf "$ctx"; die "failed to export local image ${local_image} via docker save"; }
    [[ -f "${layout}/index.json" ]] || {
        rm -rf "$ctx"
        die "docker save did not produce an OCI layout;" \
            "Docker >= 25 is required to reuse the local image"
    }

    # A throwaway `FROM base` Dockerfile whose base is the extracted OCI layout.
    printf 'FROM base\n' > "${ctx}/Dockerfile"

    _exec docker buildx --builder "${oci_builder}" build \
        --platform "${BUILD_PLATFORM}" \
        --provenance=false \
        --build-context "base=oci-layout://${layout}" \
        --output "type=registry,registry.insecure=true,name=${dest_host}" \
        -f "${ctx}/Dockerfile" "$ctx" \
        || { rm -rf "$ctx"; die "OCI push of ${dest_host} (from local image ${local_image}) failed"; }

    rm -rf "$ctx"
    log_info "pushed OCI image ${dest_host} (reused local ${local_image})"
}

# =============================================================================
# Credential Secrets, pre-created in ${release_ns} on the remote cluster.
#
# Every Secret follows the same steps:
#   1. resolve the values file that provides the content (resolve_values_source)
#   2. render the content from it with yq
#   3. idempotently apply it under the key the chart mounts (apply_secret)
# =============================================================================
create_credential_secrets() {
    [[ -f "${VALUES_FILE}" ]] || die "values file not found: ${VALUES_FILE}"
    ensure_namespace "$remote_context" "$release_ns"
    create_redfish_secret
    create_snmp_auth_secret
}

# Per-PDU Redfish access map from .redfish.access (no default; required).
create_redfish_secret() {
    local source content
    resolve_values_source source '.redfish.access' "${VALUES_FILE}"
    _exec_output content yq -o yaml '.redfish.access | ... style=""' "$source"
    apply_secret "$redfish_secret" redfish_pdus.yaml "$content"
    log_info "Secret ${redfish_secret} uses .redfish.access from ${source}"
}

# SNMP exporter auths from .snmp.exporter.auths, falling back to the chart
# default. Stored as a complete snmp_exporter config document (top-level
# 'auths' section).
create_snmp_auth_secret() {
    local source content
    resolve_values_source source '.snmp.exporter.auths' "${VALUES_FILE}" "${chart_values}"
    _exec_output content yq -o yaml '{"auths": .snmp.exporter.auths} | ... style=""' "$source"
    apply_secret "$snmp_auth_secret" auths.yaml "$content"
    log_info "Secret ${snmp_auth_secret} uses .snmp.exporter.auths from ${source}"
}

# resolve_values_source <var> <yq-path> <file>...
# Assigns to <var> the first file in which <yq-path> is non-empty; dies if none.
resolve_values_source() {
    local var="$1" path="$2" file count
    shift 2
    for file in "$@"; do
        _exec_output count yq "${path} // {} | length" "$file"
        if [[ "$count" != "0" ]]; then
            printf -v "$var" '%s' "$file"
            return 0
        fi
        log_info "${path} not set in ${file}"
    done
    die "${path} is empty in: $*"
}

# ensure_namespace <context> <namespace>
ensure_namespace() {
    local context="$1" ns="$2"
    log_info "ensuring namespace '${ns}' on ${context}"
    _exec "kubectl --context '${context}' create namespace '${ns}' \
        --dry-run=client -o yaml | kubectl --context '${context}' apply -f -"
}

# apply_secret <name> <key> <content>
# Creates or updates the generic Secret <name> in ${release_ns} on the remote
# cluster with a single <key>. The (multi-line, possibly quote-containing)
# content is exported via the environment rather than interpolated into the
# bash -c command string.
apply_secret() {
    local name="$1" key="$2"
    SECRET_CONTENT="$3" _exec "kubectl --context '${remote_context}' -n '${release_ns}' \
        create secret generic '${name}' --from-literal='${key}'=\"\$SECRET_CONTENT\" \
        --dry-run=client -o yaml | kubectl --context '${remote_context}' apply -f -"
    log_info "applied Secret ${name} (key ${key}) in ns ${release_ns} on ${remote_context}"
}

# =============================================================================
# Phase 3: optional full Plugin E2E (--with-plugin)
# =============================================================================
run_plugin_e2e() {
    log_info "Phase 3: full Plugin E2E (--with-plugin)"

    # 1. Make the rootstock image available to the remote cluster via the local
    #    registry (zot).
    local local_image="${rootstock_image}:${VERSION}"
    if ! docker image inspect "$local_image" >/dev/null 2>&1; then
        die "image ${local_image} not found locally; build it first (e.g. 'make docker-build' / 'make kind-up')"
    fi

    push_local_image_oci "${registry_host}/rootstock:${VERSION}" "$local_image"
    log_info "image available in registry as ${zot_reg_rootstock_image}"

    push_local_image_oci "${registry_host}/${curl_image}" "$curl_image"
    log_info "test-connection image available in registry as ${zot_reg_curl_image}"

    push_local_image_oci "${registry_host}/${snmp_exp_image#*/}" "$snmp_exp_image"
    log_info "snmp-exporter image available in registry as ${zot_reg_snmp_exp_image}"

    # 2. Wait for Greenhouse to register the remote cluster's nodes as ready.
    log_info "waiting for Greenhouse to recognize cluster nodes as ready"
    local timeout=300 elapsed=0 refreshed=false
    local nodes_ready payload_schedulable
    while true; do
        nodes_ready="$(cluster_condition AllNodesReady)"
        payload_schedulable="$(cluster_condition PayloadSchedulable)"
        if [[ "$nodes_ready" == "True" && "$payload_schedulable" == "True" ]]; then
            printf '\n'
            log_info "cluster nodes are ready and schedulable in Greenhouse"
            break
        fi
        if (( elapsed >= timeout )); then
            printf '\n'
            die "cluster ${remote_context} not ready after ${timeout}s" \
                "(AllNodesReady=${nodes_ready}, PayloadSchedulable=${payload_schedulable})"
        fi
        # Nudge a status refresh once at the 60s mark.
        if (( elapsed >= 60 )) && [[ "$refreshed" == false ]]; then
            printf '\n'; log_info "forcing cluster status refresh"
            kubectl --context "$admin_context" annotate cluster "$remote_context" -n "$demo_org" \
                greenhouse.sap/force-refresh="$(date +%s)" --overwrite >/dev/null 2>&1 || true
            refreshed=true
        fi
        printf '.'
        sleep 5
        elapsed=$(( elapsed + 5 ))
    done

    # 3. Pre-create the credential Secrets in the release namespace.
    create_credential_secrets

    # 4. Apply the Plugin on a temp copy. Normalize to the pinned Greenhouse CRD schema
    # (spec.pluginDefinitionRef, drop legacy spec.pluginDefinition/disabled), repoint
    # image.repository/tag at the local registry, and set pullPolicy to Always: the dev
    # tag (${VERSION}) is mutable and re-pushed on every run, so IfNotPresent would keep
    # running whatever image the node cached first.
    # Both credential Secrets are pre-created above and referenced via existingSecret.
    local plugin="${workdir}/plugin.yaml"
    _exec cp "${greenhouse_test_dir}/plugin.yaml" "$plugin"
    _exec yq -i "
      .metadata.namespace = \"${demo_org}\" |
      .spec.clusterName = \"${remote_context}\" |
      .spec.releaseNamespace = \"${release_ns}\" |
      .spec.pluginDefinitionRef = {\"kind\": \"PluginDefinition\", \"name\": \"rootstock\"} |
      del(.spec.pluginDefinition) |
      del(.spec.disabled) |
      (.spec.optionValues[] | select(.name == \"image.pullPolicy\").value) = \"Always\" |
      (.spec.optionValues[] | select(.name == \"image.repository\").value) = \"${zot_reg_rootstock_image%:*}\" |
      (.spec.optionValues[] | select(.name == \"image.tag\").value) = \"${zot_reg_rootstock_image##*:}\" |
      (.spec.optionValues[] | select(.name == \"rootstock.redfish.existingSecret\").value) = \"${redfish_secret}\" |
      .spec.optionValues += [
        {\"name\": \"rootstock.snmp.enabled\", \"value\": true},
        {\"name\": \"rootstock.snmp.existingSecret\", \"value\": \"${snmp_auth_secret}\"},
        {\"name\": \"snmp.exporter.image.repository\", \"value\": \"${zot_reg_snmp_exp_image%:*}\"},
        {\"name\": \"snmp.exporter.image.tag\", \"value\": \"${zot_reg_snmp_exp_image##*:}\"},
        {\"name\": \"testConnection.image.repository\", \"value\": \"${zot_reg_curl_image%:*}\"},
        {\"name\": \"testConnection.image.tag\", \"value\": \"${zot_reg_curl_image##*:}\"}
      ]
    " "$plugin"
    _exec kubectl --context "$admin_context" apply -f "$plugin"
    log_info "applied Plugin 'rootstock' (cluster=${remote_context}, ns=${demo_org})"

    # The Plugin apply creates/updates the HelmRelease, but with an unchanged dev
    # chart version Flux will not roll out the freshly-pushed content on its own.
    # Force a reconcile so this run actually deploys the chart it just built.
    force_helmrelease_rollout

    if wait_ready plugin rootstock "$demo_org"; then
        log_info "Plugin rootstock is READY=True"
    else
        die "Plugin rootstock did not become READY within ${READY_TIMEOUT}s"
    fi

    # 5. Re-pull the freshly-pushed image under the unchanged dev tag.
    restart_rootstock_deployment

    # 6. Skip probe check (no mockup deployment)
    log_info "Skipping probe check (no Redfish target configured)"
    log_info "Plugin deployed successfully"
}

# Restart the rootstock Deployment in the remote cluster so pullPolicy=Always
# actually re-pulls the image. With an unchanged dev tag the Helm upgrade renders
# an identical pod template, so no new pod would be created on its own.
restart_rootstock_deployment() {
    local deploy="deployment/rootstock"
    log_info "restarting ${deploy} in ${remote_context}/${release_ns} to pull the latest image"
    _exec kubectl --context "$remote_context" -n "$release_ns" rollout restart "$deploy" >/dev/null
    _exec kubectl --context "$remote_context" -n "$release_ns" rollout status "$deploy" \
        --timeout="${READY_TIMEOUT}s" >/dev/null \
        || die "${deploy} did not become ready after restart within ${READY_TIMEOUT}s"
}

# =============================================================================
# Phase 4: teardown
# =============================================================================
teardown() {
    local rc=$?
    [[ -n "$workdir" && -d "$workdir" ]] && rm -rf "$workdir"
    # Always remove the shared OCI buildx builder (a host-side resource, not part
    # of the kept cluster state).
    docker buildx rm "${oci_builder}" >/dev/null 2>&1 || true
    return $rc
}


main "$@"
