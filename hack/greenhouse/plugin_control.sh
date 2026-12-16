#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
#
# Create/delete the rootstock Greenhouse Plugin in Greenhouse-in-kind.
# Requires `hack/greenhouse/control.sh create` (make greenhouse-create) first.
# The committed plugindefinition.yaml is never mutated; rewrites use temp copies.
set -euo pipefail

# shellcheck source=../_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../_helper.sh"

# --- Constants ----------------------------------------------------------------
rootstock_image="ghcr.io/cloudoperators/rootstock" # tag is ${VERSION}

# Must match `hack/greenhouse/control.sh create`. Greenhouse onboards the remote
# cluster under its kube-context name, which Plugin spec.clusterName references.
admin_cluster="greenhouse-admin"
remote_cluster="greenhouse-remote"
admin_context="kind-${admin_cluster}"
remote_context="kind-${remote_cluster}"

demo_org="demo" # Greenhouse organisation

# Release namespace on the remote cluster and its pre-created credential Secrets.
release_ns="rootstock"
redfish_secret="rootstock-redfish"
snmp_auth_secret="rootstock-snmp-auth"

registry_host="localhost:5000"      # zot, host-visible (helm push)
registry_in_cluster="registry:5000" # zot, in-cluster (Flux)
# Must match the OCI path hack/helm_release.sh publishes to.
registry_chart_repo="cloudoperators/rootstock/charts"

oci_builder="rootstock-ghverify-oci" # throwaway buildx builder for OCI pushes

# --- Paths --------------------------------------------------------------------
rootstock_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
chart_dir="${rootstock_root}/k8s_configuration/chart"
chart_values="${chart_dir}/values.yaml"
plugin_def="${rootstock_root}/k8s_configuration/plugindefinition.yaml"
greenhouse_test_dir="${rootstock_root}/k8s_configuration/greenhouse-test"
workdir="" # set in main; read by the EXIT trap

