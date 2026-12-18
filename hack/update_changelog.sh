#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# Regenerates CHANGELOG.md in full with --bump, so every untagged commit is
# (re-)labeled under the next version. During automerge the squash commit does
# not exist yet and is injected via --commit-msg.

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Regenerate CHANGELOG.md (or print the next bumped version) via git-cliff.

Options:
  --repo-dir PATH      Target git repository (env: REPO_DIR, default: cwd)
  --config PATH        git-cliff config file (env: CLIFF_CONFIG, default: auto-discovery)
  --commit-msg MSG     Inject MSG as a virtual commit (env: COMMIT_MSG)
  --base-commit SHA    Range endpoint (env: BASE_COMMIT, default: tip of main)
  --start-commit SHA   First commit of the changelog (env: CHANGELOG_START_COMMIT, default: 8585d9f)
  --get-version        Print the next bumped version instead of writing CHANGELOG.md
  --debug              Log executed commands (env: DEBUG=true)
  --help               Show this help and exit
EOF
}

main() {
  local start_commit="${CHANGELOG_START_COMMIT:-8585d9f2727bfe5d1bf91074340b20bcc7eecaad}"
  local commit_msg="${COMMIT_MSG:-}"
  local base_commit="${BASE_COMMIT:-}"
  local repo_dir="${REPO_DIR:-$PWD}"
  local cliff_config="${CLIFF_CONFIG:-}"
  local print_version="false"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --repo-dir)     repo_dir="${2:-}";     shift 2 ;;
      --config)       cliff_config="${2:-}"; shift 2 ;;
      --commit-msg)   commit_msg="${2:-}";   shift 2 ;;
      --base-commit)  base_commit="${2:-}";  shift 2 ;;
      --start-commit) start_commit="${2:-}"; shift 2 ;;
      --debug)        export DEBUG=true;     shift ;;
      --get-version)  print_version=true;    shift ;;
      --help)         usage; exit 0 ;;
      *)              log_error "unknown parameter: $1"; usage >&2; exit 1 ;;
    esac
  done

  [[ -n "$start_commit" ]] || die "--start-commit must not be empty"

  repo_dir="$(resolve_repo_dir "$repo_dir")"
  if [[ -z "$base_commit" ]]; then
    base_commit="$(resolve_tip_of_main "$repo_dir")"
  fi

  run_git_cliff "$repo_dir" "$cliff_config" "$print_version" "$commit_msg" "$start_commit" "$base_commit"
}

# Absolute path keeps --output and --repository independent of the caller's cwd.
resolve_repo_dir() {
  local repo_dir="$1"

  [[ -n "$repo_dir" ]] || die "--repo-dir must not be empty"
  [[ -d "$repo_dir" ]] || die "repository directory not found: ${repo_dir}"

  (cd "$repo_dir" && pwd)
}

# Off main, use origin/main to exclude PR-only commits.
# Explicit `|| exit` because `set -e` is not inherited in command substitution.
resolve_tip_of_main() {
  local repo_dir="$1"

  local branch
  _exec_output branch git -C "$repo_dir" rev-parse --abbrev-ref HEAD || exit $?

  local tip
  if [[ "$branch" == "main" ]]; then
    _exec_output tip git -C "$repo_dir" rev-parse HEAD || exit $?
  else
    _exec_output tip git -C "$repo_dir" rev-parse --verify --quiet 'origin/main^{commit}' \
      || die "origin/main not found; fetch main or pass --base-commit"
    log_warn "using origin/main as range endpoint; run 'git fetch' if it may be stale"
  fi

  printf '%s\n' "$tip"
}

run_git_cliff() {
  local repo_dir="$1"
  local cliff_config="$2"
  local print_version="$3"
  local commit_msg="$4"
  local start_commit="$5"
  local base_commit="$6"

  local cliff_args=(--bump --repository "${repo_dir}")

  # Privileged CI pins a trusted config: a fork's cliff.toml can run arbitrary postprocessors.
  if [[ -n "${cliff_config}" ]]; then
    cliff_args+=(--config "${cliff_config}")
  fi

  if [[ "$print_version" == "true" ]]; then
    cliff_args+=(--bumped-version)
  else
    cliff_args+=(--output "${repo_dir}/CHANGELOG.md")
  fi

  if [[ -n "$commit_msg" ]]; then
    local commit_msg_without_trailing_newlines
    commit_msg_without_trailing_newlines="$(printf '%s' "${commit_msg}")"
    cliff_args+=(--with-commit "${commit_msg_without_trailing_newlines}")
  fi
  cliff_args+=("${start_commit}^..${base_commit}")

  _exec git cliff "${cliff_args[@]}"
}

main "$@"
