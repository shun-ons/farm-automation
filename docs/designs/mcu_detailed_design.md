# 畑センサー通信システム マイコン側 詳細設計書

## 1. 目的

本書は初期通信実験で使用するESP32側ファームウェアの詳細設計を定義する。

各ファイルの関数シグネチャ、引数、戻り値、失敗条件は[ESP32ファームウェア ファイル別API仕様](firmware_file_spec.md)を参照する。

今回の責務は以下に限定する。

- センサー値取得
- データ生成
- LoRa送信
- サーバからの応答受信
- 応答内容の確認
- シリアルログ出力

---

## 2. 開発環境

- MCU: ESP32
- 開発環境: Arduino IDE（ESP32ボード対応）
- 言語: C++
- 通信: LoRa
- デバッグ: USBシリアル

---

## 3. ディレクトリ構成

```text
firmware/
├─ firmware.ino
├─ app_config.h
├─ pins.h
├─ types.h
├─ sensors.cpp
├─ sensors.h
├─ lora.cpp
├─ lora.h
├─ protocol.cpp
└─ protocol.h
```

Arduino IDEでは `firmware/firmware.ino` を開く。スケッチ名とフォルダ名を一致させ、同じフォルダに補助の `.cpp` / `.h` ファイルを置く。

---

## 4. 各ファイルの責務

### firmware.ino

全体制御。

```text
初期化
 ↓
センサー値取得
 ↓
Telemetry生成
 ↓
LoRa送信
 ↓
応答待機
 ↓
ACK解析
 ↓
ログ表示
 ↓
一定時間待機
 ↓
再実行
```

初期実験ではDeep Sleepは使用せず、通信確認を優先して通常ループで動作させてもよい。

---

### app_config.h

設定値を集約する。

例:

```cpp
constexpr char DEVICE_ID[] = "field-node-01";
constexpr unsigned long SEND_INTERVAL_MS = 10000;
constexpr uint32_t RESPONSE_TIMEOUT_MS = 5000;

// LORA_FREQUENCY は採用するモジュールに合わせて定義する。
```

LoRa周波数・出力等は使用するモジュールと国内利用条件に合わせて設定する。

---

### pins.h

GPIO定義。

例:

```cpp
#define PIN_SOIL_SENSOR 34

#define PIN_LORA_SCK 18
#define PIN_LORA_MISO 19
#define PIN_LORA_MOSI 23
#define PIN_LORA_CS 5
#define PIN_LORA_RST 14
#define PIN_LORA_DIO0 26
```

実際のピン番号は採用するESP32 / LoRaボードに合わせて変更する。

---

### types.h

アプリケーション共通型。

```cpp
struct telemetry_t {
    uint32_t sequence;
    float soil_moisture;
    float temperature;
    float humidity;
};

struct server_response_t {
    uint32_t sequence;
    bool success;
    bool water_required;
    char message[64];
};
```

---

## 5. sensors.cpp / sensors.h

センサー値取得を担当する。

### API

```cpp
bool sensors_init();

bool sensors_read(
    float *soil_moisture,
    float *temperature,
    float *humidity
);
```

### 初期実験

すべてのセンサーが揃っていない場合は、一部を固定値やダミーデータにしてLoRa通信部分を先行検証してよい。

例:

```text
soil_moisture = 実測値
temperature   = 25.0
humidity      = 60.0
```

---

## 6. protocol.cpp / protocol.h

JSON生成と応答解析を担当する。

### Telemetry生成

```cpp
bool protocol_encode_telemetry(
    const telemetry_t *telemetry,
    char *buffer,
    size_t buffer_size
);
```

生成例:

```json
{
  "type": "telemetry",
  "device_id": "field-node-01",
  "sequence": 15,
  "soil_moisture": 2500,
  "temperature": 27.4,
  "humidity": 68.2
}
```

### ACK解析

```cpp
bool protocol_decode_response(
    const char *payload,
    server_response_t *response
);
```

受信例:

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "ok",
  "water_required": true
}
```

---

## 7. lora.cpp / lora.h

LoRaハードウェア依存部分を分離する。

### API

```cpp
bool lora_init();

bool lora_send(
    const uint8_t *data,
    size_t length
);

int lora_receive(
    uint8_t *buffer,
    size_t buffer_size,
    uint32_t timeout_ms
);
```

上位コードはLoRaモジュールのSPIレジスタ等を直接操作しない。

---

## 8. firmware.ino 処理フロー

擬似コード:

```cpp
bool initialized = false;
uint32_t sequence = 0;

void setup()
{
    Serial.begin(115200);
    initialized = sensors_init() && lora_init();
}

