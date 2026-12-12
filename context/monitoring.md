# Always-on Monitoring Guide

Updated: 2026-12-12

`oct monitor` refreshes provider usage continuously in a terminal view.
When stdout is piped or redirected, it prints one screen and exits.
Sorting and `--top` affect only the screen. Snapshots and history retain
the full set of collected providers.

## Basic usage

```bash
oct monitor
oct monitor --interval 5s
oct monitor --once
oct monitor --once --sort-by used --desc --top 5 --compact
```

## Key options

- `--interval`: refresh interval (default 30s)
- `--once`: run one cycle and exit
- `--sort-by used|5h|7d|1m`: sort key; any other value (or empty) keeps provider-name order, with provider name as the tiebreaker
- `--desc`: descending order
- `--top N`: show only top N
- `--compact`: compact output
- `--state-path`: snapshot output path

## Output and snapshots

- Columns: `provider`, `5h`, `7d`, `1m`, `sev`, `status` (+ `used`, `limit`, `message` in default mode)
- Default snapshot path: `~/.oct/state/usage-latest.json`
- Values are shown as remaining quota (`100-used`)

## Operational tips

Linux:
```bash
tmux new -s oct-monitor 'oct monitor --interval 10s'
```

Windows (PowerShell):
```powershell
oct monitor --interval 10s
```

## Related docs

- [usage.md](usage.md): one-shot usage collection command reference
- [usage_alerts.md](usage_alerts.md): threshold-based OS alerts instead of passive viewing
