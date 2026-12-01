// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Cache is a thread-safe in-memory store of metrics keyed by Metric.ID.
type Cache interface {
	// Create inserts a new metric, keyed by its ID. It returns an error if a metric
	// with the same ID already exists.
	Create(metric Metric) error
	// Update refreshes the value and timestamp of the metric stored under key,
	// leaving all other fields untouched. It returns an error if the key is absent.
	Update(key string, value float64, timestamp time.Time) error
	// Get returns the metric stored under key, or an error if it is absent.
	//
	// The returned Metric is not safe to read concurrently with Update; callers
	// that only need to render metrics for Prometheus should use Render instead.
	Get(key string) (Metric, error)
	// Render builds and returns the prometheus.Metric for every cached metric. It
	// holds the cache read lock for the duration so it is serialized against Update.
	Render() ([]prometheus.Metric, error)
	// Delete removes the metric stored under key. It returns an error if the key is
	// absent.
	Delete(key string) error
}

// Metric is a single scraped sample that can be rendered as a Prometheus metric.
type Metric interface {
	// ID returns the metric's unique cache key, derived from its key and labels.
	ID() string
	// AddMeta merges the labels carried by meta into the metric's label set.
	AddMeta(meta Metadata)
	// SetValue updates the metric's value and timestamp.
	SetValue(value float64, timestamp time.Time)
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
