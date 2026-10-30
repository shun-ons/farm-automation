# EV2の設定読み出し確認

対象: XIAO ESP32-C3 + E220-900T22S(JP)-EV2。2026-10-24作成。

## 配線

USBを抜いて配線する。XIAOのUSBを電源とし、5V/VUSB→EV2 VCC、GND→GND。
XIAOの3V3とEV2のVDDは接続しない。アンテナを取り付ける。

| XIAO | GPIO | EV2 |
|---|---|---|
| D6 TX | 21 | RXD |
| D7 RX | 20 | TXD |
| D2 | 4 | M0 |
| D3 | 5 | M1 |
| D1 | 3 | AUX |

## 実行

1. Arduino IDEで `firmware/tests/lora_hardware_check/lora_hardware_check.ino` を開く。
2. ボードは従来どおりESP32C3 Dev Module、USB CDC On BootはEnabled。
3. 接続中のポートを選択し、検証・書き込みする。
4. シリアルモニタを115200bpsで開く。約10秒ごとに確認結果を出す。

このスケッチの `lora.cpp`、`lora.h`、`pins.h`、`app_config.h` は、本体ファイルへの
相対シンボリックリンク。macOSではリポジトリ内の配置を保って開く。
通常の `firmware.ino` は変更せず、確認スケッチを選んだときだけ診断を実行する。

`event=aux_check result=PASS aux=HIGH` と `event=read_config result=PASS`、
続くレジスタ0x00～0x05の6行を確認する。実際の値は推測せず記録する。
AUXがPASSでも、UART応答がなければ通信成功とは扱わない。
FAIL時はUSBを抜いて配線・電源を確認する。読み出しの再試行は設定を変更しない。
通常のセンサー処理へ戻すには `firmware/firmware.ino` を書き込む。

## 実装範囲と制限

- M0/M1をHighにし、設定モードに留める。無線送受信を開始しない。
- AUXは入力。未接続時のHigh誤検出を減らすため内部プルダウンを使用。
- AUXが2ms以上Highで安定するまで、最大1秒待つ。モード変更後は100ms待機。
- UART1をGPIO20/21に割り当て、9600bps・8N1。USBログとは別系統。
- `C1 00 06` だけを送信し、`C1 00 06` + 6バイトの応答を検査。
- 設定書き込み・暗号キーレジスタの読み出しは行わない。
- 受信全体に1秒の期限を設け、部分受信で延長しない。完了後20msの無受信を確認。
- 給電直後のver.1互換形式を対象とする。Strict Modeの追加情報付き応答は対象外。
- PCテストとコンパイル成功は、実機の配線・電源・無線通信成功を保証しない。

## PCテスト

リポジトリ直下で実行する。

```sh
clang++ -std=c++11 -Wall -Wextra -Werror -Ifirmware/tests/lora_mock -Ifirmware firmware/lora.cpp firmware/tests/lora_test.cpp -o /tmp/farm-lora-test
/tmp/farm-lora-test
```

`-DNDEBUG` を追加した場合も同じ検査を実行する。未初期化、AUX Low、分割受信、
無応答、欠損、ヘッダ不正、余分なバイト、書き込み失敗、継続する不要データ、
遅すぎる受信、時計の周回、失敗後の復帰を検査する。

## 根拠

