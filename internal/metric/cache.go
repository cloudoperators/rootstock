// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"fmt"
	"maps"
	"sync"
)

// ErrMetricNotFound is returned when a cache lookup or delete targets a key
// that is not present in the cache.
var ErrMetricNotFound = "metric with key %q not found in cache"

// NewCache creates an empty MetricCache.
func NewCache() Cache {
	return &cache{data: make(map[ID]Metric)}
}

// cache is a thread-safe in-memory store of Metric keyed by an arbitrary
// string (e.g. the metric fqName plus its distinguishing labels).
type cache struct {
	lock sync.RWMutex
	data map[ID]Metric
}

// Upsert tries to update an existing cache entry with the new value and
// timestamp carried by m. If no entry exists yet for m's ID, m is stored as-is.
func (c *cache) Upsert(m Metric) {
	c.lock.Lock()
	defer c.lock.Unlock()

	key := m.ID()

	existing, exists := c.data[key]
	if !exists {
		c.data[key] = m

		return
	}

	read := m.Read()
	existing.SetValue(read.Timestamp, read.Value)
	c.data[key] = existing
}

// Get returns the metric stored under key, or ErrMetricNotFound if absent.
func (c *cache) Get(key ID) (Metric, error) {
	c.lock.RLock()
	defer c.lock.RUnlock()

	m, exists := c.data[key]
	if !exists {
		return nil, fmt.Errorf(ErrMetricNotFound, key)
	}

	return m, nil
}

func (c *cache) GetAll() map[ID]Metric {
	c.lock.RLock()
	defer c.lock.RUnlock()

	res := make(map[ID]Metric, len(c.data))
	maps.Copy(res, c.data)

	return res
}

// Delete removes the metric stored under key. It returns ErrMetricNotFound if the
// key is not present.
func (c *cache) Delete(key ID) error {
	c.lock.Lock()
	defer c.lock.Unlock()

	if _, exists := c.data[key]; !exists {
		return fmt.Errorf(ErrMetricNotFound, key)
	}

	delete(c.data, key)

	return nil
}
