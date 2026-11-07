# Goサーバ ファイル別API仕様

## Discord通知の追加（2026-11-01）

`internal/alerts`は状態遷移・ローカルJSON・未配信イベントと再試行を担当し、
`internal/notify`はIncoming Webhook、`internal/config`は通知用環境変数を担当する。
`TelemetryService.SetTelemetryObserver`で起動前に非ブロッキングのobserverを設定できる。
正常なTelemetryの既存ACK送信後、受信時刻と既存Telemetry型を渡す。
UART・JSONプロトコル・バリデーション・ACKの形式と既存判定は変更しない。
現行土壌値はmVのため、通知だけ明示的な乾燥／湿潤校正値から指標へ換算する。
CLIは既存配置を維持し`go run ./cmd --notify-test`。通常のLoRaループを起動せずテスト通知する。
設定・制限・再試行停止後の復旧は[サーバREADME](../../server/README.md)を参照。

2026-11-07: `alerts/schedule.go`でJSTの08:00・12:00・21:00を判定し、受信とは独立して
最新Telemetryの定時通知を生成する。`Evaluate`は最新正常値と受信時刻を保持し、
受信ごとの測定通知は生成しない。通知予定時刻と最新値は既存のJSONへ永続化する。

## 1. 位置づけ

本書は `server/` 内のファイル、公開API、引数、戻り値、エラー時の扱いを定義する。処理全体は[サーバ詳細設計](server_detailed_design.md)、JSON形式は[全体設計](overall_design.md)を参照する。Go側はLinux向けに実装し、仮想端末で検証している。無線・実機での検証は未実施。起動とテストの手順は[GoサーバREADME](../../server/README.md)を参照する。

受信した1パケットに対して、正常なTelemetryなら `status=ok` のACKを1回返す。JSONを解析でき、送信元の `sequence` を確定できる検証エラーなら `status=error` のACKを返す。JSON構文が壊れている、または `sequence` を確定できない場合は誤った番号のACKを返さず、ログに記録する。

## 2. `server/cmd/main.go`

`package main` に配置する。`LORA_DEVICE` は必須、`LORA_BAUD_RATE` は初期値9600。`LORA_READ_TIMEOUT`、`LORA_PARTIAL_TIMEOUT`、`LORA_WRITE_TIMEOUT` は初期値100ms・2s・2sで、Goのduration形式で指定する。空の設定値・不正な値は起動時に拒否する。

```go
func main()
func loadSerialConfig() (lora.SerialConfig, error)
func run(ctx context.Context) error
```

| 関数 | 引数 | 戻り値 | 責務 |
|---|---|---|---|
| `main` | なし | なし | SIGINT / SIGTERMからキャンセル可能なcontextを作り、`run` のエラーをログに出して終了する。 |
| `loadSerialConfig` | なし。起動時の設定を読む | 検証済みの `SerialConfig`、または `error` | デバイスパスとボーレートを読み、未指定や不正値を拒否する。 |
| `run` | 終了通知用の `ctx` | 正常終了時 `nil`、設定・起動・受信ループの致命的エラー時 `error` | 設定を読み、LoRaクライアントとサービスを生成し、受信ループを開始する。終了時は `Close()` を呼ぶ。 |

設定値がない、デバイスを開けない、ボーレートが不正な場合は起動に失敗する。`Close()` の失敗も返す。通常の不正パケットはプロセスを終了させない。

## 3. `server/internal/domain/telemetry.go`

```go
type Telemetry struct {
    Type         string  `json:"type"`
    DeviceID     string  `json:"device_id"`
    Sequence     uint32  `json:"sequence"`
    SoilMoisture float64 `json:"soil_moisture"`
    Temperature  float64 `json:"temperature"`
    Humidity     float64 `json:"humidity"`
}

type Response struct {
    Type     string `json:"type"`
    Sequence uint32 `json:"sequence"`
    Status   string `json:"status"`
    WaterRequired bool `json:"water_required"`
    Message  string `json:"message,omitempty"`
}

func (t Telemetry) Validate() error
```

