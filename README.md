# skm

GitHub とローカルの Agent Skills を管理する CLI です。スキルごとにコミットと配置先を `.skm-lock.json` に記録し、別の端末でも `skm install` で復元できます。取得は最大6並列で、同じリポジトリの同じコミットは一度だけ取得します。

## インストール・更新

macOS / Linux（arm64・amd64）対応。GitHub からの取得には `git sparse-checkout set --no-cone` が使える Git が必要です。

```sh
curl -fsSL https://raw.githubusercontent.com/eycjur/skm/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
```

[最新版](https://github.com/eycjur/skm/releases/latest) の SHA-256 を照合し、`~/.local/bin/skm` にインストールします。必要に応じてシェルの起動ファイルにも PATH を設定してください。

## 使い方

```sh
skm find frontend-design
skm add anthropics/skills -s frontend-design -s pptx
skm add ~/dotfiles/skills ./my-skills
skm list
skm validate frontend-design
```

`add` には GitHub の `owner/repo`、リポジトリの HTTPS URL、ローカルディレクトリを指定できます。`-s` を省略すると配下の全スキルを追加します。ローカルの変更はリンク経由ですぐに反映されます。

| コマンド | いつ使うか |
| --- | --- |
| `skm install` | 別の端末で lock を復元する。lock は変更しない |
| `skm sync` | 設定の配置先を全スキルに反映し、リンクと lock を更新する。コミットは維持 |
| `skm update [名前...]` | 指定したスキルを最新コミットに更新する。省略時は全件 |
| `skm remove 名前...` または `skm delete 名前...` | 管理リンクと lock の項目を削除する。元ファイルは保持 |

## dotfiles で共有する

既定の lock は `~/.skm-lock.json` です。dotfiles に置く場合は、**初回の追加・移行前に** `~/.config/skm/config.json` を作成します。

```jsonc
{
  "lockFile": "~/dotfiles/.skm-lock.json",
  // 既定の配置先。必要なディレクトリは自動作成
  "agents": ["agents", "claude", "codex"]
}
```

- 既定の配置先は `~/.agents/skills`、`~/.claude/skills`、`~/.codex/skills` です。`cursor`、`grok`、`~/` から始まるパス、絶対パスも使えます。
- 設定では `//` と `/* … */` が使えます。末尾のカンマと lock 内のコメントは使えません。
- 設定、lock、ローカルスキルを Git で共有し、各端末のセットアップで `skm install` を実行します。ホーム配下のパスは `~/` 形式で保存されます。

lock からの復元では、指定コミットの対象ディレクトリだけを取得します。親コミットやタグは取得せず、展開後に `.git` を削除します。ディレクトリ外の共通ファイルは含まれません。直下がスキルの場合や、`add`・`update` でスキルを探索する場合はリポジトリ全体を展開します。

端末ごとのリンク情報と取得済みコミットは `~/.local/share/skm/` に残ります。管理対象の lock は端末ごとに1つです。切り替えると、以前の lock にしかない管理リンクは解除されます。

### npx skills から移行する

```sh
skm import ~/dotfiles/.skill-lock.json ~/dotfiles/skills
skm list
skm install
```

`import` は旧 lock の `commit` と `skillPath` を引き継ぎ、新しい lock を作ります。第2引数はローカルスキルの親ディレクトリです。省略すると元のパスを使います。旧ツールの同名ディレクトリやリンクと衝突した場合は、内容を確認して退避してから `install` を再実行してください。

## 検証

`skm validate` は全件の `SKILL.md` の名前・説明・本文を確認します。名前やパスで対象を絞れます。

AI にも確認させる場合は、設定に `"aiCommand": ["ollama", "run", "qwen3:8b"]` などを追加し、`skm validate --ai` を実行します。指定コマンドに`SKILL.md` 全文を渡すため、送信先と実行権限を確認してください。先頭行が `PASS` の場合のみ成功します。付属スクリプトは検査しません。

## 実測値

v0.1.2 · Linux arm64 · Git 2.53.0 · [dotfiles](https://github.com/eycjur/dotfiles/tree/118b2e392cd5746157cdf5ae6a9776ae3d6f62da) の24件（GitHub 12リポジトリの18件とローカル6件）を3か所に配置。

| 操作 | 回数 | 中央値 | 最小–最大 |
| --- | ---: | ---: | ---: |
| 初回の `install`（72リンク作成） | 5 | 4.80 秒 | 4.25–5.00 秒 |
| 変更なしの `install` | 30 | 1.66 ms | 1.42–4.77 ms |
| `sync` で Cursor を追加（24リンク作成） | 30 | 2.07 ms | 1.77–4.50 ms |
| ローカル6件の `add`（18リンク作成） | 30 | 0.90 ms | 0.83–1.60 ms |

CLI の起動から終了までを計測し、各回のリンク数と参照先を確認しました。初回は skm のキャッシュが空の状態で、GitHub との通信時間を含みます。回線や端末によって結果は変わります。旧 lock の変換時間は含みません。

[v0.1.1](bench/v0.1.1.csv) の初回中央値は13.48秒で、今回の測定では約64%短縮しました。

[測定記録](bench/v0.1.2.csv) · [再現用スクリプト](bench/measure.py)（`python3 bench/measure.py "$(command -v skm)" ~/dotfiles`）

## 開発・ライセンス

Go 1.24 以上と Git で `go build -o skm .`、`go test -race ./...`、`go vet ./...` を実行できます。配布物の作成は `./release.sh` です。

[MIT](LICENSE) · [依存ライブラリのライセンス](THIRD_PARTY_NOTICES)。各スキルには配布元のライセンスが適用されます。
