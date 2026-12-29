# skm

GitHub とローカルの Agent Skills を管理する CLI です。スキルごとにコミットと配置先を `.skm-lock.json` に記録し、別の端末でも `skm install` で復元できます。取得は最大12並列で、同じリポジトリの同じコミットは一度だけ取得します。

## インストール・更新

macOS / Linux（arm64・amd64）対応。GitHub からの取得には Git が必要です。**Git 2.35.0 以上を推奨**します。古い Git では指定コミットの全ファイルを取得するため、通信量とディスク使用量が増えます。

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

`add -s` は `skills/名前`、`plugins/名前`、`名前` の順に探します。`install` と `update` は lock のパスを優先し、配下の資料も取得します。部分取得ではディレクトリ外のファイルは含まれません。全件追加やリポジトリ直下のスキル、候補から特定できない場合は全体を展開します。Git 履歴は保存しません。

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

## 設定方法

`~/.config/skm/config.json` に必要な項目だけ指定します。`//` と `/* … */` のコメントが使えます。末尾のカンマは使えません。

| 項目 | 用途 | 既定値 |
| --- | --- | --- |
| `lockFile` | 共有する lock の保存先 | `~/.skm-lock.json` |
| `agents` | スキルの配置先 | `["agents", "claude", "codex"]` |
| `aiCommand` | `validate --ai` で起動するコマンドと引数 | 未設定 |

### lockFile と agents

dotfiles で共有する場合は、初回の追加前に設定します。

```jsonc
{
  "lockFile": "~/dotfiles/.skm-lock.json",
  // 配置先のディレクトリは自動作成
  "agents": ["agents", "claude", "codex", "grok"]
}
```

`agents` には `agents`、`claude`、`codex`、`cursor`、`grok` のほか、`~/` から始まるパスと絶対パスを指定できます。設定、lock、ローカルスキルを Git で共有し、別の端末で `skm install` を実行します。配置先を変更したら `skm sync` で反映します。

端末のリンク情報と取得済みファイルは `~/.local/share/skm/` に保存されます。lock を切り替えると、以前の lock だけにある管理リンクは解除されます。

### aiCommand

`skm validate 名前` はローカルで `SKILL.md` の形式と配下のファイルが読み取れるかを確認します。AI による内容の検証には、使用する CLI にログインし、次のどちらかの `aiCommand` を設定に追加します。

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

```sh
skm validate --ai frontend-design
skm validate --ai ~/dotfiles/skills/my-skill
```

**送信前に対象を確認してください。** 名前やパスを省略すると登録済みの全スキルが対象です。

- `--ai` は `SKILL.md`、スクリプト、参照資料など、配下の UTF-8 テキストを相対パス付きで指定コマンドに渡します。隠しファイルも含みます。`.git` は除外します。
- 内部のリンクや特殊ファイル、`.env`、`.env.*`（`.env.example` を除く）があるスキルは送信を中止します。バイナリは送信せず、未検証として非ゼロで終了します。
- 検証は最大3並列です。大きな入力は約48 KiB ごとに分けて個別に判定します。全応答の先頭行が `PASS` の場合のみ成功します。
- skm は外部コマンドを隔離しません。機密情報を含むファイル、送信先、実行権限を確認してください。AI の判定は安全性を保証しません。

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