| 関数 | 引数 | 戻り値 | 検証内容 |
|---|---|---|---|
| `Telemetry.Validate` | レシーバ `t` | 正常なら `nil`、条件違反なら理由を含む `error` | `Type == "telemetry"`、`DeviceID` はASCII英数字・ハイフン・アンダースコアの1～32文字、`Sequence > 0`、土壌水分率と湿度が0～100、温度が-30～70℃。NaN・無限大も拒否する。 |

`Response` の `Type` は `ack`、`Status` は `ok` または `error` とする。`Sequence` は受信値を引き継ぐ。`Message` は省略可能である。

## 4. `server/internal/lora/client.go`

```go
type Client interface {
    Receive(ctx context.Context) ([]byte, error)
    Send(ctx context.Context, payload []byte) error
    Close() error
}
```

| メソッド | 引数 | 戻り値 | 契約 |
|---|---|---|---|
| `Receive` | `ctx` | 完全な1パケットのJSONバイト列、または `error` | キャンセル時に待機を解除する。受信失敗や閉鎖済みの場合は `error`。 |
| `Send` | `ctx`、送信する1パケットのバイト列 | 送信成功なら `nil`、失敗なら `error` | 空のペイロード、書込失敗、キャンセルをエラーにする。 |
| `Close` | なし | 解放成功なら `nil`、失敗なら `error` | シリアルデバイスを閉じる。複数回呼んでも安全にする。 |

## 5. `server/internal/lora/serial.go`・`serial_linux.go`

```go
type SerialConfig struct {
    DevicePath     string
    BaudRate       int
    ReadTimeout    time.Duration
    PartialTimeout time.Duration
    WriteTimeout   time.Duration
}

func (cfg SerialConfig) Validate() error
func OpenSerialClient(cfg SerialConfig) (Client, error)
```

| 関数 | 引数 | 戻り値 | 失敗条件 |
|---|---|---|---|
| `SerialConfig.Validate` | 設定値 | 正常なら `nil`、条件違反なら `error` | パスが空、ボーレートが未対応、タイムアウトが0以下。 |
| `OpenSerialClient` | デバイスパス・ボーレート・タイムアウト | 開いた `Client`、または `error` | 設定値が不正、デバイスにアクセスできない、UART設定・I/O期限設定ができない場合。 |

`serial.go` は `Client` を実装し、USBシリアルからJSON1件分を取り出す。フレーミングは[初期実験の通信ルール](communication_rules.md)に従い、LF送信・LF/CRLF受信、終端込み最大200バイトとする。サイズ超過と未完行は内部で記録・破棄して次のLFで復帰し、継続不能な通信エラーは返す。読み取りタイムアウトの初期値は100ms、未完行の無受信タイムアウトは2秒。

`serial_linux.go` は `golang.org/x/sys/unix` のtermiosで8N1・フロー制御なしを設定し、非ブロッキングFDを `os.File` に渡す。期限設定に非対応なら起動に失敗する。8N1は実装上の開始設定で、実機の設定との照合が必要。読み取りは設定したタイムアウトごとにctxを確認し、書き込みはctxキャンセルで待機を解除する。書き込み期限は初期値2秒とctx期限の早い方。書き込み失敗時はポートを閉じ、途中送信のフレームと次のフレームの混在を防ぐ。再送・再接続はしない。Receiveは同時に1呼出し、Sendも同時に1呼出しまでとする。Closeは待機中でも呼べ、複数回呼んでも安全。

## 6. `server/internal/lora/protocol.go`

```go
func DecodeTelemetry(payload []byte) (domain.Telemetry, error)
func EncodeResponse(resp domain.Response) ([]byte, error)
```

| 関数 | 引数 | 戻り値 | 契約 |
|---|---|---|---|
| `DecodeTelemetry` | 受信したJSONバイト列 | 構文と型が正しい `Telemetry`、または `error` | UTF-8とJSONオブジェクトを検証し、`type`、`device_id`、`sequence`、3つの測定値の存在とJSON上の型を確認する。欠落、不正な型、パース失敗はエラー。測定値の範囲は `Validate` に委ねる。 |
| `EncodeResponse` | `Response` | ACKのJSONバイト列、または `error` | `Type=ack`、`Status=ok/error`、有効な `Sequence` を確認してからエンコードする。無効値やエンコード失敗はエラー。 |

