package cmd

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

// monitorIsTTY reports whether stdout is an interactive terminal; swap in
// tests. Non-TTY runs (pipes, cron, `--once | tee`) get plain output.
var monitorIsTTY = func() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

var monitorCmd = &cobra.Command{
	Use:     "monitor",
	GroupID: "core",
	Short:   "📡 Always-on usage monitoring screen",
	Long: `Keep refreshing a live usage table for all enabled providers.

Runs until interrupted on a terminal. Piped or non-interactive stdout
(e.g. oct monitor --once | tee file) automatically switches to plain
one-shot text: no screen clearing and no control hints.`,
	Example: `  oct monitor                          live full-screen view (default 30s refresh)
  oct monitor --once                   one snapshot and exit
  oct monitor --compact --interval 10s compact columns, faster refresh
  oct monitor --once | tee usage.txt   piped runs print plain text`,
	RunE: func(cmd *cobra.Command, args []string) error {
		interval, _ := cmd.Flags().GetDuration("interval")
		statePath, _ := cmd.Flags().GetString("state-path")
		once, _ := cmd.Flags().GetBool("once")
		sortBy, _ := cmd.Flags().GetString("sort-by")
		desc, _ := cmd.Flags().GetBool("desc")
		top, _ := cmd.Flags().GetInt("top")
		compact, _ := cmd.Flags().GetBool("compact")

		if interval <= 0 {
			interval = 30 * time.Second
		}
		interactive := monitorIsTTY()

		runOnce := func() {
			results, err := usageFetcher(cmd.Context())
			now := time.Now()
			if err != nil {
				// Transient fetch failure: report and keep the loop alive.
				fmt.Fprintf(cmd.ErrOrStderr(), "[%s] error: %v\n", now.Format("2006-01-02 15:04:05"), err)
				return
			}
			visible := results
			if strings.TrimSpace(sortBy) != "" {
				visible = sortMonitorResults(results, sortBy, desc)
			}
			if top > 0 && top < len(visible) {
				visible = visible[:top]
			}
			printMonitorScreen(visible, now, compact, interactive)
			if !usage.HistoryDisabledByEnv() {
				if err := usage.AppendHistory("", results, now); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "history write error: %v\n", err)
				}
			}
			if err := usage.SaveSnapshot(statePath, results, now); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "snapshot write error: %v\n", err)
			}
		}

		runOnce()
		if once || !interactive {
			return nil
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-cmd.Context().Done():
				return cmd.Context().Err()
			case <-ticker.C:
				runOnce()
			}
		}
	},
}

func printMonitorScreen(results []usage.UsageResult, now time.Time, compact bool, interactive bool) {
	width := monitorTerminalWidth()
	if width <= 100 {
		compact = true
	}
	msgWidth := monitorMessageWidth(width)

	// All surfaces show remaining usage; the "remaining" column header names
	// the inverted numbers below (unlike the `oct usage` table, which also
	// appends a "% left" suffix).
	usedColumnLabel := "remaining"

	if interactive {
		fmt.Print("\033[H\033[2J") // clear screen
	}
	fmt.Printf("oct monitor  |  %s\n", now.Format("2006-01-02 15:04:05"))
	fmt.Println(strings.Repeat("-", width))
	if compact {
		fmt.Printf("%-14s %-8s %-8s %-8s %-8s %-10s\n", "provider", "5h", "7d", "1m", "sev", "status")
	} else {
		fmt.Printf("%-14s %-8s %-8s %-8s %-8s %-10s %-10s %-8s %s\n", "provider", "5h", "7d", "1m", "sev", usedColumnLabel, "limit", "status", "message")
	}

	for _, r := range results {
		five := bucketVal(r, "5h")
		seven := bucketVal(r, "7d")
		month := bucketVal(r, "1m")
		sev := colorizeSeverityLabel(usageSeverity(r))
		u := r.Used
		if rem, ok := usageRemaining(r.Used, r.Unit); ok {
			u = rem
		}
		msg := truncateMonitorText(r.Message, msgWidth)
		statusLabel := colorizeMonitorStatus(r.Status)
		providerLabel := colorizeMonitorProvider(monitorProviderDisplayLabel(r.Provider))
		if compact {
			fmt.Printf("%s %s %s %s %s %s\n",
				padANSI(providerLabel, 14),
				padANSI(five, 8),
				padANSI(seven, 8),
				padANSI(month, 8),
				padANSI(sev, 8),
				padANSI(statusLabel, 10),
			)
		} else {
			fmt.Printf("%s %s %s %s %s %s %s %s %s\n",
				padANSI(providerLabel, 14),
				padANSI(five, 8),
				padANSI(seven, 8),
				padANSI(month, 8),
				padANSI(sev, 8),
				padANSI(u, 10),
				padANSI(r.Limit, 10),
				padANSI(statusLabel, 8),
				msg,
			)
		}
	}

	fmt.Println()
	fmt.Printf("snapshot: %s\n", usage.DefaultSnapshotPath())
	if interactive {
		fmt.Println("Ctrl+C to stop")
	}
}

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func monitorTerminalWidth() int {
	if raw := strings.TrimSpace(os.Getenv("COLUMNS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 40 {
			return n
		}
	}
	return 100
}

