package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

// accountEntriesForConfig converts account entries back into the documented
// provider-keyed accounts shape for viper to persist. The reserved token-kind
// fields round-trip too (only when set, to keep hand-maintained config files
// free of empty keys) — dropping them here would silently erase key/env
// entries on every account management command.
func accountEntriesForConfig(entries []usage.AccountEntry) map[string][]map[string]string {
	out := make(map[string][]map[string]string)
	for _, e := range entries {
		entry := map[string]string{"name": e.Name, "home": e.Home}
		if e.Key != "" {
			entry["key"] = e.Key
		}
		if e.Env != "" {
			entry["env"] = e.Env
		}
		out[e.Provider] = append(out[e.Provider], entry)
	}
	return out
}

// upsertAccount validates and writes one account entry into the in-memory
// config; the caller persists it via writeConfig. replaced reports whether an
// entry with the same provider and name already existed and was updated.
func upsertAccount(provider, name, home string) (bool, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if !usage.ProviderSupportsAccounts(provider) {
		return false, fmt.Errorf("provider %s does not support multiple accounts (supported: codex, kimi, qwen, grok)", provider)
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if err := usage.ValidateAccountAlias(name); err != nil {
		return false, err
	}
	home = strings.TrimSpace(home)
	if home == "" {
		return false, fmt.Errorf("home directory path must not be empty")
	}
	entries := usage.AccountConfigEntries()
	for i, entry := range entries {
		if entry.Provider == provider && entry.Name == name {
			entries[i].Home = home
			viper.Set("accounts", accountEntriesForConfig(entries))
			return true, nil
		}
	}
	entries = append(entries, usage.AccountEntry{Provider: provider, Name: name, Home: home})
	viper.Set("accounts", accountEntriesForConfig(entries))
	return false, nil
}

// runInteractiveLogin launches `codex login` with CODEX_HOME pointed at the
// account home, handing the terminal over so the browser OAuth flow works
// normally. Package-level var so tests can stub the spawn.
var runInteractiveLogin = func(home string, deviceAuth bool) error {
	bin, err := exec.LookPath("codex")
	if err != nil {
		return err
	}
	args := []string{"login"}
	if deviceAuth {
		args = append(args, "--device-auth")
	}
	login := exec.Command(bin, args...)
	login.Env = append(os.Environ(), "CODEX_HOME="+home)
	login.Stdin = os.Stdin
	login.Stdout = os.Stdout
	login.Stderr = os.Stderr
	return login.Run()
}

// runReconnectCodexAccountFlow re-runs `codex login` for one registered
// account, refreshing its saved tokens in place.
func runReconnectCodexAccountFlow(cmd *cobra.Command, alias, home string) error {
	out := cmd.OutOrStdout()
	label := usage.AccountProviderName("codex", alias)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("create account home: %w", err)
	}
	cmdLine := codexLoginCommand(configDeviceAuth)
	fmt.Fprintf(out, "Running '%s' for %s — %s...\n", cmdLine, label, codexLoginInstruction(configDeviceAuth))
	if err := runInteractiveLogin(home, configDeviceAuth); err != nil {
		fmt.Fprintf(out, "Login did not complete (%v).\nRetry later with: CODEX_HOME=%s %s\n", err, home, cmdLine)
		return nil
	}
	if _, err := os.Stat(filepath.Join(home, "auth.json")); err == nil {
		fmt.Fprintf(out, "✓ Reconnected %s.\n", label)
	} else {
		fmt.Fprintf(out, "Login finished, but %s was not found.\n", filepath.Join(home, "auth.json"))
	}
	return nil
}

// runDisconnectCodexAccountFlow removes one account's config entry after a
// confirmation. The home directory with its saved credentials stays on disk.
func runDisconnectCodexAccountFlow(cmd *cobra.Command, alias string) error {
	out := cmd.OutOrStdout()
	label := usage.AccountProviderName("codex", alias)
	confirm, err := promptYesNo(fmt.Sprintf("Disconnect %s? (config entry only; saved credentials stay on disk)", label), false)
	if err != nil {
		return err
	}
	if !confirm {
		fmt.Fprintln(out, "Cancelled.")
		return nil
	}
	entries := usage.AccountConfigEntries()
	kept := make([]usage.AccountEntry, 0, len(entries))
	removed := false
	for _, entry := range entries {
		if entry.Provider == "codex" && entry.Name == alias {
			removed = true
			continue
		}
		kept = append(kept, entry)
	}
	if !removed {
		// Matching configAccountRemoveCmd: an unregistered target is a no-op
		// to report, not a success — rewriting the config would only churn.
		fmt.Fprintf(out, "No codex account named %s is registered — nothing to disconnect.\n", label)
		return nil
	}
	viper.Set("accounts", accountEntriesForConfig(kept))
	if err := writeConfig(); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	fmt.Fprintf(out, "Account %s disconnected. To remove its credentials too, delete the home directory shown in 'oct config account list'.\n", label)
	return nil
}