# --- main ---------------------------------------------------------------------
main() {
    # Greenhouse derives RFC 1123 object names from the version, so lowercase ${USER}.
    local user_lc
    user_lc="$(printf '%s' "${USER}" | tr '[:upper:]' '[:lower:]')"
    VERSION="${VERSION:-0.0.0-dev-${user_lc}}"
    READY_TIMEOUT="${READY_TIMEOUT:-60}"
    POLL_INTERVAL="${POLL_INTERVAL:-5}"
    BUILD_PLATFORM="${BUILD_PLATFORM:-linux/arm64}"
    VALUES_FILE="${VALUES_FILE:-${rootstock_root}/tmp/local_values.yaml}"
    export DEBUG="${DEBUG:-false}"
    WITH_PLUGIN=false
    COMMAND=""

    parse_args "$@"
    # One VERSION drives both the image tag and the Helm chart version.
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

usage() {
    cat <<EOF
Usage: $(basename "$0") <create|delete> [OPTIONS]

Commands:
  create   Push the chart, apply the PluginDefinition and assert READY=True.
  delete   Remove the Plugin, PluginDefinition and Flux HelmChart cache
           (admin cluster, ns ${demo_org}) and the credential Secrets
           (remote cluster, ns ${release_ns}).

Options:
  --with-plugin              (create) Also push images, create the Redfish/SNMP
                             Secrets, apply the Plugin and assert it is Ready
  --version VERSION          Image tag and Helm chart version (SemVer)
                             (env: VERSION, default: 0.0.0-dev-\$USER)
  --ready-timeout SECONDS    Ready wait timeout
                             (env: READY_TIMEOUT, default: 60)
  --poll-interval SECONDS    Ready poll interval
                             (env: POLL_INTERVAL, default: 5)
  --build-platform PLATFORM  Platform for OCI image re-publishing
                             (env: BUILD_PLATFORM, default: linux/arm64)
  --values FILE              Values with .redfish.access and optional .snmp.auths
                             (env: VALUES_FILE, default: tmp/local_values.yaml)
  --debug                    Debug logging (env: DEBUG, default: false)
  -h, --help                 Show this help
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

# --- create / delete ----------------------------------------------------------
create() {
    preflight
    resolve_images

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

delete() {
    log_info "deleting rootstock resources from ns ${demo_org}"

    # Reverse creation order; Secrets live on the remote cluster, the rest on admin.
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

# --- Phase 0: preflight -------------------------------------------------------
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

# Read auxiliary images from the chart so this script tracks what the chart ships;
# zot refs replace them in the Plugin values (quay.io/local images aren't reachable).
resolve_images() {
    curl_image="" snmp_exp_image="" # globals, assigned via _exec_output
    _exec_output curl_image yq -r \
        '.testConnection.image.repository + ":" + .testConnection.image.tag' "$chart_values"
    _exec_output snmp_exp_image yq -r \
        '.snmp.exporter.image.repository + ":" + .snmp.exporter.image.tag' "$chart_values"
    zot_reg_curl_image="${registry_in_cluster}/${curl_image}"
    zot_reg_snmp_exp_image="${registry_in_cluster}/${snmp_exp_image#*/}"
}

# --- Phase 1: publish the chart to the local registry ------------------------
publish_chart() {
    local oci_target="oci://${registry_host}/${registry_chart_repo}"
    log_info "Phase 1: package + push rootstock chart via 'make helm-release' to ${oci_target}"

    local pkgdir="${workdir}/chart"
    _exec mkdir -p "$pkgdir"

    # --plain-http: insecure local zot; --force: re-push the pinned dev version.
    local args=""
    args+="--registry ${registry_host} --chart-folder ${chart_dir} "
    args+="--version ${chart_version} --out-dir ${pkgdir} --plain-http --force"
    _exec make -C "$rootstock_root" helm-release ARGS="${args}" \
        || die "make helm-release failed"
    log_info "pushed chart to ${oci_target}/rootstock:${chart_version}"

    invalidate_flux_chart_cache
}

# Flux caches OCI charts by version; re-pushing the same version would render stale.
invalidate_flux_chart_cache() {
    local hr_names hr
    hr_names="$(kubectl --context "$admin_context" -n "$demo_org" get helmrepository \
        -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || true)"
    for hr in $hr_names; do
        kubectl --context "$admin_context" -n "$demo_org" annotate helmrepository "$hr" \
            "reconcile.fluxcd.io/requestedAt=$(date +%s)" --overwrite >/dev/null 2>&1 || true
    done
    if kubectl --context "$admin_context" -n "$demo_org" \
            get helmchart "rootstock-${chart_version}" >/dev/null 2>&1; then
        kubectl --context "$admin_context" -n "$demo_org" \
            delete helmchart "rootstock-${chart_version}" >/dev/null 2>&1 || true
        log_info "invalidated stale Flux HelmChart cache (rootstock-${chart_version})"
    fi
}

# --- Phase 2: PluginDefinition ------------------------------------------------
# wait_ready <kind> <name> <namespace-or-empty>
wait_ready() {
    local kind="$1" name="$2" ns="${3:-}"
    local nsargs=()
    [[ -n "$ns" ]] && nsargs=(-n "$ns")
    local deadline=$(( $(date +%s) + READY_TIMEOUT ))
    local status=""
    local jsonpath='{.status.statusConditions.conditions[?(@.type=="Ready")].status}'
    while (( $(date +%s) < deadline )); do
        status="$(kubectl --context "$admin_context" "${nsargs[@]}" get "$kind" "$name" \
            -o jsonpath="$jsonpath" 2>/dev/null || true)"
        if [[ "$status" == "True" ]]; then
            return 0
        fi
        log_info "waiting for ${kind}/${name} Ready (current: ${status:-<none>})"
        sleep "$POLL_INTERVAL"
    done
    log_warn "timed out waiting for ${kind}/${name} Ready; last status: ${status:-<none>}"
    kubectl --context "$admin_context" "${nsargs[@]}" get "$kind" "$name" -o yaml 2>/dev/null \
        | yq '.status' - || true
    return 1
}

apply_plugindefinition() {
    log_info "Phase 2: apply PluginDefinition and assert READY=True"

    # PluginDefinition is namespaced; outside the org namespace it never becomes Ready.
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

# --- OCI image publishing into zot --------------------------------------------
# Greenhouse pulls from zot (kind load isn't enough) and zot needs OCI manifests,
# so push via a docker-container buildx builder on the host network.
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

# push_local_image_oci <dest_host> <local_image>
# The builder can't read daemon images, so bridge via `docker save` (OCI layout).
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

    _exec "docker save '$local_image' | tar -x -C '$layout'" \
        || { rm -rf "$ctx"; die "failed to export local image ${local_image} via docker save"; }
    [[ -f "${layout}/index.json" ]] || {
        rm -rf "$ctx"
        die "docker save did not produce an OCI layout;" \
            "Docker >= 25 is required to reuse the local image"
    }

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

# --- Credential Secrets (remote cluster, ${release_ns}) -----------------------
create_credential_secrets() {
    [[ -f "${VALUES_FILE}" ]] || die "values file not found: ${VALUES_FILE}"
    ensure_namespace "$remote_context" "$release_ns"
    create_redfish_secret
    create_snmp_auth_secret
}

# Per-PDU Redfish access map from .redfish.access (required, no default).
create_redfish_secret() {
    local source content
    resolve_values_source source '.redfish.access' "${VALUES_FILE}"
    _exec_output content yq -o yaml '.redfish.access | ... style=""' "$source"
    apply_secret "$redfish_secret" redfish_pdus.yaml "$content"
    log_info "Secret ${redfish_secret} uses .redfish.access from ${source}"
}

# snmp_exporter config with top-level 'auths'; falls back to the chart default.
create_snmp_auth_secret() {
    local source content
    resolve_values_source source '.snmp.auths' "${VALUES_FILE}" "${chart_values}"
    _exec_output content yq -o yaml '{"auths": .snmp.auths} | ... style=""' "$source"
    apply_secret "$snmp_auth_secret" auths.yaml "$content"
    log_info "Secret ${snmp_auth_secret} uses .snmp.auths from ${source}"
}

# resolve_values_source <var> <yq-path> <file>...
# Sets <var> to the first file where <yq-path> is non-empty; dies if none.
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
# Content goes via env, not interpolated, since it may hold quotes/newlines.
apply_secret() {
    local name="$1" key="$2"
    SECRET_CONTENT="$3" _exec "kubectl --context '${remote_context}' -n '${release_ns}' \
        create secret generic '${name}' --from-literal='${key}'=\"\$SECRET_CONTENT\" \
        --dry-run=client -o yaml | kubectl --context '${remote_context}' apply -f -"
    log_info "applied Secret ${name} (key ${key}) in ns ${release_ns} on ${remote_context}"
}

# --- Phase 3: Plugin E2E (--with-plugin) --------------------------------------
run_plugin_e2e() {
    log_info "Phase 3: full Plugin E2E (--with-plugin)"

    publish_images
    wait_for_cluster_ready
    create_credential_secrets
    apply_plugin
    # Unchanged dev chart version: Flux won't roll out new content on its own.
    force_helmrelease_rollout

    if wait_ready plugin rootstock "$demo_org"; then
        log_info "Plugin rootstock is READY=True"
    else
        die "Plugin rootstock did not become READY within ${READY_TIMEOUT}s"
    fi

    restart_rootstock_deployment

    log_info "Skipping probe check (no Redfish target configured)"
    log_info "Plugin deployed successfully"
}

publish_images() {
    local local_image="${rootstock_image}:${VERSION}"
    if ! docker image inspect "$local_image" >/dev/null 2>&1; then
        die "image ${local_image} not found locally;" \
            "build it first (e.g. 'make docker-build' / 'make kind-up')"
    fi

    push_local_image_oci "${registry_host}/rootstock:${VERSION}" "$local_image"
    log_info "image available in registry as ${zot_reg_rootstock_image}"

    push_local_image_oci "${registry_host}/${curl_image}" "$curl_image"
    log_info "test-connection image available in registry as ${zot_reg_curl_image}"

    push_local_image_oci "${registry_host}/${snmp_exp_image#*/}" "$snmp_exp_image"
    log_info "snmp-exporter image available in registry as ${zot_reg_snmp_exp_image}"
}

# Echo the status (True/False) of a Greenhouse cluster status condition.
cluster_condition() {
    local type="$1"
    kubectl --context "$admin_context" get cluster "$remote_context" -n "$demo_org" \
        -o jsonpath="{.status.statusConditions.conditions[?(@.type==\"${type}\")].status}" \
        2>/dev/null || echo "False"
}

wait_for_cluster_ready() {
    log_info "waiting for Greenhouse to recognize cluster nodes as ready"
    local timeout=300 elapsed=0 refreshed=false
    local nodes_ready payload_schedulable
    while true; do
        nodes_ready="$(cluster_condition AllNodesReady)"
        payload_schedulable="$(cluster_condition PayloadSchedulable)"
        if [[ "$nodes_ready" == "True" && "$payload_schedulable" == "True" ]]; then
            log_info "cluster nodes are ready and schedulable in Greenhouse"
            return 0
        fi
        if (( elapsed >= timeout )); then
            die "cluster ${remote_context} not ready after ${timeout}s" \
                "(AllNodesReady=${nodes_ready}, PayloadSchedulable=${payload_schedulable})"
        fi
        # Nudge a status refresh once at the 60s mark.
        if (( elapsed >= 60 )) && [[ "$refreshed" == false ]]; then
            log_info "forcing cluster status refresh"
            kubectl --context "$admin_context" annotate cluster "$remote_context" -n "$demo_org" \
                greenhouse.sap/force-refresh="$(date +%s)" --overwrite >/dev/null 2>&1 || true
            refreshed=true
        fi
        log_debug "cluster not ready (AllNodesReady=${nodes_ready}," \
            "PayloadSchedulable=${payload_schedulable}, ${elapsed}s elapsed)"
        sleep 5
        elapsed=$(( elapsed + 5 ))
    done
}

# Temp copy normalized to the pinned CRD schema, images repointed at zot.
# pullPolicy=Always because the dev tag is mutable and re-pushed every run.
apply_plugin() {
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
}

# Same dev version means Flux sees no change, and a failed install may be Stalled;
# suspend/resume resets retries and the annotations force an upgrade.
force_helmrelease_rollout() {
    local hr="rootstock"
    # Greenhouse creates the HelmRelease asynchronously after the Plugin apply.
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
    _exec "kubectl --context '$admin_context' -n '$demo_org' patch helmrelease '$hr' \
        --type=merge -p '{\"spec\":{\"suspend\":true}}' >/dev/null"
    _exec "kubectl --context '$admin_context' -n '$demo_org' patch helmrelease '$hr' \
        --type=merge -p '{\"spec\":{\"suspend\":false}}' >/dev/null"
    local now
    now="$(date +%s)"
    _exec "kubectl --context '$admin_context' -n '$demo_org' annotate helmrelease '$hr' \
        'reconcile.fluxcd.io/requestedAt=${now}' 'reconcile.fluxcd.io/forceAt=${now}' \
        --overwrite >/dev/null"
}

# Unchanged dev tag renders an identical pod template; restart to re-pull the image.
restart_rootstock_deployment() {
    local deploy="deployment/rootstock"
    log_info "restarting ${deploy} in ${remote_context}/${release_ns} to pull the latest image"
    _exec kubectl --context "$remote_context" -n "$release_ns" rollout restart "$deploy" >/dev/null
    _exec kubectl --context "$remote_context" -n "$release_ns" rollout status "$deploy" \
        --timeout="${READY_TIMEOUT}s" >/dev/null \
        || die "${deploy} did not become ready after restart within ${READY_TIMEOUT}s"
}

# --- Phase 4: teardown --------------------------------------------------------
teardown() {
    local rc=$?
    [[ -n "$workdir" && -d "$workdir" ]] && rm -rf "$workdir"
    # The buildx builder is host-side state, not part of the kept clusters.
    docker buildx rm "${oci_builder}" >/dev/null 2>&1 || true
    return $rc
}

main "$@"
