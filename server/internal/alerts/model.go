package alerts

import (
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
)

type Kind string

const (
	SoilDry         Kind = "SOIL_DRY"
	SoilRecovered   Kind = "SOIL_RECOVERED"
	DeviceOffline   Kind = "DEVICE_OFFLINE"
	DeviceOnline    Kind = "DEVICE_ONLINE"
	Test            Kind = "TEST"
	TelemetryReport Kind = "TELEMETRY_REPORT"
	MaxPending           = 128
	MaxEventAge          = 72 * time.Hour
)

type Options struct {
	DeviceID                                      string
	Monitoring                                    bool
	ExpectedInterval, OfflineGrace, CheckInterval time.Duration
	SoilEnabled                                   bool
	DryThreshold, RecoverThreshold                float64
	CalibrationDryMV, CalibrationWetMV            float64
	ReminderInterval                              time.Duration
	ReportEnabled                                 bool
	ReportMaxAge                                  time.Duration
	WaterThresholdMV                              float64
}

type Event struct {
	ID               string            `json:"event_id"`
	Kind             Kind              `json:"kind"`
	DeviceID         string            `json:"device_id"`
	CreatedAt        time.Time         `json:"created_at"`
	LastSeen         time.Time         `json:"last_seen"`
	Telemetry        *domain.Telemetry `json:"telemetry,omitempty"`
	SoilIndex        *float64          `json:"soil_index,omitempty"`
	Threshold        float64           `json:"threshold,omitempty"`
	ExpectedInterval time.Duration     `json:"expected_interval"`
	Attempts         int               `json:"attempts"`
	NextAttempt      time.Time         `json:"next_attempt"`
	Blocked          bool              `json:"blocked"`
	WaterRequired    *bool             `json:"water_required,omitempty"`
	ScheduledAt      time.Time         `json:"scheduled_at,omitempty"`
}

type DeviceState struct {
	MonitoringSince     time.Time          `json:"monitoring_since"`
	LastSeen            time.Time          `json:"last_seen"`
	SoilState           string             `json:"soil_state"`
	Offline             bool               `json:"offline_state"`
	LastSuccess         map[Kind]time.Time `json:"last_success"`
	LastReportTelemetry *domain.Telemetry  `json:"last_report_telemetry,omitempty"`
	LastReportAt        time.Time          `json:"last_report_at,omitempty"`
	LatestTelemetry     *domain.Telemetry  `json:"latest_telemetry,omitempty"`
	LastReportSlot      time.Time          `json:"last_report_slot,omitempty"`
}

type State struct {
	Version         int                     `json:"version"`
	Devices         map[string]*DeviceState `json:"devices"`
	Pending         []Event                 `json:"pending_notifications"`
	DeliveryStopped bool                    `json:"delivery_stopped"`
	DeliveryAfter   time.Time               `json:"delivery_after"`
}

func NewState() State {
	return State{Version: 1, Devices: make(map[string]*DeviceState), Pending: []Event{}}
}
