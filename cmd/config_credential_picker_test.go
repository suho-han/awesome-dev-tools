package cmd

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func cleanPickerCredentials(t *testing.T) {
	t.Helper()
	credentialConfigForTest(t)
	for _, env := range []string{"COMMAND_CODE_API_KEY", "KIMI_CODE_API_KEY", "ZAI_API_KEY", "ZHIPU_API_KEY", "ANTHROPIC_AUTH_TOKEN", "DEEPSEEK_API_KEY", "OPENROUTER_API_KEY", "MINIMAX_CODING_API_KEY", "MINIMAX_API_KEY", "GROK_OAUTH_TOKEN", "GITHUB_API_TOKEN", "GITHUB_TOKEN", "KIMI_CODE_HOME", "GROK_HOME"} {
		t.Setenv(env, "")
	}
}

func pickerEnter(t *testing.T, m configModel, match func(toolItem) bool) configModel {
	t.Helper()
	found := false
	for i := range m.items {
		m.items[i].cursor = match(m.items[i])
		found = found || m.items[i].cursor
	}
	if !found {
		t.Fatal("picker row missing")
	}
	next, quit := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.done && next.(configModel).done && quit == nil {
		t.Fatal("action did not return quit command")
	}
	return next.(configModel)
}

func TestCredentialPickerRowsAndActions(t *testing.T) {
	cleanPickerCredentials(t)
	secret := "private-picker-key-1234"
	authDir := filepath.Join(os.Getenv("HOME"), ".commandcode")
	if err := os.MkdirAll(authDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(authDir, "auth.json"), []byte(`{"apiKey":"file-provider-key-9012"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COMMANDCODE_API_ENV", "")
	viper.Set("provider_api_keys.deepseek", secret)
	viper.Set("accounts", map[string][]map[string]string{"codex": {{"name": "work", "home": t.TempDir()}}})
	t.Setenv("OPENROUTER_API_KEY", "environment-key-5678")
	m := newConfigModel([]string{"codex", "commandcode", "copilot", "kimi", "minimax"}, nil)
	if !m.items[len(m.items)-3].isCredentialsGroup {
		t.Fatal("API keys must follow tools and precede toggle-all")
	}
	if !strings.Contains(m.View(), "API keys (2 registered)…") {
		t.Fatal(m.View())
	}
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isManageAccountsRow })
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isAccountRow })
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialsGroup })
	var providers []string
	for _, it := range m.items {
		if it.isCredentialRow {
			providers = append(providers, it.credential.Provider)
		}
	}
	var want []string
	for _, p := range usage.TokenProviders() {
		want = append(want, p.Name)
	}
	slices.Sort(providers)
	if !slices.Equal(providers, want) {
		t.Fatalf("providers = %v", providers)
	}
	view := m.View()
	for _, label := range []string{"✓ API key ****9012 source=auth.json", "✓ deepseek API key " + usage.MaskCredential(secret) + " source=config:deepseek", "✓ openrouter API key ****5678 source=env:OPENROUTER_API_KEY", "— API key not registered"} {
		if !strings.Contains(view, label) {
			t.Fatalf("missing %s in %s", label, view)
		}
	}
	if strings.Contains(view, secret) {
		t.Fatal("raw key rendered")
	}
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialRow && it.credential.Provider == "deepseek" })
	var actions []string
	for _, it := range m.items {
		if it.isCredentialActionRow {
			actions = append(actions, it.credentialActionKind)
		}
	}
	if !slices.Equal(actions, []string{"set", "test", "remove"}) {
		t.Fatalf("actions = %v", actions)
	}
	for _, label := range []string{"Set / replace key…", "Test connection", "Remove key"} {
		if !strings.Contains(m.View(), label) {
			t.Fatal("missing action label")
		}
	}
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialRow && it.credential.Provider == "openrouter" })
	for _, it := range m.items {
		if it.isCredentialActionRow && it.credential.Provider == "openrouter" && it.credentialActionKind == "remove" {
			t.Fatal("env key must not offer remove")
		}
	}
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialRow && it.credential.Provider == "kimi" })
	for _, it := range m.items {
		if it.isCredentialActionRow && it.credential.Provider == "kimi" && it.credentialActionKind == "remove" {
			t.Fatal("missing key must not offer remove")
		}
	}
	m.applyWindowSize(10)
	m = pickerEnter(t, m, func(it toolItem) bool {
		return it.isCredentialActionRow && it.credential.Provider == "deepseek" && it.credentialActionKind == "test"
	})
	if !m.done || m.credentialAction == nil || *m.credentialAction != (pendingCredentialAction{provider: "deepseek", kind: "test"}) {
		t.Fatal("action did not quit with pending test")
	}
	// Refreshing either section preserves the other section and its cursor.
	if !m.manageExpanded || !m.accountExpanded["work"] {
		t.Fatal("account expansion lost")
	}
	m.syncCredentialsSection("deepseek")
	m.syncAccountsSection()
	if it := m.items[m.index()]; !it.isCredentialRow || it.credential.Provider != "deepseek" {
		t.Fatal("cursor not restored to provider")
	}
	if m.index() < m.offset || m.index() >= m.offset+m.visibleRows {
		t.Fatal("cursor outside window")
	}
	for n := 0; n < 2; n++ {
		m = pickerEnter(t, m, func(it toolItem) bool { return it.isToggleControl })
		for _, it := range m.items {
			if isControlItem(it) && it.check {
				t.Fatal("chrome checked")
			}
			if !isControlItem(it) && it.check != (n == 0) {
				t.Fatal("tool toggle failed")
			}
		}
	}
}

// Exercise the actual Bubble Tea input/update loop for each screen, a shared
// stdin secret prompt, the action runner, and the config command's final save.
func TestCredentialPickerScriptedFlow(t *testing.T) {
	cleanPickerCredentials(t)
	path := viper.ConfigFileUsed()
	viper.Set("enabled_tools", []string{"codex"})
	calls := stubCredentialHTTP(t, 200, "scripted-key-1234")
	oldIn, oldReader, oldRun := os.Stdin, configPromptReader, runConfigProgram
	t.Cleanup(func() { os.Stdin = oldIn; configPromptReader = oldReader; runConfigProgram = oldRun })
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := io.WriteString(w, "scripted-key-1234\n"); err != nil {
		t.Fatal(err)
	}
	w.Close()
	os.Stdin = r
	configPromptReader = bufio.NewReader(r)
	screens := 0
	var selectedTool string
	runConfigProgram = func(m configModel) (configModel, error) {
		startModel := m
		var script strings.Builder
		if m.credentialResult != nil {
			// Acknowledge within the same Bubble Tea program before navigating.
			script.WriteString("\r")
		}
		// Build real arrow/Enter input, tracking the resulting indices as sections open.
		preview := m
		if preview.credentialResult != nil {
			next, _ := preview.Update(tea.KeyMsg{Type: tea.KeyEnter})
			preview = next.(configModel)
		}
		preview.items = slices.Clone(m.items)
		preview.credentialExpanded = maps.Clone(m.credentialExpanded)
		preview.accountExpanded = maps.Clone(m.accountExpanded)
		enter := func(match func(toolItem) bool) {
			target := -1
			for i, it := range preview.items {
				if match(it) {
					target = i
					break
				}
			}
			if target < 0 {
				t.Fatal("script target missing")
			}
			for preview.index() != target {
				script.WriteString("\x1b[B")
				preview.move(1)
			}
			script.WriteString("\r")
			next, _ := preview.Update(tea.KeyMsg{Type: tea.KeyEnter})
			preview = next.(configModel)
		}
		if screens == 0 {
			for _, it := range m.items {
				if !isControlItem(it) && !it.check {
					selectedTool = it.tool.BinaryName
					break
				}
			}
			enter(func(it toolItem) bool { return !isControlItem(it) && it.tool.BinaryName == selectedTool })
			enter(func(it toolItem) bool { return it.isCredentialsGroup })
			enter(func(it toolItem) bool { return it.isCredentialRow && it.credential.Provider == "deepseek" })
			enter(func(it toolItem) bool { return it.isCredentialActionRow && it.credentialActionKind == "set" })
		} else {
			if strings.Contains(m.View(), "scripted-key-1234") {
				t.Fatal("result exposed secret")
			}
			if screens == 1 && !strings.Contains(m.View(), "Key saved (****1234)") {
				t.Fatal("save result missing")
			}
			if screens == 2 && (!strings.Contains(m.View(), "✓ ok ") || m.credentialResult.message == "") {
				t.Fatal("successful test result missing detail")
			}
			m = acknowledgeCredentialResult(t, m)
			if m.done || m.credentialAction != nil || !m.credentialsExpanded || !m.credentialExpanded["deepseek"] || !m.items[m.index()].isCredentialRow || m.items[m.index()].credential.Provider != "deepseek" {
				t.Fatal("reopened state lost")
			}
			if screens == 1 {
				enter(func(it toolItem) bool {
					return it.isCredentialActionRow && it.credential.Provider == "deepseek" && it.credentialActionKind == "test"
				})
			} else if screens == 2 {
				if !strings.Contains(m.View(), "Last test — deepseek: ok ") || m.credentialTest["deepseek"].Status != "ok" || !strings.Contains(m.View(), "✓ deepseek API key ****1234 source=config:deepseek · test ok ") {
					t.Fatal("successful test missing from reopened picker")
				}
				enter(func(it toolItem) bool { return it.isConfirmControl })
			} else {
				t.Fatal("unexpected extra screen")
			}
		}
		screens++
		p := tea.NewProgram(startModel, tea.WithInput(strings.NewReader(script.String())), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignals())
		final, err := p.Run()
		if err != nil {
			return m, err
		}
		return final.(configModel), nil
	}
	var out bytes.Buffer
	command := *configCmd
	command.SetContext(context.Background())
	command.SetOut(&out)
	if err := configCmd.RunE(&command, nil); err != nil {
		t.Fatal(err)
	}
	if screens != 3 || *calls != 1 {
		t.Fatalf("screens=%d probes=%d", screens, *calls)
	}
	saved := viper.New()
	saved.SetConfigFile(path)
	if err := saved.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	if saved.GetString("provider_api_keys.deepseek") != "scripted-key-1234" {
		t.Fatal("key not saved")
	}
	if !slices.Equal(saved.GetStringSlice("enabled_tools"), []string{"codex", selectedTool}) && !slices.Equal(saved.GetStringSlice("enabled_tools"), []string{selectedTool, "codex"}) {
		t.Fatalf("selection changed: %v", saved.GetStringSlice("enabled_tools"))
	}
	info, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatal("config not private")
	}
	if strings.Contains(out.String(), "scripted-key-1234") || strings.Contains(out.String(), "deepseek credential saved.") || strings.Contains(out.String(), "deepseek ok") {
		t.Fatal("missing or unsafe action output")
	}
}

func TestCredentialPickerFailedTestReopens(t *testing.T) {
	cleanPickerCredentials(t)
	m := newConfigModel([]string{"codex"}, nil)
	m.credentialsExpanded = true
	m.credentialExpanded["deepseek"] = true
	m.syncCredentialsSection("deepseek")
	runs := 0
	_, _, cancelled, _, err := runConfigPicker(context.Background(), io.Discard, m, func(m configModel) (configModel, error) {
		runs++
		if runs == 1 {
			m.credentialAction = &pendingCredentialAction{provider: "deepseek", kind: "test"}
			m.done = true
		} else {
			m.cancelled = true
		}
		return m, nil
	})
	if err != nil || !cancelled || runs != 2 {
		t.Fatalf("failed test should reopen: %d %v", runs, err)
	}
}

func TestCredentialPickerRemoveAndFatalAction(t *testing.T) {
	cleanPickerCredentials(t)
	if err := saveProviderCredential("deepseek", "saved-config-key-1234"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEEPSEEK_API_KEY", "environment-key-5678")
	var out bytes.Buffer
	for n := 0; n < 2; n++ {
		out.Reset()
		if _, err := runPickerCredentialAction(context.Background(), &out, pendingCredentialAction{provider: "deepseek", kind: "remove"}); err != nil {
			t.Fatal(err)
		}
		if out.Len() != 0 {
			t.Fatal("action printed outside the result screen")
		}
	}
	m := newConfigModel([]string{"codex"}, nil)
	m.credentialsExpanded = true
	m.syncCredentialsSection("deepseek")
	if it := m.items[m.index()]; it.credential.Source != "env:DEEPSEEK_API_KEY" || it.credential.MaskedKey != "****5678" {
		t.Fatal("remove did not reveal env fallback")
	}
	runs := 0
	_, _, _, _, err := runConfigPicker(context.Background(), io.Discard, m, func(m configModel) (configModel, error) {
		runs++
		m.credentialAction = &pendingCredentialAction{provider: "deepseek", kind: "invalid"}
		return m, nil
	})
	if err == nil || runs != 1 {
		t.Fatal("fatal action must stop instead of retrying")
	}
}

func TestCredentialPickerTestResultRendering(t *testing.T) {
	cleanPickerCredentials(t)
	for _, tc := range []struct {
		name       string
		registered bool
		result     *usage.CredentialTestResult
		want       string
	}{
		{"untested", true, nil, "✓ deepseek API key ****4321 source=config:deepseek"},
		{"ok", true, &usage.CredentialTestResult{Status: "ok", LatencyMS: 134}, "✓ deepseek API key ****4321 source=config:deepseek · test ok 134ms"},
		{"failed", true, &usage.CredentialTestResult{Status: "fail", Message: "denied\r\n\ttry again"}, "✗ deepseek API key ****4321 source=config:deepseek · test failed: denied try again"},
		{"truncated", true, &usage.CredentialTestResult{Status: "fail", Message: strings.Repeat("界", 50)}, "✗ deepseek API key ****4321 source=config:deepseek · test failed: " + strings.Repeat("界", 39) + "…"},
		{"unregistered", false, &usage.CredentialTestResult{Status: "fail", Message: "credential missing"}, "— deepseek API key not registered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newConfigModel(nil, nil)
			row := toolItem{isCredentialRow: true, credentialStandalone: true, credential: usage.TokenCredentialSummary{Provider: "deepseek"}}
			if tc.registered {
				row.credential.Status = "ok"
				row.credential.MaskedKey = "****4321"
				row.credential.Source = "config:deepseek"
			}
			if tc.result != nil {
				m.credentialTest = map[string]usage.CredentialTestResult{"deepseek": *tc.result}
			}
			label, ok := m.credentialLabel(row)
			if !ok || label != "  ▸ 🔑 "+tc.want {
				t.Fatalf("label = %q, want %q", label, "  ▸ 🔑 "+tc.want)
			}
			m.items = []toolItem{row}
			if !strings.Contains(m.View(), tc.want) {
				t.Fatalf("missing result in view: %s", m.View())
			}
		})
	}
}

func TestCredentialPickerFailedResultStored(t *testing.T) {
	cleanPickerCredentials(t)
	secret := "failed-probe-secret-4321"
	if err := saveProviderCredential("deepseek", secret); err != nil {
		t.Fatal(err)
	}
	stubCredentialHTTP(t, 401, secret)
	before, err := os.ReadFile(viper.ConfigFileUsed())
	if err != nil {
		t.Fatal(err)
	}
	m := newConfigModel(nil, nil)
	m.credentialsExpanded = true
	m.syncCredentialsSection("deepseek")
	// A new test replaces both the provider verdict and the latest test from another provider.
	m.lastCredentialTest = &usage.CredentialTestResult{Provider: "commandcode", Status: "ok", LatencyMS: 1}
	m.credentialTest = map[string]usage.CredentialTestResult{"deepseek": {Status: "ok"}}
	runs := 0
	_, _, cancelled, _, err := runConfigPicker(context.Background(), io.Discard, m, func(m configModel) (configModel, error) {
		runs++
		if runs == 1 {
			m.credentialAction = &pendingCredentialAction{provider: "deepseek", kind: "test"}
			m.done = true
		} else {
			if strings.Contains(m.View(), secret) || !strings.Contains(m.View(), "✗ failed ") || m.credentialResult.message == "" {
				t.Fatal("failed result missing or unsafe")
			}
			m = acknowledgeCredentialResult(t, m)
			result, exists := m.credentialTest["deepseek"]
			if !exists || result.Status != "fail" || strings.Contains(result.Message, secret) {
				t.Fatalf("missing or unsafe failed result: %+v", result)
			}
			if !strings.Contains(m.View(), "Last test — deepseek: fail — ") || !strings.Contains(m.View(), "✗ deepseek API key ****4321 source=config:deepseek · test failed: ") || strings.Contains(m.View(), secret) {
				t.Fatal("failed marker missing or secret exposed")
			}
			m.cancelled = true
		}
		return m, nil
	})
	if err != nil || !cancelled || runs != 2 {
		t.Fatalf("failed probe did not reopen: runs=%d err=%v", runs, err)
	}
	after, err := os.ReadFile(viper.ConfigFileUsed())
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("test changed persisted config")
	}
}

func TestCredentialPickerChangesClearResult(t *testing.T) {
	for _, kind := range []string{"set", "remove"} {
		t.Run(kind, func(t *testing.T) {
			cleanPickerCredentials(t)
			if err := saveProviderCredential("deepseek", "previous-key-1234"); err != nil {
				t.Fatal(err)
			}
			// Keep the provider registered through an environment fallback after remove.
			t.Setenv("DEEPSEEK_API_KEY", "fallback-key-5678")
			oldReader := configPromptReader
			configPromptReader = bufio.NewReader(strings.NewReader("replacement-key-4321\n"))
			t.Cleanup(func() { configPromptReader = oldReader })
			m := newConfigModel(nil, nil)
			m.credentialsExpanded = true
			m.syncCredentialsSection("deepseek")
			m.lastCredentialTest = &usage.CredentialTestResult{Provider: "deepseek", Status: "fail", Message: "old verdict"}
			m.credentialTest = map[string]usage.CredentialTestResult{
				"deepseek":   {Status: "fail", Message: "old verdict"},
				"openrouter": {Status: "ok", LatencyMS: 7},
			}
			runs := 0
			_, _, _, _, err := runConfigPicker(context.Background(), io.Discard, m, func(m configModel) (configModel, error) {
				runs++
				if runs == 1 {
					m.credentialAction = &pendingCredentialAction{provider: "deepseek", kind: kind}
					m.done = true
				} else {
					m = acknowledgeCredentialResult(t, m)
					if !strings.Contains(m.View(), "Last test — deepseek: fail — old verdict") {
						t.Fatal("last test lost after key change")
					}
					if _, exists := m.credentialTest["deepseek"]; exists {
						t.Fatal("credential change retained stale verdict")
					}
					if m.credentialTest["openrouter"].Status != "ok" {
						t.Fatal("unrelated provider verdict lost")
					}
					want := "✓ deepseek API key ****4321 source=config:deepseek"
					if kind == "remove" {
						want = "✓ deepseek API key ****5678 source=env:DEEPSEEK_API_KEY"
					}
					if !strings.Contains(m.View(), want) || strings.Contains(m.View(), "test failed") {
						t.Fatal("reopened row did not clear test state")
					}
					m.cancelled = true
				}
				return m, nil
			})
			if err != nil || runs != 2 {
				t.Fatalf("change did not reopen: runs=%d err=%v", runs, err)
			}
		})
	}
}

func TestCredentialPickerLayout(t *testing.T) {
	cleanPickerCredentials(t)
	m := newConfigModel([]string{"codex", "commandcode", "copilot", "kimi", "minimax"}, []string{"minimax", "kimi", "commandcode", "copilot"})
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialsGroup })
	var tools, standalone []string
	var attached []string
	for i, it := range m.items {
		if !isControlItem(it) {
			tools = append(tools, it.tool.BinaryName)
		}
		if !it.isCredentialRow {
			continue
		}
		if it.credentialStandalone {
			standalone = append(standalone, it.credential.Provider)
		} else {
			if i == 0 || isControlItem(m.items[i-1]) || update.NormalizeToolName(m.items[i-1].tool.BinaryName) != update.NormalizeToolName(it.credential.Provider) {
				t.Fatalf("%s not directly below its tool", it.credential.Provider)
			}
			attached = append(attached, it.credential.Provider)
		}
	}
	var wantTools []string
	for _, tool := range update.GetOrderedTools([]string{"minimax", "kimi", "commandcode", "copilot"}) {
		wantTools = append(wantTools, tool.BinaryName)
	}
	if !slices.Equal(tools, wantTools) {
		t.Fatalf("tool order changed: %v", tools)
	}
	if !slices.Equal(standalone, []string{"deepseek", "grok", "openrouter", "zai"}) {
		t.Fatalf("standalone = %v", standalone)
	}
	slices.Sort(attached)
	if !slices.Equal(attached, []string{"commandcode", "copilot", "kimi", "minimax"}) {
		t.Fatalf("attached = %v", attached)
	}
	// Per-tool children offer the same actions and never become selected tools.
	viper.Set("provider_api_keys.minimax", "private-config-key-1234")
	m.syncCredentialsSection("")
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialRow && it.credential.Provider == "minimax" })
	var actions []string
	for _, it := range m.items {
		if it.isCredentialActionRow {
			actions = append(actions, it.credentialActionKind)
		}
	}
	if !slices.Equal(actions, []string{"set", "test", "remove"}) {
		t.Fatalf("actions = %v", actions)
	}
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isToggleControl })
	selected, order, _, _, err := runConfigPicker(context.Background(), io.Discard, m, func(m configModel) (configModel, error) {
		return pickerEnter(t, m, func(it toolItem) bool { return it.isConfirmControl }), nil
	})
	if err != nil || !slices.Equal(selected, wantTools) || !slices.Equal(order, wantTools) {
		t.Fatalf("selection=%v order=%v err=%v", selected, order, err)
	}
}

func TestCredentialPickerCheckboxVisibility(t *testing.T) {
	cleanPickerCredentials(t)
	const secret = "private-config-key-1234"
	if err := saveProviderCredential("minimax", secret); err != nil {
		t.Fatal(err)
	}
	path := viper.ConfigFileUsed()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tool := func(provider string) func(toolItem) bool {
		return func(it toolItem) bool {
			return !isControlItem(it) && update.NormalizeToolName(it.tool.BinaryName) == update.NormalizeToolName(provider)
		}
	}
	assertRows := func(m configModel, want []string) {
		t.Helper()
		var attached, standalone []string
		for _, it := range m.items {
			if isControlItem(it) && it.check {
				t.Fatal("chrome checked")
			}
			if it.isCredentialRow {
				if it.credentialStandalone {
					standalone = append(standalone, it.credential.Provider)
				} else {
					attached = append(attached, it.credential.Provider)
				}
			}
			if it.isCredentialActionRow && slices.Contains([]string{"commandcode", "copilot", "kimi", "minimax"}, it.credential.Provider) && !slices.Contains(want, it.credential.Provider) {
				t.Fatalf("hidden provider still has action: %s", it.credential.Provider)
			}
		}
		slices.Sort(attached)
		if !slices.Equal(attached, want) {
			t.Fatalf("attached = %v, want %v", attached, want)
		}
		if !slices.Equal(standalone, []string{"deepseek", "grok", "openrouter", "zai"}) {
			t.Fatalf("standalone = %v", standalone)
		}
	}
	m := newConfigModel([]string{"minimax", "kimi"}, nil)
	m = pickerEnter(t, m, func(it toolItem) bool { return it.isCredentialsGroup })
	m.credentialTest = map[string]usage.CredentialTestResult{"minimax": {Status: "ok", LatencyMS: 134}}
	m.lastCredentialTest = &usage.CredentialTestResult{Provider: "minimax", Status: "ok", LatencyMS: 134}
	m.credentialExpanded["minimax"] = true
	m.syncCredentialsSection("")
	assertRows(m, []string{"kimi", "minimax"})
	m = pickerEnter(t, m, tool("minimax"))
	assertRows(m, []string{"kimi"})
	if it := m.items[m.index()]; !tool("minimax")(it) || it.check {
		t.Fatal("toggle off lost tool cursor")
	}
	m = pickerEnter(t, m, tool("minimax"))
	assertRows(m, []string{"kimi", "minimax"})
	if it := m.items[m.index()]; !tool("minimax")(it) || !it.check {
		t.Fatal("toggle on lost tool cursor")
	}
	if view := m.View(); !strings.Contains(view, "✓ API key ****1234 source=config:minimax · test ok 134ms") || !strings.Contains(view, "Last test — minimax: ok 134ms") {
		t.Fatalf("restored key or test marker missing: %s", view)
	}
	for _, want := range [][]string{{"commandcode", "copilot", "kimi", "minimax"}, nil} {
		m = pickerEnter(t, m, func(it toolItem) bool { return it.isToggleControl })
		assertRows(m, want)
		if !m.items[m.index()].isToggleControl {
			t.Fatal("toggle all lost cursor")
		}
		for _, it := range m.items {
			if !isControlItem(it) && it.check != (want != nil) {
				t.Fatal("toggle all missed tool")
			}
		}
	}
	// Rebuilds also recover focus when a child or expanded action is hidden.
	for _, action := range []bool{false, true} {
		m = pickerEnter(t, m, tool("minimax"))
		for i := range m.items {
			it := &m.items[i]
			it.cursor = it.credential.Provider == "minimax" && ((!action && it.isCredentialRow) || (action && it.isCredentialActionRow && it.credentialActionKind == "test"))
			if tool("minimax")(*it) {
				it.check = false
			}
		}
		m.syncCredentialsSection("")
		assertRows(m, nil)
		if !tool("minimax")(m.items[m.index()]) {
			t.Fatal("hidden child/action did not return cursor to parent")
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || viper.GetString("provider_api_keys.minimax") != secret {
		t.Fatalf("checkbox changed saved credentials: %v", err)
	}
}

func TestCredentialPickerLastTestLine(t *testing.T) {
	cleanPickerCredentials(t)
	for _, tc := range []struct {
		result usage.CredentialTestResult
		want   string
	}{
		{usage.CredentialTestResult{Provider: "commandcode", Status: "ok", LatencyMS: 166}, "Last test — commandcode: ok 166ms"},
		{usage.CredentialTestResult{Provider: "commandcode", Status: "fail", Message: "HTTP 401\nInvalid 'Authorization' header or token."}, "Last test — commandcode: fail — HTTP 401 Invalid 'Authorization' header or token."},
	} {
		m := newConfigModel(nil, nil)
		m.lastCredentialTest = &tc.result
		if got := m.lastCredentialTestLine(); got != tc.want {
			t.Fatalf("status = %q", got)
		}
		view := m.View()
		if !strings.Contains(view, tc.want+"\n\n[Use ↑/↓ to move]") {
			t.Fatalf("status not above help: %s", view)
		}
		next, _ := m.Update(tea.WindowSizeMsg{Width: 32, Height: 20})
		m = next.(configModel)
		line := m.lastCredentialTestLine()
		if ansi.StringWidth(line) > 32 || strings.ContainsAny(line, "\r\n\t") {
			t.Fatalf("wrapped status: %q", line)
		}
	}
	m := newConfigModel(nil, nil)
	m.lastCredentialTest = &usage.CredentialTestResult{Provider: "kimi", Status: "fail", Message: strings.Repeat("界", 100) + "\x1b[31m"}
	m.viewWidth = 50
	if line := m.lastCredentialTestLine(); ansi.StringWidth(line) > 50 || !strings.HasSuffix(line, "…") {
		t.Fatalf("wide truncation: %q", line)
	}
}

func acknowledgeCredentialResult(t *testing.T, m configModel) configModel {
	t.Helper()
	if m.credentialResult == nil || !strings.Contains(m.View(), "Return to config") {
		t.Fatal("action did not reopen on its result screen")
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("acknowledgement quit the picker")
	}
	return next.(configModel)
}

func TestCredentialActionResultView(t *testing.T) {
	cleanPickerCredentials(t)
	viper.Set("provider_api_keys.commandcode", "private-secret-HZqF")
	for _, tc := range []struct {
		kind, status, title, verdict, message string
		latency                               int64
	}{
		{"test", "ok", "Test connection", "✓ ok 1972ms", "Usage fetched from Command Code billing API (5h bucket); 339 requests this cycle", 1972},
		{"test", "fail", "Test connection", "✗ failed 166ms", "HTTP 401: invalid token [redacted]", 166},
		{"set", "", "Save API key", "Key saved (****HZqF)", "", 0},
		{"remove", "", "Remove API key", "Key removed", "", 0},
	} {
		t.Run(tc.kind+tc.status, func(t *testing.T) {
			m := newConfigModel(nil, nil)
			m.credentialResult = newCredentialActionResult(pendingCredentialAction{provider: "commandcode", kind: tc.kind}, usage.CredentialTestResult{Status: tc.status, LatencyMS: tc.latency, Message: tc.message})
			view := m.View()
			for _, want := range []string{tc.title + " — commandcode", tc.verdict, tc.message, "Return to config"} {
				if !strings.Contains(view, want) {
					t.Fatalf("missing %q: %s", want, view)
				}
			}
			if strings.Contains(view, "private-secret") {
				t.Fatal("secret rendered")
			}
			for _, width := range []int{24, 40, 80} {
				next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
				m = next.(configModel)
				view = m.View()
				for _, line := range strings.Split(view, "\n") {
					if ansi.StringWidth(line) > width {
						t.Fatalf("line exceeds width %d: %q", width, line)
					}
				}
				if !strings.Contains(strings.Join(strings.Fields(view), " "), tc.message) {
					t.Fatal("wrapped detail lost")
				}
			}
		})
	}
}

func TestCredentialResultAcknowledgement(t *testing.T) {
	cleanPickerCredentials(t)
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeySpace}, {Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune{'q'}}} {
		m := newConfigModel(nil, nil)
		m.credentialsExpanded = true
		m.syncCredentialsSection("deepseek")
		m.credentialResult = newCredentialActionResult(pendingCredentialAction{provider: "deepseek", kind: "test"}, usage.CredentialTestResult{Status: "ok", LatencyMS: 12, Message: "provider detail"})
		m.lastCredentialTest = &usage.CredentialTestResult{Provider: "deepseek", Status: "ok", LatencyMS: 12}
		ignored, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		if cmd != nil || ignored.(configModel).credentialResult == nil {
			t.Fatal("result dismissed without acknowledgement")
		}
		next, cmd := m.Update(key)
		m = next.(configModel)
		if cmd != nil || m.credentialResult != nil || m.cancelled || m.done || !m.credentialExpanded["deepseek"] {
			t.Fatal("acknowledgement did not restore picker")
		}
		if it := m.items[m.index()]; !it.isCredentialRow || it.credential.Provider != "deepseek" {
			t.Fatal("provider cursor lost")
		}
		if !strings.Contains(m.View(), "Last test — deepseek: ok 12ms") {
			t.Fatal("last test lost")
		}
	}
	m := newConfigModel(nil, nil)
	m.credentialResult = &credentialActionResult{}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil || !next.(configModel).cancelled || !next.(configModel).done {
		t.Fatal("Ctrl+C did not quit")
	}
}
