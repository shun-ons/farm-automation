# 畑センサー通信システム コーディング規則

## 1. 目的

本書は、畑センサー通信システムにおけるコーディング規則を定義する。

対象:

- マイコン側: C++ / Arduino IDE（ESP32）
- サーバ側: Go

目的:

- 可読性を保つ
- 命名を統一する
- レビューしやすくする
- 将来の拡張時に構造を崩しにくくする
- バグの入り込みやすい実装を避ける

---

# 2. 共通原則

## 2.1 小さく書く

1つの関数に複数の責務を持たせない。

悪い例:

```text
センサー取得
+ JSON生成
+ LoRa送信
+ エラー処理
+ ログ
```

を1関数にまとめる。

良い例:

```text
read_sensor()
encode_telemetry()
send_packet()
```

に分離する。

---

## 2.2 名前で役割が分かるようにする

略語を乱用しない。

悪い例:

```text
proc()
tmp()
val()
mgr()
```

良い例:

```text
read_soil_moisture()
telemetry
response_timeout
lora_client
```

---

## 2.3 マジックナンバーを避ける

悪い例:

```cpp
delay(10000);
```

良い例:

```cpp
constexpr unsigned long SEND_INTERVAL_MS = 10000;
```

Go:

```go
const responseTimeout = 5 * time.Second
```

---

## 2.4 コメントは「なぜ」を書く

悪い例:

```cpp
// 5秒待つ
delay(RESPONSE_TIMEOUT_MS);
```

良い例:

```cpp
// サーバ応答待ち時間を確保する
delay(RESPONSE_TIMEOUT_MS);
```

コードを読めば分かる内容はコメントしない。

---

# 3. ファイル命名規則

原則として小文字を使用する。

## C++ / Arduino

```text
firmware.ino
sensors.cpp
sensors.h
lora.cpp
lora.h
protocol.cpp
protocol.h
```

複数単語:

```text
soil_sensor.cpp
power_manager.cpp
```

形式:

スケッチはフォルダ名と同じ名前の `.ino`、補助ファイルは `snake_case.cpp` / `snake_case.h` とする。

---

## Go

```text
main.go
telemetry.go
serial.go
protocol.go
telemetry_service.go
```

Goのファイル名も:

```text
snake_case.go
```

とする。

---

# 4. C++ 命名規則

## 4.1 関数

```text
snake_case
```

例:

```cpp
sensors_init()
sensors_read()
lora_send()
protocol_decode_response()
```

モジュール名をprefixに付ける。

例:

```text
sensors_*
lora_*
protocol_*
```

これによりモジュール間の名前衝突を防ぐ。

---

## 4.2 変数

```text
snake_case
```

例:

```cpp
soil_moisture
response_timeout_ms
tx_buffer
sequence_number
```

---

## 4.3 定数・マクロ

```text
UPPER_SNAKE_CASE
```

例:

```cpp
constexpr char DEVICE_ID[] = "field-node-01";
constexpr unsigned long RESPONSE_TIMEOUT_MS = 5000;
constexpr size_t TX_BUFFER_SIZE = 256;
```

---

## 4.4 型

構造体型:

```text
snake_case_t
```

例:

```cpp
telemetry_t
server_response_t
sensor_data_t
```

---

## 4.5 enum

型:

```cpp
enum device_state_t {
    DEVICE_STATE_IDLE,
    DEVICE_STATE_SENDING,
    DEVICE_STATE_WAITING_RESPONSE
};
```

値:

```text
UPPER_SNAKE_CASE
```

---

## 4.6 bool

真偽値が分かる名前を付ける。

例:

```text
is_connected
has_response
sensor_valid
```

---

# 5. C++ コードスタイル

## 5.1 インデント

4スペース。

Tabは使用しない。

---

## 5.2 波括弧

```cpp
if (condition) {
    do_something();
}
```

関数:

```cpp
bool sensors_init()
{
    ...
}
```

---

## 5.3 1行の長さ

目安:

```text
100文字以内
```

必要なら適切に改行する。

---

## 5.4 NULLチェック

ポインタ引数は必要に応じて確認する。

```cpp
if (out == nullptr) {
    return false;
}
```

---

## 5.5 戻り値

失敗し得る処理は戻り値を必ず確認する。

悪い例:

```cpp
lora_send(data, len);
```

良い例:

```cpp
if (!lora_send(data, len)) {
    Serial.println("ERROR: LoRa send failed");
}
```

---

# 6. Arduino固有規則

## 6.1 エラーの扱い

初期実験では初期化・読取・送信・解析の成否を `bool` で返す。受信はバイト数を返し、0以下をタイムアウトや失敗として扱う。失敗の理由を区別する必要が出たら、C++の `enum` 等で表現する。

---

## 6.2 ログ

`setup()` で `Serial.begin()` を呼び、`Serial.print()` / `Serial.println()` でログを出す。ログにはレベルとコンポーネント名を含める。

