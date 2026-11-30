// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package harness

import (
	"errors"
	"sync/atomic"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
)

// CountingCache records publications rather than cache entries, so overwriting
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
	if batch := c.batch.Load(); batch != nil && completed == batch.target {
		close(batch.done)
	}
}

func (c *CountingCache) Count() uint64 {
	return c.completed.Load()
}

// Expect arms one completion notification before submissions begin. Callers must
// finish all previous publications before arming another batch.
func (c *CountingCache) Expect(count uint64) (<-chan struct{}, error) {
	previous := c.batch.Load()
	if previous != nil {
		select {
		case <-previous.done:
		default:
			return nil, errors.New("a publication batch is already pending")
		}
	}

	before := c.completed.Load()
	if count > ^uint64(0)-before {
		return nil, errors.New("publication target overflows completion count")
	}

	batch := &publicationBatch{target: before + count, done: make(chan struct{})}
	if count == 0 {
		close(batch.done)
	}

	if !c.batch.CompareAndSwap(previous, batch) {
		return nil, errors.New("a publication batch was armed concurrently")
	}

	return batch.done, nil
}
