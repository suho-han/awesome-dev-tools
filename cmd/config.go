package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
	"golang.org/x/term"
)

func writeConfig() error {
	configPath := viper.ConfigFileUsed()
	if configPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		configPath = filepath.Join(home, ".oct", "config.yaml")
	}

	return writeViperConfigAtomic(configPath)
}

// writeViperConfigAtomic serializes viper's config to a temp file in the
// target directory and renames it into place. The config holds API tokens,
// so the temp file is created owner-only instead of relying on a post-write
// chmod, and the rename keeps a crash from leaving a truncated config.yaml.
func writeViperConfigAtomic(configPath string) error {
	return writeViperConfigAtomicFrom(configPath, viper.GetViper())
}

func writeViperConfigAtomicFrom(configPath string, settings *viper.Viper) error {
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		return err
	}
	// Tighten oct's own directory without changing an arbitrary parent chosen
	// via --config (for example /tmp or an existing shared directory).
	if filepath.Base(filepath.Dir(configPath)) == ".oct" {
		if err := os.Chmod(filepath.Dir(configPath), 0o700); err != nil {
			return err
		}
	}
	// Viper picks the config format from the file extension, so the temp
	// file must carry the same extension as the target.
	ext := filepath.Ext(configPath)
	if ext == "" {
		ext = ".yaml"
	}
	tmp, err := os.CreateTemp(filepath.Dir(configPath), filepath.Base(configPath)+".tmp-*"+ext)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := settings.WriteConfigAs(tmpName); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpName, configPath)
}

// splitConfigEntries splits comma-joined config list values (enabled_tools,
// agent_order, ...) into trimmed, non-empty parts. GetStringSlice keeps
// comma-joined entries intact, so every consumer splits them the same way;
// empty parts ("a,,b", trailing comma) are tolerated everywhere.
func splitConfigEntries(values []string) []string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

func runInteractiveConfig(ctx context.Context, out io.Writer) ([]string, []string, bool, *pendingAccountAction, error) {
	enabledTools := viper.GetStringSlice("enabled_tools")
	agentOrder := viper.GetStringSlice("agent_order")
	model := newConfigModel(enabledTools, agentOrder)
	return runConfigPicker(ctx, out, model, runConfigProgram)
}

var runConfigProgram = func(model configModel) (configModel, error) {
	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return model, err
	}
	m, ok := finalModel.(configModel)
	if !ok {
		return model, fmt.Errorf("unexpected model type")
	}
	return m, nil
}

func runConfigPicker(ctx context.Context, out io.Writer, model configModel, run func(configModel) (configModel, error)) ([]string, []string, bool, *pendingAccountAction, error) {
	var m configModel
	for {
		var err error
		m, err = run(model)
		if err != nil {
			return nil, nil, false, nil, err
		}
		if m.cancelled || m.credentialAction == nil {
			break
		}
		action := *m.credentialAction
		result, err := runPickerCredentialAction(ctx, out, action)
		if err != nil {
			return nil, nil, false, nil, err
		}
		if action.kind == "test" {
			if m.credentialTest == nil {
				m.credentialTest = make(map[string]usage.CredentialTestResult)
			}
			m.credentialTest[action.provider] = result
			m.lastCredentialTest = &result
		} else {
			delete(m.credentialTest, action.provider)
		}
		m.credentialResult = newCredentialActionResult(action, result)
		m.applyWindowSize(m.viewHeight)
		m.done = false
		m.credentialAction = nil
		m.syncCredentialsSection(action.provider)
		model = m
	}
	if m.cancelled {
		return nil, nil, true, nil, nil
	}
	if m.accountAction != nil {
		return nil, nil, false, m.accountAction, nil
	}
	var selected []string
	var order []string
	for _, it := range m.items {
		if isControlItem(it) {
			continue
		}
		if it.check {
			selected = append(selected, it.tool.BinaryName)
		}
		order = append(order, it.tool.BinaryName)
	}
	return selected, order, false, nil, nil
}

// configPromptReader is shared across the multi-prompt config flow. A fresh
// bufio.Reader per prompt would buffer (and silently swallow) input meant for
// the following prompts in the same run.
var configPromptReader *bufio.Reader

