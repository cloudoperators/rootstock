// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp

import (
	"fmt"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/metric"
)

// allKey scopes label rules to every metric.
const allKey = "all"

var (
	lock     sync.RWMutex
	rulesCfg rulesConfig
)

type rulesConfig struct {
	Remove removeConfig `yaml:"remove"`
	Rename renameConfig `yaml:"rename"`
}

type removeConfig struct {
	// Metrics match on the pre-rename key.
	Metrics []string `yaml:"metrics"`
	// Labels are keyed by metric key or allKey.
	Labels map[string][]string `yaml:"labels"`
}

type renameConfig struct {
	// Metrics map old key to new key.
	Metrics map[string]string `yaml:"metrics"`
	// Labels are keyed by pre-rename metric key or allKey, then map old label to new label.
	Labels map[string]map[string]string `yaml:"labels"`
}

// Update parses and publishes a translation layer definition; safe to call again to reload.
func Update(filterContent []byte) error {
	var cfg rulesConfig
	if err := yaml.Unmarshal(filterContent, &cfg); err != nil {
		return fmt.Errorf("parsing filter content error: %w", err)
	}

	lock.Lock()
	rulesCfg = cfg
	lock.Unlock()

	return nil
}

// Apply returns translated copies of the metrics; the input is left untouched.
func Apply(metrics []metric.Metric) []metric.Metric {
	lock.RLock()
	defer lock.RUnlock()

	removeMetrics := sliceToSet(rulesCfg.Remove.Metrics)
	result := make([]metric.Metric, 0, len(metrics))

	for _, m := range metrics {
		rm := m.Read()
		if _, drop := removeMetrics[rm.Key]; drop {
			continue
		}

		// Label rules match on the original key, so the key is renamed last.
		rulesCfg.removeLabels(&rm)
		rulesCfg.renameLabels(&rm)
		rulesCfg.renameKey(&rm)

		result = append(result, metric.New(rm.Key, rm.Labels, rm.Value, rm.Type, rm.Help, &rm.Timestamp, nil))
	}

	return result
}

func (r *rulesConfig) removeLabels(rm *metric.ReadMetric) {
	for _, name := range r.Remove.Labels[allKey] {
		delete(rm.Labels, name)
	}

	for _, name := range r.Remove.Labels[rm.Key] {
		delete(rm.Labels, name)
	}
}

func (r *rulesConfig) renameKey(rm *metric.ReadMetric) {
	if newKey, ok := r.Rename.Metrics[rm.Key]; ok {
		rm.Key = newKey
	}
}

func (r *rulesConfig) renameLabels(rm *metric.ReadMetric) {
	moveLabels(rm.Labels, r.Rename.Labels[allKey])
	moveLabels(rm.Labels, r.Rename.Labels[rm.Key])
}

func moveLabels(labels, oldToNew map[string]string) {
	for oldName, newName := range oldToNew {
		if oldName == newName {
			continue
		}

		if v, ok := labels[oldName]; ok {
			delete(labels, oldName)
			labels[newName] = v
		}
	}
}

func sliceToSet(items []string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}

	return set
}

// IsEmpty reports whether no remove or rename rule is defined.
func IsEmpty() bool {
	lock.RLock()
	defer lock.RUnlock()

	return len(rulesCfg.Remove.Metrics) == 0 && len(rulesCfg.Remove.Labels) == 0 &&
		len(rulesCfg.Rename.Metrics) == 0 && len(rulesCfg.Rename.Labels) == 0
}
