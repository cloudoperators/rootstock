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
			for producer := range tc.producers {
				wg.Go(func() {
					for i := range tc.perProducer {
						counted.Set("a", harness.CachedResult{
							SubmissionID: uint64(producer*tc.perProducer + i + 1), Result: harness.Result{PDUID: "a"},
						})
					}
				})
			}

			wg.Wait()
			assert.Equal(t, tc.wantCount, counted.Count())
			got, err := counted.Get("a")
			require.NoError(t, err)
			assert.Equal(t, "a", got.Result.PDUID)
			assert.Positive(t, got.SubmissionID)

			if tc.providedCache {
				stored, err := backend.Get("a")
				require.NoError(t, err)
				assert.Equal(t, got, stored)
			}
		})
	}
}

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
			counted.Set("a", harness.CachedResult{})

			for range 2 {
				done, err := counted.Expect(tc.count)
				require.NoError(t, err)

				if tc.count > 0 {
					select {
					case <-done:
						t.Fatal("old publications satisfied a new batch")
					default:
					}

					_, err := counted.Expect(1)
					require.ErrorContains(t, err, "pending")
				}

				before := counted.Count()

				var wg sync.WaitGroup
				for producer := range tc.producers {
					wg.Go(func() {
						for i := uint64(producer); i < tc.count; i += uint64(tc.producers) {
							counted.Set("a", harness.CachedResult{SubmissionID: i + 1})
						}
					})
				}

				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("batch completion was not signaled")
				}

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
	close(c.entered)
	<-c.release
	c.Cache.Set(key, result)
}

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

			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()

			counted := harness.NewCountingCache(blockingCache{
				Cache: cache.New[harness.CachedResult](), entered: entered, release: release,
			})
			done, err := counted.Expect(1)
			require.NoError(t, err)

			finished := make(chan struct{})

			go func() { counted.Set("a", tc.result); close(finished) }()

			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("storage was not entered")
			}

			assert.Equal(t, tc.wantBefore, counted.Count())

			select {
			case <-done:
				t.Fatal("blocked storage signaled batch completion")
			default:
			}

			_, err = counted.Get("a")
			require.ErrorIs(t, err, cache.ErrCacheNotFound)
			unblock()

			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("storage did not finish")
			}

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
	c.mu.Lock()
	defer c.mu.Unlock()

	c.publications[result.SubmissionID]++
}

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
			for _, id := range tc.ids {
				input <- processing.Submission{ID: id, Reading: processing.Reading{PDUID: "a"}}
			}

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
			// Done ensures no worker can still modify the recorded publications.
			assert.Equal(t, tc.wantCount, counted.Count())
			require.Len(t, backend.publications, len(tc.ids))

			for _, id := range tc.ids {
				assert.Equal(t, 1, backend.publications[id])
			}
		})
	}
}