func promptReader() *bufio.Reader {
	if configPromptReader == nil {
		configPromptReader = bufio.NewReader(os.Stdin)
	}
	return configPromptReader
}

// readPromptLine returns the next line of input. io.EOF counts as an empty
// line (non-interactive runs); any other read error is surfaced.
func readPromptLine() (string, error) {
	text, err := promptReader().ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("reading input: %w", err)
	}
	return strings.TrimSpace(text), nil
}

func promptToken(prompt string) (string, error) {
	fmt.Print(prompt)
	return readPromptLine()
}

// promptSecret reads a token without echoing it on a terminal, keeping the
// value out of shell scrollback and shared terminal logs. Piped or otherwise
// non-terminal stdin cannot disable echo and falls back to a plain read.
func promptSecret(prompt string) (string, error) {
	fmt.Print(prompt)
	if term.IsTerminal(int(os.Stdin.Fd())) {
		value, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(value)), nil
	}
	return readPromptLine()
}

func promptYesNo(prompt string, defaultYes bool) (bool, error) {
	// Match oct's other confirm prompts (oct update, agent installs): the
	// default choice is the uppercase letter.
	options := "[y/N]"
	if defaultYes {
		options = "[Y/n]"
	}
	fmt.Printf("%s %s: ", prompt, options)
	text, err := readPromptLine()
	if err != nil {
		return false, err
	}
	text = strings.ToLower(text)
	if text == "" {
		return defaultYes, nil
	}
	return text == "y" || text == "yes", nil
}

// configDeviceAuth forces `codex login --device-auth` and skips the login
// method prompt in the codex account flows.
var configDeviceAuth bool

func codexLoginCommand(deviceAuth bool) string {
	if deviceAuth {
		return "codex login --device-auth"
	}
	return "codex login"
}

// codexLoginInstruction is the trailing user instruction for the chosen method.
func codexLoginInstruction(deviceAuth bool) string {
	if deviceAuth {
		return "enter the code it prints on another device"
	}
	return "complete it in the browser"
}

// promptCodexLoginMethod asks how to log in; empty/EOF input means browser.
func promptCodexLoginMethod(out io.Writer) (bool, error) {
	fmt.Fprintln(out, "Codex login method:")
	fmt.Fprintln(out, "  1) Browser login (default)")
	fmt.Fprintln(out, "  2) Device auth (enter a code on another device)")
	fmt.Fprint(out, "Choose [1/2]: ")
	text, err := readPromptLine()
	if err != nil {
		return false, err
	}
	return text == "2", nil
}

func setupTokens(tools []string) error {
	fmt.Println("\n--- Provider Setup ---")
	var needsClaudeAuth, needsGeminiAuth bool

	for _, tool := range tools {
		switch update.NormalizeToolName(tool) {
		case "claude":
			needsClaudeAuth = true
			fmt.Println("✓ Claude Code: OAuth API with 'claude --print /usage' fallback")
		case "commandcode":
			fmt.Println("✓ Command Code: Remote billing API (run 'commandcode login' or set COMMAND_CODE_API_KEY)")
		case "agy":
			needsGeminiAuth = true
			fmt.Println("✓ Antigravity CLI: Quota parsed from 'agy usage' (agy 1.5.22+, never opens a sign-in)")
		case "opencode":
			fmt.Println("✓ OpenCode: Local session logs (~/.opencode/sessions or ~/.config/opencode/sessions)")
		case "codex":
			fmt.Println("✓ OpenAI Codex: Local session logs (~/.codex/sessions)")
		case "cursor-agent":
			fmt.Println("✓ Cursor CLI: Official CLI install, with local workspace storage fallback for usage")
		case "copilot":
			fmt.Println("✓ GitHub Copilot: GitHub quota and billing API")
		}
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		setupProviderCredentials(tools)
	}

	if needsClaudeAuth || needsGeminiAuth {
		fmt.Println("\n--- Authentication Reminders ---")
		if needsClaudeAuth {
			fmt.Println("Claude Code: Run 'claude auth login' to authenticate the Claude CLI.")
		}
		if needsGeminiAuth {
			fmt.Println("Antigravity CLI: Run 'agy' once to authenticate the CLI; oct parses 'agy usage' (agy 1.5.22+).")
		}
	}
	return nil
}

