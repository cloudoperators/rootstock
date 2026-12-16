#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Render a Go coverage report against the target branch baseline and post it as a PR comment.
CI mode (GITHUB_ACTIONS set): downloads coverage from the current run's artifact; needs GH_TOKEN
with "pull-requests: write" and "actions: read".
Local mode: reads --coverage-file (run "make test-unit" first) and writes ${LOCAL_REPORT_FILE}.

Options:
  --repo VALUE               owner/repo slug
                             (env: GH_REPO/GITHUB_REPOSITORY, default: cloudoperators/rootstock)
  --pr VALUE                 pull request number (env: PR_NUMBER)
  --run-id VALUE             current workflow run id, CI only (env: GITHUB_RUN_ID)
  --root-package VALUE       Go import path prefix
                             (env: ROOT_PACKAGE, default: github.com/cloudoperators/rootstock)
  --baseline-workflow VALUE  baseline workflow file (env: BASELINE_WORKFLOW, default: main-and-release.yaml)
  --target-branch VALUE      branch to compare with (env: TARGET_BRANCH, default: main)
  --artifact-name VALUE      coverage artifact name (env: COVERAGE_ARTIFACT_NAME, default: code-coverage)
  --coverage-file VALUE      coverage file name (env: COVERAGE_FILE_NAME, default: coverage.out)
  --cli-version VALUE        go-coverage-report version (env: CLI_VERSION, default: v1.5.0)
  --skip-comment             render report only; do not comment (env: SKIP_COMMENT=true)
  --local                    force local mode (env: GITHUB_ACTIONS; local mode when unset)
  --debug                    enable debug logging (env: DEBUG=true, default: false)
  --help                     Show this help and exit
EOF
}

# Global so the EXIT trap can still see it after main returns.
workdir=""

# Hidden marker lets later runs find and delete their own previous comments.
COMMENT_MARKER="<!-- rootstock-coverage-report -->"

LOCAL_REPORT_FILE="coverage-report.md"

main() {
  local repo="${GH_REPO:-${GITHUB_REPOSITORY:-cloudoperators/rootstock}}"
  local pr_number="${PR_NUMBER:-}"
  local run_id="${GITHUB_RUN_ID:-}"
  local root_package="${ROOT_PACKAGE:-github.com/cloudoperators/rootstock}"
  local baseline_workflow="${BASELINE_WORKFLOW:-main-and-release.yaml}"
  local target_branch="${TARGET_BRANCH:-main}"
  local artifact_name="${COVERAGE_ARTIFACT_NAME:-code-coverage}"
  local coverage_file="${COVERAGE_FILE_NAME:-coverage.out}"
  local cli_version="${CLI_VERSION:-v1.5.0}"
  local skip_comment="${SKIP_COMMENT:-false}"
  local local_mode="false"
  [[ -n "${GITHUB_ACTIONS:-}" ]] || local_mode="true"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --repo)              repo="$2"; shift 2 ;;
      --pr)                pr_number="$2"; shift 2 ;;
      --run-id)            run_id="$2"; shift 2 ;;
      --root-package)      root_package="$2"; shift 2 ;;
      --baseline-workflow) baseline_workflow="$2"; shift 2 ;;
      --target-branch)     target_branch="$2"; shift 2 ;;
      --artifact-name)     artifact_name="$2"; shift 2 ;;
      --coverage-file)     coverage_file="$2"; shift 2 ;;
      --cli-version)       cli_version="$2"; shift 2 ;;
      --skip-comment)      skip_comment="true"; shift ;;
      --local)             local_mode="true"; shift ;;
      --debug)             export DEBUG="true"; shift ;;
      --help)              usage; exit 0 ;;
      *) printf "Unknown option: %s\n" "$1" >&2; usage; exit 1 ;;
    esac
  done

  local report_file=""
  resolve_coverage_mode "$local_mode" "$coverage_file"
  validate_inputs "$repo" "$local_mode" "$run_id"
  export GH_REPO="$repo"

  setup_workdir
  install_cli "$cli_version"

  local new_cov="$workdir/new-coverage.out"
  local old_cov="$workdir/old-coverage.out"
  local changed_files="$workdir/changed-files.json"
  local report="$workdir/coverage-comment.md"
  local baseline_run_id="" baseline_sha="" baseline_run_url=""

  load_current_coverage "$local_mode" "$coverage_file" "$run_id" "$artifact_name" "$new_cov"
  load_baseline_coverage "$baseline_workflow" "$target_branch" "$artifact_name" "$coverage_file" "$old_cov"
  build_changed_files "$pr_number" "$target_branch" "$changed_files"
  render_report "$root_package" "$old_cov" "$new_cov" "$changed_files" \
    "$baseline_sha" "$baseline_run_id" "$baseline_run_url" "$report"
  publish_report "$report" "$report_file" "$skip_comment" "$repo" "$pr_number"
}

