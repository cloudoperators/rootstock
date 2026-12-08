// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	type input struct {
		key       string
		labels    map[string]string
		value     float64
		valType   Type
		help      string
		timestamp *time.Time
		meta      Metadata
	}

	tests := []struct {
		name  string
		input input
		want  ReadMetric
		// wantNowTimestamp asserts the metric timestamp defaults to the current
		// time when no explicit timestamp is supplied.
		wantNowTimestamp bool
	}{
		{
			name: "builds a metric with an explicit timestamp",
			input: input{
				key:       "power_watts",
				labels:    map[string]string{"id": "1"},
				value:     42.5,
				valType:   Gauge,
				help:      "PDU power consumption",
				timestamp: &fixedTime,
			},
			want: ReadMetric{
				Key:       "power_watts",
				Value:     42.5,
				Type:      Gauge,
				Help:      "PDU power consumption",
				Labels:    map[string]string{"id": "1"},
				Timestamp: fixedTime,
			},
		},
		{
			name: "defaults the timestamp to now when nil",
			input: input{
				key:       "energy_kwh",
				labels:    map[string]string{},
				value:     7,
				valType:   Counter,
				help:      "energy",
				timestamp: nil,
			},
			wantNowTimestamp: true,
			want: ReadMetric{
				Key:    "energy_kwh",
				Value:  7,
				Type:   Counter,
				Help:   "energy",
				Labels: map[string]string{},
			},
		},
		{
			name: "merges metadata labels into the metric",
			input: input{
				key:       "power_watts",
				labels:    map[string]string{"id": "1"},
				value:     1,
				valType:   Gauge,
				help:      "help",
				timestamp: &fixedTime,
				meta: &metadata{
					DeviceIP:     "10.0.0.1",
					Protocol:     Redfish,
					Manufacturer: "PANDUIT",
				},
			},
			want: ReadMetric{
				Key:   "power_watts",
				Value: 1,
				Type:  Gauge,
				Help:  "help",
				Labels: map[string]string{
					"id":           "1",
					"deviceIP":     "10.0.0.1",
					"protocol":     "redfish",
					"manufacturer": "PANDUIT",
				},
				Timestamp: fixedTime,
			},
		},
		{
			name: "merges fully populated metadata alongside base labels",
			input: input{
				key:       "power_watts",
				labels:    map[string]string{"id": "1", "rack": "A3"},
				value:     230.7,
				valType:   Gauge,
				help:      "help",
				timestamp: &fixedTime,
				meta: &metadata{
					DeviceIP:        "10.0.0.42",
					Protocol:        SNMP,
					EquipmentType:   "RackPDU",
					Name:            "pdu-left",
					FirmwareVersion: "5.2.6",
					Manufacturer:    "PANDUIT",
					Model:           "346-415V, 32A, 22.0kVA, 50/60Hz",
					SerialNumber:    "CN247D6020",
				},
			},
			want: ReadMetric{
				Key:   "power_watts",
				Value: 230.7,
				Type:  Gauge,
				Help:  "help",
				Labels: map[string]string{
					"id":              "1",
					"rack":            "A3",
					"deviceIP":        "10.0.0.42",
					"protocol":        "snmp",
					"eqType":          "RackPDU",
					"deviceName":      "pdu-left",
					"firmwareVersion": "5.2.6",
					"manufacturer":    "PANDUIT",
					"model":           "346-415V, 32A, 22.0kVA, 50/60Hz",
					"serialNumber":    "CN247D6020",
				},
				Timestamp: fixedTime,
			},
		},
		{
			name: "metadata labels override colliding base labels and skip empty fields",
			input: input{
				key:       "power_watts",
				labels:    map[string]string{"id": "1", "manufacturer": "unknown", "model": "legacy"},
				value:     12,
				valType:   Counter,
				help:      "help",
				timestamp: &fixedTime,
				meta: &metadata{
					DeviceIP:     "10.0.0.7",
					Protocol:     Redfish,
					Manufacturer: "PANDUIT",
					// EquipmentType, Name, FirmwareVersion, Model and SerialNumber
					// are empty and must not appear in the merged labels, leaving the
					// base "model" label untouched.
				},
			},
			want: ReadMetric{
				Key:   "power_watts",
				Value: 12,
				Type:  Counter,
				Help:  "help",
				Labels: map[string]string{
					"id":           "1",
					"manufacturer": "PANDUIT", // overridden by metadata
					"model":        "legacy",  // kept, metadata Model was empty
					"deviceIP":     "10.0.0.7",
					"protocol":     "redfish",
				},
				Timestamp: fixedTime,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start := time.Now().In(time.UTC)

			got := New(
				tt.input.key,
				tt.input.labels,
				tt.input.value,
				tt.input.valType,
				tt.input.help,
				tt.input.timestamp,
				tt.input.meta,
			)
			require.NotNil(t, got)

			read := got.Read()

			if tt.wantNowTimestamp {
				assert.False(t, read.Timestamp.Before(start))
				assert.False(t, read.Timestamp.After(time.Now().In(time.UTC)))
				assert.Equal(t, time.UTC, read.Timestamp.Location())
			} else {
				assert.Equal(t, tt.want.Timestamp, read.Timestamp)
			}

			assert.Equal(t, tt.want.Key, read.Key)
			assert.Equal(t, tt.want.Labels, read.Labels)
			assert.InDelta(t, tt.want.Value, read.Value, 0)
			assert.Equal(t, tt.want.Help, read.Help)
			assert.Equal(t, tt.want.Type, read.Type)
		})
	}
}

func TestMetricAddMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		labels map[string]string
		meta   Metadata
		want   map[string]string
	}{
		{
			name:   "nil metadata leaves labels unchanged",
			labels: map[string]string{"id": "1"},
			meta:   nil,
			want:   map[string]string{"id": "1"},
		},
		{
			name:   "metadata fields are merged as labels",
			labels: map[string]string{"id": "1"},
			meta: &metadata{
				EquipmentType:   "RackPDU",
				Name:            "pdu-1",
				FirmwareVersion: "5.2.6",
				Manufacturer:    "PANDUIT",
				Model:           "model-x",
				SerialNumber:    "CN247D6020",
			},
			want: map[string]string{
				"id":              "1",
				"eqType":          "RackPDU",
				"deviceName":      "pdu-1",
				"firmwareVersion": "5.2.6",
				"manufacturer":    "PANDUIT",
				"model":           "model-x",
				"serialNumber":    "CN247D6020",
			},
		},
		{
			name:   "metadata labels overwrite existing keys",
			labels: map[string]string{"manufacturer": "old"},
			meta:   &metadata{Manufacturer: "PANDUIT"},
			want:   map[string]string{"manufacturer": "PANDUIT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := New("key", tt.labels, 0, Gauge, "help", &time.Time{}, nil)
			m.AddMeta(tt.meta)

			assert.Equal(t, tt.want, m.Read().Labels)
		})
	}
}

func TestMetricSetValue(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	tests := []struct {
		name      string
		value     float64
		timestamp time.Time
	}{
		{
			name:      "sets value and timestamp",
			value:     99.5,
			timestamp: fixedTime,
		},
		{
			name:      "sets zero value",
			value:     0,
			timestamp: fixedTime,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := New("pdu_power_watts", map[string]string{"pdu_id": "1"}, 1, Gauge, "help", &fixedTime, nil)

			m.SetValue(tt.timestamp, tt.value)

			read := m.Read()
			assert.InDelta(t, tt.value, read.Value, 0)
			assert.Equal(t, tt.timestamp, read.Timestamp)
		})
	}
}

