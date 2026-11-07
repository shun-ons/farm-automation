# farm-automation — Discord通知機能 詳細設計書

> 2026-11-07の変更（以下の受信ごとの測定通知仕様より優先）：マイコンからは常時受信し、
> `TELEMETRY_REPORT`はJSTの毎日08:00・12:00・21:00に最新の正常値から生成する。
> 最新値・最終受信時刻・生成済みの予定時刻を永続化し、同じ予定時刻の再生成を防ぐ。
> `TELEMETRY_REPORT_MAX_AGE`（既定15分）以上経過または未受信なら、定時に判定不可を通知する。
> 停止中の予定時刻を起動時に一括送信しない。同じ予定分内の起動は未生成の場合だけ送る。
> 乾燥状態遷移・通信異常通知の有効設定は別に維持する。詳細はサーバREADMEを参照する。

> 2026-11-06の追加要件（受信ごとの生成条件は上記変更で置換）：テスト段階では、朝・昼・晩に送る正常な各Telemetryについて
> 水やりの必要／不要をDiscordに通知する。`TELEMETRY_NOTIFICATIONS_ENABLED=true`で
> `TELEMETRY_REPORT`を有効化し、現行ACKと同じmVしきい値で判定する（現在は2100mV以上で必要）。
> 通知はmV・温湿度・sequence・受信日時・試験用判定を表示する。既存の校正後の
> 乾燥／解除通知は別機能として維持する。同一Telemetryの1分以内の再送は抑止し、
> 重複判定状態を永続化する。Discord障害中の未配信測定通知は最新1件へ置換する。
> マイコンの送信スケジュールと既存LoRa/ACK仕様は本変更の対象外。

- 文書ID: FA-NOTIFY-001
- 版: 1.0
- 作成日: 2026-11-01
- 配置先: `docs/designs/discord-notification-design.md`
- 対象: `farm-automation` の Go サーバに Discord 通知を追加する
- 実装依頼先: Codex

## 0. Codexへの指示（最初に読む）

この文書を追加仕様として実装する。**既存のLoRa送受信、Telemetryバリデーション、ACKのフォーマット・送信タイミングを壊さないこと。**

1. 作業開始時にリポジトリの `README.md`、`docs/designs/overall-design.md`、`docs/designs/server-detailed-design.md`、`docs/rules/coding-rules.md`、`docs/rules/git-rules.md`、実際のGoコードを読む。これらが存在しなければ、実際のソース構造を優先する。既存ファイルの改名・大規模リファクタリングは行わない。
2. 本書に示すパスや型名は提案であり、既存実装があれば適合させる。**実装済みプロトコルを通知機能の都合で変更しない。**
3. 第1段階の実装に限定する。Discord Incoming Webhook、一方向通知、乾燥・乾燥解除・通信途絶・通信回復の4種類、およびテスト通知のみ。将来のイベント型は拡張点を残すが、未接続のハードウェアを仮定した機能は実装しない。
4. 新規のAWS/Azure、パブリックHTTPエンドポイント、Discord Botトークン、データベース、ダッシュボード、ポンプ・タンク制御、MCUファームウェア変更は導入しない。
5. Go標準ライブラリを優先し、依存を追加する場合は理由を説明する。
6. 終了時に変更ファイル一覧、動作確認手順、テスト結果、未確認事項を報告する。既存の `go test ./...` が通ること。

> 注意: 過去の設計書には、将来の完成形（SQLite・自動給水など）と初期LoRa実験版が混在する場合がある。本書のPhase 1では**初期実験版の現行実装**を優先し、通知機能だけを追加する。また、過去資料でESP-IDF/Cを採用している記述は古い可能性がある。現在の方針はArduino IDE/C++であるが、本タスクでファームウェアは変更しない。

## 1. 目的・背景

大学の畑（約5mの畝が3本、現段階の土壌水分センサーは1個）から、XIAO ESP32C3 → E220 LoRa → 自宅FUTRO S740のGoサーバへ測定データを送る。Goサーバが水やりの必要性と通信状態を判定し、Discordの個人用チャンネルに知らせる。

初期運用には貯水タンク・ポンプがない。したがって「水やりが必要」という**手動水やりを促す通知**を実装し、「水やりを実行した」という虚偽の通知を行わない。

将来はポンプ、水位センサー、電池電圧測定を追加できるよう、通知の判定ロジックと配信先を分離する。クラウドVMは不要で、FUTROからDiscordへ外向きHTTPS接続を使用する。

