// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"fmt"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	// ErrMetricNotFound is returned when a cache lookup, update or delete targets a
	// key that is not present in the cache.
	ErrMetricNotFound = "metric with key %q not found in cache"

	// ErrMetricExists is returned when Create is called with a key that already
	// exists in the cache.
	ErrMetricExists = "metric with key %q already exists in cache"
)

// NewCache creates an empty MetricCache.
func NewCache() Cache {
	return &metricCache{
		data: make(map[string]Metric),
	}
}

// metricCache is a thread-safe in-memory store of Metric keyed by an arbitrary
// string (e.g. the metric fqName plus its distinguishing labels).
type metricCache struct {
	mu   sync.RWMutex
	data map[string]Metric
}

// Create inserts a new metric under key. It returns ErrMetricExists if the key is
// already present; use Update to change the value of an existing metric.
func (c *metricCache) Create(m Metric) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := m.ID()
	if _, exists := c.data[key]; exists {
		return fmt.Errorf(ErrMetricExists, key)
	}

	c.data[key] = m

	return nil
}

// Update refreshes the value and timestamp of the metric stored under key. All
// other fields (key, labels, help, type) are left untouched. It returns
// ErrMetricNotFound if the key is not present.
//
// The write lock is held while the stored Metric is mutated so Update is
// serialized against Render.
func (c *metricCache) Update(key string, value float64, timestamp time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	m, exists := c.data[key]
	if !exists {
		return fmt.Errorf(ErrMetricNotFound, key)
	}

	m.SetValue(value, timestamp)

	return nil
}

// Get returns the metric stored under key, or ErrMetricNotFound if absent.
func (c *metricCache) Get(key string) (Metric, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	m, exists := c.data[key]
	if !exists {
		return nil, fmt.Errorf(ErrMetricNotFound, key)
	}

	return m, nil
}

// Render builds the prometheus.Metric for every cached metric while holding the
// read lock, so it is serialized against Update and never observes a torn value or
// timestamp.
func (c *metricCache) Render() ([]prometheus.Metric, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	metrics := make([]prometheus.Metric, 0, len(c.data))

	for _, m := range c.data {
		pm, err := m.PrometheusMetric()
		if err != nil {
			return nil, err
		}

		metrics = append(metrics, pm)
	}

	return metrics, nil
}

// Delete removes the metric stored under key. It returns ErrMetricNotFound if the
// key is not present.
func (c *metricCache) Delete(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.data[key]; !exists {
		return fmt.Errorf(ErrMetricNotFound, key)
	}

	delete(c.data, key)

	return nil
}
