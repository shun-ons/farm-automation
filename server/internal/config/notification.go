package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/alerts"
	"github.com/shun-ons/farm-automation/server/internal/domain"
)

type Notification struct {
	Enabled        bool
	WebhookURL     string
	StatePath      string
	RequestTimeout time.Duration
	Options        alerts.Options
}

func LoadNotification() (Notification, error) {
	cfg := Notification{StatePath: "./data/alert_state.json", RequestTimeout: 10 * time.Second,
		Options: alerts.Options{DeviceID: "field-node-01", Monitoring: true, ExpectedInterval: 8 * time.Hour,
			OfflineGrace: 2 * time.Hour, CheckInterval: 10 * time.Minute, DryThreshold: 30, RecoverThreshold: 40, WaterThresholdMV: domain.SoilDryThreshold3V3, ReportMaxAge: 15 * time.Minute}}
	var err error
	if value, ok := os.LookupEnv("DISCORD_NOTIFICATIONS_ENABLED"); ok {
		cfg.Enabled, err = strconv.ParseBool(value)
		if err != nil {
			return cfg, errors.New("invalid DISCORD_NOTIFICATIONS_ENABLED")
		}
	}
	// Disabled notifications must not impose new configuration requirements on LoRa.
	if !cfg.Enabled {
		return cfg, nil
	}
	cfg.WebhookURL = os.Getenv("DISCORD_WEBHOOK_URL")
	if cfg.WebhookURL == "" {
		return cfg, errors.New("DISCORD_WEBHOOK_URL is required when notifications are enabled")
	}
	for _, entry := range []struct {
		name string
		dest *bool
	}{
		{"DEVICE_MONITORING_ENABLED", &cfg.Options.Monitoring}, {"SOIL_ALERT_ENABLED", &cfg.Options.SoilEnabled},
		{"TELEMETRY_NOTIFICATIONS_ENABLED", &cfg.Options.ReportEnabled},
	} {
		if value, ok := os.LookupEnv(entry.name); ok {
			*entry.dest, err = strconv.ParseBool(value)
			if err != nil {
				return cfg, fmt.Errorf("invalid %s", entry.name)
			}
		}
	}
	for _, entry := range []struct {
		name      string
		dest      *time.Duration
		allowZero bool
	}{
		{"DEVICE_EXPECTED_INTERVAL", &cfg.Options.ExpectedInterval, false},
		{"DEVICE_OFFLINE_GRACE", &cfg.Options.OfflineGrace, true},
		{"DEVICE_CHECK_INTERVAL", &cfg.Options.CheckInterval, false},
		{"SOIL_DRY_REMINDER_INTERVAL", &cfg.Options.ReminderInterval, true},
		{"DISCORD_REQUEST_TIMEOUT", &cfg.RequestTimeout, false},
		{"TELEMETRY_REPORT_MAX_AGE", &cfg.Options.ReportMaxAge, false},
	} {
		if value, ok := os.LookupEnv(entry.name); ok {
			if entry.allowZero && value == "0" {
				value = "0s"
			}
			*entry.dest, err = time.ParseDuration(value)
			if err != nil || *entry.dest < 0 || (*entry.dest == 0 && !entry.allowZero) {
				return cfg, fmt.Errorf("invalid %s", entry.name)
			}
		}
	}
	if cfg.Options.ExpectedInterval > time.Duration(math.MaxInt64)-cfg.Options.OfflineGrace {
		return cfg, errors.New("device monitoring interval overflow")
	}
	for _, entry := range []struct {
		name string
		dest *float64
	}{
		{"SOIL_DRY_THRESHOLD", &cfg.Options.DryThreshold}, {"SOIL_RECOVER_THRESHOLD", &cfg.Options.RecoverThreshold},
		{"SOIL_CALIBRATION_DRY_MV", &cfg.Options.CalibrationDryMV}, {"SOIL_CALIBRATION_WET_MV", &cfg.Options.CalibrationWetMV},
	} {
		if value, ok := os.LookupEnv(entry.name); ok {
			*entry.dest, err = strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(*entry.dest) || math.IsInf(*entry.dest, 0) {
				return cfg, fmt.Errorf("invalid %s", entry.name)
			}
		}
	}
	if cfg.Options.DryThreshold < 0 || cfg.Options.RecoverThreshold > 100 || cfg.Options.DryThreshold >= cfg.Options.RecoverThreshold {
		return cfg, errors.New("soil thresholds must satisfy 0 <= dry < recover <= 100")
	}
	if cfg.Options.SoilEnabled {
		_, drySet := os.LookupEnv("SOIL_CALIBRATION_DRY_MV")
		_, wetSet := os.LookupEnv("SOIL_CALIBRATION_WET_MV")
		if !drySet || !wetSet || cfg.Options.CalibrationDryMV < 0 || cfg.Options.CalibrationWetMV < 0 || cfg.Options.CalibrationDryMV == cfg.Options.CalibrationWetMV {
			return cfg, errors.New("soil alerts require distinct non-negative SOIL_CALIBRATION_DRY_MV and SOIL_CALIBRATION_WET_MV")
		}
	}
	if value, ok := os.LookupEnv("ALERT_DEVICE_ID"); ok {
		cfg.Options.DeviceID = value
	}
	id := cfg.Options.DeviceID
	if len(id) < 1 || len(id) > 32 {
		return cfg, errors.New("invalid ALERT_DEVICE_ID")
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return cfg, errors.New("invalid ALERT_DEVICE_ID")
		}
	}
	if value, ok := os.LookupEnv("ALERT_STATE_PATH"); ok {
		if value == "" {
			return cfg, errors.New("ALERT_STATE_PATH must not be empty")
		}
		cfg.StatePath = value
	}
	cfg.StatePath, err = filepath.Abs(cfg.StatePath)
	return cfg, err
}
