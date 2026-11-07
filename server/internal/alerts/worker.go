package alerts

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/domain"
)

type Notifier interface {
	Send(context.Context, Event) error
}

type deliveryFailure interface {
	error
	Permanent() bool
	RetryDelay() time.Duration
}

type observation struct {
	telemetry domain.Telemetry
	at        time.Time
}
type deliveryResult struct {
	event Event
	err   error
}

type Worker struct {
	opts     Options
	store    StateStore
	notifier Notifier
	logger   *slog.Logger
	state    State
	input    chan observation
	failed   atomic.Bool
}

func NewWorker(opts Options, store StateStore, notifier Notifier, logger *slog.Logger, now time.Time) (*Worker, error) {
	state, err := store.Load()
	if err != nil {
		return nil, err
	}
	if state.Devices[opts.DeviceID] == nil {
		state.Devices[opts.DeviceID] = &DeviceState{MonitoringSince: now, LastSuccess: make(map[Kind]time.Time)}
	}
	kept := state.Pending[:0]
	for _, event := range state.Pending {
		if event.Kind == TelemetryReport {
			// Old receive-triggered reports must not escape outside a scheduled slot.
			if opts.ReportEnabled && !event.ScheduledAt.IsZero() {
				kept = append(kept, event)
			}
			continue
		}
		soil := event.Kind == SoilDry || event.Kind == SoilRecovered
		if (soil && opts.SoilEnabled) || (!soil && opts.Monitoring) {
			kept = append(kept, event)
		}
	}
	state.Pending = kept
	if err := store.Save(state); err != nil {
		return nil, err
	}
	return &Worker{opts: opts, store: store, notifier: notifier, logger: logger, state: state, input: make(chan observation, 64)}, nil
}

// Observe never performs disk or network I/O, and never waits for the worker.
// Overflow disables notification evaluation instead of silently missing a transition.
func (w *Worker) Observe(t domain.Telemetry, at time.Time) {
	if w.failed.Load() || t.DeviceID != w.opts.DeviceID {
		return
	}
	select {
	case w.input <- observation{t, at}:
	default:
		if w.failed.CompareAndSwap(false, true) {
			w.logger.Error("alert input queue full; notifications disabled; ACK continues", "component", "alerts")
		}
	}
}

func (w *Worker) save() bool {
	if err := w.store.Save(w.state); err != nil {
		w.failed.Store(true)
		w.logger.Error("alert state save failed; notifications disabled; ACK continues", "component", "alerts", "error", err)
		return false
	}
	return true
}

func (w *Worker) schedule(after, now time.Time) bool {
	device := w.state.Devices[w.opts.DeviceID]
	if event := ScheduledReport(device, w.opts.DeviceID, after, now, w.opts); event != nil {
		return w.enqueue(*event) && w.save()
	}
	return true
}

func sameFamily(a, b Kind) bool {
	return a == TelemetryReport && b == TelemetryReport || (a == SoilDry || a == SoilRecovered) && (b == SoilDry || b == SoilRecovered) ||
		(a == DeviceOffline || a == DeviceOnline) && (b == DeviceOffline || b == DeviceOnline)
}

func (w *Worker) enqueue(event Event) bool {
	for _, pending := range w.state.Pending {
		if pending.DeviceID == event.DeviceID && pending.Kind == event.Kind && event.Kind != TelemetryReport {
			return true
		}
	}
	// Supersede unsent alerts from the same family, so a stale warning cannot
	// arrive after recovery (or an obsolete recovery after a new warning).
	kept := w.state.Pending[:0]
	for _, pending := range w.state.Pending {
		if pending.DeviceID != event.DeviceID || !sameFamily(pending.Kind, event.Kind) {
			kept = append(kept, pending)
		}
	}
	w.state.Pending = kept
	if len(w.state.Pending) >= MaxPending {
		w.logger.Error("alert pending queue full; notifications disabled", "component", "alerts")
		w.failed.Store(true)
		return false
	}
	event.ID = rand.Text()
	w.state.Pending = append(w.state.Pending, event)
	return true
}

