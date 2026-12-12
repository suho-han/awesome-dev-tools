package usage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/spf13/viper"
)

func TestPrintJSON_SummarySchemaAndCounts(t *testing.T) {
	results := []UsageResult{
		{Provider: "alpha", Plan: "plus", PlanSource: "codex auth.jwt id_token", Status: "ok", Used: "10"},
		{Provider: "beta", Status: "ok", Used: "n/a"},                                          // warn: no numeric usage
		{Provider: "cursor", Status: "ok", Used: "0", Message: "No data: No local logs found"}, // warn: zero with not-found signal
		{Provider: "delta", Status: "warn", AuthRequired: true, Used: "0", Message: "Authentication required"},
		{Provider: "gamma", Status: "error", Used: "n/a"},
	}

	output := captureStdout(t, func() {
		if err := PrintJSON(results); err != nil {
			t.Fatalf("PrintJSON returned error: %v", err)
		}
	})

	var payload struct {
		Summary struct {
			Total int `json:"total"`
			OK    int `json:"ok"`
			Warn  int `json:"warn"`
			Error int `json:"error"`
		} `json:"summary"`
		Results []map[string]any `json:"results"`
	}

	if err := json.Unmarshal([]byte(output), &payload); err != nil {
		t.Fatalf("failed to parse PrintJSON output: %v\noutput=%s", err, output)
	}

	if payload.Summary.Total != 5 || payload.Summary.OK != 1 || payload.Summary.Warn != 3 || payload.Summary.Error != 1 {
		t.Fatalf("unexpected summary counts: %+v", payload.Summary)
	}
	if len(payload.Results) != 5 {
		t.Fatalf("expected 5 results, got %d", len(payload.Results))
	}
	if payload.Results[0]["provider"] != "alpha" || payload.Results[1]["provider"] != "beta" || payload.Results[2]["provider"] != "cursor" || payload.Results[3]["provider"] != "delta" || payload.Results[4]["provider"] != "gamma" {
		t.Fatalf("result order changed unexpectedly: %+v", payload.Results)
	}
	if _, ok := payload.Results[0]["period"]; ok {
		t.Fatalf("compact JSON should omit verbose fields like period: %+v", payload.Results[0])
	}
	if payload.Results[0]["plan"] != "plus" {
		t.Fatalf("expected compact JSON to include plan, got %+v", payload.Results[0])
	}
	if payload.Results[0]["plan_source"] != "codex auth.jwt id_token" {
		t.Fatalf("expected compact JSON to include plan_source, got %+v", payload.Results[0])
	}
	if payload.Results[3]["auth_required"] != true {
		t.Fatalf("authentication warning lost its reconnect signal: %+v", payload.Results[3])
	}
	if _, ok := payload.Results[4]["auth_required"]; ok {
		t.Fatalf("unrelated error should not request a login: %+v", payload.Results[4])
	}
}

