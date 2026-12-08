// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors

package filters

import (
	"maps"

	"github.com/cloudoperators/rootstock/internal/metric"
)

const (
	metricsRoute  = "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics"
	mainsRoute    = "/redfish/v1/PowerEquipment/RackPDUs/#/Mains/#"
	branchesRoute = "/redfish/v1/PowerEquipment/RackPDUs/#/Branches/#"
)

// exampleFilterContent is the example filter definition used across the tests.
const exampleFilterContent = `common:
  labels:
    commonIDs: &commonIDs
      uri: ."@odata.id"
      id: .Id

filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
            help: "Total PDU power consumption in watts"
            labels:
              <<: *commonIDs

          - key: apparent_power_va
            value: .PowerWatts.ApparentVA
            type: gauge
            help: "Total PDU apparent power in volt-amperes"
            labels:
              <<: *commonIDs

          - key: reactive_power_var
            value: .PowerWatts.ReactiveVAR
            type: gauge
            help: "Total PDU reactive power in volt-amperes reactive"
            labels:
              <<: *commonIDs

          - key: power_factor
            value: .PowerWatts.PowerFactor
            type: gauge
            help: "PDU power factor"
            labels:
              <<: *commonIDs

          - key: energy_kwh
            value: .EnergykWh.Reading
            type: counter
            help: "Total PDU energy consumption in kilowatt-hours"
            labels:
              <<: *commonIDs

        /redfish/v1/PowerEquipment/RackPDUs/#/Mains/#:
          - key: frequency_hz
            value: .FrequencyHz.Reading
            type: gauge
            help: "Mains input frequency in hertz"
            labels:
              <<: *commonIDs
              health: .Status.Health
          # TODO: poly-phase voltage, current, power (array structure, next PR)

        /redfish/v1/PowerEquipment/RackPDUs/#/Branches/#:
          - key: current_amps
            value: .CurrentAmps.Reading
            type: gauge
            help: "Branch circuit current in amperes"
            labels:
              <<: *commonIDs
              health: .Status.Health
              state: .Status.State

          - key: voltage
            value: .PolyPhaseVoltage.Line1ToNeutral.Reading
            type: gauge
            help: "Branch circuit voltage in volts"
            labels:
              <<: *commonIDs

          - key: power_watts
            value: .PolyPhasePowerWatts.Line1ToNeutral.Reading
            type: gauge
            help: "Branch circuit power consumption in watts"
            labels:
              <<: *commonIDs

          - key: energy_kwh
            value: .EnergykWh.Reading
            type: counter
            help: "Branch circuit energy consumption in kilowatt-hours"
            labels:
              <<: *commonIDs
`

// filterContentMultiManuf defines two manufacturers under the redfish protocol.
const filterContentMultiManuf = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
    Raritan:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: energy_kwh
            value: .EnergykWh.Reading
            type: counter
`

// filterContentA and filterContentB are two distinct filter definitions used to
// exercise reloading: Update(A) followed by Update(B) must fully replace A's
// content with B's.
const filterContentA = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
`

const filterContentB = `filters:
  snmp:
    APC:
      metadata: /snmp
      rules:
        /snmp/power:
          - key: load_watts
            value: .1.3.6.1.4.1.318
            type: gauge
          - key: energy_kwh
            value: .1.3.6.1.4.1.319
            type: counter
`

// filterContentDuplicateRule has two rules with the same (key, labels)
// combination within a single route, which validateFilters rejects.
const filterContentDuplicateRule = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
`

// filterContentUnknownProtocol declares a protocol that is not one of the known
// protocols, which buildFilterFile rejects.
const filterContentUnknownProtocol = `filters:
  bogus:
    Panduit:
      metadata: /bogus
      rules:
        /bogus/metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
