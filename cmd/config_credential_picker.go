package cmd

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

type pendingCredentialAction struct {
	provider string
	kind     string // set, test, remove
}

// syncCredentialsSection refreshes masked summaries without touching tool or
// account rows. restoreProvider parks the cursor on the provider after an action.
func (m *configModel) syncCredentialsSection(restoreProvider string) {
	defer m.clampOffset()
	if i := m.index(); i >= 0 && (m.items[i].isCredentialRow || m.items[i].isCredentialActionRow) && restoreProvider == "" {
		restoreProvider = m.items[i].credential.Provider
	}
	rows := usage.ListLocalTokenCredentials()
	slices.SortFunc(rows, func(a, b usage.TokenCredentialSummary) int { return cmp.Compare(a.Provider, b.Provider) })
	toolProviders := make(map[string]bool)
	for _, it := range m.items {
		if !isControlItem(it) {
			toolProviders[update.NormalizeToolName(it.tool.BinaryName)] = true
		}
	}
	var standalone []usage.TokenCredentialSummary
	count := 0
	for _, row := range rows {
		if _, hasTool := toolProviders[update.NormalizeToolName(row.Provider)]; !hasTool {
			standalone = append(standalone, row)
			if row.Status == "ok" {
				count++
			}
		}
	}
	out := make([]toolItem, 0, len(m.items)+len(rows))
	appendRow := func(row usage.TokenCredentialSummary, standalone bool) {
		out = append(out, toolItem{isCredentialRow: true, credential: row, credentialStandalone: standalone, cursor: row.Provider == restoreProvider})
		if !m.credentialExpanded[row.Provider] {
			return
		}
		actions := []string{"set", "test"}
		if strings.TrimSpace(viper.GetString(usage.ProviderCredentialConfigPath(row.Provider))) != "" {
			actions = append(actions, "remove")
		}
		for _, kind := range actions {
			out = append(out, toolItem{isCredentialActionRow: true, credential: row, credentialActionKind: kind})
		}
	}
	for _, it := range m.items {
		if it.isCredentialRow || it.isCredentialActionRow {
			continue
		}
		if restoreProvider != "" {
			it.cursor = false
			// A hidden credential or action returns focus to its tool.
			if !isControlItem(it) && !it.check && update.NormalizeToolName(it.tool.BinaryName) == update.NormalizeToolName(restoreProvider) {
				it.cursor = true
			}
		}
		if it.isCredentialsGroup {
			it.manageCount = count
		}
		out = append(out, it)
		if it.isCredentialsGroup && m.credentialsExpanded {
			for _, row := range standalone {
				appendRow(row, true)
			}
		} else if !isControlItem(it) && it.check {
			for _, row := range rows {
				if update.NormalizeToolName(row.Provider) == update.NormalizeToolName(it.tool.BinaryName) {
					appendRow(row, false)
				}
			}
		}
	}
	m.items = out
	if m.index() < 0 {
		for i := range m.items {
			if m.items[i].isCredentialsGroup {
				m.items[i].cursor = true
				break
			}
		}
	}
}

func (m configModel) credentialLabel(it toolItem) (string, bool) {
	switch {
	case it.isCredentialsGroup:
		marker := "▸"
		if m.credentialsExpanded {
			marker = "▾"
		}
		return fmt.Sprintf("%s API keys (%d registered)…", marker, it.manageCount), true
	case it.isCredentialRow:
		marker := "▸"
		if m.credentialExpanded[it.credential.Provider] {
			marker = "▾"
		}
		if it.credential.Status == "ok" {
			state, suffix := "✓", ""
			if result, tested := m.credentialTest[it.credential.Provider]; tested {
				if result.Status == "ok" {
					suffix = fmt.Sprintf(" · test ok %dms", result.LatencyMS)
				} else {
					state = "✗"
					suffix = " · test failed: " + shortCredentialTestMessage(result.Message)
				}
			}
			label := "API key"
			if it.credentialStandalone {
				label = it.credential.Provider + " API key"
			}
			return fmt.Sprintf("  %s 🔑 %s %s %s source=%s%s", marker, state, label, it.credential.MaskedKey, it.credential.Source, suffix), true
		}
		label := "API key"
		if it.credentialStandalone {
			label = it.credential.Provider + " API key"
		}
		return fmt.Sprintf("  %s 🔑 — %s not registered", marker, label), true
	case it.isCredentialActionRow:
		label := map[string]string{"set": "Set / replace key…", "test": "Test connection", "remove": "Remove key"}[it.credentialActionKind]
		return "      " + label, true
	}
	return "", false
}

