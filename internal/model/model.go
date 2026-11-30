// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"maps"
	"time"
)

type Protocol string

const (
	Redfish Protocol = "redfish"
	SNMP    Protocol = "snmp"
)

type Metadata struct {
	DeviceIP        string   `json:"-"`
	Protocol        Protocol `json:"-"`
	EquipmentType   string   `json:"EquipmentType"`
	Name            string   `json:"Name"`
	FirmwareVersion string   `json:"FirmwareVersion"`
	Manufacturer    string   `json:"Manufacturer"`
	Model           string   `json:"Model"`
	SerialNumber    string   `json:"SerialNumber"`
}

func (m *Metadata) toMap() map[string]string {
	res := make(map[string]string, 8)
	const (
		deviceIP      = "deviceIP"
		protocol      = "protocol"
		equipmentType = "eqType"
		name          = "deviceName"
		firmware      = "firmwareVersion"
		manufacturer  = "manufacturer"
		model         = "model"
		serialNumber  = "serialNumber"
	)
	if m.DeviceIP != "" {
		res[deviceIP] = m.DeviceIP
	}
	if m.Protocol != "" {
		res[protocol] = string(m.Protocol)
	}
	if m.EquipmentType != "" {
		res[equipmentType] = m.EquipmentType
	}
	if m.Name != "" {
		res[name] = m.Name
	}
	if m.FirmwareVersion != "" {
		res[firmware] = m.FirmwareVersion
	}
	if m.Manufacturer != "" {
		res[manufacturer] = m.Manufacturer
	}
	if m.Model != "" {
		res[model] = m.Model
	}
	if m.SerialNumber != "" {
		res[serialNumber] = m.SerialNumber
	}
	return res
}

type MetricType string

const (
	Gauge   MetricType = "gauge"
	Counter MetricType = "counter"
)

// Metric is the common output of any scraper before translation into Prometheus metrics.
type Metric struct {
	Key       string
	Value     float64
	Labels    map[string]string
	Help      string
	Type      MetricType
	Timestamp time.Time
}

func (m *Metric) AddMeta(meta *Metadata) {
	if meta != nil {
		maps.Copy(m.Labels, meta.toMap())
	}
}
