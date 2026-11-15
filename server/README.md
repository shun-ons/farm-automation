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

## Docker（Ubuntu/Linux）

`Dockerfile`はGoで静的ビルドし、実行イメージにはバイナリとHTTPS用CA証明書だけを含める。
`.dockerignore`で`.env`・バックアップ・状態ファイルを除外し、Webhook URLをイメージへ入れない。
Composeは非rootで実行し、USBシリアルだけを渡す。HTTPポートは公開しない。
通知時刻はコンテナ内でもJSTの08:00・12:00・21:00。ホストのタイムゾーンに依存しない。
macOSのDockerでは今回のLinux USBシリアル運用を検証していないため、実機運用はUbuntuで行う。

既存の`.env`を引き継げる。未作成なら`.env.example`から作成し、Webhook設定を行う。
初期UID/GIDは1000、シリアルの追加グループは20（Ubuntuのdialout）。異なる場合は
`id -u`、`id -g`、`stat -c %g /dev/ttyUSB0`を確認して、`.env`の
`FARM_UID`・`FARM_GID`・`LORA_GID`を合わせる。
`LORA_HOST_DEVICE`にはホスト上の安定した`/dev/serial/by-id/...`を指定できる。
コンテナ内は`/dev/lora`へ固定し、`.env`の`LORA_DEVICE`と`ALERT_STATE_PATH`はCompose側で上書きする。

```bash
cd ~/dev/farm-automation/server
install -d -m 700 data
docker compose config --quiet
docker compose build
# まず停止状態で作成。既存の受信サービスは継続できる。
docker compose create farm-server
```

`./data`を`/data`へマウントし、既存の`data/alert_state.json`を引き継ぐ。
ホストユーザーが所有・書込み可能であることを確認する。コンテナ再作成や`down`でも状態は残る。
`docker compose config`や`docker inspect`の全出力にはWebhook URLが含まれ得るため、
設定検証は`config --quiet`を使い、全設定を共有しない。

既存のsystemdサービスとコンテナを同時に起動すると、同じシリアルと状態ファイルを取り合う。
運用を切り替えるときは、先に既存サービスを停止・自動起動無効にしてから起動する。

```bash
systemctl --user disable --now farm-lora.service
docker compose up -d --no-build
docker compose logs -f --tail 30 farm-server
```

停止は`docker compose stop`、コンテナ削除は`docker compose down`。
既存サービスへ戻す場合は`docker compose down`の後に
`systemctl --user enable --now farm-lora.service`を実行する。
USBを抜き差しした場合、マッピングを更新するため`docker compose up -d --force-recreate`を使う。
`.env`を変更した場合も`up -d --force-recreate`で反映する（単なる`restart`では環境変数は更新されない）。

イメージ内の単体テストは次で実行する。実際のWebhookには送信しない。

```bash
docker build --target test -t farm-automation-server:test .
```

テスト通知だけを送る場合は、実機ポートを使わずに実行できる。

```bash
docker run --rm --env-file .env farm-automation-server:local --notify-test
```

本体はSIGTERMで終了し、Composeは15秒の終了猶予を設ける。
ログはDockerで最大10MB×3ファイルに制限する。

## Discord通知（Phase 1）

### 常時受信と定時通知（08:00・12:00・21:00 JST）

マイコンからのデータは常時受信し、測定結果のDiscord通知は日本時間の毎日08:00・12:00・21:00に行う。
受信のたびには通知せず、通知時点の最新の正常な測定値で水やりの必要／不要を判定する。
サーバは常時起動しておく。サーバのOSタイムゾーンがUTCでも、通知時刻の基準はJST。

```dotenv
DISCORD_NOTIFICATIONS_ENABLED=true
TELEMETRY_NOTIFICATIONS_ENABLED=true
TELEMETRY_REPORT_MAX_AGE=15m
SOIL_ALERT_ENABLED=false
```

Webhook URLは従来どおり`.env`に設定する。判定には既存ACKの`water_required`と同じ
乾燥しきい値を使う。現行起動設定は3.3V用の2100mV以上で「必要」、それ未満で「不要」。
測定通知にはmV、しきい値、温湿度、sequence、JSTの通知予定・最終受信日時と、試験用判定である旨を含める。
このモードは0～100の校正値を必要とせず、実測値を含水率%へ換算しない。
判定結果は手動水やりの判断材料であり、給水の実行を意味しない。

最新の正常Telemetry・最終受信時刻・通知を生成した予定時刻をJSONへ保存する。
同じデータでも各予定時刻に通知し、同じ予定時刻には再起動しても再生成しない。
未受信または最終受信から`TELEMETRY_REPORT_MAX_AGE`以上経過した場合も定時通知は行うが、
「判定できません」と表示して水やり必要／不要を断定しない。古い測定値は参考として明示する。
この鮮度判定は通信異常の監視間隔とは別の設定。

