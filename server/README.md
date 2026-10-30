# Go Telemetryサーバ

Linux / Go 1.25.7以上で動作する。USBシリアルからTelemetryを読み、検証結果をACKで返す。
ACKの `water_required` は正常なTelemetryの土壌水分電圧が2100mV以上の場合のみtrueとなる。起動処理は3.3V給電用の `domain.SoilDryThreshold3V3` を指定する。5V給電時は `cmd/main.go` の生成引数を `domain.SoilDryThreshold5V`（3100mV）へ変更する。しきい値を環境変数で変更する機能は未実装。

LoRaモジュールのレジスタ設定、M0/M1切替、AUX監視は行わない。

## 起動

```bash
cd server
go mod download
go build -o /tmp/farm-server ./cmd
LORA_DEVICE=/dev/ttyUSB0 /tmp/farm-server
```

`Ctrl+C` または `SIGTERM` で終了する。正常な終了は終了コード0、設定・オープン・継続不能なI/Oの失敗は1。
ログは `log/slog` の標準設定で標準エラーへ出力する。Linuxユーザーには対象デバイスの読み書き権限が必要。

| 環境変数 | 初期値 | 用途 |
|---|---|---|
| `LORA_DEVICE` | 必須 | `/dev/ttyUSB0` や `/dev/serial/by-id/...` |
| `LORA_BAUD_RATE` | `9600` | 1200 / 2400 / 4800 / 9600 / 19200 / 38400 / 57600 / 115200 |
| `LORA_READ_TIMEOUT` | `100ms` | 無受信時のキャンセル確認間隔 |
| `LORA_PARTIAL_TIMEOUT` | `2s` | 未完行の最後の受信からの待機時間 |
| `LORA_WRITE_TIMEOUT` | `2s` | 1フレームのUART書き込み期限 |

時間はGoのduration形式（`100ms`、`2s`など）で、0以下は拒否する。未設定時のみ初期値を使い、空文字の指定はエラーにする。
UARTは8N1・フロー制御なしで開く。**これは実装上の開始設定であり、EV2実機の設定との一致は未確認**。
9600bps、透過送信、付加情報なしなど、両側の機器設定は起動前に合わせる。

## 通信と復旧

[通信ルール](../docs/designs/communication_rules.md)に従い、終端込み200バイトまで受け付ける。
送信はLF、受信はLFまたはCRLF。空行は無視し、分割受信・一括受信に対応する。
長すぎる行や2秒途切れた未完行は、次のLFまで破棄する。その後は受信を続ける。
JSONの解析失敗・sequence=0にはACKを返さず、値の検証失敗には同じsequenceのerror ACKを返す。

シリアルI/OはLinuxのtermios（`golang.org/x/sys/unix`）とGoの非同期I/O・期限設定を使う。
読み取り待機は最大 `LORA_READ_TIMEOUT` ごとにキャンセルを確認する。
書き込みはctxのキャンセルで待機を解除し、`LORA_WRITE_TIMEOUT` またはctxの期限の早い方で打ち切る。
書き込みエラー時は途中まで送信された可能性があるためポートを閉じる。サービスが次の受信を試みるとエラーになり終了する。
自動再送・再接続はしない。書き込み成功はUARTへの受け渡しを意味し、相手への無線到達は保証しない。

## 実機なしの検証

```bash
cd server
go test -race ./...
go vet ./...
go build ./...
```

Linuxの `/dev/ptmx` を使い、追加の実行プログラムなしで仮想シリアルを作る。
テスト対象は設定エラー、長さの境界、LF/CRLF、分割・一括受信、未完行の破棄と復帰、切断、送信期限・キャンセル、Closeによる待機解除。
`cmd/TestRunWithPTY` は実際の起動関数からシリアル受信・解析・正常/error ACK返送・終了まで確認する。
CIでも同じテストを実行する。

## 実機が届いたら

1. [機器調査メモ](../docs/designs/lora_ev2_research.md)と公式資料で、UART形式・無線設定・給電・M0/M1/AUXの配線を確認する。
2. 両側のEV2を設定し、設定値を読み戻す。UARTが8N1と異なる場合は設定を合わせるかドライバを更新する。
3. デバイスパスと権限を確認して起動し、ESP32側のsequenceとサーバのACKを照合する。
4. 実際のUSB切断、Ctrl+C、通信成功率、ACK時間を確認する。

ファームウェアの通信処理とセンサー実測は別途必要。仮想端末の成功は無線疎通の確認ではない。
