package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/alerts"
	"github.com/shun-ons/farm-automation/server/internal/domain"
)

func TestDiscordPayload(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.URL.Query().Get("wait") != "true" || r.URL.Query().Get("thread_id") != "123" {
			t.Error("invalid request", r.Method, r.URL.RawQuery)
		}
		var payload struct {
			Content         string
			AllowedMentions struct{ Parse []string } `json:"allowed_mentions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.AllowedMentions.Parse == nil || len(payload.AllowedMentions.Parse) != 0 {
			t.Error("mentions must be explicitly disabled")
		}
		if !strings.Contains(payload.Content, "テスト通知") || !strings.Contains(payload.Content, "JST") {
			t.Error(payload.Content)
		}
		w.WriteHeader(200)
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()
	discord, err := NewDiscord(server.URL+"/secret?thread_id=123&wait=false", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	discord.client = server.Client()
	if err := discord.Send(context.Background(), alerts.Event{ID: "test-id", Kind: alerts.Test, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

func TestMeasurementReportContent(t *testing.T) {
	for _, needed := range []bool{true, false} {
		event := alerts.Event{Kind: alerts.TelemetryReport, DeviceID: "field-node-01", CreatedAt: time.Now(), ScheduledAt: time.Now(), LastSeen: time.Now(),
			WaterRequired: &needed, Threshold: 2100, Telemetry: &domain.Telemetry{Sequence: 3, SoilMoisture: 2500, Temperature: 20, Humidity: 60}}
		message := Content(event)
		want := "現時点では水やり不要です"
		if needed {
			want = "水やりが必要です"
		}
		for _, text := range []string{want, "2500.0 mV", "2100 mV以上", "sequence: 3", "試験用しきい値", "JST", "通知予定:", "最終受信:"} {
			if !strings.Contains(message, text) {
				t.Fatalf("missing %s in %s", text, message)
			}
		}
	}
}

func TestScheduledReportWithoutFreshData(t *testing.T) {
	for _, hasData := range []bool{false, true} {
		event := alerts.Event{Kind: alerts.TelemetryReport, ScheduledAt: time.Now(), CreatedAt: time.Now()}
		if hasData {
			event.Telemetry = &domain.Telemetry{SoilMoisture: 2500}
			event.LastSeen = time.Now().Add(-time.Hour)
		}
		message := Content(event)
		if !strings.Contains(message, "判定できません") || strings.Contains(message, "判定: 水やりが必要") || strings.Contains(message, "判定: 現時点では水やり不要") {
			t.Fatal(message)
		}
		if hasData && !strings.Contains(message, "参考・最終測定") {
			t.Fatal(message)
		}
	}
}

func TestDiscordFailures(t *testing.T) {
	for _, status := range []int{204, 400, 401, 403, 404, 429, 500, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if status == 429 {
					w.Header().Set("Retry-After", "12.5")
				}
				w.WriteHeader(status)
				fmt.Fprint(w, `{"retry_after":8,"message":"secret-token"}`)
			}))
			defer server.Close()
			discord, _ := NewDiscord(server.URL+"/secret-token", time.Second)
			discord.client = server.Client()
			err := discord.Send(context.Background(), alerts.Event{Kind: alerts.Test})
			if status == 204 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			failure, ok := err.(*DeliveryError)
			if !ok || strings.Contains(err.Error(), "secret-token") {
				t.Fatal(err)
			}
			if failure.Permanent() != (status < 500 && status != 429) {
				t.Fatal(failure)
			}
			if status == 429 && failure.RetryDelay() != 12500*time.Millisecond {
				t.Fatal(failure.Delay)
			}
		})
	}
}

func TestTimeoutAndSecretRedaction(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	discord, _ := NewDiscord(server.URL+"/secret-token", time.Second)
	discord.client = server.Client()
	discord.client.Timeout = 20 * time.Millisecond
	err := discord.Send(context.Background(), alerts.Event{Kind: alerts.Test})
	if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), server.URL) {
		t.Fatal(err)
	}
	server.Close()
	err = discord.Send(context.Background(), alerts.Event{Kind: alerts.Test})
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"", "http://discord.com/secret-token", "https://user:secret-token@discord.com/a", "%secret-token"} {
		if _, err := NewDiscord(endpoint, time.Second); err == nil || strings.Contains(err.Error(), "secret-token") {
			t.Fatal(err)
		}
	}
}

func TestRetryDelayAndContent(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, tt := range []struct {
		header string
		body   float64
		want   time.Duration
	}{
		{"", 2.5, 2500 * time.Millisecond}, {"5", 2, 5 * time.Second},
		{now.Add(time.Minute).Format(http.TimeFormat), 1, time.Minute}, {"invalid", 0, time.Second},
	} {
		if got := retryDelay(tt.header, tt.body, now); got != tt.want {
			t.Fatalf("delay %v want %v", got, tt.want)
		}
	}
	index := 28.0
	for _, kind := range []alerts.Kind{alerts.SoilDry, alerts.SoilRecovered, alerts.DeviceOffline, alerts.DeviceOnline, alerts.Test} {
		event := alerts.Event{Kind: kind, DeviceID: "field-node-01", CreatedAt: now, ID: "id"}
		if strings.Contains(Content(event), "含水率") {
			t.Fatal("uncalibrated percentage claim")
		}
		if kind == alerts.DeviceOffline && !strings.Contains(Content(event), "初回データ未受信") {
			t.Fatal(Content(event))
		}
	}
	event := alerts.Event{Kind: alerts.SoilDry, SoilIndex: &index, Telemetry: nil, DeviceID: strings.Repeat("🌱", 3000)}
	if len([]rune(Content(event))) > 900 {
		t.Fatal("content too long")
	}
}
