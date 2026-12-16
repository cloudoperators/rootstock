#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# shellcheck source=_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Check whether a pull request is eligible for automerge and write the result to GITHUB_OUTPUT.

Options:
  --pr NUMBER, --pr=NUMBER  PR number to check (env: PR_NUMBER, default: none -> eligible=false)
  --print                   Write outputs to stdout; overrides --github-output (env: PRINT, default: false)
  --github-output FILE      File to append outputs to (env: GITHUB_OUTPUT, default: /dev/stdout)
  --target-branch BRANCH    Branch PRs must target (env: TARGET_BRANCH, default: main)
  --blocked-labels LIST     Comma-separated labels that block merging
                            (env: BLOCKED_LABELS, default: invalid,WIP,wip,do-not-merge,DO-NOT-MERGE)
  --repo OWNER/NAME         Repository (env: GITHUB_REPOSITORY, default: cloudoperators/rootstock)
  --debug                   Print eligibility diagnostics (env: DEBUG, default: false)
  -h, --help                Show this help and exit

Examples:
  PR_NUMBER=42 $(basename "$0")
  $(basename "$0") --pr 42 --print
EOF
}

main() {
  local pr_number="${PR_NUMBER:-}"
  local print="${PRINT:-false}"
  local output_file="${GITHUB_OUTPUT:-/dev/stdout}"
  local target_branch="${TARGET_BRANCH:-main}"
  local blocked_labels="${BLOCKED_LABELS:-invalid,WIP,wip,do-not-merge,DO-NOT-MERGE}"
  local repo="${GITHUB_REPOSITORY:-cloudoperators/rootstock}"
  DEBUG="${DEBUG:-false}"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --pr)             pr_number="$2"; shift 2 ;;
      --pr=*)           pr_number="${1#*=}"; shift ;;
      --print)          print=true; shift ;;
      --github-output)  output_file="$2"; shift 2 ;;
      --target-branch)  target_branch="$2"; shift 2 ;;
      --blocked-labels) blocked_labels="$2"; shift 2 ;;
      --repo)           repo="$2"; shift 2 ;;
      --debug)          DEBUG=true; shift ;;
      -h|--help)        usage; exit 0 ;;
      *)                printf "Unknown option: %s\n" "$1" >&2; usage >&2; exit 1 ;;
    esac
  done

  [[ "$print" == "true" ]] && output_file=/dev/stdout

  if [ -z "$pr_number" ]; then
    log_debug "PR_NUMBER is empty - aborting"
    write_output "$output_file" "eligible=false"
    return
  fi

  log_info "Checking PR #${pr_number} for automerge eligibility"
  fetch_pr "$repo" "$pr_number"
  fetch_reviews "$repo" "$pr_number"

  if check_eligibility "$repo" "$target_branch" "$blocked_labels"; then
    log_info "PR #${pr_number} is eligible for automerge"
    emit_eligible_outputs "$output_file"
  else
    log_info "PR #${pr_number} is not eligible for automerge"
    write_output "$output_file" "eligible=false"
  fi
}

# write_output <file> <line>...: appends each line to the output file
write_output() {
  local output_file="$1"
  shift
  printf '%s\n' "$@" >> "$output_file"
}

# pr_field <jq_path>: reads a field from the global PR JSON
pr_field() {
  printf '%s' "$PR" | jq -r "$1"
}

# fetch_pr <repo> <pr_number>: populates globals PR and PR_BODY
fetch_pr() {
  local repo="$1" pr_number="$2"
  local fields="number,title,headRefName,baseRefName,baseRefOid,mergeStateStatus,url,isDraft,labels,reviewRequests"
  _exec_output PR gh pr view "$pr_number" --repo "$repo" --json "$fields"
  _exec_output PR_BODY gh pr view "$pr_number" --repo "$repo" --json body --jq '.body // ""'
}

# fetch_reviews <repo> <pr_number>: populates global REVIEWS with the latest [{login, state}] per reviewer
fetch_reviews() {
  local repo="$1" pr_number="$2" raw_reviews
  local filter='add
    | map(select(.state != "COMMENTED" and .state != "PENDING"))
    | group_by(.user.login)
    | map(max_by(.submitted_at))
    | map({login: .user.login, state})'
  _exec_output raw_reviews gh api "repos/${repo}/pulls/${pr_number}/reviews" --paginate
  REVIEWS=$(printf '%s' "$raw_reviews" | jq -s "$filter")
}

