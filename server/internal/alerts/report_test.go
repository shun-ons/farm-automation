package alerts

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
)

func reportOptions() Options {
	opts := testOptions()
	opts.SoilEnabled = false
	opts.ReportEnabled = true
	opts.WaterThresholdMV = domain.SoilDryThreshold3V3
	return opts
}

func TestMeasurementReportForEveryNewSample(t *testing.T) {
	opts := reportOptions()
	now := time.Now().UTC()
	device := &DeviceState{MonitoringSince: now}
	for i, mv := range []float64{2500, 2500, 1800, 2100} {
		packet := testTelemetry(50)
		packet.Sequence = uint32(i + 1)
		packet.SoilMoisture = mv
		events := Evaluate(device, packet, now.Add(time.Duration(i)*time.Second), opts)
		if len(events) != 1 || events[0].Kind != TelemetryReport || events[0].WaterRequired == nil || *events[0].WaterRequired != (mv >= domain.SoilDryThreshold3V3) || events[0].Telemetry.Sequence != packet.Sequence {
			t.Fatalf("unexpected report: %+v", events)
		}
	}
	opts.ReportEnabled = false
	if events := Evaluate(device, testTelemetry(50), now.Add(time.Hour), opts); len(events) != 0 {
		t.Fatal("reports enabled by default", events)
	}
}

func TestReportDeduplicationSurvivesRestartAndSequenceReuse(t *testing.T) {
	opts := reportOptions()
	now := time.Now().UTC()
	state := NewState()
	device := &DeviceState{MonitoringSince: now}
	state.Devices[opts.DeviceID] = device
	packet := testTelemetry(20)
	events := Evaluate(device, packet, now, opts)
	if len(events) != 1 {
		t.Fatal(events)
	}
	events[0].ID = "pending-report"
	state.Pending = events
	store := JSONStore{Path: filepath.Join(t.TempDir(), "state.json")}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	device = loaded.Devices[opts.DeviceID]
	if events := Evaluate(device, packet, now.Add(10*time.Second), opts); len(events) != 0 {
		t.Fatal("retransmission duplicated report", events)
	}
	if loaded.Pending[0].ID != "pending-report" {
		t.Fatal("pending event changed")
	}
	// sequence is not a permanent ID: the next morning may reuse it after reboot.
	if events := Evaluate(device, packet, now.Add(8*time.Hour), opts); len(events) != 1 {
		t.Fatal("sequence reuse suppressed measurement", events)
	}
	packet.Humidity = 101
	if events := Evaluate(device, packet, now.Add(9*time.Hour), opts); len(events) != 0 {
		t.Fatal("invalid sample generated report")
	}
}

func TestPendingReportsKeepLatestMeasurement(t *testing.T) {
	worker, err := NewWorker(reportOptions(), &memoryStore{}, notifierFunc(nil), testLogger(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	device := worker.state.Devices["field-node-01"]
	now := time.Now()
	for seq := uint32(1); seq <= 2; seq++ {
		packet := testTelemetry(20)
		packet.Sequence = seq
		for _, event := range Evaluate(device, packet, now.Add(time.Duration(seq)*time.Second), reportOptions()) {
			if !worker.enqueue(event) {
				t.Fatal("enqueue failed")
			}
		}
	}
	if len(worker.state.Pending) != 1 || worker.state.Pending[0].Telemetry.Sequence != 2 {
		t.Fatal("old report retained", worker.state.Pending)
	}
}