`

// rulesByID keys the given rules by their id, mirroring how Update stores rules
// within a route. It panics on a duplicate id so test data stays unambiguous.
func rulesByID(rules ...Rule) map[metric.ID]Rule {
	out := make(map[metric.ID]Rule, len(rules))
	for _, rule := range rules {
		rid := metric.GetID(rule.Key, rule.Labels)
		if _, ok := out[rid]; ok {
			panic("duplicate rule id in test data: " + string(rid))
		}

		out[rid] = rule
	}

	return out
}

// wantMultiManuf is the fully-resolved filterConfig expected after parsing
// filterContentMultiManuf, including the origin labels injected by Update.
var wantMultiManuf = filterFile[Rules]{Filters: filters[Rules]{
	metric.Redfish: {
		"Panduit": manufactorerFilters[Rules]{
			Metadata: "/redfish/v1/PowerEquipment/RackPDUs/#",
			Rules: Rules{
				metricsRoute: rulesByID(
					Rule{
						Key:   "power_watts",
						Value: ".PowerWatts.Reading",
						Type:  "gauge",
						Labels: map[string]string{
							LabelProtocol:     string(metric.Redfish),
							LabelManufacturer: "Panduit",
							LabelRoute:        metricsRoute,
						},
					},
				),
			},
		},
		"Raritan": manufactorerFilters[Rules]{
			Metadata: "/redfish/v1/PowerEquipment/RackPDUs/#",
			Rules: Rules{
				metricsRoute: rulesByID(
					Rule{
						Key:   "energy_kwh",
						Value: ".EnergykWh.Reading",
						Type:  "counter",
						Labels: map[string]string{
							LabelProtocol:     string(metric.Redfish),
							LabelManufacturer: "Raritan",
							LabelRoute:        metricsRoute,
						},
					},
				),
			},
		},
	},
}}

// wantFilterA and wantFilterB are the fully-resolved filterConfig values
// expected after parsing filterContentA and filterContentB respectively.
var wantFilterA = filterFile[Rules]{Filters: filters[Rules]{
	metric.Redfish: {
		"Panduit": manufactorerFilters[Rules]{
			Metadata: "/redfish/v1/PowerEquipment/RackPDUs/#",
			Rules: Rules{
				metricsRoute: rulesByID(
					Rule{
						Key:   "power_watts",
						Value: ".PowerWatts.Reading",
						Type:  "gauge",
						Labels: map[string]string{
							LabelProtocol:     string(metric.Redfish),
							LabelManufacturer: "Panduit",
							LabelRoute:        metricsRoute,
						},
					},
				),
			},
		},
	},
}}

var wantFilterB = filterFile[Rules]{Filters: filters[Rules]{
	metric.SNMP: {
		"APC": manufactorerFilters[Rules]{
			Metadata: "/snmp",
			Rules: Rules{
				"/snmp/power": rulesByID(
					Rule{
						Key:   "load_watts",
						Value: ".1.3.6.1.4.1.318",
						Type:  "gauge",
						Labels: map[string]string{
							LabelProtocol:     string(metric.SNMP),
							LabelManufacturer: "APC",
							LabelRoute:        "/snmp/power",
						},
					},
					Rule{
						Key:   "energy_kwh",
						Value: ".1.3.6.1.4.1.319",
						Type:  "counter",
						Labels: map[string]string{
							LabelProtocol:     string(metric.SNMP),
							LabelManufacturer: "APC",
							LabelRoute:        "/snmp/power",
						},
					},
				),
			},
		},
	},
}}

// exampleRuleLabels builds the resolved label set that Update attaches to a rule
// in the example filter for the given route. It merges the common ID labels
// (resolved from the YAML alias), the origin labels injected by Update, and any
// extra per-rule labels.
func exampleRuleLabels(route string, extra map[string]string) map[string]string {
	labels := map[string]string{
		"uri":             `."@odata.id"`,
		"id":              ".Id",
		LabelProtocol:     string(metric.Redfish),
		LabelManufacturer: "Panduit",
		LabelRoute:        route,
	}
	maps.Copy(labels, extra)

	return labels
}

// wantExampleRedfishPanduitRules is the fully-resolved set of rules returned by
// GetRules(Redfish, "Panduit") for exampleFilterContent, keyed by route and id.
var wantExampleRedfishPanduitRules = Rules{
	metricsRoute: rulesByID(
		Rule{
			Key:    "power_watts",
			Value:  ".PowerWatts.Reading",
			Type:   "gauge",
			Help:   "Total PDU power consumption in watts",
			Labels: exampleRuleLabels(metricsRoute, nil),
		},
		Rule{
			Key:    "apparent_power_va",
			Value:  ".PowerWatts.ApparentVA",
			Type:   "gauge",
			Help:   "Total PDU apparent power in volt-amperes",
			Labels: exampleRuleLabels(metricsRoute, nil),
		},
		Rule{
			Key:    "reactive_power_var",
			Value:  ".PowerWatts.ReactiveVAR",
			Type:   "gauge",
			Help:   "Total PDU reactive power in volt-amperes reactive",
			Labels: exampleRuleLabels(metricsRoute, nil),
		},
		Rule{
			Key:    "power_factor",
			Value:  ".PowerWatts.PowerFactor",
			Type:   "gauge",
			Help:   "PDU power factor",
			Labels: exampleRuleLabels(metricsRoute, nil),
		},
		Rule{
			Key:    "energy_kwh",
			Value:  ".EnergykWh.Reading",
			Type:   "counter",
			Help:   "Total PDU energy consumption in kilowatt-hours",
			Labels: exampleRuleLabels(metricsRoute, nil),
		},
	),
	mainsRoute: rulesByID(
		Rule{
			Key:    "frequency_hz",
			Value:  ".FrequencyHz.Reading",
			Type:   "gauge",
			Help:   "Mains input frequency in hertz",
			Labels: exampleRuleLabels(mainsRoute, map[string]string{"health": ".Status.Health"}),
		},
	),
	branchesRoute: rulesByID(
		Rule{
			Key:   "current_amps",
			Value: ".CurrentAmps.Reading",
			Type:  "gauge",
			Help:  "Branch circuit current in amperes",
			Labels: exampleRuleLabels(branchesRoute, map[string]string{
				"health": ".Status.Health",
				"state":  ".Status.State",
			}),
		},
		Rule{
			Key:    "voltage",
			Value:  ".PolyPhaseVoltage.Line1ToNeutral.Reading",
			Type:   "gauge",
			Help:   "Branch circuit voltage in volts",
			Labels: exampleRuleLabels(branchesRoute, nil),
		},
		Rule{
			Key:    "power_watts",
			Value:  ".PolyPhasePowerWatts.Line1ToNeutral.Reading",
			Type:   "gauge",
			Help:   "Branch circuit power consumption in watts",
			Labels: exampleRuleLabels(branchesRoute, nil),
		},
		Rule{
			Key:    "energy_kwh",
			Value:  ".EnergykWh.Reading",
			Type:   "counter",
			Help:   "Branch circuit energy consumption in kilowatt-hours",
			Labels: exampleRuleLabels(branchesRoute, nil),
		},
	),
}
