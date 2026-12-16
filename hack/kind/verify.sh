#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# shellcheck source=../_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../_helper.sh"

# Global so the EXIT trap can stop the background port-forward.
port_forward_pid=""

usage() {
    cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Verify a rootstock release in a kind cluster scrapes the Redfish mockup via /probe.

Options:
  --cluster NAME      kind cluster name; context is kind-NAME (env: KIND_CLUSTER, default: rootstock)
  --namespace NS      Namespace of the release (env: NAMESPACE, default: rootstock)
  --release NAME      Helm release / deployment / service name (env: RELEASE, default: rootstock)
  --local-port PORT   Local port for the port-forward (env: LOCAL_PORT, default: 9220)
  --target URL        Redfish target passed to /probe
                      (env: TARGET, default: http://redfish-mockup.<namespace>.svc.cluster.local:8000)
  --debug             Log executed commands (env: DEBUG, default: false)
  -h, --help          Show this help and exit
EOF
}

main() {
    local cluster="${KIND_CLUSTER:-rootstock}"
    local namespace="${NAMESPACE:-rootstock}"
    local release="${RELEASE:-rootstock}"
    local local_port="${LOCAL_PORT:-9220}"
    local target="${TARGET:-}"
    local debug="${DEBUG:-false}"

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --cluster)    cluster="$2"; shift 2 ;;
            --namespace)  namespace="$2"; shift 2 ;;
            --release)    release="$2"; shift 2 ;;
            --local-port) local_port="$2"; shift 2 ;;
            --target)     target="$2"; shift 2 ;;
            --debug)      debug="true"; shift ;;
            -h|--help)    usage; exit 0 ;;
            *)            printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
        esac
    done

    export DEBUG="${debug}"
    # Default depends on the parsed namespace, so resolve it after flag parsing.
    target="${target:-http://redfish-mockup.${namespace}.svc.cluster.local:8000}"
    local context="kind-${cluster}"

    wait_for_rollout "${context}" "${namespace}" "${release}"
    start_port_forward "${context}" "${namespace}" "${release}" "${local_port}"
    wait_for_healthz "${local_port}" || die "/healthz never became ready"

    local body
    scrape_probe body "${local_port}" "${target}"
    print_probe_head "${body}"
    assert_metrics_present "${body}"
}

wait_for_rollout() {
    local context="$1" namespace="$2" release="$3"
    log_info "Waiting for deploy/${release} to be ready..."
    _exec kubectl --context "${context}" -n "${namespace}" rollout status \
        "deploy/${release}" --timeout=120s
}

stop_port_forward() {
    if [[ -n "${port_forward_pid:-}" ]]; then
        kill "${port_forward_pid}" 2>/dev/null || true
    fi
}

start_port_forward() {
    local context="$1" namespace="$2" release="$3" local_port="$4"
    log_info "Port-forwarding svc/${release} ${local_port}:9220 ..."
    trap stop_port_forward EXIT
    kubectl --context "${context}" -n "${namespace}" \
        port-forward "svc/${release}" "${local_port}:9220" >/dev/null 2>&1 &
    port_forward_pid=$!
}

wait_for_healthz() {
    local local_port="$1"
    local healthz_url="http://localhost:${local_port}/healthz"
    log_info "Waiting for /healthz ..."
    for _ in $(seq 1 30); do
        if curl -sf "${healthz_url}" >/dev/null 2>&1; then
            log_info "/healthz OK"
            return 0
        fi
        sleep 1
    done
    return 1
}

scrape_probe() {
    local result_var="$1" local_port="$2" target="$3"
    local probe_url="http://localhost:${local_port}/probe?target=${target}&labels=1"
    log_info "Scraping /probe against ${target} ..."
    _exec_output "${result_var}" curl -sf "${probe_url}" || die "/probe request failed"
}

print_probe_head() {
    local body="$1"
    local -a lines
    # Avoid `| head`: SIGPIPE would trip pipefail on large bodies.
    mapfile -t lines <<<"${body}"
    log_info "/probe output (first 20 lines):"
    printf '%s\n' "${lines[@]:0:20}" >&2
}

assert_metrics_present() {
    local body="$1"
    if grep -Eqi 'pdu_|power|energy|apparent' <<<"${body}"; then
        log_info "SUCCESS: rootstock scraped the Redfish mockup and emitted metrics."
    else
        die "no expected metrics found in /probe output."
    fi
}

main "$@"
