// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package harness_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
	"github.com/cloudoperators/rootstock/internal/processing"
	"github.com/cloudoperators/rootstock/test/performance/harness"
)

// Throughput measures finished writes, not how many PDU entries remain in the cache.
// Counting entries would report one operation instead of 400; unsafe concurrent updates could lose counts.
// This also catches `NewCountingCache()` failing to create storage or ignoring the supplied cache.
//
// Check that results are stored in an automatically created cache or the cache we provide.
// Every finished write must count, even when several producers replace the same PDU's cached result.
func TestCountingCachePublications(t *testing.T) {
	cases := []struct {
		name          string
		providedCache bool
		producers     int
		perProducer   int
		wantCount     uint64
	}{
		{name: "default cache", producers: 1, perProducer: 10, wantCount: 10},
		{name: "concurrent publications", producers: 4, perProducer: 100, wantCount: 400},
		{name: "provided cache preserves overwrites", providedCache: true, producers: 4, perProducer: 100, wantCount: 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var backend cache.Cache[harness.CachedResult]
			if tc.providedCache {
				backend = cache.New[harness.CachedResult]()
			}

			counted := harness.NewCountingCache(backend)
			_, err := counted.Get("a")
			require.ErrorIs(t, err, cache.ErrCacheNotFound)

			var wg sync.WaitGroup
			// All producers write to the same PDU key, so each new result replaces the previous one.
			for producer := range tc.producers {
				wg.Go(func() {
					for i := range tc.perProducer {
						counted.Set("a", harness.CachedResult{
							SubmissionID: uint64(producer*tc.perProducer + i + 1), Result: harness.Result{PDUID: "a"},
						})
					}
				})
			}

			// Wait for all writes before checking the count; one remaining cache entry must still count as many writes.
			wg.Wait()
			assert.Equal(t, tc.wantCount, counted.Count())
			got, err := counted.Get("a")
			require.NoError(t, err)
			assert.Equal(t, "a", got.Result.PDUID)
			assert.Positive(t, got.SubmissionID)

			if tc.providedCache {
				// Check that the wrapper stored the result in the supplied cache, not separate storage.
				stored, err := backend.Get("a")
				require.NoError(t, err)
				assert.Equal(t, got, stored)
			}
		})
	}
}

// Each batch needs its own completion signal based only on its new writes.
// Counting earlier writes could stop timing too soon; failing to signal an empty batch could cause a timeout.
// Several writers closing the same channel could panic. Replacing an unfinished batch's notification
// could leave its caller waiting, while rejecting a new batch after completion would prevent further runs.
//
// Check that `Expect()` signals completion after the requested number of new writes.
// An empty batch completes immediately, and earlier writes do not count toward a new batch.
// Several producers must still produce the correct total and completion signal.
// Reject a new batch while one is unfinished, but allow it after the previous batch completes.
func TestCountingCacheBatchCompletion(t *testing.T) {
	cases := []struct {
		name      string
		count     uint64
		producers int
	}{
		{name: "single publication", count: 1, producers: 1},
		{name: "concurrent publications", count: 100, producers: 4},
		{name: "empty batch", producers: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			counted := harness.NewCountingCache(nil)
			// Store an earlier result to check that new batches count only writes made after `Expect()`.
			counted.Set("a", harness.CachedResult{})

			// Run two batches on the same cache to check that a completed notification can be replaced.
			for range 2 {
				done, err := counted.Expect(tc.count)
				require.NoError(t, err)

				if tc.count > 0 {
					// Check without waiting: the earlier result must not have closed `done`.
					select {
					case <-done:
						t.Fatal("old publications satisfied a new batch")
					default:
					}

					// A second batch must be rejected while this batch still needs writes.
					_, err := counted.Expect(1)
					require.ErrorContains(t, err, "pending")
				}

				before := counted.Count()

				var wg sync.WaitGroup
				// Producers take turns through the submission positions, writing exactly `tc.count` results in total.
				for producer := range tc.producers {
					wg.Go(func() {
						for i := uint64(producer); i < tc.count; i += uint64(tc.producers) {
							counted.Set("a", harness.CachedResult{SubmissionID: i + 1})
						}
					})
				}

				// An empty batch should already be complete; other batches must finish within the time limit.
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("batch completion was not signaled")
				}

				// The notification may arrive before producer goroutines exit, so join them before the final check.
				wg.Wait()
				assert.Equal(t, tc.count, counted.Count()-before)
			}
		})
	}
}

type blockingCache struct {
	cache.Cache[harness.CachedResult]

	entered chan struct{}
	release <-chan struct{}
}

func (c blockingCache) Set(key string, result harness.CachedResult) {
	// Tell the test storage has been reached, then pause before actually storing the result.
	close(c.entered)
	<-c.release
	c.Cache.Set(key, result)
}

