package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/shun-ons/farm-automation/server/internal/domain"
	"github.com/shun-ons/farm-automation/server/internal/lora"
)

type mockClient struct {
	sent    [][]byte
	sendErr error
}

func (c *mockClient) Receive(context.Context) ([]byte, error) {
	return nil, errors.New("unexpected Receive call")
}

func (c *mockClient) Send(_ context.Context, payload []byte) error {
	c.sent = append(c.sent, payload)
	return c.sendErr
}

func (c *mockClient) Close() error { return nil }

func TestNewTelemetryService(t *testing.T) {
	client := &mockClient{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, tt := range []struct {
		name    string
		client  lora.Client
		logger  *slog.Logger
		wantErr bool
	}{
		{"valid", client, logger, false},
		{"nil client", nil, logger, true},
		{"nil logger", client, nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := NewTelemetryService(tt.client, tt.logger)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewTelemetryService() error = %v, want error = %v", err, tt.wantErr)
			}
			if tt.wantErr {
				if s != nil {
					t.Fatal("expected nil service on error")
				}
				return
			}
			if s == nil {
				t.Fatal("expected non-nil service")
			}
			if s.client != tt.client || s.logger != tt.logger {
				t.Fatal("service did not retain the supplied client and logger")
			}
		})
	}
}

func TestHandlePayload(t *testing.T) {
	sendErr := errors.New("send failed")
	for _, tt := range []struct {
		name    string
		payload string
		status  string
		wantErr bool
		sendErr error
	}{
		{"valid", `{"type":"telemetry","device_id":"field-node-01","sequence":15,"soil_moisture":35.2,"temperature":27.4,"humidity":68.2}`, "ok", false, nil},
		{"invalid measurement", `{"type":"telemetry","device_id":"field-node-01","sequence":15,"soil_moisture":101,"temperature":27.4,"humidity":68.2}`, "error", true, nil},
		{"zero sequence", `{"type":"telemetry","device_id":"field-node-01","sequence":0,"soil_moisture":35.2,"temperature":27.4,"humidity":68.2}`, "", true, nil},
		{"malformed JSON", `{`, "", true, nil},
		{"missing field", `{"type":"telemetry","sequence":15}`, "", true, nil},
		{"send failure", `{"type":"telemetry","device_id":"field-node-01","sequence":15,"soil_moisture":35.2,"temperature":27.4,"humidity":68.2}`, "ok", true, sendErr},
		{"error ACK send failure", `{"type":"telemetry","device_id":"field-node-01","sequence":15,"soil_moisture":101,"temperature":27.4,"humidity":68.2}`, "error", true, sendErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &mockClient{sendErr: tt.sendErr}
			s := &TelemetryService{client: client, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
			err := s.HandlePayload(context.Background(), []byte(tt.payload))
			if (err != nil) != tt.wantErr {
				t.Fatalf("HandlePayload() error = %v, want error = %v", err, tt.wantErr)
			}
			if tt.sendErr != nil && !errors.Is(err, tt.sendErr) {
				t.Fatalf("got %v, want send error %v", err, tt.sendErr)
			}
			if tt.status == "" {
				if len(client.sent) != 0 {
					t.Fatal("unexpected ACK")
				}
				return
			}
			if len(client.sent) != 1 {
				t.Fatalf("sent %d ACKs, want 1", len(client.sent))
			}
			var response domain.Response
			if err := json.Unmarshal(client.sent[0], &response); err != nil {
				t.Fatal(err)
			}
			if response.Type != "ack" || response.Sequence != 15 || response.Status != tt.status {
				t.Fatalf("unexpected ACK: %+v", response)
			}
		})
	}
}
