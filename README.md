# skm

Manage Agent Skills from GitHub and local directories. skm records each skill’s source, GitHub commit, and target agents in `.skm-lock.json`. Commit the lockfile to your project and run `skm install` to restore it.

## Install or upgrade

skm runs on macOS and Linux (arm64 and amd64). Fetching skills from GitHub requires Git. **Git 2.35.0 or later is recommended** for sparse checkouts. Older versions download every file at the selected commit, which uses more bandwidth and disk space.

```sh
curl -fsSL https://raw.githubusercontent.com/eycjur/skm/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
```

From v0.2.1 onward, run `skm self-update` or `skm upgrade` to replace the running executable with the latest release. Its directory must be writable. Both commands verify the archive checksum before replacing the binary and leave skills and lockfiles alone. For older versions, rerun the installer above. The installer verifies the SHA-256 checksum of the [latest release](https://github.com/eycjur/skm/releases/latest) and installs the binary at `~/.local/bin/skm`. Add the `export` line to your shell profile if needed.

## Quick start

**Upgrading from v0.1.x?** Add `-g` to your existing commands, including `skm install -g` in dotfiles scripts. Without it, skm now works in the current directory.

| Scope | Lockfile | Example link |
| --- | --- | --- |
| Project (default) | `./.skm-lock.json` | `./.claude/skills/pptx` |
| Global (`-g` or `--global`) | `~/.skm-lock.json` or configured `lockFile` | `~/.claude/skills/pptx` |

Run project commands from the project root. Keep machine-specific symlinks out of Git. Use `-g` in your home directory or where the project and global lockfile would coincide.

```sh
skm add anthropics/skills -s frontend-design -s pptx
skm add ~/dotfiles/skills ./my-skills
skm list
skm validate frontend-design
skm update --dry-run
skm add -g ~/dotfiles/skills
```

Use a GitHub `owner/repo`, an HTTPS repository URL, or a local directory. Omit `-s` to add all skills in a source. skm uses symlinks, so local edits take effect immediately.

By default, `add` uses the latest commit on the default branch. To choose a revision, use `skm add owner/repo@v1.0.0` or append `@` and a full 40-character commit SHA. Only the resolved commit is saved. `install` and `sync` restore it. **`update` advances to the latest default-branch commit even after a tag or SHA was specified.**

For `add -s NAME`, skm checks `skills/NAME`, `plugins/NAME`, then `NAME`. The `install` and `update` commands prefer the paths in the lockfile. Sparse checkouts include everything under each skill directory but omit shared files outside it.

skm checks out the full repository when you add all skills, when a skill lives at the repository root, or when the usual paths do not identify the requested skill. It discards Git history after checkout.

## Commands

All commands accept `-g` or `--global` before or after the command name.

| Command | What it does |
| --- | --- |
| `skm add SOURCE... [-s NAME]...` | Add skills. Repeat `-s` or `--skill` to select multiple names. |
| `skm list` | Show each skill’s name, source, commit, target agents, signature, and audit status. |
| `skm install` | Restore pinned commits and target agents without changing the lockfile. |
| `skm sync` | Apply the configured agents to all skills. Update links and the lockfile while keeping commits pinned. |
| `skm update [NAME...]` | Update selected skills to the latest commit. Omit names to update all skills. |
| `skm update --dry-run [NAME...]` | Preview remote commits and checks without downloading skill files or changing links or the lockfile. |
| `skm remove NAME...` / `skm delete NAME...` | Remove managed links and lockfile entries. Keep the source files. |
| `skm validate [--ai] [NAME_OR_PATH...]` | Check selected skills. Omit names and paths to check all registered skills. |
| `skm self-update` / `skm upgrade` | Upgrade skm itself to the latest release. |
| `skm help` / `skm --help` | Show help. |

### Signatures and audits

skm checks new or changed GitHub installations, `list`, and `update --dry-run`. An unchanged `install` needs no network access.

- **Signature** uses [GitHub’s commit verification](https://docs.github.com/en/rest/commits/commits#get-a-commit). Results are `verified`, `unsigned`, `unverified` with a reason, or `unknown`.
- **Audit** shows `audited`, `not audited`, or a warning with a report link. Only repositories confirmed public by GitHub are sent to [skills.sh](https://skills.sh/docs/api) with the skill name. Reports may cover a different commit. Missing access or failed lookups are marked as unchecked or unavailable.
- These checks are informational. Warnings do not block installation. Local sources skip external checks.

## Configuration

All settings in `~/.config/skm/config.json` are optional. The file supports `//` and `/* … */` comments. Trailing commas are invalid.

| Key | Purpose | Default |
| --- | --- | --- |
| `lockFile` | Global lockfile path (`-g` only) | `~/.skm-lock.json` |
| `agents` | Where to link skills | `["agents", "claude", "codex"]` |
| `aiCommand` | Command and arguments for `validate --ai` | Unset |

### lockFile and agents

To keep the global lockfile in your dotfiles repository, configure it before adding your first skill.

```jsonc
{
  "lockFile": "~/dotfiles/.skm-lock.json",
  // skm creates missing directories automatically.
  "agents": ["agents", "claude", "codex", "grok"]
}
```

The `agents` array accepts `agents`, `claude`, `codex`, `cursor`, and `grok`. Global commands also accept absolute paths and paths starting with `~/`. Share your configuration, lockfile, and local skills through Git. Run `skm install -g` on each new machine and `skm sync -g` after changing the target agents.

skm stores downloaded files and tracks this machine’s links in `~/.local/share/skm/`. Switching lockfiles removes managed links that appear only in the previous lockfile.

### aiCommand

`skm validate NAME` checks the format of `SKILL.md` and verifies that files in the skill directory are readable. It runs locally without AI.

For an AI review, sign in to your preferred CLI and add one of the following `aiCommand` entries to your configuration.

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

For Claude Code, keep the empty string after `--tools` to disable built-in tools. To use Ollama locally, set `"aiCommand": ["ollama", "run", "qwen3:8b"]`.

```sh
skm validate --ai frontend-design
skm validate -g --ai
skm validate --ai ~/dotfiles/skills/my-skill
```

**Check what you’re sending.** If you omit the name or path, skm reviews every registered skill.

- `--ai` sends the configured command all UTF-8 text and relative paths under each skill directory, including `SKILL.md`, scripts, reference material, and hidden files. It excludes `.git`.
- skm blocks the entire skill if it contains a symlink, a special file, `.env`, or `.env.*` other than `.env.example`. It skips binary files, reports them as unreviewed, and exits with a nonzero status.
- skm runs up to three checks at a time. It splits large inputs into batches of about 48 KiB and reviews each independently. Every response must start with `PASS` on its own line.
- Progress on stderr counts completed batches, including failures. Every 15 seconds, skm shows active batches and elapsed times. Full reports appear after all batches finish. There is no automatic timeout.
- skm does not sandbox external commands. Check for sensitive files, confirm where the command sends data, and review its permissions. A passing AI review does not guarantee safety.

## Benchmarks

These historical measurements predate signature and audit lookups. They use skm v0.1.3 on Linux arm64 with Git 2.53.0. The [dotfiles snapshot](https://github.com/eycjur/dotfiles/tree/118b2e392cd5746157cdf5ae6a9776ae3d6f62da) contains 24 skills linked to three destinations, with 18 skills from 12 GitHub repositories and six local skills. skm fetches up to 12 repositories concurrently and fetches each repository and commit pair only once.

| Operation | Runs | Median | Min–max |
| --- | ---: | ---: | ---: |
| Cold `install` (72 links created) | 5 | 4.40 s | 4.11–5.91 s |
| `install` with no changes | 30 | 1.60 ms | 1.41–2.06 ms |
| `sync` to add Cursor (24 links created) | 30 | 2.05 ms | 1.75–2.39 ms |
| `add` six local skills (18 links created) | 30 | 0.94 ms | 0.89–1.21 ms |

Timings cover CLI startup through exit. The benchmark checks link counts and targets after each run. Cold installs start with an empty skm cache and include GitHub network time. Results vary by machine and connection.

Median cold install times were 13.48 s in [v0.1.1](bench/v0.1.1.csv) and 4.80 s in [v0.1.2](bench/v0.1.2.csv).

[Raw results](bench/v0.1.3.csv) · [Benchmark lockfile](bench/skm-lock.json) · [Benchmark script](bench/measure.py)

```sh
python3 bench/measure.py "$(command -v skm)" ~/dotfiles
```

## Development and license

With Go 1.24 or later and Git installed, run the following commands to build, test, and package skm.

```sh
go build -o skm .
go test -race ./...
go vet ./...
./release.sh
```

skm uses the [MIT license](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES) for dependency licenses. Each skill retains its original license.
