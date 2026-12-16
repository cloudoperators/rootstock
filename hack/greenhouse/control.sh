#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
#
# control.sh — create or delete a local Greenhouse-in-kind dev environment.
set -euo pipefail

# shellcheck source=../_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../_helper.sh"

greenhouse_repo="https://github.com/cloudoperators/greenhouse"
demo_org="demo"

admin_cluster="greenhouse-admin"
remote_cluster="greenhouse-remote"
admin_context="kind-${admin_cluster}"
remote_context="kind-${remote_cluster}"

rootstock_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
workdir="${rootstock_root}/tmp/greenhouse/setup"
greenhouse_dir="${workdir}/greenhouse"

usage() {
    cat <<EOF
Usage: $(basename "$0") [--debug] <command> [OPTIONS]

Create or delete a local Greenhouse-in-kind dev environment.

Commands:
  create    Clone Greenhouse and run its make setup targets.
  delete    Delete the kind clusters, registry container, and workdir.

Global options (valid before or after the command):
  --debug                  Verbose debug logging (env: DEBUG, default: false)
  -h, --help               Show this help and exit

create options:
  --ref REF                Greenhouse git tag/commit to clone
                           (env: GREENHOUSE_REF, default: v0.18.0)
  --setup-targets "T1 T2"  Greenhouse make targets to run
                           (env: GREENHOUSE_SETUP_TARGETS, default: "setup-manager setup-demo")
EOF
}

main() {
    local ref="${GREENHOUSE_REF:-v0.18.0}"
    # setup-dashboard is skipped: flaky locally and not needed for PluginDefinition checks.
    local setup_targets="${GREENHOUSE_SETUP_TARGETS:-setup-manager setup-demo}"
    DEBUG="${DEBUG:-false}"
    local cmd=""

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --ref)           require_value "$@"; ref="$2"; shift 2 ;;
            --setup-targets) require_value "$@"; setup_targets="$2"; shift 2 ;;
            --debug)         DEBUG=true; shift ;;
            -h|--help)       usage; exit 0 ;;
            create|delete)
                [[ -z "$cmd" ]] || { usage; die "unexpected argument: $1"; }
                cmd="$1"; shift ;;
            *)               usage; die "unknown argument: $1" ;;
        esac
    done
    export DEBUG

    case "$cmd" in
        create) cmd_create "$ref" "$setup_targets" ;;
        delete) cmd_delete ;;
        *)      usage; die "command required: create or delete" ;;
    esac
}

require_value() {
    [[ $# -ge 2 && -n "$2" ]] || die "$1 requires a value"
}

cmd_create() {
    local ref="$1" setup_targets="$2"
    preflight_tools
    check_registry_port
    fetch_greenhouse "$ref"
    bring_up_greenhouse "$setup_targets"
}

cmd_delete() {
    log_info "removing kind clusters, registry, and workdir"
    kind delete cluster --name "$admin_cluster" >/dev/null 2>&1 || true
    kind delete cluster --name "$remote_cluster" >/dev/null 2>&1 || true
    docker rm -f registry >/dev/null 2>&1 || true
    rm -rf "$workdir"
    log_info "removed clusters, registry, and workdir"
}

preflight_tools() {
    local missing=() t
    for t in docker kind kubectl git make; do
        command -v "$t" >/dev/null 2>&1 || missing+=("$t")
    done
    if ((${#missing[@]})); then
        die "missing required tools: ${missing[*]}"
    fi
    docker info >/dev/null 2>&1 || die "docker daemon is not reachable (is Docker running?)"
    log_info "all tools present and docker daemon reachable"
}

# Greenhouse hard-codes registry port 5000; only our stale `registry` container is auto-removed.
check_registry_port() {
    local port=5000

    if docker inspect registry >/dev/null 2>&1; then
        log_warn "removing stale 'registry' container from a previous run"
        docker rm -f registry >/dev/null 2>&1 || true
    fi

    local holder=""
    if command -v lsof >/dev/null 2>&1; then
        # lsof exits non-zero when nothing listens.
        holder="$(lsof -nP -iTCP:${port} -sTCP:LISTEN 2>/dev/null | awk 'NR>1 {print $1; exit}' || true)"
    fi
    [[ -z "$holder" ]] && return 0

    local hint="free the process using host port ${port} and re-run"
    if [[ "$holder" == ControlCe* ]]; then
        hint="macOS AirPlay Receiver is using port ${port}. Disable it in System Settings"
        hint+=" -> General -> AirDrop & Handoff -> AirPlay Receiver, then re-run"
    fi
    die "host port ${port} is in use by '${holder}' (needed by Greenhouse's local registry). ${hint}."
}

fetch_greenhouse() {
    local ref="$1"
    log_info "fetching Greenhouse @ ${ref}"
    _exec mkdir -p "$workdir"
    if [[ -d "$greenhouse_dir" ]]; then
        if [[ -d "${greenhouse_dir}/.git" ]]; then
            local have
            have="$(git -C "$greenhouse_dir" describe --tags --always 2>/dev/null || printf 'unknown')"
            if [[ "$have" == "$ref" ]]; then
                log_info "existing clone already at ${ref}, reusing"
                return 0
            fi
            log_warn "existing clone is at '${have}', re-cloning at ${ref}"
        else
            log_warn "incomplete clone found at ${greenhouse_dir}, re-cloning"
        fi
        rm -rf "$greenhouse_dir"
    fi
    _exec git clone --depth 1 --branch "$ref" "$greenhouse_repo" "$greenhouse_dir" \
        || die "failed to clone Greenhouse @ ${ref}"
    log_info "cloned Greenhouse into ${greenhouse_dir}"
}

bring_up_greenhouse() {
    local targets=()
    read -ra targets <<<"$1"
    ((${#targets[@]})) || die "no Greenhouse setup targets given"

    log_info "running Greenhouse 'make ${targets[*]}' (slow, can be flaky on first run)"
    _exec make -C "$greenhouse_dir" "${targets[@]}" \
        || die "Greenhouse 'make ${targets[*]}' failed (see output above)"

    _exec kubectl config get-contexts "$admin_context" >/dev/null \
        || die "kube context ${admin_context} not found"
    log_info "Greenhouse is up (admin=${admin_context}, remote=${remote_context}, org ns=${demo_org})"

    # Without the CRD, PluginDefinition applies fail cryptically.
    _exec kubectl --context "$admin_context" get crd plugindefinitions.greenhouse.sap >/dev/null \
        || die "PluginDefinition CRD missing on ${admin_context}"
    log_info "PluginDefinition CRD present"
}

main "$@"