## 2. システム境界・非機能要件

```text
[畑]
  土壌水分センサー / 温湿度センサー
             |
   XIAO ESP32C3 (Arduino C++)
             |
      E220 LoRa (UART)
             |  無線
[自宅]
      E220 LoRa (UART)
             |
  USB-UART → FUTRO S740 (Linux)
             |
      farm-server (Go)
        ├─ 既存: Telemetry検証・ACK返信
        ├─ 新規: AlertEvaluator（状態遷移・重複防止）
        ├─ 新規: AlertStateStore（ローカルJSON）
        └─ 新規: DiscordNotifier（HTTPS POST）
                       |
                Discord Incoming Webhook
                       |
                   スマートフォン
```

- 既存のAdGuard HomeのDNS機能と干渉しない。ポート開放や追加のHTTP待受は不要。
- Discord障害やインターネット切断でもLoRaのACK返信を妨げない。
- 1日数回の測定を想定。デフォルトの監視間隔は8時間とするが設定可能にする。一定の時刻（朝6時など）を固定要件とはしない。
- Discord通知は「試行」「送信成功」「送信失敗」を区別してログに出す。
- センサーの校正前に得た数値を、土壌の**体積含水率（%）**と断定しない。
- ログ・エラーメッセージ・テスト結果にWebhook URLを出さない。

## 3. 現行LoRaプロトコルとの接続

既存の初期実験設計では、Telemetryの形式は以下である。

```json
{
  "type": "telemetry",
  "device_id": "field-node-01",
  "sequence": 15,
  "soil_moisture": 35.2,
  "temperature": 27.4,
  "humidity": 68.2
}
```

ACKは以下のままとし、Discord機能のためにフィールドを追加・変更しない。

```json
{
  "type": "ack",
  "sequence": 15,
  "status": "ok"
}
```

- 実装前に**現行ソースコード上の実際のメッセージ形式**を確認すること。旧設計には `soil` 配列等の別形式も存在するため、旧資料だけを根拠に実装しない。
- `DecodeTelemetry` / `Validate` に成功したデータを使う。異常なデータから乾燥判定をしない。
- `soil_moisture` の大小関係と0〜100への校正は現状未確定。**値が大きいほど湿っている**という前提を、設定と実機試験で確認してから本番の乾燥通知を有効化する。
- 受信時刻はサーバで `time.Now()` を記録し、通知表示は `Asia/Tokyo` とする。MCU側にRTCや正確な時刻を要求しない。
- 同じTelemetryが再送されたとき、同一状態のDiscord通知を重ねて送らない。既存の `sequence` はACK対応付けに使い、単独の恒久的な一意IDとは見なさない（再起動時に再利用され得るため）。

### 3.1 処理順序

```text
LoRa受信
  ↓
JSON復号・妥当性検証
  ├─ 異常 → 既存ルールに従い error ACK / ログ
  └─ 正常
       ↓
     既存の ACK を速やかに送信
       ↓
     通知評価へ渡す（ネットワークI/Oで受信ループをブロックしない）
       ↓
     状態を永続化・必要な通知を保留キューへ登録
       ↓
     バックグラウンドワーカーがDiscordへ送信
```

ACK処理とDiscord HTTP送信の成否は切り離す。ACKが成功した後でDiscordが失敗しても、受信処理は継続する。

## 4. Phase 1: 通知仕様

### 4.1 通知イベント

| イベントID | 条件 | 表示内容 | 優先度 |
| --- | --- | --- | --- |
| `SOIL_DRY` | 正常状態から乾燥状態へ遷移 | 「水やりが必要です」 | warning |
| `SOIL_RECOVERED` | 乾燥状態から正常状態へ遷移 | 「土壌水分が回復しました」 | info |
| `DEVICE_OFFLINE` | 一定期間、正常なTelemetryを受信できない | 「畑のセンサーと通信できていません」 | warning |
| `DEVICE_ONLINE` | 通信途絶後、正常なTelemetryを受信 | 「畑のセンサーとの通信が回復しました」 | info |
| `TEST` | 明示的なテスト操作 | 「テスト通知です」 | info |

※ 通信復旧と同時に乾燥警告が成立した場合は、それぞれを通知してよい。`SOIL_RECOVERED` は「水やりをした」という意味ではなく、観測値が湿潤側へ戻ったことを示す。