例:

```cpp
Serial.print("INFO component=lora TX sequence=");
Serial.println(sequence);
```

---

## 6.3 GPIO番号

`firmware.ino` に直接書かない。

```text
pins.h
```

にまとめる。

---

## 6.4 設定値

調整可能な値は:

```text
app_config.h
```

へまとめる。

---

# 7. Go 命名規則

GoではGo公式の慣習を優先する。

---

## 7.1 package

短い小文字。

例:

```text
lora
domain
service
protocol
```

避ける:

```text
lora_utils
common
helpers
```

---

## 7.2 変数

```text
camelCase
```

例:

```go
deviceID
sequence
soilMoisture
responseTimeout
```

---

## 7.3 公開識別子

```text
PascalCase
```

例:

```go
Telemetry
Response
DecodeTelemetry
NewClient
```

---

## 7.4 非公開識別子

```text
camelCase
```

例:

```go
validateTelemetry
serialPort
responseTimeout
```

---

## 7.5 interface

役割を表す名前にする。

例:

```go
type Client interface {}
type Repository interface {}
```

1メソッドinterfaceではGo慣習を利用してよい。

例:

```go
Reader
Writer
Closer
```

---

# 8. Go コードスタイル

## 8.1 gofmt

すべてのGoコードは:

```bash
gofmt
```

を適用する。

手動フォーマット規則よりgofmtを優先する。

---

## 8.2 エラー処理

エラーを無視しない。

悪い例:

```go
data, _ := json.Marshal(v)
```

良い例:

```go
data, err := json.Marshal(v)
if err != nil {
    return fmt.Errorf("encode response: %w", err)
}
```

---

## 8.3 エラーラップ

```go
fmt.Errorf("read serial port: %w", err)
```

のようにコンテキストを加える。

---

## 8.4 panic

通常の通信・入力エラーでpanicしない。

panicを許容するのは:

- 起動不能な設定不備
- プログラム上の不変条件違反

など限定的な場合のみ。

---

## 8.5 context

外部I/Oや待機処理には可能な限り:

```go
context.Context
```

を渡す。

例:

```go
func (c *Client) Receive(ctx context.Context) ([]byte, error)
```

---

# 9. 関数設計

## 9.1 長さ

厳密な行数制限は設けないが、

```text
1関数 = 1責務
```

を守る。

30〜50行を超えて理解しづらくなったら分割を検討する。

---

## 9.2 引数

引数が多すぎる場合はstruct化する。

悪い例:

```go
func Send(id string, seq uint32, soil float64, temp float64, humidity float64)
```

良い例:

```go
func Send(t Telemetry)
```

---

# 10. ログ規則

ログには可能な限り以下を含める。

```text
component
device_id
sequence
status
```

例:

```text
INFO component=lora device_id=field-node-01 sequence=15 event=rx
```

ログに秘密情報を出力しない。

---

# 11. JSONフィールド命名

通信データでは:

```text
snake_case
```

を利用する。

例:

```json
{
  "device_id": "field-node-01",
  "soil_moisture": 35.2
}
```

C++ / Go双方で同じフィールド名を使用する。

---

# 12. ID命名

## device_id

形式:

```text
field-node-XX
```

例:

```text
field-node-01
field-node-02
```

---

## sequence

`uint32` の連番。

初期実験では:

```text
起動ごとに0から開始
```

でよい。

---

# 13. テスト命名

## C++

```text
test_<対象>_<条件>
```

例:

```text
test_protocol_valid_ack
test_protocol_invalid_json
```

---

## Go

Go標準:

```go
func TestDecodeTelemetryValid(t *testing.T)
```

形式:

```text
Test<Function><Condition>
```

---

# 14. TODO規則

TODOには理由を書く。

```cpp
// TODO: 実機センサー確定後に校正値を設定する。
```

可能ならIssue番号を付ける。

```text
TODO(#12):
```

---

# 15. 禁止事項

- 意味不明な1文字変数の乱用
- マジックナンバー
- エラー無視
- 巨大な `setup()` / `loop()`
- 複数モジュールから同一GPIOを直接操作
- LoRaドライバ処理を `firmware.ino` へ直書き
- JSON文字列を複数箇所で手組みする
- デバッグ用コードを残したままmainへマージ

---

# 16. フォーマット・静的解析

## C++ / Arduino

推奨:

```text
clang-format
```

Arduino IDEの「検証・コンパイル」でビルド警告も確認する。

---

## Go

必須:

```bash
gofmt -w .
go vet ./...
go test ./...
```

必要に応じて:

```text
golangci-lint
```

を導入する。

---

# 17. レビュー時チェック

- 名前から役割が分かるか
- エラーを無視していないか
- モジュール責務が混ざっていないか
- 通信フォーマットが仕様書と一致しているか
- sequence処理が正しいか
- ログで原因追跡できるか
- テストを追加すべき変更ではないか