- [公式データシート](https://dragon-torch.tech/wp-content/uploads/2026/10/E220-900T22S_22L_JP_ver2.0.md): 第5.3節の設定モード9600bps・8N1と切替待機、第10章の読み出しコマンド。
- [公式コマンド書式](https://support.dragon-torch.tech/docs/lora/E220_ver.2.0/E220_ver.2.0_10/): 表22。
- [公式正誤表](https://dragon-torch.tech/wp-content/uploads/2026/04/E220-900T22SJPR2_E220-900T22LJP_Datasheet-Firmware-ver.2.0-Rev.1.0.2-Errata.pdf): 無線初期値の訂正あり。SF9等を読み出しの期待値に固定しない。今回書き込みは行わない。

## 実機確認記録（2026-10-24）

ユーザーがArduino IDEから確認用スケッチを書き込み、シリアルモニタで取得した
ログを共有した。対象は上記構成の1台。AUX安定確認とUART設定読み出しはPASS。
無線送受信、相手側EV2との疎通、ACK往復は未確認。

共有されたログを以下に保存する。先頭の `NFO` は原文のまま残す。

```text
NFO component=lora mode=config event=aux_check result=PASS aux=HIGH
INFO component=lora mode=config event=read_config result=PASS
INFO component=lora register=0x0 value=0x00
INFO component=lora register=0x1 value=0x00
INFO component=lora register=0x2 value=0x68
INFO component=lora register=0x3 value=0x00
INFO component=lora register=0x4 value=0x00
INFO component=lora register=0x5 value=0x40
```

これは設定値の読み出し結果であり、採用する無線設定の確定値ではない。
設定変更前に公式資料・正誤表と照合する。暗号キーは今回の読み出し対象外。
今後ログを追加する場合も、秘密情報・端末固有情報を確認し、必要な検証記録だけを残す。

## 初期通信向け設定の準備

読み出し専用スケッチとは別に、`firmware/tests/lora_configure/lora_configure.ino`
を用意した。こちらは不揮発設定を変更するため、通常の読み出し確認と区別して扱う。
実機ではまだ実行していない。

| 項目 | 今回読み出した値 | 初期通信向けの設定 |
|---|---|---|
| アドレス | 0x0000 | 0x0001 |
| 通常時のUART速度 | 9600bps | 9600bps |
| 無線設定 | SF7 / BW125kHz（0x02 = 0x68） | SF9 / BW125kHz（0x02 = 0x70） |
| サブパケット長 | 200バイト | 200バイト |
| 送信出力コード | 0（0x03 = 0x00） | 1（0x03 = 0x01、正誤表の12～13dBm設定） |
| チャンネル | CH0 | CH0（920.6MHz） |
| 送信方法 | 通常送信（宛先情報を付加） | 透過送信 |
| UARTへのRSSI付加 | 無効 | 無効 |
| 共通キー | 読み出していない（書き込み専用） | 初期疎通用0x0000。認証用途ではない |

設定対象の0x00～0x05は `00 01 70 01 00 00`。
0x06～0x07には初期疎通用キーを書き込むが、ログへ出力しない。
両側のEV2で設定を合わせる必要があり、片側だけの変更では通信確認できない。

### 操作と確認

1. 設定内容を確認してから、専用の `lora_configure.ino` を開いて書き込む。
2. シリアルモニタを115200bpsで開き、行末を「改行」または「CRおよびLF」にする。
3. `APPLY` を送信したときだけ1回実行する。起動・リセットだけでは設定を書き込まない。
4. 製品バージョン0x20（22S ver.2.0）と、Strict Modeが無効であることを確認してから書き込む。
5. 書き込み応答の値を検査後、0x00～0x05を再読し、すべて一致した場合だけPASS。
6. PASS後はUSBを抜き差しし、読み出し専用スケッチを改めて書き込む。
   `00 01 70 01 00 00` が保持されていることを確認する。

書き込み成功後も設定モードに留まり、無線送信は行わない。
FAIL時も設定の一部が変わっている場合がある。自動再試行や元の値への自動復元は行わず、
読み出し専用スケッチで状態を確認する。キーは書き込み専用のため、応答検査までであり、
保存状態の読み戻し検証はできない。無線往復での検証は後続作業。

PCテストでは、正しいコマンド順序・書き込み応答・読み戻し一致に加えて、
各段階の無応答、別製品、Strict Modeの拒否、無効な付加情報ビットの許容、応答不一致、
失敗時の後続操作停止を検証する。

### 設定実行時のFAILと追加診断（2026-10-24）

ユーザーの画面で、New Line・115200bpsでAPPLYを送信後、以下を確認した。

```text
ERROR component=lora event=configure_and_verify result=FAIL
INFO component=lora event=finished mode=config
```

このログだけでは初期化、製品情報取得、互換性検査、書き込み応答、読み戻しの
どこで失敗したか判別できず、設定が変更されていないとも断定できない。
APPLYの再実行前に読み出し専用スケッチへ戻して調べる。

読み出し専用スケッチに `event=read_device_info` と、成功時の `version`（0x08）、
`flags`（0x09）表示を追加した。どちらも読み出しのみで、秘密キーは対象外。
追加診断の結果は次節に記録する。


### 追加診断結果と判定修正（2026-10-24）

ユーザーが共有した追加ログでは、0x00～0x05は `00 00 68 00 00 40` のまま、
製品情報の読み出しもPASSし、`version=0x20 flags=0x14` を確認した。
この組み合わせは旧コードの書き込み前検査で拒否されるため、今回の実行では
設定書き込みコマンドを送信する前に停止したと判断できる。

旧判定は `flags & 0x7C` を検査し、Strict Modeが無効でもbit4/bit2を拒否していた。
[メーカー資料6.9節](https://support.dragon-torch.tech/docs/lora/E220_ver.2.0/E220_ver.2.0_6/)
では、Strict Modeが有効なときだけ拡張設定の該当機能が有効になる。
判定を `flags & 0x40` に修正し、実測値0x14を許容する回帰テストを追加した。
Strict Modeが有効な場合と、別製品バージョンの場合の拒否は維持する。
拡張レジスタ0x09自体は書き換えない。

修正後のPCテストとコンパイルを確認し、以下の実機結果を得た。

### 設定適用成功と再読み出し（2026-10-24）

ユーザーが修正版の設定スケッチでAPPLYを実行し、次の結果を共有した。

```text
INFO component=lora event=configure_prompt command=APPLY
INFO component=lora target_registers=00,01,70,01,00,00
INFO component=lora event=configure_and_verify result=PASS
INFO component=lora event=finished mode=config
```

続いてUSBの抜き差し後に読み出し専用スケッチで確認する手順を案内し、
ユーザーから次の再読み出しログを受領した。

```text
INFO component=lora mode=config event=aux_check result=PASS aux=HIGH
INFO component=lora mode=config event=read_config result=PASS
INFO component=lora register=0x0 value=0x00
INFO component=lora register=0x1 value=0x01
INFO component=lora register=0x2 value=0x70
INFO component=lora register=0x3 value=0x01
INFO component=lora register=0x4 value=0x00
INFO component=lora register=0x5 value=0x00
INFO component=lora mode=config event=read_device_info result=PASS
INFO component=lora version=0x20 flags=0x14
```

0x00～0x05が目標値と一致し、0x09の値は0x14のまま。
確認できた範囲は1台の設定適用と再読み出し。電源操作そのものはログに含まれない。
キーは読み戻し対象外。無線送受信とACK往復は引き続き未確認。
