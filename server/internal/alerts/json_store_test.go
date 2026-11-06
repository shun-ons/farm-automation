package alerts

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatePersistenceAndPermissions(t *testing.T) {
	store := JSONStore{Path: filepath.Join(t.TempDir(), "data", "state.json")}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	state.Devices["field-node-01"] = &DeviceState{MonitoringSince: now, LastSeen: now, SoilState: "DRY", Offline: true, LastSuccess: map[Kind]time.Time{SoilDry: now}}
	state.Pending = []Event{{ID: "stable-id", Kind: SoilDry, DeviceID: "field-node-01", CreatedAt: now, Attempts: 2, NextAttempt: now.Add(time.Hour)}}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	device := loaded.Devices["field-node-01"]
	if !device.Offline || device.SoilState != "DRY" || !device.LastSuccess[SoilDry].Equal(now) || loaded.Pending[0].ID != "stable-id" || loaded.Pending[0].Attempts != 2 {
		t.Fatal(loaded)
	}
	for path, mode := range map[string]os.FileMode{store.Path: 0600, filepath.Dir(store.Path): 0700} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("%s mode: %v %v", path, info, err)
		}
	}
	if events := Evaluate(device, testTelemetry(20), now.Add(time.Minute), testOptions()); len(events) != 1 || events[0].Kind != DeviceOnline {
		t.Fatal("restart should recover communication but not repeat dry", events)
	}
	device.Offline = true
	if CheckOffline(device, "field-node-01", now.Add(24*time.Hour), testOptions()) != nil {
		t.Fatal("duplicate offline after restart")
	}
	if err := store.Save(loaded); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(store.Path), ".alert-*"))
	if len(files) != 0 {
		t.Fatal("temporary files leaked")
	}
}

func TestCorruptStateIsNotReset(t *testing.T) {
	for _, contents := range []string{"{", "null", `{"version":2,"devices":{}}`, `{"version":1,"devices":{"bad":null}}`, `{"version":1,"devices":{},"pending_notifications":[{}]}`} {
		store := JSONStore{Path: filepath.Join(t.TempDir(), "state.json")}
		if err := os.WriteFile(store.Path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(); err == nil {
			t.Fatal("accepted corrupt state", contents)
		}
		data, _ := os.ReadFile(store.Path)
		if string(data) != contents {
			t.Fatal("corrupt state was overwritten")
		}
	}
}
