package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
	"github.com/shun-ons/farm-automation/server/internal/lora"
)

type mockClient struct {
	sent    [][]byte
	sendErr error
	receive func(context.Context) ([]byte, error)
}

func (c *mockClient) Receive(ctx context.Context) ([]byte, error) {
	if c.receive != nil {
		return c.receive(ctx)
	}
	return nil, errors.New("unexpected Receive call")
}

func (c *mockClient) Send(_ context.Context, payload []byte) error {
	c.sent = append(c.sent, payload)
	return c.sendErr
}

func (c *mockClient) Close() error { return nil }

func TestRunProcessesPackets(t *testing.T) {
	valid := `{"type":"telemetry","device_id":"field-node-01","sequence":15,"soil_moisture":35.2,"temperature":27.4,"humidity":68.2}`
	invalid := `{"type":"telemetry","device_id":"field-node-01","sequence":16,"soil_moisture":101,"temperature":27.4,"humidity":68.2}`
	for _, tt := range []struct {
		name     string
		packets  []string
		sendErr  error
		wantACKs []domain.Response
	}{
		{"multiple packets", []string{valid, valid}, nil, []domain.Response{{Type: "ack", Sequence: 15, Status: "ok"}, {Type: "ack", Sequence: 15, Status: "ok"}}},
		{"malformed then valid", []string{"{", valid}, nil, []domain.Response{{Type: "ack", Sequence: 15, Status: "ok"}}},
		{"invalid then valid", []string{invalid, valid}, nil, []domain.Response{{Type: "ack", Sequence: 16, Status: "error"}, {Type: "ack", Sequence: 15, Status: "ok"}}},
		{"send failure then next packet", []string{valid, valid}, errors.New("send failed"), []domain.Response{{Type: "ack", Sequence: 15, Status: "ok"}, {Type: "ack", Sequence: 15, Status: "ok"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			received := 0
			client := &mockClient{sendErr: tt.sendErr}
			client.receive = func(context.Context) ([]byte, error) {
				if received == len(tt.packets) {
					cancel()
					return nil, ctx.Err()
				}
				packet := tt.packets[received]
				received++
				return []byte(packet), nil
			}
			s, err := NewTelemetryService(client, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Run(ctx); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if received != len(tt.packets) || len(client.sent) != len(tt.wantACKs) {
				t.Fatalf("received %d packets, sent %d ACKs; want %d packets, %d ACKs", received, len(client.sent), len(tt.packets), len(tt.wantACKs))
			}
			for i, payload := range client.sent {
				var ack domain.Response
				if err := json.Unmarshal(payload, &ack); err != nil {
					t.Fatal(err)
				}
				want := tt.wantACKs[i]
				if ack.Type != want.Type || ack.Sequence != want.Sequence || ack.Status != want.Status {
					t.Fatalf("ACK %d = %+v, want %+v", i, ack, want)
				}
			}
		})
	}
}

func TestRunAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &mockClient{receive: func(context.Context) ([]byte, error) {
		t.Fatal("Receive called with already canceled context")
		return nil, nil
	}}
	s, err := NewTelemetryService(client, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunCancellationWhileReceiving(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	client := &mockClient{receive: func(ctx context.Context) ([]byte, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	s, err := NewTelemetryService(client, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("Run did not start receiving")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after cancellation")
	}
}

func TestRunReceiveError(t *testing.T) {
	receiveErr := errors.New("device disconnected")
	client := &mockClient{receive: func(context.Context) ([]byte, error) {
		return nil, receiveErr
	}}
	s, err := NewTelemetryService(client, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Run(context.Background()); !errors.Is(err, receiveErr) {
		t.Fatalf("Run() error = %v, want %v", err, receiveErr)
	}
	if len(client.sent) != 0 {
		t.Fatal("unexpected ACK after receive error")
	}
}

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
