# English Tutor for coding agents

Practice English while using Claude Code, Codex, OpenCode, Gemini CLI, Antigravity, Cursor, GitHub Copilot CLI, Qwen Code, Kimi Code, Amp, Aider, Windsurf, Continue, or Crush. Corrections are brief and your coding task remains the priority.

Inspired by [Luna's English tutor using Claude Code hooks](https://blog.stackademic.com/turning-my-coding-tool-into-an-english-tutor-with-claude-code-hooks-de3384f09b7f), this package asks your coding assistant to make brief, useful corrections while still doing your work. It uses the assistant's existing model; it does not call a separate model or API.

All adapters use `~/.english-tutor/practice.jsonl` as a shared, local log. The assistant is instructed to save a short excerpt after a correction and review recent patterns at the start of a conversation. These actions are model-driven and subject to the host's permissions: they are not guaranteed, and a host's sandbox may prevent access to the log. The hooks themselves neither read prompts nor write logs. The log can contain excerpts of your writing; review it before sharing your machine or backups. You can remove individual lines or the file at any time. No permissions are automatically broadened. Older `practice.md` entries are not automatically migrated.

## Preferences and diagnostics

After installation, use the `english-tutor` command in a terminal:

```sh
english-tutor settings
english-tutor agents
english-tutor install --agent opencode,claude
english-tutor uninstall --agent cursor
english-tutor language Portuguese
english-tutor corrections occasional
english-tutor mode natural
english-tutor logging off
english-tutor off
english-tutor on
english-tutor review
english-tutor doctor
english-tutor update
```

`english-tutor update` downloads the latest published release for your platform, verifies its SHA-256 checksum, and updates the executable and agent integrations. Your settings and practice log are retained.

If the command is not found, add `~/.local/bin` to your `PATH` or use `~/.local/bin/english-tutor`. Start a new agent session and use `/english-tutor` in Claude Code, OpenCode, and Antigravity; in Codex use `$english-tutor` or select it from the skills menu. A Claude plugin installation may use `/english-tutor:english-tutor` instead. Add an action, for example `/english-tutor language Portuguese`. Agent availability can depend on the host version and skill discovery.

You can also ask your agent directly:

- “English tutor settings”
- “Explain corrections in Portuguese”
- “Suggest more natural English” or “Correct grammar only”
- “Correct me occasionally” or “Correct me every time”
- “Turn English logging off” or “Turn English corrections off”
- “Review my English practice” or “Check English tutor”

The agent applies changes through the local settings tool, subject to its permissions. You can turn corrections back on by saying “Turn English corrections on.” Settings are shared across agents; new conversations read them automatically. The agent should apply changes immediately in the current conversation too.

For terminal use, run `english-tutor --help`. `review` counts recorded categories; `export` prints JSON to standard output. To delete history, delete `~/.english-tutor/practice.jsonl` yourself. Never publish an export without reviewing it.

## Global installation

Requires `curl`, a SHA-256 utility, and Linux or macOS on x86-64 or ARM64. No Python or Go installation is needed. Install the current `main` version with:

```sh
curl -fsSL https://raw.githubusercontent.com/IgorFZ/english-tutor/main/install.sh | bash
```

To inspect the installer before running it:

```sh
curl -fsSLO https://raw.githubusercontent.com/IgorFZ/english-tutor/main/install.sh
less install.sh
bash install.sh
```

Alternatively, clone the repository and run:

```sh
git clone https://github.com/IgorFZ/english-tutor.git
cd english-tutor
go build -o english-tutor .
./english-tutor install
english-tutor doctor
```

The installer places the executable in `~/.local/bin/english-tutor` and configures coding agents. It preserves existing JSON values but rewrites formatting. Review the script and back up your configuration before running it. Restart agent sessions; Codex users must review and trust the hooks using `/hooks`. To disable correction without changing configuration, run `english-tutor off`.

### Choosing which agents to install

`english-tutor install` detects which agents are present (binary on `PATH` or an existing config directory) and which are already configured. In a terminal it shows a checklist preselecting detected/configured agents (type a number to toggle, Enter to confirm). In scripts (`curl | bash`, CI) it installs non-interactively for detected and previously configured agents; if none is found at all, it falls back to installing for every supported agent (earlier versions installed for four agents unconditionally). Options:

```sh
english-tutor agents                                  # detection table
english-tutor install --list                          # same, before installing
english-tutor install --agent opencode,claude         # explicit selection (aliases: claude-code, antigravity, github-copilot, kimi-code)
english-tutor install cursor                          # positional form also works
english-tutor install --all                           # every supported agent
english-tutor install --dry-run                       # print the plan, write nothing
english-tutor install -y                              # skip the checklist, auto-detect
english-tutor uninstall --agent cursor                # remove per-agent integrations
english-tutor uninstall --all                         # remove everything, including the binary
```

Selected agents are recorded in `~/.english-tutor/installed.json` so `update` and `uninstall` know the previous choice; `doctor` re-derives status from the files on disk, so it stays correct even if that file is deleted. Any extra arguments after `bash install.sh` are passed to `english-tutor install` (for `curl | bash`, use `bash -s -- --agent opencode`).

### Supported agents

| Agent | Detection | Integration |
| --- | --- | --- |
| Claude Code | `claude`, `~/.claude` | SessionStart/UserPromptSubmit hooks + skill (`~/.claude/skills`) |
| Codex | `codex`, `~/.codex` | Hooks (`~/.codex/hooks.json`) + skill (`~/.agents/skills`) |
| OpenCode | `opencode`, `~/.config/opencode` | `instructions` in `opencode.json`, or a block in `~/.config/opencode/AGENTS.md` when only `opencode.jsonc` exists (JSONC is never rewritten) + `/english-tutor` command + skill |
| Gemini CLI / Antigravity | `gemini`/`agy`, `~/.gemini` | Block in `~/.gemini/GEMINI.md` + skill |
| Cursor | `cursor`/`cursor-agent`, `~/.cursor` | Tutor skill in `~/.cursor/skills` (see Limitations) |
| GitHub Copilot CLI | `copilot`, `$COPILOT_HOME` or `~/.copilot` | Block in `copilot-instructions.md` |
| Qwen Code | `qwen`, `~/.qwen` | Block in `~/.qwen/QWEN.md` |
| Kimi Code | `kimi`, `$KIMI_CODE_HOME` or `~/.kimi-code` | Block in `AGENTS.md` (best-effort) |
| Amp | `amp`, `~/.config/amp` | Block in `~/.config/amp/AGENTS.md` |
| Aider | `aider`, `~/.aider.conf.yml` | Shared instructions added to `read:` in `~/.aider.conf.yml` |
| Windsurf | `windsurf`, `~/.codeium/windsurf` | Block in `memories/global_rules.md` |
| Continue | `~/.continue` | Rule file in `~/.continue/rules` |
| Crush | `crush`, `~/.config/crush` | Block in `~/.config/crush/CRUSH.md` |

`english-tutor doctor` reports, per agent, whether it was detected and whether English Tutor is configured (add `--json` for machine-readable output).

## Claude Code

For a local trial, start Claude Code from any project with the absolute path to this directory:

```sh
claude --plugin-dir /absolute/path/to/english-tutor
```

The plugin's SessionStart and UserPromptSubmit hooks load the instructions automatically. Keep the plugin directory in place. For persistent installation, add it to a Claude plugin marketplace using [Claude's plugin documentation](https://code.claude.com/docs/en/plugins). Restart the session after changing the hooks.

## Codex

Install this directory as a local plugin through a local marketplace using [Codex's plugin packaging documentation](https://developers.openai.com/plugins/build/plugins). Bundled lifecycle hooks require a manually installed Codex desktop plugin and a Codex version that supports these hooks. Open `/hooks` to review and trust both hooks; then start a new session. Installing alone does not trust them. The plugin hooks require the `english-tutor` binary installed in `~/.local/bin`.

For environments that do not load plugin hooks, add the contents of `instructions.md` to your user-level Codex instructions instead. Do not replace existing instructions. The included skill can also be invoked for an explicit review, but a skill alone does not guarantee automatic corrections.

## OpenCode

`english-tutor install --agent opencode` wires everything up: it installs the `/english-tutor` command (`~/.config/opencode/commands/english-tutor.md`) and the skill (`~/.config/opencode/skills`), and registers the always-on instructions (`~/.config/english-tutor/instructions.md`) in the `instructions` array of `~/.config/opencode/opencode.json` — preserving your other settings and never duplicating the entry on re-install.

If your global config is `opencode.jsonc` instead (JSON with comments), the installer does not rewrite it as plain JSON and does not create a competing `opencode.json`. It puts the instructions in a managed block in `~/.config/opencode/AGENTS.md`, which OpenCode also loads as global instructions.

Manual equivalent — add the absolute path to `instructions.md` to the existing `instructions` array in your global `~/.config/opencode/opencode.json` or the project `opencode.json` (merge with existing settings):

```json
{
  "instructions": ["/absolute/path/to/english-tutor/instructions.md"]
}
```

Restart OpenCode. This uses [OpenCode's instruction-file support](https://opencode.ai/docs/config/), rather than a version-specific JavaScript plugin API. Remove the entry (or run `english-tutor uninstall --agent opencode`) to disable it.

## Google Antigravity (agy)

Copy `adapters/antigravity/english-tutor.md` into your project's `.agents/rules/english-tutor.md` for Antigravity CLI, or create an always-on rule with its contents using the Antigravity app's Customizations interface. The CLI rule format and locations are documented in [Antigravity rules](https://antigravity.google/docs/rules/); app and IDE versions may use different rule locations. Restart or reload the session. Remove the rule to disable it. If your version uses a different rule format, paste the body of `instructions.md` into an always-on rule in the UI.

## Try it

Start a new session and send `Can you help me make a new component? I want add a button.` The assistant should offer a short correction such as “I want add” → “I want to add” and proceed with the requested task. Correct English should not trigger a fabricated correction. Say “pause English corrections” to pause, or ask “review my English practice” to request a review. If logging is permitted, inspect `~/.english-tutor/practice.jsonl`; if it is absent, check your host's filesystem permissions.

## Limitations

This is an instruction-based tutor, so the host model can occasionally miss a correction, over-correct, omit a log entry, or ignore the review instruction. OpenCode and Antigravity use always-on instructions rather than SessionStart hooks, so the initial review is best-effort. Cursor has no documented file-based always-on user rule, so it receives the tutor instructions as a skill in `~/.cursor/skills`; the model decides when to apply it, which makes corrections there best-effort (use `/english-tutor` to invoke it explicitly). Detection in WSL may find agents installed on the Windows side via their config directories even when the binary is not on the Linux `PATH`. Logging may require user approval under your host's existing rules, and may not work in hosted or sandboxed sessions. No message or log is sent to a separate service by this package, though your normal assistant provider processes conversation context and any log excerpts it reads.

## Development

Run `go test ./...`. Tests use temporary home directories and do not modify your personal agent settings.
