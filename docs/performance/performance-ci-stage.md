<!-- SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Performance CI stage

The performance stage compares a change with main on the same machine to help
identify regressions. For benchmark mechanics, scenarios, and what is measured,
see [Performance tests](performance-testing.md).

- [Performance CI stage](#performance-ci-stage)
  - [How the comparison works](#how-the-comparison-works)
  - [Running locally](#running-locally)
  - [Settings](#settings)
  - [Workflow and automerge](#workflow-and-automerge)
  - [Fork PRs](#fork-prs)
  - [Artifacts](#artifacts)
  - [What fails the stage](#what-fails-the-stage)
  - [Limitations](#limitations)

## How the comparison works

[The comparison script](../../hack/performance_compare.sh) creates temporary
worktrees for the selected main commit and the PR merged into that commit. This
includes changes already on main equally on both sides, even if the PR is
behind. The user's working tree is left untouched.

Six rounds alternate base and PR on the same machine. Every benchmark under
`./performance/...` runs, with one sample per benchmark/CPU setting per round.
Go reuses build caching between rounds and runs package benchmarks serially.
Each side runs its own benchmark code.

`benchstat` reports medians, differences, and statistical significance directly.
Its native table is printed live and saved without parsing or custom reporting.
Differences, including added or renamed scenarios, do not fail the stage.

## Running locally

Commit local changes and fetch main before running:

```bash
make test-performance-compare PERFTEST_BASE=origin/main PERFTEST_REF=HEAD
```

Every script setting also has a flag; see
`bash hack/performance_compare.sh --help`. The script requires Bash, Git, and
Go, and installs a pinned version of benchstat into its temporary directory.

## Settings

| Variable               | Comparison default    |
| ---------------------- | --------------------- |
| `PERFTEST_BASE`        | `origin/main`         |
| `PERFTEST_REF`         | `HEAD`                |
| `PERFTEST_ROUNDS`      | `6`                   |
| `PERFTEST_TIME`        | `2s`                  |
| `PERFTEST_CPU`         | `1,4`                 |
| `PERFTEST_TIMEOUT`     | `10m` per package run |
| `PERFTEST_COMPARE_OUT` | `performance-results` |

`PERFTEST_COUNT` only applies to the original single-revision target;
comparisons use `PERFTEST_ROUNDS`.

In CI, time, rounds, CPU, and timeout settings use this precedence: dispatch
input, then repository variable, then default. Base and ref inputs select the
revisions; automerge passes exact commit SHAs. The workflow uses the fixed
`performance-results` output directory.

## Workflow and automerge

[The Performance workflow](../../.github/workflows/performance.yaml) supports
manual dispatch and reusable calls. It runs on `ubuntu-latest` with a 60-minute
job timeout.

[Automerge](../../.github/workflows/automerge.yaml) calls it after codeowner
approval and eligibility checks, before generated-file updates and merging.
Same-repository PRs must complete the stage successfully before automerge can
continue. No GitHub App secrets are inherited by the benchmark job.

## Fork PRs

Fork PRs skip the automatic performance stage; their existing merge eligibility
rules still apply. The automerge guard also disables the entire automerge
workflow when it runs in a fork repository.

Manual dispatch remains available to repository maintainers, including in fork
repositories. It executes code from the selected revisions, so choose only
trusted refs.

## Artifacts

The output directory contains three files:

- `base.txt`: raw Go benchmark output from all base rounds.
- `pr.txt`: raw Go benchmark output from all PR rounds.
- `benchstat.txt`: native comparison of the two result files.

CI uploads each file individually, unarchived, and prints the comparison in the
job log. The raw files can be compared again with benchstat. Temporary worktrees
and the temporary benchstat installation are removed on exit; result files
remain.

## What fails the stage

Merge conflicts, build or benchmark failures, missing benchmark results, and
benchstat errors fail the stage. There are no regression thresholds or
correctness checks added by this stage: performance differences alone never fail
it. If main or the PR changes during the run, automerge must be retried against
the new revisions.

## Limitations

Running both sides on one machine and alternating them reduces shared-runner
noise but does not eliminate it. With fewer samples, benchstat warns when it
cannot calculate confidence intervals or detect significance.

Short runs can include cold-start effects; use a longer time or iteration count
when needed. See
[Reading the results](performance-testing.md#reading-the-results) for guidance
and [Limitations](performance-testing.md#limitations) for the benchmark's scope.
These comparisons measure processing cost, not production latency SLOs.
