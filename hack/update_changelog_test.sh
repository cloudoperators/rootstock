#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
# No `set -e`: a failing assertion must be recorded, not abort the suite.
set -uo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/_helper.sh"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
UPDATE_SCRIPT="${SCRIPT_DIR}/update_changelog.sh"
CLIFF_CONFIG="${REPO_ROOT}/cliff.toml"

TESTS_RUN=0
TESTS_FAILED=0
FIXTURE_DIR=""
START_COMMIT=""

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Test hack/update_changelog.sh against throwaway git fixture repositories.
Requires git and git-cliff.

Options:
  --debug    Log executed commands and generated changelogs (env: DEBUG=true)
  --help     Show this help and exit
EOF
}

main() {
  export DEBUG="${DEBUG:-false}"

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --debug) DEBUG=true; shift ;;
      --help)  usage; exit 0 ;;
      *)       log_error "unknown parameter: $1"; usage >&2; exit 1 ;;
    esac
  done

  trap remove_fixture EXIT
  check_requirements
  print_header

  test_pr_feat_fix_breaking
  test_tag_on_head
  test_tag_one_behind
  test_tag_two_behind
  test_new_commit_relabels_previous_unreleased
  test_entries_appended_in_commit_order
  test_entries_grouped_by_date_within_type
  test_virtual_commit_dated_today

  report_results
}

check_requirements() {
  command -v git-cliff >/dev/null 2>&1 \
    || die "git-cliff is required (e.g. brew install git-cliff)"
}

print_header() {
  local cliff_version
  _exec_output cliff_version git-cliff --version || die "failed to determine git-cliff version"

  log_info "Running changelog generation test suite"
  log_info "  script : ${UPDATE_SCRIPT}"
  log_info "  config : ${CLIFF_CONFIG}"
  log_info "  cliff  : ${cliff_version}"
}

report_results() {
  if [[ "${TESTS_FAILED}" -ne 0 ]]; then
    die "${TESTS_FAILED} of ${TESTS_RUN} tests failed."
  fi
  log_info "All ${TESTS_RUN} tests passed."
}

# --- Test harness -------------------------------------------------------------

start_test() {
  TESTS_RUN=$((TESTS_RUN + 1))
  log_info "${YELLOW}$1${NC}"
}

# fail MESSAGE [DETAIL ...]
fail() {
  TESTS_FAILED=$((TESTS_FAILED + 1))
  log_error "  FAIL: $1"
  shift
  local detail
  for detail in "$@"; do
    log_error "    ${detail}"
  done
}

pass() { log_info "  PASS: $1"; }

assert_contains() {
  local haystack="$1" needle="$2" msg="$3"
  if [[ "$haystack" == *"$needle"* ]]; then
    pass "$msg"
  else
    fail "$msg" "expected to contain: $needle"
  fi
}

assert_not_contains() {
  local haystack="$1" needle="$2" msg="$3"
  if [[ "$haystack" != *"$needle"* ]]; then
    pass "$msg"
  else
    fail "$msg" "expected NOT to contain: $needle"
  fi
}

assert_eq() {
  local actual="$1" expected="$2" msg="$3"
  if [[ "$actual" == "$expected" ]]; then
    pass "$msg"
  else
    fail "$msg" "expected: '$expected'" "actual:   '$actual'"
  fi
}

assert_ge() {
  local actual="$1" minimum="$2" msg="$3"
  if [[ "$actual" -ge "$minimum" ]]; then
    pass "$msg"
  else
    fail "$msg" "expected: >= $minimum" "actual:   $actual"
  fi
}

# --- Fixture helpers ----------------------------------------------------------

remove_fixture() {
  if [[ -n "${FIXTURE_DIR}" && -d "${FIXTURE_DIR}" ]]; then
    _exec rm -rf "${FIXTURE_DIR}"
  fi
}

fixture_git() { _exec git -C "${FIXTURE_DIR}" "$@"; }

fixture_head() { fixture_git rev-parse HEAD; }

