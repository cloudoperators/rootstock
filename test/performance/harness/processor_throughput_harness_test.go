// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package harness_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
	"github.com/cloudoperators/rootstock/internal/processing"
	"github.com/cloudoperators/rootstock/test/performance/harness"
)

// Controlled processors exercise measurement failures without changing production code.
func testProcessor(
	process func(harness.Submission, cache.Cache[harness.CachedResult]),
) harness.StartProcessor {
	// The callback runs only in infrastructure tests, never in a benchmark.
	return func(
		ctx context.Context, input <-chan harness.Submission,
		results cache.Cache[harness.CachedResult], workers int,
	) (harness.ProcessorRuntime, error) {
		// Match the production readiness and shutdown contract for failure tests.
		ready := make(chan struct{})
		done := make(chan error, 1)

		var started, stopped sync.WaitGroup
		started.Add(workers)

		for range workers {
			stopped.Go(func() {
				started.Done()

				for {
					select {
					case <-ctx.Done():
						return
					case submission, ok := <-input:
						if !ok {
							return
						}

						process(submission, results)
					}
				}
			})
		}

		go func() {
			started.Wait()
			close(ready)
			stopped.Wait()

			done <- nil

			close(done)
		}()

		return harness.ProcessorRuntime{Ready: ready, Done: done}, nil
	}
}

func TestThroughputBatches(t *testing.T) {
	cases := []struct {
		name       string
		workers    int
		producers  int
		capacity   int
		counts     []int
		wantWarmup int
	}{
		{name: "single operation", workers: 1, producers: 1, capacity: 4, counts: []int{1}, wantWarmup: 4},
		{name: "fewer operations than producers", workers: 4, producers: 8, capacity: 4, counts: []int{3, 1}, wantWarmup: 4},
		{name: "uneven producer partitions", workers: 4, producers: 4, capacity: 16, counts: []int{103, 17}, wantWarmup: 16},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := &recordingCache{Cache: cache.New[harness.CachedResult](), publications: make(map[uint64]int)}
			load := harness.NewProcessorThroughputHarness(t, harness.ThroughputConfig{
				WorkerCount: tc.workers, ProducerCount: tc.producers, QueueCapacity: tc.capacity, Cache: backend,
			}, []harness.Reading{{PDUID: "a"}, {PDUID: "b"}})
			wantCount := tc.wantWarmup

			backend.mu.Lock()
			assert.Len(t, backend.publications, wantCount, "warm-up must drain before preparation returns")
			backend.mu.Unlock()

			for _, count := range tc.counts {
				batch, err := load.PrepareBatch(t.Context(), count)
				require.NoError(t, err)
				backend.mu.Lock()
				assert.Len(t, backend.publications, wantCount, "gated producers must not submit before timing")
				backend.mu.Unlock()

				_, err = load.PrepareBatch(t.Context(), 1)
				require.ErrorContains(t, err, "active")
				require.NoError(t, batch.Run())
				require.ErrorContains(t, batch.Run(), "only run once")

				wantCount += count
			}

			require.NoError(t, load.Stop())
			require.NoError(t, load.Stop())
			assert.Len(t, backend.publications, wantCount)

			for _, occurrences := range backend.publications {
				assert.Equal(t, 1, occurrences)
			}

			_, err := load.PrepareBatch(t.Context(), 1)
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}

type delayedPublicationCache struct {
	cache.Cache[harness.CachedResult]

	delayedID uint64
	entered   chan struct{}
	release   <-chan struct{}
}

func (c *delayedPublicationCache) Set(key string, result harness.CachedResult) {
	if result.SubmissionID == c.delayedID {
		close(c.entered)
		<-c.release
	}

	c.Cache.Set(key, result)
}

func TestThroughputWaitsForStorage(t *testing.T) {
	cases := []struct {
		name      string
		count     int
		producers int
	}{
		{name: "single producer", count: 3, producers: 1},
		{name: "parallel producers", count: 17, producers: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})

			var once sync.Once

			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()
			// Warm-up consumes IDs 1 through 4; delay one measured publication.
			backend := &delayedPublicationCache{
				Cache: cache.New[harness.CachedResult](), delayedID: uint64(4 + tc.count),
				entered: entered, release: release,
			}
			load := harness.NewProcessorThroughputHarness(t, harness.ThroughputConfig{
				WorkerCount: 4, ProducerCount: tc.producers, QueueCapacity: 4, Cache: backend,
			}, []harness.Reading{{PDUID: "a"}})

			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			batch, err := load.PrepareBatch(ctx, tc.count)
			require.NoError(t, err)

			finished := make(chan error, 1)
			go func() { finished <- batch.Run() }()

			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal("measured publication never reached storage")
			}

			select {
			case err := <-finished:
				t.Fatalf("batch finished while storage was blocked: %v", err)
			default:
			}

			unblock()

			select {
			case err := <-finished:
				require.NoError(t, err)
			case <-ctx.Done():
				t.Fatal("batch did not finish after storage completed")
			}

			require.NoError(t, load.Stop())
		})
	}
}

