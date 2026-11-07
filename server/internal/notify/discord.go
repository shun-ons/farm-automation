package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/alerts"
)

type DeliveryError struct {
	Status      int
	Delay       time.Duration
	IsPermanent bool
}

func (e *DeliveryError) Error() string {
	if e.Status == 0 {
		return "Discord request failed (network or timeout)"
	}
	return fmt.Sprintf("Discord returned HTTP %d", e.Status)
}
func (e *DeliveryError) Permanent() bool           { return e.IsPermanent }
func (e *DeliveryError) RetryDelay() time.Duration { return e.Delay }

type Discord struct {
	endpoint string
	client   *http.Client
}

func NewDiscord(endpoint string, timeout time.Duration) (*Discord, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u == nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || timeout <= 0 {
		return nil, errors.New("invalid DISCORD_WEBHOOK_URL or request timeout (HTTPS required)")
	}
	query := u.Query()
	query.Set("wait", "true")
	u.RawQuery = query.Encode()
	return &Discord{endpoint: u.String(), client: &http.Client{Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func Content(event alerts.Event) string {
	titles := map[alerts.Kind]string{
		alerts.SoilDry: "🌱 【Farm】水やりが必要です", alerts.SoilRecovered: "🌱 【Farm】土壌水分が回復しました",
		alerts.DeviceOffline: "⚠️ 【Farm】畑のセンサーと通信できていません", alerts.DeviceOnline: "✅ 【Farm】畑のセンサーとの通信が回復しました",
		alerts.Test:            "【Farm】テスト通知です",
		alerts.TelemetryReport: "🌱 【Farm】定時の測定結果",
	}
	jst := time.FixedZone("JST", 9*60*60)
	content := titles[event.Kind] + "\nデバイス: " + event.DeviceID
	if event.Kind == alerts.TelemetryReport {
		if !event.ScheduledAt.IsZero() {
			content += "\n通知予定: " + event.ScheduledAt.In(jst).Format("2006-01-02 15:04 MST")
		}
		decision := "判定できません（測定データ未受信）"
		if event.Telemetry != nil {
			decision = "判定できません（有効な最新データがありません）"
		}
		if event.WaterRequired != nil {
			decision = "現時点では水やり不要です"
			if *event.WaterRequired {
				decision = "水やりが必要です（手動で確認してください）"
			}
		}
		content += "\n判定: " + decision
		if event.Telemetry != nil {
			label := "土壌センサー出力"
			if event.WaterRequired == nil {
				label = "参考・最終測定の土壌センサー出力"
			}
			content += fmt.Sprintf("\n%s: %.1f mV（乾燥判定: %g mV以上）\n気温: %.1f℃ / 湿度: %.1f%%\nsequence: %d",
				label, event.Telemetry.SoilMoisture, event.Threshold, event.Telemetry.Temperature, event.Telemetry.Humidity, event.Telemetry.Sequence)
		}
		if !event.LastSeen.IsZero() {
			content += "\n最終受信: " + event.LastSeen.In(jst).Format("2006-01-02 15:04:05 MST")
		}
		content += "\n判定は試験用しきい値に基づきます。\n状態: 手動水やりモード（タンク・ポンプなし）"
	}
	if event.SoilIndex != nil && event.Telemetry != nil {
		content += fmt.Sprintf("\n土壌水分指標: %.1f（閾値: %g）\n気温: %.1f℃ / 湿度: %.1f%%\n状態: 手動水やりモード（タンク・ポンプなし）",
			*event.SoilIndex, event.Threshold, event.Telemetry.Temperature, event.Telemetry.Humidity)
	}
	if event.Kind == alerts.DeviceOffline {
		if event.LastSeen.IsZero() {
			content += "\n初回データ未受信"
		} else {
			content += "\n最終受信: " + event.LastSeen.In(jst).Format("2006-01-02 15:04:05 MST")
		}
		content += "\n想定送信間隔: " + event.ExpectedInterval.String()
	}
	content += "\n日時: " + event.CreatedAt.In(jst).Format("2006-01-02 15:04:05 MST") + "\nイベントID: " + event.ID
	// Stay below Discord's 2000-character limit even for non-BMP characters.
	if runes := []rune(content); len(runes) > 900 {
		content = string(runes[:900])
	}
	return content
}

func (d *Discord) Send(ctx context.Context, event alerts.Event) error {
	payload := struct {
		Content         string `json:"content"`
		AllowedMentions struct {
			Parse []string `json:"parse"`
		} `json:"allowed_mentions"`
	}{Content: Content(event)}
	payload.AllowedMentions.Parse = []string{}
	data, err := json.Marshal(payload)
	if err != nil {
		return errors.New("encode Discord payload")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(data))
	if err != nil {
		return errors.New("create Discord request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		// net/http errors contain the full request URL, which includes the token.
		return &DeliveryError{}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
		return nil
	}
	failure := &DeliveryError{Status: resp.StatusCode, IsPermanent: resp.StatusCode != 429 && resp.StatusCode < 500}
	if resp.StatusCode == http.StatusTooManyRequests {
		var body struct {
			RetryAfter float64 `json:"retry_after"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&body)
		failure.Delay = retryDelay(resp.Header.Get("Retry-After"), body.RetryAfter, time.Now())
	}
	return failure
}

func retryDelay(header string, seconds float64, now time.Time) time.Duration {
	delay := time.Second
	if parsed, err := strconv.ParseFloat(strings.TrimSpace(header), 64); err == nil && parsed > seconds {
		seconds = parsed
	}
	if seconds > 0 && !math.IsNaN(seconds) && !math.IsInf(seconds, 0) {
		if seconds > float64(math.MaxInt64)/float64(time.Second) {
			delay = time.Duration(math.MaxInt64)
		} else {
			delay = time.Duration(seconds * float64(time.Second))
		}
	}
	if date, err := http.ParseTime(header); err == nil && date.Sub(now) > delay {
		delay = date.Sub(now)
	}
	return delay
}
