# 畑センサー通信システム Git利用規則

## 1. 目的

本書は、本プロジェクトにおけるGitの利用ルールを定義する。

個人開発または少人数開発を想定し、複雑なGit Flowは採用しない。

基本方針:

```text
main
+
短命なfeatureブランチ
```

---

# 2. mainブランチ

`main` は常に最低限ビルド可能な状態を維持する。

禁止:

- 直接大きな機能を実装する
- ビルドが壊れた状態を長期間残す
- 実験用コードを無条件にコミットする

軽微なREADME修正などを除き、原則featureブランチを利用する。

---

# 3. ブランチ命名規則

形式:

```text
<type>/<short-description>
```

すべて:

```text
lowercase-kebab-case
```

とする。

---

## 3.1 feature

新機能。

```text
feature/<name>
```

例:

```text
feature/soil-sensor
feature/lora-send
feature/lora-response
feature/server-serial
feature/telemetry-protocol
```

---

## 3.2 fix

不具合修正。

```text
fix/<name>
```

例:

```text
fix/lora-timeout
fix/json-decode
fix/sequence-mismatch
```

---

## 3.3 refactor

動作を変えない内部改善。

```text
refactor/<name>
```

例:

```text
refactor/lora-module
refactor/server-layout
```

---

## 3.4 docs

文書変更。

```text
docs/<name>
```

例:

```text
docs/protocol
docs/setup-guide
```

---

## 3.5 test

テスト追加・修正。

```text
test/<name>
```

例:

```text
test/protocol
test/lora-mock
```

---

## 3.6 chore

ビルド、設定、依存関係等。

```text
chore/<name>
```

例:

```text
chore/go-mod
chore/arduino-board-config
```

---

# 4. ブランチ名で避けるもの

悪い例:

```text
test
work
tmp
new
fix
branch1
shun
```

理由:

何をするブランチか分からない。

---

# 5. Issue番号を使う場合

形式:

```text
feature/12-lora-send
fix/21-json-decode
```

Issueを運用し始めた場合はこちらを推奨する。

---

# 6. コミットメッセージ

Conventional Commitsに近い形式を利用する。

```text
<type>: <summary>
```

例:

```text
feat: add soil moisture reading
feat: add LoRa telemetry sender
fix: handle response timeout
refactor: split protocol decoder from LoRa client
test: add telemetry decode tests
docs: update communication protocol
chore: update Go dependencies
```

---

# 7. コミットtype

| type | 用途 |
|---|---|
| feat | 新機能 |
| fix | バグ修正 |
| refactor | 動作を変えない改善 |
| test | テスト |
| docs | 文書 |
| chore | 設定・依存関係 |
| build | ビルド関連 |
| ci | CI設定 |

---

# 8. コミットメッセージ規則

## summary

- 英語推奨
- 命令形
- 末尾にピリオド不要
- 短く具体的に書く

良い例:

```text
feat: add telemetry sequence number
```

悪い例:

```text
update
fix bug
changed files
working
```

---

# 9. コミット粒度

1コミット = 1つの意味のある変更。

良い例:

```text
commit 1: sensors module
commit 2: telemetry encoder
commit 3: LoRa sender
```

悪い例:

```text
センサー追加
+
README変更
+
Goリファクタ
+
LoRaバグ修正
```

を1コミットにまとめる。

---

# 10. WIPコミット

作業途中では:

```text
wip: ...
```

を利用してもよい。

ただしmainへマージする前に可能なら整理する。

例:

```bash
git rebase -i
```

でsquashする。

---

# 11. 基本作業フロー

例:

```bash
git switch main
git pull

git switch -c feature/lora-send
```

作業後:

```bash
git add .
git commit -m "feat: add LoRa telemetry sender"
```

mainを更新:

```bash
git switch main
git pull
git switch feature/lora-send
git rebase main
```

テスト後にマージする。

---

# 12. Merge方針

個人開発では以下のどちらでもよい。

推奨:

```text
Squash Merge
```

理由:

- mainの履歴を簡潔に保てる
- WIPコミットを残しにくい

機能単位で履歴を残したい場合は通常Mergeも許容する。

