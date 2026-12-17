# Performance tests

The performance tests measure how much CPU time and memory one rootstock
instance spends turning PDU responses into cached metrics. They run the real
Redfish scraper against simulated PDUs that live in memory, so no network is
involved.

- [Performance tests](#performance-tests)
  - [Running the tests](#running-the-tests)
  - [Comparing main and a PR](#comparing-main-and-a-pr)
  - [What is measured](#what-is-measured)
  - [Data flow](#data-flow)
  - [Concurrency](#concurrency)
    - [Worker count](#worker-count)
    - [What is shared and what is owned](#what-is-shared-and-what-is-owned)
    - [Round-robin target selection](#round-robin-target-selection)
  - [Scenarios](#scenarios)
  - [Reading the results](#reading-the-results)
  - [Limitations](#limitations)

## Running the tests

`make test-performance PERFTEST_CPU=1,4,12`

It will test the scenarios in `performance/redfish/redfish_pipeline_test.go`,
for each amount of CPU cores listed via `PERFTEST_CPU`. You should set a larger
`PERFTEST_TIME` as set above, to make the cold cycles to warm cycles ratio
smaller, to increase accuracy.

| Variable           | Default           | Meaning                                                               |
| ------------------ | ----------------- | --------------------------------------------------------------------- |
| `PERFTEST_TIME`    | `5s`              | `-benchtime`: a duration such as `5s`, or an iteration count `50000x` |
| `PERFTEST_COUNT`   | `1`               | `-count`: how often each scenario is repeated                         |
| `PERFTEST_CPU`     | `1,4,12`          | `-cpu`: the `GOMAXPROCS` values to run every scenario with            |
| `PERFTEST_TIMEOUT` | `10m`             | `go test` timeout                                                     |
| `PERFTEST_OUT`     | `performance.txt` | File containing raw benchmark output                                  |

To run a single scenario, call `go test` directly. The name filter has to match
every level of the benchmark name:

```bash
go test ./performance/... -run '^$' -benchmem \
  -bench 'BenchmarkRedfishPipeline/mockPDUs=5000$/scrapeWorkers=10$'
```

## Comparing main and a PR

```bash
make test-performance-compare PERFTEST_BASE=origin/main PERFTEST_REF=HEAD
```

Commit local changes first and fetch main before running. The comparison creates
temporary worktrees for the selected main commit and the PR merged into that
commit. Merge conflicts and build failures stop the comparison. Each side's
Redfish benchmark binary is built once, then six rounds alternate base and PR on
the same machine, with one sample per benchmark/CPU setting per round. Each side
runs its own benchmark code; renamed or new scenarios are not gated.

`benchstat` reports medians and tests statistical significance. A regression is
a significant increase (p < 0.05) exceeding the configured percentage threshold.
Inconclusive and added/removed benchmarks are reported, not failed. Short runs
can include cold-start effects; use a longer time or iteration count when
needed.

| Variable                      | Comparison default    |
| ----------------------------- | --------------------- |
| `PERFTEST_BASE`               | `origin/main`         |
| `PERFTEST_REF`                | `HEAD`                |
| `PERFTEST_ROUNDS`             | `6` (minimum 6)       |
| `PERFTEST_TIME`               | `2s`                  |
| `PERFTEST_CPU`                | `1,4`                 |
| `PERFTEST_TIMEOUT`            | `10m` per run         |
| `PERFTEST_MAX_TIME_PCT`       | `20`                  |
| `PERFTEST_MAX_BYTES_PCT`      | `10`                  |
| `PERFTEST_MAX_ALLOCS_PCT`     | `10`                  |
| `PERFTEST_FAIL_ON_REGRESSION` | `false`               |
| `PERFTEST_COMPARE_OUT`        | `performance-results` |

Every script setting also has a flag; see
`bash hack/performance_compare.sh --help`. `PERFTEST_COUNT` only applies to the
original single-revision target; comparisons use `PERFTEST_ROUNDS`. The output
directory contains raw `base.txt` and `pr.txt`, `benchstat.txt`,
`revisions.txt`, and a separate `report.md`.

The Performance workflow supports manual dispatch and reusable calls. Automerge
calls it after codeowner approval/eligibility and before generated-file updates
and merging. Configuration uses dispatch input, then repository variable, then
default. It uploads individual, unarchived result files and a comparison report
and shows the report in the job summary. No App secrets reach benchmark jobs.
The existing automerge guard intentionally disables automerge in forks; use
manual dispatch there to test the comparison.

Regressions are **report-only by default**. Set the repository variable
`PERFTEST_FAIL_ON_REGRESSION=true` to block automerge on measured regressions.
Merge conflicts, build/benchmark failures, and comparison errors always fail. If
main or the PR changes during the run, merging must be retried against the new
revisions. Benchmark comparisons measure processing cost, not production latency
SLOs.

## What is measured

One benchmark iteration is one complete scrape of one PDU: all HTTP requests the
scraper makes to that PDU, the JSON decoding, applying the filter rules and
writing the resulting metrics into the cache.

1 unit of work is:

- 1 request for the PDU metadata, and
- 1 request per rule of the route

## Data flow

The diagram shows what happens during a single iteration. Every step except the
benchmark itself is production code, apart from the in-memory transport and the
fixture handler that replace the network and the PDU.

```mermaid
sequenceDiagram
    autonumber
    participant W as Scrape worker (benchmark goroutine)
    participant P as pdumock.Pool
    participant S as Scraper (redfish.NewScraper)
    participant R as Pool client (routes by hostname)
    participant M as Mock PDU server (in memory)
    participant C as metric.CACHE

    W->>P: NextTarget()
    P-->>W: address of the next PDU, for example http://pdu-0042.test
    W->>S: scrape(ctx with 30s timeout, job for that address)
    S->>S: look up routes and rules in the filters

    loop for each route
        S->>R: GET the metadata route
        R->>M: deliver to the server registered for the hostname
        M-->>S: JSON from the fixture file
        S->>S: decode the metadata, it labels every metric of this PDU

        loop for each rule of the route
            S->>R: GET the route
            R->>M: deliver to the same server
            M-->>S: JSON from the fixture file
            S->>S: rule.Apply builds a metric from the JSON and the metadata
            S->>C: Upsert(metric)
        end
    end

    S-->>W: status code and error
```

Things worth knowing about this flow:

- **Requests within a scrape are sequential.** `client.Do` blocks until the
  response arrived. Concurrency exists between scrapes, not inside one.
- **No network is involved.** The pool client looks up the request hostname
  (`pdu-0042.test`) in a map and hands the request to that server's in-memory
  transport. A hostname that is not in the pool returns an error and never falls
  back to real networking, and no OS port is ever bound.
- **Every PDU has its own cache entries.** The device address is a label of each
  metric and therefore part of its cache key. Scraping 5000 PDUs fills the cache
  with 5000 × 5 metrics. The cache is not cleared between scenarios.

## Concurrency

The diagram shows one `mockPDUs` scenario. The in-memory servers and the pool
are built once for the scenario and closed afterwards. A stacked box stands for
several identical instances: all scrape workers run the same steps, and there is
one in-memory server per PDU.

```mermaid
flowchart TD
    workers@{ shape: procs, label: "Scrape workers<br/>scrapeWorkers<br/>× GOMAXPROCS<br/>own ScrapeJob" }
    counter["Pool counter<br/>atomic<br/>round-robin"]
    scraper["Scraper<br/>stateless, shared"]
    filters["Filter rules<br/>global, read-only"]
    client["Pool client<br/>read-only hostname map"]
    cache["metric.CACHE<br/>one RWMutex"]
    servers@{ shape: procs, label: "In-memory<br/>PDU servers<br/>own connections" }

    workers -->|"1. NextTarget"| counter
    workers -->|"2. scrape"| scraper
    scraper -->|"3. rules"| filters
    scraper -->|"4. requests"| client
    client -->|"5. deliver"| servers
    scraper -->|"6. Upsert"| cache
```

The numbers on the arrows are the order of operations of one scrape:

1. A worker asks the pool for the next PDU address.
2. The worker calls the scraper with a job for that address.
3. The scraper looks up the routes and rules of the PDU in the filters.
4. For each route, the scraper sends the metadata request first, then one
   request for the route per rule.
5. The pool client delivers every request to the in-memory server that belongs
   to the hostname and passes its response back.
6. After the response of each rule, the scraper builds the metric and upserts it
   into the cache.

Steps 1 to 3 happen once per iteration. Steps 4 and 5 repeat for the metadata
and again for every rule, and step 6 repeats for every rule. The sequence
diagram in [Data flow](#data-flow) shows exactly how these loops are nested.

### Worker count

`b.SetParallelism(scrapeWorkers)` multiplies the value by `GOMAXPROCS`:

```text
actual workers = scrapeWorkers × GOMAXPROCS
```

`scrapeWorkers` models the number of concurrent scrapes of one rootstock
instance, comparable to the manager's `workerCount`. All workers share one
cache, one HTTP client and one set of rules. The tests do not start several
rootstock instances. With the default `PERFTEST_CPU=1` the actual worker count
equals `scrapeWorkers`; with `PERFTEST_CPU=12` it is twelve times as large.

### What is shared and what is owned

| State                    | Owner      | Concurrency                                                     |
| ------------------------ | ---------- | --------------------------------------------------------------- |
| `ScrapeJob`              | one worker | not shared; the worker changes its address before every scrape  |
| scrape context + timeout | one scrape | created and cancelled per iteration                             |
| round-robin counter      | the pool   | atomic add; concurrent callers always get different numbers     |
| pool client and router   | the pool   | read-only after construction, safe for concurrent use           |
| mock PDU server          | the pool   | each server has its own connection pool, shared by its callers  |
| filter rules             | global     | set once before the run, only read afterwards                   |
| `metric.CACHE`           | global     | one `RWMutex`; every `Upsert` takes the write lock for a moment |
| fixture bytes            | handler    | loaded once and served read-only to every request               |

### Round-robin target selection

`Pool.NextTarget` adds one to an atomic counter and uses the result modulo the
number of PDUs as the index of the next address. All workers share the counter,
so together they sweep the PDUs in order instead of every worker walking the
list from its own starting point.

Round-robin distributes the selections. It does not prevent two workers from
scraping the same PDU at the same moment. This happens when there are more
workers than PDUs, for example `mockPDUs=1` with `PERFTEST_CPU=12`: all workers
then share one connection pool, which is much more contended than a scrape of
many different PDUs.

## Scenarios

| `mockPDUs` | `scrapeWorkers` | Question it answers                              |
| ---------- | --------------- | ------------------------------------------------ |
| 1          | 1               | baseline cost of a scrape, no PDU-count effects  |
| 100        | 1               | how the cost grows with the number of PDUs       |
| 1000       | 1               | same, for a mid-sized fleet                      |
| 5000       | 1, 10, 100      | one instance with the expected maximum PDU count |

A single rootstock instance is expected to handle 5000 PDUs with few concurrent
scrapes, so the number of workers stays low for the large scenario. Benchmark
names look like `mockPDUs=5000/scrapeWorkers=10`, with a `-N` suffix when
`GOMAXPROCS` is not 1.

## Reading the results

- **`ns/op` is not the latency of one scrape.** It is the wall-clock time of the
  run divided by the number of scrapes of all workers together, so it is the
  inverse of throughput. With many workers in flight, one scrape takes roughly
  `ns/op × workers`.
- **Short runs include connection setup.** The first scrape of every PDU opens a
  new in-memory connection and creates its cache entries. A run that makes only
  about as many scrapes as there are PDUs mostly measures this cold start. Use
  an iteration count well above `mockPDUs`, for example `PERFTEST_TIME=50000x`,
  to see the steady state.
- **Compare like with like.** Results change with `GOMAXPROCS`, so compare runs
  that use the same `PERFTEST_CPU`. Use `PERFTEST_COUNT` of 5 or more before
  trusting differences of a few percent.
- **`allocs/op` and `B/op`** should be flat across scenarios with the same
  amount of work. A rise at higher concurrency usually points to extra
  connections or other per-request setup.

## Limitations

- **No network latency.** The in-memory servers answer immediately. Real PDUs
  answer in tens to hundreds of milliseconds, which is when concurrency hides
  waiting time. The tests show the processing cost, not the end-to-end time of a
  real fleet.
- **No TLS and no authentication.** Requests use plain HTTP without login.
- **One fixture.** Every PDU returns the same JSON, so the response size and
  rule results are identical for all of them.