`DecodeTelemetry` が失敗した場合、戻り値の `Telemetry` は使用しない。`sequence` が無い、または型が違う場合を含め、`error` ACKは返さない。JSON上の数値を `uint32` / `float64` へ変換できることも確認する。

## 7. `server/internal/service/telemetry_service.go`

```go
type TelemetryService struct {
    client lora.Client
    logger *slog.Logger
}

func NewTelemetryService(client lora.Client, logger *slog.Logger, dryThresholdMV float64) (*TelemetryService, error)
func (s *TelemetryService) Run(ctx context.Context) error
func (s *TelemetryService) HandlePayload(ctx context.Context, payload []byte) error
```

| 関数 | 引数 | 戻り値 | 責務 |
|---|---|---|---|
| `NewTelemetryService` | 非nilの `Client` と `Logger`、正の有限値の乾燥しきい値[mV] | サービス、または `error` | 依存オブジェクトを確認して保持する。 |
| `Run` | 終了通知用の `ctx` | 正常なキャンセル時 `nil`、継続不能なエラー時 `error` | `Receive` を繰り返し呼び、得たペイロードを `HandlePayload` に渡す。個別パケットのエラーはログに記録して次の受信へ進む。 |
| `HandlePayload` | `ctx` と1パケット分の受信バイト列 | 処理成功なら `nil`、解析・検証・ACK送信失敗時 `error` | Decode → Validate → ログ → ACK生成 → `Send` を担当する。 |

`Validate` に失敗し、`Sequence > 0` なら `status=error` と同じ番号のACKを送る。ACKの送信に成功しても検証エラーはログへ残す。`DecodeTelemetry` が失敗した場合はACKを送らない。正常時は受信値と番号をログに出し、`status=ok` を送る。どちらのACKも送信に失敗した場合は送信エラーを返す。

## 8. テスト

テストは各パッケージの `*_test.go` に置く。テストファイルには製品用の公開関数を追加しない。テスト関数の引数は `t *testing.T`、戻り値はない。`serial_linux_test.go` と `cmd/main_linux_test.go` ではLinux仮想端末を使い、実際のI/Oと起動からACK返送までを検証する。

| ファイル | テスト関数の例 | 確認する契約 |
|---|---|---|
| `protocol_test.go` | `TestDecodeTelemetryValid`、`TestDecodeTelemetryMissingSequence`、`TestEncodeResponse` | 正常なJSON、不正JSON、必須項目欠落、型違い、ACK形式。 |
| `telemetry_service_test.go` | `TestHandlePayloadSendsOKAck`、`TestHandlePayloadSendsErrorAck`、`TestHandlePayloadSkipsMalformedJSON` | mock `Client` でACKの番号とstatus、不正JSON時にACKを送らないことを確認する。 |

## 9. 実機で確認する事項

使用予定機器の仕様調査は[EV2・R2 シリアル通信の調査メモ](lora_ev2_research.md)、採用する通信ルールと機器設定の開始候補・未確認事項は[初期実験の通信ルール](communication_rules.md)に記録する。以下には決定済みの項目も含まれるため、実装前の確認一覧として用い、残る未決定事項を確定した時点で本書へ反映する。

- 実際のデバイスパス・権限、UARTの8N1とボーレートの一致
- EV2の透過送信・付加情報無効・チャンネルと最大長の設定
- 実際のUSB切断・終了操作・ACK時間・通信成功率

実機依存部分が確定するまでは、`Client` のmockとLinux仮想端末で検証する。

`server/go.mod` と `server/go.sum` は依存関係を管理するファイルで、アプリケーション関数は定義しない。

土壌水分によるACK: `NewTelemetryService` の第3引数に乾燥しきい値[mV]を明示する。公式初期値は3.3V給電で2100、5V給電で3100。正常なTelemetryで土壌水分電圧がしきい値以上の場合のみ `water_required: true`。それ以外はfalseを省略せず返す。不正なしきい値（0以下・NaN・無限大）は生成時に拒否する。詳細は[通信ルール](communication_rules.md)を参照。
