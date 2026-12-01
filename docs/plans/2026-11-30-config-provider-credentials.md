# oct config: token provider registration + connection test

Date: 2026-11-30
Status: planned (implementation delegated)
Base: origin/dev (`chore(release): 0.1.11-beta.3`)

## Problem

`oct config` can only register a GitHub token for Copilot (TUI prompt writing `github_api_token`). Every other token-based provider (commandcode, kimi, zai, deepseek, openrouter, minimax, grok) has to be configured through the provider's own CLI or shell env vars, and there is no way to verify the credential works without running `oct usage` and reading the whole table.

## Decisions

1. oct owns an explicit key store inside its existing config file: `provider_api_keys.<provider>` in `~/.oct/config.yaml` (written through the existing atomic `writeConfig`, mode 0600).
2. Credential precedence per provider becomes: **oct config key → env var → provider-owned file/CLI**, matching the existing `github_api_token` (Copilot) chain where the oct config value wins.
3. `oct doctor credentials` and any list output show only a masked value (last 4 chars) and the source name; the full key is never printed, logged, or placed in error messages.
4. New command group `oct config credential` (`credentials` accepted as alias) with `list`, `set`, `remove`, `test`.
5. `test` performs the provider's real usage fetch with a 15s budget and reports `ok`/`fail` + latency + source + message. It never prints the key and never writes quota data to the usage history.
6. The interactive `oct config` flow offers the same register/replace + optional connection test for each enabled token provider, mirroring the existing Copilot prompt.

## Surface

```
oct config credential list [--json]
oct config credential set <provider> [--key <value> | --stdin]
oct config credential remove <provider>
oct config credential test <provider> [--json]
```

- `set` with no `--key`/`--stdin` on a TTY prompts with echo disabled (existing `promptSecret`).
- `--key` prints a warning that the value may land in shell history.
- Unknown or non-token provider → exit 2 with the list of supported providers.
- `copilot` writes the legacy `github_api_token` key so existing config keeps working.

## Credential chain

`CredentialSource{Kind: CredentialKindConfig, Location: "provider_api_keys.commandcode"}` is inserted between the env source and the file source in every token provider's `describe*Credential`, and the resolver returns it as `config:<provider>` when no env var is set.

## Tests

- precedence table test per provider resolver (env wins, then config, then file)
- masking helper (never leaks a full key, handles short keys)
- `set`/`remove` round-trip through a temporary config file, 0600 check
- `test` against a stubbed transport: ok, HTTP 401, timeout
- JSON output contains no secret material

## Out of scope

OAuth/device flows, keychain storage, provider file rewriting, menubar UI changes.
