package lora

import (
	"encoding/json"
	"errors"
	"github.com/shun-ons/farm-automation/server/domain"
)

type telemetryPayload struct {
	Type         *string  `json:"type"`
	DeviceID     *string  `json:"device_id"`
	Sequence     *uint32  `json:"sequence"`
	SoilMoisture *float64 `json:"soil_moisture"`
	Temperature  *float64 `json:"temperature"`
	Humidity     *float64 `json:"humidity"`
}

func DecodeTelemetry(payload []byte) (domain.Telemetry, error) {
	var t telemetryPayload
	err := json.Unmarshal(payload, &t)
	if err != nil {
		return domain.Telemetry{}, err
	}

	if t.Type == nil {
		return domain.Telemetry{}, errors.New("Type is not exist")
	}

	if t.DeviceID == nil {
		return domain.Telemetry{}, errors.New("DeviceID is not exist")
	}

	if t.Sequence == nil {
		return domain.Telemetry{}, errors.New("Sequence is not exist")
	}

	if t.SoilMoisture == nil {
		return domain.Telemetry{}, errors.New("Soil Moisture is not exist")
	}

	if t.Temperature == nil {
		return domain.Telemetry{}, errors.New("Temperature is not exist")
	}

	if t.Humidity == nil {
		return domain.Telemetry{}, errors.New("Humidity is not exist")
	}

	return domain.Telemetry{
		Type:         *t.Type,
		DeviceID:     *t.DeviceID,
		Sequence:     *t.Sequence,
		SoilMoisture: *t.SoilMoisture,
		Temperature:  *t.Temperature,
		Humidity:     *t.Humidity,
	}, nil
}