func toolDisplayName(binaryName string) string {
	for _, t := range update.Tools {
		if t.MatchesName(binaryName) {
			return t.Colorize(t.Name)
		}
	}
	return binaryName
}

func printConfigSummary(enabledTools []string) {
	const innerWidth = 55
	fmt.Println()
	printSummaryBorder(innerWidth)
	if len(enabledTools) == 0 {
		printSummaryContent("providers: (none selected)")
	} else {
		colored := make([]string, 0, len(enabledTools))
		for _, tool := range enabledTools {
			colored = append(colored, toolDisplayName(tool))
		}
		printSummaryContent("providers: " + strings.Join(colored, ", "))
	}
	printSummaryBorder(innerWidth)
}

func printSummaryBorder(innerWidth int) {
	fmt.Printf("--||%s||--\n", strings.Repeat("=", innerWidth+2))
}

// appendStandaloneEntries appends the standalone usage-provider names found in
// raw (comma-separated entries allowed) to dst, skipping names already present.
func appendStandaloneEntries(dst, raw []string) []string {
	for _, part := range splitConfigEntries(raw) {
		{
			p, ok := usage.LookupStandalone(part)
			if !ok {
				continue
			}
			dup := false
			for _, existing := range dst {
				if strings.EqualFold(existing, p.Name) {
					dup = true
					break
				}
			}
			if !dup {
				dst = append(dst, p.Name)
			}
		}
	}
	return dst
}

// mergeStandaloneIntoOrder keeps standalone usage providers at their original
// positions in agent_order across an interactive save: the picker only lists
// installable tools, so a plain overwrite would push standalone rows to the
// end and change usage/monitor/menubar ordering. Tool entries the user
// deselected are dropped; newly selected tools are appended after the
// carried-over order.
func mergeStandaloneIntoOrder(newOrder, oldOrder []string) []string {
	if len(oldOrder) == 0 {
		return newOrder
	}
	selected := make(map[string]bool, len(newOrder))
	for _, name := range newOrder {
		selected[update.NormalizeToolName(name)] = true
	}
	merged := make([]string, 0, len(newOrder)+len(oldOrder))
	seen := make(map[string]bool, len(newOrder)+len(oldOrder))
	appendName := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			merged = append(merged, name)
		}
	}
	for _, part := range splitConfigEntries(oldOrder) {
		{
			if p, ok := usage.LookupStandalone(part); ok {
				appendName(p.Name)
				continue
			}
			normalized := update.NormalizeToolName(part)
			if selected[normalized] {
				appendName(normalized)
			}
		}
	}
	for _, name := range newOrder {
		appendName(update.NormalizeToolName(name))
	}
	return merged
}

func printSummaryContent(content string) {
	fmt.Printf("  %s\n", content)
}

var configCmd = &cobra.Command{
	Use:     "config",
	GroupID: "manage",
	Short:   "⚙️ Manage configuration (interactive selection if no sub-command)",
	RunE: func(cmd *cobra.Command, args []string) error {
		newEnabledTools, newOrder, cancelled, action, err := runInteractiveConfig(cmd.Context(), cmd.OutOrStdout())
		if err != nil {
			return fmt.Errorf("configuration prompt failed: %w", err)
		}
		if cancelled {
			fmt.Fprintln(cmd.OutOrStdout(), "Configuration cancelled.")
			return nil
		}
		if action != nil {
			// The picker was left via an account row; run that account action
			// only, leaving the tool selection untouched.
			switch action.kind {
			case "reconnect":
				return runReconnectCodexAccountFlow(cmd, action.alias, action.home)
			case "disconnect":
				return runDisconnectCodexAccountFlow(cmd, action.alias)
			default:
				return runAddCodexAccountFlow(cmd)
			}
		}
		// The interactive picker only lists installable tools; keep any
		// standalone usage providers the user enabled by name or in agent_order.
		oldOrder := viper.GetStringSlice("agent_order")
		newEnabledTools = appendStandaloneEntries(newEnabledTools, viper.GetStringSlice("enabled_tools"))
		newEnabledTools = appendStandaloneEntries(newEnabledTools, oldOrder)
		newOrder = mergeStandaloneIntoOrder(newOrder, oldOrder)
		viper.Set("enabled_tools", newEnabledTools)
		viper.Set("agent_order", newOrder)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated successfully.")
		if len(newEnabledTools) > 0 {
			if err := setupTokens(newEnabledTools); err != nil {
				return err
			}
		}
		printConfigSummary(newEnabledTools)
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set",
	Short: "Set configuration value",
}

var configSetToolsCmd = &cobra.Command{
	Use:   "tools <tool1,tool2,...>",
	Short: "Set enabled tools",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// splitConfigEntries tolerates empty parts ("a,,b", trailing comma)
		// like every other enabled_tools consumer.
		tools := splitConfigEntries([]string{args[0]})
		var validTools []string
		for _, tool := range tools {
			found := false
			for _, t := range update.Tools {
				if t.MatchesName(tool) {
					validTools = append(validTools, t.BinaryName)
					found = true
					break
				}
			}
			if !found {
				// Standalone usage providers have no update.Tool entry but are
				// valid enabled_tools values (usage-only rows).
				if p, ok := usage.LookupStandalone(tool); ok {
					validTools = append(validTools, p.Name)
					found = true
				}
			}
			if !found {
				return fmt.Errorf("unknown tool: %s", tool)
			}
		}
		if len(validTools) == 0 {
			// An all-empty argument must not silently write enabled_tools:[],
			// which means "every installable tool enabled".
			return fmt.Errorf("no tool provided (enabled_tools must include at least one provider)")
		}

		viper.Set("enabled_tools", validTools)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated.")
		return nil
	},
}

