// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"fmt"
	"maps"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	Gauge   Type = "gauge"
	Counter Type = "counter"
)

type (
	// Type is the Prometheus kind of a metric.
	Type string
	// ID is the cache key of a metric.
	ID string
)

// GetID derives the cache key from a metric key and its labels.
func GetID(key string, labels map[string]string) ID {
	return ID(fmt.Sprintf("%s-%+v", key, labels))
}

// New builds a Metric. A nil timestamp defaults to now (UTC); meta is merged into labels.
func New(
	key string,
	labels map[string]string,
	value float64,
	valType Type,
	help string,
	timestamp *time.Time,
	meta Metadata,
) Metric {
	res := &metric{
		Key:    key,
		Value:  value,
		Type:   valType,
		Labels: labels,
		Help:   help,
	}
	if timestamp != nil {
		res.Timestamp = *timestamp
	} else {
		res.Timestamp = time.Now().In(time.UTC)
	}

	res.AddMeta(meta)

	res.desc = prometheus.NewDesc(res.Key, res.Help, nil, res.Labels)

	return res
}

// metric is not safe for concurrent use; the owning Cache serializes
// SetValue against PrometheusMetric. Only Value and Timestamp change after New.
type metric struct {
	Key       string
	Labels    map[string]string
	Value     float64
	Help      string
	Type      Type
	Timestamp time.Time

	desc *prometheus.Desc
}

func (m *metric) AddMeta(meta Metadata) {
	if meta != nil {
		maps.Copy(m.Labels, meta.AsMap())
	}
}

func (m *metric) ID() ID {
	return GetID(m.Key, m.Labels)
}

func (m *metric) SetValue(timestamp time.Time, value float64) {
	m.Value = value
	m.Timestamp = timestamp
}

func (m *metric) Read() ReadMetric {
	labels := maps.Clone(m.Labels)
	if labels == nil {
		labels = make(map[string]string)
	}

	return ReadMetric{
		Key:       m.Key,
		Labels:    labels,
		Value:     m.Value,
		Help:      m.Help,
		Type:      m.Type,
		Timestamp: m.Timestamp,
	}
}

func (m *metric) valueType() prometheus.ValueType {
	switch m.Type {
	case Gauge:
		return prometheus.GaugeValue
	case Counter:
		return prometheus.CounterValue
	default:
		return prometheus.UntypedValue
	}
}

// PrometheusMetric reuses the descriptor built in New to avoid per-scrape allocation.
func (m *metric) PrometheusMetric() (prometheus.Metric, error) {
	promMetric, err := prometheus.NewConstMetric(m.desc, m.valueType(), m.Value)
	if err != nil {
		return nil, err
	}

	if !m.Timestamp.IsZero() {
		promMetric = prometheus.NewMetricWithTimestamp(m.Timestamp, promMetric)
	}

	return promMetric, nil
}