// shortCredentialTestMessage keeps the already-redacted probe message on one
// terminal line, without control characters, and limits it to 40 runes.
func shortCredentialTestMessage(message string) string {
	message = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, message)
	runes := []rune(strings.Join(strings.Fields(message), " "))
	if len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return string(runes)
}

// Connection failures are displayed results, not fatal picker errors. Input,
// persistence failures stop the loop instead of repeatedly retrying.
func runPickerCredentialAction(ctx context.Context, _ io.Writer, action pendingCredentialAction) (usage.CredentialTestResult, error) {
	var result usage.CredentialTestResult
	switch action.kind {
	case "set":
		key, err := promptSecret(action.provider + ": Enter API key: ")
		if err != nil {
			return result, fmt.Errorf("failed to read API key")
		}
		if err := saveProviderCredential(action.provider, key); err != nil {
			return result, err
		}
		return result, nil
	case "test":
		result = usage.TestTokenCredential(ctx, action.provider)
		return result, nil
	case "remove":
		_, err := removeProviderCredential(action.provider)
		return result, err
	default:
		return result, fmt.Errorf("unknown credential action")
	}
}

// lastCredentialTestLine uses the redacted probe result and terminal cell width,
// so even wide Unicode messages cannot wrap the persistent status line.
func (m configModel) lastCredentialTestLine() string {
	if m.lastCredentialTest == nil {
		return ""
	}
	r := m.lastCredentialTest
	line := fmt.Sprintf("Last test — %s: ok %dms", r.Provider, r.LatencyMS)
	if r.Status != "ok" {
		message := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, r.Message)), " ")
		line = fmt.Sprintf("Last test — %s: %s — %s", r.Provider, r.Status, message)
	}
	width := m.viewWidth
	if width <= 0 {
		width = 100
	}
	return ansi.Truncate(line, width, "…")
}

// credentialActionResult contains only masked values and already-redacted probe
// messages. No raw credential is retained by the result screen.
type credentialActionResult struct {
	action  pendingCredentialAction
	verdict string
	message string
}

func newCredentialActionResult(action pendingCredentialAction, test usage.CredentialTestResult) *credentialActionResult {
	r := &credentialActionResult{action: action}
	switch action.kind {
	case "test":
		verdict := "✗ failed"
		if test.Status == "ok" {
			verdict = "✓ ok"
		}
		r.verdict = fmt.Sprintf("%s %dms", verdict, test.LatencyMS)
		r.message = test.Message
	case "set":
		r.verdict = "Key saved (" + usage.MaskCredential(viper.GetString(usage.ProviderCredentialConfigPath(action.provider))) + ")"
	case "remove":
		r.verdict = "Key removed"
	}
	return r
}

func (m configModel) credentialResultView() string {
	r := m.credentialResult
	width := m.viewWidth
	if width <= 0 {
		width = 100
	}
	// Strip terminal escapes and normalize controls before wrapping provider text.
	clean := func(s string) string {
		return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, ansi.Strip(s))), " ")
	}
	title := map[string]string{"test": "Test connection", "set": "Save API key", "remove": "Remove API key"}[r.action.kind]
	body := ansi.Wrap(clean(title+" — "+r.action.provider), width, "") + "\n\n" + ansi.Wrap(clean(r.verdict), width, "")
	if message := clean(r.message); message != "" {
		body += "\n\n" + ansi.Wrap(message, width, "")
	}
	body += "\n\n"
	row := ansi.Wrap("› Return to config", width, "")
	if padding := m.viewHeight - strings.Count(body+row, "\n") - 1; padding > 0 {
		body += strings.Repeat("\n", padding)
	}
	return body + row
}