予定時刻と同じ分（例08:00:30）に起動した場合は、その回を未生成なら生成する。
08:01以降など遅れて起動した場合、停止中に過ぎた予定時刻をまとめて送らず、次の予定時刻から開始する。
稼働プロセスの一時停止・時刻の前進で複数回分を跨いだ場合は最新の予定時刻だけを生成する。
Discord障害中の未配信測定通知は最新1件へ置換する。保存済みpendingの再試行は予定時刻外にも行うため、
実際の到着が遅れる場合がある。旧版の「受信ごとの測定通知」の未配信分は起動時に破棄する。
`TELEMETRY_NOTIFICATIONS_ENABLED=false`へ戻すと測定結果の定時通知を止める。
校正後の乾燥状態遷移通知と通信途絶・復旧通知は別機能で、各有効設定に従って即時に生成する。
定時の測定結果だけを送る場合は`SOIL_ALERT_ENABLED=false`、`DEVICE_MONITORING_ENABLED=false`とする。
通信監視も有効にする場合、想定間隔と猶予を実際の常時送信の間隔に合わせて設定する。

乾燥・乾燥解除・通信途絶・通信復旧と明示的なテスト通知に対応する。
Incoming Webhookへ外向きHTTPSで送信し、BotトークンやHTTP待受は使わない。
既存TelemetryのmV・バリデーション・`water_required`付きACK・しきい値は変更しない。
正常データのACK送信後に通知ワーカーへ渡す。HTTPとJSON状態保存は受信ループの外で実行する。
通知無効時は従来どおり動作し、状態ファイルも作成しない。

### Webhookの作成と設定

Discordで通知専用チャンネルを作り、「チャンネルの編集 → 連携サービス → ウェブフック」から
Incoming Webhookを作成してURLをコピーする。URLは投稿権限を含む秘密情報として扱う。
`server/.env.example`を`server/.env`へコピーし、エディタでURLなどを設定する。
`.env`はGit管理外。実際のURLをREADME・コマンド履歴・Issueに貼らない。

```bash
cd server
cp .env.example .env
chmod 600 .env
# エディタで DISCORD_NOTIFICATIONS_ENABLED=true と Webhook URL を設定する
set -a
. ./.env
set +a
go build -o /tmp/farm-server ./cmd
/tmp/farm-server --notify-test
LORA_DEVICE=/dev/serial/by-id/実機の識別子 /tmp/farm-server
```

`.env`は自動読込しない。上記は自分で作った信頼できるシェル形式の設定を読み込む例。
systemd運用では`EnvironmentFile=`に絶対パスを指定し、同じ環境変数を渡せる。
テスト通知は`go run ./cmd --notify-test`でも実行可能（既存の`cmd/main.go`を維持）。
LoRaポートや状態ファイルを開かず1回だけPOSTし、成功は終了コード0、失敗は非0。
HTTP送信は`wait=true`、`allowed_mentions.parse=[]`、既定10秒タイムアウト。
設定・ネットワークエラー・HTTP応答本文にWebhook URLを出さない。

| 環境変数 | 初期値 | 説明 |
|---|---|---|
| `DISCORD_NOTIFICATIONS_ENABLED` | `false` | 通知全体の有効化 |
| `DISCORD_WEBHOOK_URL` | なし | 有効時必須。HTTPS |
| `TELEMETRY_NOTIFICATIONS_ENABLED` | `false` | 毎日08:00・12:00・21:00 JSTに最新値で水やり必要／不要を通知 |
| `TELEMETRY_REPORT_MAX_AGE` | `15m` | 定時の判定に使えるデータの鮮度。以上経過で判定不可 |
| `DISCORD_REQUEST_TIMEOUT` | `10s` | POSTの期限 |
| `ALERT_STATE_PATH` | `./data/alert_state.json` | 起動時に絶対パスをログ出力 |
| `ALERT_DEVICE_ID` | `field-node-01` | 初回未受信も監視する1台。別IDは通知評価しない |
| `DEVICE_MONITORING_ENABLED` | `true` | 通信途絶・復旧通知 |
| `DEVICE_EXPECTED_INTERVAL` | `8h` | 正常Telemetryの想定間隔 |
| `DEVICE_OFFLINE_GRACE` | `2h` | 想定間隔後の猶予。0も可 |
| `DEVICE_CHECK_INTERVAL` | `10m` | 途絶判定の周期 |
| `SOIL_ALERT_ENABLED` | `false` | 校正後に明示的に有効化 |
| `SOIL_DRY_THRESHOLD` | `30` | 水分指標が以下になれば乾燥 |
| `SOIL_RECOVER_THRESHOLD` | `40` | 水分指標が以上になれば回復 |
| `SOIL_CALIBRATION_DRY_MV` | なし | 乾燥通知有効時必須。実測の乾燥基準電圧 |
| `SOIL_CALIBRATION_WET_MV` | なし | 乾燥通知有効時必須。実測の湿潤基準電圧 |
| `SOIL_DRY_REMINDER_INTERVAL` | `0` | 0で無効。例`24h`。送信成功から経過後の正常測定時だけ再通知 |

