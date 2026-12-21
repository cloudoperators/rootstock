// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cloudoperators/rootstock/internal/metric"
)

// Rule describes a single metric extracted from a Redfish response. The value
// for each field can either be an explicit value, for setting key-value pairs
// in the resulting metric, or it can be a reference (identified by a leading ".")
// to a value in the Redfish response.
type Rule struct {
	Key    string            `yaml:"key"`
	Value  string            `yaml:"value"`
	Type   string            `yaml:"type"`
	Help   string            `yaml:"help"`
	Labels map[string]string `yaml:"labels"`
}

// Apply unmarshals the raw JSON document and uses the Rule to produce a single
// model.Metric.
func (r *Rule) Apply(raw []byte, route string, timestamp *time.Time, meta metric.Metadata) (metric.Metric, error) {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("unmarshalling raw input for rule %q: %w", r.Key, err)
	}

	const resolveErr = "failed to resolve %s rule for %q: %w"

	v, err := resolve(doc, r.Key)
	if err != nil {
		return nil, fmt.Errorf(resolveErr, "key", r.Key, err)
	}

	key := stringify(v)

	v, err = resolve(doc, r.Value)
	if err != nil {
		return nil, fmt.Errorf(resolveErr, "value", r.Key, err)
	}

	value, err := toFloat64(v)
	if err != nil {
		return nil, fmt.Errorf("failed to cast value for %q: %w", r.Key, err)
	}

	valType, err := castType(r.Type)
	if err != nil {
		return nil, fmt.Errorf(resolveErr, "type", r.Key, err)
	}

	v, err = resolve(doc, r.Help)
	if err != nil {
		return nil, fmt.Errorf(resolveErr, "help", r.Key, err)
	}

	help := stringify(v)

	labels := make(map[string]string, len(r.Labels))
	for k, selector := range r.Labels {
		v, err = resolve(doc, selector)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve label rule for %q: %w", r.Key, err)
		}

		labels[k] = stringify(v)
	}

	labels[LabelRoute] = route

	return metric.New(key, labels, value, valType, help, timestamp, meta), nil
}

// isValue reports whether the given string is a literal value rather than a
// dot-prefixed path selector.
func isValue(s string) bool {
	return !strings.HasPrefix(s, ".")
}

// validate checks that the rule can be applied: key and value must be set and
// the type must be a known metric type. It catches broken filter definitions
// at load time instead of on every scrape.
func (r *Rule) validate() error {
	if r.Key == "" {
		return errors.New("key must not be empty")
	}

	if r.Value == "" {
		return fmt.Errorf("value of rule %q must not be empty", r.Key)
	}

	if _, err := castType(r.Type); err != nil {
		return fmt.Errorf("rule %q: %w", r.Key, err)
	}

	return nil
}

// castType maps a rule's textual type to the model metric type.
func castType(t string) (metric.Type, error) {
	switch metric.Type(t) {
	case metric.Gauge:
		return metric.Gauge, nil
	case metric.Counter:
		return metric.Counter, nil
	default:
		return "", fmt.Errorf("unknown metric type %q", t)
	}
}

// resolve returns the value extracted from the doc, given the selector:
//   - if the selector starts with a dot, it walks doc following the dot-separated
//     selector and returns the node found at that path. Keys containing
//     special characters may be quoted, e.g. `."@odata.id"`.
//   - otherwise the selector is returned as value
func resolve(doc any, selector string) (any, error) {
	if isValue(selector) {
		return selector, nil
	}

	segments, err := parseSelector(selector)
	if err != nil {
		return nil, err
	}

	node := doc
	for _, key := range segments {
		obj, ok := node.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("cannot descend into key %q: node is not an object", key)
		}

		next, ok := obj[key]
		if !ok {
			return nil, fmt.Errorf("key %q not found", key)
		}

		node = next
	}

	return node, nil
}

// parseSelector splits a dot-prefixed selector into its individual keys,
// honoring double-quoted segments so keys may themselves contain dots.
func parseSelector(selector string) ([]string, error) {
	var (
		segments []string
		cur      strings.Builder
		quoted   bool
		started  bool
	)

	// Drop the leading dot so the loop sees segment separators uniformly.
	for i := 1; i < len(selector); i++ {
		c := selector[i]

		switch {
		case c == '"':
			quoted = !quoted
			started = true
		case c == '.' && !quoted:
			segments = append(segments, cur.String())
			cur.Reset()

			started = false
		default:
			_ = cur.WriteByte(c) // strings.Builder never returns an error

			started = true
		}
	}

	if quoted {
		return nil, fmt.Errorf("invalid selector %q: unterminated quote", selector)
	}

	// Append the trailing segment. started guards against a stray trailing dot.
	if started || cur.Len() > 0 {
		segments = append(segments, cur.String())
	}

	if len(segments) == 0 {
		return nil, fmt.Errorf("invalid selector %q: no keys", selector)
	}

	return segments, nil
}

// toFloat64 converts a JSON-decoded node into a float64.
func toFloat64(node any) (float64, error) {
	switch v := node.(type) {
	case float64:
		return v, nil
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, fmt.Errorf("value %q is not a number: %w", v.String(), err)
		}

		return f, nil
	case bool:
		return 0, fmt.Errorf("boolean %t is not a number", v)
	case string:
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return 0, fmt.Errorf("value %q is not a number: %w", v, err)
		}

		return f, nil
	default:
		return 0, fmt.Errorf("value of type %T cannot be converted to a number", node)
	}
}

// stringify renders a JSON-decoded node as a label string.
func stringify(node any) string {
	switch v := node.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", v)
	}
}
