// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Cache is a thread-safe in-memory store of metrics keyed by Metric.ID.
type Cache interface {
	// Upsert updates an existing cache entry with the new value and timestamp
	// carried by metric. If no entry exists yet, metric is stored as-is.
	Upsert(metric Metric)
	// Get returns the metric stored under key, or an error if it is absent.
	//
	// The returned Metric is not safe to read concurrently with Upsert; callers
	// that only need to render metrics for Prometheus should use
	// PrometheusMetrics instead.
	Get(key ID) (Metric, error)
	// GetAll returns the current content of the cache
	GetAll() map[ID]Metric
	// PrometheusMetrics renders every cached metric with a timestamp at or after
	// from; a zero from renders all. Metrics that fail to render are skipped and
	// their errors joined.
	PrometheusMetrics(from time.Time) ([]prometheus.Metric, error)
	// Delete removes the metric stored under key. It returns an error if the key is
	// absent.
	Delete(key ID) error
}

// Metric is a single scraped sample that can be rendered as a Prometheus metric.
type Metric interface {
	// ID returns the metric's unique cache key, derived from its key and labels.
	ID() ID
	// AddMeta merges the labels carried by meta into the metric's label set.
	AddMeta(meta Metadata)
	// SetValue updates the metric's value and timestamp.
	SetValue(timestamp time.Time, value float64)
	// PrometheusMetric renders the metric as a prometheus.Metric.
	PrometheusMetric() (prometheus.Metric, error)

	// Read returns a read representation of the metric.
	Read() ReadMetric
}

type ReadMetric struct {
	Key       string
	Labels    map[string]string
	Value     float64
	Help      string
	Type      Type
	Timestamp time.Time
}

// Metadata is additional device information rendered as metric labels.
type Metadata interface {
	// AsMap returns the metadata as a set of label key/value pairs.
	AsMap() map[string]string
}
