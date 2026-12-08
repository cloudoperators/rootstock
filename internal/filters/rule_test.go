// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package filters

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/metric"
)

//nolint:maintidx // large table-driven test; the low maintainability index is inherent to the fixture-heavy table.
func TestRuleApply(t *testing.T) {
	t.Parallel()

	const rawDoc = `{
		"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
		"Id": "Metrics",
		"Name": "PDU Metrics",
		"PowerWatts": {
			"Reading": 42.5,
			"PowerFactor": 0.98
		},
		"EnergykWh": {
			"Reading": 1234
		},
		"Status": {
			"Health": "OK",
			"State": "Enabled"
		},
		"StringValue": "17.5",
		"BoolValue": true,
		"NullValue": null
	}`

	// fixedTime is a deterministic timestamp used to exercise the timestamp
	// input: Apply must pass it straight through to the resulting metric.
	fixedTime := time.Date(2024, time.January, 2, 3, 4, 5, 0, time.UTC)

	// meta is a metadata document whose labels Apply must merge into the metric.
	meta, err := metric.NewMeta(
		[]byte(`{
			"EquipmentType": "RackPDU",
			"Name": "pdu-1",
			"Manufacturer": "PANDUIT"
		}`),
		"10.0.0.1",
		metric.Redfish,
	)
	require.NoError(t, err)

	// metaLabels holds the labels meta contributes, for building expectations.
	metaLabels := map[string]string{
		"deviceIP":     "10.0.0.1",
		"protocol":     "redfish",
		"eqType":       "RackPDU",
		"deviceName":   "pdu-1",
		"manufacturer": "PANDUIT",
	}

	// input groups the arguments passed to Rule.Apply for a single test case.
	type input struct {
		raw       string
		route     string
		timestamp *time.Time
		meta      metric.Metadata
	}

	tests := []struct {
		name    string
		rule    Rule
		input   input
		want    metric.ReadMetric
		wantErr string
	}{
		{
			name: "resolves selectors for key, value, help and labels",
			rule: Rule{
				Key:   ".Id",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
				Help:  ".Name",
				Labels: map[string]string{
					"uri":    `."@odata.id"`,
					"health": ".Status.Health",
				},
			},
			input: input{raw: rawDoc},
			want: metric.ReadMetric{
				Key:   "Metrics",
				Value: 42.5,
				Type:  metric.Gauge,
				Help:  "PDU Metrics",
				Labels: map[string]string{
					"uri":    "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
					"health": "OK",
				},
			},
		},
		{
			name: "treats non-dot fields as literal values",
			rule: Rule{
				Key:   "power_watts",
				Value: "1",
				Type:  "counter",
				Help:  "literal help text",
				Labels: map[string]string{
					"kind":   "static",
					"origin": ".Status.State",
				},
			},
			input: input{raw: rawDoc},
			want: metric.ReadMetric{
				Key:   "power_watts",
				Value: 1,
				Type:  metric.Counter,
				Help:  "literal help text",
				Labels: map[string]string{
					"kind":   "static",
					"origin": "Enabled",
				},
			},
		},
		{
			name: "casts a string value selector to a number",
			rule: Rule{
				Key:    "string_metric",
				Value:  ".StringValue",
				Type:   "gauge",
				Help:   "help",
				Labels: map[string]string{},
			},
			input: input{raw: rawDoc},
			want: metric.ReadMetric{
				Key:    "string_metric",
				Value:  17.5,
				Type:   metric.Gauge,
				Help:   "help",
				Labels: map[string]string{},
			},
		},
		{
			name: "stringifies float64, bool and nil label selectors",
			rule: Rule{
				Key:   "mixed_labels",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
				Help:  "help",
				Labels: map[string]string{
					"power_factor": ".PowerWatts.PowerFactor", // float64
					"energy":       ".EnergykWh.Reading",      // float64 (integer-valued)
					"enabled":      ".BoolValue",              // bool
					"missing":      ".NullValue",              // nil
				},
			},
			input: input{raw: rawDoc},
			want: metric.ReadMetric{
				Key:   "mixed_labels",
				Value: 42.5,
				Type:  metric.Gauge,
				Help:  "help",
				Labels: map[string]string{
					"power_factor": "0.98",
					"energy":       "1234",
					"enabled":      "true",
					"missing":      "",
				},
			},
		},
		{
			name: "passes an explicit timestamp through unchanged",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
			},
			input: input{raw: rawDoc, timestamp: &fixedTime},
			want: metric.ReadMetric{
				Key:       "power_watts",
				Value:     42.5,
				Type:      metric.Gauge,
				Labels:    map[string]string{},
				Timestamp: fixedTime,
			},
		},
		{
			name: "merges metadata labels into the metric",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
			},
			input: input{raw: rawDoc, meta: meta},
			want: metric.ReadMetric{
				Key:    "power_watts",
				Value:  42.5,
				Type:   metric.Gauge,
				Labels: metaLabels,
			},
		},
		{
			name: "merges metadata labels alongside rule labels",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
				Labels: map[string]string{
					"health": ".Status.Health",
				},
			},
			input: input{raw: rawDoc, timestamp: &fixedTime, meta: meta},
			want: metric.ReadMetric{
				Key:   "power_watts",
				Value: 42.5,
				Type:  metric.Gauge,
				Labels: map[string]string{
					"health":       "OK",
					"deviceIP":     "10.0.0.1",
					"protocol":     "redfish",
					"eqType":       "RackPDU",
					"deviceName":   "pdu-1",
					"manufacturer": "PANDUIT",
				},
				Timestamp: fixedTime,
			},
		},
		{
			name: "returns error on invalid json",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
			},
			input:   input{raw: `{"not valid`},
			wantErr: "unmarshalling raw input",
		},
		{
			name: "returns error when key selector is missing",
			rule: Rule{
				Key:   ".DoesNotExist",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to resolve key rule",
		},
		{
			name: "returns error when value selector is missing",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.DoesNotExist",
				Type:  "gauge",
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to resolve value rule",
		},
		{
			name: "returns error when value cannot be cast to a number",
			rule: Rule{
				Key:   "bool_metric",
				Value: ".BoolValue",
				Type:  "gauge",
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to cast value",
		},
		{
			name: "returns error when literal value is not numeric",
			rule: Rule{
				Key:   "literal_metric",
				Value: "not-a-number",
				Type:  "gauge",
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to cast value",
		},
		{
			name: "returns error for unknown metric type",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "histogram",
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to resolve type rule",
		},
		{
			name: "returns error when help selector is missing",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
				Help:  ".DoesNotExist",
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to resolve help rule",
		},
		{
			name: "returns error when label selector is missing",
			rule: Rule{
				Key:   "power_watts",
				Value: ".PowerWatts.Reading",
				Type:  "gauge",
				Labels: map[string]string{
					"health": ".DoesNotExist",
				},
			},
			input:   input{raw: rawDoc},
			wantErr: "failed to resolve label rule",
		},
		{
			name: "returns error for malformed selector",
			rule: Rule{
				Key:   "power_watts",
				Value: `."unterminated`,
				Type:  "gauge",
			},
			input:   input{raw: rawDoc},
			wantErr: "unterminated quote",
		},
		{
			name: "returns error for selector with no keys",
			rule: Rule{
				Key:   "power_watts",
				Value: ".",
				Type:  "gauge",
			},
			input:   input{raw: rawDoc},
			wantErr: "no keys",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start := time.Now().In(time.UTC)

			got, err := tt.rule.Apply([]byte(tt.input.raw), tt.input.route, tt.input.timestamp, tt.input.meta)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, got)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, got)

			gotMetric := got.Read()

			if tt.input.timestamp != nil {
				// An explicit timestamp must be passed through unchanged.
				assert.Equal(t, *tt.input.timestamp, gotMetric.Timestamp)
			} else {
				// Apply stamps time.Now() when no timestamp is provided; assert it
				// falls within the test window rather than matching an exact value.
				assert.False(t, gotMetric.Timestamp.Before(start))
				assert.False(t, gotMetric.Timestamp.After(time.Now().In(time.UTC)))
			}

			// Compare the remaining fields independently of the timestamp,
			// which is asserted above.
			want := tt.want
			want.Timestamp = time.Time{}
			// Apply injects the route as a label; mirror that in the expectation.
			if want.Labels == nil {
				want.Labels = map[string]string{}
			}

			want.Labels[LabelRoute] = tt.input.route
			gotMetric.Timestamp = time.Time{}
			assert.Equal(t, want, gotMetric)
		})
	}
}

