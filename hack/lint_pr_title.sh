#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Validate a PR title against Conventional Commits: type(optional scope)!: subject

Options:
  --title VALUE   PR title to validate                (env: PR_TITLE)
  --types VALUE   Allowed types, whitespace-separated (env: ALLOWED_TYPES, default: "fix feat docs chore")
  --debug         Enable debug logging                (env: DEBUG, default: false)
  --help          Show this help and exit
EOF
}

main() {
  local title="${PR_TITLE:-}"
  local types="${ALLOWED_TYPES:-fix feat docs chore}"
  DEBUG="${DEBUG:-false}"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --title) title="$2"; shift 2 ;;
      --types) types="$2"; shift 2 ;;
      --debug) DEBUG=true; shift ;;
      --help)  usage; exit 0 ;;
      *)       printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
    esac
  done

  [[ -n "$title" ]] || die "missing --title (or PR_TITLE)"

  local type_alt regex
  type_alt="$(build_type_alternation "$types")"
  [[ -n "$type_alt" ]] || die "no allowed types configured"
  regex="$(conventional_commit_regex "$type_alt")"
  log_debug "regex: ${regex}"

  if ! title_matches "$title" "$regex"; then
    report_invalid_title "$title" "$types"
    return 1
  fi
  log_info "PR title is valid: \"${title}\""
}

title_matches() {
  local title="$1" regex="$2"
  [[ "$title" =~ $regex ]]
}

# Prints the types joined with "|", e.g. "fix|feat|docs|chore".
build_type_alternation() {
  local types="$1"
  local type_alt="" t
  for t in $types; do
    type_alt+="${type_alt:+|}${t}"
  done
  printf '%s' "$type_alt"
}

# Subject must contain at least one non-space character.
conventional_commit_regex() {
  local type_alt="$1"
  printf '%s' "^(${type_alt})(\([^)]+\))?!?: +.*[^[:space:]].*$"
}

report_invalid_title() {
  local title="$1" types="$2"
  local examples='"feat: add probe endpoint", "fix(redfish): handle 401", "chore!: drop go 1.26"'
  log_error "Invalid PR title: \"${title}\""
  log_error "It must follow the Conventional Commits format: type(optional scope): subject"
  log_error "Allowed types: ${types// /, }"
  log_error "Examples: ${examples}"
}

main "$@"
