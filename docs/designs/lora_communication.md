# EV2通常通信の確認

対象はXIAO ESP32-C3とE220-900T22S(JP)-EV2の1対1初期通信。
配線と初期設定の操作は [設定確認手順](lora_hardware_check.md) を参照する。

## 動作

- 通常スケッチは設定を読み取って `LORA_FIELD_CONFIG` と照合する。ver.2.0、Strict Mode無効を確認し、M0/M1をLowへ切り替える。設定は書き換えない。
- EV2用UART1は9600bps・8N1、USBログは115200bps。
- ダミーセンサーのJSONにLFを1つ付ける。NULは送らず、LF込み200バイトを上限とする。
- UART送出完了後から5秒待つ。同じ番号のok/error ACKで終了し、不正ACK・番号違いでは期限を延長しない。
- 初期実験では再送しない。処理終了から10秒待って次の計測へ進む。
- 受信はLF/CRLFを除去し、分割受信と連続した複数行を扱う。サイズ超過・埋込みNUL・2秒途切れた未完行では、次のLFまで破棄して復帰する。
- UART書き込みや送出完了待機が失敗した場合、部分行への追記を防ぐため通常送信を停止する。復旧は電源・配線を確認したうえで明示的に再初期化する。

## PC検証

テストは `firmware/tests/` に置く。製品コードをテスト用に置き換えず、GPIO・UART・時刻をmockに置き換えて検証する。

```sh
c++ -std=c++11 -Wall -Wextra -Werror -Ifirmware/tests/lora_mock -Ifirmware \
  firmware/lora.cpp firmware/tests/lora_test.cpp -o /tmp/farm-lora-config-test
c++ -std=c++11 -Wall -Wextra -Werror -Ifirmware/tests/lora_mock -Ifirmware \
  firmware/lora.cpp firmware/tests/lora_transport_test.cpp -o /tmp/farm-lora-transport-test
c++ -std=c++11 -Wall -Wextra -Werror -Ifirmware/tests/lora_mock -Ifirmware \
  firmware/tests/firmware_cycle_test.cpp -o /tmp/farm-firmware-cycle-test
```

各実行ファイルは外部から30秒の実行期限を付けて実行する。期限切れなら終了させ、成功とは扱わない。
`-DNDEBUG` を追加したビルドでも同じ検証を行う。

| テスト | 確認対象 |
|---|---|
| `lora_test.cpp` | 既存の設定読出し・明示的な設定書込みの回帰検証 |
| `lora_transport_test.cpp` | 初期化時の設定照合、LF送信、上限、AUX/UART失敗、LF/CRLF、分割受信、行破棄と復帰、時刻の桁あふれ |
| `firmware_cycle_test.cpp` | ACK番号照合、不正ACKを無視する制御、固定5秒期限、error ACK、10秒待機、失敗分岐、sequenceの桁あふれ |
| `protocol_test.cpp` | 実際のJSON生成・ACK解析。cycleテストの解析mockとは別に実行する |

cycleテストはUART・センサー・JSON関数をmockにするため、実際のUARTやJSON解析そのものの証明にはならない。設定確認用2スケッチと本体をESP32-C3向けにコンパイルし、共通ファイルの変更で診断機能が壊れていないことも確認する。

## 実機検証（PC検証とは別）

1. USBを抜いて配線を確認し、EV2にアンテナを装着する。相手側もUART・周波数・変調・透過方式・暗号キーを合わせる。
2. 通常の `firmware/firmware.ino` を選び、ESP32C3 Dev Module、USB CDC On Boot Enabledで書き込む。
3. シリアルモニタを115200bpsで開き、`component=lora event=init result=PASS` を確認する。FAILなら先に設定・配線・電源を確認し、設定書込みを自動再試行しない。
4. 相手側Goサーバを接続し、同じsequenceの `event=ack ... status=ok` を確認する。UART送出成功やAUX Highだけで往復成功とは扱わない。
5. 相手を停止し、`event=ack_timeout` と、その後10秒待って次周期へ進むことを確認する。
6. 番号違い、不正JSON、error ACK、サイズ超過・未完行の後の正常ACKも確認する。ログの時刻で5秒期限が延長されていないことを確認する。

ここに記載した実機検証は、実施してログを確認するまで未確認とする。