### 4.2 土壌水分の判定（ヒステリシス）

現行の測定値を、校正後の0〜100の水分指標（**高いほど湿潤**）として扱う。閾値は外部設定で変更可能とする。

- `SOIL_DRY_THRESHOLD`（例: 30）以下で `NORMAL → DRY`、`SOIL_DRY` を1回送る。
- `SOIL_RECOVER_THRESHOLD`（例: 40）以上で `DRY → NORMAL`、`SOIL_RECOVERED` を1回送る。
- `30 < 値 < 40` などの境界域では従前の状態を維持する。
- 値が欠測・不正なら乾燥状態を変化させず、ログに理由を残す。
- 初回の正常データが乾燥判定なら `SOIL_DRY` を送る。初回が正常なら通知しない。
- 乾燥継続中は、同じTelemetryを受信するたびに通知しない。
- 通知先には測定値の単位を「水分指標」と記し、実機校正前は「含水率○%」と書かない。
- 閾値（例: 30/40）は**テスト用例示**であり、農学的推奨値ではない。最初は `.env` 等で明示指定して試験する。方向・校正が確認できるまで `SOIL_ALERT_ENABLED=false` をデフォルトとする。

### 4.3 乾燥リマインド

- 初期実装ではオプション。`SOIL_DRY_REMINDER_INTERVAL=24h` を設定したときだけ有効にする。
- `DRY` 状態が継続し、**新しい正常な測定を受信したとき**、直前の `SOIL_DRY` 系送信成功から24時間以上経っていれば再通知する。
- 同一時刻の連続送信を避ける。異常値や単なる時間経過だけではリマインドを発生させない。
- リマインドOFF（`0`）を設定可能にする。

### 4.4 通信異常の判定

- 最後に正常Telemetryを受信したサーバ時刻 `last_seen` を更新する。通信受信失敗の回数では判定しない。
- `DEVICE_EXPECTED_INTERVAL=8h`、`DEVICE_OFFLINE_GRACE=2h` を例示値とする。
- `last_seen + expected_interval + grace` を過ぎても正常Telemetryがないとき、`DEVICE_OFFLINE` を**1回**送る。
- その後、初めて正常Telemetryを受信したとき、`DEVICE_ONLINE` を**1回**送る。
- 判定用タイマーは例として10分間隔で動かし、**常時起動しているGoサーバ側**で監視する。
- `last_seen` が存在しない初回起動は、監視開始後 `expected_interval + grace` を経過しても一度もTelemetryを受け取れなければ「初回データ未受信」として別文言で1回通知する。初回通知状態も記録する。
- 季節的にデバイスを撤去した場合は `DEVICE_MONITORING_ENABLED=false` とし、途絶通知を停止できるようにする。
- Discord障害と畑通信障害は区別する。Discordへの送信失敗を `DEVICE_OFFLINE` として扱わない。

### 4.5 通知メッセージ例

**乾燥警告**

```text
🌱 【Farm】水やりが必要です
デバイス: field-node-01
土壌水分指標: 28.4（乾燥閾値: 30）
気温: 26.1℃ / 湿度: 61%
受信: 2026-11-01 06:02 JST
状態: 手動水やりモード（タンク・ポンプなし）
```

**通信途絶**

```text
⚠️ 【Farm】畑からの通信が途絶えています
デバイス: field-node-01
最終受信: 2026-11-01 06:02 JST
想定送信間隔: 8時間
次回の測定まで待っても受信できませんでした。
```

メッセージ長を安全な長さに制限する。Discord Webhookの `allowed_mentions` を空にし、意図しない `@everyone` / `@here` メンションを無効化する。

## 5. Discord連携仕様

- **Incoming Webhookを使う。** アプリ用Botトークン、Gateway、双方向イベント受信はPhase 1では使わない。
- ユーザーがDiscord上で非公開の通知専用チャンネルを作り、チャンネル設定からWebhook URLを発行する。
- URLは `DISCORD_WEBHOOK_URL` 環境変数から読み込む。コードやGitの設定ファイルに直書きしない。
- POST: Webhook URLに `?wait=true` を付け、`Content-Type: application/json` のHTTPSリクエストを送る。既存クエリがあれば正しくマージする。`wait=true` により保存済みメッセージのレスポンスを確認する。成功判定はHTTP 2xxとする。
- Payloadの最小例:

