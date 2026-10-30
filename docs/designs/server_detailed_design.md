# 畑センサー通信システム サーバ側 詳細設計書

## 1. 目的

本書は初期通信実験における自宅サーバ側ソフトウェアの詳細設計を定義する。

各ファイルの関数シグネチャ、引数、戻り値、失敗条件は[Goサーバ ファイル別API仕様](server_file_spec.md)を参照する。

今回の責務は以下に限定する。

- LoRa受信機からデータを取得
- ESP32からのTelemetryを解析
- 内容を標準出力へ表示
- 応答メッセージを生成
- LoRa経由でESP32へ返信

---

## 2. 実行環境

- ハードウェア: FUTRO S740
- OS: Linux
- 言語: Go
- LoRa受信機: USB / Serial接続を想定

今回の実験ではDocker化は必須ではない。
まずローカルバイナリとして動作確認してもよい。

---

## 3. ディレクトリ構成

```text
server/
├─ cmd/
│  └─ main.go
│
├─ internal/
│  ├─ domain/
│  │  └─ telemetry.go
│  │
│  ├─ lora/
│  │  ├─ client.go
│  │  ├─ serial.go
│  │  ├─ serial_linux.go
│  │  └─ protocol.go
│  │
│  └─ service/
│     └─ telemetry_service.go
│
├─ tests/
│  ├─ protocol_test.go
│  └─ telemetry_service_test.go
│
├─ go.mod
└─ go.sum
```

---

## 4. main.go

エントリーポイント。

責務:

- 設定読込
- シリアルポート初期化
- LoRa Receiver開始
- サービスの受信ループ開始
- Graceful shutdown

処理:

```text
起動
 ↓
LoRa/Serial初期化
 ↓
受信待機
 ↓
Payload受信
 ↓
Telemetry解析
 ↓
ログ出力
 ↓
ACK生成
 ↓
LoRa返信
 ↓
受信待機へ戻る
```

---

## 5. domain/telemetry.go

データモデルを定義する。

```go
type Telemetry struct {
    Type         string  `json:"type"`
    DeviceID     string  `json:"device_id"`
    Sequence     uint32  `json:"sequence"`
    SoilMoisture float64 `json:"soil_moisture"`
    Temperature  float64 `json:"temperature"`
    Humidity     float64 `json:"humidity"`
}
```

応答:

```go
type Response struct {
    Type     string `json:"type"`
    Sequence uint32 `json:"sequence"`
    Status   string `json:"status"`
    WaterRequired bool `json:"water_required"`
    Message  string `json:"message,omitempty"`
}
```

---

## 6. lora/client.go

上位層が利用するinterface。

```go
type Client interface {
    Receive(ctx context.Context) ([]byte, error)
    Send(ctx context.Context, payload []byte) error
    Close() error
}
```

目的:

- LoRaハードウェア依存をserviceから分離する
- 将来別のLoRaモジュールへ変更しやすくする
- mockを作成しやすくする

---

## 7. lora/serial.go

USBシリアル通信を担当する。

想定デバイス:

```text
/dev/ttyUSB0
```

または:

```text
/dev/ttyACM0
```

設定例:

```text
baud rate: LoRa受信機仕様に合わせる
data bits: 8
parity: none
stop bit: 1
```

実際の設定値は採用するLoRa受信機に合わせる。

---

## 8. lora/protocol.go

JSONエンコード / デコードを担当する。

### Telemetry Decode

```go
func DecodeTelemetry(payload []byte) (domain.Telemetry, error)
```

確認項目:

- 必須フィールドが揃っている
- 各フィールドのJSON上の型が正しい
- 数値を対応するGoの型へ変換できる

`type`、`device_id`、`sequence`、値の範囲は `domain.Telemetry.Validate()` で確認する。

### ACK Encode

```go
func EncodeResponse(resp domain.Response) ([]byte, error)
```

生成例:

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "ok",
  "water_required": true,
  "message": "telemetry received"
}
```

---

## 9. telemetry_service.go

通信データに対するアプリケーション処理。

```go
type TelemetryService struct {
    client lora.Client
    logger *slog.Logger
}
```

処理:

```text
Payload受信
 ↓
DecodeTelemetry()
 ↓
Validate()
 ↓
ログ表示
 ↓
Response生成
 ↓
EncodeResponse()
 ↓
