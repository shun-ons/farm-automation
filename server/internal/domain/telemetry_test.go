package domain

import (
	"math"
	"strings"
	"testing"
)

func TestTelemetryValidateValid(t *testing.T) {
	tests := []struct {
		name      string
		telemetry Telemetry
	}{
		{
			name: "typical values",
			telemetry: Telemetry{
				Type: "telemetry", DeviceID: "field-node-01", Sequence: 1,
				SoilMoisture: 2500, Temperature: 27.4, Humidity: 68.2,
			},
		},
		{
			name: "lower boundaries",
			telemetry: Telemetry{
				Type: "telemetry", DeviceID: "field-node-01", Sequence: 1,
				SoilMoisture: 0, Temperature: -30, Humidity: 0,
			},
		},
		{
			name: "upper boundaries",
			telemetry: Telemetry{
				Type: "telemetry", DeviceID: "field-node-01", Sequence: math.MaxUint32,
				SoilMoisture: math.MaxFloat64, Temperature: 70, Humidity: 100,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.telemetry.Validate(); err != nil {
				t.Fatalf("Validate() returned an error for valid telemetry: %v", err)
			}
		})
	}
}

func TestTelemetryValidateInvalidMetadata(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*Telemetry)
	}{
		{"empty type", func(v *Telemetry) { v.Type = "" }},
		{"wrong type", func(v *Telemetry) { v.Type = "ack" }},
		{"empty device ID", func(v *Telemetry) { v.DeviceID = "" }},
		{"zero sequence", func(v *Telemetry) { v.Sequence = 0 }},
		{"long device ID", func(v *Telemetry) { v.DeviceID = strings.Repeat("a", 33) }},
		{"non ASCII device ID", func(v *Telemetry) { v.DeviceID = "畑" }},
		{"space in device ID", func(v *Telemetry) { v.DeviceID = "field node" }},
		{"punctuation in device ID", func(v *Telemetry) { v.DeviceID = "field.node" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			telemetry := validTelemetry()
			tt.modify(&telemetry)
			if err := telemetry.Validate(); err == nil {
				t.Fatal("Validate() returned nil for invalid telemetry")
			}
		})
	}
}

func TestTelemetryValidateDeviceIDBoundary(t *testing.T) {
	for _, id := range []string{"a", strings.Repeat("a", 32), "AZaz09-_"} {
		telemetry := validTelemetry()
		telemetry.DeviceID = id
		if err := telemetry.Validate(); err != nil {
			t.Fatalf("valid device ID %q: %v", id, err)
		}
	}
}

func TestTelemetryValidateInvalidMeasurements(t *testing.T) {
	fields := []struct {
		name  string
		lower float64
		upper float64
		set   func(*Telemetry, float64)
	}{
		{"soil moisture voltage (mV)", 0, math.MaxFloat64, func(v *Telemetry, value float64) { v.SoilMoisture = value }},
		{"temperature", -30, 70, func(v *Telemetry, value float64) { v.Temperature = value }},
		{"humidity", 0, 100, func(v *Telemetry, value float64) { v.Humidity = value }},
	}

	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			tests := []struct {
				name  string
				value float64
			}{
				{"below minimum", math.Nextafter(field.lower, math.Inf(-1))},
				{"above maximum", math.Nextafter(field.upper, math.Inf(1))},
				{"NaN", math.NaN()},
				{"positive infinity", math.Inf(1)},
				{"negative infinity", math.Inf(-1)},
			}

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					// 他の項目を正常に保ち、対象の項目だけで拒否されることを確認する。
					telemetry := validTelemetry()
					field.set(&telemetry, tt.value)
					if err := telemetry.Validate(); err == nil {
						t.Fatalf("Validate() returned nil for %s=%v", field.name, tt.value)
					}
				})
			}
		})
	}
}

func validTelemetry() Telemetry {
	return Telemetry{
		Type:         "telemetry",
		DeviceID:     "field-node-01",
		Sequence:     1,
		SoilMoisture: 2500,
		Temperature:  27.4,
		Humidity:     68.2,
	}
}
