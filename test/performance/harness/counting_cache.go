// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package harness

import (
	"errors"
	"sync/atomic"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
)

// CountingCache counts finished result writes rather than cache entries, so overwriting
// a PDU's previous result still counts as completed work.
type CountingCache struct {
	completed atomic.Uint64
	values    cache.Cache[CachedResult]
	batch     atomic.Pointer[publicationBatch]
}

type publicationBatch struct {
	target uint64
	done   chan struct{}
}

func NewCountingCache(values cache.Cache[CachedResult]) *CountingCache {
	if values == nil {
		values = cache.New[CachedResult]()
	}

	return &CountingCache{values: values}
}

func (c *CountingCache) Get(key string) (CachedResult, error) {
	return c.values.Get(key)
}

func (c *CountingCache) Set(key string, result CachedResult) {
	c.values.Set(key, result)
	// Count after storage returns so blocked writes are not reported complete.
	completed := c.completed.Add(1)
	// Only the write that reaches the target closes the channel, even with concurrent workers.
	if batch := c.batch.Load(); batch != nil && completed == batch.target {
		close(batch.done)
	}
}

func (c *CountingCache) Count() uint64 {
	return c.completed.Load()
}

// `Expect()` returns a channel that closes after `count` more results have been stored.
// Call it after all previous writes finish and before producers send the next batch's submissions.
func (c *CountingCache) Expect(count uint64) (<-chan struct{}, error) {
	// An unfinished batch still owns the notification; replacing it would leave its caller waiting.
	previous := c.batch.Load()
	if previous != nil {
		select {
		case <-previous.done:
		default:
			return nil, errors.New("a publication batch is already pending")
		}
	}

	// Earlier writes stay in the total but do not count toward this batch's target.
	before := c.completed.Load()
	// Reject a target that would wrap the counter back to zero.
	if count > ^uint64(0)-before {
		return nil, errors.New("publication target overflows completion count")
	}

	batch := &publicationBatch{target: before + count, done: make(chan struct{})}
	if count == 0 {
		// With no new writes expected, the caller can continue immediately.
		close(batch.done)
	}

	// If another caller installed a batch meanwhile, leave its notification intact and report the conflict.
	if !c.batch.CompareAndSwap(previous, batch) {
		return nil, errors.New("a publication batch was armed concurrently")
	}

	return batch.done, nil
}
