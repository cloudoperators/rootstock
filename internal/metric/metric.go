// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"fmt"
	"maps"
	"sort"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	Gauge   Type = "gauge"
	Counter Type = "counter"
)

type (
	// Type is the kind of a metric (gauge or counter).
	Type string
	// ID of a metric, constructed from its key and labels
	ID string
)

// New returns a metric object. If no timestamp is provided, the current UTC time
// is added. If the Metadata input is non nil, it will be added as labels to the metric.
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
	res.buildDesc()

	return res
}

func GetID(key string, labels map[string]string) ID {
	return ID(fmt.Sprintf("%s-%+v", key, labels))
}

// metric is the common output of any scraper before translation into Prometheus metrics.
//
// A metric is NOT safe for concurrent use on its own. The Key, Labels, Help and Type
// fields are immutable after construction; the Value and Timestamp fields are mutated
// via SetValue. Serialization of concurrent reads (PrometheusMetric) and writes
// (SetValue) is the responsibility of the owning Cache.
type metric struct {
	Key       string
	Labels    map[string]string
	Value     float64
	Help      string
	Type      Type
	Timestamp time.Time

	// desc and labelValues are the prometheus descriptor and its sorted label values.
	// They are derived from the immutable Key, Help and Labels fields and are built
	// eagerly via buildDesc so repeated scrapes do not re-hash the fqName and labels.
	desc        *prometheus.Desc
	labelValues []string
}

func (m *metric) AddMeta(meta Metadata) {
	if meta != nil {
		maps.Copy(m.Labels, meta.AsMap())
	}
}

func (m *metric) ID() ID {
	return GetID(m.Key, m.Labels)
}

// SetValue updates the metric's value and timestamp. Callers must serialize SetValue
// against PrometheusMetric (the Cache does this).
func (m *metric) SetValue(value float64, timestamp time.Time) {
	m.Value = value
	m.Timestamp = timestamp
}

// Read returns a read representation of the metric.
func (m *metric) Read() ReadMetric {
	return ReadMetric{
		Key:       m.Key,
		Labels:    m.Labels,
		Value:     m.Value,
		Help:      m.Help,
		Type:      m.Type,
		Timestamp: m.Timestamp,
	}
}

// valueType maps the Metric's Type to the corresponding prometheus.ValueType.
// Unknown types default to prometheus.UntypedValue.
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

// PrometheusMetric builds a prometheus.Metric from the current Value and Timestamp,
// reusing the pre-built descriptor and label values. Callers must serialize this
// against SetValue (the Cache does this).
func (m *metric) PrometheusMetric() (prometheus.Metric, error) {
	if m.desc == nil {
		m.buildDesc()
	}

	metric, err := prometheus.NewConstMetric(m.desc, m.valueType(), m.Value, m.labelValues...)
	if err != nil {
		return nil, err
	}

	if !m.Timestamp.IsZero() {
		metric = prometheus.NewMetricWithTimestamp(m.Timestamp, metric)
	}

	return metric, nil
}

// buildDesc builds the prometheus descriptor and the sorted label values from the
// immutable Key, Help and Labels fields. It is called eagerly when a Metric is
// constructed (New) or inserted into the Cache (Create).
func (m *metric) buildDesc() {
	labelKeys := make([]string, 0, len(m.Labels))
	for k := range m.Labels {
		labelKeys = append(labelKeys, k)
	}

	sort.Strings(labelKeys)

	labelValues := make([]string, 0, len(labelKeys))
	for _, k := range labelKeys {
		labelValues = append(labelValues, m.Labels[k])
	}

	m.labelValues = labelValues
	m.desc = prometheus.NewDesc(m.Key, m.Help, labelKeys, nil)
}