# resolve_coverage_mode sets the caller's skip_comment/report_file: local runs have no PR to comment on.
resolve_coverage_mode() {
  local local_mode="$1" coverage_file="$2"
  [[ "$local_mode" == "true" ]] || return 0
  [[ -f "$coverage_file" ]] || die "${coverage_file} not found - run 'make test-unit' first to generate it"
  skip_comment="true"
  report_file="$LOCAL_REPORT_FILE"
}

validate_inputs() {
  local repo="$1" local_mode="$2" run_id="$3"
  [[ -n "$repo" ]] || die "missing --repo (or GH_REPO/GITHUB_REPOSITORY)"
  # Only CI downloads the current coverage from a run artifact.
  if [[ "$local_mode" != "true" ]]; then
    [[ -n "$run_id" ]] || die "missing --run-id (or GITHUB_RUN_ID)"
  fi
  command -v gh >/dev/null 2>&1 || die 'this script requires the "gh" CLI'
  command -v go >/dev/null 2>&1 || die 'this script requires the "go" toolchain'
}

setup_workdir() {
  workdir="$(mktemp -d)"
  trap 'if [[ -n "${workdir:-}" && -d "${workdir}" ]]; then rm -rf "${workdir}"; fi' EXIT
}

# install_cli installs the pinned go-coverage-report CLI and puts GOPATH/bin on PATH.
install_cli() {
  local version="$1"
  local gobin
  _exec_output gobin go env GOPATH
  gobin="${gobin}/bin"
  if [[ ! -x "$gobin/go-coverage-report" ]]; then
    log_info "Installing go-coverage-report@${version}"
    _exec go install "github.com/fgrosse/go-coverage-report/cmd/go-coverage-report@${version}"
  fi
  case ":$PATH:" in
    *":$gobin:"*) ;;
    *) export PATH="$gobin:$PATH" ;;
  esac
}

load_current_coverage() {
  local local_mode="$1" coverage_file="$2" run_id="$3" artifact_name="$4" dest="$5"
  if [[ "$local_mode" == "true" ]]; then
    log_info "Using local coverage profile '${coverage_file}'"
    cp "$coverage_file" "$dest"
    return 0
  fi
  download_current_coverage "$run_id" "$artifact_name" "$coverage_file" "$dest"
}

download_current_coverage() {
  local run_id="$1" artifact_name="$2" coverage_file="$3" dest="$4"
  local dir="$workdir/current"
  log_info "Downloading current coverage artifact '${artifact_name}' from run ${run_id}"
  _exec gh run download "$run_id" --name="$artifact_name" --dir="$dir"
  [[ -f "$dir/$coverage_file" ]] || die "artifact '${artifact_name}' does not contain '${coverage_file}'"
  mv "$dir/$coverage_file" "$dest"
}

# load_baseline_coverage sets the caller's baseline_* vars; falls back to an empty baseline.
load_baseline_coverage() {
  local workflow="$1" branch="$2" artifact_name="$3" coverage_file="$4" dest="$5"
  if ! find_baseline_run "$workflow" "$branch"; then
    log_warn "No successful baseline run found on ${branch}; reporting current coverage only"
    : > "$dest"
    return 0
  fi
  if download_baseline_coverage "$baseline_run_id" "$artifact_name" "$coverage_file" "$dest"; then
    log_info "Using baseline run ${baseline_run_id} (commit ${baseline_sha:0:7})"
    return 0
  fi
  log_warn "Baseline artifact could not be downloaded; reporting current coverage only"
  : > "$dest"
  baseline_run_id="" baseline_sha="" baseline_run_url=""
}

# find_baseline_run sets the caller's baseline_* vars from the latest successful push run.
find_baseline_run() {
  local workflow="$1" branch="$2"
  local json
  if ! _exec_output json gh run list \
      --workflow="$workflow" \
      --branch="$branch" \
      --event=push \
      --status=success \
      --limit=1 \
      --json=databaseId,headSha,url; then
    return 1
  fi
  baseline_run_id="$(printf '%s' "$json" | jq -r '.[0].databaseId // empty')"
  baseline_sha="$(printf '%s' "$json" | jq -r '.[0].headSha // empty')"
  baseline_run_url="$(printf '%s' "$json" | jq -r '.[0].url // empty')"
  [[ -n "$baseline_run_id" ]]
}

