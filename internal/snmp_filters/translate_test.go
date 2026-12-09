// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp_filters

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/metric"
)

// wantMetric is the expected key/labels/value of a translated metric.
type wantMetric struct {
	Key    string
	Labels map[string]string
	Value  float64
}

// newMetric builds a metric.Metric for test input.
func newMetric(key string, labels map[string]string, value float64) metric.Metric {
	return metric.New(key, labels, value, metric.Gauge, "", nil, nil)
}

func TestTranslate(t *testing.T) {
	tests := []struct {
		name    string
		metrics []metric.Metric
		cfg     rulesConfig
		want    []wantMetric
	}{
		{
			name:    "empty input yields empty output",
			metrics: nil,
			cfg:     rulesConfig{},
			want:    []wantMetric{},
		},
		{
			name: "no rules passes metrics through unchanged",
			metrics: []metric.Metric{
				newMetric("sysName", map[string]string{"sysName": "host-1"}, 1),
			},
			cfg: rulesConfig{},
			want: []wantMetric{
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
			cfg: rulesConfig{
				Remove: removeConfig{Metrics: []string{"drop_me", "drop_me_too"}},
			},
			want: []wantMetric{
				{Key: "keep_me", Labels: map[string]string{}, Value: 1},
			},
		},
		{
			name: "removes labels scoped to a metric key",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"drop": "x", "keep": "y"}, 1),
				newMetric("metric_b", map[string]string{"drop": "z"}, 2),
			},
			cfg: rulesConfig{
				Remove: removeConfig{Labels: map[string][]string{"metric_a": {"drop"}}},
			},
			want: []wantMetric{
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
			cfg: rulesConfig{
				Remove: removeConfig{Labels: map[string][]string{allKey: {"gone"}}},
			},
			want: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"stay": "a"}, Value: 1},
				{Key: "metric_b", Labels: map[string]string{"stay": "b"}, Value: 2},
			},
		},
		{
			name: "renames metric key",
			metrics: []metric.Metric{
				newMetric("old_name", map[string]string{}, 7),
			},
			cfg: rulesConfig{
				Rename: renameConfig{Metrics: map[string]string{"old_name": "new_name"}},
			},
			want: []wantMetric{
				{Key: "new_name", Labels: map[string]string{}, Value: 7},
			},
		},
		{
			name: "renames labels globally via all",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"old": "v"}, 1),
			},
			cfg: rulesConfig{
				Rename: renameConfig{Labels: map[string]map[string]string{allKey: {"old": "new"}}},
			},
			want: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"new": "v"}, Value: 1},
			},
		},
		{
			name: "label rename scoped to the original metric key",
			metrics: []metric.Metric{
				newMetric("old_metric", map[string]string{"old_label": "v"}, 1),
			},
			cfg: rulesConfig{
				Rename: renameConfig{
					Metrics: map[string]string{"old_metric": "new_metric"},
					Labels:  map[string]map[string]string{"old_metric": {"old_label": "new_label"}},
				},
			},
			want: []wantMetric{
				{Key: "new_metric", Labels: map[string]string{"new_label": "v"}, Value: 1},
			},
		},
		{
			name: "remove runs before rename for labels",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"temp": "1", "rename_me": "2"}, 1),
			},
			cfg: rulesConfig{
				Remove: removeConfig{Labels: map[string][]string{"metric_a": {"temp"}}},
				Rename: renameConfig{Labels: map[string]map[string]string{"metric_a": {"rename_me": "renamed"}}},
			},
			want: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"renamed": "2"}, Value: 1},
			},
		},
		{
			name: "identity label rename leaves label untouched",
			metrics: []metric.Metric{
				newMetric("metric_a", map[string]string{"same": "v"}, 1),
			},
			cfg: rulesConfig{
				Rename: renameConfig{Labels: map[string]map[string]string{allKey: {"same": "same"}}},
			},
			want: []wantMetric{
				{Key: "metric_a", Labels: map[string]string{"same": "v"}, Value: 1},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := yaml.Marshal(tt.cfg)
			require.NoError(t, err)
			require.NoError(t, Update(raw))

			got := Apply(tt.metrics)

			require.Len(t, got, len(tt.want))

			for i := range tt.want {
				read := got[i].Read()
				assert.Equal(t, tt.want[i].Key, read.Key)
				assert.Equal(t, tt.want[i].Labels, read.Labels)
				assert.InDelta(t, tt.want[i].Value, read.Value, 0)
			}
		})
	}
}