func (w *Worker) expire(now time.Time) bool {
	changed := false
	kept := w.state.Pending[:0]
	for _, event := range w.state.Pending {
		if now.Sub(event.CreatedAt) >= MaxEventAge {
			w.logger.Warn("alert expired", "event_id", event.ID, "kind", event.Kind)
			changed = true
		} else {
			kept = append(kept, event)
		}
	}
	w.state.Pending = kept
	return changed
}

func retryBackoff(attempt int) time.Duration {
	if attempt > 10 {
		attempt = 10
	}
	delay := time.Second * time.Duration(1<<uint(attempt))
	if delay > 15*time.Minute {
		return 15 * time.Minute
	}
	return delay
}

func (w *Worker) complete(result deliveryResult, now time.Time) bool {
	var failure deliveryFailure
	permanent := errors.As(result.err, &failure) && failure.Permanent()
	for i := range w.state.Pending {
		event := &w.state.Pending[i]
		if event.ID != result.event.ID {
			continue
		}
		if result.err == nil {
			w.state.Devices[event.DeviceID].LastSuccess[event.Kind] = now
			w.state.Pending = append(w.state.Pending[:i], w.state.Pending[i+1:]...)
			return false
		}
		event.Attempts++
		if permanent || event.Attempts >= 8 {
			event.Blocked = true
			w.logger.Error("alert retries stopped; check webhook configuration and pending state", "event_id", event.ID)
			return permanent
		}
		delay := retryBackoff(event.Attempts)
		if failure != nil && failure.RetryDelay() > delay {
			delay = failure.RetryDelay()
		}
		event.NextAttempt = now.Add(delay)
		return false
	}
	return permanent
}

func (w *Worker) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer w.failed.Store(true)
	checks := time.NewTicker(w.opts.CheckInterval)
	defer checks.Stop()
	deliveryTick := time.NewTicker(time.Second)
	defer deliveryTick.Stop()
	jobs := make(chan Event)
	results := make(chan deliveryResult, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-jobs:
				w.logger.Info("Discord notification attempt", "event_id", event.ID, "kind", event.Kind)
				err := w.notifier.Send(ctx, event)
				if err != nil {
					w.logger.Warn("Discord notification failed", "event_id", event.ID, "error", err)
				} else {
					w.logger.Info("Discord notification succeeded", "event_id", event.ID, "kind", event.Kind)
				}
				select {
				case results <- deliveryResult{event, err}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-done }()
	busy := false
	// Allow the current scheduled minute on startup, but never replay earlier
	// slots missed while stopped. Persisted LastReportSlot covers same-minute restarts.
	reportCursor := time.Now().Truncate(time.Minute).Add(-time.Nanosecond)
	for !w.failed.Load() {
		now := time.Now()
		if !w.schedule(reportCursor, now) {
			return
		}
		if now.After(reportCursor) {
			reportCursor = now
		}
		if w.expire(now) && !w.save() {
			return
		}
		var dispatch chan Event
		var next Event
		if !busy && !w.state.DeliveryStopped && !now.Before(w.state.DeliveryAfter) {
			for _, event := range w.state.Pending {
				if !event.Blocked && !now.Before(event.NextAttempt) {
					dispatch, next = jobs, event
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case item := <-w.input:
			device := w.state.Devices[w.opts.DeviceID]
			for _, event := range Evaluate(device, item.telemetry, item.at, w.opts) {
				if !w.enqueue(event) {
					return
				}
			}
			if !w.save() {
				return
			}
		case now := <-checks.C:
			device := w.state.Devices[w.opts.DeviceID]
			if event := CheckOffline(device, w.opts.DeviceID, now, w.opts); event != nil {
				if !w.enqueue(*event) || !w.save() {
					return
				}
			}
		case <-deliveryTick.C:
		case dispatch <- next:
			busy = true
		case result := <-results:
			busy = false
			var failure deliveryFailure
			if errors.As(result.err, &failure) && failure.RetryDelay() > 0 {
				w.state.DeliveryAfter = time.Now().Add(failure.RetryDelay())
			}
			w.state.DeliveryStopped = w.complete(result, time.Now()) || w.state.DeliveryStopped
			if !w.save() {
				return
			}
		}
	}
}