# Creates a repo with a root commit plus a tagged baseline commit used as START_COMMIT.
new_fixture() {
  local baseline_tag="$1"
  remove_fixture
  _exec_output FIXTURE_DIR mktemp -d || die "failed to create fixture directory"

  {
    fixture_git init -q -b main &&
    fixture_git config commit.gpgsign false &&
    fixture_git config tag.gpgsign false &&
    fixture_git config user.email "test@example.com" &&
    fixture_git config user.name "Test User" &&
    fixture_commit_at "2024-01-01T00:00:00" "chore: initialize repository" &&
    fixture_commit_at "2024-01-01T00:00:00" "feat: baseline feature" &&
    fixture_git tag "${baseline_tag}" &&
    _exec cp "${CLIFF_CONFIG}" "${FIXTURE_DIR}/cliff.toml" &&
    _exec_output START_COMMIT git -C "${FIXTURE_DIR}" rev-parse HEAD
  } || die "failed to set up fixture repository in ${FIXTURE_DIR}"
}

# fixture_commit_at DATE MESSAGE — empty commit with fixed author/committer date.
fixture_commit_at() {
  local date="$1" msg="$2"
  _exec env GIT_AUTHOR_DATE="${date}" GIT_COMMITTER_DATE="${date}" \
    git -C "${FIXTURE_DIR}" commit -q --allow-empty -m "${msg}"
}

fixture_commit() { fixture_commit_at "2024-06-01T00:00:00" "$1"; }

# fixture_commit_on YYYY-MM-DD MESSAGE — UTC so git-cliff renders the same day on any host.
fixture_commit_on() {
  local day="$1" msg="$2"
  TZ=UTC fixture_commit_at "${day}T00:00:00 +0000" "${msg}"
}

# Reads COMMIT_MSG / BASE_COMMIT from the environment; prints CHANGELOG.md.
generate_changelog() {
  (
    cd "${FIXTURE_DIR}" || exit 1
    _exec env CHANGELOG_START_COMMIT="${START_COMMIT}" DEBUG="${DEBUG}" \
      bash "${UPDATE_SCRIPT}" >/dev/null || exit 1
    _exec cat CHANGELOG.md
  )
}

next_version() {
  (
    cd "${FIXTURE_DIR}" || exit 1
    _exec env CHANGELOG_START_COMMIT="${START_COMMIT}" DEBUG=false \
      bash "${UPDATE_SCRIPT}" --get-version 2>/dev/null
  )
}

debug_dump() {
  log_debug "generated CHANGELOG.md:"$'\n'"$1"
}

# pr_commit_msg SUBJECT NUMBER AUTHOR — squash message with automerge footers.
pr_commit_msg() {
  local subject="$1" number="$2" author="$3"
  local url="https://github.com/cloudoperators/rootstock/pull/${number}"
  printf '%s\n\nPR-Number: %s\nPR-Url: %s\nPR-Author: %s' "$subject" "$number" "$url" "$author"
}

# --- Changelog parsing helpers ------------------------------------------------

# Lines between "## VERSION" and the next "## " header.
version_section() {
  local changelog="$1" version="$2"
  printf '%s\n' "$changelog" | awk -v header="## ${version}" '$0 == header {s=1; next} /^## /{s=0} s'
}

# Lines below the "### " header containing TITLE, up to the next "### ".
type_subsection() {
  local section="$1" title="$2"
  printf '%s\n' "$section" | awk -v title="$title" '/^### /{s = (index($0, title) > 0); next} s'
}

# Strips emoji prefixes so titles compare as plain text.
subsection_titles() {
  printf '%s\n' "$1" | grep '^### ' | sed -E 's/^### [^A-Za-z]*//'
}

date_items() {
  printf '%s\n' "$1" | grep -E '^- [0-9]' | sed -E 's/^- //'
}

count_top_level_items() {
  printf '%s\n' "$1" | grep -c '^- '
}

join_with_pipes() { tr '\n' '|'; }

join_with_spaces() { tr '\n' ' '; }

# --- Tests --------------------------------------------------------------------