// TestTranslateWithFixtureConfig verifies that Apply performs the
// transformations described by an example translation layer definition.
func TestTranslateWithFixtureConfig(t *testing.T) {
	const translateConfig = `
remove:
  # Drop these metrics entirely, by their (pre-rename) key.
  metrics:
    - pduMonPduNumber
    - pdu_identifier

  # Drop these labels. A label under ` + "`all`" + ` is removed from every metric; a
  # label under a metric key is removed only from that metric.
  labels:
    all:
      - pduOutRS
    breaker_circuit_id:
      - breaker_circuit_id
    pduName:
      - pduName

rename:
  # Rename metric keys: old -> new. Applied last.
  metrics:
    breaker_circuit_id: pdu_breaker_info
    pdu3PhkWhAgg: pdu_energy_kwh_total

  # Rename label keys: old -> new. ` + "`all`" + ` applies to every metric; a metric key
  # scopes the rename to that metric. Applied before metric-key renames, so the
  # scoping key below is the ORIGINAL metric key.
  labels:
    all:
      pduOutPduNumber: pdu
      pduOutNumber: outlet
    breaker_circuit_id:
      pduP2BrCktMonPduNumber: pdu
      pduP2BrCktMonBrCctNumber: breaker
      pduP2BrCktMonBrCctPhases: phases
      pduP2BrCktMonBrCctBreakerOutletMap: outlet_map
`

	require.NoError(t, Update([]byte(translateConfig)))

	in := []metric.Metric{
		// Dropped entirely by remove.metrics.
		newMetric("pduMonPduNumber", map[string]string{"pduOutRS": "1"}, 1),
		newMetric("pdu_identifier", map[string]string{}, 2),
		// Labels removed (global pduOutRS + scoped breaker_circuit_id), labels
		// renamed by the scoped rules, then the key renamed last.
		newMetric("breaker_circuit_id", map[string]string{
			"pduP2BrCktMonPduNumber":   "pdu-1",
			"pduP2BrCktMonBrCctNumber": "brk-2",
			"breaker_circuit_id":       "drop-me",
			"pduOutRS":                 "drop-me-too",
		}, 3),
		// Global label renames applied, then key renamed.
		newMetric("pdu3PhkWhAgg", map[string]string{
			"pduOutPduNumber": "pdu-9",
			"pduOutNumber":    "out-4",
		}, 4),
	}

	want := []wantMetric{
		{
			Key: "pdu_breaker_info",
			Labels: map[string]string{
				"pdu":     "pdu-1",
				"breaker": "brk-2",
			},
			Value: 3,
		},
		{
			Key: "pdu_energy_kwh_total",
			Labels: map[string]string{
				"pdu":    "pdu-9",
				"outlet": "out-4",
			},
			Value: 4,
		},
	}

	got := Apply(in)

	require.Len(t, got, len(want))

	for i := range want {
		read := got[i].Read()
		assert.Equal(t, want[i].Key, read.Key)
		assert.Equal(t, want[i].Labels, read.Labels)
		assert.InDelta(t, want[i].Value, read.Value, 0)
	}
}

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		cfg  rulesConfig
		want bool
	}{
		{
			name: "zero config is empty",
			cfg:  rulesConfig{},
			want: true,
		},
		{
			name: "remove metrics makes it non-empty",
			cfg:  rulesConfig{Remove: removeConfig{Metrics: []string{"drop_me"}}},
			want: false,
		},
		{
			name: "remove labels makes it non-empty",
			cfg:  rulesConfig{Remove: removeConfig{Labels: map[string][]string{allKey: {"gone"}}}},
			want: false,
		},
		{
			name: "rename metrics makes it non-empty",
			cfg:  rulesConfig{Rename: renameConfig{Metrics: map[string]string{"old": "new"}}},
			want: false,
		},
		{
			name: "rename labels makes it non-empty",
			cfg:  rulesConfig{Rename: renameConfig{Labels: map[string]map[string]string{allKey: {"old": "new"}}}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := yaml.Marshal(tt.cfg)
			require.NoError(t, err)
			require.NoError(t, Update(raw))

			assert.Equal(t, tt.want, IsEmpty())
		})
	}
}