func TestClassifySummaryStatus(t *testing.T) {
	tests := []struct {
		name string
		in   UsageResult
		want string
	}{
		{name: "ok numeric usage", in: UsageResult{Status: "ok", Used: "12"}, want: "ok"},
		{name: "ok but na usage", in: UsageResult{Status: "ok", Used: "n/a"}, want: "warn"},
		{name: "ok but zero with no-data message", in: UsageResult{Status: "ok", Used: "0", Message: "No data: No local logs found"}, want: "warn"},
		{name: "ok but partial message", in: UsageResult{Status: "ok", Used: "22", Message: "Partial: weekly bucket only"}, want: "warn"},
		{name: "ok zero real value", in: UsageResult{Status: "ok", Used: "0", Message: "Fetched from Cursor API"}, want: "ok"},
		{name: "explicit warn", in: UsageResult{Status: "warn", Used: "0"}, want: "warn"},
		{name: "error", in: UsageResult{Status: "error", Used: "0"}, want: "error"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := classifySummaryStatus(tc.in)
			if got != tc.want {
				t.Fatalf("classifySummaryStatus(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestUsageParsingLogic(t *testing.T) {
	jsonData := `{"five_hour": {"utilization": 42.5}}`

	var data struct {
		FiveHour struct {
			Utilization float64 `json:"utilization"`
		} `json:"five_hour"`
	}

	err := json.Unmarshal([]byte(jsonData), &data)
	if err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if data.FiveHour.Utilization != 42.5 {
		t.Errorf("Expected 42.5, got %f", data.FiveHour.Utilization)
	}
}

func TestMockServer(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"five_hour": {"utilization": 42.5}}`)
	}))
	defer ts.Close()

	resp, err := http.Get(ts.URL)
	if err != nil {
		t.Fatalf("GET failed: %v", err)
	}
	defer resp.Body.Close()

	var data struct {
		FiveHour struct {
			Utilization float64 `json:"utilization"`
		} `json:"five_hour"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	if data.FiveHour.Utilization != 42.5 {
		t.Errorf("Expected 42.5, got %f", data.FiveHour.Utilization)
	}
}

func TestSelectedTools_RespectsEnabledTools(t *testing.T) {
	oldOrder := viper.GetStringSlice("agent_order")
	oldEnabled := viper.GetStringSlice("enabled_tools")
	t.Cleanup(func() {
		viper.Set("agent_order", oldOrder)
		viper.Set("enabled_tools", oldEnabled)
	})

	viper.Set("agent_order", []string{"agy", "claude", "cursor-agent", "copilot", "opencode", "codex"})
	viper.Set("enabled_tools", []string{"codex", "opencode"})

	selected := SelectedTools()
	if len(selected) != 2 {
		t.Fatalf("expected 2 selected tools, got %d", len(selected))
	}
	// Filtering honors enabled_tools, but the sequence follows agent_order
	// (the execution priority), matching GetUsage's requested-name ordering.
	if selected[0].BinaryName != "opencode" || selected[1].BinaryName != "codex" {
		t.Fatalf("unexpected selected order: %s, %s", selected[0].BinaryName, selected[1].BinaryName)
	}
}

func TestColorizeHelpers_DarkTerminalFriendly(t *testing.T) {
	provider := colorizeProvider("cursor", "cursor")
	if !strings.Contains(provider, "\x1b[1;94m") {
		t.Fatalf("expected bright ANSI code for provider, got %q", provider)
	}

	status := colorizeStatus("warn", "warn")
	if !strings.Contains(status, "\x1b[1;93m") {
		t.Fatalf("expected bright yellow for warn status, got %q", status)
	}

	msg := colorizeMessage("something happened", "error")
	if !strings.Contains(msg, "\x1b[91m") {
		t.Fatalf("expected red message tint for error, got %q", msg)
	}
}

func TestTableWidthHelpers(t *testing.T) {
	if got := tableMessageWidth(80); got != 10 {
		t.Fatalf("expected width 10 at 80 cols, got %d", got)
	}
	if got := tableMessageWidth(100); got != 20 {
		t.Fatalf("expected width 20 at 100 cols, got %d", got)
	}
	if got := truncateText("abcdefghijklmnopqrstuvwxyz", 10); got != "abcdefg..." {
		t.Fatalf("unexpected truncateText result: %q", got)
	}
}

func TestProviderDisplayLabel_IconCapability(t *testing.T) {
	t.Setenv("OCT_NO_ICONS", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LC_ALL", "en_US.UTF-8")

	if got := providerDisplayLabel("Cursor"); got != "▣ Cursor" {
		t.Fatalf("expected cursor icon label, got %q", got)
	}
	if got := providerDisplayLabel("Antigravity"); got != "✨ Antigravity" {
		t.Fatalf("expected antigravity icon label, got %q", got)
	}
	if got := providerDisplayLabel("OpenCode"); got != "🧩 OpenCode" {
		t.Fatalf("expected opencode icon label, got %q", got)
	}

	t.Setenv("TERM", "dumb")
	if got := providerDisplayLabel("Cursor"); got != "Cursor" {
		t.Fatalf("expected plain provider for dumb term, got %q", got)
	}
}

func TestRenderTableShowsRemainingForPercentBuckets(t *testing.T) {
	t.Setenv("OCT_NO_ICONS", "1")

	var buf bytes.Buffer
	RenderTable(&buf, []UsageResult{{
		Provider: "claude-code",
		Status:   "ok",
		Used:     "12.0",
		Limit:    "100",
		Unit:     "percent",
		Buckets:  map[string]string{"5h": "12.0", "7d": "41.0"},
	}})

	out := buf.String()
	if !strings.Contains(out, "5h 88.0% left") || !strings.Contains(out, "7d 59.0% left") {
		t.Fatalf("expected remaining percent buckets in table, got:\n%s", out)
	}
}

func TestRenderTableShowsAllAntigravityModelBuckets(t *testing.T) {
	t.Setenv("OCT_NO_ICONS", "1")
	t.Setenv("COLUMNS", "100")

	future5h := time.Now().Add(2*time.Hour + 15*time.Minute).UTC().Format(time.RFC3339)
	future7d := time.Now().Add(6*24*time.Hour + 20*time.Hour).UTC().Format(time.RFC3339)

	var buf bytes.Buffer
	RenderTable(&buf, []UsageResult{{
		Provider: "antigravity",
		Status:   "ok",
		Used:     "64.0",
		Limit:    "100",
		Unit:     "percent",
		Source:   "agy-cli",
		Message:  "Usage parsed from agy usage",
		Buckets: map[string]string{
			"model:Claude/GPT 5h":     "64.0",
			"model:Claude/GPT 7d":     "32.0",
			"model:Gemini 4 Argon 7d": "0.0",
			"model:Gemini 5h":         "56.0",
			"model:Gemini 7d":         "18.0",
		},
		BucketResets: map[string]string{
			"model:Claude/GPT 5h":     future5h,
			"model:Claude/GPT 7d":     future7d,
			"model:Gemini 4 Argon 7d": future7d,
			"model:Gemini 5h":         future5h,
			"model:Gemini 7d":         future7d,
		},
	}})

	ansiRe := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	out := ansiRe.ReplaceAllString(buf.String(), "")
	for _, want := range []string{
		"Claude/GPT 5h 36.0% left (resets in ",
		"Claude/GPT 7d 68.0% left (resets in ",
		"Gemini 4 Argon 7d 100.0% left (resets in ",
		"Gemini 5h 44.0% left (resets in ",
		"Gemini 7d 82.0% left (resets in ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in rendered table, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "...") {
		t.Fatalf("expected no truncation in Antigravity card, got:\n%s", out)
	}

	lines := strings.Split(strings.TrimSpace(out), "\n")
	wantWidth := utf8.RuneCountInString(lines[0])
	for i, line := range lines {
		if got := utf8.RuneCountInString(line); got != wantWidth {
			t.Fatalf("line %d rune width = %d, want %d: %q", i, got, wantWidth, line)
		}
	}
}

func TestUsageSummaryDisplayInvertsQuotaBucket(t *testing.T) {
	// Copilot-style result: percent inversion doesn't apply to r.Used/r.Unit
	// (a raw AIC count), but the pre-computed "quota" bucket is still a
	// used-percentage and must be inverted like every other percent bucket
	// instead of being labeled "used".
	r := UsageResult{
		Provider: "copilot",
		Used:     "117",
		Limit:    "200",
		Unit:     "AIC",
		Buckets:  map[string]string{"quota": "58.3"},
	}

	if got, want := usageSummaryDisplay(r), "117/200 AIC (41.7% left)"; got != want {
		t.Fatalf("usageSummaryDisplay = %q, want %q", got, want)
	}
}

func TestUsageSummaryDisplayShowsScopedWeeklyAfterSevenDay(t *testing.T) {
	r := UsageResult{
		Provider: "claude-code",
		Used:     "1.0",
		Unit:     "percent",
		Buckets:  map[string]string{"5h": "1.0", "7d": "0.0", "7d:Fable": "12.5"},
	}
	if got, want := usageSummaryDisplay(r), "5h 99.0% left · 7d 100.0% left · Fable 87.5% left"; got != want {
		t.Fatalf("usageSummaryDisplay = %q, want %q", got, want)
	}
	// The card puts the scoped window on its own line so it is never truncated.
	if got, want := usageSummaryLines(r), []string{"5h 99.0% left · 7d 100.0% left", "Fable 87.5% left"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("usageSummaryLines = %q, want %q", got, want)
	}
}

func TestCompactTitleHandlesQuotaBucketDespiteNonPercentUnit(t *testing.T) {
	// Copilot stores its pre-computed percentage under Buckets["quota"] while
	// r.Unit is "AIC" (a count unit), not "percent". Regression guard for a
	// bug where CompactTitle's percent-unit gate ran before the quota check,
	// so the Go-side compact title (and, transitively, the legacy menubar)
	// always rendered "P-?" for Copilot while the Swift menubar -- fixed to
	// read the same quota bucket -- rendered a real number. Values here
	// match TestUsageSnapshotSurfacesQuotaBucketWhenNoTimeWindowPresent in
	// macos/OctMenubar so the two stay in lockstep.
	r := UsageResult{
		Provider: "copilot",
		Used:     "117",
		Limit:    "200",
		Unit:     "AIC",
		Buckets:  map[string]string{"quota": "58.3"},
	}

	if got, want := CompactTitle([]UsageResult{r}), "P-42%"; got != want {
		t.Fatalf("CompactTitle = %q, want %q", got, want)
	}
}

func TestRenderCompactRemainingUsesProviderInitialsAndRemainingPercent(t *testing.T) {
	var buf bytes.Buffer
	RenderCompactRemaining(&buf, []UsageResult{
		{Provider: "claude-code", Unit: "percent", Used: "55.0", Buckets: map[string]string{"5h": "55.0"}},
		{Provider: "commandcode", Unit: "percent", Used: "25.0", Buckets: map[string]string{"5h": "25.0"}},
		{Provider: "codex", Unit: "percent", Used: "80.0", Buckets: map[string]string{"5h": "80.0", "7d": "75.0"}},
		{Provider: "antigravity", Unit: "percent", Used: "12.4", Buckets: map[string]string{"model:gemini-2.5-pro": "12.4"}},
		{Provider: "opencode", Status: "warn", Used: "n/a", Unit: "percent"},
	})

	if got, want := strings.TrimSpace(buf.String()), "C-45% D-75% X-25% G-88% O-?"; got != want {
		t.Fatalf("RenderCompactRemaining output = %q, want %q", got, want)
	}
}
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe failed: %v", err)
	}
	os.Stdout = w

	fn()

	_ = w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r); err != nil {
		t.Fatalf("read pipe failed: %v", err)
	}
	_ = r.Close()
	return strings.TrimSpace(buf.String())
}

func TestTruncateTextRuneSafe(t *testing.T) {
	// Korean characters are 3 bytes each; a naive byte cut would split one
	// and emit invalid UTF-8.
	got := truncateText("가나다라마", 10)
	if got != "가나..." {
		t.Fatalf("unexpected truncate result: %q", got)
	}
	if !utf8.ValidString(strings.TrimSuffix(got, "...")) {
		t.Fatalf("truncated text is not valid UTF-8: %q", got)
	}
}

func TestSelectedStandaloneNames(t *testing.T) {
	oldOrder := viper.GetStringSlice("agent_order")
	oldEnabled := viper.GetStringSlice("enabled_tools")
	t.Cleanup(func() {
		viper.Set("agent_order", oldOrder)
		viper.Set("enabled_tools", oldEnabled)
	})

	// enabled_tools is authoritative: a standalone listed only in agent_order
	// is opted out, one listed in enabled_tools is opted in, unlisted ones
	// never appear, and the requested order is preserved.
	viper.Set("agent_order", []string{"grok", "codex", "zai"})
	viper.Set("enabled_tools", []string{"codex", "zai"})

	got := SelectedStandaloneNames()
	if len(got) != 1 || got[0] != "zai" {
		t.Fatalf("SelectedStandaloneNames = %v, want [zai]", got)
	}

	// With enabled_tools empty, agent_order listing opts the provider in.
	viper.Set("enabled_tools", []string{})
	viper.Set("agent_order", []string{"grok", "codex", "zai"})
	got = SelectedStandaloneNames()
	if len(got) != 2 || got[0] != "grok" || got[1] != "zai" {
		t.Fatalf("SelectedStandaloneNames = %v, want [grok zai]", got)
	}

	// Nothing listed -> nothing fetched.
	viper.Set("agent_order", []string{"codex", "claude"})
	got = SelectedStandaloneNames()
	if len(got) != 0 {
		t.Fatalf("SelectedStandaloneNames = %v, want empty", got)
	}
}

// Shared with UsageSnapshotTests.swift so both displays agree on ordering,
// remaining percentages, and the weekly preference for Codex.
func TestSharedUsageDisplay(t *testing.T) {
	data, err := os.ReadFile("../../testdata/usage-display.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Results  []UsageResult
		Expected struct {
			Title   string
			Metrics [][]string
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if got := CompactTitle(fixture.Results); got != fixture.Expected.Title {
		t.Errorf("title=%q, want %q", got, fixture.Expected.Title)
	}
	var metrics [][]string
	for _, result := range fixture.Results {
		metrics = append(metrics, strings.Split(strings.ReplaceAll(usageSummaryDisplay(result), "% left", "%"), " · "))
	}
	if !reflect.DeepEqual(metrics, fixture.Expected.Metrics) {
		t.Errorf("metrics=%v, want %v", metrics, fixture.Expected.Metrics)
	}
}
