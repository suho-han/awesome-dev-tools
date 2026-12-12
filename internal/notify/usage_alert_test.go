package notify

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestOverThresholdKeys(t *testing.T) {
	r := usage.UsageResult{
		Provider: "claude-code",
		Unit:     "percent",
		Used:     "82.5",
		Buckets: map[string]string{
			"5h": "90",
			"7d": "75",
		},
	}
	cfg := normalizeConfig(UsageAlertConfig{
		Enabled:          true,
		ThresholdPct:     80,
		GlobalThresholds: map[string]float64{"default": 80, "7d": 70},
	})
	hits := overThresholdKeys(r, cfg)
	if len(hits) != 3 {
		t.Fatalf("expected 3 hits, got %d", len(hits))
	}
}

func TestThresholdPriority(t *testing.T) {
	cfg := normalizeConfig(UsageAlertConfig{
		ThresholdPct:     80,
		GlobalThresholds: map[string]float64{"default": 80, "5h": 85},
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"default": 88, "5h": 92},
		},
	})
	if v := thresholdFor(cfg, "codex", "5h"); v != 92 {
		t.Fatalf("expected provider window threshold 92, got %.1f", v)
	}
	if v := thresholdFor(cfg, "codex", "7d"); v != 88 {
		t.Fatalf("expected provider default threshold 88, got %.1f", v)
	}
	if v := thresholdFor(cfg, "claude", "5h"); v != 85 {
		t.Fatalf("expected global window threshold 85, got %.1f", v)
	}
}

func TestCooldownStatePersistence(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	st := alertState{LastSent: map[string]time.Time{"claude:current": time.Now()}, LastThreshold: map[string]float64{"claude:current": 80}, SnoozedUntil: map[string]time.Time{"global": time.Now().Add(1 * time.Hour)}}
	if err := saveState(statePath, st); err != nil {
		t.Fatalf("saveState failed: %v", err)
	}
	loaded, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState failed: %v", err)
	}
	if len(loaded.LastSent) != 1 {
		t.Fatalf("expected one key in state, got %d", len(loaded.LastSent))
	}
	if loaded.LastThreshold["claude:current"] != 80 {
		t.Fatalf("expected threshold in state")
	}
}

func TestMaybeSendUsageAlertsWithQuietTimerAndEscalation(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	base := time.Date(2026, 5, 9, 1, 0, 0, 0, time.UTC)
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
		QuietUntil:      base.Add(4 * time.Hour),
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"5h": 85, "default": 80},
		},
	}

	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "86", Buckets: map[string]string{"5h": "86"}}}
	// quiet timer running -> suppress (<95)
	nowQuiet := base
	if err := MaybeSendUsageAlerts(results, cfg, nowQuiet); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected no notifications during quiet timer")
	}

	// timer expired -> send once
	now := base.Add(5 * time.Hour)
	if err := MaybeSendUsageAlerts(results, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount == 0 {
		t.Fatalf("expected notification after quiet hours")
	}
	baseCount := notifyCount

	// same threshold within cooldown -> no send
	if err := MaybeSendUsageAlerts(results, cfg, now.Add(10*time.Minute)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != baseCount {
		t.Fatalf("expected no duplicate notification in cooldown")
	}

	// escalated threshold (95) within cooldown -> send
	resultsEsc := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "96", Buckets: map[string]string{"5h": "96"}}}
	cfg.ProviderThreshold["codex"]["5h"] = 95
	if err := MaybeSendUsageAlerts(resultsEsc, cfg, now.Add(20*time.Minute)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != baseCount+1 {
		t.Fatalf("expected escalation notification within cooldown")
	}
}

func TestMaybeSendUsageAlertsConcurrentWritersKeepState(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyFn = func(title, message string) error { return nil }

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
	}

	const writers = 8
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			result := usage.UsageResult{
				Provider: fmt.Sprintf("provider-%d", n),
				Unit:     "percent",
				Used:     "90",
				Buckets:  map[string]string{"5h": "90"},
			}
			if err := MaybeSendUsageAlerts([]usage.UsageResult{result}, cfg, time.Now()); err != nil {
				t.Errorf("writer %d: %v", n, err)
			}
		}(i)
	}
	wg.Wait()

	st, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState after concurrent writers: %v", err)
	}
	providers := map[string]bool{}
	for key := range st.LastSent {
		providers[strings.SplitN(key, ":", 2)[0]] = true
	}
	if len(providers) != writers {
		t.Fatalf("expected %d providers recorded, got %d (lost updates)", writers, len(providers))
	}
	entries, err := os.ReadDir(filepath.Dir(statePath))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestSnoozeSuppression(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
	}
	now := time.Now()
	if err := SetSnooze(statePath, "", "", now.Add(1*time.Hour)); err != nil {
		t.Fatalf("SetSnooze failed: %v", err)
	}

	// Snooze suppresses every alert — there is no critical priority that
	// bypasses it anymore.
	belowCrit := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "96", Buckets: map[string]string{"5h": "96"}}}
	if err := MaybeSendUsageAlerts(belowCrit, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected snooze suppression below critical")
	}

	extreme := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "99", Buckets: map[string]string{"5h": "99"}}}
	if err := MaybeSendUsageAlerts(extreme, cfg, now.Add(1*time.Minute)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected snooze to suppress 99%% too (critical bypass removed)")
	}
}

