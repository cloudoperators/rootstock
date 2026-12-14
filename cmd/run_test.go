// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/metric"
)

const (
	testFilterMetricsRoute = "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics"
	testFilterMainsRoute   = "/redfish/v1/PowerEquipment/RackPDUs/#/Mains/#"

	testFilterMetrics = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
`
	testFilterMains = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Mains/#:
          - key: frequency_hz
            value: .FrequencyHz.Reading
            type: gauge
`
)

// TestWatchFilters must not run in parallel: the filters package holds
// process-wide state.
func TestWatchFilters(t *testing.T) {
	tests := []struct {
		name string
		// fileContent is written to filters.yaml before the watch is registered.
		// When nil, no file is created.
		fileContent *string
		// fileUpdate, if set, is written to filters.yaml after the watch is
		// registered to exercise live reload.
		fileUpdate string
		wantErr    string
		wantRoutes []string
		wantEmpty  bool
	}{
		{
			name:      "missing file is not an error and loads no rules",
			wantEmpty: true,
		},
		{
			name:        "valid file loads the rules",
			fileContent: new(testFilterMetrics),
			wantRoutes:  []string{testFilterMetricsRoute},
		},
		{
			name:        "file change reloads the rules",
			fileContent: new(testFilterMetrics),
			fileUpdate:  testFilterMains,
			wantRoutes:  []string{testFilterMainsRoute},
		},
		{
			name:        "invalid yaml is rejected",
			fileContent: new("filters: ["),
			wantErr:     "failed to load filters file",
			wantEmpty:   true,
		},
		{
			name: "invalid rule is rejected",
			fileContent: new(`filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: nope
`),
			wantErr:   `unknown metric type "nope"`,
			wantEmpty: true,
		},
		{
			name:        "unknown protocol is rejected",
			fileContent: new("filters:\n  carrier-pigeon: {}\n"),
			wantErr:     "failed to load filters file",
			wantEmpty:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, redfish.Update([]byte("filters: {}")))

			file := filepath.Join(t.TempDir(), filtersFile)
			if tt.fileContent != nil {
				require.NoError(t, os.WriteFile(file, []byte(*tt.fileContent), 0o600))
			}

			err := watchFilters(file)

			checkErr(t, tt.wantErr, err)

			if tt.fileUpdate != "" {
				require.NoError(t, os.WriteFile(file, []byte(tt.fileUpdate), 0o600))
			}

			if tt.wantEmpty {
				assert.True(t, redfish.IsEmpty())

				return
			}

			assert.Eventually(t, func() bool {
				routes, err := redfish.GetRoutes(metric.Redfish, "Panduit")

				return err == nil && assert.ObjectsAreEqual(tt.wantRoutes, routes)
			}, 2*time.Second, 50*time.Millisecond, "filters were not loaded from %q", file)
		})
	}
}

//go:fix inline
