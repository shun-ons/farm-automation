package service

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/alerts"
	"github.com/shun-ons/farm-automation/server/internal/domain"
)

func TestACKContinuesWhileDiscordIsBlocked(t *testing.T) {
	started := make(chan struct{}, 1)
	notifier := &blockedNotifier{started: started}
	worker, err := alerts.NewWorker(alerts.Options{DeviceID: "field-node-01", SoilEnabled: true,
		DryThreshold: 30, RecoverThreshold: 40, CalibrationDryMV: 3000, CalibrationWetMV: 1000,
		CheckInterval: time.Hour}, alerts.JSONStore{Path: filepath.Join(t.TempDir(), "alerts.json")}, notifier, testServiceLogger(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); worker.Run(ctx) }()
	defer func() { cancel(); <-done }()
	client := &mockClient{}
	service, err := NewTelemetryService(client, testServiceLogger(), domain.SoilDryThreshold3V3)
	if err != nil {
		t.Fatal(err)
	}
	service.SetTelemetryObserver(worker)
	packet := domain.Telemetry{Type: "telemetry", DeviceID: "field-node-01", Sequence: 1, SoilMoisture: 2500, Temperature: 25, Humidity: 60}
	data, _ := json.Marshal(packet)
	if err := service.HandlePayload(ctx, data); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("delivery did not start")
	}
	// Keep delivery blocked beyond the production 10-second HTTP timeout.
	timer := time.NewTimer(10100 * time.Millisecond)
	defer timer.Stop()
	<-timer.C
	for seq := uint32(2); seq <= 4; seq++ {
		packet.Sequence = seq
		data, _ = json.Marshal(packet)
		start := time.Now()
		if err := service.HandlePayload(ctx, data); err != nil {
			t.Fatal(err)
		}
		if time.Since(start) > 500*time.Millisecond {
			t.Fatal("ACK blocked on notification")
		}
	}
	if len(client.sent) != 4 {
		t.Fatalf("got %d ACKs", len(client.sent))
	}
	for i, data := range client.sent {
		want := domain.Response{Type: "ack", Sequence: uint32(i + 1), Status: "ok", WaterRequired: true}
		expected, _ := json.Marshal(want)
		if string(data) != string(expected) {
			t.Fatalf("ACK changed: %s", data)
		}
	}
}

type blockedNotifier struct{ started chan struct{} }

func (n *blockedNotifier) Send(ctx context.Context, _ alerts.Event) error {
	n.started <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

func testServiceLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type observerFunc func(domain.Telemetry, time.Time)

func (f observerFunc) Observe(packet domain.Telemetry, at time.Time) { f(packet, at) }

func TestObserverOnlySeesValidTelemetryAfterACK(t *testing.T) {
	client := &mockClient{}
	service, err := NewTelemetryService(client, testServiceLogger(), domain.SoilDryThreshold3V3)
	if err != nil {
		t.Fatal(err)
	}
	observed := 0
	service.SetTelemetryObserver(observerFunc(func(packet domain.Telemetry, at time.Time) {
		observed++
		if len(client.sent) == 0 || packet.Sequence != 1 || at.IsZero() {
			t.Error("observer ran before ACK or changed packet")
		}
	}))
	packet := domain.Telemetry{Type: "telemetry", DeviceID: "field-node-01", Sequence: 1, SoilMoisture: 2500, Temperature: 25, Humidity: 60}
	data, _ := json.Marshal(packet)
	if err := service.HandlePayload(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	packet.Humidity = 101
	data, _ = json.Marshal(packet)
	if err := service.HandlePayload(context.Background(), data); err == nil {
		t.Fatal("invalid data accepted")
	}
	if err := service.HandlePayload(context.Background(), []byte("{")); err == nil {
		t.Fatal("bad JSON accepted")
	}
	if observed != 1 {
		t.Fatal("invalid telemetry reached observer", observed)
	}
}