通信途絶は最後の正常受信（未受信なら永続化した監視開始時刻）から想定間隔と猶予を
超えた後、次の監視tickで1回通知する。途絶後の正常受信で1回復旧を通知する。
`ALERT_DEVICE_ID`を実機に合わせる。撤去時は監視を無効化する。

### 現行mVと通知用の水分指標

通知設計の30/40は校正後の「高いほど湿潤」の指標だが、現在のTelemetryは未校正mVである。
両者を直接比較しない。通知評価だけで次の換算を行い、0～100に制限する。

```text
水分指標 = 100 × (受信mV − 乾燥基準mV) / (湿潤基準mV − 乾燥基準mV)
```

乾燥・湿潤基準は異なる0以上の有限値を指定する。電圧の大小はどちらの方向にも対応する。
例示の30/40は農学的推奨値ではない。実機で校正・方向・給電条件を確認するまで無効を維持する。
表示単位は「水分指標」で、体積含水率%とはしない。温湿度と時刻はJSTで表示する。
この換算・通知しきい値は、既存ACKのmVによる`water_required`判定から独立している。

### 重複防止・再送・停止

`internal/alerts`が状態遷移と未配信キューを管理し、`internal/notify`がHTTPS送信する。
乾燥・復旧と途絶・復旧は各状態遷移で1回生成し、再送でも同じ`event_id`を使う。
JSONへ状態とpendingを保存してから送信し、成功後に成功時刻を保存してpendingを削除する。
新規ディレクトリは0700、ファイルは0600。一時ファイルのsync・rename・親ディレクトリのsyncで置換する。
同じ状態ファイルを複数のプロセスで同時利用しない。

- 429は`Retry-After`／JSONの`retry_after`の長い方を尊重し、Webhook全体の待機期限も永続化する。
- 5xx・ネットワーク失敗は2秒から指数バックオフし、計8回で自動試行を停止する。
  イベントは`blocked=true`として保持し、失敗を成功扱いしない。
- 400/401/403/404などは再試行せず、配信全体を`delivery_stopped=true`として停止・保存する。
  状態評価とLoRa ACKは継続する。Webhook修正後、サービスを停止した状態でJSONの
  `delivery_stopped`をfalseへ戻す。再試行したいpendingだけ`blocked=false`、`attempts=0`、
  `next_attempt`を過去時刻にして再起動する。`event_id`とデバイス状態は維持する。
- pendingは最大128件・72時間。新しい逆方向の状態遷移が起きたら同系統の未配信イベントを置換する。
  古い警告を回復後に新しく送らない。すでにHTTP送信中のイベントは取り消せず、後続イベントはその完了後に送る。
- 監視または乾燥通知を無効化して起動した場合、その機能の未配信イベントは破棄する。
  測定通知も同様に、その機能を無効化すると未配信測定通知を破棄する。
- 状態破損・書込み失敗・受信評価キュー（64件）のあふれは通知評価を停止してログへ出す。
  LoRa ACKは継続する。状態ファイルを自動初期化しない。破損時は停止してバックアップから復旧する。
  ファイルを削除して再開すると初回判定になり、重複通知の可能性がある。
- Discordが保存済みでも成功応答の受信・ローカル保存前に停止すると、再起動後に重複し得る。
  厳密なexactly-once配信は保証しない。

停止は通常どおり`Ctrl+C`／`SIGTERM`。通知だけ停止する場合は
`DISCORD_NOTIFICATIONS_ENABLED=false`で再起動する。試験中の短い監視間隔は本運用前に戻す。

検証は上記の`go test -race ./...`、`go vet ./...`、`go build ./...`で行う。
Discordは`httptest`のローカルHTTPSサーバで検証し、実Webhookへは送信しない。
既存Linux仮想端末のテストに加え、状態遷移・永続化・429/5xx/恒久エラー・秘密情報の非表示、
通知送信を10秒以上停止してもACKが維持されること、状態破損時のACK継続を検証する。

詳細: [Discord通知設計](../docs/designs/discord-notification-design.md)、
[Discord公式Webhook仕様](https://github.com/discord/discord-api-docs/blob/main/developers/resources/webhook.mdx)、
[公式レート制限](https://github.com/discord/discord-api-docs/blob/main/developers/topics/rate-limits.mdx)。
