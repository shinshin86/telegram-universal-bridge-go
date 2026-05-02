# Telegram Universal Bridge (Go Edition)

![Telegram Universal Bridge (Go Edition) - Logo](./images/logo.png)

[English version](README.md)

MCP 対応ターミナルエージェント（Claude Code, Codex, GitHub Copilot CLI）向けの、ホスト非依存 Telegram ブリッジ。外部依存ゼロのシングルバイナリで動作します。

## 特徴

- **シングルバイナリ** — `go build` 一発で完結。ランタイム不要
- **クロスコンパイル対応** — Linux ARM64 (Raspberry Pi), Linux AMD64 (VPS/コンテナ), macOS
- **外部依存ゼロ** — Go 標準ライブラリのみ


## Prerequisites

- [Go](https://go.dev/) 1.24 以上
- Telegram bot token（[@BotFather](https://t.me/BotFather) から取得）

## ビルド

```sh
# ネイティブビルド
make build
# → bin/telegram-bridge

# 全テスト実行
make test

# クロスコンパイル（4プラットフォーム）
make cross
# → bin/telegram-bridge-linux-amd64
# → bin/telegram-bridge-linux-arm64
# → bin/telegram-bridge-darwin-amd64
# → bin/telegram-bridge-darwin-arm64
```

バイナリサイズは約 3.5 MB です。

## Quick start

### 1. バリデーション

```sh
./bin/telegram-bridge check
# → check: ok
```

### 2. ブリッジの初期化

```sh
./bin/telegram-bridge init
```

`~/.telegram-universal-bridge/` に以下のディレクトリとファイルが作成されます:

```
~/.telegram-universal-bridge/
├── .env                    # Bot token（mode 0600）
├── access.json             # アクセスポリシー（mode 0600）
├── approved/               # ペアリング承認マーカー
├── downloads/              # 添付ファイル
├── inbox/
│   ├── pending/            # 未処理メッセージ
│   ├── claimed/            # 処理中メッセージ
│   └── done/               # 完了メッセージ
└── logs/
    └── bridge.jsonl        # 構造化ログ
```

### 3. Bot token の設定

`.env` ファイルに直接記載するか、環境変数で渡します:

```sh
# .env ファイルに書き込む場合
echo "TELEGRAM_BOT_TOKEN=<your-token>" > ~/.telegram-universal-bridge/.env
chmod 600 ~/.telegram-universal-bridge/.env

# または環境変数で渡す場合
export TELEGRAM_BOT_TOKEN=<your-token>
```

### 4. 設定の確認

```sh
./bin/telegram-bridge status
```

### 5. Telegram ユーザーのペアリング

1. ユーザーが Bot に DM を送ると、6 文字のペアリングコードが返されます
2. オペレーターが CLI で承認:

```sh
./bin/telegram-bridge status         # pending コードを確認
./bin/telegram-bridge pair <code>    # 承認
```

### 6. ブリッジの起動

```sh
./bin/telegram-bridge serve          # ポーリング + MCP stdio（デフォルト）
./bin/telegram-bridge serve --poll   # ポーリングのみ（デバッグ用）
./bin/telegram-bridge serve --mcp    # MCP stdio のみ（デバッグ用）
```

### 7. ホストエージェントへの接続

**Claude Code**（プロジェクトルートの `.mcp.json` または `~/.claude.json`）:

```json
{
  "mcpServers": {
    "telegram-bridge": {
      "command": "/path/to/telegram-bridge",
      "args": ["serve"],
      "env": {
        "TELEGRAM_BOT_TOKEN": "<your-token>"
      }
    }
  }
}
```

CLI からの追加:

```sh
claude mcp add --transport stdio telegram-bridge -- /path/to/telegram-bridge serve
```

**OpenAI Codex CLI**（`~/.codex/config.toml` または `.codex/config.toml`）:

```toml
[mcp-servers.telegram-bridge]
type = "stdio"
command = "/path/to/telegram-bridge"
args = ["serve"]
```

**GitHub Copilot CLI**（`~/.copilot/mcp-config.json` または `/mcp add`）:

```json
{
  "mcpServers": {
    "telegram-bridge": {
      "command": "/path/to/telegram-bridge",
      "args": ["serve"]
    }
  }
}
```

### 8. メッセージのやりとり

ホストエージェントに以下のように依頼します:

> "poll_inbox で Telegram のメッセージを確認して、返信して"

エージェントが `poll_inbox` → メッセージ読み取り → `reply` で返信します。

## ユースケース

### スマホからの遠隔操作

外出先から Telegram で開発マシンに指示を送れます。エージェントがメッセージを読み取り、タスクを実行し、結果を Telegram に返信します。

```
あなた（Telegram） : 「テスト実行して結果教えて」
エージェント        : go test ./... を実行 → 全パス
エージェント（Telegram） : 「全42テスト、3.2秒で合格しました」
```

### 定期的なタスク監視

Claude Code の `/loop` コマンドや cron で定期的に Telegram メッセージをチェック:

```
/loop 10m "poll_inbox で Telegram メッセージを確認。指示があれば実行して reply で結果を返して"
```

例:
- 「最新の PR をレビューして」→ エージェントがコードレビュー → サマリーを Telegram に送信
- 「デプロイの状況は？」→ CI/CD を確認 → 結果を報告
- 「このバグを直して: ...」→ コード修正・テスト実行 → diff を返信

### グループチャットでのチーム利用

Bot を Telegram グループに追加してグループアクセスを有効化:

```sh
telegram-bridge group add <groupId> --no-mention --allow id1,id2
```

複数のチームメンバーがグループチャットからエージェントに指示を出せます。

### 長時間タスクの完了通知

エージェントに完了時の通知を依頼:

> 「統合テストを全部実行して。終わったら結果を Telegram で教えて」

エージェントがテストを実行し、完了後に `reply` で結果をスマホに送信します。

### メッセージフロー

```
あなた（Telegram） → メッセージ送信
    ↓
[ポーラー] getUpdates で受信 → アクセス制御 → inbox/pending/ に保存
    ↓
[エージェント] poll_inbox を呼び出し → メッセージ取得 → タスク実行
    ↓
[エージェント] reply を呼び出し → sendMessage → あなた（Telegram）に返信到着
```

その他のツール:
- **`edit_message`** -- 送信済みメッセージの編集（進捗更新など）
- **`react`** -- 絵文字リアクションで素早く応答

## Admin CLI コマンド一覧

```sh
telegram-bridge help                                          # ヘルプ表示
telegram-bridge status                                        # 設定・pending一覧
telegram-bridge paths                                         # パス情報
telegram-bridge init                                          # 初期化

# ペアリング
telegram-bridge pair <code>                                   # 承認
telegram-bridge deny <code>                                   # 拒否

# アクセス制御
telegram-bridge allow <senderId>                              # 直接許可
telegram-bridge remove <senderId>                             # 許可取消
telegram-bridge policy <pairing|allowlist|disabled>           # DM ポリシー変更

# グループ
telegram-bridge group add <groupId> [--no-mention] [--allow id1,id2]
telegram-bridge group rm <groupId>

# 設定
telegram-bridge set ackReaction <emoji>
telegram-bridge set replyToMode <off|first|all>
telegram-bridge set textChunkLimit <1-4096>
telegram-bridge set chunkMode <length|newline>
telegram-bridge set mentionPatterns '["^hey bridge\\b"]'

# プロファイル
telegram-bridge profile list                                 # プロファイル一覧
telegram-bridge profile create <name>                        # 新規プロファイル作成
telegram-bridge --profile <name> status                      # プロファイルを指定して実行
telegram-bridge --profile <name> init                        # プロファイルを初期化
```

## MCP ツール

ホストエージェントに公開される 7 つの MCP ツール:

| ツール | 説明 |
|---|---|
| `poll_inbox` | 未処理の Telegram メッセージを取得（オプションでリース取得） |
| `mark_processed` | メッセージを処理済みに移動 |
| `reply` | 許可済みチャットに返信 |
| `edit_message` | 送信済みメッセージを編集 |
| `react` | メッセージに絵文字リアクション |
| `download_attachment` | 添付ファイルをダウンロード |
| `get_bridge_status` | ブリッジの状態サマリー |

```sh
# ツール定義の JSON を表示
./bin/telegram-bridge schemas
```

## プロファイル

名前付きプロファイルで複数のボットを管理できます。各プロファイルは独立した Bot トークン、アクセス制御、状態ディレクトリを持ちます。

```sh
# プロファイルを作成
telegram-bridge profile create work

# 初期化
telegram-bridge --profile work init

# Bot token を設定
echo "TELEGRAM_BOT_TOKEN=<your-token>" > ~/.telegram-universal-bridge/profiles/work/.env
chmod 600 ~/.telegram-universal-bridge/profiles/work/.env

# プロファイルを指定してコマンド実行
telegram-bridge --profile work status
telegram-bridge --profile work pair a4f91c

# プロファイル一覧
telegram-bridge profile list
```

`--profile` を省略すると、従来通りデフォルトの状態ディレクトリ (`~/.telegram-universal-bridge/`) が使用されます。

### プロファイル名を変更したい場合

現在、プロファイルを rename する専用コマンドはありません。プロファイル名は状態ディレクトリのパスに対応しているため、実際には状態ファイルを新しいプロファイルへ移行します。

- デフォルトプロファイル: `~/.telegram-universal-bridge/`
- 名前付きプロファイル: `~/.telegram-universal-bridge/profiles/<name>/`

移行前に、実行中の `serve` や poller を停止してください。

#### デフォルトプロファイルを `work` に移行する例

```sh
# 新しいプロファイルを作成
telegram-bridge profile create work

# 必要な状態をコピー
cp ~/.telegram-universal-bridge/.env ~/.telegram-universal-bridge/profiles/work/.env
cp ~/.telegram-universal-bridge/access.json ~/.telegram-universal-bridge/profiles/work/access.json
cp -R ~/.telegram-universal-bridge/approved ~/.telegram-universal-bridge/profiles/work/

# 必要なら queue / logs も引き継ぐ
cp -R ~/.telegram-universal-bridge/inbox ~/.telegram-universal-bridge/profiles/work/
cp -R ~/.telegram-universal-bridge/logs ~/.telegram-universal-bridge/profiles/work/

# 新しいプロファイルで確認
telegram-bridge --profile work status
```

#### 既存の名前付きプロファイルを別名へ移行する例

```sh
# 例: work -> ops
telegram-bridge profile create ops
cp ~/.telegram-universal-bridge/profiles/work/.env ~/.telegram-universal-bridge/profiles/ops/.env
cp ~/.telegram-universal-bridge/profiles/work/access.json ~/.telegram-universal-bridge/profiles/ops/access.json
cp -R ~/.telegram-universal-bridge/profiles/work/approved ~/.telegram-universal-bridge/profiles/ops/
cp -R ~/.telegram-universal-bridge/profiles/work/inbox ~/.telegram-universal-bridge/profiles/ops/
cp -R ~/.telegram-universal-bridge/profiles/work/logs ~/.telegram-universal-bridge/profiles/ops/

telegram-bridge --profile ops status
```

移行後に正常動作を確認してから、古いプロファイルのディレクトリを削除してください。安全のため、最初は `move` ではなく `copy` を推奨します。

## アクセス制御モデル

### DM ポリシー

| モード | 動作 |
|---|---|
| `pairing`（デフォルト） | 未知の送信者にペアリングコードを返し、オペレーターが承認 |
| `allowlist` | 許可リストに載っていない送信者は無視 |
| `disabled` | 全 DM を無視 |

### グループ

- グループごとに有効/無効を設定
- `requireMention`（デフォルト: true）: Bot へのメンション時のみ反応
- `allowFrom`: 特定ユーザーのみ許可（空の場合は全員許可）

### ペアリングフロー

```
未知のユーザー → Bot に DM
        ↓
Bot がペアリングコード返信（6文字、有効期限1時間）
        ↓
オペレーターが CLI で承認: telegram-bridge pair <code>
        ↓
ユーザーが allowlist に追加、以降のメッセージはエージェントに配信
```

## セキュリティ

- Bot token は `.env` に平文保存（ファイルパーミッション 0600 で保護）
- ファイル名サニタイズ: パス走査文字・null バイト・連続ドットを除去
- 送信可能パスガード: `.env` や `access.json` の外部送信を拒否
- アトミック書き込み: tmp ファイル + rename で部分書き込み防止
- ペアリングコード: 最大3件まで同時保留、1コードにつき返信2回まで

## 環境変数

| 変数 | 説明 | デフォルト |
|---|---|---|
| `TELEGRAM_BOT_TOKEN` | Telegram Bot API トークン | `.env` から読み込み |
| `TELEGRAM_BRIDGE_STATE_DIR` | 状態ディレクトリのパス | `~/.telegram-universal-bridge` |
| `TELEGRAM_ACCESS_MODE` | `dynamic`（ライブペアリング）/ `static`（起動時スナップショット） | `dynamic` |

## プロジェクト構成

```
├── main.go                        # エントリポイント（serve, admin, check）
├── go.mod
├── Makefile
├── internal/
│   ├── types/types.go             # 全型定義
│   ├── core/
│   │   ├── access.go              # ゲーティング・ペアリング
│   │   ├── accessstore.go         # access.json 永続化
│   │   ├── chunk.go               # テキスト分割
│   │   ├── attachmentpolicy.go    # ファイル名サニタイズ・パスガード
│   │   ├── envfile.go             # .env 読み書き
│   │   ├── inboxqueue.go          # レシート生成・リース
│   │   ├── statepaths.go          # パス解決
│   │   └── *_test.go              # 各モジュールのテスト
│   ├── telegram/client.go         # Telegram Bot API クライアント
│   ├── bridge/poller.go           # ポーリングループ（Telegram → inbox）
│   ├── mcp/
│   │   ├── server.go              # MCP stdio サーバー（JSON-RPC 2.0）
│   │   └── handlers.go            # ツールハンドラ（7ツール）
│   ├── admin/cli.go               # Admin CLI 全コマンド
│   └── schemas/tools.go           # MCP ツール定義
└── Makefile                       # build / test / cross-compile
```

## 現在の実装状況

- [x] 型定義・コントラクト
- [x] コアロジック（アクセス制御、チャンキング、パス安全性）
- [x] Admin CLI（全コマンド）
- [x] 状態永続化（access.json, .env, キューディレクトリ）
- [x] バリデーションスイート（`telegram-bridge check`）
- [x] Telegram Bot API クライアント（long-polling、レートリミットリトライ）
- [x] ポーリングループ（Telegram → inbox、アクセス制御付き）
- [x] MCP stdio サーバー（JSON-RPC 2.0、7ツールハンドラ）
- [x] `serve` サブコマンド（グレースフルシャットダウン対応）

## ライセンス

MIT
