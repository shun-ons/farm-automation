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
	opts.ReportMaxAge = 15 * time.Minute
	opts.WaterThresholdMV = domain.SoilDryThreshold3V3
	return opts
}

func localTime(value string) time.Time {
	timestamp, err := time.ParseInLocation("2006-01-02 15:04:05", value, japanTime)
	if err != nil {
		panic(err)
	}
	return timestamp
}

func TestContinuousTelemetryOnlyUpdatesLatest(t *testing.T) {
	opts := reportOptions()
	device := &DeviceState{}
	for i := 0; i < 100; i++ {
		packet := testTelemetry(20)
		packet.Sequence = uint32(i + 1)
		if events := Evaluate(device, packet, localTime("2026-11-07 07:58:00").Add(time.Duration(i)*time.Second), opts); len(events) != 0 {
			t.Fatal("receive triggered a report", events)
		}
	}
	if device.LatestTelemetry.Sequence != 100 {
		t.Fatal("latest sample lost")
	}
	packet := testTelemetry(50)
	packet.Humidity = 101
	Evaluate(device, packet, localTime("2026-11-07 07:59:50"), opts)
	if device.LatestTelemetry.Sequence != 100 {
		t.Fatal("invalid telemetry replaced latest")
	}
}

func TestReportSlotsInJapanTime(t *testing.T) {
	for _, value := range []string{"2026-11-07 08:00:00", "2026-11-07 12:00:00", "2026-11-07 21:00:00", "2026-11-08 08:00:00"} {
		slot := localTime(value)
		device := &DeviceState{}
		packet := testTelemetry(20)
		Evaluate(device, packet, slot.Add(-time.Second), reportOptions())
		if event := ScheduledReport(device, packet.DeviceID, slot.Add(-time.Minute), slot.Add(-time.Nanosecond), reportOptions()); event != nil {
			t.Fatal("early report")
		}
		event := ScheduledReport(device, packet.DeviceID, slot.Add(-time.Second), slot.UTC(), reportOptions())
		if event == nil || !event.ScheduledAt.Equal(slot) || event.WaterRequired == nil || !*event.WaterRequired || !event.LastSeen.Equal(slot.Add(-time.Second)) {
			t.Fatal("wrong slot or decision", event)
		}
		if ScheduledReport(device, packet.DeviceID, slot.Add(-time.Second), slot.Add(time.Second), reportOptions()) != nil {
			t.Fatal("duplicate report")
		}
	}
	for _, hour := range []int{0, 7, 9, 13, 20, 22} {
		now := time.Date(2026, 11, 7, hour, 0, 0, 0, japanTime)
		if !LatestReportSlot(now.Add(-time.Second), now).IsZero() {
			t.Fatal("unexpected slot", now)
		}
	}
}

func TestScheduledDecisionsAndMissingOrStaleData(t *testing.T) {
	slot := localTime("2026-11-07 12:00:00")
	for _, tt := range []struct {
		mv      float64
		age     time.Duration
		hasData bool
		want    *bool
	}{
		{2500, time.Second, true, boolPointer(true)}, {2100, time.Second, true, boolPointer(true)},
		{1800, time.Second, true, boolPointer(false)}, {2500, 15 * time.Minute, true, nil},
		{2500, 16 * time.Minute, true, nil}, {2500, -time.Second, true, nil}, {0, 0, false, nil},
	} {
		device := &DeviceState{}
		if tt.hasData {
			packet := testTelemetry(20)
			packet.SoilMoisture = tt.mv
			Evaluate(device, packet, slot.Add(-tt.age), reportOptions())
		}
		event := ScheduledReport(device, "field-node-01", slot.Add(-time.Second), slot, reportOptions())
		if event == nil {
			t.Fatal("missing scheduled report")
		}
		if (event.WaterRequired == nil) != (tt.want == nil) || (tt.want != nil && *event.WaterRequired != *tt.want) {
			t.Fatal("wrong freshness decision", event)
		}
	}
	opts := reportOptions()
	opts.ReportEnabled = false
	if ScheduledReport(&DeviceState{}, opts.DeviceID, slot.Add(-time.Second), slot, opts) != nil {
		t.Fatal("disabled report")
	}
}

func boolPointer(value bool) *bool { return &value }

func TestScheduledReportPersistenceAndRestart(t *testing.T) {
	opts := reportOptions()
	slot := localTime("2026-11-07 08:00:00")
	store := JSONStore{Path: filepath.Join(t.TempDir(), "state.json")}
	worker, err := NewWorker(opts, store, notifierFunc(nil), testLogger(), slot.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	device := worker.state.Devices[opts.DeviceID]
	Evaluate(device, testTelemetry(20), slot.Add(-time.Second), opts)
	if !worker.schedule(slot.Add(-time.Second), slot) {
		t.Fatal("save failed")
	}
	id := worker.state.Pending[0].ID
	restarted, err := NewWorker(opts, store, notifierFunc(nil), testLogger(), slot.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if !restarted.schedule(slot.Add(-time.Nanosecond), slot.Add(30*time.Second)) || len(restarted.state.Pending) != 1 || restarted.state.Pending[0].ID != id {
		t.Fatal("restart duplicated report")
	}
	if restarted.state.Devices[opts.DeviceID].LatestTelemetry.Sequence != 1 {
		t.Fatal("latest reading not persisted")
	}
	if !LatestReportSlot(slot.Add(time.Hour), slot.Add(time.Hour+time.Minute)).IsZero() {
		t.Fatal("replayed missed slot")
	}
	if got := LatestReportSlot(slot, localTime("2026-11-07 21:01:00")); !got.Equal(localTime("2026-11-07 21:00:00")) {
		t.Fatal(got)
	}
	if !LatestReportSlot(slot.Add(time.Hour), slot).IsZero() {
		t.Fatal("clock rollback generated report")
	}
}

func TestLegacyReportsDiscardedAtStartup(t *testing.T) {
	opts := reportOptions()
	now := localTime("2026-11-07 10:00:00")
	store := &memoryStore{}
	worker, err := NewWorker(opts, store, notifierFunc(nil), testLogger(), now)
	if err != nil {
		t.Fatal(err)
	}
	packet := testTelemetry(20)
	worker.enqueue(Event{Kind: TelemetryReport, DeviceID: opts.DeviceID, CreatedAt: now, Telemetry: &packet, WaterRequired: boolPointer(true)})
	if !worker.save() {
		t.Fatal("save")
	}
	restarted, err := NewWorker(opts, store, notifierFunc(nil), testLogger(), now)
	if err != nil || len(restarted.state.Pending) != 0 {
		t.Fatal("legacy receive-triggered report retained", err)
	}
}
