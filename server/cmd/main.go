package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
	"github.com/shun-ons/farm-automation/server/internal/lora"
	"github.com/shun-ons/farm-automation/server/internal/service"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("server stopped", "component", "server", "error", err)
		os.Exit(1)
	}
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
	cfg, err := loadSerialConfig()
	if err != nil {
		return fmt.Errorf("load serial config: %w", err)
	}
	client, err := lora.OpenSerialClient(cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, client.Close()) }()
	telemetryService, err := service.NewTelemetryService(client, slog.Default(), domain.SoilDryThreshold3V3)
	if err != nil {
		return err
	}
	slog.Info("server started", "component", "server", "device", cfg.DevicePath,
		"baud_rate", cfg.BaudRate, "uart", "8N1")
	return telemetryService.Run(ctx)
}
