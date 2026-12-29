# skm

GitHub とローカルの Agent Skills を管理する CLI です。スキルごとにコミットと配置先を `.skm-lock.json` に記録し、別の端末でも `skm install` で復元できます。取得は最大12並列で、同じリポジトリの同じコミットは一度だけ取得します。

## インストール・更新

macOS / Linux（arm64・amd64）対応。GitHub からの取得には **Git 2.35.0 以上** が必要です（`git --version` で確認）。

```sh
curl -fsSL https://raw.githubusercontent.com/eycjur/skm/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
```

[最新版](https://github.com/eycjur/skm/releases/latest) の SHA-256 を照合し、`~/.local/bin/skm` にインストールします。必要に応じてシェルの起動ファイルにも PATH を設定してください。

## 使い方

```sh
skm add anthropics/skills -s frontend-design -s pptx
skm add ~/dotfiles/skills ./my-skills
skm list
skm validate frontend-design
```

`add` には GitHub の `owner/repo`、リポジトリの HTTPS URL、ローカルディレクトリを指定できます。`-s` を省略すると配下の全スキルを追加します。ローカルの変更はリンク経由ですぐに反映されます。

## サブコマンド

| コマンド | 動作 |
| --- | --- |
| `skm add 配布元... [-s 名前]...` | スキルを追加。`-s`（`--skill`）は複数指定可 |
| `skm list` | lock の名前、配布元、コミット、配置先を表示 |
| `skm install` | lock のコミットと配置先を復元。lock は変更しない |
| `skm sync` | 設定した配置先を全件に反映し、リンクと lock を更新。コミットは維持 |
| `skm update [名前...]` | 指定したスキルを最新コミットに更新。省略時は全件 |
| `skm remove 名前...` / `skm delete 名前...` | 管理リンクと lock の項目を削除。元ファイルは保持 |
| `skm validate [--ai] [名前またはパス...]` | 指定したスキルを検証。省略時は全件 |
| `skm help` / `skm --help` | ヘルプを表示 |

## dotfiles で共有する

既定の lock は `~/.skm-lock.json` です。dotfiles に置く場合は、**初回の追加前に** `~/.config/skm/config.json` を作成します。

```jsonc
{
  "lockFile": "~/dotfiles/.skm-lock.json",
  // 配置先のディレクトリは自動作成
  "agents": ["agents", "claude", "codex", "grok"]
}
```

- 既定の配置先は `~/.agents/skills`、`~/.claude/skills`、`~/.codex/skills` です。
- 設定では `//` と `/* … */` が使えます。末尾のカンマと lock 内のコメントは使えません。
- 設定、lock、ローカルスキルを Git で共有し、各端末のセットアップで `skm install` を実行します。ホーム配下のパスは `~/` 形式で保存されます。

`install` は lock のディレクトリだけを取得します。`update` はコミットに変更があるときだけ取得し、元のパスを優先します。`add -s 名前` は `skills/名前`、`plugins/名前`、`名前` の順に候補を探し、`SKILL.md` の名前を照合します。

部分取得ではディレクトリ外の共通ファイルは含まれません。全件追加、リポジトリ直下のスキル、候補から特定できない場合は全体を展開します。親コミットやタグは取得せず、展開後に `.git` を削除します。

端末ごとのリンク情報と取得済みコミットは `~/.local/share/skm/` に残ります。管理対象の lock は端末ごとに1つです。切り替えると、以前の lock にしかない管理リンクは解除されます。

## 検証とセキュリティ

`skm validate` はローカルで `SKILL.md` の名前・説明・本文を検査します。AI は使用しません。

`skm validate --ai 名前` では、情報流出、破壊的操作、権限昇格、プロンプトインジェクションなども AI に確認させます。既定のモデルはありません。使用する CLI にログインし、次のどちらかの `aiCommand` を `~/.config/skm/config.json` に追加してください。

**[Codex CLI](https://developers.openai.com/codex/cli/reference/)**

```json
{
  "aiCommand": [
    "codex", "exec", "--ephemeral", "--skip-git-repo-check",
    "--ignore-user-config", "--sandbox", "read-only",
    "--disable", "shell_tool", "--disable", "apps", "--disable", "hooks",
    "-c", "web_search=\"disabled\"", "-"
  ]
}
```

**[Claude Code](https://code.claude.com/docs/en/cli-reference)**

```json
{
  "aiCommand": [
    "claude", "-p", "--tools", "", "--strict-mcp-config",
    "--disable-slash-commands", "--no-session-persistence",
    "--setting-sources", "user"
  ]
}
```

Claude Code の `--tools` 直後の空文字列は、組み込みツールを無効にするために必要です。ローカルの Ollama を使う場合は `"aiCommand": ["ollama", "run", "qwen3:8b"]` と指定します。

- `--ai` は指定コマンドに **SKILL.md 全文** を渡します。ファイル自体がシンボリックリンクの場合は送信を拒否します。
- コマンドは利用者の権限で動作し、skm は実行環境を隔離しません。送信先を確認し、ツール実行機能のない信頼できるモデルを使ってください。
- AI の応答の先頭行が `PASS` の場合のみ成功します。安全性を保証するものではありません。付属スクリプトは別途確認してください。

## 実測値

v0.1.3 · Linux arm64 · Git 2.53.0 · [dotfiles](https://github.com/eycjur/dotfiles/tree/118b2e392cd5746157cdf5ae6a9776ae3d6f62da) の24件（GitHub 12リポジトリの18件とローカル6件）を3か所に配置。

| 操作 | 回数 | 中央値 | 最小–最大 |
| --- | ---: | ---: | ---: |
| 初回の `install`（72リンク作成） | 5 | 4.40 秒 | 4.11–5.91 秒 |
| 変更なしの `install` | 30 | 1.60 ms | 1.41–2.06 ms |
| `sync` で Cursor を追加（24リンク作成） | 30 | 2.05 ms | 1.75–2.39 ms |
| ローカル6件の `add`（18リンク作成） | 30 | 0.94 ms | 0.89–1.21 ms |

CLI の起動から終了までを計測し、各回のリンク数と参照先を確認しました。初回は skm のキャッシュが空の状態で、GitHub との通信時間を含みます。回線や端末によって結果は変わります。

初回の中央値は [v0.1.1](bench/v0.1.1.csv) で13.48秒、[v0.1.2](bench/v0.1.2.csv) で4.80秒でした。

[測定記録](bench/v0.1.3.csv) · [測定用 lock](bench/skm-lock.json) · [再現用スクリプト](bench/measure.py)（`python3 bench/measure.py "$(command -v skm)" ~/dotfiles`）

## 開発・ライセンス

Go 1.24 以上と Git で `go build -o skm .`、`go test -race ./...`、`go vet ./...` を実行できます。配布物の作成は `./release.sh` です。

[MIT](LICENSE) · [依存ライブラリのライセンス](THIRD_PARTY_NOTICES)。各スキルには配布元のライセンスが適用されます。