func TestAlertPriority(t *testing.T) {
	// Hits only exist at or over their threshold, so the escalation is
	// exhaustion: over-threshold values are normal, 100% is high.
	if p := computeAlertPriority(92); p != alertPriorityNormal {
		t.Fatalf("expected normal for over-threshold but not exhausted, got %s", p)
	}
	if p := computeAlertPriority(100); p != alertPriorityHigh {
		t.Fatalf("expected high at 100%%, got %s", p)
	}
	if p := computeAlertPriority(105.5); p != alertPriorityHigh {
		t.Fatalf("expected high past exhaustion, got %s", p)
	}
}

func TestMaybeSendUsageAlertsMessageIncludesPriorityLabel(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	captured := ""
	notifyFn = func(title, message string) error {
		captured = message
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"5h": 90},
		},
	}
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "92", Buckets: map[string]string{"5h": "92"}}}
	if err := MaybeSendUsageAlerts(results, cfg, time.Now()); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if !strings.Contains(captured, "[NORMAL]") {
		t.Fatalf("expected [NORMAL] label for a value over the threshold but below 100%%, got %q", captured)
	}

	// A window at 100% escalates the label to high (past the cooldown so the
	// earlier 92% send does not suppress it).
	captured = ""
	results = []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "100", Buckets: map[string]string{"5h": "100"}}}
	if err := MaybeSendUsageAlerts(results, cfg, time.Now().Add(3*time.Hour)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if !strings.Contains(captured, "[HIGH]") {
		t.Fatalf("expected [HIGH] label at 100%%, got %q", captured)
	}
}

func TestCleanupExpiredSnooze(t *testing.T) {
	now := time.Now()
	st := alertState{SnoozedUntil: map[string]time.Time{
		"global":              now.Add(-1 * time.Minute),
		"provider:codex":      now.Add(10 * time.Minute),
		"window:5h":           now.Add(-2 * time.Minute),
		"provider:x:window:y": now.Add(5 * time.Minute),
	}}
	changed := cleanupExpiredSnooze(&st, now)
	if !changed {
		t.Fatalf("expected cleanup to report changes")
	}
	if _, ok := st.SnoozedUntil["global"]; ok {
		t.Fatalf("expected expired global snooze removed")
	}
	if _, ok := st.SnoozedUntil["window:5h"]; ok {
		t.Fatalf("expected expired window snooze removed")
	}
	if _, ok := st.SnoozedUntil["provider:codex"]; !ok {
		t.Fatalf("expected active provider snooze to remain")
	}
}

func TestThresholdPriority_WindowFallbackToGlobalDefault(t *testing.T) {
	cfg := normalizeConfig(UsageAlertConfig{
		ThresholdPct:     80,
		GlobalThresholds: map[string]float64{"default": 81},
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"7d": 93},
		},
	})

	if got := thresholdFor(cfg, "codex", "5h"); got != 81 {
		t.Fatalf("expected fallback to global default 81 for missing codex/5h, got %.1f", got)
	}
}

func TestSnoozeScopeSpecificity(t *testing.T) {
	now := time.Now()
	st := alertState{SnoozedUntil: map[string]time.Time{
		snoozeKey("codex", "5h"): now.Add(1 * time.Hour),
	}}

	if !isSnoozed(st, "codex", "5h", now) {
		t.Fatalf("expected codex/5h to be snoozed")
	}
	if isSnoozed(st, "codex", "7d", now) {
		t.Fatalf("expected codex/7d not to be snoozed by codex/5h key")
	}
	if isSnoozed(st, "claude", "5h", now) {
		t.Fatalf("expected claude/5h not to be snoozed by codex/5h key")
	}
}

func TestSnoozeWindowScopeAppliesAcrossProviders(t *testing.T) {
	now := time.Now()
	st := alertState{SnoozedUntil: map[string]time.Time{
		snoozeKey("", "5h"): now.Add(1 * time.Hour),
	}}
	if !isSnoozed(st, "codex", "5h", now) {
		t.Fatalf("expected window snooze to apply for codex/5h")
	}
	if !isSnoozed(st, "claude", "5h", now) {
		t.Fatalf("expected window snooze to apply for claude/5h")
	}
	if isSnoozed(st, "codex", "7d", now) {
		t.Fatalf("expected window snooze not to apply to 7d")
	}
}