# has_codeowner_approved <repo>: succeeds if an approver is a CODEOWNERS user or team member
has_codeowner_approved() {
  local repo="$1"
  local codeowners_b64 codeowners_raw teams allowed_approvers approved_logins login team org slug

  _exec_output codeowners_b64 gh api "repos/${repo}/contents/.github/CODEOWNERS" --jq '.content'
  codeowners_raw=$(printf '%s' "$codeowners_b64" | base64 -d)
  teams=$(printf '%s' "$codeowners_raw" \
    | grep -v '^#' | grep -v '^[[:space:]]*$' \
    | grep -oE '@[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+' | sed 's/@//')
  allowed_approvers=$(printf '%s' "$codeowners_raw" \
    | grep -v '^#' | grep -v '^[[:space:]]*$' \
    | sed 's/@[a-zA-Z0-9_.-]*\/[a-zA-Z0-9_.-]*//g' \
    | grep -oE '@[a-zA-Z0-9_.-]+' | sed 's/@//')

  approved_logins=$(printf '%s' "$REVIEWS" \
    | jq -r '[.[] | select(.state == "APPROVED") | .login] | .[]')

  for login in $approved_logins; do
    if printf '%s\n' "$allowed_approvers" | grep -qx "$login"; then
      return 0
    fi
    for team in $teams; do
      org="${team%%/*}"
      slug="${team##*/}"
      # Non-membership is an expected 404, so probe silently.
      if gh api "orgs/${org}/teams/${slug}/memberships/${login}" \
          --silent >/dev/null 2>&1; then
        return 0
      fi
    done
  done
  return 1
}

# check_eligibility <repo> <target_branch> <blocked_labels>: succeeds if the PR may be automerged
check_eligibility() {
  local repo="$1" target_branch="$2" blocked_labels="$3"
  local base state draft blocked_label changes_requested codeowner_approved eligible

  base=$(pr_field .baseRefName)
  state=$(pr_field .mergeStateStatus)
  draft=$(pr_field .isDraft)
  blocked_label=$(printf '%s' "$PR" | jq -r --arg bl "$blocked_labels" '
    ($bl | split(",")) as $list | .labels[].name | select(IN($list[]))
  ' | head -1)
  changes_requested=$(printf '%s' "$REVIEWS" \
    | jq '[.[] | select(.state == "CHANGES_REQUESTED")] | length')

  if has_codeowner_approved "$repo"; then codeowner_approved="true"
  else                                    codeowner_approved="false"
  fi

  eligible="true"

  if [ "$base" != "$target_branch" ] \
    || [ "$state" != "CLEAN" ] \
    || [ "$changes_requested" -gt 0 ] \
    || [ "$codeowner_approved" != "true" ] \
    || [ "$draft" = "true" ] \
    || [ -n "$blocked_label" ]; then
    eligible="false"
  fi

  debug_eligibility "$eligible" "$target_branch" "$base" "$state" "$changes_requested" \
    "$codeowner_approved" "$draft" "$blocked_label"

  [[ "$eligible" == "true" ]]
}

# debug_eligibility <eligible> <target_branch> <base> <state> <changes_requested>
#                   <codeowner_approved> <draft> <blocked_label>
debug_eligibility() {
  local eligible="$1" target_branch="$2" base="$3" state="$4" changes_requested="$5" \
        codeowner_approved="$6" draft="$7" blocked_label="$8"

  log_debug "eligible=$eligible"
  log_debug "pr_number=$(pr_field .number)"
  if [ "$eligible" = "true" ]; then
    log_debug "pr_title=$(pr_field .title)"
    log_debug "pr_url=$(pr_field .url)"
    log_debug "head_ref=$(pr_field .headRefName)"
    log_debug "base_sha=$(pr_field .baseRefOid)"
  fi
  log_debug "base=$base ?= $target_branch"
  log_debug "merge_state_status=$state ?= CLEAN"
  log_debug "changes_requested=$changes_requested ?= 0"
  log_debug "codeowner_approved=$codeowner_approved ?= true"
  log_debug "is_draft=$draft ?= false"
  log_debug "blocked_label=${blocked_label:-<none>}"
  log_debug "pr_body=$PR_BODY"
}

# emit_eligible_outputs <file>: writes eligible=true and the PR fields used by the merge job
emit_eligible_outputs() {
  local output_file="$1"
  write_output "$output_file" \
    "eligible=true" \
    "pr_number=$(pr_field .number)" \
    "pr_title=$(pr_field .title)" \
    "pr_url=$(pr_field .url)" \
    "head_ref=$(pr_field .headRefName)" \
    "base_sha=$(pr_field .baseRefOid)" \
    "pr_body<<__BODY__" \
    "$PR_BODY" \
    "__BODY__"
}

main "$@"
