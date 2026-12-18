// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"encoding/json"
	"fmt"
	"maps"
)

const (
	Redfish Protocol = "redfish"
	SNMP    Protocol = "snmp"
)

// Protocol is the protocol a device is scraped with.
type Protocol string

// NewMeta parses a Redfish device document. deviceIP and p are not part of the payload.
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

// AsMap omits empty fields so they do not override existing labels.
func (m *metadata) AsMap() map[string]string {
	labels := map[string]string{
		"deviceIP":        m.DeviceIP,
		"protocol":        string(m.Protocol),
		"eqType":          m.EquipmentType,
		"deviceName":      m.Name,
		"firmwareVersion": m.FirmwareVersion,
		"manufacturer":    m.Manufacturer,
		"model":           m.Model,
		"serialNumber":    m.SerialNumber,
	}
	maps.DeleteFunc(labels, func(_, value string) bool { return value == "" })

	return labels
}

func ValidProtocol(p Protocol) bool {
	switch p {
	case SNMP, Redfish:
		return true
	default:
		return false
	}
}
