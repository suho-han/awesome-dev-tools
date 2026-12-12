package cmd

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

type toolItem struct {
	tool   update.Tool
	check  bool
	cursor bool
	// choose all/none control row (not a real tool)
	isToggleControl bool
	// confirm control row (not a real tool)
	isConfirmControl bool
	// add-codex-account action row (not a real tool); Enter quits the picker
	// into the account prompt flow instead of toggling anything.
	isAddAccountControl bool
	// registered codex account row (not a real tool); Enter expands/collapses
	// its reconnect/disconnect action rows.
	isAccountRow    bool
	accountAlias    string
	accountHome     string
	accountExpanded bool
	// reconnect/disconnect action row of the expanded account above it
	isAccountActionRow bool
	accountActionKind  string // "reconnect" | "disconnect"
	// collapsible "Manage existing accounts" group row; Enter expands into
	// the account rows below it.
	isManageAccountsRow   bool
	manageCount           int
	isCredentialsGroup    bool
	isCredentialRow       bool
	isCredentialActionRow bool
	credential            usage.TokenCredentialSummary
	credentialStandalone  bool
	credentialActionKind  string
}

// pendingAccountAction is the account picker action a row requested; the
// caller runs it after the picker quits.
type pendingAccountAction struct {
	kind  string // "add" | "reconnect" | "disconnect"
	alias string
	home  string
}

// isControlItem reports whether an item is chrome (control/action rows)
// rather than a selectable tool; chrome rows never take part in tool
// collection, toggle-all, or checkbox rendering.
func isControlItem(it toolItem) bool {
	return it.isToggleControl || it.isConfirmControl || it.isAddAccountControl ||
		it.isAccountRow || it.isAccountActionRow || it.isManageAccountsRow ||
		it.isCredentialsGroup || it.isCredentialRow || it.isCredentialActionRow
}

// accountActionItem builds one expanded-account action row.
func accountActionItem(alias, home, kind string) toolItem {
	return toolItem{
		isAccountActionRow: true,
		accountAlias:       alias,
		accountHome:        home,
		accountActionKind:  kind,
	}
}

type configModel struct {
	items     []toolItem
	cancelled bool
	done      bool
	// accountAction is set when the user pressed Enter on an account picker
	// row ("Add codex account…", reconnect, disconnect); the caller runs it
	// after the picker quits instead of saving the tool selection.
	accountAction       *pendingAccountAction
	lastCredentialTest  *usage.CredentialTestResult
	credentialAction    *pendingCredentialAction
	credentialResult    *credentialActionResult
	credentialsExpanded bool
	credentialExpanded  map[string]bool
	credentialTest      map[string]usage.CredentialTestResult // Session-only, redacted probe results.
	// manageExpanded tracks whether the "Manage existing accounts" group is
	// open; accountExpanded remembers per-account expansion across the
	// rebuilds that syncAccountsSection performs.
	manageExpanded  bool
	accountExpanded map[string]bool
	// Terminal-fit windowing: bubbletea paints the whole View() into the
	// alt screen, and the alt screen has no scrollback -- an oversized view
	// loses its top. The model therefore renders a sliding window of items
	// sized from tea.WindowSizeMsg. viewHeight == 0 (no size known yet, e.g.
	// unit tests) renders everything.
	viewWidth   int
	viewHeight  int
	offset      int // first visible item index
	visibleRows int // visible item count (one line per item)
}

// viewChrome is the number of lines around the item list: 1 header + 1 blank
// + 4 help lines. Scroll indicators are carved out of the item budget below.
const viewChrome = 6

// layoutForHeight resolves the number of visible item rows for a terminal
// height. Every item renders as a single line, so the budget is all that is
// left after the chrome and up to 2 scroll-indicator rows.
func layoutForHeight(height int) int {
	itemBudget := height - viewChrome - 2 // reserve up to 2 scroll-indicator rows
	if itemBudget < 1 {
		return 1
	}
	return itemBudget
}

// applyWindowSize records the terminal height and keeps the cursor inside
// the visible window.
func (m *configModel) applyWindowSize(height int) {
	if height <= 0 {
		return
	}
	m.viewHeight = height
	m.visibleRows = layoutForHeight(height)
	if m.lastCredentialTest != nil && m.visibleRows > 1 {
		m.visibleRows--
	}
	m.clampOffset()
}

