package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
	"github.com/shun-ons/farm-automation/server/internal/lora"
)

type TelemetryService struct {
	client         lora.Client
	logger         *slog.Logger
	dryThresholdMV float64
	observer       TelemetryObserver
}

// TelemetryObserver must enqueue without waiting for disk or network I/O.
type TelemetryObserver interface {
	Observe(domain.Telemetry, time.Time)
}

// SetTelemetryObserver is configured before starting Run.
func (s *TelemetryService) SetTelemetryObserver(observer TelemetryObserver) { s.observer = observer }

func NewTelemetryService(client lora.Client, logger *slog.Logger, dryThresholdMV float64) (*TelemetryService, error) {
	if client == nil {
		return nil, errors.New("client is required")
	}
	if logger == nil {
		return nil, errors.New("logger is required")
	}

	if dryThresholdMV <= 0 || math.IsNaN(dryThresholdMV) || math.IsInf(dryThresholdMV, 0) {
		return nil, errors.New("soil dry threshold must be a positive finite value in mV")
	}

	return &TelemetryService{
		client:         client,
		logger:         logger,
		dryThresholdMV: dryThresholdMV,
	}, nil
}

func (s *TelemetryService) HandlePayload(ctx context.Context, payload []byte) error {
	receivedAt := time.Now()
	telemetry, err := lora.DecodeTelemetry(payload)
	if err != nil {
		s.logger.Error("failed to decode telemetry", "error", err)
		return err
	}

	validationErr := telemetry.Validate()
	if validationErr != nil {
		s.logger.Error("invalid telemetry data", "sequence", telemetry.Sequence, "error", validationErr)
		if telemetry.Sequence == 0 {
			return validationErr
		}
	} else {
		s.logger.Info("received telemetry data", "device_id", telemetry.DeviceID, "sequence", telemetry.Sequence, "soil_moisture", telemetry.SoilMoisture, "temperature", telemetry.Temperature, "humidity", telemetry.Humidity)
	}

	response := domain.Response{
		Type:          "ack",
		Sequence:      telemetry.Sequence,
		Status:        "ok",
		WaterRequired: validationErr == nil && telemetry.SoilMoisture >= s.dryThresholdMV,
	}
	if validationErr != nil {
		response.Status = "error"
		response.Message = "invalid telemetry"
	}

	responsePayload, err := lora.EncodeResponse(response)
	if err != nil {
		s.logger.Error("failed to encode response", "error", err)
		return err
	}

	if err := s.client.Send(ctx, responsePayload); err != nil {
		s.logger.Error("failed to send response", "error", err)
		return err
	}

	s.logger.Info("sent ACK", "sequence", response.Sequence, "status", response.Status, "water_required", response.WaterRequired)
	if validationErr == nil && s.observer != nil {
		s.observer.Observe(telemetry, receivedAt)
	}
	return validationErr
}

func (s *TelemetryService) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		payload, err := s.client.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("receive telemetry: %w", err)
		}

		err = s.HandlePayload(ctx, payload)
		if err != nil && ctx.Err() != nil {
			return nil
		}
	}
}
