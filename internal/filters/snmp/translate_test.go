// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/metric"
)

type wantMetric struct {
	Key    string
	Labels map[string]string
	Value  float64
}

func TestUpdate(t *testing.T) {
	tests := []struct {
		name          string
		filterContent string
		wantErr       string
	}{
		{
			name:          "accepts empty content",
			filterContent: "",
		},
		{
			name:          "accepts remove and rename rules",
			filterContent: "remove:\n  metrics: [a]\nrename:\n  metrics:\n    a: b\n",
		},
		{
			name:          "rejects malformed yaml",
			filterContent: "remove: [",
			wantErr:       "parsing filter content error",
		},
		{
			name:          "rejects wrong field type",
			filterContent: "remove:\n  metrics: not-a-list\n",
			wantErr:       "parsing filter content error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Update([]byte(tt.filterContent))

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestApply(t *testing.T) {
	tests := []struct {
		name          string
		metrics       []metric.Metric
		filterContent string
		wantMetrics   []wantMetric
	}{
		{
			name:        "empty input yields empty output",
			wantMetrics: []wantMetric{},
		},
		{
			name: "no rules passes metrics through unchanged",
			metrics: []metric.Metric{
				newMetric("sysName", map[string]string{"sysName": "host-1"}, 1),
			},
			wantMetrics: []wantMetric{
				{Key: "sysName", Labels: map[string]string{"sysName": "host-1"}, Value: 1},
			},
		},
		{
			name: "removes whole metrics by key",
			metrics: []metric.Metric{
				newMetric("keep_me", map[string]string{}, 1),
				newMetric("drop_me", map[string]string{}, 2),
				newMetric("drop_me_too", map[string]string{}, 3),
			},
			filterContent: `
remove:
  metrics: [drop_me, drop_me_too]
`,
			wantMetrics: []wantMetric{
				{Key: "keep_me", Labels: map[string]string{}, Value: 1},
			},
		},
		{
			name: "removes labels scoped to a metric key",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"drop": "x", "keep": "y"}, 1),
				newMetric("metric_b", map[string]string{"drop": "z"}, 2),
			},
			filterContent: `
remove:
  labels:
    metric_a: [drop]
`,
			wantMetrics: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"keep": "y"}, Value: 1},
				{Key: "metric_b", Labels: map[string]string{"drop": "z"}, Value: 2},
			},
		},
		{
			name: "removes labels globally via all",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"gone": "1", "stay": "a"}, 1),
				newMetric("metric_b", map[string]string{"gone": "2", "stay": "b"}, 2),
			},
			filterContent: `
remove:
  labels:
    all: [gone]
`,
			wantMetrics: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"stay": "a"}, Value: 1},
				{Key: "metric_b", Labels: map[string]string{"stay": "b"}, Value: 2},
			},
		},
		{
			name: "renames metric key",
			metrics: []metric.Metric{
				newMetric("old_name", map[string]string{}, 7),
			},
			filterContent: `
rename:
  metrics:
    old_name: new_name
`,
			wantMetrics: []wantMetric{
				{Key: "new_name", Labels: map[string]string{}, Value: 7},
			},
		},
		{
			name: "renames labels globally via all",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"old": "v"}, 1),
			},
			filterContent: `
rename:
  labels:
    all:
      old: new
`,
			wantMetrics: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"new": "v"}, Value: 1},
			},
		},
		{
			name: "label rename scoped to the original metric key",
			metrics: []metric.Metric{
				newMetric("old_metric", map[string]string{"old_label": "v"}, 1),
			},
			filterContent: `
rename:
  metrics:
    old_metric: new_metric
  labels:
    old_metric:
      old_label: new_label
`,
			wantMetrics: []wantMetric{
				{Key: "new_metric", Labels: map[string]string{"new_label": "v"}, Value: 1},
			},
		},
		{
			name: "remove runs before rename for labels",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"temp": "1", "rename_me": "2"}, 1),
			},
			filterContent: `
remove:
  labels:
    metric_a: [temp]
rename:
  labels:
    metric_a:
      rename_me: renamed
`,
			wantMetrics: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"renamed": "2"}, Value: 1},
			},
		},
		{
			name: "identity label rename leaves label untouched",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"same": "v"}, 1),
			},
			filterContent: `
rename:
  labels:
    all:
      same: same
`,
			wantMetrics: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"same": "v"}, Value: 1},
			},
		},
		{
			name: "combines global and scoped rules from a full definition",
			metrics: []metric.Metric{
				newMetric("pduMonPduNumber", map[string]string{"pduOutRS": "1"}, 1),
				newMetric("pdu_identifier", map[string]string{}, 2),
				newMetric("breaker_circuit_id", map[string]string{
					"pduP2BrCktMonPduNumber":   "pdu-1",
					"pduP2BrCktMonBrCctNumber": "brk-2",
					"breaker_circuit_id":       "drop-me",
					"pduOutRS":                 "drop-me-too",
				}, 3),
				newMetric("pdu3PhkWhAgg", map[string]string{
					"pduOutPduNumber": "pdu-9",
					"pduOutNumber":    "out-4",
				}, 4),
			},
			filterContent: `
remove:
  metrics:
    - pduMonPduNumber
    - pdu_identifier
  labels:
    all:
      - pduOutRS
    breaker_circuit_id:
      - breaker_circuit_id
rename:
  metrics:
    breaker_circuit_id: pdu_breaker_info
    pdu3PhkWhAgg: pdu_energy_kwh_total
  labels:
    all:
      pduOutPduNumber: pdu
      pduOutNumber: outlet
    breaker_circuit_id:
      pduP2BrCktMonPduNumber: pdu
      pduP2BrCktMonBrCctNumber: breaker
`,
			wantMetrics: []wantMetric{
				{Key: "pdu_breaker_info", Labels: map[string]string{"pdu": "pdu-1", "breaker": "brk-2"}, Value: 3},
				{Key: "pdu_energy_kwh_total", Labels: map[string]string{"pdu": "pdu-9", "outlet": "out-4"}, Value: 4},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, Update([]byte(tt.filterContent)))

			got := Apply(tt.metrics)

			require.Len(t, got, len(tt.wantMetrics))

			for i, want := range tt.wantMetrics {
				read := got[i].Read()
				assert.Equal(t, want.Key, read.Key)
				assert.Equal(t, want.Labels, read.Labels)
				assert.InDelta(t, want.Value, read.Value, 0)
			}
		})
	}
}

