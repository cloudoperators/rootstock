// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"maps"
	"time"
)

const (
	Redfish Protocol = "redfish"
	SNMP    Protocol = "snmp"

	Gauge   MetricType = "gauge"
	Counter MetricType = "counter"
)

// Metric is the common output of any scraper before translation into Prometheus metrics.
type Metric struct {
	Key       string
	Labels    map[string]string
	Value     float64
	Help      string
	Type      MetricType
	Timestamp time.Time
}

func (m *Metric) AddMeta(meta *Metadata) {
	if meta != nil {
		maps.Copy(m.Labels, meta.toMap())
	}
}

// New returns a metric object. If no timestamp is provided, the current UTC time
// is added. If the Metadata input is non nil, it will be added as labels to the metric.
func New(
	key string,
	labels map[string]string,
	value float64,
	valType MetricType,
	help string,
	timestamp *time.Time,
	meta *Metadata,
) *Metric {
	res := Metric{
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

	return &res
}

type (
	Protocol   string
	MetricType string
)

func (p Protocol) Valid() bool {
	switch p {
	case SNMP, Redfish:
		return true
	default:
		return false
	}
}