var configSetMenubarTitleModeCmd = &cobra.Command{
	Use:   "menubar-title-mode <oct|compact>",
	Short: "Set menubar title display mode",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mode := strings.ToLower(strings.TrimSpace(args[0]))
		if mode != "oct" && mode != "compact" {
			return fmt.Errorf("invalid menubar title mode %q: use oct or compact", mode)
		}
		viper.Set("menubar_title_mode", mode)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Menubar title mode set to %s.\n", mode)
		return nil
	},
}

var configSetTelemetryEnabledCmd = &cobra.Command{
	Use:   "telemetry-enabled <true|false>",
	Short: "Enable or disable usage analytics",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "true" && args[0] != "false" {
			return fmt.Errorf("invalid telemetry-enabled value: use true or false")
		}
		viper.Set("telemetry_enabled", args[0] == "true")
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated.")
		return nil
	},
}

var configResetCmd = &cobra.Command{
	Use:   "reset",
	Short: "Reset configuration to defaults",
	RunE: func(cmd *cobra.Command, args []string) error {
		viper.Set("enabled_tools", []string{})
		viper.Set("menubar_title_mode", "oct")
		viper.Set("session_refresh_enabled", false)
		viper.Set("session_refresh_interval", "daily")
		viper.Set("session_refresh_hour", 9)
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config reset to defaults.")
		return nil
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "Show current configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		if configListJSON {
			snapshot, err := buildConfigSnapshot(configPathForDisplay())
			if err != nil {
				return err
			}
			if configListProbeVersions {
				attachToolVersions(cmd.Context(), &snapshot)
			}
			encoder := json.NewEncoder(out)
			encoder.SetIndent("", "  ")
			return encoder.Encode(snapshot)
		}
		fmt.Fprintln(out, "=== one-click-tools config ===")
		fmt.Fprintf(out, "Config file: %s\n\n", viper.ConfigFileUsed())

		enabledTools := viper.GetStringSlice("enabled_tools")
		titleMode := normalizedMenubarTitleMode(viper.GetString("menubar_title_mode"))
		fmt.Fprintf(out, "Menubar title mode: %s\n", titleMode)
		fmt.Fprintf(out, "Usage analytics enabled: %t\n", viper.GetBool("telemetry_enabled"))
		fmt.Fprintf(out, "Session refresh enabled: %v\n", viper.GetBool("session_refresh_enabled"))
		fmt.Fprintf(out, "Session refresh interval: %s\n", viper.GetString("session_refresh_interval"))
		fmt.Fprintf(out, "Session refresh hour: %d\n\n", viper.GetInt("session_refresh_hour"))
		fmt.Fprintln(out, "Enabled tools (agent-update):")

		for _, t := range update.Tools {
			enabled := false
			if len(enabledTools) == 0 {
				enabled = true
			} else {
				// Comma-joined entries are legal config values; split them
				// like usage does so this report matches actual fetching.
				for _, part := range splitConfigEntries(enabledTools) {
					if strings.EqualFold(part, t.BinaryName) {
						enabled = true
						break
					}
				}
			}

			if enabled {
				fmt.Fprintf(out, "  ✓ %s\n", t.Colorize(t.Name))
			} else {
				fmt.Fprintf(out, "  ✗ %s\n", t.Colorize(t.Name))
			}
		}

		// Standalone usage providers ride in enabled_tools but are not
		// agent-update targets; report them so this text view covers every
		// provider the JSON snapshot (and the menubar) shows.
		fmt.Fprintln(out, "\nStandalone usage providers (usage-only):")
		shownStandalone := map[string]bool{}
		foundStandalone := false
		for _, part := range splitConfigEntries(enabledTools) {
			{
				p, ok := usage.LookupStandalone(part)
				if !ok || shownStandalone[p.Name] {
					continue
				}
				shownStandalone[p.Name] = true
				foundStandalone = true
				fmt.Fprintf(out, "  ✓ %s\n", p.Name)
			}
		}
		if !foundStandalone {
			fmt.Fprintln(out, "  (none)")
		}
		return nil
	},
}

