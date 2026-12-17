#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Delete container image versions of a GHCR package via the GitHub REST API.

Deletes:
  * versions tagged --delete-tag / --delete-tag-glob, plus their platform
    manifests and cosign signatures
  * with --delete-untagged: untagged manifests and orphaned signatures

Never deletes manifests or signatures still referenced by a kept tag.

Requires gh, jq, curl, and a token with "packages: write".

Options:
  --owner VALUE        organization that owns the package (env: OWNER, default: \$GITHUB_REPOSITORY_OWNER)
  --package VALUE      container package name           (env: PACKAGE, default: repo name)
  --registry VALUE     container registry host          (env: REGISTRY, default: ghcr.io)
  --token VALUE        token for gh and registry reads  (env: GH_TOKEN; prefer the env var)
  --delete-tag VALUE   delete versions carrying this exact tag       (env: DELETE_TAG)
  --delete-tag-glob V  delete versions carrying a tag matching glob V (env: DELETE_TAG_GLOB)
  --delete-untagged    also delete untagged and orphaned versions     (env: DELETE_UNTAGGED=true)
  --dry-run            print what would be deleted without deleting   (env: DRY_RUN=true)
  --help               Show this help and exit

At least one of --delete-tag, --delete-tag-glob, or --delete-untagged is required.
EOF
}

# Manifest media types accepted when reading manifests from the registry.
MANIFEST_ACCEPT="application/vnd.oci.image.index.v1+json"
MANIFEST_ACCEPT+=",application/vnd.oci.image.manifest.v1+json"
MANIFEST_ACCEPT+=",application/vnd.docker.distribution.manifest.list.v2+json"
MANIFEST_ACCEPT+=",application/vnd.docker.distribution.manifest.v2+json"

# Tags written by cosign: the OCI referrers tag schema "sha256-<hex>" (cosign
# v3) and the legacy "sha256-<hex>.sig|.att|.sbom" tags (cosign v2).
REFERRER_TAG_REGEX='^sha256-(?<hex>[0-9a-f]{64})(\.(sig|att|sbom))?$'

main() {
  local owner="${OWNER:-${GITHUB_REPOSITORY_OWNER:-}}"
  local package="${PACKAGE:-}"
  local registry="${REGISTRY:-ghcr.io}"
  local token="${GH_TOKEN:-}"
  local delete_tag="${DELETE_TAG:-}"
  local delete_glob="${DELETE_TAG_GLOB:-}"
  local delete_untagged="${DELETE_UNTAGGED:-false}"
  local dry_run="${DRY_RUN:-false}"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --owner)           owner="$2"; shift 2 ;;
      --package)         package="$2"; shift 2 ;;
      --registry)        registry="$2"; shift 2 ;;
      --token)           token="$2"; shift 2 ;;
      --delete-tag)      delete_tag="$2"; shift 2 ;;
      --delete-tag-glob) delete_glob="$2"; shift 2 ;;
      --delete-untagged) delete_untagged="true"; shift ;;
      --dry-run)         dry_run="true"; shift ;;
      --help)            usage; exit 0 ;;
      *) printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
    esac
  done

  if [[ -z "$package" && -n "${GITHUB_REPOSITORY:-}" ]]; then
    package="${GITHUB_REPOSITORY##*/}"
  fi

  [[ -n "$owner" ]]   || die "missing --owner (or GITHUB_REPOSITORY_OWNER)"
  [[ -n "$package" ]] || die "missing --package (or GITHUB_REPOSITORY)"
  check_dependencies

  if [[ -z "$delete_tag" && -z "$delete_glob" && "$delete_untagged" != "true" ]]; then
    die "nothing to do: pass --delete-tag, --delete-tag-glob, and/or --delete-untagged"
  fi

  # gh only reads GH_TOKEN, so --token must be exported.
  if [[ -n "$token" ]]; then
    export GH_TOKEN="$token"
  fi
  # Stop gh from opening a pager on interactive terminals.
  export GH_PAGER=cat

  local versions
  versions="$(list_versions "$owner" "$package")"
  versions="$(classify_versions "$versions" "$delete_tag" "$delete_glob")"

  local registry_token children
  registry_token="$(fetch_registry_token "$registry" "$owner" "$package" "$token")"
  children="$(fetch_children "$versions" "$registry" "$owner" "$package" "$registry_token")"

  local selected
  selected="$(select_versions "$versions" "$children" "$delete_untagged")"

  if [[ "$(jq 'length' <<< "$selected")" -eq 0 ]]; then
    log_info "No matching package versions to delete in ${owner}/${package}"
    return 0
  fi

  delete_versions "$owner" "$package" "$dry_run" "$selected"
}

check_dependencies() {
  local cmd
  for cmd in gh jq curl; do
    command -v "$cmd" >/dev/null 2>&1 || die "this script requires the \"${cmd}\" CLI"
  done
}

# In GHCR the version "name" is the manifest digest.
list_versions() {
  local owner="$1" package="$2" output
  _exec_output output gh api --paginate \
    "/orgs/${owner}/packages/container/${package}/versions?per_page=100" \
    --jq '.[] | {id, digest: .name, tags: (.metadata.container.tags // [])}'
  jq -s '.' <<< "$output"
}

