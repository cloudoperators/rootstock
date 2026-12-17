# Local development

- [Local development](#local-development)
  - [Prerequisites](#prerequisites)
    - [golangci-lint installation](#golangci-lint-installation)
    - [prettier installation](#prettier-installation)
  - [Running linters](#running-linters)
  - [Cobra CLI](#cobra-cli)
  - [Configuration inputs](#configuration-inputs)
  - [1-time config preparation](#1-time-config-preparation)
  - [Run rootstock locally](#run-rootstock-locally)
  - [Changelog update](#changelog-update)
  - [Docker images](#docker-images)
    - [Local builds](#local-builds)
    - [PR builds](#pr-builds)
    - [Release builds](#release-builds)

## Prerequisites

- [Go](https://golang.org/dl/) 1.27+ (see `go.mod`)
- [golangci-lint](https://golangci-lint.run/) for Go linting
- [prettier](https://prettier.io/docs/install) for markdown linting
- [shellcheck](https://github.com/koalaman/shellcheck) for shell linting
- [helm](https://helm.sh/) for chart linting

### golangci-lint installation

Use the exact version CI runs (`GOLANGCI_LINT_VERSION` in
`.github/workflows/ci.yaml`, currently `v2.15.0`); other versions may report
different findings.

```shell
curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh \
  | sh -s -- -b "$(go env GOPATH)/bin" v2.15.0
golangci-lint --version   # must report 2.15.0
```

Homebrew (`brew install golangci-lint`) installs the latest release, which may
differ from the pinned version.

### prettier installation

```shell
brew install prettier
```

Or see the [installation docs](https://prettier.io/docs/install).

## Running linters

```bash
make lint   # lint-go + lint-md + lint-shell + lint-helm, then go mod tidy
```

- Go config: `.golangci.yaml` at the repo root.
- CI runs `lint-go`, `lint-md`, `lint-shell` and `lint-helm` on every PR;
  `go mod tidy` only runs locally.

## Cobra CLI

Rootstock is a [cobra CLI](https://github.com/spf13/cobra); explore commands and
flags with `-h`:

```shell
rootstock -h

Available Commands:
  completion  Generate the autocompletion script for the specified shell
  help        Help about any command
  run         run the rootstock server
  version     Returns the cli version

Flags:
      --add-trace[=true|false]   append a stacktrace to error logs (env: "ADD_TRACE")
      --config string            absolute config path (env: "CONFIG_PATH") (default "/config/.rootstock.yaml")
      --config-folder string     folder where the config files are stored (env: "CONFIG_FOLDER") (default "/config")
  -h, --help[=true|false]        help for rootstock
  -f, --log-format string        log format - options: text, json (env: "LOG_FORMAT") (default "json")
  -l, --log-lvl string           application log level options: key or value of [debug info warn error] (env: "LOG_LEVEL") (default "info")
      --tmp-folder string        tmp folder used by rootstock (env: "TMP_FOLDER")
```

`rootstock run -h` additionally lists `--port` (default `9220`),
`--scrape-timeout` (default `30s`) and `--snmp-exporter-url`.

## Configuration inputs

Precedence, lowest to highest:

1. defaults
2. config file (`.rootstock.yaml`)
3. environment variables
4. CLI flags

Files read from `--config-folder` and live-reloaded on change:

- `redfish_pdus.yaml` — PDU credentials; a change restarts the HTTP server.
- `filters_redfish.yaml` — Redfish metric filters.
- `filters_snmp.yaml` — SNMP metric removals and renames.

A missing filter file only logs a warning; an invalid one at startup is fatal.

## 1-time config preparation

```shell
mkdir -p tmp

cat > tmp/redfish_pdus.yaml <<'EOF'
pdu1:
  username: redfish
  password: secret
EOF

cat > tmp/.rootstock.yaml <<'EOF'
rootstock:
  log:
    level: debug
    format: text
    # trace: true
EOF
```

The PDU ID key (e.g. `pdu1`) must match the `labels` query parameter of probe
requests.

## Run rootstock locally

After the [1-time setup](#1-time-config-preparation):

```shell
go run main.go run --config ./tmp/.rootstock.yaml --config-folder ./tmp
```

Without a config file:

```shell
go run main.go run --config-folder ./tmp --log-lvl debug --log-format text
```

## Changelog update

The changelog is generated from git history with
[git-cliff](https://git-cliff.org/). The automerge pipeline updates it on every
merge to `main`.

```shell
brew install git-cliff
make generate-changelog   # rewrite CHANGELOG.md
make generate-version     # bump VERSION.yaml to match
make test-changelog       # run the changelog test suite
```

- `CHANGELOG.md` is rebuilt in full from a fixed start commit to `main`.
- Unreleased commits are grouped under the next version (`git-cliff --bump`).
- `COMMIT_MSG="..."` injects an additional virtual commit.
- Run locally to review the changelog before opening a PR or after rebasing.

## Docker images

The release image is multi-architecture:

```shell
image=ghcr.io/cloudoperators/rootstock:latest
docker run -it --platform linux/amd64 "${image}" version   # specific platform
docker run -it "${image}" version                          # host platform
```

### Local builds

```shell
make docker-build                         # host architecture
make docker-build PLATFORM=linux/amd64    # specific platform
```

Result: `ghcr.io/cloudoperators/rootstock:0.0.0-dev-<lowercased $USER>`
(override with `IMAGE=...`).

### PR builds

- CI pushes `ghcr.io/cloudoperators/rootstock:pr-<pr-number>`.
- PR images are deleted periodically and when the PR is merged or closed.

```shell
echo "${GITHUB_TOKEN}" | docker login ghcr.io -u "${GITHUB_USERNAME}" --password-stdin
pr_number=78
docker pull "ghcr.io/cloudoperators/rootstock:pr-${pr_number}"
```

### Release builds

Built like [PR builds](#pr-builds), never cleaned up, with these tags:

```shell
ghcr.io/cloudoperators/rootstock:${version}         # e.g. 1.1.0
ghcr.io/cloudoperators/rootstock:${major}           # e.g. v1 (not for v0.x)
ghcr.io/cloudoperators/rootstock:${git_hash}        # e.g. a0e012eae7d95f9d961d27e521e84b3493c19190
ghcr.io/cloudoperators/rootstock:${git_hash_short}  # e.g. a0e012e
ghcr.io/cloudoperators/rootstock:latest
```
