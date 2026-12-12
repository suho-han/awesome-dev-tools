# Menubar Helper Operations Guide

This document records the operational workflow for building, installing, diagnosing, and remotely validating the macOS menubar helper (`OctMenubarApp`).

## Scope

Use this guide when you need to:
- build and install the Swift helper on a macOS development machine
- verify helper resolution priority for repo-local builds vs standalone `oct` binaries
- validate the helper flow over SSH on a remote macOS host

## Core commands

```bash
oct menubar doctor
oct menubar build-helper
oct menubar install-helper
oct menubar stop
oct menubar restart
```

What each command does:
- `doctor`: reports launch mode, resolved helper path, and helper project location
- `build-helper`: builds the Swift helper under `macos/OctMenubar`
- `install-helper`: installs the built helper into the user-local executable path
- `stop`: SIGTERMs every helper instance of the current track
- `restart`: stops this track's instances and starts a fresh one (through launchd
  when the daemon plist exists, so the pinned oct path is rewritten; otherwise via
  the detached helper launch). Never prompts.

`oct update` runs that restart automatically after a successful install, so a
terminal update no longer leaves the old helper running. It restarts only when a
menubar is running or the daemon is installed, and it never fails the update:
a restart error is a `warning:` on stderr. Skip it with `oct update --no-restart`
or `OCT_UPDATE_NO_MENUBAR_RESTART=1`. When the menubar itself launched the update
(`OCT_TELEMETRY_SOURCE=menubar`), the CLI stays out of the way and the helper's own
Restart/Later dialog handles it.

## Expected behavior

The status item title defaults to `oct`. To show compact remaining usage in
the menu bar instead, run:

```bash
oct config menubar-title-mode compact
```

Use `oct config menubar-title-mode oct` to restore the static title.

### 1. Before helper installation

Example `oct menubar doctor` result:
- `launch mode: swift-package`
- helper not found
- helper project detected at `macos/OctMenubar`

Meaning:
- the Swift helper has not been built/installed yet, but the command can run the Swift package source directly and open the new popover UI

If the Swift toolchain or helper project is unavailable, `launch mode: legacy-fallback` still uses the legacy NSMenu path.

### 2. Immediately after repo-local build

```bash
oct menubar build-helper
oct menubar doctor
```

Expected result:
- helper build succeeds
- build artifact example: `macos/OctMenubar/.build/debug/OctMenubarApp`
- `doctor` reports `launch mode: swift-helper`
- helper path resolves to the worktree build artifact

Meaning:
- during development, the repo-local build artifact should be preferred even before installation

### 3. After install

```bash
oct menubar install-helper
oct menubar doctor
```

Expected result:
- install path: `~/.local/bin/OctMenubarApp.app` (executable: `Contents/MacOS/OctMenubarApp`)
- binary type: `Mach-O 64-bit executable arm64` (for Apple Silicon)
- `doctor` reports `launch mode: swift-helper`

Meaning:
- the installed helper should allow menubar launch outside the development worktree

## Feedback endpoint and local verification

Settings → About → Project submits feedback only when **Send feedback** is clicked.
Release builds derive `/v1/feedback` from the stamped `OCT_ANALYTICS_ENDPOINT`
ending in `/v1/events`. Local builds have no compiled endpoint and display
“Feedback is unavailable in this build.”

Set `OCT_FEEDBACK_ENDPOINT` on the helper process to override the endpoint:

```bash
go run ./cmd/oct-analytics-server -db /tmp/oct-feedback-smoke.sqlite
# In another terminal, after building the helper:
OCT_FEEDBACK_ENDPOINT=http://127.0.0.1:8843/v1/feedback \
DO_NOT_TRACK=1 OCT_TELEMETRY_ENABLED=false \
macos/OctMenubar/.build/debug/OctMenubarApp
```