func monitorMessageWidth(width int) int {
	switch {
	case width <= 100:
		return 0
	case width <= 120:
		return 20
	default:
		return 32
	}
}

// truncateMonitorText shares the menubar implementation: both truncate the
// same kind of CLI-derived text and must stay rune-safe.
func truncateMonitorText(s string, max int) string {
	return truncateMenubarText(s, max)
}

func padANSI(s string, width int) string {
	visible := visibleLenANSI(s)
	if visible >= width {
		return s
	}
	return s + strings.Repeat(" ", width-visible)
}

func visibleLenANSI(s string) int {
	plain := ansiEscapePattern.ReplaceAllString(s, "")
	return len([]rune(plain))
}

func colorizeMonitorProvider(provider string) string {
	p := strings.ToLower(provider)
	code := ""
	switch {
	case strings.Contains(p, "antigravity"), strings.Contains(p, "gemini"):
		code = "94"
	case strings.Contains(p, "claude"):
		code = "93"
	case strings.Contains(p, "commandcode"), strings.Contains(p, "command code"):
		code = "94"
	case strings.Contains(p, "codex"), strings.Contains(p, "openai"):
		code = "96"
	case strings.Contains(p, "copilot"), strings.Contains(p, "github"):
		code = "95"
	case strings.Contains(p, "cursor"):
		code = "94"
	case strings.Contains(p, "opencode"):
		code = "97"
	}
	if code == "" {
		return provider
	}
	return "\x1b[1;" + code + "m" + provider + "\x1b[0m"
}

func colorizeSeverityLabel(sev string) string {
	switch strings.ToUpper(strings.TrimSpace(sev)) {
	case "CRIT":
		return "\x1b[1;91mCRIT\x1b[0m"
	case "WARN":
		return "\x1b[1;93mWARN\x1b[0m"
	case "OK":
		return "\x1b[1;92mOK\x1b[0m"
	default:
		return "\x1b[1;90m" + sev + "\x1b[0m"
	}
}

func colorizeMonitorStatus(status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "ok":
		return "\x1b[1;92mok\x1b[0m"
	case "warn":
		return "\x1b[1;93mwarn\x1b[0m"
	default:
		return "\x1b[1;91m" + status + "\x1b[0m"
	}
}

