package alerts

import "time"

var japanTime = time.FixedZone("JST", 9*60*60)

// LatestReportSlot returns only the latest crossed slot. It never builds a
// backlog of reports when a process is suspended or the clock jumps forward.
func LatestReportSlot(after, now time.Time) time.Time {
	local := now.In(japanTime)
	var latest time.Time
	for _, days := range []int{-1, 0} {
		day := local.AddDate(0, 0, days)
		for _, hour := range []int{8, 12, 21} {
			slot := time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, japanTime)
			if slot.After(after) && !slot.After(now) && slot.After(latest) {
				latest = slot
			}
		}
	}
	return latest
}

// ScheduledReport is independent of telemetry arrival. LastReportSlot is saved
// with the pending event before delivery, preventing duplicates after restart.
func ScheduledReport(device *DeviceState, deviceID string, after, now time.Time, opts Options) *Event {
	if !opts.ReportEnabled {
		return nil
	}
	slot := LatestReportSlot(after, now)
	if slot.IsZero() || !slot.After(device.LastReportSlot) {
		return nil
	}
	device.LastReportSlot = slot
	event := &Event{Kind: TelemetryReport, DeviceID: deviceID, CreatedAt: now, ScheduledAt: slot,
		LastSeen: device.LastSeen, Telemetry: device.LatestTelemetry, Threshold: opts.WaterThresholdMV}
	if event.Telemetry != nil && event.Telemetry.Validate() == nil && !event.LastSeen.IsZero() &&
		!event.LastSeen.After(now) && now.Sub(event.LastSeen) < opts.ReportMaxAge {
		waterRequired := event.Telemetry.SoilMoisture >= opts.WaterThresholdMV
		event.WaterRequired = &waterRequired
	}
	return event
}
