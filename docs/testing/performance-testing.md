# Performance testing

## What we measure

The performance suite measures how quickly rootstock's processor handles
prepared readings. Scenarios define the inputs and workload; the shared harness
runs them and counts completed results. The current Redfish scenario uses mocked
PDUs as its input source.

**One operation is one prepared reading processed and stored in the result
cache.**

Timing covers sending readings into the queue, worker processing, cache writes,
and waiting for the whole workload to finish. Fixture loading, setup, warm-up,
and shutdown happen outside timing.

The processor currently copies reading values into results unchanged. The
measurements describe that implementation; its TODO marks the processing work
still to be defined.

## Run the benchmarks

```sh
# Run all scenarios with the default settings.
make test-performance

# Quick check with exactly 1000 operations, using one and four Go execution slots.
make test-performance PERFTEST_TIME=1000x PERFTEST_CPU=1,4

# Longer runs, repeated for comparison.
make test-performance PERFTEST_TIME=5s PERFTEST_COUNT=6
```

Results appear in the terminal and in the git-ignored `performance.txt`.

| Setting            | Default | Purpose                                                              |
| ------------------ | ------- | -------------------------------------------------------------------- |
| `PERFTEST_TIME`    | `2s`    | Go's benchmark time budget; `1000x` requests exactly 1000 operations |
| `PERFTEST_COUNT`   | `1`     | Number of repeated benchmark runs                                    |
| `PERFTEST_CPU`     | `1`     | `GOMAXPROCS` values to test                                          |
| `PERFTEST_TIMEOUT` | `10m`   | Time limit for the entire test process                               |

Go chooses the operation count, `b.N`, to fit the time budget. The Makefile runs
scenario files tagged `performance` and preserves failures through output
capture.

## Where to start in the code

For the Redfish scenario, read these files in order under `test/performance/`:

1. **`scenarios/redfish_pipeline_test.go`** — the Redfish workload cases,
   benchmark implementation, and timer boundaries.
2. **`harness/processor_throughput_harness.go`** — worker setup, warm-up,
   prepared batches, and shutdown.
3. **`harness/counting_cache.go`** — counting finished writes and signaling when
   the whole batch is complete.
4. **`mockpdu/redfish.go`** — turning fixture data into benchmark readings.

The directory roles are simple: `scenarios/` defines what we measure, `harness/`
runs the measurement, and `mockpdu/` supplies its inputs. Unit tests beside the
helpers check the measurement machinery.

The processor itself is in `internal/processing/processor.go`. The harness uses
its existing cache-based API.

## How a run works

```mermaid
flowchart TB
    subgraph Preparation[1. Before timing]
        direction LR
        Inputs[Load fixtures<br/>and prepare readings] --> Workers[Start workers<br/>and finish warm-up]
        Workers --> Batch[Prepare b.N readings<br/>and hold producers at a gate]
    end

    Measured[2. During timing:<br/>release producers and wait<br/>for all b.N cache writes]

    subgraph Finish[3. After timing]
        direction LR
        Stop[Stop timer<br/>and check outcome] --> Cleanup[Stop and join workers]
        Cleanup --> Report[Report benchmark results]
    end

    Preparation --> Measured
    Measured --> Finish
    style Preparation fill:transparent
    style Measured fill:transparent
    style Finish fill:transparent
```

Producers put readings into the bounded queue while workers consume them
independently. Producers keep sending their assigned work as queue space becomes
available. `Batch.Run` returns after all producers finish and every expected
result has been stored; only then does the benchmark stop its timer.

**Inside the measured batch:** solid arrows show the benchmark's flow; dashed
arrows show the workers' independent processing and completion signal.

