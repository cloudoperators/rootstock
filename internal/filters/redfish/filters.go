// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"fmt"
	"maps"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/metric"
)

var (
	lock         sync.RWMutex
	filterConfig filterFile[Rules]
)

// Origin labels injected into every rule by Update.
const (
	LabelProtocol     = "protocol"
	LabelManufacturer = "manufacturer"
	LabelRoute        = "route"
)

// Update parses, validates and publishes a filter definition. Call it before any Get*; safe to call again to reload.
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

// IsEmpty reports whether no rule is defined for any protocol or manufacturer.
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

// GetMetaRoute returns the route serving the device metadata document.
func GetMetaRoute(protocol metric.Protocol, manufacturer string) (string, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return "", err
	}

	return m.Metadata, nil
}

// GetRules returns a copy of the rules keyed by route, then by rule ID.
func GetRules(protocol metric.Protocol, manufacturer string) (Rules, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return nil, err
	}

	res := make(Rules, len(m.Rules))
	for route, rules := range m.Rules {
		res[route] = maps.Clone(rules)
	}

	return res, nil
}

// GetRulesByRoute returns the rules of a single route keyed by rule ID.
func GetRulesByRoute(protocol metric.Protocol, manufacturer, route string) (map[metric.ID]Rule, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return nil, err
	}

	rules, ok := m.Rules[route]
	if !ok {
		return nil, fmt.Errorf("route %q not found in filters", route)
	}

	return rules, nil
}

// GetRoutes returns the routes defined for the protocol and manufacturer.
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

type filterFile[r rulesRaw | Rules] struct {
	Filters filters[r] `yaml:"filters"`
}

// filters are keyed by protocol, then by manufacturer.
type filters[r rulesRaw | Rules] map[metric.Protocol]map[string]manufacturerFilters[r]

type manufacturerFilters[r rulesRaw | Rules] struct {
	Metadata string `yaml:"metadata"`
	Rules    r      `yaml:"rules"`
}

// rulesRaw is the YAML form: rules listed per route.
type rulesRaw map[string][]Rule

// Rules are keyed by route, then by rule ID.
type Rules map[string]map[metric.ID]Rule

// buildFilterFile rejects unknown protocols, invalid rules and duplicate rule IDs within a route.
func buildFilterFile(raw filterFile[rulesRaw]) (filterFile[Rules], error) {
	res := filterFile[Rules]{Filters: make(filters[Rules], len(raw.Filters))}

	for protocol, manufacturers := range raw.Filters {
		if !metric.ValidProtocol(protocol) {
			return filterFile[Rules]{}, fmt.Errorf("unknown protocol %q", protocol)
		}

		resManuf := make(map[string]manufacturerFilters[Rules], len(manufacturers))

		for manufacturer, mf := range manufacturers {
			outRules := make(Rules, len(mf.Rules))

			for route, rs := range mf.Rules {
				routeRules := make(map[metric.ID]Rule, len(rs))

				for _, rule := range rs {
					if err := rule.validate(); err != nil {
						return filterFile[Rules]{}, fmt.Errorf(
							"invalid rule within protocol %q manufacturer %q route %q: %w",
							protocol, manufacturer, route, err,
						)
					}

					rid := metric.GetID(rule.Key, rule.Labels)
					if _, ok := routeRules[rid]; ok {
						return filterFile[Rules]{}, fmt.Errorf(
							"duplicate rule id %q within protocol %q manufacturer %q route %q",
							rid, protocol, manufacturer, route,
						)
					}

					routeRules[rid] = rule
				}

				outRules[route] = routeRules
			}

			resManuf[manufacturer] = manufacturerFilters[Rules]{Metadata: mf.Metadata, Rules: outRules}
		}

		res.Filters[protocol] = resManuf
	}

	return res, nil
}

// injectOriginLabels keeps metrics from different origins distinguishable. Each rule gets
// a fresh label map because YAML aliases share maps across rules.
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

func lookup(protocol metric.Protocol, manufacturer string) (manufacturerFilters[Rules], error) {
	lock.RLock()
	defer lock.RUnlock()

	manufacturers, ok := filterConfig.Filters[protocol]
	if !ok {
		return manufacturerFilters[Rules]{}, fmt.Errorf("unknown protocol %q", protocol)
	}

	m, ok := manufacturers[manufacturer]
	if !ok {
		return manufacturerFilters[Rules]{},
			fmt.Errorf("unknown manufacturer %q for protocol %q", manufacturer, protocol)
	}

	return m, nil
}
