# 🚀 one-click-ai-tools (oct)

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square)](https://opensource.org/licenses/MIT)

[한국어](README.md)

> 🎯 **One binary that organizes your AI coding CLIs — update them all, watch every quota plan, schedule the maintenance.**

oct is a single Go binary that pulls scattered AI coding tool management into one place.

- 🔄 **Update them all** — one command updates 10 AI coding CLIs (Claude Code, Codex, Copilot, Cursor, …) by auto-detecting each tool's install manager (brew/npm/official installers)
- 📊 **Watch every quota plan** — collects 14 providers' subscription quotas into one table / JSON / macOS menubar
- ⏰ **Schedule the maintenance** — register updates and session probes with launchd / cron / SchTasks, with threshold-based OS alerts

<p align="center">
  <img src="docs/images/menubar-popover.png" alt="oct menubar popover showing remaining quota per provider" width="440">
  <br><sub>macOS menubar popover — remaining quota and time to reset per provider (sample data)</sub>
</p>

## 💡 Why oct

Usage tools can't update; updaters can't show usage. oct's core bet is combining both in one binary.

- 📦 **Single Go binary** — no Node/Python runtime, macOS / Linux / Windows
- 🔀 **Hybrid collection** — queries each provider's usage API directly where one exists (remaining percentages, reset state); tools without an API (e.g. Qwen) fall back to local usage records
- 🔑 **Reuses existing credentials** — uses the OAuth tokens / API keys your CLIs already saved; no separate sign-in
- 🔍 **Manager auto-detection** — finds the manager each tool was installed with and runs the right update command (regression-tested)

## ⚡ Quick Start

### 🌐 Installation (GitHub Releases)

```bash
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | sh
```

Installs the matching release binary to `~/.local/bin/oct` after checksum verification. From a terminal it then runs `oct config` → the menubar helper (macOS) → `oct -h`, and adds `~/.local/bin` to your shell rc file once if it is not on PATH.

<details>
<summary><b>🔧 Install options — pinned version · custom path · reinstall</b></summary>

```bash
# Install a specific version
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6 sh

# Install somewhere else
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_INSTALL_DIR=/usr/local/bin sh

# Remove an existing install (before reinstalling)
rm -f ~/.local/bin/oct ~/.local/bin/OctMenubarApp
rm -rf ~/.local/bin/OctMenubarApp.app
```

</details>

### 🍺 Installation (Homebrew)

```bash
brew install suho-han/tap/oct
```

The formula tracks the latest stable GitHub Release; prereleases stay on the install.sh channel.

### ⏱️ Get started quickly

```bash
# 1. Pick your tools/providers (interactive)
oct config

# 2. Update every installed AI CLI — inspect the plan first
oct agent-update --dry-run --explain
oct agent-update

# 3. See all quota plans at once
oct usage            # human-readable table
oct usage --json     # for scripts/pipes

# 4. Keep it in the macOS menu bar
oct menubar
```

## 🗺️ Command map

| Step | Command | What it does |
| --- | --- | --- |
| ⚙️&nbsp;Setup | `oct config` | pick tools/providers and usage display settings (interactive; notifications are separate) |
| 🔄&nbsp;Update | `oct agent-update` | update every installed AI CLI (`--dry-run --explain` to preview) |
| 📊&nbsp;Watch | `oct usage` | one-shot quota snapshot (`--json`, `--compact`, `--format waybar/polybar/swiftbar`, `--notify`) |
| 📊&nbsp;Watch | `oct statusline` | paste-ready snippets for waybar/polybar/SwiftBar/xbar/zsh (`config`) and plugin install (`install`) |
| 📊&nbsp;Watch | `oct monitor` | always-on refreshing screen (`--interval`, `--once`, sort/filter) |
| 📊&nbsp;Watch | `oct menubar` | persistent macOS menu bar display |
| 🔔&nbsp;Alert | `oct alert` | bare command opens arrow/key-based interactive alert setup; supports `config`, provider thresholds, `test`, and `snooze` |
| ⏰&nbsp;Schedule | `oct schedule` | register agent-update / session-refresh with the OS scheduler |
| ⏰&nbsp;Schedule | `oct session-refresh` | probe session/auth state without sending prompts (`--dry-run`) |
| 🩺&nbsp;Diagnostics | `oct doctor` | shell PATH / bootstrap diagnostics; `credentials` reports each provider's credential source |
| 🩺&nbsp;Diagnostics | `oct update` | update oct itself |
| 🧪&nbsp;Development | `oct release-doctor` | one compact release preflight report |

`oct --help` groups commands by frequency of use (Core / Configuration & Scheduling / Update & Maintenance).

## 🔄 Update them all — `oct agent-update`

```bash
oct agent-update                      # update everything
oct agent-update --dry-run --explain  # print each tool's detected manager and plan, execute nothing
```

oct detects the install manager per tool. Supported: `brew`, `npm`, `pnpm`, `yarn`, `cargo`, `go-install`, `pip`, plus the Cursor/Antigravity official installers — see the [Manager Support Matrix](#-manager-support-matrix) below.

## 📊 Watch every quota plan — `oct usage` / `oct monitor` / `oct menubar` / `oct alert`

```bash
oct usage                        # one-shot snapshot
oct usage --compact              # compact summary (C-45% X-25%)
oct usage --json                 # JSON output
oct usage --notify               # send alerts per threshold/cooldown rules
```

`oct usage` computes burn rate and `ETA` from the last six hours of samples. The `--json` output shape is a documented stable contract: see [docs/usage-json-schema.md](docs/usage-json-schema.md).

<details>
<summary><b>🗂️ Usage history and fetch timeout</b></summary>

Live results are appended to `~/.oct/state/usage-history.jsonl` and kept for 30 days / 20,000 lines. Disable recording with `--no-history` or `OCT_USAGE_HISTORY=0`.

The overall fetch deadline of `oct usage --json` (15s by default) is tunable via the `OCT_USAGE_FETCH_TIMEOUT` environment variable (e.g. `OCT_USAGE_FETCH_TIMEOUT=8s oct usage`). It is clamped to the 5–18s range, so a partial result always arrives within the menubar helper's 20s process timeout.

</details>

<details>
<summary><b>🖥️ Statusbar integration — waybar / polybar / swiftbar (for script authors)</b></summary>

Statusbar integration via `--format` (colors escalate at warn 85% / crit 95%):

```bash
oct usage --format waybar        # JSON for a waybar custom/script module (text/tooltip/class)
oct usage --format polybar       # one line for a polybar custom script (%{F#...} colors, escaped %)
oct usage --format swiftbar      # SwiftBar plugin protocol (title + dropdown menu)
oct usage --format waybar --from-snapshot   # render the last oct monitor snapshot instead of fetching live
oct statusline config            # no argument: opens a target picker (same for `install`)
oct statusline config zsh        # zsh integration (cached completion + optional prompt segment)
oct statusline install zsh       # install oct.plugin.zsh for Oh My Zsh (0644, --dir/--force)
oct completion <bash|zsh|fish>   # print a shell completion script
```

Oh My Zsh setup:

```bash
oct statusline install zsh                        # writes $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh
# ~/.zshrc: plugins+=(oct)
# ~/.zshrc before oh-my-zsh loads: export OCT_PROMPT=1   # optional prompt segment
# manual fallback: oct statusline config zsh > $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh
```

When Oh My Zsh is not detected, `install zsh` refuses and asks for `--dir`
(e.g. `--dir ~/.config/oct/zsh`); `oct statusline config zsh` always prints the
snippet for manual installs.

`--from-snapshot` reads `~/.oct/state/usage-latest.json` (written every
`oct monitor` cycle), so a statusbar can re-run oct on a short poll interval
without triggering a full provider fan-out. waybar/polybar/swiftbar and
`--compact` all show remaining quota.

Statusline formats hide providers with no usable value (unconfigured, no data
— the "?" tokens) while keeping real failures (401s) visible; the tooltip's
last line counts what was hidden.

</details>

```bash
oct monitor --interval 10s       # always-on view, 10s refresh
oct monitor --once --sort-by used --desc --top 5 --compact
```

<details>
<summary><b>🔔 Advanced alert settings — oct alert config / snooze</b></summary>

Running `oct alert` with no subcommand opens the arrow/key-based interactive alert setup.

```bash
oct alert

# fine-tune from the CLI
oct alert config show
oct alert config set enabled true
oct alert config set threshold_percent 85
oct alert config set quiet 2h
oct alert config set-provider-threshold 5h 90 --provider codex
oct alert test --provider codex --window 5h --value 91
oct alert snooze set --duration 2h
```

</details>

## ⏰ Schedule the maintenance — `oct schedule` / `oct session-refresh`

```bash
oct schedule enable --task agent-update --interval daily --hour 9   # daily 9am full update
oct schedule enable --task session-refresh --interval 6h            # session probe every 6h
oct schedule --task agent-update                                    # show registration status
oct session-refresh --dry-run                                       # manual probe, zero tokens
```

## 🤖 Supported AI Agents (update targets)

- <img src="docs/images/logos/claude-code.svg" width="18" height="18" alt=""> **Claude Code** (`@anthropic-ai/claude-code`)
- <img src="docs/images/logos/commandcode.svg" width="18" height="18" alt=""> **Command Code** (`command-code`, binary: `commandcode` / `cmd`)
- <img src="docs/images/logos/codex.svg" width="18" height="18" alt=""> **OpenAI Codex** (`@openai/codex`)
- <img src="docs/images/logos/antigravity.svg" width="18" height="18" alt=""> **Antigravity CLI** (official installer, binary: `agy`)
- <img src="docs/images/logos/copilot.svg" width="18" height="18" alt=""> **GitHub Copilot** (`@github/copilot`)
- <img src="docs/images/logos/cursor.svg" width="18" height="18" alt=""> **Cursor CLI** (official `agent` install flow via `cursor.com/install`)
- <img src="docs/images/logos/opencode.svg" width="18" height="18" alt=""> **OpenCode** (`opencode-ai`)
- <img src="docs/images/logos/kimi.svg" width="18" height="18" alt=""> **Kimi Code** (`@moonshot-ai/kimi-code`, binary: `kimi`) — (experimental)
- <img src="docs/images/logos/qwen.svg" width="18" height="18" alt=""> **Qwen Code** (`@qwen-code/qwen-code`, binary: `qwen`) — (experimental)
- <img src="docs/images/logos/minimax.svg" width="18" height="18" alt=""> **MiniMax** (`mmx-cli`, binary: `mmx`) — (experimental)

### 👀 Standalone usage providers (usage-only, no CLI managed)

These are plan/account services with no installable CLI; `oct usage` reports them only when listed in `agent_order` or `enabled_tools` (e.g. `oct config set tools zai`).

- <img src="docs/images/logos/zai.svg" width="18" height="18" alt=""> **Z.ai (GLM Coding Plan)** — `ZAI_API_KEY` / `ZHIPU_API_KEY`, or an OpenCode `zai-coding-plan` login — (experimental)
- <img src="docs/images/logos/deepseek.svg" width="18" height="18" alt=""> **DeepSeek** — `DEEPSEEK_API_KEY` — (experimental)
- <img src="docs/images/logos/openrouter.svg" width="18" height="18" alt=""> **OpenRouter** — `OPENROUTER_API_KEY`
- <img src="docs/images/logos/grok.svg" width="18" height="18" alt=""> **Grok (xAI SuperGrok)** — `grok login` credential or `GROK_OAUTH_TOKEN` — (experimental)

`(experimental)` marks usage integrations whose live API responses have not been verified against a real subscription yet (verified live: Codex, Claude, Command Code, OpenCode, Antigravity, OpenRouter).

## 👥 Multi-account (codex, kimi, qwen, grok)

If you hold several accounts for the same provider, register each account's credential directory so their usage shows up together.

<details>
<summary><b>🧭 Managing accounts from the interactive screen</b></summary>

The simplest path is the interactive screen. Pick the **"➕ Add codex account…"** entry under the codex row and a browser login opens right away; when sign-in finishes, oct derives the account name from the account email and registers it (e.g. `hansuho36@...` → `codex:han***o36`, home `~/.codex-hansuho36`) — you only sign in, nothing to type.

Once an account is registered, a **"Manage existing accounts (N)"** row appears under codex. Expand it with Enter to see the masked account names (`codex:han***o36`); pressing Enter again on an account row offers **🔄 Reconnect** (sign in again for fresh tokens) and **❌ Disconnect** (removes it from oct's config only; the stored credential files stay on disk).

</details>

```bash
oct config                                              # ➕ Add codex account… → type a name → sign in
oct config --device-auth                                # same screen, forces codex device-auth login
oct config account add codex work                       # CLI: with just a name, ~/.codex-work is derived
oct config account add kimi personal ~/.kimi-code-alt   # or specify the home dir explicitly
oct config account list                                 # show registered accounts
oct config account remove codex work                    # unregister an account
```

On SSH or remote hosts where a browser login callback cannot reach the machine, use `oct config --device-auth` for device-code login. Registered accounts appear as their own rows (such as `codex:work`) in the `oct usage` table and can be alert targets.

<details>
<summary><b>🔐 Codex login method and account rows</b></summary>

When you add a Codex account, oct lets you pick browser login (the default, `codex login`) or device auth (`codex login --device-auth`). On SSH or remote hosts where a browser callback cannot reach the machine, run `oct config --device-auth` to skip that prompt and use `codex login --device-auth`: enter the printed code on another device. The same flag applies to Reconnect, and `oct config account add` is unchanged — its hint names the command matching the method you chose.

Once registered, rows like `codex:work` or `kimi:personal` appear directly under the provider row in the `oct usage` table, and compact/statusline tokens get the alias's initial appended (`XW`, `KP`). Account rows show whenever their base row is shown, and they work as alert targets too — e.g. `oct alert config set-provider-threshold ... --provider codex:work`.

</details>

## 🍎 Menubar helper (macOS)

macOS release tarballs bundle the Swift menubar helper: the install script and `oct update` install it next to `oct` (default `~/.local/bin`). You can still build it from source yourself.

```bash
oct menubar                # run the menu bar app
oct menubar doctor         # inspect helper resolution / launch mode
oct menubar build-helper   # build the Swift helper
oct menubar install-helper # install to ~/.local/bin/OctMenubarApp.app
```

<table>
  <tr>
    <td><img src="docs/images/settings-providers.png" alt="Settings — Providers" width="400"></td>
    <td><img src="docs/images/settings-display.png" alt="Settings — Display" width="400"></td>
  </tr>
  <tr>
    <td><img src="docs/images/settings-alerts.png" alt="Settings — Alerts" width="400"></td>
    <td><img src="docs/images/settings-automation.png" alt="Settings — Automation" width="400"></td>
  </tr>
</table>
<p align="center"><sub>Menubar Settings — Providers · Display · Alerts · Automation tabs (sample data)</sub></p>

<details>
<summary><b>⚙️ Settings window overview</b></summary>

Settings has Providers (selection and updates), Display (appearance and usage), Alerts (global rules), Automation (session refresh, launch at login, usage analytics), and About (version, update checks, project links) tabs; save edits with the pinned **Save changes** button. Alerts covers only global settings, so use `oct alert config ...` / `oct alert snooze ...` for provider-specific thresholds and snooze. See [docs/menubar-settings.md](docs/menubar-settings.md) for per-tab details.

</details>

## 🧰 Manager Support Matrix

<details>
<summary><b>Open — detection strategy · install command · built-in use</b></summary>

| Manager | Detection strategy | Install path | Built-in use |
| --- | --- | --- | --- |
| `brew` | binary under `brew --prefix` / `brew list` | `brew upgrade <formula>` | Claude, Cursor, OpenCode, Codex when Homebrew-owned |
| `npm` | `npm prefix -g` / `npm list -g` | `npm install -g <package>` | default fallback for Claude, Command Code, OpenCode, Codex, Copilot |
| `pnpm` | `pnpm bin -g` / `pnpm list -g` | `pnpm add -g <package>` | provenance-based detection only |
| `yarn` | `yarn global bin` / `yarn global list` | `yarn global add <package>` | provenance-based detection only |
| `cargo` | `cargo:` package prefix / cargo bin path | `cargo install <crate> --locked` | explicit package override |
| `go-install` | `go:` package prefix / `go env GOPATH` bin path | `go install <package>@latest` | explicit package override |
| `pip` | `pip:` package prefix / `python3 -m site --user-base` bin path | `python3 -m pip install --upgrade <package>` | explicit package override |
| `cursor-agent` | tool identity (`cursor-agent` / `cursor` / `agent`) | `curl https://cursor.com/install -fsS \| bash` | Cursor CLI |
| `antigravity-installer` | tool identity (`agy` / `antigravity`, legacy `gemini*`) | `curl -fsSL https://antigravity.google/cli/install.sh \| bash` | Antigravity CLI |

The built-in support matrix is regression-tested in `internal/update/manager_test.go` so manager fallback changes stay explicit.

</details>

## ✅ Requirements

- **Users**: Homebrew for agent-update support on macOS (Linux/Windows get the CLI features only)
- **Developers (build/test from source)**: **Go >= 1.25**

## 🚢 Release

- Primary binary distribution: GitHub Releases + `scripts/install.sh`
- Local release wrapper: `bash scripts/release-package.sh vX.Y.Z`

## 📄 License

MIT © Suho Han

## 📈 Usage analytics and opt-out

Release builds enable **pseudonymous usage analytics** by default: command names, execution source, version, OS, outcome, and a random installation ID. Prompts, credentials, accounts, arguments, quota data, and file paths are never sent. To opt out, run `oct config set telemetry-enabled false`, or turn off **Share usage analytics** under menubar Settings → Automation → General and press **Save**.

<details>
<summary><b>🔍 Collected fields, retention, and feedback</b></summary>

Release builds enable usage analytics by default. They send command names, execution source (CLI, menubar, or noninteractive), version, OS, device family, outcome, duration, explicitly selected providers, and a random installation ID. Return visits are counted by installation, so this is **pseudonymous analytics, not complete anonymity**. Prompts, credentials, accounts, arguments and flag values, error text, quota or cost data, and file paths are not sent. Periodic menubar checks and background polling are excluded.

`DO_NOT_TRACK=1` or `OCT_TELEMETRY_ENABLED=false` also disables collection temporarily. Opting out does not delete previously stored records or the local installation ID at `~/.oct/telemetry/installation-id`; deleting that file creates a new ID on the next enabled run. Analytics records are retained for 90 days. IP addresses are not stored in analytics records or used for location inference, though network operators can observe the sending IP in transit.

Menubar **Settings → About → Project → Feedback** sends your text and the receipt time only when you click **Send feedback**. Submissions are not linked to installation IDs or accounts and are retained for 90 days. Feedback is separate from usage analytics opt-out; failed submissions are not retried automatically. Do not include passwords, API keys, or personal information.

</details>
