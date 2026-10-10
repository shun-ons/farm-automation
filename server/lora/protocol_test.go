package lora_test

import (
	"encoding/json"
	"testing"

	"github.com/shun-ons/farm-automation/server/domain"
	"github.com/shun-ons/farm-automation/server/lora"
)

func TestDecodeTelemetryValid(t *testing.T) {
	tests := []struct {
		name string
		want domain.Telemetry
	}{
		{"typical values", domain.Telemetry{
			Type: "telemetry", DeviceID: "field-node-01", Sequence: 15,
			SoilMoisture: 35.2, Temperature: 27.4, Humidity: 68.2,
		}},
		{"explicit zero values", domain.Telemetry{Type: "telemetry", DeviceID: "field-node-01"}},
		{"maximum sequence", domain.Telemetry{
			Type: "telemetry", DeviceID: "field-node-01", Sequence: 4294967295,
		}},
		// Decodeは存在と型だけを検証し、値の条件はValidateに委ねる。
		{"semantic validation deferred", domain.Telemetry{
			Type: "ack", DeviceID: "", Sequence: 1,
			SoilMoisture: -1, Temperature: 100, Humidity: 150,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := json.Marshal(tt.want)
			if err != nil {
				t.Fatal(err)
			}
			got, err := lora.DecodeTelemetry(payload)
			if err != nil {
				t.Fatalf("DecodeTelemetry() returned error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDecodeTelemetryInvalidFields(t *testing.T) {
	fields := []struct {
		name    string
		invalid any
	}{
		{"type", 123},
		{"device_id", true},
		{"sequence", "1"},
		{"soil_moisture", "35.2"},
		{"temperature", false},
		{"humidity", []any{}},
	}
	for _, field := range fields {
		for _, condition := range []string{"missing", "null", "wrong type"} {
			t.Run(field.name+"/"+condition, func(t *testing.T) {
				values := map[string]any{
					"type": "telemetry", "device_id": "field-node-01", "sequence": 1,
					"soil_moisture": 35.2, "temperature": 27.4, "humidity": 68.2,
				}
				switch condition {
				case "missing":
					delete(values, field.name)
				case "null":
					values[field.name] = nil
				case "wrong type":
					values[field.name] = field.invalid
				}
				payload, err := json.Marshal(values)
				if err != nil {
					t.Fatal(err)
				}
				assertDecodeError(t, payload)
			})
		}
	}
}

func TestDecodeTelemetryInvalidJSON(t *testing.T) {
	for _, payload := range []string{
		"", "{", "{}", "null", "[]", `"telemetry"`, "123",
		`{"type":"telemetry",}`, `{} {}`,
	} {
		t.Run(payload, func(t *testing.T) {
			assertDecodeError(t, []byte(payload))
		})
	}
}

func TestDecodeTelemetryInvalidNumbers(t *testing.T) {
	for _, sequence := range []string{"-1", "1.5", "4294967296"} {
		t.Run("sequence="+sequence, func(t *testing.T) {
			assertDecodeError(t, []byte(`{"type":"telemetry","device_id":"field-node-01","sequence":`+sequence+`,"soil_moisture":35.2,"temperature":27.4,"humidity":68.2}`))
		})
	}
	t.Run("float overflow", func(t *testing.T) {
		assertDecodeError(t, []byte(`{"type":"telemetry","device_id":"field-node-01","sequence":1,"soil_moisture":35.2,"temperature":1e400,"humidity":68.2}`))
	})
}

func assertDecodeError(t *testing.T, payload []byte) {
	t.Helper()
	got, err := lora.DecodeTelemetry(payload)
	if err == nil {
		t.Fatalf("DecodeTelemetry(%s) returned no error", payload)
	}
	if got != (domain.Telemetry{}) {
		t.Fatalf("on error got %+v, want zero Telemetry", got)
	}
}
