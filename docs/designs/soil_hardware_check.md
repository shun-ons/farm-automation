# Maker土壌水分センサーの出力確認

対象: XIAO ESP32-C3、Cytron MAKER-SOIL-MOISTURE（秋月130178）。
SHT40I確認と同じセンサー単体確認作業の一部として使用する。
`firmware.ino`と`sensors.cpp`のダミー値は変更しない。
このスケッチはSHT40IやLoRaを制御しない。

## 配線

USBを抜いてから作業し、線の色ではなくセンサー端子名を確認する。

| センサー | XIAO |
|---|---|
| VCC | 3V3（5Vには接続しない） |
| GND | GND |
| OUT | D0 / A0 / GPIO2 |
| DIS | GND（HIGHで停止するため通常動作ではLOW） |

3V3とGNDはSHT40Iと共用できる。既存LoRa配線とGPIOは重複しない。
GPIO2は起動設定にも関わる端子。接続後に起動できなくなった場合はUSBを抜き、
OUTだけ外して起動が戻るかを確認し、端子割り当てを再検討する。

## 実行

1. `firmware/tests/soil_hardware_check/soil_hardware_check.ino`をArduino IDEで開く。
2. ESP32C3 Dev Module、USB CDC On Boot=Enabled、接続中のポートを選択する。
3. 検証成功後に書き込み、シリアルモニタを115200bpsで開く。
4. 最初はプローブを空気中に置き、時刻付きで5行程度記録する。
5. その後、乾いた土と湿った土を同じ深さ・同じ挿し方で比較する。
   基板のSOIL LIMITを越えて挿さず、コネクターや上部の電子部品は濡らさない。

約2秒ごとに`INFO component=soil mode=real event=sample raw=... millivolts=...`
を出力する。`raw`は12bitのADC値（0〜4095）、`millivolts`は校正済みのADC電圧値。
両者はそれぞれ別のADC変換なので、完全に同一時点の値ではない。
ESP32標準APIだけを使用し、追加ライブラリは不要。
共有ヘッダーは本体への相対シンボリックリンクなので、フォルダ配置を保つ。

## 判定と制限

- 水分が多いほど出力電圧が下がる。まず相対的な変化を確認する。
- メーカーは本製品を定性的な測定用としている。出力を体積含水率などの
  絶対的な水分パーセントとして扱わない。今回パーセント換算は行わない。
- 11dB設定のESP32-C3の公称測定範囲は0〜2500mV。
  rawが4095付近に張り付く場合、範囲超過の可能性があり、電圧を正確と扱わない。
- 0や固定値だけでは未接続・配線間違い・ADCエラーを区別できない。
  数値が表示されたことだけでセンサーの接続成功とは判定しない。
- テスターがあればOUT-GND間の電圧と比較できる。
- 動作確認ログはリポジトリ外へ保存し、Gitへ追加しない。

このスケッチは標準APIによる取得・表示のみ。PCでADC値を固定する模擬テストでは
実機の配線や乾湿の応答を確認できないため、コンパイルと実機の比較で検証する。
コンパイルには30秒の上限を設ける。

## 参照

- [Cytron製品情報](https://www.cytron.io/p-maker-soil-moisture-sensor)
- [Arduino ESP32 ADC API](https://docs.espressif.com/projects/arduino-esp32/en/latest/api/adc.html)
- [XIAO ESP32-C3端子表](https://wiki.seeedstudio.com/XIAO_ESP32C3_Getting_Started/)
