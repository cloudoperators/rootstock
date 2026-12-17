#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

# shellcheck source=_helper.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

main() {
  local base="${PERFTEST_BASE:-origin/main}" ref="${PERFTEST_REF:-HEAD}"
  local rounds="${PERFTEST_ROUNDS:-6}" time="${PERFTEST_TIME:-2s}" cpu="${PERFTEST_CPU:-1,4}"
  local timeout="${PERFTEST_TIMEOUT:-10m}" output="${PERFTEST_COMPARE_OUT:-performance-results}"
  local max_time="${PERFTEST_MAX_TIME_PCT:-20}" max_bytes="${PERFTEST_MAX_BYTES_PCT:-10}"
  local max_allocs="${PERFTEST_MAX_ALLOCS_PCT:-10}" fail="${PERFTEST_FAIL_ON_REGRESSION:-false}"
  local version="${PERFTEST_BENCHSTAT_VERSION:-v0.0.0-20261209194708-331cfee220ce}"
  local debug="${DEBUG:-false}"
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --base) base="$2"; shift 2 ;;
      --ref) ref="$2"; shift 2 ;;
      --rounds) rounds="$2"; shift 2 ;;
      --time) time="$2"; shift 2 ;;
      --cpu) cpu="$2"; shift 2 ;;
      --timeout) timeout="$2"; shift 2 ;;
      --output) output="$2"; shift 2 ;;
      --max-time-pct) max_time="$2"; shift 2 ;;
      --max-bytes-pct) max_bytes="$2"; shift 2 ;;
      --max-allocs-pct) max_allocs="$2"; shift 2 ;;
      --fail-on-regression) fail="$2"; shift 2 ;;
      --benchstat-version) version="$2"; shift 2 ;;
      --debug) debug="$2"; shift 2 ;;
      --help) usage; return ;;
      *) die "Unknown option: $1" ;;
    esac
  done
  DEBUG="$debug"
  validate_settings "$rounds" "$fail" "$max_time" "$max_bytes" "$max_allocs"
  local tools
  tools="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  prepare_checkouts "$base" "$ref"
  build_benchmark "$workdir/base" "$workdir/base.test"
  build_benchmark "$workdir/pr" "$workdir/pr.test"
  # Install outside either checkout, with a pinned version and no PR tooling.
  _exec env GOBIN="$workdir/bin" go install "golang.org/x/perf/cmd/benchstat@${version}"
  run_rounds "$rounds" "$time" "$cpu" "$timeout" "$output"
  _exec "$workdir/bin/benchstat" "$output/base.txt" "$output/pr.txt" > "$output/benchstat.txt"
  _exec python3 "$tools/performance_report.py" "$output/benchstat.txt" \
    --max-time-pct "$max_time" --max-bytes-pct "$max_bytes" --max-allocs-pct "$max_allocs" \
    --fail-on-regression "$fail" --report "$output/report.md"
}

usage() {
  cat <<'EOF'
Usage: bash hack/performance_compare.sh [OPTIONS]
Compare main with the PR merged into main on the same machine.

Options (flag, environment variable, default):
  --base REF                PERFTEST_BASE                 origin/main
  --ref REF                 PERFTEST_REF                  HEAD
  --rounds N                PERFTEST_ROUNDS               6 (minimum 6)
  --time VALUE              PERFTEST_TIME                 2s
  --cpu LIST                PERFTEST_CPU                  1,4
  --timeout VALUE           PERFTEST_TIMEOUT              10m (per binary run)
  --output PATH             PERFTEST_COMPARE_OUT          performance-results
  --max-time-pct N           PERFTEST_MAX_TIME_PCT         20
  --max-bytes-pct N          PERFTEST_MAX_BYTES_PCT        10
  --max-allocs-pct N         PERFTEST_MAX_ALLOCS_PCT       10
  --fail-on-regression BOOL  PERFTEST_FAIL_ON_REGRESSION   false
  --benchstat-version VER    PERFTEST_BENCHSTAT_VERSION    v0.0.0-20261209194708-331cfee220ce
  --debug BOOL              DEBUG                         false
  --help                    Show this help

Requires git, Go, and python3. Uncommitted changes are not included.
Each binary is built once; each round runs base then PR, once per CPU setting.
Build, merge, benchmark, and report errors always fail, even in report-only mode.
EOF
}

validate_settings() {
  [[ "$1" =~ ^[0-9]+$ && "$1" -ge 6 ]] || die 'Use at least six rounds for benchstat'
  [[ "$2" == true || "$2" == false ]] || die '--fail-on-regression must be true or false'
  local value
  for value in "${@:3}"; do
    [[ "$value" =~ ^[0-9]+([.][0-9]+)?$ ]] || die 'Thresholds must be nonnegative percentages'
  done
}

prepare_checkouts() {
  local repo base_sha ref_sha file
  _exec_output repo git rev-parse --show-toplevel
  resolve_commit "$1" base_sha
  resolve_commit "$2" ref_sha
  _exec mkdir -p "$output"
  output="$(cd "$output" && pwd)"
  # Never leave a previous successful report visible after a failed rerun.
  for file in base.txt pr.txt benchstat.txt report.md; do
    : > "$output/$file"
  done
  printf 'Base: %s\nPR: %s\nRounds: %s\nTime: %s\nCPU: %s\n' \
    "$base_sha" "$ref_sha" "$rounds" "$time" "$cpu" > "$output/revisions.txt"
  # Only our temporary worktrees and binaries are removed by the EXIT trap.
  workdir="$(mktemp -d)"
  trap 'cleanup' EXIT
  _exec git -C "$repo" worktree add --detach "$workdir/base" "$base_sha"
  _exec git -C "$repo" worktree add --detach "$workdir/pr" "$base_sha"
  _exec git -C "$workdir/pr" -c user.name=performance -c user.email=performance@localhost \
    merge --no-commit --no-ff "$ref_sha"
}

resolve_commit() {
  local ref="$1" variable="$2" sha
  if ! sha="$(git rev-parse --verify "${ref}^{commit}" 2>/dev/null)"; then
    _exec git fetch --no-tags origin "$ref"
    _exec_output sha git rev-parse --verify 'FETCH_HEAD^{commit}'
  fi
  printf -v "$variable" '%s' "$sha"
}

build_benchmark() {
  local checkout="$1" binary="$2"
  log_info "Building benchmarks in $checkout"
  (cd "$checkout" && _exec go test -c -o "$binary" ./performance/redfish)
}

run_rounds() {
  local rounds="$1" time="$2" cpu="$3" timeout="$4" output="$5" round side
  : > "$output/base.txt"
  : > "$output/pr.txt"
  for ((round = 1; round <= rounds; round++)); do
    for side in base pr; do
      log_info "Round $round/$rounds: $side"
      (cd "$workdir/$side/performance/redfish" && \
        _exec "$workdir/$side.test" -test.run='^$' -test.bench=. -test.benchmem \
          -test.benchtime="$time" -test.count=1 -test.cpu="$cpu" -test.timeout="$timeout") \
        | tee -a "$output/$side.txt"
    done
  done
}

cleanup() {
  git worktree remove --force "$workdir/base" 2>/dev/null || true
  git worktree remove --force "$workdir/pr" 2>/dev/null || true
  rm -rf "$workdir"
}

main "$@"
