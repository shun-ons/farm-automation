# ESP32ファームウェア ファイル別API仕様

## 1. 位置づけ

本書はArduino IDE / C++で実装するESP32側の関数契約を定義する。全体の処理順序は[マイコン詳細設計](mcu_detailed_design.md)、通信データは[全体設計](overall_design.md)を参照する。以下の `.cpp` / `.h` は実装予定で、採用するセンサーとLoRaモジュールに依存する処理は機器確定後に具体化する。

すべてのバッファ長はバイト数である。`bool` を返す関数は成功時に `true`、失敗時に `false` を返す。失敗時に出力引数の内容は使用しない。

## 2. `firmware/firmware.ino`

| 関数 | 引数 | 戻り値 | 責務 |
|---|---|---|---|
| `void setup()` | なし | なし | `Serial.begin(115200)`、センサーとLoRaの初期化を行い、初期化結果を保持する。 |
| `void loop()` | なし | なし | センサー取得、Telemetry生成、送信、ACK待機、結果のログ出力を1周期分実行し、次周期まで待つ。 |

`sequence` は起動時に0とし、送信ごとに増やす。送信した番号とACKの番号が一致し、ACKの `status` が `ok` の場合だけ成功とする。初期化、取得、エンコード、送信に失敗した周期は残りの処理を行わず、理由をログに出す。受信タイムアウト、受信失敗、不正ACK、番号不一致は区別して記録する。初期実験の再送方針は[マイコン詳細設計](mcu_detailed_design.md)に従う。

## 3. `firmware/app_config.h`

関数は置かず、アプリケーション設定値を定義する。

| 定数 | 型 | 用途 |
|---|---|---|
| `DEVICE_ID` | `const char[]` | Telemetryの `device_id`。初期値は `field-node-01`。 |
| `SEND_INTERVAL_MS` | `unsigned long` | 送信周期。概念例では10000 ms。 |
| `RESPONSE_TIMEOUT_MS` | `uint32_t` | ACKの受信待機時間。概念例では5000 ms。 |
| `TX_BUFFER_SIZE` / `RX_BUFFER_SIZE` | `size_t` | JSON送信・受信バッファ長。機器の最大ペイロード長に合わせて決める。 |
| LoRa周波数・送信出力等 | 使用ライブラリに応じた型 | 採用モジュールと使用条件が確定してから設定する。 |

## 4. `firmware/pins.h`

関数は置かず、センサー、LoRaモジュールのGPIO番号を定義する。`firmware.ino` や各 `.cpp` へピン番号を直接書かない。実値は採用するESP32ボードと配線が確定してから設定する。

## 5. `firmware/types.h`

関数は置かず、共通の型を定義する。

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
    char message[64];
};
```

`server_response_t::success` はJSONの `status == "ok"` を表す。`message` が省略された場合は空文字とする。固定長文字列は末尾を必ず `\0` にする。

## 6. `firmware/sensors.h` / `sensors.cpp`

公開宣言は `.h`、実装は `.cpp` に置く。

```cpp
bool sensors_init();
bool sensors_read(float *soil_moisture, float *temperature, float *humidity);
```

| 関数 | 引数 | 戻り値 | 失敗条件と副作用 |
|---|---|---|---|
| `sensors_init` | なし | 初期化成功なら `true` | センサーの通信・設定に失敗したら `false`。失敗理由をシリアルログに残す。 |
| `sensors_read` | 3つの非null出力ポインタ。順に土壌水分率、温度℃、相対湿度% | すべて取得できたら `true` | 未初期化、null引数、読取失敗で `false`。失敗時の出力値は使用しない。 |

土壌水分率と湿度は0～100、温度は℃で扱う。実機センサーが未確定の間は、[マイコン詳細設計](mcu_detailed_design.md)にあるように一部の値を固定値としてよい。固定値を使う場合はログで識別できるようにする。

## 7. `firmware/protocol.h` / `protocol.cpp`

```cpp
bool protocol_encode_telemetry(
    const telemetry_t *telemetry, char *buffer, size_t buffer_size);
