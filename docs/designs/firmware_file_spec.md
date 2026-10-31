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
    bool has_water_required;
    bool water_required;
};
```

`server_response_t::water_required` はJSONの同名フラグを表す。`has_water_required`で項目の省略とfalseを区別する。ACK受信・表示は実装済み。実際の水やり制御は未実装。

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
| `sensors_read` | 3つの非null出力ポインタ。順に土壌電圧mV、温度℃、相対湿度%RH | すべて取得できたら `true` | 未初期化、null引数、読取失敗で `false`。失敗時の出力値は使用しない。 |

今回の実験では既存の`soil_moisture`フィールドにADCのmV値、温湿度はSHT40IのCRC検証済み実測値を使う。全項目が正常な場合だけ出力を書き換える。失敗周期は送信せず10秒待機する。土壌の含水率への換算は行わない。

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
| `protocol_decode_response` | `\0` 終端された受信JSON、出力構造体 | 有効なACKなら `true` | 不正JSON、`type != "ack"`、`sequence` 欠落または0、`status` が `ok` / `error` 以外、長すぎる `message`、null引数で `false`。`water_required` の欠落・boolean以外、またはerrorとtrueの組み合わせも拒否する。成功時に番号、成否、水やり要求、メッセージを設定する。 |

ACK解析は `sequence` の一致判定を行わない。一致判定は `firmware.ino` が送信番号と比較する。`status=error` は解析自体には成功し、`success=false` とする。受信バイト列の末尾に `\0` を加える責任は呼び出し側にある。

## 8. `firmware/lora.h` / `lora.cpp`

```cpp
bool lora_init();
bool lora_send(const uint8_t *data, size_t length);
int lora_receive(uint8_t *buffer, size_t buffer_size, uint32_t timeout_ms);
```

| 関数 | 引数 | 戻り値 | 失敗条件と副作用 |
|---|---|---|---|
| `lora_init` | なし | 初期化成功なら `true` | UART1・GPIOを初期化し、EV2の設定と製品バージョン・Strict Modeを読戻し確認してM0/M1をLowへ切り替える。設定不一致・無応答・AUX待機失敗で `false`。不揮発設定は書き換えない。 |
| `lora_send` | 送信データ、バイト数 | JSON＋LFのUART送出完了で `true` | null、長さ0、199バイト超、NUL/CR/LF混入、AUX待機・UART送出失敗で `false`。LFを1つ付け、NULは送らない。相手の受信成功はACKで確認する。 |
| `lora_receive` | 出力バッファ、その容量、待機時間ms | 受信バイト数は正数、タイムアウトは0、受信エラーは-1 | LF/CRLFを除いたJSONとNULを返す。空行を無視し、分割・一括受信に対応。サイズ超過・埋込みNUL・2秒途切れた未完行は-1を返し、次のLFまで捨てる。出力容量不足でも切り詰めない。 |

呼び出し側は `lora_receive()` にNULを含むバッファ実容量を渡す。受信時の最大長はCR/LFを含め200バイト。短い待機の期限切れでは部分行を保持し、フレーム確定時だけ出力へコピーする。UART操作は `lora.cpp` に閉じ込める。

`LORA_BAUD_RATE=9600` はEV2用、`SERIAL_BAUD_RATE=115200` はUSBログ用。
AUX待機は最大1秒、UART送出完了待ちは最大1秒。UART書き込み・完了待機失敗後は通常送信を停止し、再初期化なしで追記しない。AUX待機失敗ではUARTに書き込まない。

`firmware_wait_response(sequence)` はUART送出完了後から5秒の残時間を毎回計算して `lora_receive()` に渡す。不正ACK・番号違い・破棄された行はログを残し、期限を延長しない。同じ番号のok/error ACKで待機を終了する。周期末に10秒待ち、自動再送は行わない。

PCテストと書き込み手順は [通常通信の確認手順](lora_communication.md) を参照する。

## 9. 未決定の実機依存事項

SHT40I単体の確認では`firmware/sht40.h` / `sht40.cpp`を使用する。
`bool sht40_init()`はWire初期化とアドレスへのACKを確認する。
`bool sht40_read(float *temperature, float *humidity)`は℃と%RHを取得し、
未初期化・null・I2C失敗・CRC不一致ではfalseを返し両出力を保持する。
GPIOは`pins.h`、通信設定と確認周期は`app_config.h`へ定義する。
本体の`sensors_read`でもこのAPIを使用する。
手順・制限は[SHT40Iの確認手順](sht40_hardware_check.md)を参照する。

土壌水分センサー単体の確認は`firmware/tests/soil_hardware_check/`を使用する。
`SOIL_MOISTURE_PIN`で指定したADC入力の生値とmVを表示し、パーセント換算は行わない。
取得・表示は標準ADC APIを使用する。本体では`analogReadMilliVolts`の値を送信する。
手順・測定範囲の制限は[土壌水分センサーの確認手順](soil_hardware_check.md)を参照する。

- ESP32、LoRaモジュール、センサーの型番と配線
- LoRa周波数、出力、変調設定と、使用するArduinoライブラリ
- センサーの校正式と異常値の判定方法
- 実機の最大ペイロード長に合わせたバッファ容量

これらを決める際は `app_config.h`、`pins.h`、関係する `.cpp` と本書を更新する。

## EV2の設定確認・初期設定API（通常送受信APIとは別）

初期設定の診断には以下を使用する。通常のセンサー周期からは呼び出さない。
具体的な配線・値・操作は [EV2の実機確認手順](lora_hardware_check.md) を参照する。

| 関数 | 責務 |
|---|---|
| `bool lora_check_init()` | GPIOとUART1を設定モード用に初期化する。AUX待機に期限を設ける。設定を書き込まず、設定モードに留まる。 |
| `bool lora_aux_is_ready()` | AUXの現在のHigh/Lowを返す。単独ではUART・無線通信成功を保証しない。 |
| `bool lora_read_config(uint8_t *registers, size_t capacity)` | 0x00～0x05を読み出す。容量不足・無応答・不正応答を拒否し、成功時だけ6バイトをコピーする。 |
| `bool lora_apply_field_config()` | 明示操作専用。22S ver.2.0・互換形式を確認し、初期通信向け設定と疎通用キーを書き込む。応答と設定の再読を検査する。失敗時も一部設定が変わった可能性があるため、自動再試行しない。 |

`lora_apply_field_config()` は独立した設定用スケッチから明示入力で呼ぶ。
無線送信は行わず、キーをログに出力しない。通常スケッチへの自動設定は組み込まない。

`bool lora_read_device_info(uint8_t *registers, size_t capacity)` は0x08の製品バージョンと
0x09の拡張設定を読む診断API。容量2バイト以上を要求し、成功時だけ出力を更新する。
機器の実値を返し、期待バージョンとの一致判定は設定書き込み側で行う。
