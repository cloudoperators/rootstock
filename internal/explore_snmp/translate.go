// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package explore_snmp

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/metric"
)

// allKey is the reserved key under remove.labels / rename.labels whose rules apply
// to every metric, regardless of its key.
const allKey = "all"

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
	// Labels maps a metric key (or the reserved "all") to the labels to drop,
	// matched on the pre-rename key.
	Labels map[string][]string `yaml:"labels"`
}

// RenameConfig maps old names to new names for metric keys and label keys.
type RenameConfig struct {
	// Metrics renames metric keys: old -> new.
	Metrics map[string]string `yaml:"metrics"`
	// Labels maps a metric key (or the reserved "all") to its label renames
	// (old -> new), matched on the pre-rename key.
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

// Apply applies the rules to the metrics. The input metrics are not modified;
// a translated copy of each retained metric is returned.
func (r *Rule) Apply(metrics []metric.Metric) []metric.Metric {
	removeMetrics := sliceToSet(r.Remove.Metrics)

	result := make([]metric.Metric, 0, len(metrics))

	for _, m := range metrics {
		src := m.Read()
		if _, drop := removeMetrics[src.Key]; drop {
			continue
		}

		// All rules match on the original key, so the key is renamed last.
		r.removeLabels(&src)
		r.renameLabels(&src)
		r.renameKey(&src)

		result = append(result,
			metric.New(src.Key, src.Labels, src.Value, src.Type, src.Help, &src.Timestamp, nil),
		)
	}

	return result
}

// removeLabels drops the labels configured globally (under allKey) and for src's key.
func (r *Rule) removeLabels(src *metric.ReadMetric) {
	for _, name := range r.Remove.Labels[allKey] {
		delete(src.Labels, name)
	}

	for _, name := range r.Remove.Labels[src.Key] {
		delete(src.Labels, name)
	}
}

// renameKey renames src's key, leaving it unchanged when no rename is configured.
func (r *Rule) renameKey(src *metric.ReadMetric) {
	if newKey, ok := r.Rename.Metrics[src.Key]; ok {
		src.Key = newKey
	}
}

// renameLabels renames label keys configured globally (under allKey) and for src's key.
func (r *Rule) renameLabels(src *metric.ReadMetric) {
	applyLabelRenames(src.Labels, r.Rename.Labels[allKey])
	applyLabelRenames(src.Labels, r.Rename.Labels[src.Key])
}

// applyLabelRenames moves each present old label to its new name.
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