// clampOffset shifts offset so the cursor row stays within the window.
func (m *configModel) clampOffset() {
	if m.visibleRows <= 0 || m.viewHeight == 0 {
		return
	}
	if last := len(m.items) - 1; last < 0 {
		m.offset = 0
		return
	}
	i := m.index()
	if i < m.offset {
		m.offset = i
	}
	if i >= m.offset+m.visibleRows {
		m.offset = i - m.visibleRows + 1
	}
	if max := len(m.items) - m.visibleRows; m.offset > max {
		m.offset = max
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// visibleItems returns the item index range to render.
func (m configModel) visibleItems() (from, to int) {
	if m.viewHeight == 0 {
		return 0, len(m.items)
	}
	to = m.offset + m.visibleRows
	if to > len(m.items) {
		to = len(m.items)
	}
	return m.offset, to
}

func newConfigModel(enabledTools []string, agentOrder []string) configModel {
	orderedTools := update.GetOrderedTools(agentOrder)
	items := make([]toolItem, 0, len(orderedTools))
	for i, t := range orderedTools {
		enabled := len(enabledTools) == 0
		if len(enabledTools) > 0 {
			// Split comma-joined entries to match how usage consumes
			// enabled_tools, so the checkboxes agree with fetched rows.
			for _, part := range splitConfigEntries(enabledTools) {
				if update.NormalizeToolName(part) == update.NormalizeToolName(t.BinaryName) {
					enabled = true
					break
				}
			}
		}
		items = append(items, toolItem{
			tool:   t,
			check:  enabled,
			cursor: i == 0,
		})
	}

	// The codex group sits under the codex tool row: the add-account action
	// row, then a "Manage existing accounts" group (only when accounts are
	// registered) that expands into the per-account rows.
	for i, it := range items {
		if update.NormalizeToolName(it.tool.BinaryName) != "codex" {
			continue
		}
		accounts := usage.AccountsForProvider("codex")
		extras := []toolItem{{
			tool: update.Tool{
				Name:       "Add codex account…",
				BinaryName: "__add_codex_account__",
				Icon:       "➕",
				HexColor:   "#38BDF8",
			},
			isAddAccountControl: true,
		}}
		if len(accounts) > 0 {
			extras = append(extras, toolItem{
				isManageAccountsRow: true,
				manageCount:         len(accounts),
			})
		}
		items = append(items, make([]toolItem, len(extras))...)
		copy(items[i+1+len(extras):], items[i+1:])
		copy(items[i+1:], extras)
		break
	}

	items = append(items, toolItem{isCredentialsGroup: true})

	items = append(items, toolItem{
		tool: update.Tool{
			Name:       "Choose all / Choose none",
			BinaryName: "__toggle_all_none__",
			Icon:       "⇄",
			HexColor:   "#9CA3AF",
		},
		check:           false,
		cursor:          false,
		isToggleControl: true,
	})
	items = append(items, toolItem{
		tool: update.Tool{
			Name:       "Confirm",
			BinaryName: "__confirm__",
			Icon:       "✓",
			HexColor:   "#10B981",
		},
		check:            false,
		cursor:           false,
		isConfirmControl: true,
	})
	m := configModel{items: items, accountExpanded: map[string]bool{}, credentialExpanded: map[string]bool{}}
	m.syncCredentialsSection("")
	return m
}

func (m configModel) Init() tea.Cmd { return nil }

func (m configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.viewWidth = msg.Width
		m.applyWindowSize(msg.Height)
	case tea.KeyMsg:
		if m.credentialResult != nil {
			switch msg.String() {
			case "ctrl+c", "ctrl+q":
				m.cancelled, m.done = true, true
				return m, tea.Quit
			case "enter", " ", "esc", "q":
				provider := m.credentialResult.action.provider
				m.credentialResult = nil
				m.credentialExpanded[provider] = true
				m.syncCredentialsSection(provider)
			}
			return m, nil
		}
		if msg.Type == tea.KeyEnter {
			i := m.index()
			if i >= 0 {
				it := m.items[i]
				if it.isCredentialsGroup {
					m.credentialsExpanded = !m.credentialsExpanded
					m.syncCredentialsSection("")
					return m, nil
				}
				if it.isCredentialRow {
					m.credentialExpanded[it.credential.Provider] = !m.credentialExpanded[it.credential.Provider]
					m.syncCredentialsSection(it.credential.Provider)
					return m, nil
				}
				if it.isCredentialActionRow {
					m.credentialAction = &pendingCredentialAction{provider: it.credential.Provider, kind: it.credentialActionKind}
					m.done = true
					return m, tea.Quit
				}
				if m.items[i].isConfirmControl {
					m.done = true
					return m, tea.Quit
				}
				if m.items[i].isAddAccountControl {
					m.accountAction = &pendingAccountAction{kind: "add"}
					m.done = true
					return m, tea.Quit
				}
				if m.items[i].isAccountRow {
					alias := m.items[i].accountAlias
					m.accountExpanded[alias] = !m.accountExpanded[alias]
					m.syncAccountsSection()
					return m, nil
				}
				if m.items[i].isManageAccountsRow {
					m.manageExpanded = !m.manageExpanded
					m.syncAccountsSection()
					return m, nil
				}
				if m.items[i].isAccountActionRow {
					m.accountAction = &pendingAccountAction{
						kind:  m.items[i].accountActionKind,
						alias: m.items[i].accountAlias,
						home:  m.items[i].accountHome,
					}
					m.done = true
					return m, tea.Quit
				}
				if m.items[i].isToggleControl {
					allChecked := true
					for j := range m.items {
						if isControlItem(m.items[j]) {
							continue
						}
						if !m.items[j].check {
							allChecked = false
							break
						}
					}
					for j := range m.items {
						if isControlItem(m.items[j]) {
							continue
						}
						m.items[j].check = !allChecked
					}
				} else {
					m.items[i].check = !m.items[i].check
				}
				m.syncCredentialsSection("")
			}
			return m, nil
		}
		switch msg.String() {
		case "ctrl+c", "ctrl+q", "q":
			m.cancelled = true
			m.done = true
			return m, tea.Quit
		case "up":
			m.move(-1)
		case "down":
			m.move(1)

		}
	}
	return m, nil
}

func (m *configModel) move(delta int) {
	i := m.index()
	if i < 0 {
		return
	}
	m.items[i].cursor = false
	n := i + delta
	if n < 0 {
		n = len(m.items) - 1
	}
	if n >= len(m.items) {
		n = 0
	}
	m.items[n].cursor = true
	m.clampOffset()
}

// syncAccountsSection rebuilds the items list from the manage group's state:
// account rows (and their reconnect/disconnect actions) exist only while the
// "Manage existing accounts" group is expanded, and an account's actions
// exist only while that account row is expanded. The cursor follows its row
// through the rebuild and lands on the manage row when its row disappeared.
func (m *configModel) syncAccountsSection() {
	defer m.clampOffset()
	cursor := m.index()
	var restore string
	if cursor >= 0 {
		it := m.items[cursor]
		switch {
		case it.isAccountRow:
			restore = "row:" + it.accountAlias
			m.items[cursor].cursor = false
		case it.isAccountActionRow:
			restore = "action:" + it.accountActionKind + ":" + it.accountAlias
			m.items[cursor].cursor = false
		}
	}

	var out []toolItem
	for _, it := range m.items {
		if it.isAccountRow || it.isAccountActionRow {
			continue
		}
		out = append(out, it)
		if it.isManageAccountsRow && m.manageExpanded {
			for _, account := range usage.AccountsForProvider("codex") {
				row := toolItem{
					isAccountRow: true,
					accountAlias: account.Name,
					accountHome:  account.Home,
				}
				out = append(out, row)
				if m.accountExpanded[account.Name] {
					out = append(out,
						accountActionItem(account.Name, account.Home, "reconnect"),
						accountActionItem(account.Name, account.Home, "disconnect"),
					)
				}
			}
		}
	}
	m.items = out

	apply := func(key string) bool {
		for i := range m.items {
			it := m.items[i]
			switch {
			case it.isAccountRow:
				if key == "row:"+it.accountAlias {
					m.items[i].cursor = true
					return true
				}
			case it.isAccountActionRow:
				if key == "action:"+it.accountActionKind+":"+it.accountAlias {
					m.items[i].cursor = true
					return true
				}
			}
		}
		return false
	}
	if restore != "" && apply(restore) {
		return
	}
	// The cursor's row was hidden by the collapse: park it on the manage row.
	if restore != "" {
		for i := range m.items {
			if m.items[i].isManageAccountsRow {
				m.items[i].cursor = true
				return
			}
		}
	}
}

func (m configModel) index() int {
	for i := range m.items {
		if m.items[i].cursor {
			return i
		}
	}
	return -1
}

func (m configModel) View() string {
	if m.credentialResult != nil {
		return m.credentialResultView()
	}
	from, to := m.visibleItems()

	// Assemble the view as ranked lines: when the terminal is too small for
	// the full layout, chrome drops in rank order (help lines, blank, scroll
	// indicators, header) before any item row is sacrificed. The alt screen
	// has no scrollback, so an oversized view would clip its top.
	type viewLine struct {
		text string
		rank int // higher drops first; 0 never drops
	}
	lines := []viewLine{{text: "? Select tools to enable for agent-update:", rank: 1}}
	if from > 0 {
		lines = append(lines, viewLine{text: fmt.Sprintf("  ↑ %d more", from), rank: 2})
	}
	for _, it := range m.items[from:to] {
		for _, text := range m.renderItemLines(it) {
			lines = append(lines, viewLine{text: text})
		}
	}
	if more := len(m.items) - to; more > 0 {
		lines = append(lines, viewLine{text: fmt.Sprintf("  ↓ %d more", more), rank: 2})
	}
	if status := m.lastCredentialTestLine(); status != "" {
		lines = append(lines, viewLine{text: status})
	}
	lines = append(lines,
		viewLine{text: "", rank: 3},
		viewLine{text: "[Use ↑/↓ to move]", rank: 4},
		viewLine{text: "[Use Enter to toggle current item]", rank: 4},
		viewLine{text: "[Choose all/none row toggles all tools]", rank: 4},
		viewLine{text: "[Move to last 'Confirm' row and press Enter to save, Ctrl+C/Ctrl+Q to exit]", rank: 4},
	)

	for m.viewHeight > 0 && len(lines) > m.viewHeight {
		drop := -1
		best := 0
		for i, l := range lines {
			if l.rank > best {
				best = l.rank
				drop = i
			}
		}
		if drop == -1 {
			break
		}
		lines = append(lines[:drop], lines[drop+1:]...)
	}

	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.text)
		b.WriteString("\n")
	}
	return b.String()
}