```json
{
  "username": "Farm Bot",
  "content": "🌱 【Farm】水やりが必要です\n土壌水分指標: 28.4",
  "allowed_mentions": {"parse": []}
}
```

- Go `net/http.Client` を共有し、HTTPリクエストのtimeoutを10秒にする。TLS検証を無効化しない。
- 429のときはDiscordの `Retry-After` ヘッダー、またはJSON内 `retry_after`（秒）を尊重して再送する。短時間に繰り返しリトライしない。
- 5xx・タイムアウト・一時的ネットワークエラーは指数バックオフで再試行する。
- 400/401/403/404などの恒久エラーは無限に再試行しない。特に404のWebhook URLは無効と判断して停止し、ログで再設定を促す。
- HTTP送信は既存LoRa受信goroutineと分離する。
- ネットワークエラーはGoサーバのプロセスを落とさない。
- 第1段階では外部からの操作を受け付けず、ポート公開・トンネル・AWS・Azureは不要。
- **テスト通知の実行方法**: `cd server && go run ./cmd/farm-server --notify-test` を実装する。通常のLoRa受信ループを起動せず、`TEST`通知を1件送って終了する（成功は終了コード0、失敗は非0）。既存のCLI引数と衝突する場合だけ、同等の別コマンドを採用してREADMEに記載する。

公式仕様: https://github.com/discord/discord-api-docs/blob/main/developers/resources/webhook.mdx

レート制限: https://github.com/discord/discord-api-docs/blob/main/developers/topics/rate-limits.mdx

## 6. 状態管理・永続化

通知を送ったかどうか、乾燥状態かどうか、通信が途絶えているかどうかは、サーバ再起動後も引き継ぐ必要がある。

- **新しいDBは導入しない。** 初期段階はローカルJSONファイルで十分とする。
- 既存の永続化機構が既にある場合はそれを流用してもよいが、本機能のためのDB導入は行わない。
- パスは `ALERT_STATE_PATH`（例: `./data/alert_state.json`）。カレントディレクトリに依存しすぎないよう、起動時の解決パスをログ出力する。
- `device_id` ごとの状態を保持する構造にし、Phase 1の実機は1台のみとする。
- 書き込みは一時ファイルに書いてから `rename` で置換し、途中停止でJSONが壊れにくいようにする。ファイル権限は0600、親ディレクトリは0700を基本とする。
- 最低限、`last_seen`、`soil_state`、`offline_state`、各通知の最終成功時刻、未配信イベントを保持する。
- Pendingイベントは再送時にも同じ `event_id` を用いる。送信成功後にpendingから削除する。
- 状態ファイル破損時はエラーを明示して通知評価を安全に停止し、既存LoRaのACK処理は継続する。無条件に状態を初期化して大量の重複通知を送らない。

例（概念。実装都合で構造を最適化してよい）:

```json
{
  "version": 1,
  "devices": {
    "field-node-01": {
      "last_seen": "2026-11-01T06:02:00+09:00",
      "soil_state": "DRY",
      "offline_state": "ONLINE",
      "last_soil_notification_success": "2026-11-01T06:02:02+09:00"
    }
  },
  "pending_notifications": []
}
```

### 6.1 失敗時の設計方針

- イベントの状態変化と**通知配信成功**は区別する。HTTPが失敗しただけで「通知済み」とは扱わない。
- 新規イベントを状態とともにpendingへ保存してから非同期送信する。
- 送信後の結果も保存する。再起動で未配信イベントを再送できる。
- HTTPの応答取得前にプロセスが落ちると、Discordには送信済みだがローカルで未送信扱いとなり、**まれに重複通知が発生し得る**。厳密なexactly-once配信までは保証しない（実用上のat-least-once）。
- 監視イベントは少数しか発生しない想定だが、pendingは上限を設け、期限切れや古い「復旧済み警告」の扱いを決める。推奨: warningは最大72時間で失効、復旧イベントとの順序に注意。順序を保証できない場合は古いwarningを破棄し、現況に矛盾した通知を遅れて送らない。

## 7. パッケージ構成案

現行 `server/` 配下の構成を維持し、最小限追加する。

