#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# Not cwd-relative: in privileged CI the cwd is an untrusted fork checkout.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

source "${SCRIPT_DIR}/_helper.sh"



usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Write the next release version into VERSION.yaml and the Helm Chart.yaml.

Options:
  --repo-dir PATH    Target git repository (env: REPO_DIR, default: cwd)
  --config PATH      git-cliff config file (env: CLIFF_CONFIG)
  --base-commit SHA  Range endpoint (env: BASE_COMMIT)
  --debug            Log executed commands (env: DEBUG=true)
  --help             Show this help and exit
EOF
}

main() {
  local repo_dir="${REPO_DIR:-$PWD}"
  local cliff_config="${CLIFF_CONFIG:-}"
  local base_commit="${BASE_COMMIT:-}"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --repo-dir)    repo_dir="${2:-}";     shift 2 ;;
      --config)      cliff_config="${2:-}"; shift 2 ;;
      --base-commit) base_commit="${2:-}";  shift 2 ;;
      --debug)       export DEBUG=true;     shift ;;
      --help)        usage; exit 0 ;;
      *)             log_error "unknown parameter: $1"; usage >&2; exit 1 ;;
    esac
  done

  repo_dir="$(resolve_repo_dir "$repo_dir")"

  local version
  version="$(compute_next_version "$repo_dir" "$cliff_config" "$base_commit")"

  log_info "Setting version to ${version}"
  write_version "$version" "${repo_dir}/VERSION.yaml"
  write_version "$version" "${repo_dir}/k8s_configuration/chart/Chart.yaml"
}

resolve_repo_dir() {
  local repo_dir="$1"

  [[ -n "$repo_dir" ]] || die "--repo-dir must not be empty"
  [[ -d "$repo_dir" ]] || die "repository directory not found: ${repo_dir}"

  (cd "$repo_dir" && pwd)
}

# Prints the next semver without a leading "v".
# Explicit `|| exit` because `set -e` is not inherited in command substitution.
compute_next_version() {
  local repo_dir="$1"
  local cliff_config="$2"
  local base_commit="$3"

  local changelog_args=(--repo-dir "$repo_dir" --get-version)
  if [[ -n "$cliff_config" ]]; then changelog_args+=(--config "$cliff_config"); fi
  if [[ -n "$base_commit" ]]; then changelog_args+=(--base-commit "$base_commit"); fi

  # DEBUG=false keeps debug logs out of the captured stdout.
  local next_version
  _exec_output next_version \
    env DEBUG=false "${SCRIPT_DIR}/update_changelog.sh" "${changelog_args[@]}" || exit $?

  local version="${next_version#v}"
  local semver_re='^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9][a-zA-Z0-9.]*)?$'
  if ! [[ "$version" =~ $semver_re ]]; then
    die "could not determine next version (got: '${next_version}')"
  fi

  printf '%s\n' "$version"
}

write_version() {
  local version="$1"
  local file="$2"

  local sed_inplace=(-i)
  if [[ "$(uname)" == "Darwin" ]]; then sed_inplace=(-i ''); fi

  log_debug "Updating ${file}"
  _exec sed "${sed_inplace[@]}" "s|^version:.*|version: ${version}|" "$file"
}

main "$@"