LoRa Send()
```

---

## 10. Validation

初期実験では最低限以下を確認する。

### type

```text
telemetry
```

以外はerror。

### device_id

ASCII英数字・ハイフン・アンダースコアの1～32文字とする。

### soil_moisture

土壌水分センサーの出力電圧[mV]。0以上の有限値を受け付ける（例: 2500）。
負値・NaN・無限大はerror。電圧上限はセンサー仕様確定後に定める。%への換算は行わない。

### humidity

想定値:

```text
0 ～ 100
```

### temperature

極端な値を弾く。

例:

```text
-30 ～ 70℃
```

実験用途の簡易チェックであり、運用時には要件を再検討する。

---

## 11. ACKルール

正常:

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "ok",
  "water_required": true
}
```

異常:

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "error",
  "water_required": false,
  "message": "invalid telemetry"
}
```

可能な限り受信したsequenceをそのまま返す。

---

## 12. mainループ例

概念コード:

```text
main: シグナルを受け取れるcontextを作り、run(ctx)を呼ぶ
run: 設定読込 → LoRaクライアント生成 → サービス生成 → Run(ctx) → Close()
Run: Receive(ctx) → HandlePayload(ctx, payload) → 次の受信へ
HandlePayload: DecodeTelemetry → Validate → ACK生成 → Send(ctx, ack)
```

関数ごとの入出力とエラー条件は[Goサーバ ファイル別API仕様](server_file_spec.md)に定義する。

---

## 13. ログ

初期実験ではGo標準 `log/slog` または `log` で十分。

例:

```text
2026/10/03 14:00:01 RX device=field-node-01 sequence=15
2026/10/03 14:00:01 soil=2500 temperature=27.4 humidity=68.2
2026/10/03 14:00:01 TX ACK sequence=15 status=ok
```

通信確認を目的とするため、送受信sequenceを必ず表示する。

---

## 14. エラー処理

### Serial read error

- ログ出力
- サイズ超過・未完行は内部で破棄し、次のLFから受信を再開
- 切断など継続不能なI/Oエラーは終了する。自動再接続はしない

### JSON decode error

- ログ出力
- `sequence` が確定できない場合はACKを返さない

### Validation error

- error ACKを返す

### Send error

- ログ出力
- 初期実験では過度な自動再送は行わない
- シリアル書き込み失敗時はポートを閉じ、次の受信エラーで終了する

---

## 15. context

Goの `context.Context` を利用し、Ctrl+C / SIGTERMで受信処理を終了できるようにする。

```text
SIGINT
 ↓
context cancel
 ↓
Receive終了
 ↓
Serial Close
 ↓
Process exit
```

---

## 16. テスト

### protocol_test.go

- 正常Telemetry
- 不正JSON
- 必須フィールド欠落
- フィールドの型不正
- ACK encode

### telemetry_service_test.go

実LoRaデバイスではなくmock clientを利用する。

ケース:

```text
Telemetry受信
→ ACK送信

値の範囲が不正なTelemetry
→ Error ACK

JSON構文が不正なTelemetry
→ ACKを送らない

sequence=100
→ ACK sequence=100
```

---

## 17. 初期実験での起動方法

Linuxでの起動例（詳細は[GoサーバREADME](../../server/README.md)）:

```bash
cd server
go mod download
LORA_DEVICE=/dev/ttyUSB0 go run ./cmd
```

実機シリアルを使用するため、Linuxユーザーが対象デバイスへアクセスできる権限を設定する。

---

## 18. 初期実験完了条件

サーバログで以下を確認できること。

```text
LoRa receiver initialized
RX telemetry sequence=1
TX ack sequence=1

RX telemetry sequence=2
TX ack sequence=2
```

ESP32側でも対応するACKが受信できていること。

---

## 19. 今回実装しないもの

- SQLite
- 長期データ保存
- REST API
- Web UI
- Docker構成
- 自動給水
- ポンプ制御
- 複数デバイス管理
- クラウド連携
- 外部API
- 通知機能

これらは双方向LoRa通信の安定性を確認した後に追加する。

土壌水分によるACK: `NewTelemetryService` の第3引数に乾燥しきい値[mV]を明示する。公式初期値は3.3V給電で2100、5V給電で3100。正常なTelemetryで土壌水分電圧がしきい値以上の場合のみ `water_required: true`。それ以外はfalseを省略せず返す。不正なしきい値（0以下・NaN・無限大）は生成時に拒否する。詳細は[通信ルール](communication_rules.md)を参照。
