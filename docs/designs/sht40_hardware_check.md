# SHT40Iの温湿度読み取り確認

対象はXIAO ESP32-C3と秋月 AE-SHT40I-AD1F-R2-SIP4（販売コード130207）。
通常の`firmware.ino`と`sensors.cpp`は引き続きダミー値を使用する。
この確認スケッチはLoRaの制御・送信と土壌水分の測定を行わない。

## 配線

USBを抜いて配線する。端子の並びを裏返して推測せず、基板の印刷で照合する。

| センサー | XIAO |
|---|---|
| VDD | 3V3（5Vには接続しない） |
| GND | GND（EV2と共用可） |
| SDA | D4 / GPIO6 |
| SCL | D5 / GPIO7 |

基板にはI2Cプルアップ抵抗が実装されている。4本をブレッドボードの同じ導通列に入れない。
既存EV2の配線とはGPIOが重複しない。アンテナは取り付けたままにする。

## 実装

- ESP32標準のWireを使い、追加ライブラリは不要。
- アドレス0x44、100kHz、I2C処理のタイムアウト50ms。
- 起動待ち1ms後、アドレスへのACKを検査。ACKだけでは製品識別を保証しない。
- 0xFDで高精度測定を開始し10ms待ち、6バイトを取得する。
- 温度・湿度それぞれのCRC-8（初期値0xFF、多項式0x31）を検査する。
- 温度は`-45 + 175 * raw / 65535`℃、湿度は`-6 + 125 * raw / 65535`%RH。
  湿度はメーカー指定どおり0〜100へ制限する。ヒーターは使用しない。
- 通信失敗・不足データ・CRC不一致では両方の出力値を更新せずfalseを返す。
- 約2秒ごとに測定する。初期化失敗時はFAILを繰り返し表示し、再起動でやり直す。

## 実機確認

1. `firmware/tests/sht40_check/sht40_check.ino`をArduino IDEで開く。
2. ESP32C3 Dev Module、USB CDC On Boot=Enabled、接続中のポートを選ぶ。
3. 検証成功を確認してから書き込む。シリアルモニタは115200bps。
4. `INFO component=sht40 mode=real temperature=... humidity=...`が繰り返し表示される。
   温度の単位は℃、湿度は%RH。値は環境で変わり、ダミー値との一致を要求しない。
5. FAILならUSBを抜き、電源・SDA/SCL・はんだ付けを確認する。

確認スケッチ内の共有ファイルは本体への相対シンボリックリンク。
リポジトリ内の配置を保つ。戻す場合は目的のブランチの`firmware.ino`を書き込む。
コンパイルやPCテストだけで実機接続・測定精度の確認済みとはしない。

## PCテスト

`firmware/tests/sht40_mock`でWireと待機を置き換える。
`sht40_test.cpp`はCRC既知値、変換、湿度上下限、null、初期化失敗、
書込失敗、NACK、短い受信、読取失敗、データ破損、出力保持を検査する。
通常ビルドと`-DNDEBUG`で実行する。各コンパイル・実行は30秒で打ち切る。

```sh
clang++ -std=c++11 -Wall -Wextra -Werror \
  -Ifirmware/tests/sht40_mock -Ifirmware \
  firmware/sht40.cpp firmware/tests/sht40_test.cpp -o /tmp/farm-sht40-test
```

## 参照

- [秋月製品情報](https://akizukidenshi.com/catalog/g/g130207/)
- [基板回路図](https://akizukidenshi.com/goodsaffix/AE-SHT4XI-SIP4_sch.pdf)
- [Sensirion SHT4xIデータシート Version 4](https://akizukidenshi.com/goodsaffix/SHT4xI.pdf)
  （Quick Start、CRC、コマンド、変換式）
