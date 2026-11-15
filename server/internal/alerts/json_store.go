package alerts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type StateStore interface {
	Load() (State, error)
	Save(State) error
}

type JSONStore struct{ Path string }

func (s JSONStore) Load() (State, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return NewState(), nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read alert state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, errors.New("invalid alert state JSON; evaluation disabled")
	}
	if state.Version != 1 || state.Devices == nil || len(state.Pending) > MaxPending {
		return State{}, errors.New("invalid alert state schema; evaluation disabled")
	}
	for id, device := range state.Devices {
		if id == "" || device == nil || device.MonitoringSince.IsZero() ||
			(device.SoilState != "" && device.SoilState != "NORMAL" && device.SoilState != "DRY") {
			return State{}, errors.New("invalid device state; evaluation disabled")
		}
		if device.LastSuccess == nil {
			device.LastSuccess = make(map[Kind]time.Time)
		}
		if device.LastReportTelemetry != nil && (device.LastReportTelemetry.Validate() != nil || device.LastReportTelemetry.DeviceID != id || device.LastReportAt.IsZero()) {
			return State{}, errors.New("invalid report state; evaluation disabled")
		}
		if device.LatestTelemetry != nil && (device.LatestTelemetry.Validate() != nil || device.LatestTelemetry.DeviceID != id || device.LastSeen.IsZero()) {
			return State{}, errors.New("invalid latest telemetry; evaluation disabled")
		}
	}
	ids := make(map[string]bool)
	for _, event := range state.Pending {
		if event.ID == "" || ids[event.ID] || event.CreatedAt.IsZero() || event.Attempts < 0 || state.Devices[event.DeviceID] == nil ||
			(event.Kind != SoilDry && event.Kind != SoilRecovered && event.Kind != DeviceOffline && event.Kind != DeviceOnline && event.Kind != TelemetryReport) {
			return State{}, errors.New("invalid pending event; evaluation disabled")
		}
		if event.Kind == TelemetryReport && ((event.Telemetry != nil && event.Telemetry.Validate() != nil) ||
			(event.WaterRequired != nil && event.Telemetry == nil) || (event.ScheduledAt.IsZero() && (event.Telemetry == nil || event.WaterRequired == nil))) {
			return State{}, errors.New("invalid pending report; evaluation disabled")
		}
		ids[event.ID] = true
	}
	return state, nil
}

func (s JSONStore) Save(state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode alert state: %w", err)
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create alert directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".alert-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(0600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), s.Path); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
