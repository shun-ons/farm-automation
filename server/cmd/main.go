package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/alerts"
	"github.com/shun-ons/farm-automation/server/internal/config"
	"github.com/shun-ons/farm-automation/server/internal/domain"
	"github.com/shun-ons/farm-automation/server/internal/lora"
	"github.com/shun-ons/farm-automation/server/internal/notify"
	"github.com/shun-ons/farm-automation/server/internal/service"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := execute(ctx, os.Args[1:]); err != nil {
		slog.Error("server stopped", "component", "server", "error", err)
		os.Exit(1)
	}
}

func execute(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("farm-server", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	test := flags.Bool("notify-test", false, "send one Discord test notification without LoRa")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return errors.New("usage: farm-server [--notify-test]")
	}
	if !*test {
		return run(ctx)
	}
	cfg, err := config.LoadNotification()
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return errors.New("--notify-test requires DISCORD_NOTIFICATIONS_ENABLED=true")
	}
	notifier, err := notify.NewDiscord(cfg.WebhookURL, cfg.RequestTimeout)
	if err != nil {
		return err
	}
	slog.Info("Discord test notification attempt", "component", "notify")
	err = notifier.Send(ctx, alerts.Event{ID: "test-" + strconv.FormatInt(time.Now().UnixNano(), 10), Kind: alerts.Test, DeviceID: cfg.Options.DeviceID, CreatedAt: time.Now()})
	if err != nil {
		return err
	}
	slog.Info("Discord test notification succeeded", "component", "notify")
	return nil
}

func loadSerialConfig() (lora.SerialConfig, error) {
	cfg := lora.SerialConfig{
		DevicePath: os.Getenv("LORA_DEVICE"), BaudRate: 9600,
		ReadTimeout: 100 * time.Millisecond, PartialTimeout: 2 * time.Second,
		WriteTimeout: 2 * time.Second,
	}
	if value, ok := os.LookupEnv("LORA_BAUD_RATE"); ok {
		baud, err := strconv.Atoi(value)
		if err != nil {
			return cfg, fmt.Errorf("LORA_BAUD_RATE: %w", err)
		}
		cfg.BaudRate = baud
	}
	for _, setting := range []struct {
		name string
		dest *time.Duration
	}{
		{"LORA_READ_TIMEOUT", &cfg.ReadTimeout},
		{"LORA_PARTIAL_TIMEOUT", &cfg.PartialTimeout},
		{"LORA_WRITE_TIMEOUT", &cfg.WriteTimeout},
	} {
		if value, ok := os.LookupEnv(setting.name); ok {
			duration, err := time.ParseDuration(value)
			if err != nil {
				return cfg, fmt.Errorf("%s: %w", setting.name, err)
			}
			*setting.dest = duration
		}
	}
	return cfg, cfg.Validate()
}

func run(ctx context.Context) (err error) {
	notificationConfig, err := config.LoadNotification()
	if err != nil {
		return fmt.Errorf("notification config: %w", err)
	}
	var notifier *notify.Discord
	if notificationConfig.Enabled {
		notifier, err = notify.NewDiscord(notificationConfig.WebhookURL, notificationConfig.RequestTimeout)
		if err != nil {
			return err
		}
	}
	cfg, err := loadSerialConfig()
	if err != nil {
		return fmt.Errorf("load serial config: %w", err)
	}
	client, err := lora.OpenSerialClient(cfg)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, client.Close()) }()
	dryThresholdMV := domain.SoilDryThreshold3V3
	telemetryService, err := service.NewTelemetryService(client, slog.Default(), dryThresholdMV)
	if err != nil {
		return err
	}

	if notifier != nil {
		// Reports use exactly the same mV threshold as the existing ACK decision.
		notificationConfig.Options.WaterThresholdMV = dryThresholdMV
		slog.Info("alert state path", "component", "alerts", "path", notificationConfig.StatePath)
		worker, workerErr := alerts.NewWorker(notificationConfig.Options, alerts.JSONStore{Path: notificationConfig.StatePath}, notifier, slog.Default(), time.Now())
		if workerErr != nil {
			slog.Error("notifications disabled; LoRa ACK continues", "component", "alerts", "error", workerErr)
		} else {
			workerCtx, cancel := context.WithCancel(ctx)
			done := make(chan struct{})
			go func() { defer close(done); worker.Run(workerCtx) }()
			defer func() { cancel(); <-done }()
			telemetryService.SetTelemetryObserver(worker)
		}
	}
	slog.Info("server started", "component", "server", "device", cfg.DevicePath,
		"baud_rate", cfg.BaudRate, "uart", "8N1")
	return telemetryService.Run(ctx)
}