---

# 13. mainへマージする条件

最低限:

### マイコン側

```text
Arduino IDEで `firmware/firmware.ino` を「検証・コンパイル」
```

が成功する。

### サーバ側

```bash
gofmt -w .
go vet ./...
go test ./...
```

が成功する。

### 共通

- デバッグコードが残っていない
- 通信仕様を変更した場合はdocs更新済み
- 必要なテスト追加済み
- 秘密情報を含んでいない

---

# 14. Pull Request規則

GitHub等を利用する場合は、小規模開発でもPRを推奨する。

タイトル例:

```text
feat: add LoRa telemetry sender
```

本文:

```text
## Summary

- ESP32からTelemetryを送信
- sequenceを追加
- ACK待機処理を追加

## Test

- ESP32 → server送信確認
- server → ESP32 ACK確認
```

---

# 15. PRサイズ

大きすぎるPRを避ける。

推奨:

```text
1機能 = 1PR
```

例:

```text
PR1 センサー取得
PR2 LoRa送信
PR3 サーバ受信
PR4 ACK返信
```

初期実験の切り分けもしやすくなる。

---

# 16. .gitignore

最低限:

```gitignore
# Arduino IDE
*.elf
*.bin
*.hex

# Go
*.test

# Environment
.env

# Editor
.vscode/
.idea/

# OS
.DS_Store
Thumbs.db

# Logs
*.log
```

ボード設定と必要なライブラリはREADMEに記録し、スケッチ本体には秘密情報を直接書かない。

---

# 17. 秘密情報

以下はコミット禁止。

- APIキー
- パスワード
- Wi-Fiパスワード
- 秘密鍵
- トークン

誤ってpushした場合、削除コミットだけでは不十分な場合があるため、秘密情報自体を失効・再発行する。

---

# 18. バイナリ

原則コミットしない。

例:

```text
firmware.bin
build成果物
実行バイナリ
ログファイル
```

必要ならGitHub Releases等へ置く。

---

# 19. タグ

動作確認済みの節目でtagを付ける。

例:

```text
v0.1.0
v0.2.0
```

初期実験例:

```text
v0.1.0
ESP32 → Server片方向通信成功

v0.2.0
Server → ESP32 ACK成功
```

---

# 20. バージョニング

Semantic Versioningを簡略利用する。

```text
MAJOR.MINOR.PATCH
```

例:

```text
0.1.0
```

初期開発は:

```text
0.x.y
```

で進める。

---

# 21. リリースの目安

今回の初期実験では、

```text
v0.1.0
センサー値取得成功

v0.2.0
LoRa送信成功

v0.3.0
サーバ受信成功

v0.4.0
ACK返信成功

v1.0.0
初期実験完了
```

のように段階を切ってもよい。

---

# 22. communication protocol変更

通信JSONを変更する場合は、必ず:

```text
firmware
server
docs
tests
```

を同じブランチ / PRで更新する。

片側だけ先にmainへ入れない。

---

# 23. 破壊的変更

例:

```text
soil_moisture
↓
soil
```

のような通信フォーマット変更は破壊的変更。

コミットやPR本文に明記する。

例:

```text
feat!: rename soil_moisture field
```

---

# 24. Git操作上の注意

共有済みmainで:

```bash
git push --force
```

を行わない。

featureブランチでrebase後に必要な場合:

```bash
git push --force-with-lease
```

を利用する。

`--force` より `--force-with-lease` を優先する。

---

# 25. 推奨ブランチ例

初期実験を進める場合:

```text
main
│
├─ feature/soil-sensor
├─ feature/telemetry-protocol
├─ feature/lora-send
├─ feature/server-serial
├─ feature/server-telemetry
└─ feature/lora-ack
```

---

# 26. 最小ルール

最低限これだけ守ればよい。

1. `main` に直接大規模変更しない
2. ブランチ名は `type/kebab-case`
3. コミットは `type: summary`
4. 1コミット1目的
5. mainへ入れる前にbuild/test
6. 秘密情報をコミットしない
7. 通信仕様変更時はC++側・Go側・仕様書を同時更新
