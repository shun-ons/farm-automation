package alerts

import (
	"math"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
)

func testOptions() Options {
	return Options{DeviceID: "field-node-01", Monitoring: true, ExpectedInterval: 8 * time.Hour,
		OfflineGrace: 2 * time.Hour, CheckInterval: time.Minute, SoilEnabled: true,
		DryThreshold: 30, RecoverThreshold: 40, CalibrationDryMV: 3000, CalibrationWetMV: 1000}
}

func testTelemetry(index float64) domain.Telemetry {
	return domain.Telemetry{Type: "telemetry", DeviceID: "field-node-01", Sequence: 1,
		SoilMoisture: 3000 - index*20, Temperature: 25, Humidity: 60}
}

func TestSoilTransitions(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	device := &DeviceState{MonitoringSince: now, LastSuccess: map[Kind]time.Time{}}
	for _, step := range []struct {
		index float64
		kind  Kind
		state string
	}{
		{50, "", "NORMAL"}, {28, SoilDry, "DRY"}, {29, "", "DRY"}, {27, "", "DRY"},
		{35, "", "DRY"}, {40, SoilRecovered, "NORMAL"}, {30, SoilDry, "DRY"},
	} {
		events := Evaluate(device, testTelemetry(step.index), now, testOptions())
		if device.SoilState != step.state {
			t.Fatalf("index %g: state %s", step.index, device.SoilState)
		}
		if step.kind == "" {
			if len(events) != 0 {
				t.Fatalf("unexpected events: %+v", events)
			}
		} else {
			if len(events) != 1 || events[0].Kind != step.kind {
				t.Fatalf("events: %+v", events)
			}
		}
		now = now.Add(time.Minute)
	}
}

func TestFirstDryAndInvalidTelemetry(t *testing.T) {
	now := time.Now()
	device := &DeviceState{MonitoringSince: now}
	if events := Evaluate(device, testTelemetry(0), now, testOptions()); len(events) != 1 || events[0].Kind != SoilDry {
		t.Fatal(events)
	}
	before := device.LastSeen
	for _, value := range []float64{-1, math.NaN(), math.Inf(1)} {
		packet := testTelemetry(50)
		packet.SoilMoisture = value
		if events := Evaluate(device, packet, now.Add(time.Hour), testOptions()); len(events) != 0 {
			t.Fatal(events)
		}
		if device.SoilState != "DRY" || !device.LastSeen.Equal(before) {
			t.Fatal("invalid telemetry changed state")
		}
	}
	packet := testTelemetry(50)
	packet.Humidity = 101
	if events := Evaluate(device, packet, now.Add(time.Hour), testOptions()); len(events) != 0 {
		t.Fatal(events)
	}
}

func TestReminderRequiresNewMeasurementAndSuccess(t *testing.T) {
	now := time.Now()
	opts := testOptions()
	opts.ReminderInterval = 24 * time.Hour
	device := &DeviceState{MonitoringSince: now, SoilState: "DRY", LastSuccess: map[Kind]time.Time{}}
	if events := Evaluate(device, testTelemetry(20), now, opts); len(events) != 0 {
		t.Fatal("failed deliveries cannot count as success")
	}
	device.LastSuccess[SoilDry] = now
	if events := Evaluate(device, testTelemetry(20), now.Add(24*time.Hour-time.Second), opts); len(events) != 0 {
		t.Fatal(events)
	}
	if events := Evaluate(device, testTelemetry(20), now.Add(24*time.Hour), opts); len(events) != 1 || events[0].Kind != SoilDry {
		t.Fatal(events)
	}
	opts.ReminderInterval = 0
	if events := Evaluate(device, testTelemetry(20), now.Add(48*time.Hour), opts); len(events) != 0 {
		t.Fatal(events)
	}
}

func TestOfflineAndRecovery(t *testing.T) {
	now := time.Now()
	opts := testOptions()
	opts.SoilEnabled = false
	for _, initial := range []bool{true, false} {
		device := &DeviceState{MonitoringSince: now}
		if !initial {
			Evaluate(device, testTelemetry(50), now, opts)
		}
		if event := CheckOffline(device, opts.DeviceID, now.Add(10*time.Hour), opts); event != nil {
			t.Fatal("deadline not passed")
		}
		event := CheckOffline(device, opts.DeviceID, now.Add(10*time.Hour+time.Second), opts)
		if event == nil || event.Kind != DeviceOffline || event.LastSeen.IsZero() != initial {
			t.Fatal(event)
		}
		if event := CheckOffline(device, opts.DeviceID, now.Add(20*time.Hour), opts); event != nil {
			t.Fatal("duplicate offline")
		}
		events := Evaluate(device, testTelemetry(50), now.Add(20*time.Hour), opts)
		if len(events) != 1 || events[0].Kind != DeviceOnline {
			t.Fatal(events)
		}
		if events := Evaluate(device, testTelemetry(50), now.Add(21*time.Hour), opts); len(events) != 0 {
			t.Fatal(events)
		}
	}
	opts.Monitoring = false
	if CheckOffline(&DeviceState{MonitoringSince: now}, opts.DeviceID, now.Add(24*time.Hour), opts) != nil {
		t.Fatal("disabled monitor")
	}
}

func TestCalibrationDirectionsAndDisabledSoil(t *testing.T) {
	for _, increasing := range []bool{true, false} {
		opts := testOptions()
		packet := testTelemetry(20)
		if increasing {
			opts.CalibrationDryMV, opts.CalibrationWetMV = 1000, 3000
			packet.SoilMoisture = 1400
		}
		events := Evaluate(&DeviceState{}, packet, time.Now(), opts)
		if len(events) != 1 || events[0].Kind != SoilDry || *events[0].SoilIndex != 20 {
			t.Fatal(events)
		}
	}
	opts := testOptions()
	opts.SoilEnabled = false
	if len(Evaluate(&DeviceState{}, testTelemetry(0), time.Now(), opts)) != 0 {
		t.Fatal("disabled soil")
	}
}
