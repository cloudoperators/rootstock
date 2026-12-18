// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// ErrMetricNotFound is returned when a cache lookup or delete targets a key
// that is not present in the cache.
var ErrMetricNotFound = "metric with key %q not found in cache"

var (
	instance     Cache
	instanceOnce sync.Once
)

// GetCache returns the process-wide Cache singleton, lazily creating it on
// first use. It is safe for concurrent use.
func GetCache() Cache {
	instanceOnce.Do(func() {
		instance = &cache{data: make(map[ID]Metric)}
	})

	return instance
}

// NewCache returns a new, empty Cache that is independent of the GetCache
// singleton. It is meant for short-lived, isolated collections of metrics, such
// as the result of a single on-demand probe.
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

// PrometheusMetrics renders under the read lock, so it cannot race with Upsert.
func (c *cache) PrometheusMetrics(from time.Time) ([]prometheus.Metric, error) {
	c.lock.RLock()
	defer c.lock.RUnlock()

	res := make([]prometheus.Metric, 0, len(c.data))

	var errs []error

	for _, m := range c.data {
		if m.Read().Timestamp.Before(from) {
			continue
		}

		pm, err := m.PrometheusMetric()
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to render metric %q: %w", m.ID(), err))

			continue
		}

		res = append(res, pm)
	}

	return res, errors.Join(errs...)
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
