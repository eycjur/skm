# skm

Manage Agent Skills from GitHub and local directories. Share `.skm-lock.json` to restore the same commits and target agents.

## Install

macOS and Linux (arm64 or amd64). Git is required for GitHub sources. Git 2.35+ is recommended for sparse checkouts.

```sh
curl -fsSL https://raw.githubusercontent.com/eycjur/skm/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
```

## Quick start

Run commands from your project root. Use `-g` or `--global` for skills shared across projects.

```sh
skm add anthropics/skills -s frontend-design -s pptx
skm add -g ~/dotfiles/skills
skm list
skm update --dry-run
```

`add` accepts `owner/repo`, a GitHub HTTPS URL, or a local directory. Local edits take effect immediately through symlinks.

Append `@TAG` or `@SHA` (40 characters) to select a GitHub revision. The lockfile stores the resolved commit. **`update` follows the default branch even after a tag or SHA was specified.**

## Commands

| Command | Purpose |
| --- | --- |
| `skm add SOURCE... [-s NAME]...` | Add all skills or repeat `-s` to select specific ones. |
| `skm list [NAME]` | List skills by highest audit risk. Use `skm list pptx` for details or `skm list -v` for all commits, agents, and audit links. |
| `skm install` | Restore locked commits and agents. |
| `skm sync` | Apply configured agents without changing commits. |
| `skm update [--dry-run] [NAME...]` | Update selected or all skills. Use `--dry-run` to preview changes. |
| `skm remove NAME...` / `skm delete NAME...` | Remove links and lockfile entries. Keep source files. |
| `skm validate [--ai [--debug]] [NAME_OR_PATH...]` | Check selected skills or all registered skills. |
| `skm self-update` / `skm upgrade` | Update skm itself. |
| `skm help` / `skm --help` | Show help. |

skm displays GitHub signature status and links to [skills.sh](https://skills.sh) audit warnings. Rate limits are labeled with the affected service. Only public GitHub repositories and their skill names are sent to skills.sh. Reports may cover a different commit. Warnings do not block installation.

## Configuration

All settings in `~/.config/skm/config.json` are optional. Comments (`//` and `/* … */`) and trailing commas in objects and arrays are supported.

```jsonc
{
  "defaultGlobal": true,
  "aiConcurrency": 12,
  // Global only. Defaults to ~/.skm-lock.json.
  "lockFile": "~/dotfiles/.skm-lock.json",
  "agents": ["agents", "claude", "codex"]
}
```

Set `defaultGlobal` to `true` to omit `-g`. Use `--local` to override it for one command. The default is `false`.

Projects use `./.skm-lock.json`. skm creates agent directories such as `./.claude/skills` or `~/.claude/skills` with `-g`. Add `cursor` or `grok` to the default agents as needed. Global commands also accept absolute paths and `~/` paths.

For dotfiles, run `skm install -g` on each machine and `skm sync -g` after changing agents.

### AI review

`skm validate` runs locally. For `skm validate --ai frontend-design`, sign in to your CLI and add one of these `aiCommand` entries to your config.

**Check for secrets first.** skm passes the CLI all UTF-8 files and relative paths under each selected skill, including hidden files except `.git`. Without a name or path, it reviews every registered skill. skm does not sandbox the CLI.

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

Set `aiConcurrency` to a positive integer to limit parallel AI reviews (default `12`). skm schedules the longest inputs first. Each receives the full `SKILL.md`, a file list, and up to about 512 KiB of other text. Terminal progress shows completion, elapsed time, and a smoothed ETA. After the first valid result, skm estimates remaining time from the mean batch duration, concurrency, and time already spent on active batches. Active batches that exceed the mean raise the estimate for queued work. Timing data stays in memory for this run only. Set `NO_COLOR=1` to disable status colors.

Use `skm validate --ai --debug 2>skm-debug.log` to capture progress, ETA history, per-batch input character counts, start offsets, durations, verdicts, and mean batch duration. Times are in seconds. Character counts exclude JSON formatting. Review reports stay on stdout.

The summary counts each skill once at its highest severity. Details group findings by `FAIL`, `ERROR`, then `WARN`. A skill can appear in multiple groups, each with its own finding count. Passing skills appear only in the summary. Binary files are excluded from AI review. A pass covers only the reviewed text.

Warnings require a concrete risk outside the requested scope during normal use. Routine setup, cleanup of generated files, and explicitly authorized actions alone do not warrant a warning.

The CLI should return `PASS`, `WARN` (conditional risk), or `FAIL` (serious risk) on the first line. A failed review means serious findings. An incomplete review means some checks could not finish. Either condition causes a nonzero exit code.

## License

[MIT](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES). Each skill retains its own license.
