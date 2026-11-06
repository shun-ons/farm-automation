package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type memoryStore struct {
	mu    sync.Mutex
	data  []byte
	fail  bool
	saved chan State
}

func (s *memoryStore) Load() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data) == 0 {
		return NewState(), nil
	}
	var state State
	err := json.Unmarshal(s.data, &state)
	return state, err
}

func (s *memoryStore) Save(state State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("disk full")
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	s.data = data
	if s.saved != nil {
		var copy State
		if err := json.Unmarshal(data, &copy); err != nil {
			return err
		}
		select {
		case s.saved <- copy:
		default:
		}
	}
	return nil
}

type notifierFunc func(context.Context, Event) error

func (f notifierFunc) Send(ctx context.Context, event Event) error { return f(ctx, event) }

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func awaitState(t *testing.T, saved <-chan State, predicate func(State) bool) State {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case state := <-saved:
			if predicate(state) {
				return state
			}
		case <-deadline.C:
			t.Fatal("state update not observed")
			return State{}
		}
	}
}

func TestPersistBeforeDeliveryAndSuccess(t *testing.T) {
	store := &memoryStore{saved: make(chan State, 32)}
	sent := make(chan Event, 1)
	notifier := notifierFunc(func(ctx context.Context, event Event) error {
		state, err := store.Load()
		if err != nil || len(state.Pending) != 1 || state.Pending[0].ID != event.ID {
			t.Error("event sent before durable enqueue")
		}
		sent <- event
		return nil
	})
	worker, err := NewWorker(testOptions(), store, notifier, testLogger(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); worker.Run(ctx) }()
	defer func() { cancel(); <-done }()
	worker.Observe(testTelemetry(20), time.Now())
	select {
	case event := <-sent:
		if event.Kind != SoilDry {
			t.Fatal(event)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not sent")
	}
	state := awaitState(t, store.saved, func(state State) bool {
		return len(state.Pending) == 0 && !state.Devices["field-node-01"].LastSuccess[SoilDry].IsZero()
	})
	if state.Devices["field-node-01"].SoilState != "DRY" {
		t.Fatal(state)
	}
}

func TestSlowDeliveryDoesNotBlockObservations(t *testing.T) {
	store := &memoryStore{saved: make(chan State, 32)}
	started := make(chan struct{})
	notifier := notifierFunc(func(ctx context.Context, event Event) error { close(started); <-ctx.Done(); return ctx.Err() })
	worker, err := NewWorker(testOptions(), store, notifier, testLogger(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); worker.Run(ctx) }()
	defer func() { cancel(); <-done }()
	now := time.Now()
	worker.Observe(testTelemetry(20), now)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("not started")
	}
	worker.Observe(testTelemetry(50), now.Add(time.Second))
	state := awaitState(t, store.saved, func(state State) bool { return state.Devices["field-node-01"].SoilState == "NORMAL" })
	if len(state.Pending) != 1 || state.Pending[0].Kind != SoilRecovered {
		t.Fatal("stale warning was retained", state.Pending)
	}
}

type fakeFailure struct {
	permanent bool
	delay     time.Duration
}

func (f fakeFailure) Error() string             { return "delivery failed" }
func (f fakeFailure) Permanent() bool           { return f.permanent }
func (f fakeFailure) RetryDelay() time.Duration { return f.delay }

