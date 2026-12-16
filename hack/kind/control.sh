#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# shellcheck source=../_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../_helper.sh"

usage() {
    cat <<EOF
Usage: $(basename "${BASH_SOURCE[0]}") [OPTIONS] <command> [args]

Manage the local kind cluster for rootstock.

Commands:
  create   [NAME]  Create a kind cluster (default: --cluster)
  delete   [NAME]  Delete a kind cluster (default: --cluster)
  prepare          Build/load mockup image, ensure namespace, deploy redfish mockup
  cleanup          Uninstall rootstock and delete its namespace
  deploy           Load rootstock image and install/upgrade the Helm chart
  validate         Validate the running deployment via port-forward + probe

Options:
  --cluster NAME   Kind cluster name (env: KIND_CLUSTER, default: rootstock)
  --image IMAGE    Rootstock image (env: IMAGE,
                   default: ghcr.io/cloudoperators/rootstock:0.0.0-dev-\$USER)
  --values FILE    Extra Helm values for 'deploy'; skipped if missing
                   (env: VALUES_FILE, default: ./tmp/local_values.yaml)
  --debug          Log executed commands (env: DEBUG, default: false)
  -h, --help       Show this help and exit
EOF
}

main() {
    SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
    CHART_DIR="${REPO_ROOT}/k8s_configuration/chart"

    KIND_CLUSTER="${KIND_CLUSTER:-rootstock}"
    IMAGE="${IMAGE:-ghcr.io/cloudoperators/rootstock:0.0.0-dev-$(lowercase_user)}"
    VALUES_FILE="${VALUES_FILE:-${REPO_ROOT}/tmp/local_values.yaml}"
    DEBUG="${DEBUG:-false}"

    local args=()
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --cluster) KIND_CLUSTER="${2:?--cluster requires a value}"; shift 2 ;;
            --image)   IMAGE="${2:?--image requires a value}"; shift 2 ;;
            --values)  VALUES_FILE="${2:?--values requires a value}"; shift 2 ;;
            --debug)   DEBUG=true; shift ;;
            -h|--help) usage; exit 0 ;;
            -*)        usage >&2; die "Unknown option: '$1'" ;;
            *)         args+=("$1"); shift ;;
        esac
    done
    export DEBUG
    set -- "${args[@]+"${args[@]}"}"

    local command="${1:-}"
    shift || true

    CONTEXT="kind-${KIND_CLUSTER}"
    split_image_ref "${IMAGE}"

    case "${command}" in
        create)   cmd_create "$@" ;;
        delete)   cmd_delete "$@" ;;
        prepare)  resolve_chart_metadata; cmd_prepare ;;
        cleanup)  resolve_chart_metadata; cmd_cleanup ;;
        deploy)   resolve_chart_metadata; cmd_deploy ;;
        validate) resolve_chart_metadata; cmd_validate ;;
        help)     usage ;;
        "")       usage >&2; die "No command specified." ;;
        *)        usage >&2; die "Unknown command: '${command}'" ;;
    esac
}

# Lowercase: the dev tag doubles as a Helm chart version, from which Greenhouse
# derives RFC 1123 (lowercase-only) Kubernetes object names.
lowercase_user() {
    printf '%s' "${USER:-$(id -un)}" | tr '[:upper:]' '[:lower:]'
}

# A colon in the last path segment signals a tag (registry ports stay intact).
split_image_ref() {
    local image="$1"
    if [[ "${image##*/}" == *:* ]]; then
        IMAGE_TAG="${image##*:}"
        IMAGE_REPO="${image%:"${IMAGE_TAG}"}"
    else
        IMAGE_TAG="latest"
        IMAGE_REPO="${image}"
    fi
}

resolve_chart_metadata() {
    local manifest
    _exec_output manifest helm template "${CHART_DIR}" --show-only templates/serviceaccount.yaml
    _exec_output CHART_NAMESPACE yq -r '.metadata.namespace' <<<"${manifest}"
    _exec_output CHART_RELEASE yq -r '.metadata.labels."app.kubernetes.io/instance"' <<<"${manifest}"
}

cmd_create() {
    local name="${1:-${KIND_CLUSTER}}"
    if kind get clusters 2>/dev/null | grep -qx "${name}"; then
        log_info "Kind cluster '${name}' already exists — skipping."
        return
    fi
    log_info "Creating kind cluster '${name}'..."
    _exec kind create cluster --name "${name}"
    log_info "Kind cluster '${name}' is ready."
}

cmd_delete() {
    local name="${1:-${KIND_CLUSTER}}"
    log_info "Deleting kind cluster '${name}'..."
    _exec kind delete cluster --name "${name}"
}

cmd_prepare() {
    log_info "Building redfish mockup image..."
    _exec docker build -t rootstock-mockup:latest \
        -f "${SCRIPT_DIR}/Dockerfile.mockup" "${REPO_ROOT}"

    log_info "Loading mockup image into kind cluster '${KIND_CLUSTER}'..."
    _exec kind load docker-image rootstock-mockup:latest --name "${KIND_CLUSTER}"

    log_info "Ensuring namespace '${CHART_NAMESPACE}'..."
    _exec "kubectl --context '${CONTEXT}' create namespace '${CHART_NAMESPACE}' \
        --dry-run=client -o yaml | kubectl --context '${CONTEXT}' apply -f -"

    log_info "Deploying redfish mockup..."
    _exec kubectl --context "${CONTEXT}" -n "${CHART_NAMESPACE}" \
        apply -f "${SCRIPT_DIR}/redfish-mockup.yaml"
    _exec kubectl --context "${CONTEXT}" -n "${CHART_NAMESPACE}" \
        rollout status deploy/redfish-mockup --timeout=120s

    log_info "Cluster prepared — run 'deploy' to install rootstock."
}

cmd_cleanup() {
    log_info "Uninstalling Helm release '${CHART_RELEASE}'..."
    _exec helm --kube-context "${CONTEXT}" uninstall "${CHART_RELEASE}" \
        --namespace "${CHART_NAMESPACE}" 2>/dev/null || true

    log_info "Deleting namespace '${CHART_NAMESPACE}'..."
    _exec kubectl --context "${CONTEXT}" delete namespace "${CHART_NAMESPACE}" \
        --ignore-not-found --wait

    log_info "Cleanup complete."
}

cmd_deploy() {
    log_info "Loading '${IMAGE}' into kind cluster '${KIND_CLUSTER}'..."
    _exec kind load docker-image "${IMAGE}" --name "${KIND_CLUSTER}"

    local values_args=()
    if [[ -f "${VALUES_FILE}" ]]; then
        log_info "Using additional values file '${VALUES_FILE}'."
        values_args=(--values "${VALUES_FILE}")
    else
        log_info "Values file '${VALUES_FILE}' not found — skipping --values."
    fi

    log_info "Installing/upgrading Helm chart '${CHART_RELEASE}'..."
    _exec helm --kube-context "${CONTEXT}" upgrade --install "${CHART_RELEASE}" "${CHART_DIR}" \
        --namespace "${CHART_NAMESPACE}" --create-namespace \
        --set image.repository="${IMAGE_REPO}" \
        --set image.tag="${IMAGE_TAG}" \
        --set image.pullPolicy=IfNotPresent \
        "${values_args[@]+"${values_args[@]}"}" \
        --wait --timeout 30s

    log_info "Rootstock deployed — run 'validate' to probe it."
}

cmd_validate() {
    _exec "${SCRIPT_DIR}/verify.sh" --cluster "${KIND_CLUSTER}" \
        --namespace "${CHART_NAMESPACE}" --release "${CHART_RELEASE}"
}

main "$@"