// Starting a write is not the same as finishing it; the pause makes that difference visible to the test.
// Counting before the underlying `Set()` returns could let the benchmark stop while storage is unfinished,
// making throughput look higher than it really is.
//
// Pause a cache write and check that the result is not yet readable, counted, or reported as batch completion.
// After storage finishes, the result must be readable, the count must increase, and the batch must be complete.
func TestCountingCacheStorageCompletion(t *testing.T) {
	cases := []struct {
		name       string
		result     harness.CachedResult
		wantBefore uint64
		wantAfter  uint64
	}{
		{
			name: "blocked storage is incomplete", wantAfter: 1,
			result: harness.CachedResult{SubmissionID: 1, Result: harness.Result{PDUID: "a"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})

			var once sync.Once

			// Both normal completion and cleanup call `unblock()`; `once` keeps them from closing `release` twice.
			unblock := func() { once.Do(func() { close(release) }) }
			// Release the blocked write even if an assertion stops the test early.
			defer unblock()

			counted := harness.NewCountingCache(blockingCache{
				Cache: cache.New[harness.CachedResult](), entered: entered, release: release,
			})
			done, err := counted.Expect(1)
			require.NoError(t, err)

			finished := make(chan struct{})

			// Write in another goroutine so the test can inspect the cache while storage is paused.
			go func() { counted.Set("a", tc.result); close(finished) }()

			// Wait until the write reaches the pause; otherwise the checks could run before storage even starts.
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("storage was not entered")
			}

			// A started but unfinished write must neither increase the count nor finish the batch.
			assert.Equal(t, tc.wantBefore, counted.Count())

			select {
			case <-done:
				t.Fatal("blocked storage signaled batch completion")
			default:
			}

			_, err = counted.Get("a")
			require.ErrorIs(t, err, cache.ErrCacheNotFound)
			// Allow storage to finish, then wait for `Set()` to return before checking its effects.
			unblock()

			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("storage did not finish")
			}

			// Now the write must be counted, `done` must be closed, and the stored result must be readable.
			assert.Equal(t, tc.wantAfter, counted.Count())

			select {
			case <-done:
			default:
				t.Fatal("completed storage did not signal batch completion")
			}

			got, err := counted.Get("a")
			require.NoError(t, err)
			assert.Equal(t, tc.result, got)
		})
	}
}

type recordingCache struct {
	cache.Cache[harness.CachedResult]

	mu           sync.Mutex
	publications map[uint64]int
}

func (c *recordingCache) Set(key string, result harness.CachedResult) {
	c.Cache.Set(key, result)
	// Workers may write together; protect the per-submission record while updating it.
	c.mu.Lock()
	defer c.mu.Unlock()

	// Keep a separate tally for each submission ID, even when its result replaces the same PDU entry.
	c.publications[result.SubmissionID]++
}

// A correct total alone could hide one missing submission balanced by another stored twice.
// Checking each submission ID catches that mistake and IDs lost when readings from the same PDU are reused.
// This also catches workers losing queued submissions when the queue closes or writing results for an empty queue.
//
// Check that one or several real processor workers store each submission exactly once and count every write.
// Repeated readings from one PDU must keep distinct submission IDs; an empty queue must produce no writes.
func TestCountingCacheProcessorPublications(t *testing.T) {
	cases := []struct {
		name      string
		workers   int
		ids       []uint64
		wantCount uint64
	}{
		{name: "single worker", workers: 1, ids: []uint64{1, 2, 3}, wantCount: 3},
		{name: "concurrent workers", workers: 4, ids: []uint64{1, 2, 3}, wantCount: 3},
		{name: "empty input", workers: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := make(chan processing.Submission, len(tc.ids))
			// Queue all submissions before starting workers; the buffer holds the whole batch without blocking.
			for _, id := range tc.ids {
				input <- processing.Submission{ID: id, Reading: processing.Reading{PDUID: "a"}}
			}

			// Closing `input` lets workers exit naturally after processing every queued submission.
			close(input)

			backend := &recordingCache{Cache: cache.New[harness.CachedResult](), publications: make(map[uint64]int)}
			counted := harness.NewCountingCache(backend)
			runtime, err := processing.Start(t.Context(), input, counted, tc.workers)
			require.NoError(t, err)

			select {
			case err := <-runtime.Done:
				require.NoError(t, err)
			case <-time.After(time.Second):
				t.Fatal("processor did not finish draining input")
			}
			// `runtime.Done` ensures no worker can still modify the recorded publications.
			assert.Equal(t, tc.wantCount, counted.Count())
			require.Len(t, backend.publications, len(tc.ids))

			// Check each ID as well as the total: a duplicate must not hide a missing submission.
			for _, id := range tc.ids {
				assert.Equal(t, 1, backend.publications[id])
			}
		})
	}
}
