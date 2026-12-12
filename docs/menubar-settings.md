# Menubar Settings

Detailed behavior of the macOS menubar helper's Settings window. The README
covers the overview; this page keeps the per-tab details.

## Tabs and saving

| Tab | Contents |
| --- | --- |
| Providers | tool selection, execution order, installed versions, agent-update schedule |
| Display | provider accent colors, menu bar title mode |
| Alerts | global usage alert rules |
| Automation | session refresh schedule; General: launch at login, share usage analytics |
| About | app version, update checks, project links |

Edits persist when switching tabs and are saved with the pinned **Save changes**
button. There is no Terminal command-launching Tools tab; run those commands
directly with the `oct` CLI.

## Loading and feedback

While the initial configuration loads, a progress indicator appears in the
center of the Settings window. After loading, the success message fades out
after five seconds; errors remain visible.

## Alerts

Alerts exposes only safe global settings. Use `oct alert config ...` and
`oct alert snooze ...` for provider-specific thresholds or snooze controls.

Alert threshold sliders select 5% steps from 5% through 95%, then 99%. Select
"Use the same threshold for 5h, 7d, and 1m" to apply one Alert threshold to all
three windows; deselect it to edit only the three window-specific sliders. The
checkbox choice persists across launches, but resets if an external
configuration introduces divergent window values.

## About and updates

About shows the running menubar app version and links to the GitHub repository
and sponsorship page. "Automatically check for updates" checks the same release
channel as the CLI (stable or beta) every five minutes. With "Automatically
install updates" off, use the update button to install an available release.
