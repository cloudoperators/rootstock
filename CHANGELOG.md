# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

<!-- git-cliff: end of header -->

## 0.3.0

### 🚀 Features

- 04-12-2026
  - metrics: Adding a central model for metrics
    [#175](https://github.com/cloudoperators/rootstock/pull/175)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - filters: Add filter logic for redfish
    [#176](https://github.com/cloudoperators/rootstock/pull/176)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 07-12-2026
  - cache: Replace insert and update by upsert
    [#178](https://github.com/cloudoperators/rootstock/pull/178)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 08-12-2026
  - snmp: Add snmp translation
    [#179](https://github.com/cloudoperators/rootstock/pull/179)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
  - metric: Add process-wide cache singleton
    [#181](https://github.com/cloudoperators/rootstock/pull/181)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 10-12-2026
  - filters: Add filter configmap wiring
    [#189](https://github.com/cloudoperators/rootstock/pull/189)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 14-12-2026
  - plugin: Snmp exporter plugin
    [#172](https://github.com/cloudoperators/rootstock/pull/172)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
- 15-12-2026
  - snmp: Snmp filters configmap
    [#192](https://github.com/cloudoperators/rootstock/pull/192)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
- 17-12-2026
  - Scraper implementation
    [#204](https://github.com/cloudoperators/rootstock/pull/204)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@Frazia04](https://github.com/Frazia04)

### 🐛 Bug Fixes

- 17-11-2026
  - actions: Reactivate codeql
    [#135](https://github.com/cloudoperators/rootstock/pull/135)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - chart: Config file location and consistent namespace behaviour
    [#137](https://github.com/cloudoperators/rootstock/pull/137)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - actions: Harden against remote code execution
    [#138](https://github.com/cloudoperators/rootstock/pull/138)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 26-11-2026
  - actions: Use inline code instead of external actions
    [#144](https://github.com/cloudoperators/rootstock/pull/144)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - actions: Restrict workflow permissions
    [#139](https://github.com/cloudoperators/rootstock/pull/139)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - changelog: Harden against foreign code execution
    [#146](https://github.com/cloudoperators/rootstock/pull/146)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - actions: Restrict default GITHUB_TOKEN permissions
    [#147](https://github.com/cloudoperators/rootstock/pull/147)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - security: Include actions into the codeql scans
    [#148](https://github.com/cloudoperators/rootstock/pull/148)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - deps: Update module github.com/stretchr/testify to v1.12.1
    [#162](https://github.com/cloudoperators/rootstock/pull/162)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update module github.com/spf13/pflag to v1.1.0
    [#161](https://github.com/cloudoperators/rootstock/pull/161)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - changelog: Footer generation
    [#167](https://github.com/cloudoperators/rootstock/pull/167)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - deps: Update module github.com/go-chi/chi/v5 to v5.5.0
    [#159](https://github.com/cloudoperators/rootstock/pull/159)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update module github.com/prometheus/client_golang to v1.25.0
    [#160](https://github.com/cloudoperators/rootstock/pull/160)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
- 27-11-2026
  - automerge: Ensure only changelog and version file are updated
    [#168](https://github.com/cloudoperators/rootstock/pull/168)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - deps: Update module github.com/fsnotify/fsnotify to v1.10.1
    [#158](https://github.com/cloudoperators/rootstock/pull/158)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
- 30-11-2026
  - changelog: Conflicts across different merges in changelog
    [#169](https://github.com/cloudoperators/rootstock/pull/169)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 08-12-2026
  - tooling: Fix license header year
    [#180](https://github.com/cloudoperators/rootstock/pull/180)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
  - tooling: Update license header to 2026
    [#186](https://github.com/cloudoperators/rootstock/pull/186)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
- 14-12-2026
  - actions: Release workflow passes version to helm-release
    [#194](https://github.com/cloudoperators/rootstock/pull/194)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 16-12-2026
  - snmp: Add placeholder for snmp auths
    [#200](https://github.com/cloudoperators/rootstock/pull/200)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
- 17-12-2026
  - changelog: Timestamp for commits from prs is not set yet
    [#205](https://github.com/cloudoperators/rootstock/pull/205)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 18-12-2026
  - log: Correct caller reporting and trim exported api
    [#207](https://github.com/cloudoperators/rootstock/pull/207)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - greenhouse: Add extra manifest to rootstock chart
    [#197](https://github.com/cloudoperators/rootstock/pull/197)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)
- 21-12-2026
  - actions: Docker cleanup misses transient sha tags
    [#195](https://github.com/cloudoperators/rootstock/pull/195)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - claude: Keep order of functions while refactoring
    [#222](https://github.com/cloudoperators/rootstock/pull/222)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@idafurjes](https://github.com/idafurjes)

### ⚙️ Miscellaneous

- 17-11-2026
  - tooling: Introduce shell helpers for logging and binary execution
    [#136](https://github.com/cloudoperators/rootstock/pull/136)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 25-11-2026
  - tooling: Add renovate.json
    [#142](https://github.com/cloudoperators/rootstock/pull/142)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - actions: Pin actions to shas
    [#143](https://github.com/cloudoperators/rootstock/pull/143)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 26-11-2026
  - deps: Update golang docker tag to v1.27.3
    [#150](https://github.com/cloudoperators/rootstock/pull/150)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - config: Migrate Renovate config
    [#165](https://github.com/cloudoperators/rootstock/pull/165)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update github actions updates (major)
    [#164](https://github.com/cloudoperators/rootstock/pull/164)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update dependency helm to v4
    [#163](https://github.com/cloudoperators/rootstock/pull/163)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update sigstore/cosign-installer action to v4.1.3
    [#151](https://github.com/cloudoperators/rootstock/pull/151)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update dependency prettier to v3.10.1
    [#155](https://github.com/cloudoperators/rootstock/pull/155)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - security: Use tooling from HEAD of main for changlog generation
    [#166](https://github.com/cloudoperators/rootstock/pull/166)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - deps: Update quay.io/prometheus/snmp-exporter docker tag to v0.31.0
    [#157](https://github.com/cloudoperators/rootstock/pull/157)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update dependency golangci/golangci-lint to v2.15.0
    [#153](https://github.com/cloudoperators/rootstock/pull/153)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update curlimages/curl docker tag to v8.23.0
    [#152](https://github.com/cloudoperators/rootstock/pull/152)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
- 27-11-2026
  - deps: Update github actions updates (minor)
    [#156](https://github.com/cloudoperators/rootstock/pull/156)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
  - deps: Update dependency helm to v3.22.1 - abandoned
    [#154](https://github.com/cloudoperators/rootstock/pull/154)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@renovate[bot]](https://github.com/renovate[bot])
- 30-11-2026
  - changelog: Improve format and append only for same entries
    [#171](https://github.com/cloudoperators/rootstock/pull/171)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - ai: Update claude.md file
    [#145](https://github.com/cloudoperators/rootstock/pull/145)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 10-12-2026
  - manager: Typed protocol, manufacturer and *ScrapeJob
    [#182](https://github.com/cloudoperators/rootstock/pull/182)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - filters: Align naming for filters
    [#190](https://github.com/cloudoperators/rootstock/pull/190)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 17-12-2026
  - tooling: Ensure script conventions for various update scripts
    [#202](https://github.com/cloudoperators/rootstock/pull/202)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 18-12-2026
  - actions: Condense workflow comments and scripts
    [#215](https://github.com/cloudoperators/rootstock/pull/215)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 21-12-2026
  - tooling: Move greenhouse test yamls to hack folder
    [#201](https://github.com/cloudoperators/rootstock/pull/201)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - renovate: Add greenhouse version
    [#196](https://github.com/cloudoperators/rootstock/pull/196)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - version: Unexport internal helpers and keep version on failed init
    [#208](https://github.com/cloudoperators/rootstock/pull/208)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - ai: Add task splitting and go package conventions to claude.md
    [#206](https://github.com/cloudoperators/rootstock/pull/206)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - snmp: Simplify translation layer
    [#211](https://github.com/cloudoperators/rootstock/pull/211)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - filters: Simplify redfish filter rules
    [#210](https://github.com/cloudoperators/rootstock/pull/210)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - shutdown: Simplify and add tests
    [#212](https://github.com/cloudoperators/rootstock/pull/212)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.2.0...v0.3.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)

## 0.2.0

### 🚀 Features

- 20-10-2026
  - tooling: Local kind deployment
    [#80](https://github.com/cloudoperators/rootstock/pull/80)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@mtrxtech](https://github.com/mtrxtech)
- 29-10-2026
  - manager: Add redfish scrape manager logic
    [#83](https://github.com/cloudoperators/rootstock/pull/83)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@Frazia04](https://github.com/Frazia04)
- 02-11-2026
  - automerge: Harden automerge
    [#112](https://github.com/cloudoperators/rootstock/pull/112)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 09-11-2026
  - automerge: Detects and closes issues that a pr addresses
    [#127](https://github.com/cloudoperators/rootstock/pull/127)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 13-11-2026
  - k8s-config: Helm release
    [#128](https://github.com/cloudoperators/rootstock/pull/128)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)

### 🐛 Bug Fixes

- 21-10-2026
  - tooling: Automerge with multiline pr description
    [#96](https://github.com/cloudoperators/rootstock/pull/96)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 22-10-2026
  - automerge: Workflow run case breaks off too early
    [#98](https://github.com/cloudoperators/rootstock/pull/98)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - tooling: Preserve newlines in release notes
    [#99](https://github.com/cloudoperators/rootstock/pull/99)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@Frazia04](https://github.com/Frazia04)
  - automerge: Only merge on codeowner review
    [#101](https://github.com/cloudoperators/rootstock/pull/101)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 23-10-2026
  - automerge: Restrict automerge logic to main
    [#106](https://github.com/cloudoperators/rootstock/pull/106)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 24-10-2026
  - tooling: Coverage report on main
    [#109](https://github.com/cloudoperators/rootstock/pull/109)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 02-11-2026
  - tooling: Coverage report creation on main
    [#116](https://github.com/cloudoperators/rootstock/pull/116)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - tooling: Code coverage reference to main run
    [#118](https://github.com/cloudoperators/rootstock/pull/118)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 06-11-2026
  - automerge: Add merge strategy for updating changelog and version…
    [#124](https://github.com/cloudoperators/rootstock/pull/124)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 13-11-2026
  - chart: Secret reference
    [#130](https://github.com/cloudoperators/rootstock/pull/130)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - action: Main build bool vars -> string vars in github actions
    [#132](https://github.com/cloudoperators/rootstock/pull/132)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - action: Vulnerability scan for prs and releases only
    [#133](https://github.com/cloudoperators/rootstock/pull/133)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)

### 📝 Documentation

- 21-10-2026
  - redfish: Remove code snippets from redfish.md
    [#97](https://github.com/cloudoperators/rootstock/pull/97)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@idafurjes](https://github.com/idafurjes)

### ⚙️ Miscellaneous

- 23-10-2026
  - automerge: Move automerge logic to scripts for local execution
    [#103](https://github.com/cloudoperators/rootstock/pull/103)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - automerge: Trigger automerge workflow on review list changes
    [#107](https://github.com/cloudoperators/rootstock/pull/107)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - tooling: Add coverage check in ci
    [#104](https://github.com/cloudoperators/rootstock/pull/104)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - tooling: Add claude.md file
    [#102](https://github.com/cloudoperators/rootstock/pull/102)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 03-11-2026
  - chart: Cleanup structures
    [#105](https://github.com/cloudoperators/rootstock/pull/105)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - automerge: Remove restriction on pending reviewers
    [#121](https://github.com/cloudoperators/rootstock/pull/121)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - docs: Update architecture diagram
    [#119](https://github.com/cloudoperators/rootstock/pull/119)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 05-11-2026
  - tooling: Add pr summary bot
    [#123](https://github.com/cloudoperators/rootstock/pull/123)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 06-11-2026
  - Add snmp output examples
    [#122](https://github.com/cloudoperators/rootstock/pull/122)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@idafurjes](https://github.com/idafurjes)
- 09-11-2026
  - doc: Add SLO definitions
    [#126](https://github.com/cloudoperators/rootstock/pull/126)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 10-11-2026
  - tooling: Cleanup greenhouse local testing
    [#120](https://github.com/cloudoperators/rootstock/pull/120)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 13-11-2026
  - greenhouse: Use helm release logic
    [#131](https://github.com/cloudoperators/rootstock/pull/131)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.1.0...v0.2.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)

## 0.1.0

### 🚀 Features

- 12-10-2026
  - tooling: Add a docker build
    [#78](https://github.com/cloudoperators/rootstock/pull/78)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 16-10-2026
  - tooling: Add shell and markdown linters
    [#89](https://github.com/cloudoperators/rootstock/pull/89)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - tooling: Local changelog generation
    [#92](https://github.com/cloudoperators/rootstock/pull/92)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
- 20-10-2026
  - tooling: Automate changelog and version updates in pipeline
    [#94](https://github.com/cloudoperators/rootstock/pull/94)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - results: Add generic cache
    [#87](https://github.com/cloudoperators/rootstock/pull/87)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@idafurjes](https://github.com/idafurjes)

### 🐛 Bug Fixes

- 16-10-2026
  - tooling: Main docker build
    [#91](https://github.com/cloudoperators/rootstock/pull/91)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)
  - tooling: Main docker build
    [#93](https://github.com/cloudoperators/rootstock/pull/93)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)

### ⚙️ Miscellaneous

- 16-10-2026
  - tooling: Add automerge workflow and pr title linter
    [#88](https://github.com/cloudoperators/rootstock/pull/88)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.2...v0.1.0))
    by [@blackhat-jan](https://github.com/blackhat-jan)

## 0.0.2

### 🚀 Features

- 05-10-2026
  - docs: Add architecture diagrams
    [#45](https://github.com/cloudoperators/rootstock/pull/45)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.1...v0.0.2))
    by [@blackhat-jan](https://github.com/blackhat-jan)

### 🐛 Bug Fixes

- 05-10-2026
  - tooling: Gci config
    [#64](https://github.com/cloudoperators/rootstock/pull/64)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.1...v0.0.2))
    by [@blackhat-jan](https://github.com/blackhat-jan)

### ⚙️ Miscellaneous

- 05-10-2026
  - test: Add commands for local Prometheus collector setup with a manual
    [#41](https://github.com/cloudoperators/rootstock/pull/41)
    ([diff](https://github.com/cloudoperators/rootstock/compare/v0.0.1...v0.0.2))
    by [@idafurjes](https://github.com/idafurjes)

## 0.0.1

### 🚀 Features

- 02-10-2026
  - make: Improve local linting
    [#60](https://github.com/cloudoperators/rootstock/pull/60)
    ([diff](https://github.com/cloudoperators/rootstock/commits/v0.0.1)) by
    [@blackhat-jan](https://github.com/blackhat-jan)

<!-- generated by git-cliff -->
