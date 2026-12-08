// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"encoding/json"
	"fmt"
)

const (
	Redfish Protocol = "redfish"
	SNMP    Protocol = "snmp"
)

type (
	// Allowed protocols (redfish and snmp)
	Protocol string
)

// NewMeta unmarshals a raw Redfish device document into a Metadata. The
// DeviceIP and Protocol fields are not part of the payload and must be set by
// the caller.
func NewMeta(raw []byte, deviceIP string, p Protocol) (Metadata, error) {
	var meta metadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, fmt.Errorf("unmarshalling metadata: %w", err)
	}

	if !ValidProtocol(p) {
		return nil, fmt.Errorf("invalid protocol %q - allowed options: %q, %q", p, SNMP, Redfish)
	}

	meta.DeviceIP = deviceIP
	meta.Protocol = p

	return &meta, nil
}

type metadata struct {
	DeviceIP        string   `json:"-"`
	Protocol        Protocol `json:"-"`
	EquipmentType   string   `json:"EquipmentType"`
	Name            string   `json:"Name"`
	FirmwareVersion string   `json:"FirmwareVersion"`
	Manufacturer    string   `json:"Manufacturer"`
	Model           string   `json:"Model"`
	SerialNumber    string   `json:"SerialNumber"`
}

func (m *metadata) AsMap() map[string]string {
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

func ValidProtocol(p Protocol) bool {
	switch p {
	case SNMP, Redfish:
		return true
	default:
		return false
	}
}
