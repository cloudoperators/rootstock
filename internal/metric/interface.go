// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Cache is a thread-safe in-memory store of metrics keyed by Metric.ID.
type Cache interface {
	// Upsert updates value and timestamp of the stored entry, or stores metric if absent.
	Upsert(metric Metric)
	// Get returns ErrMetricNotFound if key is absent. The result is shared; reading it races with Upsert.
	Get(key ID) (Metric, error)
	// GetAll returns a shallow copy of the cache content.
	GetAll() map[ID]Metric
	// Delete returns ErrMetricNotFound if key is absent.
	Delete(key ID) error
}

// Metric is a single scraped sample that can be rendered as a Prometheus metric.
type Metric interface {
	// ID returns the cache key.
	ID() ID
	// AddMeta merges meta into the labels, overriding colliding keys.
	AddMeta(meta Metadata)
	// SetValue updates value and timestamp.
	SetValue(timestamp time.Time, value float64)
	// PrometheusMetric renders the current sample.
	PrometheusMetric() (prometheus.Metric, error)
	// Read returns a snapshot.
	Read() ReadMetric
}

// ReadMetric is a detached snapshot of a Metric.
type ReadMetric struct {
	Key       string
	Labels    map[string]string
	Value     float64
	Help      string
	Type      Type
	Timestamp time.Time
}

// Metadata is device information rendered as metric labels.
type Metadata interface {
	// AsMap returns the metadata as label key/value pairs.
	AsMap() map[string]string
}
