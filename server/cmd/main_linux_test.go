package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
	"golang.org/x/sys/unix"
)

func configEnv(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"LORA_DEVICE": "/dev/ttyUSB0", "LORA_BAUD_RATE": "9600",
		"LORA_READ_TIMEOUT": "100ms", "LORA_PARTIAL_TIMEOUT": "2s", "LORA_WRITE_TIMEOUT": "2s",
	} {
		t.Setenv(key, value)
	}
}

func TestLoadSerialConfig(t *testing.T) {
	configEnv(t)
	for _, key := range []string{"LORA_BAUD_RATE", "LORA_READ_TIMEOUT", "LORA_PARTIAL_TIMEOUT", "LORA_WRITE_TIMEOUT"} {
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := loadSerialConfig()
	if err != nil || cfg.BaudRate != 9600 || cfg.ReadTimeout != 100*time.Millisecond ||
		cfg.PartialTimeout != 2*time.Second || cfg.WriteTimeout != 2*time.Second {
		t.Fatalf("defaults = %+v, %v", cfg, err)
	}
	t.Setenv("LORA_BAUD_RATE", "115200")
	t.Setenv("LORA_READ_TIMEOUT", "20ms")
	t.Setenv("LORA_PARTIAL_TIMEOUT", "3s")
	t.Setenv("LORA_WRITE_TIMEOUT", "1s")
	cfg, err = loadSerialConfig()
	if err != nil || cfg.BaudRate != 115200 || cfg.ReadTimeout != 20*time.Millisecond ||
		cfg.PartialTimeout != 3*time.Second || cfg.WriteTimeout != time.Second {
		t.Fatalf("overrides = %+v, %v", cfg, err)
	}
}

func TestLoadSerialConfigInvalid(t *testing.T) {
	for _, tt := range []struct{ key, value string }{
		{"LORA_DEVICE", ""}, {"LORA_DEVICE", " "}, {"LORA_BAUD_RATE", "bad"},
		{"LORA_BAUD_RATE", "0"}, {"LORA_BAUD_RATE", "12345"}, {"LORA_BAUD_RATE", ""},
		{"LORA_READ_TIMEOUT", "0s"}, {"LORA_PARTIAL_TIMEOUT", "-1s"},
		{"LORA_WRITE_TIMEOUT", "bad"}, {"LORA_READ_TIMEOUT", ""},
	} {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			configEnv(t)
			t.Setenv(tt.key, tt.value)
			if _, err := loadSerialConfig(); err == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
}

func TestRunWithPTY(t *testing.T) {
	t.Setenv("DISCORD_NOTIFICATIONS_ENABLED", "false")
	runWithPTY(t)
}

func TestCorruptAlertStateDoesNotStopACK(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISCORD_NOTIFICATIONS_ENABLED", "true")
	t.Setenv("DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/test/unused")
	t.Setenv("SOIL_ALERT_ENABLED", "false")
	t.Setenv("ALERT_STATE_PATH", path)
	runWithPTY(t)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{broken" {
		t.Fatal("corrupt state was reset", err)
	}
}

func TestNotifyTestSkipsSerial(t *testing.T) {
	t.Setenv("LORA_DEVICE", "")
	t.Setenv("DISCORD_NOTIFICATIONS_ENABLED", "true")
	t.Setenv("DISCORD_WEBHOOK_URL", "http://invalid.example/secret")
	err := execute(context.Background(), []string{"--notify-test"})
	if err == nil || !strings.Contains(err.Error(), "HTTPS required") || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	if err := execute(context.Background(), []string{"--bad"}); err == nil {
		t.Fatal("unknown flag accepted")
	}
}

func runWithPTY(t *testing.T) {
	t.Helper()
	configEnv(t)
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	defer master.Close()
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/dev/pts/%d", number)
	t.Setenv("LORA_DEVICE", path)
	// Keep the slave open and raw before injecting packets, avoiding startup races.
	slave, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(slave)
	settings := &unix.Termios{Cflag: unix.B9600 | unix.CS8 | unix.CLOCAL | unix.CREAD}
	settings.Cc[unix.VMIN] = 1
	if err := unix.IoctlSetTermios(slave, unix.TCSETS, settings); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	if err := master.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(master)
	for _, tt := range []struct {
		device string
		seq    uint32
		status string
	}{
		{"field-node-01", 1, "ok"}, {"bad.id", 2, "error"}, {"field-node-01", 3, "ok"},
	} {
		// Malformed JSON and sequence zero must not produce extra ACKs.
		prefix := "{\n"
		if tt.seq == 1 {
			prefix += `{"type":"telemetry","device_id":"field-node-01","sequence":0,"soil_moisture":0,"temperature":0,"humidity":0}` + "\n"
		}
		packet := domain.Telemetry{Type: "telemetry", DeviceID: tt.device, Sequence: tt.seq,
			SoilMoisture: 2500, Temperature: 25, Humidity: 60}
		payload, err := json.Marshal(packet)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := master.Write([]byte(prefix + string(payload) + "\r\n")); err != nil {
			t.Fatal(err)
		}
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var ack domain.Response
		if err := json.Unmarshal(line, &ack); err != nil {
			t.Fatal(err)
		}
		if ack.Type != "ack" || ack.Sequence != tt.seq || ack.Status != tt.status || ack.WaterRequired != (tt.status == "ok") ||
			(tt.status == "error" && ack.Message != "invalid telemetry") {
			t.Fatalf("ACK = %+v; want sequence=%d status=%s", ack, tt.seq, tt.status)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run canceled: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("run did not stop")
	}
}

func TestRunStartupFailure(t *testing.T) {
	configEnv(t)
	for _, path := range []string{"", "/does-not-exist", "/dev/null"} {
		t.Setenv("LORA_DEVICE", path)
		if err := run(context.Background()); err == nil {
			t.Fatalf("startup with %q succeeded", path)
		}
	}
}
