// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/filters/snmp"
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

// TestWatchFiltersRedfish must not run in parallel: the redfish filters package
// holds process-wide state.
func TestWatchFiltersRedfish(t *testing.T) {
	tests := []struct {
		name string
		// fileContent is written to filters_redfish.yaml before the watch is registered.
		// When nil, no file is created.
		fileContent *string
		// fileUpdate, if set, is written to filters_redfish.yaml after the
		// watch is registered to exercise live reload.
		fileUpdate string
		wantErr    string
		wantRoutes []string
		wantEmpty  bool
		// wantWarnCalled reports whether the warnEmpty callback must have been
		// invoked by the initial (synchronous) load.
		wantWarnCalled bool
	}{
		{
			name:      "missing file is not an error and loads no rules",
			wantEmpty: true,
		},
		{
			name:           "valid file loads the rules",
			fileContent:    new(testFilterMetrics),
			wantRoutes:     []string{testFilterMetricsRoute},
			wantWarnCalled: true,
		},
		{
			name:           "file change reloads the rules",
			fileContent:    new(testFilterMetrics),
			fileUpdate:     testFilterMains,
			wantRoutes:     []string{testFilterMainsRoute},
			wantWarnCalled: true,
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

			file := filepath.Join(t.TempDir(), filtersRedfishFile)
			if tt.fileContent != nil {
				require.NoError(t, os.WriteFile(file, []byte(*tt.fileContent), 0o600))
			}

			var warnCalled atomic.Bool

			err := watchFilters(file, redfish.Update, func(f string) {
				assert.Equal(t, file, f)
				warnCalled.Store(true)
			})

			checkErr(t, tt.wantErr, err)
			assert.Equal(t, tt.wantWarnCalled, warnCalled.Load())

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

const (
	testSnmpRenameA = `rename:
  metrics:
    pdu3PhkWhAgg: pdu_energy_kwh_total
`
	testSnmpRenameB = `rename:
  metrics:
    pdu3PhkWhAgg: pdu_energy_total
`
	testSnmpKey = "pdu3PhkWhAgg"
)

// TestWatchFiltersSnmp must not run in parallel: the snmp filters package
// holds process-wide state.
func TestWatchFiltersSnmp(t *testing.T) {
	tests := []struct {
		name string
		// fileContent is written to filters_snmp.yaml before the watch is
		// registered. When nil, no file is created.
		fileContent *string
		// fileUpdate, if set, is written to filters_snmp.yaml after the watch
		// is registered to exercise live reload.
		fileUpdate string
		wantErr    string
		// wantKey is the key testSnmpKey must be translated to by snmp.Apply.
		wantKey   string
		wantEmpty bool
		// wantWarnCalled reports whether the warnEmpty callback must have been
		// invoked by the initial (synchronous) load.
		wantWarnCalled bool
	}{
		{
			name:      "missing file is not an error and loads no rules",
			wantEmpty: true,
		},
		{
			name:           "empty document (chart default) loads no rules",
			fileContent:    new("{}\n"),
			wantEmpty:      true,
			wantWarnCalled: true,
		},
		{
			name:           "valid file loads the rules",
			fileContent:    new(testSnmpRenameA),
			wantKey:        "pdu_energy_kwh_total",
			wantWarnCalled: true,
		},
		{
			name:           "file change reloads the rules",
			fileContent:    new(testSnmpRenameA),
			fileUpdate:     testSnmpRenameB,
			wantKey:        "pdu_energy_total",
			wantWarnCalled: true,
		},
		{
			// Guards against rendering the SNMP layer with the redfish-style
			// "filters" wrapper: the document is flat, so wrapped rules are ignored.
			name:           "rules wrapped under a filters key are ignored",
			fileContent:    new("filters:\n  " + testSnmpRenameA),
			wantEmpty:      true,
			wantWarnCalled: true,
		},
		{
			name:        "invalid yaml is rejected",
			fileContent: new("rename: ["),
			wantErr:     "failed to load filters file",
			wantEmpty:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, snmp.Update([]byte("{}")))

			file := filepath.Join(t.TempDir(), filtersSnmpFile)
			if tt.fileContent != nil {
				require.NoError(t, os.WriteFile(file, []byte(*tt.fileContent), 0o600))
			}

			var warnCalled atomic.Bool

			err := watchFilters(file, snmp.Update, func(f string) {
				assert.Equal(t, file, f)
				warnCalled.Store(true)
			})

			checkErr(t, tt.wantErr, err)
			assert.Equal(t, tt.wantWarnCalled, warnCalled.Load())

			if tt.fileUpdate != "" {
				require.NoError(t, os.WriteFile(file, []byte(tt.fileUpdate), 0o600))
			}

			if tt.wantEmpty {
				assert.True(t, snmp.IsEmpty())

				return
			}

			assert.Eventually(t, func() bool {
				got := snmp.Apply([]metric.Metric{
					metric.New(testSnmpKey, map[string]string{}, 1, metric.Gauge, "", nil, nil),
				})

				return len(got) == 1 && got[0].Read().Key == tt.wantKey
			}, 2*time.Second, 50*time.Millisecond, "snmp filters were not loaded from %q", file)
		})
	}
}