```text
farm-automation/
├── docs/
│   └── designs/
│       └── discord-notification-design.md    # 本書
└── server/
    ├── cmd/
    │   └── farm-server/
    │       └── main.go                      # 依存の組み立てのみ変更
    ├── internal/
    │   ├── lora/                            # 既存・原則変更しない
    │   ├── domain/                          # 既存Telemetry型を活用
    │   ├── service/
    │   │   └── telemetry_service.go         # 既存処理から評価を呼び出す
    │   ├── alerts/
    │   │   ├── evaluator.go                 # 純粋な状態遷移ロジック
    │   │   ├── model.go                     # Alert/Event/State
    │   │   ├── store.go                     # Store interface
    │   │   └── json_store.go                # JSON永続化
    │   ├── notify/
    │   │   ├── notifier.go                  # 通知interface
    │   │   ├── discord.go                   # Webhook送信
    │   │   └── worker.go                    # 再送・キュー処理
    │   └── config/
    │       └── notification.go              # 環境変数読み込み・検証
    ├── .env.example                         # 秘密値は空欄
    └── data/                                # gitignore対象
```

`domain`/`service`の既存名称が異なる場合、新しいダミーのTelemetry型を追加せず、既存型を使うアダプターを実装する。

推奨interface（参考。実際のコード設計に合わせてよい）:

```go
type Notifier interface {
    Send(ctx context.Context, event AlertEvent) error
}

type StateStore interface {
    Load(ctx context.Context) (AlertState, error)
    Save(ctx context.Context, state AlertState) error
}
```

`Evaluator` はできるだけ時刻を引数で受け取り、ネットワークやファイルアクセスに依存しない純粋なロジックにする。通知の再送・送信成功の扱いは `worker` が担当する。

## 8. 設定値

`server/.env.example` を追加または拡張する。`.env` の読み込み方法は既存の運用方針に従う（Go標準ライブラリだけで実装するなら、起動環境が環境変数を設定する）。

```dotenv
# 通知の有効/無効
DISCORD_NOTIFICATIONS_ENABLED=false
DISCORD_WEBHOOK_URL=

# 機器の監視
DEVICE_MONITORING_ENABLED=true
DEVICE_EXPECTED_INTERVAL=8h
DEVICE_OFFLINE_GRACE=2h

# 土壌水分: 校正が済むまで本番通知は無効
SOIL_ALERT_ENABLED=false
SOIL_DRY_THRESHOLD=30
SOIL_RECOVER_THRESHOLD=40
SOIL_DRY_REMINDER_INTERVAL=24h

# 配信・状態
ALERT_STATE_PATH=./data/alert_state.json
DISCORD_REQUEST_TIMEOUT=10s
```

- `SOIL_DRY_THRESHOLD < SOIL_RECOVER_THRESHOLD`、両方とも0〜100の範囲で検証し、矛盾があれば起動時にエラーを出す。
- Webhook URLが空で `DISCORD_NOTIFICATIONS_ENABLED=true` の場合は設定エラーとして起動時に明確に報告する。
- Webhookが無効のときは既存LoRa通信を従来どおり動かせること。
- 環境変数に保存したWebhook URLはREADME、ログ、例外表示、Git履歴に残さない。
- `ALERT_STATE_PATH` がDockerコンテナ内の場合は将来volumeで永続化できるようにする。現時点ではDocker化を必須としない。
- タイムゾーンはJST表示とし、内部処理は `time.Time` / UTCで比較してよい。

## 9. テスト仕様（必須）

外部のDiscord APIを使わないテストは `httptest.Server` と偽時計・fake storeで実装する。

### 9.1 乾燥状態

1. 初回正常値（例: 50）→ 警告なし。
2. 28 → `SOIL_DRY` 1件。
3. 29、27 → 新しい乾燥遷移通知なし。
4. 35（閾値の間）→ `DRY`を保持、通知なし。
5. 42 → `SOIL_RECOVERED` 1件。
6. 28 → 再度 `SOIL_DRY` 1件。
7. 異常・欠測値 → 判定状態が変わらず、新しい乾燥通知なし。
8. 設定したリマインド間隔前後、再起動後の重複抑止を確認する。

### 9.2 通信状態

1. 正常Telemetry到着 → `last_seen`更新。
2. 最終受信から `8h + 2h` 以内 → offline通知なし。
3. 期限超過 → `DEVICE_OFFLINE` 1件。
4. 次の監視tickでも再通知しない。
5. 正常Telemetry復帰 → `DEVICE_ONLINE` 1件。
6. `DEVICE_MONITORING_ENABLED=false` → 通信途絶通知なし。
7. 初回起動後に一度もTelemetryが届かない場合の動作も検証する。

### 9.3 Discord送信