func TestApplyLeavesInputUntouched(t *testing.T) {
	tests := []struct {
		name          string
		metric        metric.Metric
		filterContent string
		wantMetric    wantMetric
	}{
		{
			name:   "removed and renamed labels stay on the input metric",
			metric: newMetric("old_name", map[string]string{"drop": "x", "old": "v"}, 1),
			filterContent: `
remove:
  labels:
    all: [drop]
rename:
  metrics:
    old_name: new_name
  labels:
    all:
      old: new
`,
			wantMetric: wantMetric{Key: "old_name", Labels: map[string]string{"drop": "x", "old": "v"}, Value: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, Update([]byte(tt.filterContent)))

			Apply([]metric.Metric{tt.metric})

			read := tt.metric.Read()
			assert.Equal(t, tt.wantMetric.Key, read.Key)
			assert.Equal(t, tt.wantMetric.Labels, read.Labels)
			assert.InDelta(t, tt.wantMetric.Value, read.Value, 0)
		})
	}
}

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		name          string
		filterContent string
		wantEmpty     bool
	}{
		{
			name:      "empty content is empty",
			wantEmpty: true,
		},
		{
			name:          "empty sections are empty",
			filterContent: "remove: {}\nrename: {}\n",
			wantEmpty:     true,
		},
		{
			name:          "remove metrics makes it non-empty",
			filterContent: "remove:\n  metrics: [drop_me]\n",
		},
		{
			name:          "remove labels makes it non-empty",
			filterContent: "remove:\n  labels:\n    all: [gone]\n",
		},
		{
			name:          "rename metrics makes it non-empty",
			filterContent: "rename:\n  metrics:\n    old: new\n",
		},
		{
			name:          "rename labels makes it non-empty",
			filterContent: "rename:\n  labels:\n    all:\n      old: new\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, Update([]byte(tt.filterContent)))

			assert.Equal(t, tt.wantEmpty, IsEmpty())
		})
	}
}

func newMetric(key string, labels map[string]string, value float64) metric.Metric {
	return metric.New(key, labels, value, metric.Gauge, "", nil, nil)
}