# feat -> minor, fix -> patch, breaking -> major; breaking wins.
test_pr_feat_fix_breaking() {
  start_test "new PR to main with feat, fix, breaking-change"
  new_fixture "v1.0.0"

  local feat fix breaking
  feat="$(pr_commit_msg 'feat: add new api' 101 alice)"
  fix="$(pr_commit_msg 'fix: correct crash' 102 bob)"
  breaking="$(pr_commit_msg 'feat!: remove deprecated flag' 103 carol)"

  fixture_commit "$feat"
  fixture_commit "$fix"
  local base; base="$(fixture_head)"

  local out ver
  out="$(COMMIT_MSG="$breaking" BASE_COMMIT="$base" generate_changelog)"
  ver="$(COMMIT_MSG="$breaking" BASE_COMMIT="$base" next_version)"
  debug_dump "$out"

  assert_eq "$ver" "v2.0.0" "breaking change bumps to major v2.0.0"
  assert_contains "$out" "Add new api"            "feat entry present"
  assert_contains "$out" "Correct crash"          "fix entry present"
  assert_contains "$out" "Remove deprecated flag" "breaking entry present"
  assert_contains "$out" "❗"                      "breaking marker rendered"
  assert_contains "$out" "❗ BREAKING"             "breaking label rendered next to the marker"
  assert_contains "$out" "## 2.0.0"               "all new entries grouped under the 2.0.0 section"
  assert_contains "$out" "[#103]"                 "PR number of merging PR rendered"
  assert_contains "$out" "[@carol]"               "PR author rendered"
  assert_contains "$out" "## 1.0.0"               "baseline 1.0.0 section preserved"
}

test_tag_on_head() {
  start_test "latest release tag is on HEAD of main"
  new_fixture "v1.0.0"
  local base; base="$(fixture_head)"

  local out ver
  out="$(BASE_COMMIT="$base" generate_changelog)"
  ver="$(BASE_COMMIT="$base" next_version)"
  debug_dump "$out"

  assert_eq "$ver" "v1.0.0" "no unreleased commits -> version stays at v1.0.0"
  assert_contains "$out" "## 1.0.0" "existing release section present"
  assert_not_contains "$out" "## 1.0.1" "no spurious patch release created"
  assert_not_contains "$out" "unreleased"  "no floating unreleased section"
}

test_tag_one_behind() {
  start_test "latest release tag is 1 commit behind HEAD of main"
  new_fixture "v1.0.0"
  fixture_commit "$(pr_commit_msg 'fix: a single bugfix' 201 dave)"
  local base; base="$(fixture_head)"

  local out ver
  out="$(BASE_COMMIT="$base" generate_changelog)"
  ver="$(BASE_COMMIT="$base" next_version)"
  debug_dump "$out"

  assert_eq "$ver" "v1.0.1" "single fix one commit ahead -> patch bump v1.0.1"
  assert_contains "$out" "## 1.0.1" "unreleased commit grouped under next version section"
  assert_contains "$out" "A single bugfix" "the single commit appears"
  assert_contains "$out" "## 1.0.0" "baseline release preserved"
}

# The later feat must pull the earlier fix into the same minor release.
test_tag_two_behind() {
  start_test "latest release tag is 2 commits behind HEAD of main"
  new_fixture "v1.0.0"
  fixture_commit "$(pr_commit_msg 'fix: first unreleased fix' 301 erin)"
  fixture_commit "$(pr_commit_msg 'feat: second unreleased feature' 302 frank)"
  local base; base="$(fixture_head)"

  local out ver
  out="$(BASE_COMMIT="$base" generate_changelog)"
  ver="$(BASE_COMMIT="$base" next_version)"
  debug_dump "$out"

  assert_eq "$ver" "v1.1.0" "fix + feat two commits ahead -> minor bump v1.1.0"
  assert_contains "$out" "First unreleased fix"      "first unreleased commit present"
  assert_contains "$out" "Second unreleased feature" "second unreleased commit present"
  assert_not_contains "$out" "## 1.0.1" "earlier fix re-labeled to the minor release, not left at patch"
  assert_ge "$(count_top_level_items "$(version_section "$out" "1.1.0")")" 2 \
    "both unreleased commits grouped under the same next version (1.1.0)"
  assert_contains "$out" "## 1.0.0" "baseline release preserved"
}

