# Build and release setup

Build, validation, and release setup of the project.

## Table of contents

- [Build and release setup](#build-and-release-setup)
  - [Table of contents](#table-of-contents)
  - [Flow of changes in the repository](#flow-of-changes-in-the-repository)
  - [Pipeline steps](#pipeline-steps)
    - [Owner review](#owner-review)
    - [Convention checks](#convention-checks)
    - [Recurring scans](#recurring-scans)
    - [Build](#build)
    - [Tests](#tests)
      - [Unit tests](#unit-tests)
      - [Contract tests](#contract-tests)
      - [Integration tests](#integration-tests)
      - [Performance tests](#performance-tests)
    - [File generation](#file-generation)
    - [Release to greenhouse](#release-to-greenhouse)

## Flow of changes in the repository

Open a PR against `main`. Target flow:

1. pr-validation
   - [convention checks](#convention-checks)
   - [code scans](#recurring-scans)
   - [unit-tests](#unit-tests)
   - [build](#build)
   - [contract tests](#contract-tests)
2. [review](#owner-review)
3. merge-validation
   - [integration tests](#integration-tests)
4. release (if desired separately from merge to `main`)
   - [performance tests](#performance-tests)
   - [file generation](#file-generation)
   - [merge to release branch](#release-to-greenhouse)

Automated with GitHub Actions, reusing the
[common workflows](https://github.com/cloudoperators/common/tree/main/.github/workflows)
where sensible.

Current state:

- `ci.yaml` (PR): conventions, unit tests + coverage report, contract tests and
  file generation (both placeholders), Docker build (`pr-<n>` image).
- `automerge.yaml`: once CI, CodeQL and REUSE pass and the PR is approved,
  updates `CHANGELOG.md` + `VERSION.yaml` and squash-merges.
- `main-and-release.yaml`: on push to `main`, releases only if
  `vars.AUTO_RELEASE == "true"` and the `VERSION.yaml` tag is new; manual
  dispatch always releases. Builds the Docker image, runs unit tests, publishes
  the Helm chart and the GitHub release.

## Pipeline steps

### Owner review

Every PR needs approval from at least 1 codeowner (`.github/CODEOWNERS`).

### Convention checks

Linters (all via `make lint`):

- `markdown`: [prettier](https://prettier.io/) with `--prose-wrap always`
  (`make lint-md`)
- `shell`: [shellcheck](https://github.com/koalaman/shellcheck) -
  `.shellcheckrc` (`make lint-shell`)
- `golang`: [golangci-lint](https://github.com/golangci/golangci-lint) -
  `.golangci.yaml` (`make lint-go`) ([TODO] use a cache e.g. like
  [example](https://github.tools.sap/AI/user-content/blob/main/.github/workflows/cache-build-component.yaml))
- `helm`: `helm lint` on `k8s_configuration/chart` (`make lint-helm`)

Further PR checks: PR title lint (`lint-pr.yaml`), REUSE/SPDX headers
(`reuse.yaml`). All commits need a DCO sign-off.

Conventions:

- file names: concatenated names use underscores, e.g.
  `my_concatenated_file_name.*`
- markdown style follows
  [markdownlint](https://github.com/DavidAnson/markdownlint)
- markdown headlines start with a capital letter
- single entrypoint for local repository interactions: the top-level `Makefile`
  (`make help`)

### Recurring scans

- [CodeQL](https://github.com/cloudoperators/common/blob/main/.github/workflows/shared-codeql.yaml)
  from `cloudoperators/common` scans for vulnerabilities (`codeql.yaml`: PRs,
  push to `main`, weekly).
- ([TODO] more required?)

### Build

- `make build` (binary), `make docker-build` (image); CI uses
  `docker-build.yaml`.
- [TODO] check if we use
  https://github.com/cloudoperators/common/blob/main/.github/workflows/shared-go-build.yaml
- [TODO] use a cache e.g. like
  [example](https://github.tools.sap/AI/user-content/blob/main/.github/workflows/cache-build-component.yaml)

### Tests

Standard Go tooling. Unit tests have no build tag; other test types use their
name as build tag.

```shell
make test               # unit tests (race detection, coverage)
make test-integration   # starts Redfish mockup, runs -tags=integration, stops mockup
make test-contract      # placeholder
make test-performance   # placeholder
```

#### Unit tests

- CI: `cloudoperators/common` `shared-go-test.yaml`
- [TODO] use a cache e.g. like
  [example](https://github.tools.sap/AI/user-content/blob/main/.github/workflows/cache-build-component.yaml)

#### Contract tests

Validate only the interfaces to external services, not the fully integrated
system (see [pact.io](https://docs.pact.io/)).

[TODO] contract tests or explicit mocks? Either way, pin both:

- the APIs we expose
- our expectations of upstream APIs

#### Integration tests

- Require all dependent up- and downstream services; validate end-to-end flows.
- Costly (setup, debugging, tear-down, brittleness), so keep them few.
- Current state: Redfish mockup in `testdata/pdu-mockup/`, run locally via
  `make test-integration`; not yet run in CI.

#### Performance tests

- Probe the performance limits of the system; longer runtimes, higher
  throughput.
- Validate [SLOs](../design/SLOs.md); results drive alerts and load-shedding
  limits.
- Candidate metrics:
  - queue length
    - each monitored server is requeued periodically for scraping
    - does queue length grow with the number of monitored servers?
    - can be a unit test
  - concurrent API requests
    - how many concurrent requests can the rootstock endpoints handle without
      degradation?

### File generation

Updates all generated files and version fields, if required (`make generate`,
currently a placeholder; changelog/version via `make generate-changelog` and
`make generate-version`).

([TODO] use a cache e.g. like
[example](https://github.tools.sap/AI/user-content/blob/main/.github/workflows/cache-build-component.yaml))

### Release to greenhouse

- Current state: releases publish the Helm chart to the OCI registry
  (`helm-release.yaml`, `make helm-release`); the Greenhouse plugin is defined
  in `k8s_configuration/plugindefinition.yaml`.
- [TODO] how do we tie into greenhouse releases? Does greenhouse track `main`
  directly or a dedicated release branch?
