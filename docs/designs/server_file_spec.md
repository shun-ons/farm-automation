# Goサーバ ファイル別API仕様

## 1. 位置づけ

本書は `server/` 内のファイル、公開API、引数、戻り値、エラー時の扱いを定義する。処理全体は[サーバ詳細設計](server_detailed_design.md)、JSON形式は[全体設計](overall_design.md)を参照する。以下のGoファイルは実装予定である。

受信した1パケットに対して、正常なTelemetryなら `status=ok` のACKを1回返す。JSONを解析でき、送信元の `sequence` を確定できる検証エラーなら `status=error` のACKを返す。JSON構文が壊れている、または `sequence` を確定できない場合は誤った番号のACKを返さず、ログに記録する。

## 2. `server/cmd/main.go`

`package main` に配置する。環境変数名は実装時に確定するが、シリアルデバイスパスとボーレートは起動時の設定値とする。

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
| `Telemetry.Validate` | レシーバ `t` | 正常なら `nil`、条件違反なら理由を含む `error` | `Type == "telemetry"`、`DeviceID` が空でない、`Sequence > 0`、土壌水分センサー出力電圧が0以上の有限値[mV]、湿度が0～100%、温度が-30～70℃。NaN・無限大も拒否する。 |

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

## 5. `server/internal/lora/serial.go`

```go
type SerialConfig struct {
    DevicePath string
    BaudRate   int
}

func OpenSerialClient(cfg SerialConfig) (Client, error)
```

| 関数 | 引数 | 戻り値 | 失敗条件 |
|---|---|---|---|
| `OpenSerialClient` | デバイスパスとボーレート | 開いた `Client`、または `error` | パスが空、ボーレートが不正、デバイスにアクセスできない、設定できない場合。 |

`serial.go` は `Client` を実装し、USBシリアルからJSON1件分を取り出す。フレーミングは[初期実験の通信ルール](communication_rules.md)に従い、LF送信・LF/CRLF受信、終端込み最大200バイトとする。サイズ超過と未完行は内部で記録・破棄して次のLFで復帰し、継続不能な通信エラーは返す。読み取りタイムアウトの初期値は100ms、未完行の無受信タイムアウトは2秒。設定フィールドの追加と、キャンセル時の読み書き解除方法はシリアルライブラリ選定時に確定する。

## 6. `server/internal/lora/protocol.go`

```go
func DecodeTelemetry(payload []byte) (domain.Telemetry, error)
func EncodeResponse(resp domain.Response) ([]byte, error)
```

| 関数 | 引数 | 戻り値 | 契約 |
|---|---|---|---|
| `DecodeTelemetry` | 受信したJSONバイト列 | 構文と型が正しい `Telemetry`、または `error` | JSONオブジェクトを解析し、`type`、`device_id`、`sequence`、3つの測定値の存在とJSON上の型を確認する。欠落、不正な型、パース失敗はエラー。測定値の範囲は `Validate` に委ねる。 |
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

## 8. `server/tests/`

テストファイルには製品用の公開関数を追加しない。テスト関数の引数は `t *testing.T`、戻り値はない。

| ファイル | テスト関数の例 | 確認する契約 |
|---|---|---|
| `protocol_test.go` | `TestDecodeTelemetryValid`、`TestDecodeTelemetryMissingSequence`、`TestEncodeResponse` | 正常なJSON、不正JSON、必須項目欠落、型違い、ACK形式。 |
| `telemetry_service_test.go` | `TestHandlePayloadSendsOKAck`、`TestHandlePayloadSendsErrorAck`、`TestHandlePayloadSkipsMalformedJSON` | mock `Client` でACKの番号とstatus、不正JSON時にACKを送らないことを確認する。 |

## 9. 実装前に確定する事項

使用予定機器の仕様調査は[EV2・R2 シリアル通信の調査メモ](lora_ev2_research.md)、採用する通信ルールと機器設定の開始候補・未確認事項は[初期実験の通信ルール](communication_rules.md)に記録する。以下には決定済みの項目も含まれるため、実装前の確認一覧として用い、残る未決定事項を確定した時点で本書へ反映する。

- LoRa受信機の型番とUSBシリアル上のパケット境界・送信手順
- デバイスパス、ボーレート、通信タイムアウトの設定方法
- 機器が1パケットに載せられる最大JSONサイズ
- `server/go.mod` のモジュール名と使用するシリアルライブラリ

実機依存部分が確定するまでは、`Client` のmockでプロトコルとサービス処理を検証する。

`server/go.mod` と `server/go.sum` は依存関係を管理するファイルで、アプリケーション関数は定義しない。

土壌水分によるACK: `NewTelemetryService` の第3引数に乾燥しきい値[mV]を明示する。公式初期値は3.3V給電で2100、5V給電で3100。正常なTelemetryで土壌水分電圧がしきい値以上の場合のみ `water_required: true`。それ以外はfalseを省略せず返す。不正なしきい値（0以下・NaN・無限大）は生成時に拒否する。詳細は[通信ルール](communication_rules.md)を参照。
