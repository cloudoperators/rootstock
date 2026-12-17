#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
#
# Compare a change with main to help identify performance regressions. Measuring
# both sides on one machine avoids comparing results from different CI runners.
# Alternating base and PR rounds reduces time-dependent noise; it cannot remove
# all effects of CPU throttling or other workloads on a shared runner.
#
# The base worktree contains the selected main commit (default origin/main).
# The PR worktree starts at that commit and merges in the selected change, so
# unrelated changes already on main are included equally on both sides.
# Each round runs every benchmark under ./performance/... on base, then PR.
# benchstat compares the samples and prints medians, differences, and statistical
# significance. Its native output is used unchanged: there is no custom report
# or regression gate. Merge, build, benchmark, and benchstat errors still fail.
#
# Results remain in PERFTEST_COMPARE_OUT (default performance-results/):
#   base.txt       raw Go benchmark output from all base rounds
#   pr.txt         raw Go benchmark output from all PR rounds
#   benchstat.txt  native comparison, also streamed to the terminal
# The Performance workflow uploads these three files individually, unarchived.
# Raw files can be compared again with benchstat. Only temporary worktrees and
# the temporary benchstat installation are removed when the script exits.
# Automatic fork-PR runs are disabled by the caller; manual refs must be trusted.

set -euo pipefail

# shellcheck source=_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

main() {
  local base="${PERFTEST_BASE:-origin/main}" ref="${PERFTEST_REF:-HEAD}"
  local rounds="${PERFTEST_ROUNDS:-6}" time="${PERFTEST_TIME:-2s}" cpu="${PERFTEST_CPU:-1,4}"
  local timeout="${PERFTEST_TIMEOUT:-10m}" output="${PERFTEST_COMPARE_OUT:-performance-results}"
  local version="${PERFTEST_BENCHSTAT_VERSION:-v0.0.0-20261209194708-331cfee220ce}"
  local debug="${DEBUG:-false}"
  # Flags override environment settings; defaults live here rather than in helpers.
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --base) base="$2"; shift 2 ;;
      --ref) ref="$2"; shift 2 ;;
      --rounds) rounds="$2"; shift 2 ;;
      --time) time="$2"; shift 2 ;;
      --cpu) cpu="$2"; shift 2 ;;
      --timeout) timeout="$2"; shift 2 ;;
      --output) output="$2"; shift 2 ;;
      --benchstat-version) version="$2"; shift 2 ;;
      --debug) debug="$2"; shift 2 ;;
      --help) usage; return ;;
      *) die "Unknown option: $1" ;;
    esac
  done
  DEBUG="$debug"
  validate_rounds "$rounds"
  prepare_checkouts "$base" "$ref"
  # Install a pinned tool into the temporary directory, not from either checkout.
  _exec env GOBIN="$workdir/bin" go install "golang.org/x/perf/cmd/benchstat@${version}"
  run_rounds "$rounds" "$time" "$cpu" "$timeout" "$output"
  validate_results "$output"
  # Keep benchstat's table unchanged in both the terminal and the artifact.
  _exec "$workdir/bin/benchstat" "$output/base.txt" "$output/pr.txt" | tee "$output/benchstat.txt"
}

usage() {
  cat <<'EOF'
Usage: bash hack/performance_compare.sh [OPTIONS]
Compare main with the PR merged into main on the same machine.

Options (flag, environment variable, default):
  --base REF                PERFTEST_BASE                 origin/main
  --ref REF                 PERFTEST_REF                  HEAD
  --rounds N                PERFTEST_ROUNDS               6
  --time VALUE              PERFTEST_TIME                 2s
  --cpu LIST                PERFTEST_CPU                  1,4
  --timeout VALUE           PERFTEST_TIMEOUT              10m (per package run)
  --output PATH             PERFTEST_COMPARE_OUT          performance-results
  --benchstat-version VER    PERFTEST_BENCHSTAT_VERSION    v0.0.0-20261209194708-331cfee220ce
  --debug BOOL              DEBUG                         false
  --help                    Show this help

Requires git, Go, and bash. Uncommitted changes are not included.
Each round runs all benchmarks under ./performance/... on base, then PR.
Build, merge, benchmark, and benchstat errors fail. Differences do not fail the stage.
EOF
}

validate_rounds() {
  [[ "$1" =~ ^[1-9][0-9]*$ ]] || die '--rounds must be a positive integer'
}

prepare_checkouts() {
  local repo base_sha ref_sha file
  _exec_output repo git rev-parse --show-toplevel
  resolve_commit "$1" base_sha
  resolve_commit "$2" ref_sha
  _exec mkdir -p "$output"
  output="$(cd "$output" && pwd)"
  # Never leave previous successful results visible after a failed rerun.
  for file in base.txt pr.txt benchstat.txt; do
    : > "$output/$file"
  done
  log_info "Comparing base $base_sha with PR $ref_sha"
  # The EXIT trap cleans up even if a merge, benchmark, or comparison fails.
  workdir="$(mktemp -d)"
  trap 'cleanup' EXIT
  # Detached worktrees leave the user's branch and working files untouched.
  _exec git -C "$repo" worktree add --detach "$workdir/base" "$base_sha"
  _exec git -C "$repo" worktree add --detach "$workdir/pr" "$base_sha"
  # We need the merged tree, not a commit; --no-ff prevents a fast-forward update.
  # The throwaway identity avoids requiring local git author configuration.
  _exec git -C "$workdir/pr" -c user.name=performance -c user.email=performance@localhost \
    merge --no-commit --no-ff "$ref_sha"
}

resolve_commit() {
  local ref="$1" variable="$2" sha
  # A requested PR SHA may not be in the local clone yet, especially in CI.
  if ! sha="$(git rev-parse --verify "${ref}^{commit}" 2>/dev/null)"; then
    _exec git fetch --no-tags origin "$ref"
    _exec_output sha git rev-parse --verify 'FETCH_HEAD^{commit}'
  fi
  printf -v "$variable" '%s' "$sha"
}

run_rounds() {
  local rounds="$1" time="$2" cpu="$3" timeout="$4" output="$5" round side
  : > "$output/base.txt"
  : > "$output/pr.txt"
  # Interleave the sides rather than measuring all base samples before all PRs.
  for ((round = 1; round <= rounds; round++)); do
    for side in base pr; do
      log_info "Round $round/$rounds: $side"
      # Go chooses each package's working directory and runs benchmarks serially.
      # Build caching reuses compilation between rounds; compilation is not timed.
      # -run excludes ordinary tests; -count=1 supplies one sample per round/CPU.
      # tee appends raw results while showing progress; pipefail preserves errors.
      (cd "$workdir/$side" && \
        _exec go test ./performance/... -run='^$' -bench=. -benchmem \
          -benchtime="$time" -count=1 -cpu="$cpu" -timeout="$timeout") \
        | tee -a "$output/$side.txt"
    done
  done
}

validate_results() {
  local output="$1" side
  # Missing benchmarks (for example, before they land on main) cannot be compared.
  for side in base pr; do
    grep -q '^Benchmark' "$output/$side.txt" || die "$side revision has no benchmarks under performance/"
  done
}

cleanup() {
  # Unregister worktrees before deleting the scratch directory. Cleanup errors
  # must not replace the original command's failure status.
  git worktree remove --force "$workdir/base" 2>/dev/null || true
  git worktree remove --force "$workdir/pr" 2>/dev/null || true
  rm -rf "$workdir"
}

main "$@"
