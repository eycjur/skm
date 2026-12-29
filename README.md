# skm

GitHub とローカルの Agent Skills をまとめて管理する Go 製 CLI です。
dotfiles に `.skm-lock.json` を置けば、別の端末でも `skm install` で同じコミットを復元できます。

## インストール

macOS / Linux の arm64、amd64 に対応しています。GitHub からのスキル取得には Git が必要です。

```sh
curl -fsSL https://raw.githubusercontent.com/eycjur/skm/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
skm --help
```

インストーラーは [Releases](https://github.com/eycjur/skm/releases) のアーカイブを SHA-256 で照合し、実行ファイルを `~/.local/bin/skm` に配置します。必要に応じて PATH の設定をシェルの起動ファイルに追記してください。

## dotfiles で管理する

`~/.config/skm/config.json` に次の設定を保存します。通常の JSON に加え、拡張子はそのままで行コメント（`//`）とブロックコメント（`/* … */`）を使えます。末尾のカンマは使えません。`.skm-lock.json` はコメントなしの JSON です。

```jsonc
{
  // dotfiles で端末間の設定を共有する
  "lockFile": "~/dotfiles/.skm-lock.json",
  /* スキルの配置先 */
  "agents": ["agents", "claude", "codex"]
}
```

設定を省略すると lock は `~/.skm-lock.json` です。既定の配置先は `~/.agents/skills`、`~/.claude/skills`、`~/.codex/skills` で、自動作成します。`cursor`、`grok`、または `~/…` や絶対パスで指定したディレクトリも使えます。

### npx skills から移行する場合

```sh
skm import ~/dotfiles/.skill-lock.json ~/dotfiles/skills
skm list
skm install
```

- 初回だけ、旧 lock の GitHub 項目の `commit` と `skillPath` を引き継ぎます。ローカル項目は第2引数の下に名前と同じディレクトリがある想定です。第2引数を省略すると元のパスを使います。配置先は設定の `agents` です。
- `import` は旧ファイルを保持し、変換先がすでにある場合は停止します。旧ツールで配置した同名ディレクトリや異なるリンクがある場合は、内容を確認して退避してから `install` してください。
- 新しい lock とローカルスキルを Git で管理します。別の端末では設定と dotfiles を用意し、セットアップスクリプトで `skm install` を呼びます。lock とスキルは信頼できるものだけを利用してください。

### 新しく追加する場合

```sh
skm find frontend-design
skm add anthropics/skills -s frontend-design -s pptx
skm add ~/dotfiles/skills ./my-skills
skm list
skm validate frontend-design
skm update frontend-design
skm remove frontend-design
```

| コマンド | 動作 |
| --- | --- |
| `find QUERY` | skills.sh で検索し、配布元、スキル ID、インストール数を表示 |
| `add SOURCE... [-s NAME]...` | GitHub の owner/repo、リポジトリの HTTPS URL、ローカルディレクトリから追加。名前の指定がなければ配下の全スキルを対象にする |
| `list` | lock の名前、配布元、コミット、配置先を表示 |
| `install` | lock のコミットと配置先を復元。lock は変更しない |
| `sync` | 設定の配置先を全項目に反映し、リンクと lock を更新。コミットは維持 |
| `update [NAME...]` | 指定したスキルを最新の HEAD に更新。省略すると全件 |
| `remove NAME...` / `delete NAME...` | lock の項目と管理中のリンクを削除。元のファイルは保持 |
| `validate [--ai] [NAME または PATH ...]` | YAML の name と description、本文を検査。対象の省略時は lock の全件 |

ローカルの相対パスは `./` から書いてください。ホーム配下は `~/` 形式で記録します。シンボリックリンクなので、ローカルでの編集はすぐ反映されます。GitHub のスキルは取得したコミットを固定します。日時は記録しません。

取得は最大6並列で、同じリポジトリの同じコミットは1回にまとめます。`~/.local/share/skm/` の `repos/` に取得済みファイル、`links.json` に端末での配置状況を保存します。過去のコミットは自動削除しません。取得済みファイルは直接編集せず、変更したい場合はローカルにコピーして管理してください。1端末で使う lock は1つです。lock を切り替えると前の lock だけに存在した管理リンクは解除されます。

## AI による内容の検証

`config.json` に標準入力を受け付ける AI コマンドを指定します。たとえば Ollama とモデルを用意した環境では以下を既存の設定に追加します。

```json
{
  "aiCommand": ["ollama", "run", "qwen3:8b"]
}
```

```sh
skm validate --ai ~/dotfiles/skills/my-skill/SKILL.md
```

`--ai` 指定時だけ、レビュー依頼と SKILL.md 全文をコマンドに渡します。外部サービスを使う場合は送信内容を確認し、ツール実行権限のないモデルを使用してください。先頭行が `PASS` の場合に成功し、`FAIL`、形式違反、コマンド失敗では非ゼロで終了します。付属スクリプトは検査しません。AI の判定は安全性を保証しません。

## 開発

Go 1.24 以上と Git を使用します。

```sh
go build -o skm .
go test -race ./...
go vet ./...
./release.sh
```

MIT ライセンスです。依存ライブラリの条件は [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) を参照してください。取得したスキルには各配布元のライセンスが適用されます。