HTTPS is required except for numeric loopback HTTP (`127.0.0.1` or `::1`).
Credentials, query strings and fragments are rejected. An empty or invalid
override disables submission rather than falling back to the release server.
Analytics opt-out does not block explicit feedback.

Verify a submitted multiline message in the collector's SQLite `feedback`
table (`id`, `received_at`, `message`); command events and installation
observations should remain unchanged. `POST /v1/feedback` accepts JSON containing
only `message`, up to 4,000 UTF-8 bytes, and returns 202 after storage succeeds.
Feedback has a separate 120/minute quota and 90-day retention. There is no public
feedback read API. Failed submissions retain the editor text; retry is manual.
Drafts survive tab changes but are not saved to disk.

## Standalone binary validation

Check that a copied binary outside the repo still finds the installed helper.

```bash
cp ./oct /tmp/oct-standalone
/tmp/oct-standalone menubar doctor
```

Expected result:
- `launch mode: swift-helper`
- helper path resolves to `~/.local/bin/OctMenubarApp.app/Contents/MacOS/OctMenubarApp`

Meaning:
- standalone distributed binaries can still use the installed helper correctly

## Remote macOS validation procedure

Primary macOS work host:
- host: `100.73.225.85`
- user: `suhohan`

(`100.114.89.25` is the original remote-validation macmini; it is kept as an
archive/secondary validation host only.)

Example fresh workspace:
- `/tmp/oct-remote-validate`

Recommended sequence:
1. upload and unpack the current worktree into a remote temp directory
2. `go build -o oct .`
3. `./oct menubar doctor`
4. `./oct menubar build-helper`
5. `./oct menubar install-helper`
6. `./oct menubar doctor`
7. `/tmp/oct-standalone menubar doctor`

## Verified results on 2026-06-14

Confirmed on the remote macOS host:
- `build-helper` succeeded
- `install-helper` succeeded
- installed helper path: `/Users/suhohan/.local/bin/OctMenubarApp`
- installed helper type: `Mach-O 64-bit executable arm64`
- same-worktree `doctor` chose the build artifact as helper path
- standalone `doctor` chose the installed helper as helper path

This confirms both cases:
- dev-worktree-first resolution
- installed-helper fallback resolution

## Operational notes

### non-interactive SSH PATH

On the remote macOS host, plain non-interactive SSH may omit Homebrew bins from PATH.

Recommended bootstrap:

```bash
export PATH=/opt/homebrew/bin:$PATH
```

Without that bootstrap, remote automation may fail to find `oct`, `node`, or `npm`.

### build prerequisites

`build-helper` requires macOS plus a working Swift/Xcode toolchain.
You cannot validate helper builds on this Linux host.

## Troubleshooting order

1. `oct menubar doctor`
2. confirm `macos/OctMenubar` exists
3. `oct menubar build-helper`
4. confirm `~/.local/bin/OctMenubarApp.app/Contents/MacOS/OctMenubarApp` exists and is executable
5. rerun standalone `menubar doctor`
6. helper running but no status item (macOS 26+): check whether macOS lets it into the menu bar:
   `log show --last 5m --predicate 'process == "MenuBarAgent" AND eventMessage CONTAINS "isAllowed"'`.
   `isAllowed: false` means the item is gated by System Settings → Menu Bar → "Allow in Menu Bar".
   A bare (pre-bundle) helper executable has no identity of its own, so macOS files its item under
   the app that launched it (e.g. an IDE terminal) and inherits that app's setting. Reinstall
   (`oct update`, `oct menubar install-helper`, or `install.sh`) to get `OctMenubarApp.app`, which
   gets its own entry; see `cmd/menubar_bundle.go`.

## Related docs

- `README.md` (repo root): user-facing quick start and command overview
- `remote_macos_validation_status_2026-06.md`: detailed remote validation record (archived 2026-06 doc)
- `context/local_test.md`: general local build/test guide
- `context/macbook_air_smoke_test.md`: quick smoke-test flow for the primary macOS host
