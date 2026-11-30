package model

import (
	"encoding/json"
	"fmt"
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

// NewMeta unmarshals a raw Redfish device document into a Metadata. The
// DeviceIP and Protocol fields are not part of the payload and must be set by
// the caller.
func NewMeta(raw []byte, deviceIP string, protocol Protocol) (*Metadata, error) {
	var meta Metadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, fmt.Errorf("unmarshalling metadata: %w", err)
	}

	meta.DeviceIP = deviceIP
	meta.Protocol = protocol

	return &meta, nil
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
