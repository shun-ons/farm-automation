# 畑センサー通信システム 全体設計仕様書

## 1. 目的

本書は、大学の畑に設置したセンサーの値をESP32で取得し、LoRa通信で自宅サーバへ送信し、サーバから応答を返してESP32が受信するところまでを対象とした初期実験システムの全体設計を定義する。

今回の実験範囲は以下に限定する。

1. センサー値をESP32で取得する
2. ESP32からLoRaで自宅側へ送信する
3. 自宅サーバで受信する
4. 受信データをサーバ側で処理する
5. サーバから応答メッセージを返す
6. ESP32が応答を受信する

自動給水、クラウド連携、AI、ダッシュボード、長期運用機能などは今回の対象外とする。

---

## 2. システム構成

```text
┌──────────────────────────┐
│ 畑側                     │
│                          │
│ センサー                 │
│  ├─ 土壌水分             │
│  ├─ 温度                 │
│  └─ 湿度                 │
│      │                   │
│      ▼                   │
│ ESP32 + LoRa             │
│  ├─ センサー取得         │
│  ├─ データ生成           │
│  ├─ LoRa送信             │
│  └─ 応答受信             │
└───────────┬──────────────┘
            │ LoRa
            ▼
┌──────────────────────────┐
│ 自宅側                   │
│                          │
│ LoRa受信機               │
│      │                   │
│      ▼                   │
│ FUTRO S740               │
│  └─ Goサーバ             │
│      ├─ データ受信       │
│      ├─ データ解析       │
│      ├─ ログ出力         │
│      └─ 応答生成         │
└───────────┬──────────────┘
            │ LoRa
            ▼
       ESP32へ返信
```

---

## 3. 技術構成

### 畑側

- MCU: ESP32
- 言語: C++
- 開発環境: Arduino IDE（ESP32ボード対応）
- 通信: LoRa
- センサー:
  - 土壌水分
  - 温度
  - 湿度

### 自宅側

- ハードウェア: FUTRO S740
- OS: Linux
- 言語: Go
- LoRa受信: USB / シリアル接続を想定
- 初期実験ではDB保存は必須としない

---

## 4. データフロー

```text
センサー
  ↓
ESP32
  ↓
SensorData生成
  ↓
JSON化
  ↓
LoRa送信
  ↓
FUTRO S740
  ↓
Goサーバ
  ↓
JSON解析
  ↓
ログ表示
  ↓
応答生成
  ↓
LoRa送信
  ↓
ESP32
  ↓
応答確認
```

---

## 5. 通信シーケンス

```text
ESP32                         Server
  |                              |
  |-- Telemetry ---------------->|
  |                              |
  |                      データ解析
  |                              |
  |<-- ACK / Response -----------|
  |                              |
  |  応答内容確認                |
```

初期実験では、ESP32から1回データを送るごとに、サーバから1回応答を返す。

---

## 6. テレメトリ形式

初期実験では可読性を優先してJSONを使用する。

例:

```json
{
  "type": "telemetry",
  "device_id": "field-node-01",
  "sequence": 1,
  "soil_moisture": 2500,
  "temperature": 27.4,
  "humidity": 68.2
}
```

---

## 7. サーバ応答形式

例:

```json
{
  "type": "ack",
  "sequence": 1,
  "status": "ok",
  "water_required": true
}
```

必要に応じてメッセージを追加する。

```json
{
  "type": "ack",
  "sequence": 1,
  "status": "ok",
  "water_required": true,
  "message": "telemetry received"
}
```

---

## 8. エラー応答

不正なデータの場合:

```json
{
  "type": "ack",
  "sequence": 1,
  "status": "error",
  "water_required": false,
  "message": "invalid payload"
}
```

---

## 9. リポジトリ構成

```text
farm-sensor-experiment/
├─ README.md
├─ docs/
│  ├─ designs/
│  │  ├─ overall_design.md
│  │  ├─ mcu_detailed_design.md
│  │  ├─ server_detailed_design.md
│  │  ├─ firmware_file_spec.md
│  │  └─ server_file_spec.md
│  └─ rules/
│     ├─ coding_rules.md
│     └─ git_rules.md
│
├─ firmware/
│  ├─ firmware.ino
│  ├─ app_config.h
│  ├─ pins.h
│  ├─ types.h
│  ├─ sensors.cpp
│  ├─ sensors.h
│  ├─ lora.cpp
│  ├─ lora.h
│  ├─ protocol.cpp
│  └─ protocol.h
│
└─ server/
   ├─ cmd/
   │  └─ main.go
   ├─ internal/
   │  ├─ domain/
   │  │  └─ telemetry.go
   │  ├─ lora/
   │  │  ├─ client.go
   │  │  ├─ serial.go
   │  │  └─ protocol.go
   │  └─ service/
   │     └─ telemetry_service.go
   ├─ tests/
   ├─ go.mod
   └─ go.sum
```

---

## 10. 今回の実験で確認する項目

### ESP32

- センサー値を取得できる
- JSONを生成できる
- LoRaで送信できる
- サーバからの応答を受信できる

### サーバ

- LoRaデータを受信できる
- JSONを解析できる
- 受信内容をログ表示できる
- ESP32へ応答を返せる

### 通信

- sequence番号が一致する
- 応答タイムアウトを検出できる
- 壊れたデータをエラーとして扱える

---

## 11. 成功条件

以下が確認できれば初期実験を完了とする。

```text
1. ESP32がセンサー値を取得
2. LoRaで送信
3. FUTROが受信
4. Goサーバが内容を解析
5. サーバがACKを送信
6. ESP32がACKを受信
```

シリアルログ例:

```text
ESP32:
soil=2500 temp=27.4 humidity=68.2
TX sequence=15
RX sequence=15 status=ok

Server:
RX device=field-node-01 sequence=15
soil=2500 temp=27.4 humidity=68.2
TX ACK sequence=15
```

---

## 12. 今回の対象外

以下は今回の初期実験では実装しない。

- 自動給水
- ポンプ制御
- 電磁弁制御
- データベース
- Web API
- Webダッシュボード
- クラウド
- AI
- 長期データ保存
- ソーラー運用
- 複数ESP32ノード管理

これらはLoRaによる双方向通信の成立を確認した後、次フェーズで検討する。
