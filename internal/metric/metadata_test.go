// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		deviceIP string
		protocol Protocol
		want     map[string]string
		wantErr  string
	}{
		{
			name: "parses a redfish device document",
			raw: `{
		"EquipmentType": "RackPDU",
		"Name": "TOK2-Cage1-01-02-Red-1",
		"FirmwareVersion": "5.2.6",
		"Manufacturer": "PANDUIT",
		"Model": "346-415V, 32A, 22.0kVA, 50/60Hz",
		"SerialNumber": "CN247D6020",
		"Id": 1
	}`,
			deviceIP: "10.0.0.1",
			protocol: Redfish,
			want: map[string]string{
				"deviceIP":        "10.0.0.1",
				"protocol":        "redfish",
				"eqType":          "RackPDU",
				"deviceName":      "TOK2-Cage1-01-02-Red-1",
				"firmwareVersion": "5.2.6",
				"manufacturer":    "PANDUIT",
				"model":           "346-415V, 32A, 22.0kVA, 50/60Hz",
				"serialNumber":    "CN247D6020",
			},
		},
		{
			name:     "ignores unknown fields and sets DeviceIP and Protocol from args",
			raw:      `{"Name": "pdu-1", "@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1"}`,
			deviceIP: "192.168.0.5",
			protocol: SNMP,
			want: map[string]string{
				"deviceIP":   "192.168.0.5",
				"protocol":   "snmp",
				"deviceName": "pdu-1",
			},
		},
		{
			name:    "returns error on invalid json",
			raw:     `{"Name": `,
			wantErr: "unmarshalling metadata",
		},
		{
			name:     "returns error on invalid protocol",
			raw:      `{"Name": "pdu-1"}`,
			deviceIP: "10.0.0.1",
			protocol: "modbus",
			wantErr:  `invalid protocol "modbus"`,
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
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got.AsMap())
		})
	}
}

func TestMetadataAsMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		meta metadata
		want map[string]string
	}{
		{
			name: "all fields populated",
			meta: metadata{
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
			meta: metadata{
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
			meta: metadata{},
			want: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.meta.AsMap())
		})
	}
}
