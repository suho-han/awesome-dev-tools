package cmd

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestMenubarLoadingSnapshot(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	snap := buildMenubarLoadingSnapshot([]string{"Claude Code", "Codex"})
	if snap.Title != "oct" {
		t.Fatalf("Title = %q, want %q", snap.Title, "oct")
	}
	if !strings.Contains(snap.SummaryLine, "Loading usage") {
		t.Fatalf("SummaryLine = %q, want loading summary", snap.SummaryLine)
	}
	if len(snap.ProviderLines) != 2 {
		t.Fatalf("ProviderLines len = %d, want 2", len(snap.ProviderLines))
	}
}

func TestMenubarUsageSnapshotSupportsCompactTitleMode(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("menubar_title_mode", "compact")

	snap := buildMenubarUsageSnapshot([]usage.UsageResult{
		{Provider: "claude-code", Status: "ok", Used: "55.0", Unit: "percent", Buckets: map[string]string{"5h": "55.0"}},
		{Provider: "codex", Status: "ok", Used: "80.0", Unit: "percent", Buckets: map[string]string{"7d": "75.0"}},
	}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

	if got, want := snap.Title, "C-45% X-25%"; got != want {
		t.Fatalf("Title = %q, want %q", got, want)
	}
}

func TestMenubarUsageSnapshotDefaultsToOctTitleMode(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("menubar_title_mode", "oct")

	snap := buildMenubarUsageSnapshot([]usage.UsageResult{
		{Provider: "claude-code", Status: "ok", Used: "55.0", Unit: "percent", Buckets: map[string]string{"5h": "55.0"}},
	}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

	if snap.Title != "oct" {
		t.Fatalf("Title = %q, want oct", snap.Title)
	}
}

func TestMenubarOverviewAndProviderSectionLabels(t *testing.T) {
	if got := menubarOverviewTitle(); got != "One Click AI Tools" {
		t.Fatalf("menubarOverviewTitle = %q", got)
	}
	if got := menubarProviderSectionTitle(0); got != "Providers" {
		t.Fatalf("menubarProviderSectionTitle(0) = %q", got)
	}
	if got := menubarProviderSectionTitle(6); got != "Providers (6)" {
		t.Fatalf("menubarProviderSectionTitle(6) = %q", got)
	}
}

func TestMenubarUsageSnapshotSummarizesCounts(t *testing.T) {
	now := time.Date(2026, 6, 12, 14, 5, 6, 0, time.FixedZone("KST", 9*3600))
	results := []usage.UsageResult{
		{Provider: "Claude", Status: "ok", Used: "42", Unit: "percent", Buckets: map[string]string{"5h": "42"}},
		{Provider: "Codex", Status: "warn", Used: "88", Unit: "percent", Buckets: map[string]string{"5h": "88", "7d": "64"}},
		{Provider: "Copilot", Status: "error", Message: "auth missing"},
	}

	snap := buildMenubarUsageSnapshot(results, now)
	if snap.Title != "oct" {
		t.Fatalf("Title = %q, want %q", snap.Title, "oct")
	}
	if got := snap.SummaryLine; got != "3 providers · 1 ok · 1 warn · 1 error" {
		t.Fatalf("SummaryLine = %q", got)
	}
	if got := snap.UpdatedLine; got != "Last refresh: 14:05:06" {
		t.Fatalf("UpdatedLine = %q", got)
	}
	if len(snap.ProviderLines) != 3 {
		t.Fatalf("ProviderLines len = %d, want 3", len(snap.ProviderLines))
	}
}

func TestMenubarProviderLineIncludesScopedWeeklyBucket(t *testing.T) {
	line := menubarProviderLine(usage.UsageResult{
		Provider: "claude-code",
		Status:   "ok",
		Used:     "1",
		Unit:     "percent",
		Buckets:  map[string]string{"5h": "1", "7d": "0", "7d:Fable": "10"},
	})
	if want := "5h 99.0% · 7d 100.0% · Fable 90.0% · 1m -"; !strings.Contains(line, want) {
		t.Fatalf("line = %q, want substring %q", line, want)
	}
}

func TestMenubarProviderLineIncludesBadgeBucketsAndStatus(t *testing.T) {
	line := menubarProviderLine(usage.UsageResult{
		Provider: "Codex",
		Status:   "warn",
		Used:     "88",
		Unit:     "percent",
		Buckets: map[string]string{
			"5h": "88",
			"7d": "64",
		},
	})

	for _, want := range []string{"[warn]", "Codex", "5h 12.0%", "7d 36.0%"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line = %q, want substring %q", line, want)
		}
	}
}

func TestMenubarProviderLineShowsRemainingValues(t *testing.T) {
	line := menubarProviderLine(usage.UsageResult{
		Provider: "Codex",
		Status:   "warn",
		Used:     "88",
		Unit:     "percent",
		Buckets: map[string]string{
			"5h": "88",
			"7d": "64",
		},
	})

	for _, want := range []string{"5h 12", "7d 36"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line = %q, want substring %q", line, want)
		}
	}
	if strings.Contains(line, "5h 88%") || strings.Contains(line, "7d 64%") {
		t.Fatalf("line = %q, still shows used-mode values", line)
	}
}