# download_baseline_coverage stays silent on failure: expired artifacts are expected.
download_baseline_coverage() {
  local run_id="$1" artifact_name="$2" coverage_file="$3" dest="$4"
  local dir="$workdir/baseline"
  if ! gh run download "$run_id" --name="$artifact_name" --dir="$dir" 2>/dev/null; then
    return 1
  fi
  [[ -f "$dir/$coverage_file" ]] || return 1
  mv "$dir/$coverage_file" "$dest"
}

# build_changed_files writes changed non-vendor *.go files as the JSON array go-coverage-report expects.
build_changed_files() {
  local pr_number="$1" target_branch="$2" dest="$3"
  if [[ -n "$pr_number" ]]; then
    log_info "Collecting changed Go files of PR #${pr_number}"
    _exec gh pr view "$pr_number" --json files \
      --jq '[.files[].path | select(endswith(".go")) | select(startswith("vendor/") | not)]' \
      > "$dest"
    return 0
  fi
  log_info "Collecting changed Go files from 'git diff' against ${target_branch}"
  {
    git diff --name-only "${target_branch}...HEAD" 2>/dev/null \
      | { grep -E '\.go$' || true; } \
      | { grep -v '^vendor/' || true; } \
      | jq -R -s -c 'split("\n") | map(select(length > 0))'
  } > "$dest"
}

render_report() {
  local root_package="$1" old_cov="$2" new_cov="$3" changed_files="$4"
  local baseline_sha="$5" baseline_run_id="$6" baseline_run_url="$7" dest="$8"

  local baseline_flags=()
  if [[ -n "$baseline_sha" ]]; then
    baseline_flags=(
      -baseline-commit="$baseline_sha"
      -baseline-run-id="$baseline_run_id"
      -baseline-run-url="$baseline_run_url"
    )
  fi

  log_info "Rendering coverage report"
  _exec go-coverage-report \
    -root="$root_package" \
    "${baseline_flags[@]}" \
    "$old_cov" \
    "$new_cov" \
    "$changed_files" \
    > "$dest"
}

# publish_report writes the report to report_file (if set) and comments on the PR unless skipped.
publish_report() {
  local report="$1" report_file="$2" skip_comment="$3" repo="$4" pr_number="$5"

  if [[ ! -s "$report" ]]; then
    log_info "No coverage report generated (no changed Go files); nothing to comment"
    if [[ -n "$report_file" ]]; then
      : > "$report_file"
      log_info "Wrote empty coverage report to ${report_file}"
    fi
    return 0
  fi

  prepend_marker "$report"

  if [[ -n "$report_file" ]]; then
    cp "$report" "$report_file"
    log_info "Wrote coverage report to ${report_file}"
  fi

  if [[ "$skip_comment" == "true" ]]; then
    log_info "SKIP_COMMENT=true; rendered report but not commenting"
    [[ -n "$report_file" ]] || cat "$report"
    return 0
  fi

  [[ -n "$pr_number" ]] || die "missing --pr (or PR_NUMBER) but a comment was requested"
  post_comment "$repo" "$pr_number" "$report"
}

prepend_marker() {
  local report="$1" tmp
  tmp="$(mktemp)"
  {
    printf '%s\n\n' "$COMMENT_MARKER"
    cat "$report"
  } > "$tmp"
  mv "$tmp" "$report"
}

# post_comment replaces previous coverage comments so the PR keeps exactly one, at the bottom.
post_comment() {
  local repo="$1" pr_number="$2" report="$3"
  delete_previous_comments "$repo" "$pr_number"
  log_info "Creating new coverage comment"
  _exec gh pr comment "$pr_number" --body-file="$report"
}

delete_previous_comments() {
  local repo="$1" pr_number="$2"
  local id
  while IFS= read -r id; do
    [[ -n "$id" ]] || continue
    log_info "Deleting previous coverage comment ${id}"
    _exec gh api --method DELETE "repos/${repo}/issues/comments/${id}"
  done < <(find_existing_comments "$repo" "$pr_number")
}

# find_existing_comments prints IDs of bot coverage comments; "Coverage Δ" matches pre-marker comments.
find_existing_comments() {
  local repo="$1" pr_number="$2"
  # --slurp yields an array of per-page arrays; `add` flattens them.
  gh api --paginate --slurp "repos/${repo}/issues/${pr_number}/comments" \
    | jq -r \
      '(add // [])
       | [ .[] | select(.user.login == "github-actions[bot]") ] as $bot
       | ( [ $bot[] | select(.body | contains("'"$COMMENT_MARKER"'")) ]
           + [ $bot[] | select(.body | test("Coverage Δ")) ] )
       | unique_by(.id)
       | .[].id'
}

main "$@"