func TestRetriesPersistIDsAndStop(t *testing.T) {
	for _, permanent := range []bool{true, false} {
		store := &memoryStore{}
		worker, err := NewWorker(testOptions(), store, notifierFunc(func(context.Context, Event) error { return nil }), testLogger(), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		event := Event{Kind: SoilDry, DeviceID: "field-node-01", CreatedAt: now}
		worker.enqueue(event)
		id := worker.state.Pending[0].ID
		for i := 1; i <= 8; i++ {
			worker.complete(deliveryResult{event: worker.state.Pending[0], err: fakeFailure{permanent, time.Minute}}, now)
			pending := worker.state.Pending[0]
			if pending.ID != id || pending.Attempts != i {
				t.Fatal(pending)
			}
			if pending.Blocked != (permanent || i == 8) {
				t.Fatal("wrong blocked state", pending)
			}
			if !permanent && i < 8 && pending.NextAttempt.Before(now.Add(time.Minute)) {
				t.Fatal("Retry-After ignored")
			}
			if permanent {
				break
			}
		}
		if !worker.save() {
			t.Fatal("save failed")
		}
		restored, err := NewWorker(testOptions(), store, worker.notifier, testLogger(), now)
		if err != nil || restored.state.Pending[0].ID != id || !restored.state.Pending[0].Blocked {
			t.Fatal("retry metadata lost", err)
		}
		if !restored.state.Devices["field-node-01"].LastSuccess[SoilDry].IsZero() {
			t.Fatal("failed notification marked successful")
		}
	}
}

func TestSupersededExpiredAndQueueOverflow(t *testing.T) {
	store := &memoryStore{}
	now := time.Now()
	worker, err := NewWorker(testOptions(), store, notifierFunc(func(context.Context, Event) error { return nil }), testLogger(), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []Kind{SoilDry, SoilDry, SoilRecovered} {
		worker.enqueue(Event{Kind: kind, DeviceID: "field-node-01", CreatedAt: now})
	}
	if len(worker.state.Pending) != 1 || worker.state.Pending[0].Kind != SoilRecovered {
		t.Fatal(worker.state.Pending)
	}
	if !worker.expire(now.Add(MaxEventAge)) || len(worker.state.Pending) != 0 {
		t.Fatal("expiry failed")
	}
	for i := 0; i < 65; i++ {
		worker.Observe(testTelemetry(20), now)
	}
	if !worker.failed.Load() {
		t.Fatal("overflow must disable evaluation")
	}
}

func TestDiskFailureDisablesEvaluation(t *testing.T) {
	store := &memoryStore{}
	worker, err := NewWorker(testOptions(), store, notifierFunc(func(context.Context, Event) error { t.Error("must not send after save failure"); return nil }), testLogger(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	store.fail = true
	worker.Observe(testTelemetry(20), time.Now())
	done := make(chan struct{})
	go func() { defer close(done); worker.Run(context.Background()) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not stop")
	}
	if !worker.failed.Load() {
		t.Fatal("evaluation not disabled")
	}
}

func TestDeliveryGateAndPendingSurviveRestart(t *testing.T) {
	for _, permanent := range []bool{false, true} {
		store := &memoryStore{saved: make(chan State, 32)}
		notifier := notifierFunc(func(context.Context, Event) error { return fakeFailure{permanent: permanent, delay: time.Hour} })
		worker, err := NewWorker(testOptions(), store, notifier, testLogger(), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		worker.enqueue(Event{Kind: SoilDry, DeviceID: "field-node-01", CreatedAt: time.Now()})
		if !worker.save() {
			t.Fatal("save")
		}
		id := worker.state.Pending[0].ID
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); worker.Run(ctx) }()
		state := awaitState(t, store.saved, func(state State) bool { return len(state.Pending) == 1 && state.Pending[0].Attempts == 1 })
		cancel()
		<-done
		if state.DeliveryStopped != permanent || state.DeliveryAfter.Before(time.Now().Add(59*time.Minute)) {
			t.Fatal("delivery gate not saved", state)
		}
		restarted, err := NewWorker(testOptions(), store, notifier, testLogger(), time.Now())
		if err != nil || restarted.state.Pending[0].ID != id || restarted.state.DeliveryStopped != permanent || !restarted.state.DeliveryAfter.Equal(state.DeliveryAfter) {
			t.Fatal("restart lost pending or throttle", err)
		}
	}
}

func TestDisabledFeaturesDiscardTheirPending(t *testing.T) {
	store := &memoryStore{}
	notifier := notifierFunc(func(context.Context, Event) error { return nil })
	worker, err := NewWorker(testOptions(), store, notifier, testLogger(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	worker.enqueue(Event{Kind: SoilDry, DeviceID: "field-node-01", CreatedAt: time.Now()})
	worker.enqueue(Event{Kind: DeviceOffline, DeviceID: "field-node-01", CreatedAt: time.Now()})
	if !worker.save() {
		t.Fatal("save")
	}
	opts := testOptions()
	opts.SoilEnabled = false
	opts.Monitoring = false
	restarted, err := NewWorker(opts, store, notifier, testLogger(), time.Now())
	if err != nil || len(restarted.state.Pending) != 0 {
		t.Fatal("disabled alerts replayed", err)
	}
}
