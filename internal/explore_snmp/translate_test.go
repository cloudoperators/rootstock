// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package explore_snmp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/metric"
)

func TestRuleApply(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	type sample struct {
		key    string
		labels map[string]string
	}

	tests := []struct {
		name  string
		rule  Rule
		input []sample
		want  []sample
	}{
		{
			name:  "empty rule returns equivalent metrics",
			rule:  Rule{},
			input: []sample{{key: "power", labels: map[string]string{"id": "1"}}},
			want:  []sample{{key: "power", labels: map[string]string{"id": "1"}}},
		},
		{
			name: "drops metrics listed in remove.metrics",
			rule: Rule{Remove: RemoveConfig{Metrics: []string{"drop_me"}}},
			input: []sample{
				{key: "drop_me", labels: map[string]string{}},
				{key: "keep_me", labels: map[string]string{}},
			},
			want: []sample{{key: "keep_me", labels: map[string]string{}}},
		},
		{
			name: "removes global and per-metric labels",
			rule: Rule{Remove: RemoveConfig{Labels: map[string][]string{
				allKey:  {"ifIndex"},
				"power": {"rack"},
			}}},
			input: []sample{
				{key: "power", labels: map[string]string{"id": "1", "ifIndex": "3", "rack": "A3"}},
				{key: "other", labels: map[string]string{"ifIndex": "3", "rack": "A3"}},
			},
			want: []sample{
				{key: "power", labels: map[string]string{"id": "1"}},
				{key: "other", labels: map[string]string{"rack": "A3"}},
			},
		},
		{
			name: "renames the metric key",
			rule: Rule{Rename: RenameConfig{Metrics: map[string]string{"power": "pdu_power_watts"}}},
			input: []sample{
				{key: "power", labels: map[string]string{"id": "1"}},
			},
			want: []sample{{key: "pdu_power_watts", labels: map[string]string{"id": "1"}}},
		},
		{
			name: "label renames match on the original metric key",
			rule: Rule{Rename: RenameConfig{
				Metrics: map[string]string{"power": "pdu_power_watts"},
				Labels: map[string]map[string]string{
					allKey:            {"id": "pdu_id"},
					"power":           {"rack": "rack_name"},
					"pdu_power_watts": {"rack": "ignored"},
				},
			}},
			input: []sample{
				{key: "power", labels: map[string]string{"id": "1", "rack": "A3"}},
			},
			want: []sample{{key: "pdu_power_watts", labels: map[string]string{"pdu_id": "1", "rack_name": "A3"}}},
		},
		{
			name: "label removals match on the original metric key",
			rule: Rule{
				Remove: RemoveConfig{Labels: map[string][]string{"power": {"rack"}}},
				Rename: RenameConfig{Metrics: map[string]string{"power": "pdu_power_watts"}},
			},
			input: []sample{
				{key: "power", labels: map[string]string{"id": "1", "rack": "A3"}},
			},
			want: []sample{{key: "pdu_power_watts", labels: map[string]string{"id": "1"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in := make([]metric.Metric, 0, len(tt.input))
			before := make([]metric.ReadMetric, 0, len(tt.input))

			for _, s := range tt.input {
				m := metric.New(s.key, s.labels, 1.5, metric.Gauge, "help", &fixedTime, nil)
				in = append(in, m)
				before = append(before, m.Read())
			}

			got := tt.rule.Apply(in)
			require.Len(t, got, len(tt.want))

			for i, w := range tt.want {
				read := got[i].Read()
				assert.Equal(t, w.key, read.Key)
				assert.Equal(t, w.labels, read.Labels)
				assert.InDelta(t, 1.5, read.Value, 0)
				assert.Equal(t, metric.Gauge, read.Type)
				assert.Equal(t, "help", read.Help)
				assert.Equal(t, fixedTime, read.Timestamp)

				_, err := got[i].PrometheusMetric()
				require.NoError(t, err)
			}

			// The input metrics must not be modified by Apply.
			for i, m := range in {
				assert.Equal(t, before[i], m.Read())
			}
		})
	}
}
