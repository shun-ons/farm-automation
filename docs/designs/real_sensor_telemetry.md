# 実測Telemetryの送信実験

## 相手側との取り決め（2026-10-31）

相手側の土壌電圧mV対応・水やり判定ACKはPR #25でmainへ反映済み（`abfe483`）。
この作業ではその変更を取り込み、Go側の実装は追加変更しない。昨日成功したJSONのキー・LoRa設定・フレーミングを使い、
送信する数値を実測値に置き換える。

| キー | 今回の実験で入れる実測値 |
|---|---|
| `soil_moisture` | 土壌センサー出力電圧mV。水分率%ではない |
| `temperature` | SHT40Iの温度℃ |
| `humidity` | SHT40Iの相対湿度%RH |

送信例（数値は例。実際は測定値に変化する）:

```json
{"type":"telemetry","device_id":"field-node-01","sequence":1,"soil_moisture":1998.0,"temperature":25.5,"humidity":39.8}
```

受信側はPR #25を含む版をビルド・起動する。取り込み前の旧版には土壌0～100の検証があり、
mV値を拒否するため更新が必要。現行の起動処理は3.3V給電用の乾燥しきい値2100mVを使う。
項目名は同じでも単位が異なるため、ログ・記録・今後の水やり判定で%と混同しない。

## 測定と送信

SHT40Iは既存のI2C・CRC検証済みAPIを使う。土壌は`analogReadMilliVolts`で測り、
校正や0～100への換算は行わない。送信側では電圧0～3300mV、温度-30～70℃、
湿度0～100%RHを検証する。数値は小数1桁、JSON末尾にLFを1つ付け、NULは送らず、
終端込み200バイト以内とする。

土壌電圧の検証範囲はADCの精度保証範囲ではなく、ESP32-C3のADCで飽和する可能性がある。
未接続入力も電圧値を返すため、値が範囲内でもセンサーの接続正常を保証しない。

初期化失敗時は送信を停止する。配線確認後に再接続・リセットで再初期化する。
読取失敗（I2C/CRC/範囲外）では全出力を保持してfalseを返し、その周期は送信せず、
sequenceも増やさず、10秒後に再計測する。前回値やダミー値で代用しない。

LoRaドライバ、EV2レジスタ、UART9600bps、送信後5秒のACK待ち、処理終了後10秒待機、
自動再送なしは従来どおり。USBログは115200bps。

## 今日の実験手順

1. USBを抜き、[配線メモ](field_node_wiring.md)で全配線を照合する。
   SHT40IはVDD=3V3、GND共通、SDA=D4、SCL=D5。
   土壌はVCC=3V3、GNDとDIS=GND、OUT=D0。EV2は昨日成功した配線・設定を使う。
2. 相方側で、昨日の受信コードのmV対応版が起動していることを確認する。
   土壌1998.0は1998mVとして扱い、0～100への制限や%表示を適用しない。
3. アンテナ装着後にUSB接続し、Arduino IDEで本体`firmware/firmware.ino`を開く。
   ESP32C3 Dev Module、USB CDC On Boot=Enabled、現在のポートを選んで検証・書き込みする。
   センサー単体確認用スケッチを選ばない。
4. シリアルモニタを115200bps、タイムスタンプ表示ありで開く。
5. `event=init result=PASS`に続き、`component=sensors mode=real soil_moisture=...`、
   `event=encoded payload=...`が出ることを確認する。
6. 相方の受信ログと同じsequence・土壌mV・温湿度になっているか照合し、3周期以上記録する。
   正常ACKが返る場合は`event=ack ... status=ok`を確認する。
   ACKの`message`が空でなければ同じ行の`message=...`に表示する
   （例: `status=ok message=Water Required`）。本文がない場合は表示を省く。
   ACKなしの片方向実験では、`ack_timeout`でも受信ログが一致すれば片方向は成功。
7. 乾いた状態と湿った状態で土壌電圧を比較する。SOIL LIMITを超えて挿さず、
   上部の電子部品・SHT40Iを濡らさない。両側の時刻付きログと使用コミット、土の条件を保存する。
   生ログはGitへ追加しない。

## PCテスト

`firmware/tests/sensors_test.cpp`で、ADC設定、取得値の更新、I2C失敗、範囲外、
null引数、出力保持、再初期化をmockで検証する。SHT40IのCRCは既存の単体テストで確認する。

```sh
c++ -std=c++11 -Wall -Wextra -Werror -Ifirmware/tests/sensors_mock -Ifirmware \
  firmware/sensors.cpp firmware/tests/sensors_test.cpp -o /tmp/farm-real-sensors-test
/tmp/farm-real-sensors-test
```

`-DNDEBUG`でも確認する。JSON生成のテストは既存キーにmV値を入れた例、境界、
送信長、範囲外を検証する。Go側は取り込んだPR #25の実装を使う。
PCテストは実機のセンサー接続や無線到達を保証しない。

## 相方のACK形式（確認済み）

```json
{"type":"ack","sequence":14,"status":"ok","water_required":false}
```

末尾にLF（0x0A）を1つ付け、宛先ヘッダー・NULは付けない。
sequenceはTelemetryと同じ番号。正常時のmessageは省略してよい。
water_requiredはJSONのbool型に限り、文字列・数値・null・重複キーは拒否する。
受信した判断を`status=ok water_required=false`または`status=ok water_required=true`と表示する。
項目がない従来のACKも受け付け、その場合は判断を表示しない（falseとは区別する）。
messageがある場合も従来どおり併記する。水やりの判断はサーバ側の結果の表示のみで、
この変更によってポンプ等を操作することはない。

## 実機で確認できた結果（2026-10-31）

利用者から共有された17:31台のログでは、sequence 1～4の実測Telemetry送信後、
それぞれ約2秒で同じ番号の`status=ok water_required=false`を受信・表示した。
このログではtrueの実機表示、到達距離、センサーの絶対精度は確認していない。
水やり判定の妥当性や自動給水の動作確認を意味しない。

PCでは実測読取・LoRa・周期制御・型の6種類を通常/NDEBUGで実行して成功し、
ESP32向け本体コンパイルも成功した。water_requiredのtrue/false/省略表示はmockで確認した。
ACKのJSON解析テストはcJSONのホスト用実装がないためコンパイル確認までで、
そのテスト全体の実行は未完了。実機ログでfalseの受信・表示を確認した。