# Kinds: drop (matches delete tag), referrer (only cosign tags; "subjects" are
# the signed digests), keep (any other tag), untagged.
classify_versions() {
  local versions="$1" tag="$2" glob="$3"
  # cosign v3 OCI referrer tags, plus legacy cosign v2 .sig/.att/.sbom tags.
  local referrer_regex='^sha256-(?<hex>[0-9a-f]{64})(\.(sig|att|sbom))?$'
  local regex=""
  if [[ -n "$glob" ]]; then
    regex="$(glob_to_regex "$glob")"
  fi

  jq \
    --arg tag "$tag" \
    --arg regex "$regex" \
    --arg referrer "$referrer_regex" \
    'map(
       . as $v
       | if (.tags | length) == 0 then .kind = "untagged"
         elif ($tag != "" and (.tags | index($tag)) != null)
           or ($regex != "" and (.tags | any(test("^" + $regex + "$"))))
         then .kind = "drop"
         elif (.tags | all(test($referrer)))
         then .kind = "referrer"
           | .subjects = [$v.tags[] | capture($referrer).hex | "sha256:" + .]
         else .kind = "keep"
         end
     )' <<< "$versions"
}

# Supports '*' and '?'; all other regex metacharacters are escaped.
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

# Credentials go via curl config on stdin to keep them out of ps and DEBUG logs.
fetch_registry_token() {
  local registry="$1" owner="$2" package="$3" token="$4" response
  local url="https://${registry}/token?scope=repository:${owner}/${package}:pull&service=${registry}"
  local config=""
  if [[ -n "$token" ]]; then
    config="user = \"token:${token}\""
  fi
  _exec_output response curl -fsS --config - "$url" <<< "$config"
  jq -er '.token' <<< "$response" || die "registry ${registry} did not return a token"
}

# Maps each tagged digest to the digests it references. Aborts on any read
# failure, since a missing child list would leave kept manifests unprotected.
fetch_children() {
  local versions="$1" registry="$2" owner="$3" package="$4" registry_token="$5"
  local digest manifest children="{}"
  while IFS= read -r digest; do
    [[ -n "$digest" ]] || continue
    manifest="$(fetch_manifest "$registry" "$owner" "$package" "$registry_token" "$digest")" \
      || die "failed to read manifest ${digest}; refusing to delete anything"
    children="$(jq -c \
      --arg digest "$digest" \
      --argjson manifest "$manifest" \
      '.[$digest] = [$manifest.manifests[]?.digest]' <<< "$children")"
  done < <(jq -r '.[] | select(.kind != "untagged") | .digest' <<< "$versions")
  printf '%s' "$children"
}

fetch_manifest() {
  local registry="$1" owner="$2" package="$3" registry_token="$4" digest="$5"
  local url="https://${registry}/v2/${owner}/${package}/manifests/${digest}"
  local accept="application/vnd.oci.image.index.v1+json"
  accept+=",application/vnd.oci.image.manifest.v1+json"
  accept+=",application/vnd.docker.distribution.manifest.list.v2+json"
  accept+=",application/vnd.docker.distribution.manifest.v2+json"
  _exec curl -fsS --config - -H "Accept: ${accept}" "$url" \
    <<< "header = \"Authorization: Bearer ${registry_token}\""
}

# Kept versions, their children, and their signatures are protected (to a
# fixpoint). Deletes dropped/untagged versions, their children, and their
# signatures, minus the protected set.
select_versions() {
  local versions="$1" children="$2" untagged="$3"
  jq \
    --argjson children "$children" \
    --argjson untagged "$([[ "$untagged" == "true" ]] && echo true || echo false)" \
    '. as $v
     | def desc: [recurse(($children[.] // [])[])];
       def referrers_of($digests):
         $v | map(select(.kind == "referrer" and any(.subjects[]; IN($digests[])))) | map(.digest);
       def expand: map(desc[]) as $p | ($p + referrers_of($p)) | map(desc[]) | unique;
       def fixpoint: expand as $next | if $next == . then . else ($next | fixpoint) end;
     ($v | map(select(.kind == "keep") | .digest) | unique | fixpoint) as $protected
     | ($v | map(select(.kind == "drop") | .digest | desc[])) as $dropped
     | (if $untagged then $v | map(select(.kind == "untagged") | .digest) else [] end) as $loose
     | ($dropped + $loose) as $base
     | ($v
        | map(select(.kind == "referrer" and ($untagged or any(.subjects[]; IN($base[])))))
        | map(.digest | desc[])) as $signatures
     | (($base + $signatures | unique) - $protected) as $doomed
     | $v | map(select(.digest | IN($doomed[])))
     # delete images before the manifests they reference
     | sort_by({drop: 0, referrer: 1, keep: 2, untagged: 3}[.kind])' <<< "$versions"
}

delete_versions() {
  local owner="$1" package="$2" dry_run="$3" selected="$4"
  local id digest tags
  log_info "Deleting $(jq 'length' <<< "$selected") package version(s) of ${owner}/${package}"
  while IFS=$'\t' read -r id digest tags; do
    [[ -n "$id" ]] || continue
    if [[ "$dry_run" == "true" ]]; then
      log_info "[dry-run] would delete version ${id} ${digest} [${tags}]"
      continue
    fi
    log_info "Deleting version ${id} ${digest} [${tags}]"
    _exec gh api -X DELETE "/orgs/${owner}/packages/container/${package}/versions/${id}" >/dev/null
  done < <(jq -r '.[] | [.id, .digest, (.tags | join(","))] | @tsv' <<< "$selected")
}

main "$@"
