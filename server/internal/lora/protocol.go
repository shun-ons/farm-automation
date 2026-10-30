package lora

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/shun-ons/farm-automation/server/internal/domain"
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
	if !utf8.Valid(payload) {
		return domain.Telemetry{}, errors.New("telemetry must be valid UTF-8")
	}
	var t telemetryPayload
	err := json.Unmarshal(payload, &t)
	if err != nil {
		return domain.Telemetry{}, err
	}

	if t.Type == nil {
		return domain.Telemetry{}, errors.New("'type' is required")
	}

	if t.DeviceID == nil {
		return domain.Telemetry{}, errors.New("'device_id' is required")
	}

	if t.Sequence == nil {
		return domain.Telemetry{}, errors.New("'sequence' is required")
	}

	if t.SoilMoisture == nil {
		return domain.Telemetry{}, errors.New("'soil_moisture' is required")
	}

	if t.Temperature == nil {
		return domain.Telemetry{}, errors.New("'temperature' is required")
	}

	if t.Humidity == nil {
		return domain.Telemetry{}, errors.New("'humidity' is required")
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
		return nil, errors.New("response type must be 'ack'")
	}

	if resp.Sequence == 0 {
		return nil, errors.New("sequence must be greater than zero")
	}

	if resp.Status != "ok" && resp.Status != "error" {
		return nil, errors.New("response status must be 'ok' or 'error'")
	}

	if resp.Status == "error" && resp.WaterRequired {
		return nil, errors.New("error response must not require watering")
	}

	responsePayload, err := json.Marshal(resp)
	if err != nil {
		return nil, err
	}

	return responsePayload, nil
}