func TestMetricPrometheusMetric(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	tests := []struct {
		name          string
		key           string
		labels        map[string]string
		value         float64
		valType       Type
		help          string
		timestamp     *time.Time
		wantValue     float64
		wantLabels    map[string]string
		wantTimestamp bool
	}{
		{
			name:          "gauge with labels and timestamp",
			key:           "pdu_power_watts",
			help:          "PDU power consumption in watts",
			value:         42.5,
			valType:       Gauge,
			labels:        map[string]string{"pdu_id": "1", "health": "OK"},
			timestamp:     &fixedTime,
			wantValue:     42.5,
			wantLabels:    map[string]string{"pdu_id": "1", "health": "OK"},
			wantTimestamp: true,
		},
		{
			name:          "counter without timestamp",
			key:           "energy_kwh",
			help:          "energy",
			value:         7,
			valType:       Counter,
			labels:        map[string]string{},
			timestamp:     &time.Time{},
			wantValue:     7,
			wantLabels:    map[string]string{},
			wantTimestamp: false,
		},
		{
			name:          "unknown type is emitted as untyped",
			key:           "weird_metric",
			help:          "help",
			value:         3.14,
			valType:       "bogus",
			labels:        map[string]string{"k": "v"},
			timestamp:     &time.Time{},
			wantValue:     3.14,
			wantLabels:    map[string]string{"k": "v"},
			wantTimestamp: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := New(tt.key, tt.labels, tt.value, tt.valType, tt.help, tt.timestamp, nil)

			got, err := m.PrometheusMetric()
			require.NoError(t, err)
			require.NotNil(t, got)

			value, labels, ts := readMetric(t, got)
			assert.InDelta(t, tt.wantValue, value, 0)
			assert.Equal(t, tt.wantLabels, labels)

			if tt.wantTimestamp {
				require.NotNil(t, ts)
				assert.Equal(t, fixedTime.UnixMilli(), *ts)
			} else {
				assert.Nil(t, ts)
			}
		})
	}
}

func TestMetricID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		key    string
		labels map[string]string
		want   ID
	}{
		{
			name:   "key with labels",
			key:    "power_watts",
			labels: map[string]string{"id": "1"},
			want:   "power_watts-map[id:1]",
		},
		{
			name:   "key without labels",
			key:    "power_watts",
			labels: map[string]string{},
			want:   "power_watts-map[]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := New(tt.key, tt.labels, 0, Gauge, "help", &time.Time{}, nil)

			assert.Equal(t, tt.want, m.ID())
		})
	}
}

func TestMetricRead(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	tests := []struct {
		name   string
		key    string
		labels map[string]string
		value  float64
		help   string
		typ    Type
		want   ReadMetric
	}{
		{
			name:   "reflects the constructed metric",
			key:    "power_watts",
			labels: map[string]string{"id": "1"},
			value:  42.5,
			help:   "help",
			typ:    Gauge,
			want: ReadMetric{
				Key:       "power_watts",
				Labels:    map[string]string{"id": "1"},
				Value:     42.5,
				Help:      "help",
				Type:      Gauge,
				Timestamp: fixedTime,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := New(tt.key, tt.labels, tt.value, tt.typ, tt.help, &fixedTime, nil)

			assert.Equal(t, tt.want, m.Read())
		})
	}
}

// readMetric extracts the value, label set and (optional) timestamp from a
// prometheus.Metric so assertions can be made against it.
func readMetric(t *testing.T, m prometheus.Metric) (float64, map[string]string, *int64) {
	t.Helper()

	var pb dto.Metric
	require.NoError(t, m.Write(&pb))

	labels := make(map[string]string, len(pb.GetLabel()))
	for _, l := range pb.GetLabel() {
		labels[l.GetName()] = l.GetValue()
	}

	var value float64

	switch {
	case pb.GetGauge() != nil:
		value = pb.GetGauge().GetValue()
	case pb.GetCounter() != nil:
		value = pb.GetCounter().GetValue()
	case pb.GetUntyped() != nil:
		value = pb.GetUntyped().GetValue()
	}

	var ts *int64

	if pb.TimestampMs != nil {
		v := pb.GetTimestampMs()
		ts = &v
	}

	return value, labels, ts
}