func TestQuietAndSnoozeSuppressHighValues(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	now := time.Now()
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
		QuietUntil:      now.Add(1 * time.Hour),
	}

	if err := SetSnooze(statePath, "", "", now.Add(1*time.Hour)); err != nil {
		t.Fatalf("SetSnooze failed: %v", err)
	}
	// Quiet timer and snooze now suppress everything — the removed critical
	// priority no longer bypasses either one.
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "98", Buckets: map[string]string{"5h": "98"}}}
	if err := MaybeSendUsageAlerts(results, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected quiet+snooze to suppress 98%% (critical bypass removed)")
	}
}

func TestCooldownAndSnooze_NoDuplicateSends(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
	}

	now := time.Now()
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "90", Buckets: map[string]string{"5h": "90"}}}
	if err := MaybeSendUsageAlerts(results, cfg, now); err != nil {
		t.Fatalf("first send failed: %v", err)
	}
	// Used mirrors the 5h bucket, so the mirrored "current" key is deduped
	// away and one number produces one notification.
	if notifyCount != 1 {
		t.Fatalf("expected 1 alert for the mirrored 5h value, got %d", notifyCount)
	}

	if err := SetSnooze(statePath, "codex", "5h", now.Add(1*time.Hour)); err != nil {
		t.Fatalf("SetSnooze failed: %v", err)
	}
	if err := MaybeSendUsageAlerts(results, cfg, now.Add(10*time.Minute)); err != nil {
		t.Fatalf("second send failed: %v", err)
	}
	if notifyCount != 1 {
		t.Fatalf("expected no duplicate sends within cooldown with snooze, got %d", notifyCount)
	}
}

func TestOverThresholdKeys_SkipsCurrentMirroredFromBucket(t *testing.T) {
	cfg := normalizeConfig(UsageAlertConfig{
		Enabled:      true,
		ThresholdPct: 80,
	})

	// Used mirrors the 5h bucket: one hit, not two.
	mirrored := usage.UsageResult{
		Provider: "claude-code",
		Unit:     "percent",
		Used:     "90",
		Buckets:  map[string]string{"5h": "90", "7d": "60"},
	}
	if hits := overThresholdKeys(mirrored, cfg); len(hits) != 1 || hits[0].Window != "5h" {
		t.Fatalf("hits = %+v, want only the 5h bucket", hits)
	}

	// A Used value of its own still alerts on "current".
	distinct := usage.UsageResult{
		Provider: "claude-code",
		Unit:     "percent",
		Used:     "82.5",
		Buckets:  map[string]string{"5h": "90", "7d": "60"},
	}
	hits := overThresholdKeys(distinct, cfg)
	if len(hits) != 2 {
		t.Fatalf("hits = %+v, want current and 5h", hits)
	}
	windows := map[string]bool{}
	for _, h := range hits {
		windows[h.Window] = true
	}
	if !windows["current"] || !windows["5h"] {
		t.Fatalf("windows = %v, want current and 5h", windows)
	}
}

func TestThresholdForCanonicalizesAliases(t *testing.T) {
	cfg := UsageAlertConfig{
		ProviderThreshold: map[string]map[string]float64{
			// Stored under the tool binary name the config UI writes.
			"minimax": {"default": 90},
		},
		GlobalThresholds: map[string]float64{"default": 80},
	}
	// A threshold saved via "mmx" (alias) must be found by the fetcher's
	// canonical provider name and vice versa.
	if got := thresholdFor(cfg, "mmx", "default"); got != 90 {
		t.Errorf("thresholdFor(mmx) = %v, want 90", got)
	}
	if got := thresholdFor(cfg, "minimax", "default"); got != 90 {
		t.Errorf("thresholdFor(minimax) = %v, want 90", got)
	}
}

func TestCorruptAlertStateIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	_, getErr := GetSnooze(path)
	for i, err := range []error{getErr, MaybeSendUsageAlerts(nil, UsageAlertConfig{Enabled: true, StatePath: path}, now), ClearSnooze(path, "codex", "5h"), SetSnooze(path, "codex", "5h", now)} {
		if err == nil {
			t.Errorf("operation %d ignored invalid state", i)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{broken" {
		t.Fatalf("changed corrupt state: %s %v", b, err)
	}
}

func TestPartialNotificationFailureOnlyRetriesFailedWindow(t *testing.T) {
	old := notifyFn
	t.Cleanup(func() { notifyFn = old })
	calls := 0
	notifyFn = func(title, message string) error {
		calls++
		if calls == 1 {
			return fmt.Errorf("delivery failed")
		}
		return nil
	}
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json"), ThresholdPct: 80}
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Buckets: map[string]string{"5h": "91", "7d": "95"}}}
	now := time.Now()
	if err := MaybeSendUsageAlerts(results, cfg, now); err == nil || !strings.Contains(err.Error(), "delivery failed") || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	if err := MaybeSendUsageAlerts(results, cfg, now.Add(time.Minute)); err != nil || calls != 3 {
		t.Fatalf("retry calls=%d err=%v", calls, err)
	}
}