func TestMenubarProviderLineOmitsMessageForOKStatus(t *testing.T) {
	line := menubarProviderLine(usage.UsageResult{
		Provider: "Copilot",
		Status:   "ok",
		Message:  "should stay hidden",
	})
	if strings.Contains(line, "should stay hidden") {
		t.Fatalf("line = %q, want ok provider message omitted", line)
	}
}

func TestMenubarUsageSnapshotTitleAndBodyAgreeInRemainingMode(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("menubar_title_mode", "compact")

	snap := buildMenubarUsageSnapshot([]usage.UsageResult{
		{Provider: "claude-code", Status: "ok", Used: "55.0", Unit: "percent", Buckets: map[string]string{"5h": "55.0"}},
	}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

	// Title mode "compact" and the provider dropdown line must report the
	// same remaining percentage.
	if got, want := snap.Title, "C-45%"; got != want {
		t.Fatalf("Title = %q, want %q", got, want)
	}
	if len(snap.ProviderLines) != 1 || !strings.Contains(snap.ProviderLines[0], "5h 45") {
		t.Fatalf("ProviderLines = %v, want 5h remaining value matching title", snap.ProviderLines)
	}
}

func TestMenubarUsageSnapshotTitleAndBodyAgreeForQuotaOnlyProvider(t *testing.T) {
	// Copilot has no 5h/7d/1m buckets, only a single pre-computed "quota"
	// percentage. Regression guard: CompactTitle already renders a real
	// number for this shape (usage.FallbackMetricsSummary fixed
	// compactValue's percent-unit gate), so the dropdown line/details
	// directly beneath it must show the same number instead of "5h - · 7d -
	// · 1m -" dashes for the identical result.
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("menubar_title_mode", "compact")

	result := usage.UsageResult{
		Provider: "copilot",
		Status:   "ok",
		Used:     "117",
		Limit:    "200",
		Unit:     "AIC",
		Buckets:  map[string]string{"quota": "58.3"},
	}

	snap := buildMenubarUsageSnapshot([]usage.UsageResult{result}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

	if got, want := snap.Title, "P-42%"; got != want {
		t.Fatalf("Title = %q, want %q", got, want)
	}
	if len(snap.ProviderLines) != 1 || !strings.Contains(snap.ProviderLines[0], "quota 41.7% left") {
		t.Fatalf("ProviderLines = %v, want quota remaining value matching title", snap.ProviderLines)
	}
	if strings.Contains(snap.ProviderLines[0], "5h - ") {
		t.Fatalf("ProviderLines = %v, still shows blank 5h/7d/1m dashes instead of the quota fallback", snap.ProviderLines)
	}

	details := menubarProviderDetails(result)
	found := false
	for _, line := range details {
		if strings.Contains(line, "quota 41.7% left") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("details = %#v, want a line reporting the quota fallback matching the title", details)
	}
}

func TestMenubarErrorSnapshotPreservesTimestamp(t *testing.T) {
	now := time.Date(2026, 6, 12, 14, 5, 6, 0, time.UTC)
	snap := buildMenubarErrorSnapshot([]string{"Claude Code"}, now, assertErr("boom"))
	if snap.Title != "oct" {
		t.Fatalf("Title = %q, want %q", snap.Title, "oct")
	}
	if !strings.Contains(snap.SummaryLine, "Refresh failed") {
		t.Fatalf("SummaryLine = %q, want refresh failure", snap.SummaryLine)
	}
	if got := snap.UpdatedLine; got != "Last refresh: 14:05:06" {
		t.Fatalf("UpdatedLine = %q", got)
	}
}

func TestMenubarShellQuote(t *testing.T) {
	got := shellQuote("/tmp/o'ct path")
	want := "'/tmp/o'\\''ct path'"
	if got != want {
		t.Fatalf("shellQuote = %q, want %q", got, want)
	}
}

func TestMenubarCommandUsesCurrentExecutable(t *testing.T) {
	got := buildMenubarExecCommand("/tmp/oct binary", "usage", "--json")
	want := "'/tmp/oct binary' 'usage' '--json'"
	if got != want {
		t.Fatalf("buildMenubarExecCommand = %q, want %q", got, want)
	}
}

func TestMenubarAppleScriptEscapesCommand(t *testing.T) {
	script := buildTerminalAppleScript(`'/tmp/oct' 'usage' '--flag=\\\"quoted\\\"'`)
	if !strings.Contains(script, `do script "'/tmp/oct' 'usage' '--flag=\\\\\\\"quoted\\\\\\\"'"`) {
		t.Fatalf("script = %q, want escaped do script payload", script)
	}
}

func TestMenubarProviderDetailsIncludesDeepStatus(t *testing.T) {
	details := menubarProviderDetails(usage.UsageResult{
		Provider:     "Codex",
		Plan:         "plus",
		PlanSource:   "codex auth.jwt id_token",
		Status:       "warn",
		Used:         "88",
		Limit:        "100",
		Unit:         "percent",
		Source:       "local",
		SourceDetail: "session logs",
		Message:      "approaching threshold",
		Buckets: map[string]string{
			"5h": "88",
			"7d": "64",
		},
	})

	for _, want := range []string{"Provider: Codex", "Status: warn", "5h: 12.0%", "7d: 36.0%", "Plan: plus", "Plan source: codex auth.jwt id_token", "Used: 88", "Limit: 100", "Source: local", "Detail: session logs", "Message: approaching threshold"} {
		found := false
		for _, got := range details {
			if strings.Contains(got, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("details = %#v, want substring %q", details, want)
		}
	}
}

func TestMenubarRefreshIntervalFallsBackAndFormatsLabel(t *testing.T) {
	if got := menubarRefreshInterval(""); got != time.Minute {
		t.Fatalf("menubarRefreshInterval(empty) = %s, want 1m", got)
	}
	if got := menubarRefreshInterval("90s"); got != 90*time.Second {
		t.Fatalf("menubarRefreshInterval(90s) = %s, want 90s", got)
	}
	if got := menubarAutoRefreshLabel(90 * time.Second); got != "Auto refresh: every 1m30s" {
		t.Fatalf("menubarAutoRefreshLabel = %q", got)
	}
}

func TestMenubarNextRefreshLabel(t *testing.T) {
	now := time.Date(2026, 6, 12, 15, 26, 4, 0, time.UTC)
	if got := menubarNextRefreshLabel(time.Time{}, time.Minute); got != "Next refresh: pending" {
		t.Fatalf("menubarNextRefreshLabel(zero) = %q", got)
	}
	if got := menubarNextRefreshLabel(now, time.Minute); got != "Next refresh: 15:27:04" {
		t.Fatalf("menubarNextRefreshLabel = %q", got)
	}
}

type staticErr string

func (e staticErr) Error() string { return string(e) }

func assertErr(msg string) error { return staticErr(msg) }

// TestTruncateMenubarText_RuneSafe pins UTF-8 integrity: provider messages
// can contain non-ASCII CLI output, and a byte-slice cut used to emit
// invalid UTF-8 into menu item titles.
func TestTruncateMenubarText_RuneSafe(t *testing.T) {
	in := "한글 오류 메시지 한글 오류 메시지 한글"
	got := truncateMenubarText(in, 20)
	if !utf8.ValidString(got) {
		t.Fatalf("truncateMenubarText produced invalid UTF-8: %q", got)
	}
	if got := truncateMonitorText("abcdefghijklmnopqrstuvwxyz", 10); got != "abcdefg..." {
		t.Fatalf("unexpected truncateMonitorText result: %q", got)
	}
	if got := truncateMenubarText("abc", 3); got != "abc" {
		t.Fatalf("short input must pass through: %q", got)
	}
	if got := truncateMenubarText("한글", 2); !utf8.ValidString(got) || got == "한글" {
		t.Fatalf("tiny budget must still stay rune-safe: %q", got)
	}
}