void loop()
{
    if (!initialized) {
        Serial.println("ERROR: initialization failed");
        delay(SEND_INTERVAL_MS);
        return;
    }

    telemetry_t telemetry{};
    telemetry.sequence = ++sequence;

    if (!sensors_read(&telemetry.soil_moisture,
                      &telemetry.temperature,
                      &telemetry.humidity)) {
        Serial.println("ERROR: sensor read failed");
        delay(SEND_INTERVAL_MS);
        return;
    }

    char tx_buffer[256];
    if (!protocol_encode_telemetry(&telemetry, tx_buffer, sizeof(tx_buffer)) ||
        !lora_send(reinterpret_cast<const uint8_t *>(tx_buffer), strlen(tx_buffer))) {
        Serial.println("ERROR: telemetry send failed");
        delay(SEND_INTERVAL_MS);
        return;
    }

    uint8_t rx_buffer[256];
    int len = lora_receive(rx_buffer, sizeof(rx_buffer) - 1, RESPONSE_TIMEOUT_MS);
    if (len > 0) {
        rx_buffer[len] = '\0';
        server_response_t response{};
        if (!protocol_decode_response(reinterpret_cast<const char *>(rx_buffer), &response)) {
            Serial.println("WARN: invalid ACK");
        } else if (response.sequence != telemetry.sequence) {
            Serial.println("WARN: sequence mismatch");
        } else if (!response.success) {
            Serial.println("WARN: server returned error");
        } else {
            Serial.println("INFO: matching ACK received");
        }
    } else if (len == 0) {
        Serial.println("WARN: response timeout");
    } else {
        Serial.println("ERROR: receive failed");
    }

    delay(SEND_INTERVAL_MS);
}
```

上記は処理の概念例。実装時は送受信した `sequence` と `status` をシリアルログへ出力する。

---

## 9. sequence番号

新しい計測データごとに連番を付ける。センサー取得失敗時は増やさず、再送時は同じ番号を使う。起動時およびuint32の上限到達後は1に戻す。詳細は[初期実験の通信ルール](communication_rules.md)を参照する。

```text
1
2
3
...
```

目的:

- どの送信に対するACKか判定する
- パケット重複を確認する
- パケット欠落を確認する

ESP32は以下を検証する。

```text
送信 sequence == 応答 sequence
```

一致しない場合は警告ログを出し、元の期限を延長せずに対応するACKを待ち続ける。

---

## 10. タイムアウト

送信後、一定時間応答を待つ。

例:

```text
RESPONSE_TIMEOUT_MS = 5000
```

応答がない場合:

```text
WARN: response timeout sequence=15
```

初期実験では自動再送なしで通信品質を測定する。UARTへのTelemetry書き込み完了から5秒をACK待ち期限とし、一連の処理が終わってから10秒待って次の計測を行う。再送を有効にする場合は、タイムアウト後1秒待ち、同じJSON・同じsequenceで最大1回とする。error ACKは再送しない。フレーミング・エラー処理・初期値の詳細は[初期実験の通信ルール](communication_rules.md)に従う。上記の概念コードはこれらの目標仕様に合わせて実装時に更新する。

---

## 11. ログ

Arduinoの `Serial.print()` / `Serial.println()` を使用する。`setup()` で `Serial.begin()` を呼び、Arduino IDEのシリアルモニタを同じボーレートに設定する。

例:

```text
INFO TELEMETRY: soil=2500 temp=27.4 humidity=68.2
INFO LORA: TX seq=15
INFO LORA: RX seq=15 status=ok
```

---

## 12. 異常処理

### センサー取得失敗

- エラーログ
- 送信をスキップする、またはinvalid値を明示する

### LoRa送信失敗

- エラーログ
- 次周期へ

### 応答タイムアウト

- 警告ログ
- システム停止はしない

### JSON解析失敗

- エラーログ
- 応答を無効として扱う

---

## 13. テスト項目

### センサー

- 初期化成功
- 値取得成功
- 未接続時の動作

### Protocol

- Telemetry JSON生成
- ACK JSON解析
- 不正JSON
- sequence不一致

### LoRa

- 送信成功
- 応答受信
- タイムアウト
- パケット欠落
- 連続送受信

---

## 14. 初期実験完了条件

以下がシリアルモニタで確認できること。

```text
sensor read success
↓
telemetry encoded
↓
LoRa TX success
↓
server ACK received
↓
sequence matched
```

例:

```text
INFO SENSOR: soil=2500 temp=27.4 humidity=68.2
INFO LORA: TX sequence=21
INFO LORA: RX sequence=21
INFO SERVER: status=ok
```

---

## 15. 今回実装しないもの

- ポンプ
- 電磁弁
- 自動給水
- Deep Sleep最適化
- ソーラー電源管理
- 複数ノード
- OTA
- クラウド連携

まず双方向LoRa通信の成立を優先する。
