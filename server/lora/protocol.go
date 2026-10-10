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
		return domain.Telemetry{}, errors.New("type is not exist")
	}

	if t.DeviceID == nil {
		return domain.Telemetry{}, errors.New("deviceID is not exist")
	}

	if t.Sequence == nil {
		return domain.Telemetry{}, errors.New("sequence is not exist")
	}

	if t.SoilMoisture == nil {
		return domain.Telemetry{}, errors.New("soil Moisture is not exist")
	}

	if t.Temperature == nil {
		return domain.Telemetry{}, errors.New("temperature is not exist")
	}

	if t.Humidity == nil {
		return domain.Telemetry{}, errors.New("humidity is not exist")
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

func EncodeResponse(resp domain.Response) ([]byte, error) {
	if resp.Type != "ack" {
		return nil, errors.New("invalid response type")
	}

	if resp.Sequence == 0 {
		return nil, errors.New("sequence number is required")
	}

	if resp.Status != 'ok' || resp.Status != 'error' {
		return nil, errors.New("invalid response status")
	}
	responsePayload, err := json.Marshal(resp)
	if err != nil {
		return nil, err
	}

	return responsePayload, nil
}