func TestThroughputProcessorExit(t *testing.T) {
	cases := []struct {
		name        string
		count       int
		wantMessage string
	}{
		{name: "unexpected worker exit", count: 100, wantMessage: "processor exited"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cancelProcessor context.CancelFunc

			load := harness.NewProcessorThroughputHarness(t, harness.ThroughputConfig{
				WorkerCount: 1, ProducerCount: 4, QueueCapacity: 4,
				StartProcessor: func(
					ctx context.Context, input <-chan harness.Submission, results cache.Cache[harness.CachedResult], workers int,
				) (harness.ProcessorRuntime, error) {
					// Separate worker cancellation models failure while the harness is still alive.
					child, cancel := context.WithCancel(ctx)
					cancelProcessor = cancel

					return processing.Start(child, input, results, workers)
				},
			}, []harness.Reading{{PDUID: "a"}})

			defer cancelProcessor()

			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			batch, err := load.PrepareBatch(ctx, tc.count)
			require.NoError(t, err)
			cancelProcessor()
			require.ErrorContains(t, batch.Run(), tc.wantMessage)
			require.NoError(t, load.Stop())
		})
	}
}

func TestThroughputInvalidBatches(t *testing.T) {
	cases := []struct {
		name          string
		count         int
		cancelBefore  bool
		cancelAfter   bool
		stopBeforeRun bool
		wantErr       error
		wantMessage   string
	}{
		{name: "zero count", wantMessage: "positive operation count"},
		{name: "negative count", count: -1, wantMessage: "positive operation count"},
		{name: "canceled preparation", count: 1, cancelBefore: true, wantErr: context.Canceled},
		{name: "canceled gated producers", count: 100, cancelAfter: true, wantErr: context.Canceled},
		{name: "shutdown before release", count: 100, stopBeforeRun: true, wantErr: context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			load := harness.NewProcessorThroughputHarness(t, harness.ThroughputConfig{
				WorkerCount: 1, ProducerCount: 4, QueueCapacity: 4,
			}, []harness.Reading{{PDUID: "a"}})

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if tc.cancelBefore {
				cancel()
			}

			batch, err := load.PrepareBatch(ctx, tc.count)
			if err == nil {
				if tc.cancelAfter {
					cancel()
				}

				if tc.stopBeforeRun {
					require.NoError(t, load.Stop())
				}

				err = batch.Run()
			}

			require.Error(t, err)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			}

			if tc.wantMessage != "" {
				require.ErrorContains(t, err, tc.wantMessage)
			}
		})
	}
}

func TestThroughputIncompleteWork(t *testing.T) {
	cases := []struct {
		name        string
		blockWorker bool
		count       int
		wantErr     error
	}{
		{name: "missing publications", count: 3, wantErr: context.DeadlineExceeded},
		{name: "blocked enqueue", blockWorker: true, count: 100, wantErr: context.DeadlineExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var suppress atomic.Bool

			load := harness.NewProcessorThroughputHarness(t, harness.ThroughputConfig{
				WorkerCount: 1, ProducerCount: 4, QueueCapacity: 4,
				StartProcessor: func(
					ctx context.Context, input <-chan harness.Submission, results cache.Cache[harness.CachedResult], workers int,
				) (harness.ProcessorRuntime, error) {
					// Warm-up succeeds; the measured batch then loses output or blocks a worker.
					return testProcessor(func(s harness.Submission, c cache.Cache[harness.CachedResult]) {
						if suppress.Load() {
							if tc.blockWorker {
								<-ctx.Done()
							}

							return
						}

						c.Set(s.Reading.PDUID, harness.CachedResult{SubmissionID: s.ID, Result: harness.Result(s.Reading)})
					})(ctx, input, results, workers)
				},
			}, []harness.Reading{{PDUID: "a"}})

			suppress.Store(true)

			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
			defer cancel()

			batch, err := load.PrepareBatch(ctx, tc.count)
			require.NoError(t, err)
			require.ErrorIs(t, batch.Run(), tc.wantErr)
			require.NoError(t, load.Stop())
		})
	}
}