func monitorProviderDisplayLabel(provider string) string {
	if !monitorSupportsProviderIcons() {
		return provider
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	switch {
	case strings.Contains(p, "antigravity"), strings.Contains(p, "gemini"):
		return "✨ " + provider
	case strings.Contains(p, "cursor"):
		return "▣ " + provider
	case strings.Contains(p, "opencode"):
		return "🧩 " + provider
	case strings.Contains(p, "commandcode"), strings.Contains(p, "command code"):
		return "⌘ " + provider
	default:
		return provider
	}
}

func monitorSupportsProviderIcons() bool {
	if isTruthyEnv(os.Getenv("OCT_NO_ICONS")) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	if os.Getenv("WT_SESSION") != "" {
		return true
	}
	locale := strings.ToUpper(strings.TrimSpace(os.Getenv("LC_ALL")))
	if locale == "" {
		locale = strings.ToUpper(strings.TrimSpace(os.Getenv("LC_CTYPE")))
	}
	if locale == "" {
		locale = strings.ToUpper(strings.TrimSpace(os.Getenv("LANG")))
	}
	return strings.Contains(locale, "UTF-8") || strings.Contains(locale, "UTF8")
}

func isTruthyEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// usageSeverity delegates to the shared internal/usage classification so
// monitor rows and statusline renderers can never disagree on thresholds.
func usageSeverity(r usage.UsageResult) string {
	return usage.UsageSeverity(r)
}

func sortMonitorResults(results []usage.UsageResult, sortBy string, desc bool) []usage.UsageResult {
	out := make([]usage.UsageResult, len(results))
	copy(out, results)
	k := strings.ToLower(strings.TrimSpace(sortBy))
	if k == "" {
		return out
	}
	getMetric := func(r usage.UsageResult, metric string) float64 {
		switch metric {
		case "used":
			if v, ok := strconvParseSafe(r.Used); ok {
				return v
			}
		case "5h", "7d", "1m":
			if raw, ok := r.Buckets[metric]; ok {
				if v, ok := strconvParseSafe(raw); ok {
					return v
				}
			}
		}
		return -1
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		var less bool
		switch k {
		case "used", "5h", "7d", "1m":
			av := getMetric(a, k)
			bv := getMetric(b, k)
			if av == bv {
				less = strings.ToLower(a.Provider) < strings.ToLower(b.Provider)
			} else {
				less = av < bv
			}
		default:
			less = strings.ToLower(a.Provider) < strings.ToLower(b.Provider)
		}
		if desc {
			return !less
		}
		return less
	})
	return out
}

func usageRemaining(raw string, unit string) (string, bool) {
	if !strings.EqualFold(unit, "percent") {
		return "", false
	}
	return usage.RemainingFromUsedPercent(raw)
}

// bucketVal resolves a bucket's display value for oct monitor's fixed-width
// columns and the legacy menubar's provider line/details. It intentionally
// omits the "% left" label that usage.BucketValue adds for the card-style
// `oct usage` table -- these are narrow, column-aligned surfaces where an
// extra label would break alignment -- but applies the identical used ->
// remaining inversion so the underlying numbers never disagree with it.
func bucketVal(r usage.UsageResult, key string) string {
	v := "-"
	if x, ok := r.Buckets[key]; ok && x != "" {
		v = x
	}
	if rem, ok := usageRemaining(v, r.Unit); ok {
		v = rem
	}
	if strings.EqualFold(r.Unit, "percent") && v != "-" {
		v += "%"
	}
	return v
}

func strconvParse(s string) (float64, error) {
	s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	return strconv.ParseFloat(s, 64)
}

func strconvParseSafe(s string) (float64, bool) {
	v, err := strconvParse(s)
	if err != nil {
		return 0, false
	}
	return v, true
}

func init() {
	rootCmd.AddCommand(monitorCmd)
	monitorCmd.Flags().Duration("interval", 30*time.Second, "refresh interval")
	monitorCmd.Flags().String("state-path", "", "snapshot file path (default: ~/.oct/state/usage-latest.json)")
	monitorCmd.Flags().Bool("once", false, "run one cycle and exit")
	monitorCmd.Flags().String("sort-by", "", "sort key: provider|used|5h|7d|1m (default: preserve configured order)")
	monitorCmd.Flags().Bool("desc", false, "sort descending")
	monitorCmd.Flags().Int("top", 0, "show top N providers (0=all)")
	monitorCmd.Flags().Bool("compact", false, "compact monitor output")
}