bool protocol_decode_response(
    const char *payload, server_response_t *response);
```

| 関数 | 引数 | 戻り値 | 失敗条件と副作用 |
|---|---|---|---|
| `protocol_encode_telemetry` | 入力構造体、出力バッファ、総容量 | JSONを完全に書けたら `true` | null引数、容量不足、JSON生成失敗で `false`。成功時は `type=telemetry`、`DEVICE_ID`、計測値を含むJSONを出力し、末尾を `\0` にする。 |
| `protocol_decode_response` | `\0` 終端された受信JSON、出力構造体 | 有効なACKなら `true` | 不正JSON、`type != "ack"`、`sequence` 欠落または0、`status` が `ok` / `error` 以外、長すぎる `message`、null引数で `false`。成功時に番号、成否、メッセージを設定する。 |

ACK解析は `sequence` の一致判定を行わない。一致判定は `firmware.ino` が送信番号と比較する。`status=error` は解析自体には成功し、`success=false` とする。受信バイト列の末尾に `\0` を加える責任は呼び出し側にある。

## 8. `firmware/lora.h` / `lora.cpp`

```cpp
bool lora_init();
bool lora_send(const uint8_t *data, size_t length);
int lora_receive(uint8_t *buffer, size_t buffer_size, uint32_t timeout_ms);
```

| 関数 | 引数 | 戻り値 | 失敗条件と副作用 |
|---|---|---|---|
| `lora_init` | なし | 初期化成功なら `true` | SPI、無線設定、モジュール初期化の失敗で `false`。使用GPIOと無線設定は `pins.h` / `app_config.h` から取得する。 |
| `lora_send` | 送信データ、バイト数 | 指定したパケットの送信が成功したら `true` | null引数、長さ0、モジュールが許容するペイロード長超過、送信失敗で `false`。終端 `\0` は送らない。 |
| `lora_receive` | 出力バッファ、その容量、待機時間ms | 受信バイト数は正数、タイムアウトは0、受信エラーは-1 | 容量を超えるパケットを黙って切り詰めず、エラーとして扱う。受信データには `\0` を付けない。 |

呼び出し側は `lora_receive()` に渡す容量を、バッファ実容量より1バイト少なくし、受信後にJSON解析用の `\0` を追加する。具体的なSPI操作やライブラリ呼び出しは `lora.cpp` 内に閉じ込める。

## 9. 未決定の実機依存事項

SHT40I単体の確認では`firmware/sht40.h` / `sht40.cpp`を使用する。
`bool sht40_init()`はWire初期化とアドレスへのACKを確認する。
`bool sht40_read(float *temperature, float *humidity)`は℃と%RHを取得し、
未初期化・null・I2C失敗・CRC不一致ではfalseを返し両出力を保持する。
GPIOは`pins.h`、通信設定と確認周期は`app_config.h`へ定義する。
本体の`sensors_read`への統合はまだ行わない。
手順・制限は[SHT40Iの確認手順](sht40_hardware_check.md)を参照する。

土壌水分センサー単体の確認は`firmware/tests/soil_hardware_check/`を使用する。
`SOIL_MOISTURE_PIN`で指定したADC入力の生値とmVを表示し、パーセント換算は行わない。
取得・表示は標準ADC APIを使用する。本体への統合は未実施。
手順・測定範囲の制限は[土壌水分センサーの確認手順](soil_hardware_check.md)を参照する。

- ESP32、LoRaモジュール、センサーの型番と配線
- LoRa周波数、出力、変調設定と、使用するArduinoライブラリ
- センサーの校正式と異常値の判定方法
- 実機の最大ペイロード長に合わせたバッファ容量

これらを決める際は `app_config.h`、`pins.h`、関係する `.cpp` と本書を更新する。