// renderItemLines renders one item as a single name row (no icon art).
func (m configModel) renderItemLines(it toolItem) []string {
	mark := "[ ]"
	if it.check {
		mark = "[x]"
	}
	cursor := " "
	if it.cursor {
		cursor = ">"
	}

	nameText := it.tool.Name
	if it.isToggleControl {
		allChecked := true
		for _, x := range m.items {
			if isControlItem(x) {
				continue
			}
			if !x.check {
				allChecked = false
				break
			}
		}
		if allChecked {
			nameText = "Choose none"
		} else {
			nameText = "Choose all"
		}
	}

	name := it.tool.Colorize(nameText)
	if it.cursor {
		name = it.tool.ColorizeWithBackgroundBlackText(nameText)
	}

	if label, ok := m.credentialLabel(it); ok {
		return []string{fmt.Sprintf("%s%s", cursor, label)}
	}
	if it.isAddAccountControl {
		// An action, not a checkbox: render with the ➕ icon instead of a
		// toggle mark so it doesn't read as a selectable tool. The indent is
		// the mark's width ("[x]" plus its trailing space), so ➕ starts in
		// the same column as the tool names ("OpenAI Codex" et al) — the same
		// alignment a tab character would land on, but terminal-independent.
		return []string{fmt.Sprintf("%s    ➕ %s", cursor, name)}
	}
	if it.isManageAccountsRow {
		marker := "▸"
		if m.manageExpanded {
			marker = "▾"
		}
		label := fmt.Sprintf("Manage existing accounts (%d)", it.manageCount)
		if it.cursor {
			label = it.tool.ColorizeWithBackgroundBlackText(label)
		} else {
			label = it.tool.Colorize(label)
		}
		return []string{fmt.Sprintf("%s%s %s", cursor, marker, label)}
	}
	if it.isAccountRow {
		// Registered account: label only, with a hint when its home directory
		// is gone and an expand marker while its actions are visible.
		marker := "▸"
		if it.accountExpanded {
			marker = "▾"
		}
		state := ""
		if _, err := os.Stat(it.accountHome); err != nil {
			state = " (missing)"
		}
		return []string{fmt.Sprintf("%s%s codex:%s%s", cursor, marker, it.tool.Colorize(it.accountAlias), state)}
	}
	if it.isAccountActionRow {
		icon := "🔄"
		if it.accountActionKind == "disconnect" {
			icon = "❌"
		}
		label := "Reconnect"
		if it.accountActionKind == "disconnect" {
			label = "Disconnect"
		}
		return []string{fmt.Sprintf("%s    %s %s", cursor, icon, it.tool.Colorize(label))}
	}
	return []string{fmt.Sprintf("%s%s %s", cursor, mark, name)}
}
