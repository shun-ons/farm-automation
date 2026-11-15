# Farm Sensor Experiment

大学の畑に設置したセンサー値をESP32で取得し、LoRa通信で自宅サーバへ送信し、サーバから応答を返すところまでを確認する初期実験プロジェクトです。

このリポジトリでは、まず**双方向LoRa通信の成立**を最優先で検証します。

---

## 技術構成

### マイコン側

- ESP32
- Arduino IDE（ESP32ボード対応）
- C++
- LoRa
- 土壌水分センサー
- 温湿度センサー

### サーバ側

- FUTRO S740
- Linux
- Go
- USB / Serial接続のLoRa受信機

---

## データフロー

ESP32から以下のようなTelemetryを送信します。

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

`soil_moisture` は土壌水分センサーの出力電圧[mV]です（0以上の有限値）。

サーバは受信後、ACKを返します。正常な測定値がDRYの場合のみ `water_required` をtrueにします（それ以外・検証エラーはfalse）。

サービス生成時に `NewTelemetryService(client, logger, domain.SoilDryThreshold3V3)` のように乾燥しきい値を指定します。3.3V用は2100mV、5V用の `domain.SoilDryThreshold5V` は3100mVです。給電電圧に合わせて選択し、必要なら独自の正の有限値[mV]を指定できます。起動CLIとポンプ実制御は未実装です。

```json
{
  "type": "ack",
  "sequence": 1,
  "status": "ok",
  "water_required": true
}
```

ESP32は送信した`sequence`とACKの`sequence`が一致することを確認します。

---

## ディレクトリ構成

```text
farm-sensor-experiment/
├─ README.md
│
├─ docs/
│  ├─ designs/
│  │  ├─ overall_design.md
│  │  ├─ mcu_detailed_design.md
│  │  ├─ server_detailed_design.md
│  │  ├─ firmware_file_spec.md
│  │  └─ server_file_spec.md
│  │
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

## ドキュメント構成

設計資料と開発ルールを分離しています。

### 設計資料

`docs/designs/`

- [全体設計](docs/designs/overall_design.md)
- [マイコン詳細設計](docs/designs/mcu_detailed_design.md)
- [サーバ詳細設計](docs/designs/server_detailed_design.md)
- [ESP32ファームウェア ファイル別API仕様](docs/designs/firmware_file_spec.md)
- [Goサーバ ファイル別API仕様](docs/designs/server_file_spec.md)
- [EV2・R2 シリアル通信の調査メモ](docs/designs/lora_ev2_research.md)
- [初期実験の通信ルール](docs/designs/communication_rules.md)
- [畑側ノードの配線・片付け・再接続メモ](docs/designs/field_node_wiring.md)

### 開発ルール

`docs/rules/`

- [コーディング規則](docs/rules/coding_rules.md)
- [Git利用規則](docs/rules/git_rules.md)

---

## 実装順序

1. ESP32でセンサー値を取得
2. ESP32からLoRa送信
3. FUTRO側でLoRa受信
4. GoでTelemetryを解析
5. サーバからACKを返送
6. ESP32でACKを受信
7. sequence一致を確認

---

## 成功条件

以下が確認できれば初期実験は完了です。

```text
ESP32:
sensor read success
TX sequence=15
RX sequence=15 status=ok

Server:
RX device=field-node-01 sequence=15
soil=2500 temp=27.4 humidity=68.2
TX ACK sequence=15
```

---

## ビルド

### ESP32

Arduino IDEで `firmware/firmware.ino` を開き、使用するESP32ボードとシリアルポートを選択して「検証・コンパイル」後に「書き込み」を実行します。ログはシリアルモニタで確認します。

ESP32ボード対応環境と、採用するLoRa・センサー用ライブラリを別途用意します。ボード設定、シリアルポート、ライブラリは実機に合わせて選択してください。

### Server

```bash
cd server
go mod download
LORA_DEVICE=/dev/ttyUSB0 go run ./cmd
```

Linux向けです。LoRa受信機のデバイスパスを `LORA_DEVICE` で指定します。
UARTの開始設定は9600bps・8N1・フロー制御なしです。実機の設定と合わせてください。
設定項目、実機なしのテスト、起動と終了の詳細は [Goサーバの手順](server/README.md) を参照してください。

例:

```text
/dev/ttyUSB0
```

---

## 開発方針

- ESP32側はセンサー取得と通信に集中する
- サーバ側は受信・解析・応答に集中する
- まずは単純な双方向通信を完成させる
- 通信が安定してから機能を追加する
- C++側とGo側で通信仕様を一致させる
- 通信仕様を変更する場合は両側と設計資料を同時更新する

---

## ブランチ例

```text
feature/soil-sensor
feature/telemetry-protocol
feature/lora-send
feature/server-serial
feature/server-telemetry
feature/lora-ack
```

詳細は [Git利用規則](docs/rules/git_rules.md) を参照してください。

---

## 現在の目標

**ESP32から送信したセンサーデータをFUTRO上のGoサーバが受信し、そのACKをESP32が正常に受け取れること。**

実測送信の実験手順と相手側mV対応の前提は[実測Telemetry実験](docs/designs/real_sensor_telemetry.md)を参照。

## Discord通知

GoサーバにはIncoming Webhookによる乾燥・乾燥解除・通信途絶・通信復旧・テスト通知を追加している。
`TELEMETRY_NOTIFICATIONS_ENABLED=true`にすると、常時受信した最新の正常値を使い、
日本時間の毎日08:00・12:00・21:00に水やり必要／不要と測定値を通知する。
データ未受信・最終受信から既定15分以上の場合は判定不可を通知する。
初期状態は無効。既存のmV形式Telemetryと`water_required`付きACKは維持する。
乾燥通知には実機の乾燥・湿潤基準mVを設定し、通知用の水分指標へ換算する。
通知状態と未配信イベントはローカルJSONへ保存し、Discord障害でもACKを継続する。
設定・Webhook作成・テスト通知・停止方法は[Goサーバの手順](server/README.md#discord通知phase-1)、
追加仕様は[Discord通知設計](docs/designs/discord-notification-design.md)を参照。

Ubuntu上でDocker運用も可能。[Docker手順](server/README.md#dockerubuntulinux)を参照。
USBシリアル・環境変数・通知状態の永続化をComposeで設定する。
