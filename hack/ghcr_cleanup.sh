#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Delete container image versions of a GHCR package via the GitHub REST API.

Self-contained replacement for dataaxiom/ghcr-cleanup-action. Requires the "gh" CLI
authenticated with "packages: write" on the owning organization (GITHUB_TOKEN suffices).

Options:
  --owner VALUE            Organization owning the package
                           (env: OWNER, default: \$GITHUB_REPOSITORY_OWNER)
  --package VALUE          Container package name
                           (env: PACKAGE, default: name part of \$GITHUB_REPOSITORY)
  --delete-tag VALUE       Delete versions carrying this exact tag (env: DELETE_TAG, default: none)
  --delete-tag-glob GLOB   Delete versions with a tag matching GLOB ('*', '?')
                           (env: DELETE_TAG_GLOB, default: none)
  --delete-untagged        Also delete untagged versions (env: DELETE_UNTAGGED, default: false)
  --dry-run                Log what would be deleted without deleting (env: DRY_RUN, default: false)
  --debug                  Enable debug logging (env: DEBUG, default: false)
  --help                   Show this help and exit

At least one of --delete-tag, --delete-tag-glob, or --delete-untagged is required.
EOF
}

main() {
  local owner="${OWNER:-${GITHUB_REPOSITORY_OWNER:-}}"
  local package="${PACKAGE:-$(default_package_name)}"
  local delete_tag="${DELETE_TAG:-}"
  local delete_glob="${DELETE_TAG_GLOB:-}"
  local delete_untagged="${DELETE_UNTAGGED:-false}"
  local dry_run="${DRY_RUN:-false}"
  DEBUG="${DEBUG:-false}"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --owner)           owner="$2"; shift 2 ;;
      --package)         package="$2"; shift 2 ;;
      --delete-tag)      delete_tag="$2"; shift 2 ;;
      --delete-tag-glob) delete_glob="$2"; shift 2 ;;
      --delete-untagged) delete_untagged="true"; shift ;;
      --dry-run)         dry_run="true"; shift ;;
      --debug)           DEBUG="true"; shift ;;
      --help)            usage; exit 0 ;;
      *)                 printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
    esac
  done

  validate_target "$owner" "$package"
  validate_selection "$delete_tag" "$delete_glob" "$delete_untagged"

  local versions ids
  versions="$(list_versions "$owner" "$package")"
  ids="$(select_version_ids "$versions" "$delete_tag" "$delete_glob" "$delete_untagged")"

  if [[ -z "$ids" ]]; then
    log_info "No matching package versions to delete in ${owner}/${package}"
    return 0
  fi

  delete_versions "$owner" "$package" "$dry_run" "$ids"
}

# default_package_name prints the repo part of GITHUB_REPOSITORY (owner/repo -> repo).
default_package_name() {
  [[ -n "${GITHUB_REPOSITORY:-}" ]] && printf '%s' "${GITHUB_REPOSITORY##*/}"
  return 0
}

validate_target() {
  local owner="$1" package="$2"
  [[ -n "$owner" ]]   || die "missing --owner (or OWNER / GITHUB_REPOSITORY_OWNER)"
  [[ -n "$package" ]] || die "missing --package (or PACKAGE / GITHUB_REPOSITORY)"
  command -v gh >/dev/null 2>&1 || die 'this script requires the "gh" CLI'
  command -v jq >/dev/null 2>&1 || die 'this script requires "jq"'
}

validate_selection() {
  local tag="$1" glob="$2" untagged="$3"
  if [[ -z "$tag" && -z "$glob" && "$untagged" != "true" ]]; then
    die "nothing to do: pass --delete-tag, --delete-tag-glob, and/or --delete-untagged"
  fi
}

# list_versions prints a JSON array of {id, tags} for all package versions.
list_versions() {
  local owner="$1" package="$2" raw
  _exec_output raw gh api --paginate "/orgs/${owner}/packages/container/${package}/versions?per_page=100" \
    --jq '.[] | {id, tags: (.metadata.container.tags // [])}' || return
  printf '%s' "$raw" | jq -s '.'
}

# select_version_ids prints IDs (one per line) matching any of the selection criteria.
select_version_ids() {
  local versions="$1" tag="$2" glob="$3" untagged="$4"
  local regex="" untagged_json="false"
  [[ -n "$glob" ]] && regex="$(glob_to_regex "$glob")"
  [[ "$untagged" == "true" ]] && untagged_json="true"

  printf '%s' "$versions" | jq -r \
    --arg tag "$tag" \
    --arg regex "$regex" \
    --argjson untagged "$untagged_json" \
    '.[]
     | select(
         ($untagged and (.tags | length) == 0)
         or ($tag   != "" and (.tags | index($tag)) != null)
         or ($regex != "" and (.tags | any(test("^" + $regex + "$"))))
       )
     | .id'
}

# glob_to_regex translates '*' and '?' and escapes other regex metacharacters.
glob_to_regex() {
  local glob="$1" out="" ch i
  for ((i = 0; i < ${#glob}; i++)); do
    ch="${glob:i:1}"
    case "$ch" in
      '*') out+='.*' ;;
      '?') out+='.' ;;
      '.'|'+'|'('|')'|'['|']'|'{'|'}'|'^'|'$'|'|') out+="\\${ch}" ;;
      $'\\') out+="\\\\" ;;
      *) out+="$ch" ;;
    esac
  done
  printf '%s' "$out"
}

delete_versions() {
  local owner="$1" package="$2" dry_run="$3" ids="$4"
  local count id
  count="$(printf '%s\n' "$ids" | grep -c . || true)"
  log_info "Deleting ${count} package version(s) of ${owner}/${package}"
  while IFS= read -r id; do
    [[ -n "$id" ]] || continue
    if [[ "$dry_run" == "true" ]]; then
      log_info "[dry-run] would delete version ${id}"
      continue
    fi
    log_info "Deleting version ${id}"
    _exec gh api -X DELETE "/orgs/${owner}/packages/container/${package}/versions/${id}"
  done <<< "$ids"
}

main "$@"
