package alerts

import (
	"math"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
)

// Evaluate mutates only the supplied state; timestamps and event IDs are supplied
// by the caller so transitions can be tested without I/O or a wall clock.
func Evaluate(device *DeviceState, t domain.Telemetry, now time.Time, opts Options) []Event {
	if t.Validate() != nil || (!device.LastSeen.IsZero() && now.Before(device.LastSeen)) {
		return nil
	}
	var events []Event
	if opts.Monitoring && device.Offline {
		events = append(events, Event{Kind: DeviceOnline})
	}
	device.Offline = false
	device.LastSeen = now
	if opts.ReportEnabled {
		duplicate := device.LastReportTelemetry != nil && *device.LastReportTelemetry == t && now.Sub(device.LastReportAt) < ReportDuplicateWindow
		if !duplicate {
			waterRequired := t.SoilMoisture >= opts.WaterThresholdMV
			events = append(events, Event{Kind: TelemetryReport, Telemetry: &t, WaterRequired: &waterRequired, Threshold: opts.WaterThresholdMV})
			device.LastReportTelemetry, device.LastReportAt = &t, now
		}
	}
	if opts.SoilEnabled {
		index := 100 * (t.SoilMoisture - opts.CalibrationDryMV) / (opts.CalibrationWetMV - opts.CalibrationDryMV)
		index = math.Max(0, math.Min(100, index))
		kind := Kind("")
		if device.SoilState != "DRY" && index <= opts.DryThreshold {
			device.SoilState, kind = "DRY", SoilDry
		} else if device.SoilState == "DRY" && index >= opts.RecoverThreshold {
			device.SoilState, kind = "NORMAL", SoilRecovered
		} else if device.SoilState == "" {
			device.SoilState = "NORMAL"
		} else if device.SoilState == "DRY" && opts.ReminderInterval > 0 {
			last := device.LastSuccess[SoilDry]
			if !last.IsZero() && now.Sub(last) >= opts.ReminderInterval {
				kind = SoilDry
			}
		}
		if kind != "" {
			threshold := opts.DryThreshold
			if kind == SoilRecovered {
				threshold = opts.RecoverThreshold
			}
			events = append(events, Event{Kind: kind, Telemetry: &t, SoilIndex: &index, Threshold: threshold})
		}
	}
	for i := range events {
		events[i].DeviceID, events[i].CreatedAt, events[i].LastSeen = t.DeviceID, now, now
	}
	return events
}

func CheckOffline(device *DeviceState, deviceID string, now time.Time, opts Options) *Event {
	if !opts.Monitoring || device.Offline {
		return nil
	}
	base := device.LastSeen
	if base.IsZero() {
		base = device.MonitoringSince
	}
	if !now.After(base.Add(opts.ExpectedInterval).Add(opts.OfflineGrace)) {
		return nil
	}
	device.Offline = true
	return &Event{Kind: DeviceOffline, DeviceID: deviceID, CreatedAt: now, LastSeen: device.LastSeen, ExpectedInterval: opts.ExpectedInterval}
}