```mermaid
flowchart TB
    subgraph Submission[1. Send readings]
        direction LR
        Start([Start timer]) --> Release[Release producers]
        Release --> Submit[Send exactly b.N readings]
    end

    subgraph Processing[2. Process independently]
        direction LR
        Queue[Input queue] -.-> Workers[Workers process readings]
        Workers -.-> Cache[Store results<br/>and count finished writes]
        Cache -.-> Signal[Signal once at b.N results]
    end

    subgraph Completion[3. Finish]
        direction LR
        Wait[Wait for producers<br/>and completed writes] --> End([Stop timer])
    end

    Submission -.->|Readings| Processing
    Processing -.->|Batch complete| Completion
    Submission -->|Benchmark waits| Completion
    style Submission fill:transparent
    style Processing fill:transparent
    style Completion fill:transparent
```

## Scenarios

A scenario selects a device protocol and its input source. Workload cases within
that scenario vary the amount of input and the number of workers and producers.

| Scenario         | Status      | What it uses                                                                                              |
| ---------------- | ----------- | --------------------------------------------------------------------------------------------------------- |
| **Redfish PDUs** | Implemented | Shared Redfish fixtures and `BenchmarkRedfishProcessorThroughput` in `scenarios/redfish_pipeline_test.go` |
| **SNMP PDUs**    | Planned     | An SNMP mock source and fixtures, using the same throughput harness                                       |

`mockpdu.NewSNMP` currently returns an error. The SNMP scenario will need its
mock source, fixtures, workload cases, and benchmark entry point implemented.

### Redfish workload settings

The Redfish scenario has seven workload cases using input sets of 1, 10, 100, or
1000 PDUs. They compare 1 or 4 processor workers and 1, 4, or 8 producers. Queue
capacities are 256 or 1024.

**PDU count describes the prepared input set. `b.N` describes the total work.**
Readings repeat as needed to reach `b.N`. The mocks copy the same fixture
measurements into distinct PDU IDs.

Workers and producers are goroutines. `PERFTEST_CPU` sets how many Go execution
slots they share. Their counts are selected separately in each scenario.

## Read and compare results

| Metric              | Meaning                                          |
| ------------------- | ------------------------------------------------ |
| `ns/op`             | Measured time divided by completed readings      |
| `results/s`         | Completed readings divided by measured seconds   |
| `B/op`, `allocs/op` | Heap bytes and allocations per completed reading |

With parallel workers, `ns/op` is average elapsed time per completed result
(amortized). Cache writes, queue scheduling, and the counting adapter all
contribute to the measured throughput.

Compare repeated runs with `benchstat` on the same hardware and Go version. Keep
the input set, producer/worker counts, queue capacity, and cache settings
consistent. Longer runs reduce the influence of starting and finishing a small
workload.

## Checks that support accurate measurements

Harness unit tests verify that:

- Every submitted operation produces one counted write.
- Warm-up finishes before measurement starts.
- Producers stay at their gate until released.
- A blocked cache write keeps the batch waiting.
- Repeated PDU results count even when they replace cache entries.
- Uneven producer workloads, cancellation, and worker failure are handled.
- Shutdown waits for producers and workers to exit.

Mock-source tests check fixture loading and device IDs. Processor lifecycle
tests check worker startup and shutdown. Run these checks with race detection:

```sh
go test -race ./internal/processing/... ./test/performance/harness/... ./test/performance/mockpdu/...
```

## Harness details

`NewProcessorThroughputHarness` copies prepared readings, creates the queue and
counting cache, and waits for worker readiness. It then completes a warm-up with
the larger of the input-set size and queue capacity.

`PrepareBatch` assigns unique submission IDs, sets the expected number of new
results, and starts producers behind a gate. Each producer owns different
operation positions. The harness permits one active batch at a time.

After timing starts, `Batch.Run` opens the gate. Each cache write finishes
before the counter increases. The write that reaches the expected count sends
the whole-batch completion signal. The harness then checks the total and
returns.

The batch time limit defaults to one minute. Startup and shutdown each have a
five-second limit. A failed batch cancels the runtime; `Stop` and registered
cleanup wait for worker and producer exit. Repeated `Stop` calls are safe.

Redfish fixtures come from `testdata/pdu-mockup`, shared with integration tests.
The Redfish scenario passes `../../../testdata/pdu-mockup` because Go runs tests
from their package directory. The constructor also accepts an absolute path.
