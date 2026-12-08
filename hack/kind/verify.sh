#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../_helper.sh"

PF_PID=""

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS] [KIND_CLUSTER] [NAMESPACE] [RELEASE]

Verify a rootstock deployment in a kind cluster: wait for the rollout,
port-forward the service and check the /healthz, /ready and /metrics endpoints.

Positional arguments are accepted for backwards compatibility and are
equivalent to the corresponding flags.

Options:
  --kind-cluster VALUE   kind cluster name (env: KIND_CLUSTER, default: rootstock-local)
  --namespace VALUE      namespace of the release (env: NAMESPACE, default: rootstock)
  --release VALUE        Helm release / service name (env: RELEASE, default: rootstock)
  --local-port VALUE     local port for the port-forward (env: LOCAL_PORT, default: 9220)
  --help                 Show this help and exit
EOF
}

main() {
  local kind_cluster="${KIND_CLUSTER:-rootstock-local}"
  local namespace="${NAMESPACE:-rootstock}"
  local release="${RELEASE:-rootstock}"
  local local_port="${LOCAL_PORT:-9220}"
  local positional=()

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --kind-cluster) kind_cluster="$2"; shift 2 ;;
      --namespace)    namespace="$2"; shift 2 ;;
      --release)      release="$2"; shift 2 ;;
      --local-port)   local_port="$2"; shift 2 ;;
      --help)         usage; exit 0 ;;
      -*)             printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
      *)              positional+=("$1"); shift ;;
    esac
  done

  if [[ ${#positional[@]} -gt 3 ]]; then
    usage
    die "too many positional arguments"
  fi

  kind_cluster="${positional[0]:-$kind_cluster}"
  namespace="${positional[1]:-$namespace}"
  release="${positional[2]:-$release}"

  local context="kind-${kind_cluster}"

  wait_for_rollout "$context" "$namespace" "$release"
  start_port_forward "$context" "$namespace" "$release" "$local_port"
  wait_for_healthz "$local_port"
  check_ready "$local_port"
  check_metrics "$local_port"

  log_info "SUCCESS: rootstock is up and serving /healthz, /ready and /metrics."
}

wait_for_rollout() {
  local context="$1" namespace="$2" release="$3"
  log_info "Waiting for the rootstock deployment to be ready..."
  _exec kubectl --context "$context" -n "$namespace" rollout status \
    "deploy/${release}" --timeout=120s
}

stop_port_forward() {
  if [[ -n "$PF_PID" ]]; then
    kill "$PF_PID" 2>/dev/null || true
  fi
}

start_port_forward() {
  local context="$1" namespace="$2" release="$3" local_port="$4"
  log_info "Port-forwarding svc/${release} ${local_port}:9220 ..."
  kubectl --context "$context" -n "$namespace" \
    port-forward "svc/${release}" "${local_port}:9220" >/dev/null 2>&1 &
  PF_PID=$!
  trap stop_port_forward EXIT
}

wait_for_healthz() {
  local local_port="$1"
  local url="http://localhost:${local_port}/healthz"
  log_info "Waiting for /healthz ..."

  for _ in $(seq 1 30); do
    if curl -sf "$url" >/dev/null 2>&1; then
      log_info "  /healthz OK"
      return 0
    fi
    sleep 1
  done

  die "/healthz never became ready"
}

check_ready() {
  local local_port="$1"
  log_info "Checking /ready ..."
  _exec curl -sf "http://localhost:${local_port}/ready" -o /dev/null \
    || die "/ready request failed"
  log_info "  /ready OK"
}

check_metrics() {
  local local_port="$1"
  local body
  log_info "Checking /metrics ..."
  _exec_output body curl -sf "http://localhost:${local_port}/metrics" \
    || die "/metrics request failed"

  log_debug "/metrics output (head):"
  log_debug "$(head -n 20 <<<"$body")"

  # The process exposes the default Go/process collectors; PDU metrics are not
  # served yet because the scrape manager is not wired into the binary.
  if ! grep -Eq '^go_goroutines ' <<<"$body"; then
    die "no expected metrics found in /metrics output"
  fi

  log_info "  /metrics OK"
}

main "$@"