var nonAlnumPattern = regexp.MustCompile(`[^a-z0-9]`)

// maskEmailPrefix turns an email prefix into a privacy-safe account alias:
// "hansuho36" -> "han***o36" (7+ chars keep first/last 3, 4-6 keep
// first/last 1, shorter is fully masked). Non-alphanumerics are stripped
// before masking so dots and plus tags never leak into the result.
func maskEmailPrefix(prefix string) string {
	p := strings.ToLower(strings.TrimSpace(prefix))
	p = nonAlnumPattern.ReplaceAllString(p, "")
	r := []rune(p)
	switch {
	case len(r) >= 7:
		return string(r[:3]) + "***" + string(r[len(r)-3:])
	case len(r) >= 4:
		return string(r[:1]) + "***" + string(r[len(r)-1:])
	default:
		return "***"
	}
}

// sanitizeHomeSegment makes a path segment out of an email prefix: lowercase,
// only [a-z0-9._-], no glob characters ('*') and no leading/trailing noise.
func sanitizeHomeSegment(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		out = "account"
	}
	return out
}

// runAddCodexAccountFlow runs the picker's "Add codex account…" action with
// no typing: list the registered accounts, launch `codex login` in a fresh
// temporary home (pre-created — the CLI refuses CODEX_HOME paths that do not
// exist), then read the account email from the login JWT and register the
// account under the masked prefix (hansuho36@gmail.com -> codex:han***o36).
// The user only completes the browser login.
func runAddCodexAccountFlow(cmd *cobra.Command) error {
	out := cmd.OutOrStdout()

	fmt.Fprintln(out, "Codex accounts:")
	accounts := usage.AccountsForProvider("codex")
	if len(accounts) == 0 {
		fmt.Fprintln(out, "  (none registered yet)")
	}
	for _, account := range accounts {
		state := ""
		if _, err := os.Stat(account.Home); err != nil {
			state = " (missing)"
		}
		fmt.Fprintf(out, "  %s -> %s%s\n", usage.AccountProviderName(account.Provider, account.Name), account.Home, state)
	}

	userHome, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	// The temporary home lives under $HOME so the post-login rename onto the
	// final ~/.codex-<name> stays on one filesystem. Pre-creating it also
	// fixes `codex login` refusing CODEX_HOME paths that do not exist.
	tmpHome, err := os.MkdirTemp(userHome, ".codex-tmp-login-")
	if err != nil {
		return fmt.Errorf("create temporary codex home: %w", err)
	}
	// tmpHome holds a live OAuth token once `codex login` completes, so every
	// return before the final rename must remove it. The flag spares the
	// directory once it has become the registered home — either renamed to
	// its final path or kept at the temporary path when the rename failed.
	removeTmpHome := true
	defer func() {
		if removeTmpHome {
			os.RemoveAll(tmpHome)
		}
	}()

	deviceAuth := configDeviceAuth
	if !deviceAuth {
		deviceAuth, err = promptCodexLoginMethod(cmd.OutOrStdout())
		if err != nil {
			return err
		}
	}
	cmdLine := codexLoginCommand(deviceAuth)
	fmt.Fprintf(out, "Running '%s' — %s...\n", cmdLine, codexLoginInstruction(deviceAuth))
	if err := runInteractiveLogin(tmpHome, deviceAuth); err != nil {
		fmt.Fprintf(out, "Login did not complete (%v) while running '%s'.\nRetry from the picker, or run: oct config account add codex <name> <dir>\n", err, cmdLine)
		return nil
	}

	email := usage.CodexLoginEmail(tmpHome)
	alias, home := "", ""
	if email != "" {
		prefix, _, _ := strings.Cut(email, "@")
		alias = maskEmailPrefix(prefix)
		home = filepath.Join(userHome, ".codex-"+sanitizeHomeSegment(prefix))
		fmt.Fprintf(out, "✓ Logged in as %s\n", email)
	} else {
		// Token without an email claim: fall back to asking for a name.
		alias, err = promptToken("Account email unavailable; enter an account name (empty = cancel): ")
		if err != nil {
			return err
		}
		alias = strings.ToLower(strings.TrimSpace(alias))
		if alias == "" {
			fmt.Fprintln(out, "No account name entered; cancelled.")
			return nil
		}
		home = filepath.Join(userHome, ".codex-"+sanitizeHomeSegment(alias))
	}

	// Logging into an account that is already registered is a no-op.
	for _, account := range accounts {
		if account.Name == alias {
			fmt.Fprintf(out, "%s is already registered — nothing to add.\n", usage.AccountProviderName("codex", alias))
			return nil
		}
	}

	if home != tmpHome {
		if err := os.Rename(tmpHome, home); err != nil {
			home = tmpHome // keep the temporary path rather than failing
		}
	}
	removeTmpHome = false
	if _, err := upsertAccount("codex", alias, home); err != nil {
		return err
	}
	if err := writeConfig(); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	fmt.Fprintf(out, "Registered %s (home: %s). Run 'oct usage' to see its row.\n", usage.AccountProviderName("codex", alias), home)
	return nil
}

