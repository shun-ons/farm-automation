package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func cleanEnv(t *testing.T) {
	t.Helper()
	t.Setenv("TELEMETRY_NOTIFICATIONS_ENABLED", "false")
	t.Setenv("TELEMETRY_REPORT_MAX_AGE", "15m")
	for _, name := range []string{"DISCORD_NOTIFICATIONS_ENABLED", "DISCORD_WEBHOOK_URL", "ALERT_STATE_PATH", "DISCORD_REQUEST_TIMEOUT", "ALERT_DEVICE_ID", "DEVICE_MONITORING_ENABLED", "DEVICE_EXPECTED_INTERVAL", "DEVICE_OFFLINE_GRACE", "DEVICE_CHECK_INTERVAL", "SOIL_ALERT_ENABLED", "SOIL_DRY_THRESHOLD", "SOIL_RECOVER_THRESHOLD", "SOIL_DRY_REMINDER_INTERVAL", "SOIL_CALIBRATION_DRY_MV", "SOIL_CALIBRATION_WET_MV"} {
		value, exists := os.LookupEnv(name)
		t.Cleanup(func() {
			if exists {
				os.Setenv(name, value)
			} else {
				os.Unsetenv(name)
			}
		})
		os.Unsetenv(name)
	}
}

func TestNotificationDefaultsAndDisabled(t *testing.T) {
	cleanEnv(t)
	cfg, err := LoadNotification()
	if err != nil || cfg.Enabled || cfg.Options.SoilEnabled || cfg.Options.ReminderInterval != 0 {
		t.Fatal(cfg, err)
	}
	t.Setenv("DISCORD_WEBHOOK_URL", "not-a-url-secret")
	t.Setenv("SOIL_DRY_THRESHOLD", "invalid")
	if _, err := LoadNotification(); err != nil {
		t.Fatal("disabled notifications broke LoRa", err)
	}
}

func TestNotificationConfig(t *testing.T) {
	cleanEnv(t)
	t.Setenv("DISCORD_NOTIFICATIONS_ENABLED", "true")
	t.Setenv("DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/test/secret-token")
	cfg, err := LoadNotification()
	if err != nil || cfg.RequestTimeout != 10*time.Second || cfg.Options.ExpectedInterval != 8*time.Hour || cfg.Options.CheckInterval != 10*time.Minute || !strings.HasPrefix(cfg.StatePath, "/") {
		t.Fatal(cfg.Options, err)
	}
	t.Setenv("SOIL_ALERT_ENABLED", "true")
	if _, err := LoadNotification(); err == nil {
		t.Fatal("calibration must be explicit")
	}
	t.Setenv("SOIL_CALIBRATION_DRY_MV", "2800")
	t.Setenv("SOIL_CALIBRATION_WET_MV", "1200")
	if _, err := LoadNotification(); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationInvalidConfig(t *testing.T) {
	for _, tt := range []struct{ name, value string }{
		{"DISCORD_NOTIFICATIONS_ENABLED", "oops"}, {"DISCORD_WEBHOOK_URL", ""},
		{"DEVICE_MONITORING_ENABLED", ""}, {"SOIL_ALERT_ENABLED", "bad"},
		{"TELEMETRY_NOTIFICATIONS_ENABLED", "bad"},
		{"TELEMETRY_REPORT_MAX_AGE", "0s"}, {"TELEMETRY_REPORT_MAX_AGE", "-1m"},
		{"DEVICE_EXPECTED_INTERVAL", "0s"}, {"DEVICE_EXPECTED_INTERVAL", "2562047h47m16s"}, {"DEVICE_OFFLINE_GRACE", "-1s"}, {"DEVICE_CHECK_INTERVAL", "0s"},
		{"SOIL_DRY_REMINDER_INTERVAL", "-1h"}, {"DISCORD_REQUEST_TIMEOUT", "0s"},
		{"SOIL_DRY_THRESHOLD", "40"}, {"SOIL_DRY_THRESHOLD", "NaN"}, {"SOIL_RECOVER_THRESHOLD", "101"},
		{"SOIL_CALIBRATION_WET_MV", "+Inf"}, {"ALERT_DEVICE_ID", "bad.id"}, {"ALERT_STATE_PATH", ""},
	} {
		t.Run(tt.name+tt.value, func(t *testing.T) {
			cleanEnv(t)
			t.Setenv("DISCORD_NOTIFICATIONS_ENABLED", "true")
			t.Setenv("DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/test/secret-token")
			t.Setenv(tt.name, tt.value)
			if _, err := LoadNotification(); err == nil || strings.Contains(err.Error(), "secret-token") {
				t.Fatal("invalid configuration accepted or leaked", tt.name, err)
			}
		})
	}
}

func TestMeasurementReportsDoNotRequireCalibration(t *testing.T) {
	cleanEnv(t)
	t.Setenv("DISCORD_NOTIFICATIONS_ENABLED", "true")
	t.Setenv("DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/test/example")
	t.Setenv("TELEMETRY_NOTIFICATIONS_ENABLED", "true")
	cfg, err := LoadNotification()
	if err != nil || !cfg.Options.ReportEnabled || cfg.Options.SoilEnabled || cfg.Options.WaterThresholdMV != 2100 {
		t.Fatal("invalid measurement report configuration", err)
	}
}