1. 成功（`wait=true`で2xx）→ pending削除。
2. 429 → `Retry-After` を尊重して待機・再送。
3. 500/503 → バックオフ後に再送、無限ループはしない。
4. 400/401/403/404 → 無限再試行しない。
5. ネットワークtimeout → ログに残すがLoRa通信は続く。
6. `allowed_mentions.parse=[]`、`Content-Type: application/json` が含まれる。
7. Webhook URLがログやエラーに漏れない。
8. Discord送信が10秒以上停止しても、Telemetry受信とACKに遅延を発生させない。

### 9.4 状態の永続化

1. 乾燥状態でサーバ再起動 → 同じ乾燥警告を新規通知しない。
2. Offline状態でサーバ再起動 → 同じOffline警告を新規通知しない。
3. Webhook失敗 → 未配信イベントを保持して再試行する。
4. 状態ファイルが破損 → ログに報告し、重複通知を大量送信せず、LoRa ACKは継続。

## 10. 受け入れ基準（Definition of Done）

- [ ] 既存のLoRa Telemetry受信と `sequence`付きACKが変更なく動作する。
- [ ] Discordへのテスト通知を送信できる。
- [ ] 校正後の閾値を有効化すると、乾燥への遷移で1回通知が来る。
- [ ] 乾燥が継続しても不要な連続通知が来ない。
- [ ] 状態が回復すると回復通知が来る。
- [ ] 一定時間Telemetryが来なければ通信途絶通知、再開すれば復旧通知が来る。
- [ ] Discordの通信失敗でLoRa ACKが止まらない。
- [ ] Webhook URLがコードやログへ漏れず、Git管理外にできる。
- [ ] サーバ再起動後も通知状態を保持する。
- [ ] `cd server && go test ./...` が成功する。
- [ ] READMEへWebhook作成手順、環境変数、テスト方法、停止方法を追記する。
- [ ] 既存のAdGuard Homeを変更・停止しない。

## 11. 将来拡張（Phase 1では実装しない）

通知システムを状態判定と配信先に分離し、将来次のイベントを追加可能にする。

| イベント | 追加データ・設備 | 備考 |
| --- | --- | --- |
| `WATERING_STARTED` / `WATERING_COMPLETED` | ポンプ制御、運転結果 | ポンプONだけで「給水成功」とは断定しない |
| `WATERING_FAILED` | ポンプ異常、流量監視など | 測定できる異常のみ報告 |
| `TANK_LOW` / `TANK_RECOVERED` | 水位センサー | 水位測定なしでは判定しない |
| `BATTERY_LOW` / `BATTERY_RECOVERED` | 電池電圧測定、電源種別 | 乾電池・Li-ionで閾値は異なる。電圧から残量%を安易に推定しない |
| `SENSOR_ERROR` | センサー異常検出 | 一時的なノイズと継続異常を区別 |
| `DAILY_SUMMARY` | 任意の履歴保存 | 初期では不要 |

将来Discordから「現在の水分値」「水やり停止」等の**コマンドを受信**する場合は、Incoming Webhookとは別にDiscord Bot（Gateway等）を設計する。コマンドの認可、誤操作防止、給水安全制御、LoRaスリープ中のコマンド保留が必要。Phase 1では実装しない。

## 12. Codexに渡す実装依頼文（そのまま使用可能）

> `docs/designs/discord-notification-design.md` を読み、既存のfarm-automation GoサーバにDiscord Incoming Webhookによる通知機能を実装してください。最初に既存のREADME・設計書・coding-rules・git-rules・実際のGoコードを確認し、LoRa受信とACKの仕様を維持してください。初期実装は水やり必要通知、乾燥解除、通信途絶、通信復旧、テスト通知のみです。タンク・ポンプ・バッテリー監視、DB、クラウド、Discordの双方向Botは実装しないでください。状態の重複通知防止と永続化、Webhookエラー時の再送、秘密情報の保護、単体テストを含めてください。実装後、変更ファイル、実行手順、テスト結果、未確認事項を報告してください。

## 13. 公式参考資料

- Discord Webhook仕様: https://github.com/discord/discord-api-docs/blob/main/developers/resources/webhook.mdx
- Discord APIのレート制限: https://github.com/discord/discord-api-docs/blob/main/developers/topics/rate-limits.mdx
- Discord Webhookの概説: https://discord.com/safety/using-webhooks-and-embeds
- Go `net/http`: https://pkg.go.dev/net/http