// persistAccount upserts one account, writes the config, and prints the
// result including a hint when the home directory does not exist yet.
func persistAccount(cmd *cobra.Command, provider, name, home string) error {
	replaced, err := upsertAccount(provider, name, home)
	if err != nil {
		return err
	}
	if err := writeConfig(); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	label := usage.AccountProviderName(provider, name)
	resolved := usage.ResolveAccountHomePath(home)
	if _, err := os.Stat(resolved); err != nil {
		fmt.Fprintf(cmd.OutOrStdout(), "note: %s does not exist yet; log this account in there (e.g. CODEX_HOME=%s %s)\n", resolved, resolved, codexLoginCommand(configDeviceAuth))
	}
	if replaced {
		fmt.Fprintf(cmd.OutOrStdout(), "Account %s updated (home: %s).\n", label, resolved)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "Account %s added (home: %s). Run 'oct usage' to see its row.\n", label, resolved)
	}
	return nil
}

var configAccountCmd = &cobra.Command{
	Use:     "account",
	Aliases: []string{"accounts"},
	Short:   "Manage extra usage accounts (codex, kimi, qwen, grok)",
}

var configAccountAddCmd = &cobra.Command{
	Use:   "add <provider> <name> [home-dir]",
	Short: "Register an extra usage account (own credential directory)",
	Long: `Register an extra usage account for 'oct usage'.

Supported providers: codex, kimi, qwen, grok. Each account reads its own
credential directory instead of the default one, the same way the default
row reads ~/.codex, ~/.kimi-code, ~/.qwen, or ~/.grok.

With two arguments the home directory is derived as ~/.<provider>-<name>
(e.g. 'oct config account add codex han' -> ~/.codex-han); pass an explicit
path as the third argument to override.

The account gets its own usage row (<provider>:<name>) right below the
default provider row in 'oct usage' and every statusline/menubar surface.

Example:
  CODEX_HOME=~/.codex-work codex login
  oct config account add codex work ~/.codex-work`,
	Args: cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		provider := strings.ToLower(strings.TrimSpace(args[0]))
		name := strings.ToLower(strings.TrimSpace(args[1]))
		home := ""
		if len(args) == 3 {
			home = strings.TrimSpace(args[2])
		}
		if home == "" {
			home = fmt.Sprintf("~/.%s-%s", provider, sanitizeHomeSegment(name))
		}
		return persistAccount(cmd, provider, name, home)
	},
}

var configAccountRemoveCmd = &cobra.Command{
	Use:   "remove <provider> <name>",
	Short: "Unregister an extra usage account",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		provider := strings.ToLower(strings.TrimSpace(args[0]))
		name := strings.ToLower(strings.TrimSpace(args[1]))
		entries := usage.AccountConfigEntries()
		kept := make([]usage.AccountEntry, 0, len(entries))
		removed := false
		for _, entry := range entries {
			if entry.Provider == provider && entry.Name == name {
				removed = true
				continue
			}
			kept = append(kept, entry)
		}
		if !removed {
			return fmt.Errorf("no %s account named %s (see 'oct config account list')", provider, name)
		}
		viper.Set("accounts", accountEntriesForConfig(kept))
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Account %s removed.\n", usage.AccountProviderName(provider, name))
		return nil
	},
}

var configAccountListCmd = &cobra.Command{
	Use:   "list",
	Short: "List registered extra usage accounts",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		entries := usage.AccountConfigEntries()
		if len(entries) == 0 {
			fmt.Fprintln(out, "No extra usage accounts configured.")
			fmt.Fprintln(out, "Add one with: oct config account add <provider> <name> <home-dir>")
			fmt.Fprintln(out, "Supported providers: codex, kimi, qwen, grok")
			return nil
		}
		for _, entry := range entries {
			resolved := usage.ResolveAccountHomePath(entry.Home)
			state := ""
			if _, err := os.Stat(resolved); err != nil {
				state = " (missing)"
			}
			fmt.Fprintf(out, "%s -> %s%s\n", usage.AccountProviderName(entry.Provider, entry.Name), resolved, state)
		}
		return nil
	},
}
