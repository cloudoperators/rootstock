#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# shellcheck source=_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
    cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Start the DMTF Redfish mockup server in Docker and wait until it is ready.

Options:
  --mockup-path PATH  Mockup data dir (env: PDU_MOCKUP_PATH, default: <repo>/testdata/pdu-mockup)
  --port PORT         Host port (env: MOCKUP_PORT, default: 8000)
  --container NAME    Container name (env: MOCKUP_CONTAINER, default: redfish-mockup)
  --debug             Enable debug logging (env: DEBUG, default: false)
  -h, --help          Show this help and exit
EOF
}

main() {
    local script_dir
    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    local mockup_path="${PDU_MOCKUP_PATH:-${script_dir}/../testdata/pdu-mockup}"
    local port="${MOCKUP_PORT:-8000}"
    local container="${MOCKUP_CONTAINER:-redfish-mockup}"
    local image="dmtf/redfish-mockup-server:latest"
    local wait_seconds=30

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --mockup-path) mockup_path="$2"; shift 2 ;;
            --port)        port="$2"; shift 2 ;;
            --container)   container="$2"; shift 2 ;;
            --debug)       export DEBUG=true; shift ;;
            -h|--help)     usage; exit 0 ;;
            *)             printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
        esac
    done

    [[ -d "${mockup_path}" ]] || die "mockup path not found: ${mockup_path}"

    start_mockup_container "${image}" "${container}" "${port}" "${mockup_path}"
    wait_for_mockup "${port}" "${wait_seconds}"
}

start_mockup_container() {
    local image="$1" container="$2" port="$3" mockup_path="$4"
    local abs_mockup_path
    abs_mockup_path="$(realpath "${mockup_path}")"

    log_info "Starting Redfish mockup server '${container}' on port ${port}..."
    _exec docker run -d --rm \
        --name "${container}" \
        -p "${port}:8000" \
        -v "${abs_mockup_path}:/usr/src/app/pdu-mockup" \
        "${image}" -D pdu-mockup >/dev/null
}

wait_for_mockup() {
    local port="$1" wait_seconds="$2"
    local url="http://localhost:${port}/redfish/v1/PowerEquipment"

    log_info "Waiting for mockup server to be ready..."
    for _ in $(seq 1 "${wait_seconds}"); do
        if curl -sf "${url}" >/dev/null 2>&1; then
            log_info "Mockup server ready."
            return 0
        fi
        sleep 1
    done

    die "mockup server did not start within ${wait_seconds}s"
}

main "$@"
