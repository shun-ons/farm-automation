package domain

import (
	"errors"
	"math"
)

type Telemetry struct {
	Type         string  `json:"type"`
	DeviceID     string  `json:"device_id"`
	Sequence     uint32  `json:"sequence"`
	SoilMoisture float64 `json:"soil_moisture"`
	Temperature  float64 `json:"temperature"`
	Humidity     float64 `json:"humidity"`
}

type Response struct {
	Type     string `json:"type"`
	Sequence uint32 `json:"sequence"`
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
}

func (t Telemetry) Validate() error {
	if t.Type != "telemetry" {
		return errors.New("invalid telemetry type")
	}

	if len(t.DeviceID) < 1 || len(t.DeviceID) > 32 {
		return errors.New("device ID must contain 1 to 32 ASCII characters")
	}
	for _, c := range t.DeviceID {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_') {
			return errors.New("device ID must contain only ASCII letters, digits, hyphens, or underscores")
		}
	}

	if t.Sequence == 0 {
		return errors.New("sequence number is required")
	}

	if t.SoilMoisture < 0 || t.SoilMoisture > 100 || math.IsNaN(t.SoilMoisture) {
		return errors.New("soil moisture must be between 0 and 100")
	}

	if t.Temperature < -30 || t.Temperature > 70 || math.IsNaN(t.Temperature) {
		return errors.New("temperature must be between -30 and 70")
	}

	if t.Humidity < 0 || t.Humidity > 100 || math.IsNaN(t.Humidity) {
		return errors.New("humidity must be between 0 and 100")
	}

	return nil
}
