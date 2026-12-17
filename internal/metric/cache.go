// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"errors"
	"fmt"
	"maps"
	"sync"
)

var ErrMetricNotFound = errors.New("metric not found in cache")

var (
	instance     Cache
	instanceOnce sync.Once
)

// GetCache returns the process-wide Cache singleton.
func GetCache() Cache {
	instanceOnce.Do(func() {
		instance = NewCache()
	})

	return instance
}

// NewCache returns an isolated Cache, e.g. for the result of a single probe.
func NewCache() Cache {
	return &cache{data: make(map[ID]Metric)}
}

type cache struct {
	lock sync.RWMutex
	data map[ID]Metric
}

// Upsert keeps the stored instance so its descriptor and immutable fields survive.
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
}

func (c *cache) Get(key ID) (Metric, error) {
	c.lock.RLock()
	defer c.lock.RUnlock()

	m, exists := c.data[key]
	if !exists {
		return nil, notFoundError(key)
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

func (c *cache) Delete(key ID) error {
	c.lock.Lock()
	defer c.lock.Unlock()

	if _, exists := c.data[key]; !exists {
		return notFoundError(key)
	}

	delete(c.data, key)

	return nil
}

func notFoundError(key ID) error {
	return fmt.Errorf("%w: %q", ErrMetricNotFound, key)
}
