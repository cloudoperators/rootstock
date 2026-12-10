// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"sort"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/metric"
)

func TestUpdate(t *testing.T) {
	tests := []struct {
		name          string
		filterContent []string
		wantErr       string
		want          []filterFile[Rules]
		// wantFull asserts filterConfig deep-equals the corresponding want
		// entry after each Update. When false, only the presence of each want
		// entry's protocol/manufacturer keys is checked (used for the large
		// example file whose full content is impractical to inline).
		wantFull bool
	}{
		{
			name:          "parses the example filter.yaml",
			filterContent: []string{exampleFilterContent},
			want:          []filterFile[Rules]{{Filters: filters[Rules]{metric.Redfish: {"Panduit": {}}}}},
		},
		{
			name:          "parses multiple manufacturers",
			filterContent: []string{filterContentMultiManuf},
			want:          []filterFile[Rules]{wantMultiManuf},
			wantFull:      true,
		},
		{
			name:          "reloads filters replacing previous content",
			filterContent: []string{filterContentA, filterContentB},
			want:          []filterFile[Rules]{wantFilterA, wantFilterB},
			wantFull:      true,
		},
		{
			name:          "returns error on invalid yaml",
			filterContent: []string{"filters: [this is not valid"},
			wantErr:       "parsing filter content error",
		},
		{
			name:          "returns error when validateFilters fails",
			filterContent: []string{filterContentDuplicateRule},
			wantErr:       "duplicate rule",
		},
		{
			name:          "returns error on unknown protocol",
			filterContent: []string{filterContentUnknownProtocol},
			wantErr:       "unknown protocol",
		},
		{
			name: "returns error on invalid rule",
			filterContent: []string{`filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: nope
`},
			wantErr: `unknown metric type "nope"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i, content := range tt.filterContent {
				err := Update([]byte(content))

				if tt.wantErr != "" {
					require.Error(t, err)
					assert.Contains(t, err.Error(), tt.wantErr)

					return
				}

				require.NoError(t, err)

				if tt.wantFull {
					assert.Equal(t, tt.want[i], filterConfig)

					continue
				}

				for wantProtocol, wantManufacturers := range tt.want[i].Filters {
					manufacturers, ok := filterConfig.Filters[wantProtocol]
					require.True(t, ok, "expected protocol %q to be parsed", wantProtocol)

					for wantManuf := range wantManufacturers {
						_, ok = manufacturers[wantManuf]
						assert.True(t, ok, "expected manufacturer %q to be parsed", wantManuf)
					}
				}
			}
		})
	}
}

func TestGetRoutes(t *testing.T) {
	// filter content for all cases in this test
	require.NoError(t, Update([]byte(exampleFilterContent)))

	tests := []struct {
		name         string
		protocol     metric.Protocol
		manufacturer string
		wantRoutes   []string
		wantErr      string
	}{
		{
			name:         "returns all routes for redfish/Panduit",
			protocol:     metric.Redfish,
			manufacturer: "Panduit",
			wantRoutes: []string{
				"/redfish/v1/PowerEquipment/RackPDUs/#/Branches/#",
				"/redfish/v1/PowerEquipment/RackPDUs/#/Mains/#",
				"/redfish/v1/PowerEquipment/RackPDUs/#/Metrics",
			},
		},
		{
			name:         "returns error for protocol without filters",
			protocol:     metric.SNMP,
			manufacturer: "Panduit",
			wantErr:      "unknown protocol",
		},
		{
			name:         "returns error for invalid protocol",
			protocol:     "bogus",
			manufacturer: "Panduit",
			wantErr:      "unknown protocol",
		},
		{
			name:         "returns error for unknown manufacturer",
			protocol:     metric.Redfish,
			manufacturer: "Unknown",
			wantErr:      "unknown manufacturer",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			routes, err := GetRoutes(tt.protocol, tt.manufacturer)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)
			sort.Strings(routes)
			assert.Equal(t, tt.wantRoutes, routes)
		})
	}
}

func TestGetRules(t *testing.T) {
	// filter content for all cases in this test
	require.NoError(t, Update([]byte(exampleFilterContent)))

	tests := []struct {
		name         string
		protocol     metric.Protocol
		manufacturer string
		want         Rules
		wantErr      string
	}{
		{
			name:         "returns rules keyed by route for redfish/Panduit",
			protocol:     metric.Redfish,
			manufacturer: "Panduit",
			want:         wantExampleRedfishPanduitRules,
		},
		{
			name:         "returns error for protocol without filters",
			protocol:     metric.SNMP,
			manufacturer: "Panduit",
			wantErr:      "unknown protocol",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules, err := GetRules(tt.protocol, tt.manufacturer)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, rules)
		})
	}
}

func TestGetRule(t *testing.T) {
	require.NoError(t, Update([]byte(exampleFilterContent)))

	tests := []struct {
		name         string
		protocol     metric.Protocol
		manufacturer string
		route        string
		ruleID       metric.ID
		want         Rule
		wantErr      string
	}{
		{
			name:         "returns matching rule by key",
			protocol:     metric.Redfish,
			manufacturer: "Panduit",
			route:        metricsRoute,
			want: Rule{
				Key:    "power_factor",
				Value:  ".PowerWatts.PowerFactor",
				Type:   "gauge",
				Help:   "PDU power factor",
				Labels: exampleRuleLabels(metricsRoute, nil),
			},
		},
		{
			name:         "resolves YAML alias labels",
			protocol:     metric.Redfish,
			manufacturer: "Panduit",
			route:        mainsRoute,
			want: Rule{
				Key:    "frequency_hz",
				Value:  ".FrequencyHz.Reading",
				Type:   "gauge",
				Help:   "Mains input frequency in hertz",
				Labels: exampleRuleLabels(mainsRoute, map[string]string{"health": ".Status.Health"}),
			},
		},
		{
			name:         "returns error for unknown route",
			protocol:     metric.Redfish,
			manufacturer: "Panduit",
			route:        "does_not_exist",
			wantErr:      "route \"does_not_exist\" not found",
		},
		{
			name:         "returns error for unknown manufacturer",
			protocol:     metric.Redfish,
			manufacturer: "Unknown",
			route:        metricsRoute,
			wantErr:      "unknown manufacturer",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules, err := GetRulesByRoute(tt.protocol, tt.manufacturer, tt.route)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)

			id := metric.GetID(tt.want.Key, tt.want.Labels)
			rule, ok := rules[id]
			require.True(t, ok, "expected rule %q to be present", id)
			assert.Equal(t, tt.want, rule)
		})
	}
}

func TestBuildFilterFile(t *testing.T) {
	t.Parallel()

	const (
		route     = "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics"
		metaRoute = "/redfish/v1/PowerEquipment/RackPDUs/#"
	)

	// rule returns a valid gauge rule for key with the given labels.
	rule := func(key string, labels map[string]string) Rule {
		return Rule{Key: key, Value: ".PowerWatts.Reading", Type: "gauge", Labels: labels}
	}
	ids := map[string]string{"id": ".Id"}

	// redfish wraps the given manufacturer definition into a redfish filter file.
	redfish := func(mf manufactorerFilters[rulesRaw]) filterFile[rulesRaw] {
		return filterFile[rulesRaw]{Filters: filters[rulesRaw]{metric.Redfish: {"Panduit": mf}}}
	}

	tests := []struct {
		name    string
		raw     filterFile[rulesRaw]
		wantErr string
	}{
		{
			name: "unique (key, labels) within a route passes",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				rule("power_watts", ids),
				rule("energy_kwh", ids),
			}}}),
		},
		{
			name: "same key with different labels within a route passes",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				rule("power_watts", map[string]string{"line": "L1"}),
				rule("power_watts", map[string]string{"line": "L2"}),
			}}}),
		},
		{
			name: "same (key, labels) across different routes passes",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{
				route:        {rule("power_watts", ids)},
				route + "/2": {rule("power_watts", ids)},
			}}),
		},
		{
			name: "counter type passes",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				{Key: "energy_kwh", Value: ".EnergykWh.Reading", Type: "counter"},
			}}}),
		},
		{
			name: "manufacturer without rules passes",
			raw:  redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute}),
		},
		{
			name: "duplicate (key, labels) within a route fails",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				rule("power_watts", ids),
				rule("power_watts", ids),
			}}}),
			wantErr: "duplicate rule",
		},
		{
			name: "unknown protocol fails",
			raw: filterFile[rulesRaw]{Filters: filters[rulesRaw]{"bogus": {
				"Panduit": {Metadata: metaRoute, Rules: rulesRaw{route: {rule("power_watts", ids)}}},
			}}},
			wantErr: "unknown protocol",
		},
		{
			name: "manufacturer without metadata route passes",
			raw:  redfish(manufactorerFilters[rulesRaw]{Rules: rulesRaw{route: {rule("power_watts", ids)}}}),
		},
		{
			name: "unknown metric type fails",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				{Key: "power_watts", Value: ".PowerWatts.Reading", Type: "nope"},
			}}}),
			wantErr: `rule "power_watts": unknown metric type "nope"`,
		},
		{
			name: "missing metric type fails",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				{Key: "power_watts", Value: ".PowerWatts.Reading"},
			}}}),
			wantErr: `unknown metric type ""`,
		},
		{
			name: "empty key fails",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				{Value: ".PowerWatts.Reading", Type: "gauge"},
			}}}),
			wantErr: "key must not be empty",
		},
		{
			name: "empty value fails",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				{Key: "power_watts", Type: "gauge"},
			}}}),
			wantErr: `value of rule "power_watts" must not be empty`,
		},
		{
			name: "invalid rule error names its origin",
			raw: redfish(manufactorerFilters[rulesRaw]{Metadata: metaRoute, Rules: rulesRaw{route: {
				{Key: "power_watts", Type: "gauge"},
			}}}),
			wantErr: `invalid rule within protocol "redfish" manufacturer "Panduit" route "` + route + `"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildFilterFile(tt.raw)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		name          string
		filterContent []byte
		wantEmpty     bool
	}{
		{
			name:          "empty content is empty",
			filterContent: []byte(""),
			wantEmpty:     true,
		},
		{
			name:          "populated filter.yaml is not empty",
			filterContent: []byte(exampleFilterContent),
			wantEmpty:     false,
		},
		{
			name:          "filters present but without rules is empty",
			filterContent: []byte("filters:\n  redfish:\n    Panduit:\n      metadata: /x\n      rules: {}\n"),
			wantEmpty:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, Update(tt.filterContent))
			assert.Equal(t, tt.wantEmpty, IsEmpty())
		})
	}
}

// TestConcurrentAccess exercises simultaneous Update writes and Get* reads so
// the race detector can confirm filterConfig access is properly synchronized.
func TestConcurrentAccess(t *testing.T) {
	content := []byte(exampleFilterContent)
	require.NoError(t, Update(content))

	const goroutines = 16

	var wg sync.WaitGroup

	wg.Add(goroutines * 2)

	for range goroutines {
		// Writers continuously reload the config.
		go func() {
			defer wg.Done()

			for range 100 {
				_ = Update(content)
			}
		}()

		// Readers continuously hit every accessor.
		go func() {
			defer wg.Done()

			for range 100 {
				_, _ = GetRoutes(metric.Redfish, "Panduit")
				_, _ = GetRules(metric.Redfish, "Panduit")
				_, _ = GetRulesByRoute(metric.Redfish, "Panduit", metricsRoute)
			}
		}()
	}

	wg.Wait()
}
