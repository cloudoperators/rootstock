// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package filters

import (
	"fmt"
	"maps"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/model"
)

var (
	lock         sync.RWMutex
	filterConfig filterFile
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
	var raw rawFilterFile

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

// ID uniquely identifies a Rule within a route. It is derived from the rule's
// key and its full (origin-label-injected) label set.
type ID string

// RuleID builds the id for a rule from its key and labels.
func RuleID(key string, labels map[string]string) ID {
	return ID(fmt.Sprintf("%s-%+v", key, labels))
}

// buildFilterFile converts the raw, label-injected filter definition into the
// id-keyed representation. It returns an error when the definition references an
// unknown protocol, or when two rules within the same route share the same id
// (i.e. the same (key, labels) combination).
func buildFilterFile(raw rawFilterFile) (filterFile, error) {
	out := filterFile{Filters: make(filters, len(raw.Filters))}

	for protocol, manufacturers := range raw.Filters {
		if !protocol.Valid() {
			return filterFile{}, fmt.Errorf("unknown protocol %q", protocol)
		}

		outManufacturers := make(map[string]manufacturerFilters, len(manufacturers))

		for manufacturer, mf := range manufacturers {
			outRules := make(map[string]map[ID]Rule, len(mf.Rules))

			for route, rules := range mf.Rules {
				routeRules := make(map[ID]Rule, len(rules))

				for _, rule := range rules {
					rid := RuleID(rule.Key, rule.Labels)
					if _, ok := routeRules[rid]; ok {
						return filterFile{}, fmt.Errorf(
							"duplicate rule (key, labels) combination %q within protocol %q manufacturer %q route %q",
							rid, protocol, manufacturer, route,
						)
					}

					routeRules[rid] = rule
				}

				outRules[route] = routeRules
			}

			outManufacturers[manufacturer] = manufacturerFilters{Metadata: mf.Metadata, Rules: outRules}
		}

		out.Filters[protocol] = outManufacturers
	}

	return out, nil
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

func GetMetaRoute(protocol model.Protocol, manufacturer string) (string, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return "", err
	}

	return m.Metadata, nil
}

// GetRules returns the rules for the given protocol and manufacturer, keyed by
// route URI and then by rule id.
func GetRules(protocol model.Protocol, manufacturer string) (map[string]map[ID]Rule, error) {
	m, err := lookup(protocol, manufacturer)
	if err != nil {
		return nil, err
	}

	res := make(map[string]map[ID]Rule, len(m.Rules))
	for route, rules := range m.Rules {
		res[route] = maps.Clone(rules)
	}

	return res, nil
}

func GetRuleByNameLabel(protocol model.Protocol, manufacturer, name string, labels map[string]string) (Rule, error) {
	return GetRule(protocol, manufacturer, RuleID(name, labels))
}

// GetRule returns the first rule whose key matches rule for the given protocol
// and manufacturer, searching across all routes.
func GetRule(protocol model.Protocol, manufacturer string, id ID) (Rule, error) {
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
type filterFile struct {
	Filters filters
}

type filters map[model.Protocol]map[string]manufacturerFilters

type manufacturerFilters struct {
	Metadata string
	Rules    map[string]map[ID]Rule
}

// rawFilterFile mirrors filterFile but keeps rules as ordered YAML sequences, as
// they appear on disk. Update parses into this shape first, injects the origin
// labels, then converts the rule lists into id-keyed maps.
type rawFilterFile struct {
	Filters rawFilters `yaml:"filters"`
}

type rawFilters map[model.Protocol]map[string]rawManufacturerFilters

type rawManufacturerFilters struct {
	Metadata string            `yaml:"metadata"`
	Rules    map[string][]Rule `yaml:"rules"`
}

// injectOriginLabels adds the protocol, manufacturer and route labels to every
// rule so that metrics produced from different origins remain distinguishable.
// Each rule receives its own fresh label map so that labels shared via YAML
// anchors/aliases are never mutated across rules.
func injectOriginLabels(file rawFilterFile) {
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
func GetRoutes(protocol model.Protocol, manufacturer string) ([]string, error) {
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
func lookup(protocol model.Protocol, manufacturer string) (manufacturerFilters, error) {
	lock.RLock()
	defer lock.RUnlock()

	manufacturers, ok := filterConfig.Filters[protocol]
	if !ok {
		return manufacturerFilters{}, fmt.Errorf("unknown protocol %q", protocol)
	}

	m, ok := manufacturers[manufacturer]
	if !ok {
		return manufacturerFilters{}, fmt.Errorf("unknown manufacturer %q for protocol %q", manufacturer, protocol)
	}

	return m, nil
}