var configListProbeVersions bool

// attachToolVersions fills each installable tool's installed version by
// running the same manager-resolution probe agent-update uses (ExplainPlans).
// Best-effort: individual probe failures leave the version empty (the
// menubar hides the label), and the whole pass is time-bounded so a wedged
// probe cannot hang a settings load.
func attachToolVersions(ctx context.Context, snapshot *configSnapshot) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var tools []update.Tool
	for _, status := range snapshot.Tools {
		if tool, ok := canonicalConfigTool(status.BinaryName); ok {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		return
	}
	versions := make(map[string]string, len(tools))
	for _, plan := range update.ExplainPlans(ctx, tools) {
		versions[plan.Tool.BinaryName] = displayVersion(plan.VersionBefore)
	}
	for i := range snapshot.Tools {
		if version, ok := versions[snapshot.Tools[i].BinaryName]; ok {
			snapshot.Tools[i].Version = version
		}
	}
}

// displayVersion cleans a tool's raw --version output into the short string
// the settings chip shows: the trailing parenthetical is dropped
// ("2.1.288 (Claude Code)") and a version-like token is extracted from
// wordy outputs ("opencode v2.0.20" -> "2.0.20"). The raw string is what
// agent-update reports, so this cleanup stays in the snapshot layer.
func displayVersion(raw string) string {
	version := strings.TrimSpace(raw)
	if idx := strings.Index(version, " ("); idx > 0 {
		version = strings.TrimSpace(version[:idx])
	}
	for _, token := range strings.Fields(version) {
		if !versionLike(token) {
			continue
		}
		token = strings.TrimPrefix(strings.TrimPrefix(token, "v"), "V")
		return strings.TrimRight(token, ".")
	}
	return version
}

// versionLike reports whether a token reads as a version: an optional "v"
// prefix followed by a digit ("1.2.3", "v2.0.20", "2026.09.18-9a7762b").
func versionLike(token string) bool {
	token = strings.TrimPrefix(strings.TrimPrefix(token, "v"), "V")
	if token == "" || token[0] < '0' || token[0] > '9' {
		return false
	}
	return true
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.Flags().BoolVar(&configDeviceAuth, "device-auth", false,
		"use 'codex login --device-auth' when adding or reconnecting a codex account")
	configCmd.AddCommand(configListCmd)
	configListCmd.Flags().BoolVar(&configListProbeVersions, "probe-versions", false,
		"with --json, also probe each tool's installed version (slower)")
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configResetCmd)
	configSetCmd.AddCommand(configSetToolsCmd)
	configSetCmd.AddCommand(configSetMenubarTitleModeCmd)
	configSetCmd.AddCommand(configSetTelemetryEnabledCmd)
	configCmd.AddCommand(configAccountCmd)
	configAccountCmd.AddCommand(configAccountAddCmd)
	configAccountCmd.AddCommand(configAccountRemoveCmd)
	configAccountCmd.AddCommand(configAccountListCmd)
}
