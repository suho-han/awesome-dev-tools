# Changelog

All notable changes to this project will be documented in this file. See [standard-version](https://github.com/conventional-changelog/standard-version) for commit guidelines.

> Version numbering reset to 0.1.x when the project moved to the `one-click-ai-tools` repository (July 2026). Entries below continue from the 0.4.x line of the previous `one-click-tools` repository.

## Unreleased

### Features

* **config:** manage masked API keys beneath their tool rows, with an alphabetical trailing group for standalone providers and expandable set/test/remove actions. Preserve tool selection and expanded sections across actions; keep per-provider test markers and a persistent, redacted, width-truncated last-test line above picker help. Key changes clear the row verdict; the last-test line remains until a newer test. Credential rows never enter tool selection or ordering.

* **config:** register, replace, remove, list masked API keys and test token providers via `config credential` (`credentials` alias), with optional interactive setup, atomic private config storage, and config → environment → provider-file/CLI precedence.

* **menubar:** show the affected models and usage windows on Codex and Claude reset-credit hover, with expiry and time remaining on a separate line.
* **menubar:** open Terminal for the affected Codex or Claude account when its authentication warning is clicked.
* **menubar:** open Antigravity's interactive logout/sign-in flow from its **WARN** badge and recheck quota after reconnection without waiting for the auth backoff.
* **menubar:** offer a restart after a successful oct update ([096be62](https://github.com/suho-han/one-click-ai-tools/commit/096be62))

### Bug Fixes

* **usage:** read Antigravity quota with the login-free `agy usage` subcommand (agy 1.5.22+) instead of `agy --print /usage`, which opened a Google sign-in page in the browser on every refresh that found no session, even without a controlling terminal. Older agy releases are no longer launched for usage; the row asks to update agy.

* **usage:** open Antigravity sign-in directly during reconnect, without a manual `/logout`.
* **menubar:** offer re-login only for confirmed OAuth failures and prevent a second Codex credit spend during the first spend and follow-up refresh.
* **menubar:** refuse a Codex reset credit spend if the account or credentials no longer match the usage snapshot.
* **menubar:** follow the CLI's stable or beta release channel, including newer prereleases of the same version.
* **usage:** isolate Claude cache and backoff by OAuth credential, honor the server's retry deadline, and keep last-confirmed reset credits through failed or incomplete refreshes until confirmed otherwise or expired.
* **menubar:** keep the helper version marker alive in release builds ([d9f2423](https://github.com/suho-han/one-click-ai-tools/commit/d9f2423))

### [0.1.8](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.7...v0.1.8) (2026-10-17)

### Features

* **menubar:** run oct update from update buttons after confirmation ([91ef5f2](https://github.com/suho-han/one-click-ai-tools/commit/91ef5f2))
* **menubar:** add telemetry controls and feedback settings ([ebff107](https://github.com/suho-han/one-click-ai-tools/commit/ebff107))
* **analytics:** collect usage and serve private dashboard ([949583d](https://github.com/suho-han/one-click-ai-tools/commit/949583d))
* **menubar:** split settings into focused tabs ([b3ed08a](https://github.com/suho-han/one-click-ai-tools/commit/b3ed08a))
* **usage:** expose Codex reset credits and redemption ([d13cde3](https://github.com/suho-han/one-click-ai-tools/commit/d13cde3))
* **menubar:** register launch-at-login by default, toggle it in settings ([b9b6ed7](https://github.com/suho-han/one-click-ai-tools/commit/b9b6ed7))
* **menubar:** run agent updates in background with per-provider progress ([18b4d77](https://github.com/suho-han/one-click-ai-tools/commit/18b4d77))
* **alerts:** replace critical threshold with per-window sliders, add 1m ([ff38c31](https://github.com/suho-han/one-click-ai-tools/commit/ff38c31))
* **update:** stream NDJSON events and add --check, --only flags ([10dd8d8](https://github.com/suho-han/one-click-ai-tools/commit/10dd8d8))
* **config:** report agent-update schedule and tool versions in config list ([6c07686](https://github.com/suho-han/one-click-ai-tools/commit/6c07686))
* **menubar:** manage helper launch-at-login via launchd daemon ([abaa0a0](https://github.com/suho-han/one-click-ai-tools/commit/abaa0a0))
* **menubar:** give the beta track its own OctMenubarApp-beta helper ([0b9af44](https://github.com/suho-han/one-click-ai-tools/commit/0b9af44))
* **install:** install pre-release versions as oct-beta ([a5f928d](https://github.com/suho-han/one-click-ai-tools/commit/a5f928d))
* **update:** fall back to official install scripts when npm is missing ([364ef07](https://github.com/suho-han/one-click-ai-tools/commit/364ef07))

### Bug Fixes

* **menubar:** keep suppressing the auto-shown settings window ([22795a1](https://github.com/suho-han/one-click-ai-tools/commit/22795a1))
* **menubar:** survive a partial usage response decode ([dd6bc2f](https://github.com/suho-han/one-click-ai-tools/commit/dd6bc2f))
* **menubar:** drop the Downloads Xcode scan that trips the TCC prompt ([feead2b](https://github.com/suho-han/one-click-ai-tools/commit/feead2b))
* **menubar:** reap the detached helper-restart shell ([40e6e08](https://github.com/suho-han/one-click-ai-tools/commit/40e6e08))
* **menubar:** separate save success from refresh failure in saveDraft ([d9f5d6c](https://github.com/suho-han/one-click-ai-tools/commit/d9f5d6c))
* **menubar:** tolerate unknown title modes in snapshot decoding ([dd4ee88](https://github.com/suho-han/one-click-ai-tools/commit/dd4ee88))
* **menubar:** log release-check failures ([cb15ada](https://github.com/suho-han/one-click-ai-tools/commit/cb15ada))
* **menubar:** copy the helper through a unique temp file ([c5572f7](https://github.com/suho-han/one-click-ai-tools/commit/c5572f7))
* **update:** ask before brew upgrades and cap extracted binary permissions ([79788dc](https://github.com/suho-han/one-click-ai-tools/commit/79788dc))
* **schedule:** apply the session-refresh schedule before persisting config ([d22a207](https://github.com/suho-han/one-click-ai-tools/commit/d22a207))
* **alert:** make TUI backspace rune-safe ([a3fd02a](https://github.com/suho-han/one-click-ai-tools/commit/a3fd02a))
* **config:** mask token input; treat unknown disconnect targets as no-ops ([e4dd66a](https://github.com/suho-han/one-click-ai-tools/commit/e4dd66a))
* **usage:** persist claude and antigravity caches atomically under a lock ([22ef851](https://github.com/suho-han/one-click-ai-tools/commit/22ef851))
* **usage:** require request totals when summing cursor usage ([5e6d9d5](https://github.com/suho-han/one-click-ai-tools/commit/5e6d9d5))
* **usage:** surface codex backend failures; order session logs by mtime ([11bbd40](https://github.com/suho-han/one-click-ai-tools/commit/11bbd40))
* **usage:** drop claude reset times in unresolvable timezones ([68ece86](https://github.com/suho-han/one-click-ai-tools/commit/68ece86))
* **usage:** warn on minimax weekly exhaustion and rate-limited windows ([7e0a9c7](https://github.com/suho-han/one-click-ai-tools/commit/7e0a9c7))
* **schedule:** pin Windows weekly schedules to Monday; tolerate stray disables ([5d040f5](https://github.com/suho-han/one-click-ai-tools/commit/5d040f5))
* **usage:** copy viper list values and cut antigravity details on rune bounds ([4058759](https://github.com/suho-han/one-click-ai-tools/commit/4058759))
* **netclient:** cap GetJSON response reads at 2MB ([25aaa61](https://github.com/suho-han/one-click-ai-tools/commit/25aaa61))
* **config:** write the migrated config atomically with owner-only permissions ([5fd805d](https://github.com/suho-han/one-click-ai-tools/commit/5fd805d))
* **menubar:** observe one configuration store from settings and popover ([0ef0394](https://github.com/suho-han/one-click-ai-tools/commit/0ef0394))
* **notify:** escalate usage alerts at exhaustion and dedupe mirrored windows ([4a593cb](https://github.com/suho-han/one-click-ai-tools/commit/4a593cb))
* **netclient:** retry 429 only when Retry-After is usable ([5ee3423](https://github.com/suho-han/one-click-ai-tools/commit/5ee3423))
* **config:** clean up the codex login temp home when the name prompt fails ([17be415](https://github.com/suho-han/one-click-ai-tools/commit/17be415))
* **alert:** keep the quiet timer state when confirming alert settings ([3b560e4](https://github.com/suho-han/one-click-ai-tools/commit/3b560e4))
* **config:** reject unknown schedule snapshots ([f06696a](https://github.com/suho-han/one-click-ai-tools/commit/f06696a))
* serialize usage refresh and honor platform install tracks ([1ff8097](https://github.com/suho-han/one-click-ai-tools/commit/1ff8097))
* preserve update failures and installed provider state ([d8244ab](https://github.com/suho-han/one-click-ai-tools/commit/d8244ab))
* **menubar:** update all installable draft providers ([583b8b6](https://github.com/suho-han/one-click-ai-tools/commit/583b8b6))
* restore schedules on failed save and update beta channel ([d7a7fe1](https://github.com/suho-han/one-click-ai-tools/commit/d7a7fe1))
* address Codex review on beta and update paths ([480f21e](https://github.com/suho-han/one-click-ai-tools/commit/480f21e))
* **ci:** copy Windows stub executables for cleanup ([3039289](https://github.com/suho-han/one-click-ai-tools/commit/3039289))
* **ci:** validate Windows fixtures and private server platform ([32dedd7](https://github.com/suho-han/one-click-ai-tools/commit/32dedd7))
* **ci:** limit menubar stop-target tests to Darwin ([7926f29](https://github.com/suho-han/one-click-ai-tools/commit/7926f29))
* **menubar:** keep provider message bubble above sibling cards ([ecaac24](https://github.com/suho-han/one-click-ai-tools/commit/ecaac24))
* **menubar:** pin stable helper name in archive install test ([0d172da](https://github.com/suho-han/one-click-ai-tools/commit/0d172da))
* **menubar:** keep oct-beta menubar out of stable instance observation ([6191ede](https://github.com/suho-han/one-click-ai-tools/commit/6191ede))
* **usage:** stop agy usage polling from opening browser logins ([dd70f4e](https://github.com/suho-han/one-click-ai-tools/commit/dd70f4e))

### Changes

* **context:** document the oct.suhohan.kr analytics deployment ([2f936cf](https://github.com/suho-han/one-click-ai-tools/commit/2f936cf))
* **menubar:** extract the automation and providers settings sections ([46f5faf](https://github.com/suho-han/one-click-ai-tools/commit/46f5faf))
* **config:** extract snapshotToolOrder from buildConfigSnapshot ([7d9ce9f](https://github.com/suho-han/one-click-ai-tools/commit/7d9ce9f))
* **usage:** route grok and minimax through netclient ([8cf7e4a](https://github.com/suho-han/one-click-ai-tools/commit/8cf7e4a))
* **netclient:** add POST helpers beside GetJSON ([995c2b6](https://github.com/suho-han/one-click-ai-tools/commit/995c2b6))
* **usage:** drop the unused plan detectors ([df25d93](https://github.com/suho-han/one-click-ai-tools/commit/df25d93))
* **usage:** route the GET providers through netclient.GetJSON ([70ba03d](https://github.com/suho-han/one-click-ai-tools/commit/70ba03d))
* **menubar:** extract the alerts settings section ([ef2ac0e](https://github.com/suho-han/one-click-ai-tools/commit/ef2ac0e))
* **menubar:** drop dead snapshot fields and parameters ([4f2a3ab](https://github.com/suho-han/one-click-ai-tools/commit/4f2a3ab))
* **menubar:** split update execution from the confirm dialog ([e22cef0](https://github.com/suho-han/one-click-ai-tools/commit/e22cef0))
* **ui:** remove the dead image renderers ([872a19e](https://github.com/suho-han/one-click-ai-tools/commit/872a19e))
* **update:** drop the unused commandWithEnv wrapper ([8c114d2](https://github.com/suho-han/one-click-ai-tools/commit/8c114d2))
* **update:** resolve managers through one pipeline ([d2e07c7](https://github.com/suho-han/one-click-ai-tools/commit/d2e07c7))
* **cmd:** share one comma-entry splitter and default constants ([94214ff](https://github.com/suho-han/one-click-ai-tools/commit/94214ff))
* **update:** check installer guidance by platform ([f005163](https://github.com/suho-han/one-click-ai-tools/commit/f005163))
* document usage analytics and menubar settings ([3e232ea](https://github.com/suho-han/one-click-ai-tools/commit/3e232ea))
* **release:** stamp analytics endpoint in beta assets ([b5f143e](https://github.com/suho-han/one-click-ai-tools/commit/b5f143e))
* **context:** archive 2026-06 plans with status banners and fix stale paths ([a902e2c](https://github.com/suho-han/one-click-ai-tools/commit/a902e2c))

### [0.1.7](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.6...v0.1.7) (2026-10-12)

### Features

* add usage analytics and menubar improvements ([270f385](https://github.com/suho-han/one-click-ai-tools/commit/270f385))

### [0.1.6](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.5...v0.1.6) (2026-09-30)


### Bug Fixes

* **menubar:** bound every helper wait so one hung refresh cannot wedge the menubar ([6e6d837](https://github.com/suho-han/one-click-ai-tools/commit/6e6d837))
* **usage:** make the provider fetch deadline tunable via OCT_USAGE_FETCH_TIMEOUT ([4287f80](https://github.com/suho-han/one-click-ai-tools/commit/4287f80))

### [0.1.5](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.4...v0.1.5) (2026-09-27)

Stable cut of the standalone-provider and menubar-helper era; supersedes the 0.1.6-beta.1–4 pre-releases.


### Features

* **usage:** standalone provider support ([171d8d0](https://github.com/suho-han/one-click-ai-tools/commit/171d8d0))
* **usage:** add Kimi Code, Qwen Code, and MiniMax providers ([2fa9f78](https://github.com/suho-han/one-click-ai-tools/commit/2fa9f78))
* **usage:** add zai, deepseek, openrouter, and grok plan providers ([4e8a5ee](https://github.com/suho-han/one-click-ai-tools/commit/4e8a5ee))
* **config:** multi-account support for codex, kimi, qwen, and grok ([287663c](https://github.com/suho-han/one-click-ai-tools/commit/287663c))
* **release:** ship the Swift menubar helper in darwin tarballs ([7170b06](https://github.com/suho-han/one-click-ai-tools/commit/7170b06))
* **update:** install the menubar helper on self-update ([e79da20](https://github.com/suho-han/one-click-ai-tools/commit/e79da20))
* **doctor:** add credentials subcommand reporting per-provider credential sources ([b563cb2](https://github.com/suho-han/one-click-ai-tools/commit/b563cb2))
* **usage:** add waybar/polybar/swiftbar statusline output modes ([9d2267a](https://github.com/suho-han/one-click-ai-tools/commit/9d2267a))
* **alert:** add interactive alert setup ([b471ae9](https://github.com/suho-han/one-click-ai-tools/commit/b471ae9))
* **alert:** replace the quiet-hours window with a one-shot quiet timer ([ca9d8f9](https://github.com/suho-han/one-click-ai-tools/commit/ca9d8f9))
* **menubar:** merge alert settings into the configuration screen ([d177413](https://github.com/suho-han/one-click-ai-tools/commit/d177413))
* **menubar:** add restart helper action ([ae414d9](https://github.com/suho-han/one-click-ai-tools/commit/ae414d9))
* **menubar:** show provider service logos on provider cards ([3d0ce7a](https://github.com/suho-han/one-click-ai-tools/commit/3d0ce7a))
* **menubar:** confirm replacing a running instance ([c58cf1c](https://github.com/suho-han/one-click-ai-tools/commit/c58cf1c))
* **cli:** add shell completion management ([0200f7d](https://github.com/suho-han/one-click-ai-tools/commit/0200f7d))
* **config:** add --payload flag for config update ([ea8686f](https://github.com/suho-han/one-click-ai-tools/commit/ea8686f))
* **config:** expose menubar_refresh_interval in config list --json ([cc6db5b](https://github.com/suho-han/one-click-ai-tools/commit/cc6db5b))
* **usage:** cache claude usage with 429 backoff ([a947051](https://github.com/suho-han/one-click-ai-tools/commit/a947051))
* **usage:** record copilot quota reset time ([db1e3fa](https://github.com/suho-han/one-click-ai-tools/commit/db1e3fa))
* **usage:** map the codex primary window to 5h and weekly buckets ([5b4f683](https://github.com/suho-han/one-click-ai-tools/commit/5b4f683))


### Bug Fixes

* **update:** fail closed on self-update checksum verification ([278c0a6](https://github.com/suho-han/one-click-ai-tools/commit/278c0a6))
* **update:** bound brew upgrade and harden binary replacement ([ea0d58a](https://github.com/suho-han/one-click-ai-tools/commit/ea0d58a))
* **install:** fail closed when the checksum entry is missing ([59cd332](https://github.com/suho-han/one-click-ai-tools/commit/59cd332))
* **config:** write config atomically with owner-only permissions ([242c1cf](https://github.com/suho-han/one-click-ai-tools/commit/242c1cf))
* **config:** split comma-joined tool entries in config surfaces ([4ea2d2f](https://github.com/suho-han/one-click-ai-tools/commit/4ea2d2f))
* **schedule:** propagate setup errors and write the launchd plist atomically ([1156073](https://github.com/suho-han/one-click-ai-tools/commit/1156073))
* **schedule:** lock crontab updates and report launchctl failures honestly ([79d4a96](https://github.com/suho-han/one-click-ai-tools/commit/79d4a96))
* **notify:** serialize alert state writes across processes ([526ee53](https://github.com/suho-han/one-click-ai-tools/commit/526ee53))
* **menubar:** don't auto-show the settings window at launch ([b1f1f7c](https://github.com/suho-han/one-click-ai-tools/commit/b1f1f7c))
* **menubar:** warn when falling back to the legacy menubar ([3c0df7d](https://github.com/suho-han/one-click-ai-tools/commit/3c0df7d))
* **macos:** pipe-capacity-safe subprocess handling and async settings I/O ([888c033](https://github.com/suho-han/one-click-ai-tools/commit/888c033))
* **usage:** enforce context deadlines across fetch and install ([99e2b78](https://github.com/suho-han/one-click-ai-tools/commit/99e2b78))
* **usage:** parse the Claude CLI usage fallback ([64887fe](https://github.com/suho-han/one-click-ai-tools/commit/64887fe))
* **usage:** read the Antigravity keychain token and parse its quota output ([da3607c](https://github.com/suho-han/one-click-ai-tools/commit/da3607c), [3870e01](https://github.com/suho-han/one-click-ai-tools/commit/3870e01))
* **usage:** treat kimi empty usage payload as warn and short-circuit on expired oauth ([514ceea](https://github.com/suho-han/one-click-ai-tools/commit/514ceea), [db17d4e](https://github.com/suho-han/one-click-ai-tools/commit/db17d4e))
* **quota:** subtract cached tokens from codex input and honor CODEX_HOME ([3c3f489](https://github.com/suho-han/one-click-ai-tools/commit/3c3f489))
* **netclient:** reset POST bodies via GetBody on retries ([b0c9077](https://github.com/suho-han/one-click-ai-tools/commit/b0c9077))
* **netclient:** strip control characters from error body excerpts ([386ca3f](https://github.com/suho-han/one-click-ai-tools/commit/386ca3f))
* **release:** sign and verify release asset attestations ([b996e69](https://github.com/suho-han/one-click-ai-tools/commit/b996e69))


### Code Refactoring

* **cli:** remove the legacy quota and completion commands ([e62ed51](https://github.com/suho-han/one-click-ai-tools/commit/e62ed51))
* **usage:** always show remaining quota (drop usage_display_mode) ([c3f4f3a](https://github.com/suho-han/one-click-ai-tools/commit/c3f4f3a))

### [0.1.4](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.3...v0.1.4) (2026-08-19)


### Bug Fixes

* **menubar:** make the Swift menubar honor usage_display_mode consistently ([ec030ab](https://github.com/suho-han/one-click-ai-tools/commit/ec030ab))
* **menubar:** make the legacy menubar title and body honor usage_display_mode ([d54e843](https://github.com/suho-han/one-click-ai-tools/commit/d54e843))
* **monitor:** resolve display mode via a shared helper and label the used/remaining column ([5ee4876](https://github.com/suho-han/one-click-ai-tools/commit/5ee4876))
* **usage:** unify used/remaining display mode behind shared helpers ([0a646a9](https://github.com/suho-han/one-click-ai-tools/commit/0a646a9))

### [0.1.3](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.2...v0.1.3) (2026-08-19)


### Features

* **release:** auto-release on main push when commits are release-worthy ([1874ba7](https://github.com/suho-han/one-click-ai-tools/commit/1874ba7))
* **release:** add commit-message-driven automatic version bump ([78bf945](https://github.com/suho-han/one-click-ai-tools/commit/78bf945))
* **opencode:** surface the 1m quota bucket and replace log parsing with OpenCode Go API calls ([8b2189e](https://github.com/suho-han/one-click-ai-tools/commit/8b2189e), [70047eb](https://github.com/suho-han/one-click-ai-tools/commit/70047eb))
* **claude:** add OAuth token expiry detection ([364ac42](https://github.com/suho-han/one-click-ai-tools/commit/364ac42))
* **menubar:** add configurable title mode ([56d1c82](https://github.com/suho-han/one-click-ai-tools/commit/56d1c82))
* **menubar:** add accessibility labels and a title mode picker ([06aec1b](https://github.com/suho-han/one-click-ai-tools/commit/06aec1b))


### Bug Fixes

* **menubar:** show the OpenCode monthly (1m) quota bucket ([8f5507e](https://github.com/suho-han/one-click-ai-tools/commit/8f5507e))


### Documentation

* document the push-batching policy and auto-release disabled status ([cd464ae](https://github.com/suho-han/one-click-ai-tools/commit/cd464ae))

### [0.1.2](https://github.com/suho-han/one-click-ai-tools/compare/v0.1.1...v0.1.2) (2026-08-04)


### Features

* **usage:** add compact remaining output ([530fea7](https://github.com/suho-han/one-click-ai-tools/commit/530fea7))
* **usage:** improve quota sources ([6bf2dc0](https://github.com/suho-han/one-click-ai-tools/commit/6bf2dc0))
* **update:** add a GitHub release self-updater ([2a94ab6](https://github.com/suho-han/one-click-ai-tools/commit/2a94ab6))
* **update:** add native updater paths ([5e6c3d1](https://github.com/suho-han/one-click-ai-tools/commit/5e6c3d1))
* **settings:** support provider ordering ([bc1baac](https://github.com/suho-han/one-click-ai-tools/commit/bc1baac))
* **schedule:** add a fixed interval config command ([b47f6ba](https://github.com/suho-han/one-click-ai-tools/commit/b47f6ba))
* **installer:** run config after install ([6f02a04](https://github.com/suho-han/one-click-ai-tools/commit/6f02a04))


### Bug Fixes

* **menubar:** keep the status title as oct ([3f4b336](https://github.com/suho-han/one-click-ai-tools/commit/3f4b336))
* **menubar:** show legacy Codex hourly usage ([dd28f2c](https://github.com/suho-han/one-click-ai-tools/commit/dd28f2c))
* **usage:** improve quota reset reporting ([e45a6cd](https://github.com/suho-han/one-click-ai-tools/commit/e45a6cd))
* **alert:** validate usage alert config ([addd82f](https://github.com/suho-han/one-click-ai-tools/commit/addd82f))

### 0.1.1 (2026-07-14)

First release of the renamed `one-click-ai-tools` project; the version line restarts at 0.1.x after the 0.4.x line of `one-click-tools`.

### [0.4.19](https://github.com/suho-han/one-click-tools/compare/v0.4.18...v0.4.19) (2026-07-05)


### Features

* **config:** add json config update api ([7f3a1d6](https://github.com/suho-han/one-click-tools/commit/7f3a1d68ec0c37703c6ef3c51bf75d5bcc134ee1))
* **menubar:** add helper readiness and stop command ([8070a70](https://github.com/suho-han/one-click-tools/commit/8070a70f7d73c48deaeea7240272042b66bf81d7))
* **menubar:** edit config in settings ([535357c](https://github.com/suho-han/one-click-tools/commit/535357c17c69e710ec9721b2847504bf3944642f))
* **menubar:** update usage popover layout ([ed6fb29](https://github.com/suho-han/one-click-tools/commit/ed6fb296ba4c81109ef4dcdc013b3bacae736455))


### Documentation

* **design:** add one-click-tools design system ([ef288f2](https://github.com/suho-han/one-click-tools/commit/ef288f232fc0fa9fd6bdf183544c1c6462f6697d))
* import AGENTS.md into CLAUDE.md via @ reference ([6cf8c9e](https://github.com/suho-han/one-click-tools/commit/6cf8c9e399101c4e003b988b2a10ab97e5d677eb))
* **menubar:** document swift package helper fallback ([8f51b1e](https://github.com/suho-han/one-click-tools/commit/8f51b1e1c15ea30e146643fe8269d0e194be8eaa))

### [0.4.18](https://github.com/suho-han/one-click-tools/compare/v0.4.17...v0.4.18) (2026-06-18)


### Features

* **agent-update:** prompt before installing missing tools ([21e1571](https://github.com/suho-han/one-click-tools/commit/21e157160d7fe5821bb75bfd1201f39eeb4a8300))


### Bug Fixes

* **agent-update:** detect npm-owned symlinked binaries correctly ([e169ed3](https://github.com/suho-han/one-click-tools/commit/e169ed34ab97fcb9c23fee778e8de3cc22ce04c0))

### [0.4.17](https://github.com/suho-han/one-click-tools/compare/v0.4.16...v0.4.17) (2026-06-17)


### Documentation

* **release:** document CI npm publish lane ([6b1bd38](https://github.com/suho-han/one-click-tools/commit/6b1bd387f761315ddc30da22101e737cf44cb27b))

### [0.4.16](https://github.com/suho-han/one-click-tools/compare/v0.4.15...v0.4.16) (2026-06-17)


### Features

* add menubar helper diagnostics and install flow ([1f4f15a](https://github.com/suho-han/one-click-tools/commit/1f4f15a6bde739983e0c8af3ccf192104c3daf09))
* add release doctor and remote tag fallback ([fad7c16](https://github.com/suho-han/one-click-tools/commit/fad7c1670a6ff88894404896ae7fa77fca604ee1))
* compact doctor command output ([ed41751](https://github.com/suho-han/one-click-tools/commit/ed417516789ccd886ee5ab8d46c905e85e7488b4))
* detect provider plans in usage output ([ad62c32](https://github.com/suho-han/one-click-tools/commit/ad62c32bc511b31a2c9c1e66ea49102dbdb045b7))
* explain update plans and shell/session diagnostics ([c5a03d8](https://github.com/suho-han/one-click-tools/commit/c5a03d8c3d8deda54be572b9ce222cdec0226158))
* **menubar:** move cli actions into settings ([e8c15e9](https://github.com/suho-han/one-click-tools/commit/e8c15e9c27f3b3f5eed697b0349740184aa751e2))
* **menubar:** surface provider plans ([6ecbd60](https://github.com/suho-han/one-click-tools/commit/6ecbd6079e782c99d68e7b0a2cb33afc78dc7213))


### Bug Fixes

* **ci:** unbreak windows smoke-matrix tests ([102ce7c](https://github.com/suho-han/one-click-tools/commit/102ce7c9de867c1b29ffb808f44fcffef8d8cff9))
* harden config and usage error handling ([52ebf82](https://github.com/suho-han/one-click-tools/commit/52ebf827cb5ad86963cc4292582910408b2c85b5))
* keep menubar usage refresh responsive ([eda4767](https://github.com/suho-han/one-click-tools/commit/eda476761a762e269c400645d328bae178137d4d))
* **usage:** isolate cursor remote usage test from local state ([abdcfd5](https://github.com/suho-han/one-click-tools/commit/abdcfd5f2ae185e626f4f049acf28361b22c73d5))
* validate and quote scheduled task commands ([23bd184](https://github.com/suho-han/one-click-tools/commit/23bd18479d22952adb0020b0600d3a7b66dca54d))


### Documentation

* add oct improvement phase plan ([4754682](https://github.com/suho-han/one-click-tools/commit/4754682971ea53d84a77f0ed8edccf434e1f19d8))
* **context:** add macbook air smoke test guide ([d2eb6f1](https://github.com/suho-han/one-click-tools/commit/d2eb6f1d27794328cd71da5dfd209cc5788c18a1))
* **project-context:** mark macbook air as primary macOS host ([340f164](https://github.com/suho-han/one-click-tools/commit/340f1641d52d2e85c355603eeff259e5402685db))
* promote menubar helper operations guide ([d64ed16](https://github.com/suho-han/one-click-tools/commit/d64ed161662ac0dfe2d245d3e1cc7b01a3fe442c))
* refresh diagnostics and macOS validation notes ([a1dd91d](https://github.com/suho-han/one-click-tools/commit/a1dd91d24c10a3b6f635647e8efb92d63de35d3f))
* **release:** document CI fallback when local npm auth fails ([226ebc7](https://github.com/suho-han/one-click-tools/commit/226ebc7ccdcf97616ea14cb20f79ea4231f5bf89))

### [0.4.15](https://github.com/suho-han/one-click-tools/compare/v0.4.14...v0.4.15) (2026-06-13)


### Features

* **menubar:** add auto refresh and provider detail menus ([c1d186b](https://github.com/suho-han/one-click-tools/commit/c1d186bbcc1383fcdc80f798286df40771337a4f))
* **menubar:** add sectioned overview menu ([cc06801](https://github.com/suho-han/one-click-tools/commit/cc0680129057d50a8275c4a80249dbd43c956428))
* **menubar:** add status snapshots and refresh actions ([9d90024](https://github.com/suho-han/one-click-tools/commit/9d90024817aea7c692a6bd0c563a81f4555107b5))
* **menubar:** launch swift helper by default ([c6c7205](https://github.com/suho-han/one-click-tools/commit/c6c7205d13170757d4fcb56b1cb5082c7fb8e5d0))
* **menubar:** scaffold swift popover helper ([8764208](https://github.com/suho-han/one-click-tools/commit/8764208a936174e1b5e904178b3439865e3c6a3e))
* **menubar:** surface next auto refresh timing ([f763663](https://github.com/suho-han/one-click-tools/commit/f7636631489a33e915a0ac9758ea0d79fffbfd14))


### Documentation

* **menubar:** add improvement plan and ux design ([9e82fad](https://github.com/suho-han/one-click-tools/commit/9e82fad572b28d20b678c3a929acf95c8450db0b))
* **menubar:** capture reference-ui iteration ([d6c967b](https://github.com/suho-han/one-click-tools/commit/d6c967b98c00bc0f38e55b16033f8b9244ce6d12))
* **menubar:** plan swiftui popover migration ([357e767](https://github.com/suho-han/one-click-tools/commit/357e767ab29b826c838afd85bf2df9b9a11baf1d))
* **release:** clarify npm publish path ([bfb960c](https://github.com/suho-han/one-click-tools/commit/bfb960c03597f5c8c960a43d2b01a234a1989eb4))
* **release:** warn that release help runs release ([30b9787](https://github.com/suho-han/one-click-tools/commit/30b97875f4127bedf883fa312ff9669dd7302e17))

### [0.4.14](https://github.com/suho-han/one-click-tools/compare/v0.4.13...v0.4.14) (2026-06-10)


### Features

* **session-refresh:** add claude and opencode probes ([0f1bbdb](https://github.com/suho-han/one-click-tools/commit/0f1bbdbbb08cf3c34df340fcbf7ebaacc41ceb0a))
* **session-refresh:** add confidence to probe results ([bb6b327](https://github.com/suho-han/one-click-tools/commit/bb6b3276494d944ec93e4b4f9f78ba51f1078b04))


### Bug Fixes

* **monitor:** preserve configured provider order and warn severity ([bb76f03](https://github.com/suho-han/one-click-tools/commit/bb76f033a685f3996796d05e33b173df58ad04b0))
* **session-refresh:** bootstrap CLI lookup via execenv ([4417bc1](https://github.com/suho-han/one-click-tools/commit/4417bc159e39871277f4b9064269cf24c9680272))
* **update:** avoid brew misdetection and serialize brew upgrades ([e5a19c3](https://github.com/suho-han/one-click-tools/commit/e5a19c3995544ca24ade9ef40bdb766eeb5fa07d))
* **update:** bootstrap tool paths for non-interactive shells ([0bd6eb9](https://github.com/suho-han/one-click-tools/commit/0bd6eb90ba4aa76567c715f560564e00549341a2))
* **update:** support brew copilot-cli ownership ([add4ca1](https://github.com/suho-han/one-click-tools/commit/add4ca176856b83056b9c60666bc47d37246e7d8))


### Refactors

* **exec:** share bootstrapped command env helpers ([6d1e2a6](https://github.com/suho-han/one-click-tools/commit/6d1e2a6394828e55a9d7cb3b19acf59ddc3d6077))

### [0.4.13](https://github.com/suho-han/one-click-tools/compare/v0.4.12...v0.4.13) (2026-06-10)


### Features

* **config:** add session refresh defaults ([836b8d0](https://github.com/suho-han/one-click-tools/commit/836b8d093865b67a93c2a14083e780ff735a3ee7))
* **install:** prompt for session refresh scheduling ([015293d](https://github.com/suho-han/one-click-tools/commit/015293d78a0f723851f28954e6a1e81f06589669))
* **session-refresh:** add scheduled token-free session probes ([01e8078](https://github.com/suho-han/one-click-tools/commit/01e80781f19e3f5b64d37200987c4dcf69263f58))
* **session-refresh:** include refreshed usage and ag alias support ([5b8c0cc](https://github.com/suho-han/one-click-tools/commit/5b8c0cc57efb8da9a76c2c8c04eb331c8de1b9f4))
* **update:** use official Cursor CLI install flow ([3802989](https://github.com/suho-han/one-click-tools/commit/3802989cb3b8632056de9cc855c63cce3d118492))
* **usage:** migrate gemini provider to antigravity ([2588e42](https://github.com/suho-han/one-click-tools/commit/2588e4230225e1e21133abd48d1ff44533cba843))


### Bug Fixes

* **antigravity:** require official agy binary only ([2a58878](https://github.com/suho-han/one-click-tools/commit/2a5887892937dc1ff66501d0b89c39e3f8c3dfef))
* **schedule:** prefer current oct binary for scheduled tasks ([184d206](https://github.com/suho-han/one-click-tools/commit/184d206efe0b84bacbf7295d6bad2b08f0564583))
* **test:** harden smoke-matrix cross-platform regressions ([3fec3b0](https://github.com/suho-han/one-click-tools/commit/3fec3b0fe6b6b5aca0fc8723cfcb4306c3dbce1c))
* **update:** add manager support matrix for antigravity ([7b4f62d](https://github.com/suho-han/one-click-tools/commit/7b4f62ddaed4b75cc23da57ca69252f488f9741d))
* **update:** prefer provenance-first manager detection ([77bc794](https://github.com/suho-han/one-click-tools/commit/77bc794e083c546b9563cbb00c5db8e3e78724c0))
* **usage:** clarify cursor and opencode fallback states ([4d65243](https://github.com/suho-han/one-click-tools/commit/4d652434a776e8ac90c345d5f9cf4769d84355d5))


### Documentation

* add antigravity migration and session refresh plan ([6ae8e66](https://github.com/suho-han/one-click-tools/commit/6ae8e6678bb884795dd4a5dd4affcfd24c796e52))
* add package manager stability plan ([ab96ce1](https://github.com/suho-han/one-click-tools/commit/ab96ce187908765dff8e30c9cdff5e62c5e40528))
* canonicalize antigravity naming ([26b6d86](https://github.com/suho-han/one-click-tools/commit/26b6d86206bf3a2deee4f762b82c7be382e180ea))
* **plan:** add antigravity cleanup and usage quality plans ([32332d8](https://github.com/suho-han/one-click-tools/commit/32332d8282df75f7c50336bac3c714642f203de7))
* **plan:** expand scheduler e2e validation checklist ([1fc2835](https://github.com/suho-han/one-click-tools/commit/1fc28355590dd1e27c799068f55a218857f9b4fa))
* **usage:** finish antigravity naming cleanup ([327c409](https://github.com/suho-han/one-click-tools/commit/327c4091dba0593a337e7ff05e0983e403b53adf))

### [0.4.3](https://github.com/suho-han/one-click-tools/compare/v0.4.1...v0.4.3) (2026-05-12)


### Features

* **alert:** add interactive provider selector for provider threshold ([7510e7a](https://github.com/suho-han/one-click-tools/commit/7510e7a12408d91f2df893f20631aa33c93606a3))
* **alert:** add priority-based labeling for usage notifications ([7657ebb](https://github.com/suho-han/one-click-tools/commit/7657ebbfb7355028a7ea56e7f69af93f7109da3f))
* **alert:** show priority in test output and cleanup expired snoozes ([ecd383c](https://github.com/suho-han/one-click-tools/commit/ecd383cad3c9f562ba80645981df9d357f68b14a))
* **alert:** support direct provider/window threshold config keys ([eb23317](https://github.com/suho-han/one-click-tools/commit/eb23317050499d26f5daba0dd485073177de80d5))
* **cli:** order commands by usage frequency and group by function ([67b407f](https://github.com/suho-han/one-click-tools/commit/67b407f92ad17bf77338b1b5534882d8b6b3b368))
* **cli:** split agent-update and oct self-update commands ([51af0df](https://github.com/suho-han/one-click-tools/commit/51af0df924a7f69e71f46a7c0178efddb0cb574c))
* complete p1-p4 usage/update/schedule improvements ([d2224dc](https://github.com/suho-han/one-click-tools/commit/d2224dcc9b77cb27cad84b39cab5cca8944f0bf5))
* **cursor:** add cursor-agent update and usage support ([ff511e8](https://github.com/suho-han/one-click-tools/commit/ff511e83911cce70d9afe15802341a70156d5adc))
* **monitor-alert:** implement P6 detailed alerts and P7 always-on monitor ([2a1641f](https://github.com/suho-han/one-click-tools/commit/2a1641ff871efedddac17cc06f27304e3901fcf7))
* **p8:** enhance monitor output and add alert snooze rules ([5c538e2](https://github.com/suho-han/one-click-tools/commit/5c538e21c6ecce6d0bdc7c79eb6e85cb346d08a6))
* **ui:** add Cursor/OpenCode icons and hide icons on unsupported terminals ([f08a2bd](https://github.com/suho-han/one-click-tools/commit/f08a2bd11e42920ad5d2503215d3f6a4b1a64ea9))
* **usage:** improve Cursor usage retrieval via local auth API with fallback ([52d9cf9](https://github.com/suho-han/one-click-tools/commit/52d9cf93cc3ec0722d4fa52465e4cd704ba70d48))
* **usage:** improve dark-terminal readability for usage and monitor ([ae7d850](https://github.com/suho-han/one-click-tools/commit/ae7d8506b9c49e05cc937e9dc89944c91ec848d0))
* **usage:** optimize terminal layout and compact json output ([f357f56](https://github.com/suho-han/one-click-tools/commit/f357f560ad712b1ced63d1c15af6ace2ecda7011))


### Bug Fixes

* **monitor:** align columns correctly with ANSI-colored labels ([0955a38](https://github.com/suho-han/one-click-tools/commit/0955a384328affee9b793dd714cabc43fbcc5926))
* **update:** recover from npm install conflicts ([09286b9](https://github.com/suho-han/one-click-tools/commit/09286b997ccc2584c5509b1349316fa9163e062f))
* **usage:** respect enabled_tools when selecting providers ([5faee6c](https://github.com/suho-han/one-click-tools/commit/5faee6cb7e3832604b1ddf72f8b4702c7db94fc9))


### Refactors

* **update:** apply code review improvements ([a076913](https://github.com/suho-han/one-click-tools/commit/a0769132fa655bf6d097271cc168c4195e8c1d54))
* **usage:** centralize selected tool resolution ([fddcb08](https://github.com/suho-han/one-click-tools/commit/fddcb0847f6c9489c7972529975f4bec18662d0a))


### Documentation

* add p5 implementation plan ([ae53e8b](https://github.com/suho-han/one-click-tools/commit/ae53e8b150e63b25afa0477990c61168712f718c))
* **alert:** document priority labels and quiet-hours critical override ([658efa0](https://github.com/suho-han/one-click-tools/commit/658efa010109629ca59f34a93232e33bc8f914c1))
* **alert:** note priority field in alert test command output ([1cd051e](https://github.com/suho-han/one-click-tools/commit/1cd051ea17fe49d9d9c7f7fdedf5791b4dcae896))
* **alert:** update provider threshold usage and supported providers ([8e0b26c](https://github.com/suho-han/one-click-tools/commit/8e0b26c6c358026d98301489d8459b91b73ae098))
* **go:** declare minimum Go 1.22 and remove unsupported toolchain directive ([085c61f](https://github.com/suho-han/one-click-tools/commit/085c61f981f3b605a5585a9afb10b0683127a4bf))
* **icons:** update Cursor/OpenCode icon mapping notes ([3a66b3f](https://github.com/suho-han/one-click-tools/commit/3a66b3f2319ea0d7e69059f01e9e79d045b0243e))
* **plan:** add p5 alert priority and snooze implementation plan ([bf0a637](https://github.com/suho-han/one-click-tools/commit/bf0a637edadcce305c566beec08eeb1ac807050f))
* **plan:** add P8 monitor output and alert-rule enhancement plan ([6c82fcf](https://github.com/suho-han/one-click-tools/commit/6c82fcf86fbf8037644dd9548c5175531619c52d))
* **readme:** add easy usage guide for monitor and alert workflows ([a6e90e6](https://github.com/suho-han/one-click-tools/commit/a6e90e6feef42ffa30a0ec52536871cee70a7848))
* **readme:** reorganize localized README and CONTEXT docs ([c5c03fa](https://github.com/suho-han/one-click-tools/commit/c5c03fa094e55f8edb35a8af4b370a753d6bf01b))
* **test:** recommend GOTOOLCHAIN auto for local runs ([a4a7664](https://github.com/suho-han/one-click-tools/commit/a4a7664e07ed6c29707dc16ed06a5f3ea36eb045))
* **usage:** clarify enabled_tools filtering and agent_order output ([8b3ac2b](https://github.com/suho-han/one-click-tools/commit/8b3ac2b29ed92d881f89bbccab10f8fff8592e9f))
* **usage:** document Cursor usage sources and env vars ([0be90f0](https://github.com/suho-han/one-click-tools/commit/0be90f01763e61693da6d49e6f93a9f74e8f782e))

## 0.4.2 (2026-05-09)

### Bug Fixes
- recover from npm install conflicts during `oct update`

### Documentation
- reorganize localized README and `CONTEXT/` docs

## 0.4.0 (2026-05-03)

### Features
- Synchronized versioning with npm repository (re-basing from v0.3.7).
- Baseline update for production release.

## 0.3.7 (2026-04-30)

### Chore
- release: 0.3.7

## 0.3.6 (2026-04-28)

### Chore
- release: 0.3.6
- revert npm package name to one-click-tools

## 0.3.5 (2026-04-25)

### Features
- align agent-update icon layout with config
- improve interactive selection UX and summary output
- integrate @lobehub/icons metadata

## 0.3.4 (2026-04-20)

### Features
- add icons to agent-update and refine braille alignment
- implement high-density Braille icon renderer
- implement terminal image rendering for @lobehub/icons

## 0.3.1 (2026-04-10)

### Features
- complete v0.3.0 TODOs (Usage APIs, Package Manager detection, CI/CD, Tests)
- migrate to Go architecture (v0.3.0)

## 0.2.5 (2026-04-01)

### Features
- add config and schedule commands
- improve update UI and summary

## 0.2.2 (2026-03-25)

### Fixes
- fallback dotenv lookup to ~/.env for global oct
- resolve symlink for lib path when installed via npm global

## 0.2.0 (2026-03-15)

### Features
- copilot usage api rewrite
- support copilot billing usage query filters

## 0.1.1 (2026-03-05)

### Features
- initial release improvements
- add self-update command with beta channel

## 0.1.0 (2026-05-02)

### Features
- Initial reset release of one-click-tools (oct).
- Support for Claude, Gemini, Codex, and Copilot usage reporting.
- Automated update scheduling for macOS, Linux, and Windows.
- Interactive configuration system.
- Standardized authentication flow for all AI providers.