test_new_commit_relabels_previous_unreleased() {
  start_test "new commit re-labels previously unreleased entries"
  new_fixture "v1.0.0"
  fixture_commit "$(pr_commit_msg 'fix: pre-existing unreleased fix' 401 gina)"
  local base; base="$(fixture_head)"

  local before; before="$(BASE_COMMIT="$base" next_version)"
  assert_eq "$before" "v1.0.1" "before new PR: version is patch v1.0.1"

  local feat; feat="$(pr_commit_msg 'feat: incoming feature pr' 402 hank)"
  local out after
  out="$(COMMIT_MSG="$feat" BASE_COMMIT="$base" generate_changelog)"
  after="$(COMMIT_MSG="$feat" BASE_COMMIT="$base" next_version)"
  debug_dump "$out"

  assert_eq "$after" "v1.1.0" "after feat PR: version re-computed to minor v1.1.0"
  assert_contains "$out" "Pre-existing unreleased fix" "previous unreleased commit still present"
  assert_not_contains "$out" "## 1.0.1" "previous unreleased fix re-labeled from 1.0.1 to 1.1.0"
  assert_contains "$out" "## 1.1.0" "entries grouped under new minor version section"
}

# Append-only ordering within a group avoids merge conflicts between parallel PRs.
test_entries_appended_in_commit_order() {
  start_test "entries grouped by type, appended in commit order within a group"
  new_fixture "v1.0.0"
  fixture_commit "$(pr_commit_msg 'feat: first feature' 501 ann)"
  fixture_commit "$(pr_commit_msg 'fix: first bugfix' 502 ben)"
  fixture_commit "$(pr_commit_msg 'chore: first chore' 503 cat)"
  fixture_commit "$(pr_commit_msg 'feat: second feature' 504 dan)"
  fixture_commit "$(pr_commit_msg 'fix: second bugfix' 505 eve)"
  local base; base="$(fixture_head)"

  local out
  out="$(BASE_COMMIT="$base" generate_changelog)"
  debug_dump "$out"

  local titles
  titles="$(subsection_titles "$(version_section "$out" "1.1.0")" | join_with_pipes)"
  assert_eq "$titles" "Features|Bug Fixes|Miscellaneous|" \
    "commit-type sub-sections follow commit_parsers declaration order"

  local order
  order="$(printf '%s\n' "$out" | grep -oE '\[#50[12345]\]' | join_with_spaces)"
  assert_eq "$order" "[#501] [#504] [#502] [#505] [#503] " \
    "entries grouped by type in parser order; appended in commit order per group"
}

test_entries_grouped_by_date_within_type() {
  start_test "entries grouped by date within a commit-type sub-section"
  new_fixture "v1.0.0"
  fixture_commit_on "2024-06-02" "$(pr_commit_msg 'feat: early feature one' 601 ann)"
  fixture_commit_on "2024-06-02" "$(pr_commit_msg 'feat: early feature two' 602 ben)"
  fixture_commit_on "2024-06-03" "$(pr_commit_msg 'feat: later feature' 603 cat)"
  local base; base="$(fixture_head)"

  local out
  out="$(BASE_COMMIT="$base" generate_changelog)"
  debug_dump "$out"

  assert_not_contains "$out" "(02-06-2024 - " "old (date - type) prefix removed from entries"
  assert_contains "$out" "- 02-06-2024" "date rendered as an outermost list item"
  assert_contains "$out" "  - Early feature one" "commit nested as an indented sublist item"

  local next_release
  next_release="$(version_section "$out" "1.1.0")"

  local dates
  dates="$(date_items "$(type_subsection "$next_release" "Features")" | join_with_pipes)"
  assert_eq "$dates" "02-06-2024|03-06-2024|" \
    "date list items appear in chronological order within the type section"

  local order
  order="$(printf '%s\n' "$next_release" | grep -oE '(^- [0-9-]+)|\[#60[123]\]' | join_with_spaces)"
  assert_eq "$order" "- 02-06-2024 [#601] [#602] - 03-06-2024 [#603] " \
    "entries appended under their date list item in commit order"
}

# Injected commits carry no timestamp; they must not render as the Unix epoch.
test_virtual_commit_dated_today() {
  start_test "injected PR commit is dated today, not 01-01-1970"
  new_fixture "v1.0.0"
  local base; base="$(fixture_head)"

  local feat; feat="$(pr_commit_msg 'feat: incoming feature pr' 701 ivy)"
  local out
  out="$(COMMIT_MSG="$feat" BASE_COMMIT="$base" generate_changelog)"
  debug_dump "$out"

  local today; today="$(TZ=UTC date +%d-%m-%Y)"
  assert_not_contains "$out" "01-01-1970" "injected commit not dated with the Unix epoch"
  assert_contains "$(version_section "$out" "1.1.0")" "- ${today}" "injected commit dated today (UTC)"
}

main "$@"
