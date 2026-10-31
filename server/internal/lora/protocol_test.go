package lora_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/shun-ons/farm-automation/server/internal/domain"
	"github.com/shun-ons/farm-automation/server/internal/lora"
)

func TestDecodeTelemetryValid(t *testing.T) {
	tests := []struct {
		name string
		want domain.Telemetry
	}{
		{"typical values", domain.Telemetry{
			Type: "telemetry", DeviceID: "field-node-01", Sequence: 15,
			SoilMoisture: 2500, Temperature: 27.4, Humidity: 68.2,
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
		{"soil_moisture", "2500"},
		{"temperature", false},
		{"humidity", []any{}},
	}
	for _, field := range fields {
		for _, condition := range []string{"missing", "null", "wrong type"} {
			t.Run(field.name+"/"+condition, func(t *testing.T) {
				values := map[string]any{
					"type": "telemetry", "device_id": "field-node-01", "sequence": 1,
					"soil_moisture": 2500, "temperature": 27.4, "humidity": 68.2,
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

func TestDecodeTelemetryInvalidUTF8(t *testing.T) {
	assertDecodeError(t, []byte("{\"type\":\"telemetry\",\"device_id\":\"\xff\",\"sequence\":1,\"soil_moisture\":0,\"temperature\":0,\"humidity\":0}"))
}

func TestDecodeTelemetryInvalidNumbers(t *testing.T) {
	for _, sequence := range []string{"-1", "1.5", "4294967296"} {
		t.Run("sequence="+sequence, func(t *testing.T) {
			assertDecodeError(t, []byte(`{"type":"telemetry","device_id":"field-node-01","sequence":`+sequence+`,"soil_moisture":2500,"temperature":27.4,"humidity":68.2}`))
		})
	}
	t.Run("float overflow", func(t *testing.T) {
		assertDecodeError(t, []byte(`{"type":"telemetry","device_id":"field-node-01","sequence":1,"soil_moisture":2500,"temperature":1e400,"humidity":68.2}`))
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

func TestEncodeResponseValid(t *testing.T) {
	tests := []struct {
		name string
		resp domain.Response
		want string
	}{
		{
			name: "ok without message",
			resp: domain.Response{Type: "ack", Sequence: 1, Status: "ok"},
			want: `{"type":"ack","sequence":1,"status":"ok","water_required":false}`,
		},
		{
			name: "dry requests watering",
			resp: domain.Response{Type: "ack", Sequence: 1, Status: "ok", WaterRequired: true},
			want: `{"type":"ack","sequence":1,"status":"ok","water_required":true}`,
		},
		{
			name: "error without message",
			resp: domain.Response{Type: "ack", Sequence: 15, Status: "error"},
			want: `{"type":"ack","sequence":15,"status":"error","water_required":false}`,
		},
		{
			name: "ok with message",
			resp: domain.Response{Type: "ack", Sequence: 42, Status: "ok", Message: "telemetry received"},
			want: `{"type":"ack","sequence":42,"status":"ok","message":"telemetry received","water_required":false}`,
		},
		{
			name: "error with message",
			resp: domain.Response{Type: "ack", Sequence: 15, Status: "error", Message: "invalid telemetry"},
			want: `{"type":"ack","sequence":15,"status":"error","message":"invalid telemetry","water_required":false}`,
		},
		{
			name: "maximum sequence and escaped message",
			resp: domain.Response{Type: "ack", Sequence: 4294967295, Status: "ok", Message: "受信\n\"確認\""},
			want: `{"type":"ack","sequence":4294967295,"status":"ok","message":"受信\n\"確認\"","water_required":false}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := lora.EncodeResponse(tt.resp)
			if err != nil {
				t.Fatalf("EncodeResponse() returned error: %v", err)
			}
			// キーの順序には依存せず、項目の存在・型・値を確認する。
			var got, want map[string]any
			if err := json.Unmarshal(payload, &got); err != nil {
				t.Fatalf("invalid encoded JSON: %v", err)
			}
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %s, want %s", payload, tt.want)
			}
		})
	}
}

func TestEncodeResponseInvalid(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*domain.Response)
	}{
		{"error requiring water", func(r *domain.Response) { r.Status = "error"; r.WaterRequired = true }},
		{"empty type", func(r *domain.Response) { r.Type = "" }},
		{"wrong type", func(r *domain.Response) { r.Type = "telemetry" }},
		{"zero sequence", func(r *domain.Response) { r.Sequence = 0 }},
		{"empty status", func(r *domain.Response) { r.Status = "" }},
		{"ng status", func(r *domain.Response) { r.Status = "ng" }},
		{"uppercase status", func(r *domain.Response) { r.Status = "OK" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := domain.Response{Type: "ack", Sequence: 1, Status: "ok"}
			tt.modify(&resp)
			payload, err := lora.EncodeResponse(resp)
			if err == nil {
				t.Fatal("EncodeResponse() returned no error")
			}
			if payload != nil {
				t.Fatalf("on error got %s, want nil payload", payload)
			}
		})
	}
}
