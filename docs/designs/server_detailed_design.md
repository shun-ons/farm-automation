# 畑センサー通信システム サーバ側 詳細設計書

## 1. 目的

本書は初期通信実験における自宅サーバ側ソフトウェアの詳細設計を定義する。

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
│  └─ farm-server/
│     └─ main.go
│
├─ internal/
│  ├─ domain/
│  │  └─ telemetry.go
│  │
│  ├─ lora/
│  │  ├─ client.go
│  │  ├─ serial.go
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
- 受信ループ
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

- `type == "telemetry"`
- device_idが空でない
- sequenceが有効
- 数値がJSONとして解析可能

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
  "message": "telemetry received"
}
```

---

## 9. telemetry_service.go

通信データに対するアプリケーション処理。

```go
type TelemetryService struct {
    lora lora.Client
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

空文字は禁止。

### soil_moisture

想定値:

```text
0 ～ 100
```

範囲外ならerror。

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
  "status": "ok"
}
```

異常:

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "error",
  "message": "invalid telemetry"
}
```

可能な限り受信したsequenceをそのまま返す。

---

## 12. mainループ例

概念コード:

```go
for {
    payload, err := client.Receive(ctx)
    if err != nil {
        log.Printf("receive error: %v", err)
        continue
    }

    telemetry, err := protocol.DecodeTelemetry(payload)
    if err != nil {
        // error response
        continue
    }

    log.Printf(
        "device=%s seq=%d soil=%.1f temp=%.1f humidity=%.1f",
        telemetry.DeviceID,
        telemetry.Sequence,
        telemetry.SoilMoisture,
        telemetry.Temperature,
        telemetry.Humidity,
    )

    response := domain.Response{
        Type:     "ack",
        Sequence: telemetry.Sequence,
        Status:   "ok",
    }

    payload, _ = protocol.EncodeResponse(response)

    client.Send(ctx, payload)
}
```

---

## 13. ログ

初期実験ではGo標準 `log/slog` または `log` で十分。

例:

```text
2026/10/03 14:00:01 RX device=field-node-01 sequence=15
2026/10/03 14:00:01 soil=35.2 temperature=27.4 humidity=68.2
2026/10/03 14:00:01 TX ACK sequence=15 status=ok
```

通信確認を目的とするため、送受信sequenceを必ず表示する。

---

## 14. エラー処理

### Serial read error

- ログ出力
- 再度受信を試みる

### JSON decode error

- ログ出力
- 可能であればerror ACK

### Validation error

- error ACKを返す

### Send error

- ログ出力
- 初期実験では過度な自動再送は行わない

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
- type不正
- device_idなし
- soil範囲外
- ACK encode

### telemetry_service_test.go

実LoRaデバイスではなくmock clientを利用する。

ケース:

```text
Telemetry受信
→ ACK送信

不正Telemetry
→ Error ACK

sequence=100
→ ACK sequence=100
```

---

## 17. 初期実験での起動方法

概念:

```bash
cd server
go mod tidy
go run ./cmd/farm-server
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
