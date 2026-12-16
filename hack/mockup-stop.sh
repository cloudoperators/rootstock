#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# shellcheck source=_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
    cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Stop the DMTF Redfish mockup server container (no-op if not running).

Options:
  --container NAME    Container name (env: MOCKUP_CONTAINER, default: redfish-mockup)
  --debug             Enable debug logging (env: DEBUG, default: false)
  -h, --help          Show this help and exit
EOF
}

main() {
    local container="${MOCKUP_CONTAINER:-redfish-mockup}"

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --container) container="$2"; shift 2 ;;
            --debug)     export DEBUG=true; shift ;;
            -h|--help)   usage; exit 0 ;;
            *)           printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
        esac
    done

    stop_mockup_container "${container}"
}

stop_mockup_container() {
    local container="$1"
    log_info "Stopping Redfish mockup server '${container}'..."
    # A missing container is expected (e.g. already stopped).
    docker stop "${container}" >/dev/null 2>&1 || log_debug "container '${container}' not running"
}

main "$@"