// TestStringify covers every node type stringify handles. The [json.Number] case
// is not reachable through Apply (encoding/json decodes numbers into float64),
// so it is exercised here directly.
func TestStringify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		node any
		want string
	}{
		{name: "string", node: "hello", want: "hello"},
		{name: "float64 with fraction", node: float64(42.5), want: "42.5"},
		{name: "float64 integer-valued", node: float64(1234), want: "1234"},
		{name: "json.Number", node: json.Number("17.5"), want: "17.5"},
		{name: "bool true", node: true, want: "true"},
		{name: "bool false", node: false, want: "false"},
		{name: "nil", node: nil, want: ""},
		{name: "fallback for unsupported type", node: []any{1, 2}, want: "[1 2]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, stringify(tt.node))
		})
	}
}

// TestToFloat64 covers every node type toFloat64 handles. The [json.Number] case
// is not reachable through Apply (encoding/json decodes numbers into float64),
// so it is exercised here directly.
func TestToFloat64(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		node    any
		want    float64
		wantErr string
	}{
		{name: "float64", node: float64(42.5), want: 42.5},
		{name: "json.Number", node: json.Number("17.5"), want: 17.5},
		{name: "json.Number not a number", node: json.Number("abc"), wantErr: "is not a number"},
		{name: "string", node: "3.14", want: 3.14},
		{name: "string not a number", node: "not-a-number", wantErr: "is not a number"},
		{name: "bool is rejected", node: true, wantErr: "boolean true is not a number"},
		{name: "unsupported type is rejected", node: []any{1, 2}, wantErr: "cannot be converted to a number"},
		{name: "nil is rejected", node: nil, wantErr: "cannot be converted to a number"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := toFloat64(tt.node)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.InDelta(t, tt.want, got, 1e-9)
		})
	}
}
