// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package explore_snmp

import (
	"fmt"
	"maps"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"gopkg.in/yaml.v3"
)

// allKey is the reserved key under remove.labels / rename.labels whose rules apply to every metric, regardless of its key.
const allKey = "all"

// metric is a single parsed sample from the snmp_exporter output.
type metric struct {
	Key    string
	Labels map[string]string
	Value  float64
	Help   string
	// Type
	Timestamp time.Time

	desc *prometheus.Desc
}

// Rule is the YAML-defined translation layer applied to parsed metrics.
type Rule struct {
	Remove RemoveConfig `yaml:"remove"`
	Rename RenameConfig `yaml:"rename"`
}

// NewRule unmarshals a translation layer YAML definition into a Rule. It
// returns nil when the content cannot be parsed.
func NewRule(filter []byte) *Rule {
	var r Rule
	if err := yaml.Unmarshal(filter, &r); err != nil {
		return nil
	}

	return &r
}

// RemoveConfig lists the metrics and labels to drop.
type RemoveConfig struct {
	// Metrics are dropped entirely, matched on their pre-rename key.
	Metrics []string `yaml:"metrics"`
	// Labels maps a metric key (or the reserved "all") to the labels to drop.
	Labels map[string][]string `yaml:"labels"`
}

// RenameConfig maps old names to new names for metric keys and label keys.
type RenameConfig struct {
	// Metrics renames metric keys: old -> new.
	Metrics map[string]string `yaml:"metrics"`
	// Labels maps a metric key (or the reserved "all") to its label renames (old -> new).
	Labels map[string]map[string]string `yaml:"labels"`
}

// LoadTranslateConfig reads and parses a translation layer YAML file.
func LoadTranslateConfig(path string) (Rule, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Rule{}, fmt.Errorf("reading %q: %w", path, err)
	}

	var cfg Rule
	if err := yaml.Unmarshal(content, &cfg); err != nil {
		return Rule{}, fmt.Errorf("parsing translate config %q: %w", path, err)
	}

	return cfg, nil
}

// Translate applies the configuration to the given metrics and returns a new slice containing the surviving, translated metrics.
func (r *Rule) Apply(metrics []metric) []metric {
	removeMetrics := sliceToSet(r.Remove.Metrics)

	result := make([]metric, 0, len(metrics))

	for _, m := range metrics {
		if _, drop := removeMetrics[m.Key]; drop {
			continue
		}

		labels := maps.Clone(m.Labels)
		if labels == nil {
			labels = make(map[string]string)
		}

		removeLabels(labels, r.Remove.Labels, m.Key)

		key := renameKey(m.Key, r.Rename.Metrics)

		renameLabels(labels, r.Rename.Labels, key)

		out := metric{
			Key:       key,
			Labels:    labels,
			Value:     m.Value,
			Help:      m.Help,
			Timestamp: m.Timestamp,
		}
		out.desc = prometheus.NewDesc(out.Key, out.Help, nil, out.Labels)

		result = append(result, out)
	}

	return result
}

// removeLabels drops the labels configured globally (under allKey) and for the metric's key.
func removeLabels(labels map[string]string, cfg map[string][]string, key string) {
	for _, name := range cfg[allKey] {
		delete(labels, name)
	}

	for _, name := range cfg[key] {
		delete(labels, name)
	}
}

// renameKey returns the renamed metric key, or the original when no rename is configured
func renameKey(key string, renames map[string]string) string {
	if newKey, ok := renames[key]; ok {
		return newKey
	}

	return key
}

// renameLabels renames label keys configured globally (under allKey) and for the metric's key. The metric key passed here is the post-rename key.
func renameLabels(labels map[string]string, cfg map[string]map[string]string, key string) {
	applyLabelRenames(labels, cfg[allKey])
	applyLabelRenames(labels, cfg[key])
}

// applyLabelRenames moves each present old label to its new name. When the new name already exists it is overwritten by the renamed value.
func applyLabelRenames(labels, renames map[string]string) {
	for oldName, newName := range renames {
		if oldName == newName {
			continue
		}

		if v, ok := labels[oldName]; ok {
			delete(labels, oldName)
			labels[newName] = v
		}
	}
}

// sliceToSet builds a lookup set from a slice.
func sliceToSet(items []string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}

	return set
}
