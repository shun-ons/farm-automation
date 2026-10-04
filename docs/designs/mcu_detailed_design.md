# 畑センサー通信システム マイコン側 詳細設計書

## 1. 目的

本書は初期通信実験で使用するESP32側ファームウェアの詳細設計を定義する。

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
- SDK: ESP-IDF
- 言語: C
- 通信: LoRa
- デバッグ: USBシリアル

---

## 3. ディレクトリ構成

```text
firmware/esp32/
├─ CMakeLists.txt
├─ sdkconfig.defaults
│
└─ main/
   ├─ CMakeLists.txt
   ├─ main.c
   ├─ app_config.h
   ├─ pins.h
   ├─ types.h
   ├─ sensors.c
   ├─ sensors.h
   ├─ lora.c
   ├─ lora.h
   ├─ protocol.c
   └─ protocol.h
```

---

## 4. 各ファイルの責務

### main.c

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

```c
#define DEVICE_ID "field-node-01"

#define SEND_INTERVAL_MS 10000
#define RESPONSE_TIMEOUT_MS 5000

#define LORA_FREQUENCY ...
```

LoRa周波数・出力等は使用するモジュールと国内利用条件に合わせて設定する。

---

### pins.h

GPIO定義。

例:

```c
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

```c
typedef struct {
    uint32_t sequence;
    float soil_moisture;
    float temperature;
    float humidity;
} telemetry_t;

typedef struct {
    uint32_t sequence;
    bool success;
    char message[64];
} server_response_t;
```

---

## 5. sensors.c / sensors.h

センサー値取得を担当する。

### API

```c
esp_err_t sensors_init(void);

esp_err_t sensors_read(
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

## 6. protocol.c / protocol.h

JSON生成と応答解析を担当する。

### Telemetry生成

```c
esp_err_t protocol_encode_telemetry(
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
  "soil_moisture": 35.2,
  "temperature": 27.4,
  "humidity": 68.2
}
```

### ACK解析

```c
esp_err_t protocol_decode_response(
    const char *payload,
    server_response_t *response
);
```

受信例:

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "ok"
}
```

---

## 7. lora.c / lora.h

LoRaハードウェア依存部分を分離する。

### API

```c
esp_err_t lora_init(void);

esp_err_t lora_send(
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

## 8. main.c 処理フロー

擬似コード:

```c
void app_main(void)
{
    sensors_init();
    lora_init();

    uint32_t sequence = 0;

    while (1) {
        telemetry_t telemetry = {0};

        telemetry.sequence = ++sequence;

        sensors_read(
            &telemetry.soil_moisture,
            &telemetry.temperature,
            &telemetry.humidity
        );

        char tx_buffer[256];

        protocol_encode_telemetry(
            &telemetry,
            tx_buffer,
            sizeof(tx_buffer)
        );

        lora_send(
            (uint8_t *)tx_buffer,
            strlen(tx_buffer)
        );

        uint8_t rx_buffer[256];

        int len = lora_receive(
            rx_buffer,
            sizeof(rx_buffer),
            RESPONSE_TIMEOUT_MS
        );

        if (len > 0) {
            server_response_t response;

            protocol_decode_response(
                (char *)rx_buffer,
                &response
            );

            // sequence一致確認
        } else {
            // timeout
        }

        vTaskDelay(...);
    }
}
```

---

## 9. sequence番号

各送信ごとに連番を付ける。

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

一致しない場合は警告ログを出す。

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

初期実験では自動再送は1回程度に限定するか、まずは再送なしで通信品質を測定する。

---

## 11. ログ

ESP-IDF標準ログを使用する。

```c
ESP_LOGI()
ESP_LOGW()
ESP_LOGE()
```

例:

```text
I TELEMETRY: soil=35.2 temp=27.4 humidity=68.2
I LORA: TX seq=15
I LORA: RX seq=15 status=ok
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
I SENSOR: soil=35.2 temp=27.4 humidity=68.2
I LORA: TX sequence=21
I LORA: RX sequence=21
I SERVER: status=ok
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
