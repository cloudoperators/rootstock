// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp_filters

import (
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/metric"
)

// rules apply to every metric, regardless of its key.
const allKey = "all"

var (
	lock        sync.RWMutex
	rulesConfig RulesConfig
)

// Rule is the YAML-defined translation layer applied to parsed metrics.
type RulesConfig struct {
	Remove RemoveConfig `yaml:"remove"`
	Rename RenameConfig `yaml:"rename"`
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

// Update parses the given translation layer definition and replaces the
// package-local rule set. It may be called again at runtime to reload the rules.
func Update(filter []byte) error {
	var cfg RulesConfig
	if err := yaml.Unmarshal(filter, &cfg); err != nil {
		return err
	}

	lock.Lock()
	rulesConfig = cfg
	lock.Unlock()

	return nil
}

// Apply applies the package-local rules to the metrics, modifying the slice.
func Apply(metrics []metric.Metric) []metric.Metric {
	lock.RLock()
	defer lock.RUnlock()

	removeMetrics := sliceToSet(rulesConfig.Remove.Metrics)

	result := make([]metric.Metric, 0, len(metrics))

	for _, m := range metrics {
		rm := m.Read()
		if _, drop := removeMetrics[rm.Key]; drop {
			continue
		}

		// All rules match on the original key, so the key is renamed last.
		rulesConfig.removeLabels(&rm)
		rulesConfig.renameLabels(&rm)
		rulesConfig.renameKey(&rm)

		result = append(result, metric.New(
			rm.Key,
			rm.Labels,
			rm.Value,
			rm.Type,
			rm.Help,
			&rm.Timestamp,
			nil,
		))
	}

	return result
}

// removeLabels drops the labels configured globally (under allKey) and for the metric's key.
func (r *RulesConfig) removeLabels(rm *metric.ReadMetric) {
	for _, name := range r.Remove.Labels[allKey] {
		delete(rm.Labels, name)
	}

	for _, name := range r.Remove.Labels[rm.Key] {
		delete(rm.Labels, name)
	}
}

// renameKey renames metric key
func (r *RulesConfig) renameKey(rm *metric.ReadMetric) {
	if newKey, ok := r.Rename.Metrics[rm.Key]; ok {
		rm.Key = newKey
	}
}

// renameLabels renames label keys configured globally (under allKey) and for the metric's key.
func (r *RulesConfig) renameLabels(rm *metric.ReadMetric) {
	applyLabelRenames(rm.Labels, r.Rename.Labels[allKey])
	applyLabelRenames(rm.Labels, r.Rename.Labels[rm.Key])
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
