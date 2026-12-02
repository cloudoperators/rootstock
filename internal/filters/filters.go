// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package filters

import (
	"fmt"
	"maps"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/metric"
)

var (
	lock         sync.RWMutex
	filterConfig filterFile[rules]
)

const (
	// Label names injected into every rule by Update to identify the rule's
	// origin within the filter definition.
	LabelProtocol     = "protocol"
	LabelManufacturer = "manufacturer"
	LabelRoute        = "route"
)

// Update parses the given filter definition content and updates the
// package-local filter representation. It injects the origin labels (protocol,
// manufacturer, route) into every rule and validates that the combination of
// (key, labels) is unique within each route before publishing. It must be
// called at least once before any of the Get* accessors are used, and may be
// called again at runtime to reload the filters.
func Update(filterContent []byte) error {
	var raw filterFile[rulesRaw]

	if err := yaml.Unmarshal(filterContent, &raw); err != nil {
		return fmt.Errorf("parsing filter content error: %w", err)
	}

	injectOriginLabels(raw)

	parsed, err := buildFilterFile(raw)
	if err != nil {
		return err
	}

	lock.Lock()
	filterConfig = parsed
	lock.Unlock()

	return nil
}

// buildFilterFile converts the raw, label-injected filter definition into the
// metricID representation. It returns an error when the definition references an
// unknown protocol, or when two rules within the same route share the same id
// (i.e. the same (key, labels) combination).
func buildFilterFile(raw filterFile[rulesRaw]) (filterFile[rules], error) {
	res := filterFile[rules]{Filters: make(filters[rules], len(raw.Filters))}

	for protocol, manufacturers := range raw.Filters {
		if !metric.ValidProtocol(protocol) {
			return filterFile[rules]{}, fmt.Errorf("unknown protocol %q", protocol)
		}

		resManuf := make(map[string]manufactorerFilters[rules], len(manufacturers))

		for manufacturer, mf := range manufacturers {
			outRules := make(rules, len(mf.Rules))

			for route, rs := range mf.Rules {
				routeRules := make(map[metric.ID]Rule, len(rs))

				for _, rule := range rs {
					rid := metric.GetID(rule.Key, rule.Labels)
					if _, ok := routeRules[rid]; ok {
						return filterFile[rules]{}, fmt.Errorf(
							"duplicate rule id %q within protocol %q manufacturer %q route %q",
							rid, protocol, manufacturer, route,
						)
					}

					routeRules[rid] = rule
				}

				outRules[route] = routeRules
			}

			resManuf[manufacturer] = manufactorerFilters[rules]{Metadata: mf.Metadata, Rules: outRules}
		}

		res.Filters[protocol] = resManuf
	}

	return res, nil
}

func IsEmpty() bool {
	lock.RLock()
	defer lock.RUnlock()

	for _, manufacturers := range filterConfig.Filters {
		for _, mf := range manufacturers {
			for _, rules := range mf.Rules {
				if len(rules) > 0 {
					return false
				}
			}
		}
	}

	return true
}

func GetMetaRoute(protocol metric.Protocol, manufacturer string) (string, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return "", err
	}

	return m.Metadata, nil
}

// GetRules returns the rules for the given protocol and manufacturer, keyed by
// route URI and then by rule id.
//
//nolint:revive // rules is intentionally package-internal; there are no external callers that need the concrete type.
func GetRules(protocol metric.Protocol, manufacturer string) (rules, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return nil, err
	}

	res := make(rules, len(m.Rules))
	for route, rules := range m.Rules {
		res[route] = maps.Clone(rules)
	}

	return res, nil
}

func GetRuleByNameLabel(protocol metric.Protocol, manufacturer, name string, labels map[string]string) (Rule, error) {
	return GetRule(protocol, manufacturer, metric.GetID(name, labels))
}

// GetRule returns the first rule whose key matches rule for the given protocol
// and manufacturer, searching across all routes.
func GetRule(protocol metric.Protocol, manufacturer string, id metric.ID) (Rule, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return Rule{}, err
	}

	for _, rules := range m.Rules {
		r, ok := rules[id]
		if ok {
			return r, nil
		}
	}

	return Rule{}, fmt.Errorf("unknown rule %q for protocol %q manufacturer %q", id, protocol, manufacturer)
}

// filterFile is the in-memory representation of the metrics filter config. Its
// rules are keyed by an id derived from each rule's (key, labels) combination.
type filterFile[r rulesRaw | rules] struct {
	Filters filters[r] `yaml:"filters"`
}

// filters are sorted by protocol (snmp or redfish) and manufacturer
type filters[r rulesRaw | rules] map[metric.Protocol]map[string]manufactorerFilters[r]

type manufactorerFilters[r rulesRaw | rules] struct {
	Metadata string `yaml:"metadata"`
	Rules    r      `yaml:"rules"`
}

// rulesRaw are sorted by redfish route and
// the list of rules (where the metricID can be derived from the rule key and labels)
type rulesRaw map[string][]Rule

// rules are sorted by redfish route and the unique metricID
type rules map[string]map[metric.ID]Rule

// injectOriginLabels adds the protocol, manufacturer and route labels to every
// rule so that metrics produced from different origins remain distinguishable.
// Each rule receives its own fresh label map so that labels shared via YAML
// anchors/aliases are never mutated across rules.
func injectOriginLabels(file filterFile[rulesRaw]) {
	for protocol, manufacturers := range file.Filters {
		for manufacturer, mf := range manufacturers {
			for route, rules := range mf.Rules {
				for i := range rules {
					labels := make(map[string]string, len(rules[i].Labels)+3)
					maps.Copy(labels, rules[i].Labels)

					labels[LabelProtocol] = string(protocol)
					labels[LabelManufacturer] = manufacturer
					labels[LabelRoute] = route

					rules[i].Labels = labels
				}
			}
		}
	}
}

// GetRoutes returns the route URIs defined for the given protocol and
// manufacturer.
func GetRoutes(protocol metric.Protocol, manufacturer string) ([]string, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return nil, err
	}

	routes := make([]string, 0, len(m.Rules))
	for route := range m.Rules {
		routes = append(routes, route)
	}

	return routes, nil
}

// lookup resolves the manufacturer definition for the given protocol and
// manufacturer, returning a descriptive error when either is unknown.
func lookup(protocol metric.Protocol, manufacturer string) (manufactorerFilters[rules], error) {
	lock.RLock()
	defer lock.RUnlock()

	manufacturers, ok := filterConfig.Filters[protocol]
	if !ok {
		return manufactorerFilters[rules]{}, fmt.Errorf("unknown protocol %q", protocol)
	}

	m, ok := manufacturers[manufacturer]
	if !ok {
		return manufactorerFilters[rules]{},
			fmt.Errorf("unknown manufacturer %q for protocol %q", manufacturer, protocol)
	}

	return m, nil
}
