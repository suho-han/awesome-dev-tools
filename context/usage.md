# Detailed Usage Guide (oct)

This page covers core commands and operational configuration for `one-click-ai-tools`.

## Provider API credentials

| Command | Behavior |
| --- | --- |
| `oct config` | Expand the **🔑 API key** child beneath a tool, or a provider in the trailing **API keys (N registered)…** group, to set/replace, test or remove its config key. |
| `oct config credential list [--json]` | Show provider, status, resolved source, masked key and environment variables. Alias: `credentials`. |
| `oct config credential set <provider> [--key <value> \| --stdin]` | Save a key; with no flags on a TTY, prompt without echo. `--key` warns about shell history. Empty input is rejected. |
| `oct config credential remove <provider>` | Delete only that provider's oct config key; report when absent. |
| `oct config credential test <provider> [--json]` | Call the real usage fetch with a 15-second timeout; report ok/fail, latency_ms, source and message without recording usage history. Failed tests exit 1; unavailable probes report unsupported. |

Commandcode, copilot, kimi and minimax show an API key child directly beneath their tool only while its checkbox is enabled (MiniMax's binary is `mmx`). Providers without tool rows—deepseek, grok, openrouter and zai—appear alphabetically in the trailing group. Its registered count includes only those standalone providers. Credential lists use alphabetical provider names; tool rows keep their existing order.

Interactive picker example (other tool rows omitted):

```text
  [x] Command Code
    ▸ 🔑 ✓ API key ****dCGY source=config:commandcode · test ok 120ms
  …
  [x] MiniMax
    ▸ 🔑 — API key not registered
  ▾ API keys (1 registered)…
    ▾ 🔑 ✓ deepseek API key ****1234 source=config:deepseek
        Set / replace key…
        Test connection
        Remove key
    ▸ 🔑 — grok API key not registered
    ▸ 🔑 — openrouter API key not registered
    ▸ 🔑 — zai API key not registered
  [ ] Choose all
  [ ] Confirm
Last test — commandcode: ok 120ms

[Use ↑/↓ to move]
```

Enter expands the group and key rows. Set uses a hidden prompt after the alternate screen closes. Test results appear inside the picker: the provider row retains `✓ · test ok 134ms` or `✗ · test failed: <message>` (redacted, one line, at most 40 characters), and **Last test — provider: ok 134ms / fail — message** sits above the help lines. The last-test line is redacted and truncated to terminal width without wrapping; tests print no result outside the picker. Actions show a dedicated result screen and return to config on Enter. Each action returns to the same provider, preserving tool selection and expanded sections, including after failed tests. Results stay in session memory only. Setting or removing a key clears that provider's row verdict; the last-test line survives reopens and key changes until a newer test replaces it. Unregistered row labels remain unchanged. **Remove key** appears only for an oct config key; removing it can reveal an environment/file fallback. Credential group, child and action rows never participate in checkboxes, select-all, tool ordering or saved `enabled_tools`. Confirm saves selected tools; cancel exits without saving that selection (completed key changes are already saved).

Masked source labels and the standalone registered count use local config, environment and files without subprocesses or network calls. Copilot authentication available only through `gh auth token` is checked by **Test connection** or `credential list`, not the picker count. With non-terminal stdin, the existing sequential credential setup prompts after tool selection remain available; empty input skips.

Supported providers: `commandcode`, `kimi`, `zai`, `deepseek`, `openrouter`, `minimax`, `grok`, `copilot`. Unknown providers exit 2 with the supported list.

Keys live in the existing `~/.oct/config.yaml` under `provider_api_keys.<provider>`; Copilot keeps `github_api_token`. Atomic saves use a 0600 temporary file and rename; the config is 0600 and its directory 0700. Prefer `--stdin` or the hidden prompt to avoid shell history. Lists expose only the last four characters for keys longer than eight characters; shorter keys appear as `****`.

Resolution order is **oct config → environment → provider-owned file/CLI**. Existing environment fallback order is preserved: Z.ai uses `ZAI_API_KEY`, `ZHIPU_API_KEY`, then `ANTHROPIC_AUTH_TOKEN` only with a Z.ai/Zhipu `ANTHROPIC_BASE_URL`; MiniMax uses `MINIMAX_CODING_API_KEY`, then `MINIMAX_API_KEY`; Copilot uses `GITHUB_API_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`. Other environment variable names appear in `credential list`. A saved Z.ai key uses the global Z.ai endpoint. Explicit Kimi/Grok account homes retain their independent credentials. Removing an oct key allows the next source to take effect. `oct doctor credentials` documents this order and shows config sources. General `oct config list --json` and `oct config update --payload` remain allowlisted and exclude credentials; keys are never exported to usage history or menubar plists.

## 1) `oct update`

Updates `oct` itself.

```bash
oct update           # update to the latest GitHub Release
oct update --check   # check for a newer release without installing
oct update --check --json # read the check result without installing
```

The menubar uses the same check as the CLI: stable installs check stable releases, and `oct-beta` or a prerelease build checks prereleases. The JSON output contains `available` and the compared `latest` tag.

## 2) `oct agent-update`

Updated: 2026-12-12

Updates selected agents. At an installation prompt, Enter accepts the default.
Closing stdin without an answer skips the missing tool, including in existing
scheduled jobs. Use `--install-missing` to explicitly install missing tools.

New and reconfigured schedules run `oct agent-update --skip-missing` on
macOS, Linux and Windows. Existing schedules keep their saved command.

Supported agents:
- Claude Code (`@anthropic-ai/claude-code`)
- Command Code (`command-code`, binary: `commandcode` / `cmd`)
- OpenAI Codex (`@openai/codex`)
- Antigravity CLI (official installer, binary: `agy`)
- GitHub Copilot (`@github/copilot`)
- Cursor (`cursor-agent`)
- OpenCode (`opencode-ai`)
- Kimi Code (`@moonshot-ai/kimi-code`, binary: `kimi`) (experimental)
- Qwen Code (`@qwen-code/qwen-code`, binary: `qwen`) (experimental)
- MiniMax (`mmx-cli`, binary: `mmx`) (experimental)

Default behavior:
- macOS: `brew update/upgrade`, npm-based updates, then fallback paths when needed
- Linux: npm-based updates, with `sudo` path on permission failures

Logs:
- `~/.oct/logs/agent-update-YYYYMMDD-HHMMSS.log`

## 3) `oct usage`

Collects and prints usage from configured providers.

```bash
oct usage
oct usage --compact
oct usage --json
oct usage --notify
oct usage reset-credit --provider codex --json       # list credits without spending
oct usage reset-credit --provider codex:work --yes    # spend one credit on an account
oct usage reconnect antigravity                       # sign in again using the agy terminal UI
```

Notes:
- In non-TTY environments (CI/pipes), output auto-switches to JSON.
- `--compact` prints remaining percent in one line, for example `C-88% X-45% G-72%` (`Claude=C`, `Codex=X`, `Gemini/Antigravity=G`).
- Alert logic applies when `--notify` is set or `usage_alert_enabled=true`.
- Selected providers are filtered by `enabled_tools`, and output order follows `agent_order`.
- Claude Code falls back to parsing `claude --print /usage` for 5h/weekly quota when the OAuth API reports no utilization.
- Codex usage may include `reset_credits` (unused rate-limit reset credits). In the menubar, the credit badge opens a confirmation before spending one. `oct usage reset-credit --provider codex[:account] --json` lists credits without spending; omit `--json` for an interactive confirmation, or pass `--yes` to spend non-interactively. Spending clears Codex rate-limit windows and cannot be undone.
- The menubar pins a Codex credit confirmation to the credential that produced the usage card. If it no longer matches, refresh usage and confirm again; no credit is spent on the new account.
- Hover over the 🎁 badge to see each unused credit’s model scope, usage window, expiry and time remaining. OCT processes using the same Claude OAuth credential share recent results and a 429 backoff without shortening the server's `Retry-After`. The Claude badge shows `~N` and **Last checked** for cached inventory, `?` when unavailable, and `0` for a live confirmed empty inventory. Last-confirmed credits are retained for that credential until a complete inventory supersedes them or their known expiry passes. Hovering never spends a credit; use [Claude Settings → Usage](https://claude.ai/settings/usage) for that.
- An expired or rejected Codex or Claude OAuth credential can show a clickable **WARN** badge that opens Terminal for re-login. Missing OAuth credentials alone (for example, with an API-key login) and non-authentication warnings do not offer re-login. The menubar blocks another Codex reset-credit spend until the previous attempt and its usage refresh finish.
- Antigravity reads quota from `agy usage` (agy 1.5.22+) without accessing the keychain directly. `agy usage` exits with "Please sign in" when signed out instead of opening a browser sign-in, so background refreshes never start a login. Older agy releases are not launched; update agy to read Antigravity usage. Successful quota reads are cached for 5 minutes, and live checks pause for 30 minutes after an authentication failure. During that pause, the **WARN** badge remains clickable even when cached quota is available.
- Click Antigravity's **WARN** badge in the macOS menubar or run `oct usage reconnect antigravity` in a terminal. Oct opens Antigravity's sign-in screen without requiring you to type `/logout`. If a session is still active, `agy` signs it out first; this can also sign out the Antigravity app and IDE extensions that share it. Once signed in, enter `/exit` so the next usage refresh checks the new session without waiting for the backoff.
- Command Code reads 5h/7d/monthly buckets from the billing API using `COMMAND_CODE_API_KEY` or `~/.commandcode/auth.json`.
- Kimi Code reads weekly + 5-hour request windows from `api.kimi.com/coding/v1/usages` (`KIMI_CODE_API_KEY`, `~/.kimi-code/credentials/kimi-code.json`, or the rotated `kimi-code-env-*.json` files the current CLI writes; access tokens expire after ~15 minutes and are only refreshed by the kimi CLI itself).
- Qwen Code has no public usage API; oct counts today's local token-usage records (`~/.qwen/**/usage/token-usage-*.jsonl`) against `qwen_daily_limit` (default 100, this machine only).
- MiniMax plan quota (5h + weekly) comes from `POST /v1/coding_plan/remains` (`MINIMAX_CODING_API_KEY` or `MINIMAX_API_KEY`; `MINIMAX_REGION=cn` switches to the mainland host).
- Standalone providers (`zai`, `deepseek`, `openrouter`, `grok`) have no CLI behind them and are fetched only when listed in `agent_order` or `enabled_tools`.
- Multiple accounts (codex, kimi, qwen, grok): `oct config account add <provider> <name> <dir>` registers an extra credential directory, reading that directory exactly like the default row reads `~/.codex` / `~/.kimi-code` / `~/.qwen` / `~/.grok` (account rows skip the provider's global config and env tokens so two rows never report the same account). Account rows REPLACE the default provider row: with several accounts the rows are `<provider>:<name>` (`codex:work`, `codex:personal`); with a single account the row renders under the plain provider name (`codex`); with none, the default row stays as before. Remove with `oct config account remove <provider> <name>`, inspect with `oct config account list`; the underlying `accounts` config key also accepts hand-written per-provider entries (the older `codex_accounts` key still reads as the codex section). Account rows appear whenever their base provider row would (dropping the provider from `enabled_tools` drops them too), get compact-title tokens `<letter><first letter>` (e.g. `XW`, `KP`), and are valid `--provider` keys in `oct alert config`. The `oct config` TUI has an "Add codex account…" action row under the codex tool row.
- `(experimental)` marks providers whose response fields were written from community sources and not yet confirmed against a live subscription (2026-09-20: live-verified = codex, claude, commandcode, opencode, antigravity, openrouter; kimi auth path verified, schema pending quota reset).
- Legacy config values `gemini` and `gemini-cli` are still accepted, but they normalize internally to `agy`.

### Key environment variables

- Common endpoint overrides (all verified against the code):
  - `OCT_CODEX_USAGE_ENDPOINT`
  - `OCT_COMMANDCODE_API_BASE_URL`
  - `OCT_OPENCODE_USAGE_ENDPOINT`
  - `OCT_KIMI_USAGE_ENDPOINT`
  - `OCT_ZAI_USAGE_ENDPOINT`
  - `OCT_DEEPSEEK_BALANCE_ENDPOINT`
  - `OCT_OPENROUTER_USAGE_ENDPOINT`
  - `OCT_MINIMAX_USAGE_ENDPOINT`
  - `OCT_GROK_USAGE_ENDPOINT`, `OCT_GROK_SETTINGS_ENDPOINT`
- Cursor:
  - `OCT_CURSOR_USAGE_URL` (custom remote endpoint)
  - `CURSOR_API_KEY` (Bearer token used with `OCT_CURSOR_USAGE_URL`)
  - `OCT_CURSOR_API_USAGE_URL` (override for `https://api2.cursor.sh/auth/usage`)
- Copilot:
  - `OCT_COPILOT_USER_ENDPOINT` (override for the quota API endpoint)
- Debug:
  - `OCT_USAGE_DEBUG=1` (shows richer provider source details)

Note: earlier revisions of this file listed `OCT_CLAUDE_USAGE_ENDPOINT`, `OCT_COPILOT_USAGE_ENDPOINT`, and `OCT_COPILOT_USAGE_*` filter variables; none of them exist in the code (Claude's endpoint is hardcoded, Copilot's override is `OCT_COPILOT_USER_ENDPOINT`).

### Cursor usage fetch priority

1. `OCT_CURSOR_USAGE_URL` (custom remote)
2. Local auth token (`~/.config/cursor/auth.json`) + Cursor API
3. Local workspaceStorage fallback

### OpenCode usage source

OpenCode usage is read from local session logs first.

Primary paths:
- `~/.opencode/sessions`
- `~/.config/opencode/sessions`
- `~/.local/share/opencode/sessions`

### Statusbar output modes (`--format`)

`oct usage --format waybar|polybar|swiftbar` renders the same results for
Linux/macOS statusbars (roadmap P2 cross-platform parity with the macOS-only
menubar):

- `waybar`: one-line JSON `{"text","tooltip","class"}` for a waybar
  custom/script module; `class` is `ok|warn|error` using the shared severity
  thresholds (percent used >= 85 warn, >= 95 crit).
- `polybar`: one line for a polybar custom script; literal `%` is doubled and
  per-provider tokens carry `%{F#...}` severity colors.
- `swiftbar`: SwiftBar plugin protocol — severity-colored title line, `---`,
  then one dropdown line per provider.

All three show remaining quota (used -> remaining inversion), like the
menubar title; `--compact` is pinned to "remaining" as well. Providers without a
usable value (unconfigured tools, empty billing windows, local-only estimates
— the "?" tokens) are hidden from statusline output, while real failures
(e.g. HTTP 401s) stay visible; the waybar tooltip / swiftbar dropdown end
with a count of the hidden providers. Pair with `--from-snapshot` to render
`~/.oct/state/usage-latest.json` (written by `oct monitor`) instead of a live
fetch, so short statusbar poll intervals do not trigger a provider fan-out. Renderers live in
`internal/usage/statusline.go`; `UsageSeverity` there is the shared
classification also used by `oct monitor`.

`oct statusline config <waybar|polybar|swiftbar|xbar|zsh> [--path oct]` prints a
paste-ready snippet on stdout (notes go to stderr); `oct statusline install
<swiftbar|xbar|zsh> [--dir DIR] [--force]` writes `oct.5m.sh` (0755; zsh: `oct.plugin.zsh`, 0644) into the
platform plugin directory (SwiftBar: `~/Library/Application Support/SwiftBar/Plugins`,
xbar: `~/.config/xbar/plugins`) and refuses to overwrite without `--force`;
Windows is rejected. Generated output only calls `oct usage --format ...`.

`zsh` default dir: `$ZSH_CUSTOM/plugins/oct`, else `~/.oh-my-zsh/custom/plugins/oct`
if that custom dir exists, else an error asking for `--dir`. The snippet caches `oct completion zsh` at
`$ZSH_CACHE_DIR/completions/_oct` (else `${XDG_CACHE_HOME:-~/.cache}/oct/completions/_oct`)
and, with `OCT_PROMPT=1`, adds a precmd hook that sets an RPROMPT segment from
`oct usage --format compact --from-snapshot`, throttled via `$SECONDS` to
`OCT_PROMPT_INTERVAL` (default 5s). It never writes to the user's zshrc.

### Local history and exhaustion ETA

Every live `oct usage` / `oct monitor` run appends one percent reading per
(provider, window) to `~/.oct/state/usage-history.jsonl`. Retention is 30 days
or 20000 lines, whichever is hit first; unparseable lines are skipped instead of
failing the read. `--from-snapshot` renders never append.

From the samples of the last 6 hours the CLI derives a burn rate (`%/h`) and an
exhaustion ETA. A decreasing reading means a reset or window switch, so only the
samples after the last decrease are used; an ETA that lands after the provider's
reported reset (`bucket_resets`) is suppressed because the window refills first.
`oct usage` shows the result as an `ETA` row on each card (`-` when unknown) and
`--json` adds an optional `history` object per result
(`{"burn_rate_per_hour":1.8,"eta_at":"...","samples":7}`).

Opt out per run with `--no-history` (no recording) or `--no-trend` (no ETA row,
no `history` field), or globally with `OCT_USAGE_HISTORY=0`.

## 4) Related docs

- [monitoring.md](monitoring.md): continuous live view instead of one-shot printing (`oct monitor`)
- [usage_alerts.md](usage_alerts.md): threshold-based OS alert configuration behind `oct usage --notify`
