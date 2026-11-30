// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProtocolValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		protocol Protocol
		want     bool
	}{
		{name: "redfish is valid", protocol: Redfish, want: true},
		{name: "snmp is valid", protocol: SNMP, want: true},
		{name: "unknown is invalid", protocol: "bogus", want: false},
		{name: "empty is invalid", protocol: "", want: false},
		{name: "case sensitive", protocol: "Redfish", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.protocol.Valid())
		})
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	tests := []struct {
		name      string
		key       string
		labels    map[string]string
		value     float64
		valType   MetricType
		help      string
		timestamp *time.Time
		meta      *Metadata
		want      *Metric
		// wantNowTimestamp asserts the metric timestamp defaults to the current
		// time when no explicit timestamp is supplied.
		wantNowTimestamp bool
	}{
		{
			name:      "builds a metric with an explicit timestamp",
			key:       "power_watts",
			labels:    map[string]string{"id": "1"},
			value:     42.5,
			valType:   Gauge,
			help:      "PDU power consumption",
			timestamp: &fixedTime,
			want: &Metric{
				Key:       "power_watts",
				Value:     42.5,
				Type:      Gauge,
				Help:      "PDU power consumption",
				Labels:    map[string]string{"id": "1"},
				Timestamp: fixedTime,
			},
		},
		{
			name:             "defaults the timestamp to now when nil",
			key:              "energy_kwh",
			labels:           map[string]string{},
			value:            7,
			valType:          Counter,
			help:             "energy",
			timestamp:        nil,
			wantNowTimestamp: true,
			want: &Metric{
				Key:    "energy_kwh",
				Value:  7,
				Type:   Counter,
				Help:   "energy",
				Labels: map[string]string{},
			},
		},
		{
			name:      "merges metadata labels into the metric",
			key:       "power_watts",
			labels:    map[string]string{"id": "1"},
			value:     1,
			valType:   Gauge,
			help:      "help",
			timestamp: &fixedTime,
			meta: &Metadata{
				DeviceIP:     "10.0.0.1",
				Protocol:     Redfish,
				Manufacturer: "PANDUIT",
			},
			want: &Metric{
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start := time.Now().In(time.UTC)

			got := New(tt.key, tt.labels, tt.value, tt.valType, tt.help, tt.timestamp, tt.meta)
			require.NotNil(t, got)

			if tt.wantNowTimestamp {
				assert.False(t, got.Timestamp.Before(start))
				assert.False(t, got.Timestamp.After(time.Now().In(time.UTC)))
				assert.Equal(t, time.UTC, got.Timestamp.Location())

				got.Timestamp = time.Time{}
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMetricAddMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		labels map[string]string
		meta   *Metadata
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
			meta: &Metadata{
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
			meta:   &Metadata{Manufacturer: "PANDUIT"},
			want:   map[string]string{"manufacturer": "PANDUIT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &Metric{Labels: tt.labels}
			m.AddMeta(tt.meta)

			assert.Equal(t, tt.want, m.Labels)
		})
	}
}

func TestMetadataToMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		meta Metadata
		want map[string]string
	}{
		{
			name: "all fields populated",
			meta: Metadata{
				DeviceIP:        "10.0.0.1",
				Protocol:        Redfish,
				EquipmentType:   "RackPDU",
				Name:            "pdu-1",
				FirmwareVersion: "5.2.6",
				Manufacturer:    "PANDUIT",
				Model:           "model-x",
				SerialNumber:    "CN247D6020",
			},
			want: map[string]string{
				"deviceIP":        "10.0.0.1",
				"protocol":        "redfish",
				"eqType":          "RackPDU",
				"deviceName":      "pdu-1",
				"firmwareVersion": "5.2.6",
				"manufacturer":    "PANDUIT",
				"model":           "model-x",
				"serialNumber":    "CN247D6020",
			},
		},
		{
			name: "empty fields are omitted",
			meta: Metadata{
				Protocol: Redfish,
				Name:     "pdu-1",
			},
			want: map[string]string{
				"protocol":   "redfish",
				"deviceName": "pdu-1",
			},
		},
		{
			name: "zero value yields empty map",
			meta: Metadata{},
			want: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.meta.toMap())
		})
	}
}

func TestNewMeta(t *testing.T) {
	t.Parallel()

	const rawDoc = `{
		"EquipmentType": "RackPDU",
		"Name": "TOK2-Cage1-01-02-Red-1",
		"FirmwareVersion": "5.2.6",
		"Manufacturer": "PANDUIT",
		"Model": "346-415V, 32A, 22.0kVA, 50/60Hz",
		"SerialNumber": "CN247D6020",
		"Id": 1
	}`

	tests := []struct {
		name     string
		raw      string
		deviceIP string
		protocol Protocol
		want     *Metadata
		wantErr  string
	}{
		{
			name:     "parses a redfish device document",
			raw:      rawDoc,
			deviceIP: "10.0.0.1",
			protocol: Redfish,
			want: &Metadata{
				DeviceIP:        "10.0.0.1",
				Protocol:        Redfish,
				EquipmentType:   "RackPDU",
				Name:            "TOK2-Cage1-01-02-Red-1",
				FirmwareVersion: "5.2.6",
				Manufacturer:    "PANDUIT",
				Model:           "346-415V, 32A, 22.0kVA, 50/60Hz",
				SerialNumber:    "CN247D6020",
			},
		},
		{
			name:     "ignores unknown fields and sets DeviceIP and Protocol from args",
			raw:      `{"Name": "pdu-1", "@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1"}`,
			deviceIP: "192.168.0.5",
			protocol: SNMP,
			want: &Metadata{
				DeviceIP: "192.168.0.5",
				Protocol: SNMP,
				Name:     "pdu-1",
			},
		},
		{
			name:    "returns error on invalid json",
			raw:     `{"Name": `,
			wantErr: "unmarshalling metadata",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewMeta([]byte(tt.raw), tt.deviceIP, tt.protocol)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, got)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
