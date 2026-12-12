package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

type UsageAlertConfig struct {
	Enabled         bool
	ThresholdPct    float64 // legacy global threshold fallback
	CooldownMinutes int
	StatePath       string

	QuietUntil        time.Time                     // zero value = quiet timer off
	GlobalThresholds  map[string]float64            // window -> threshold
	ProviderThreshold map[string]map[string]float64 // provider -> window -> threshold
}

type alertState struct {
	LastSent      map[string]time.Time `json:"last_sent"`
	LastThreshold map[string]float64   `json:"last_threshold,omitempty"`
	SnoozedUntil  map[string]time.Time `json:"snoozed_until,omitempty"`
}

type alertHit struct {
	Window    string
	Value     float64
	Threshold float64
}

type alertPriority string

const (
	alertPriorityNormal alertPriority = "normal"
	alertPriorityHigh   alertPriority = "high"
)

// Defaults shared with the CLI commands that render and edit alert config;
// defining them here keeps the interactive TUI, the config API snapshots,
// viper's defaults, and runtime evaluation agreeing.
const (
	// DefaultUsageAlertThresholdPercent is the fallback threshold when no
	// window threshold and no default threshold are configured.
	DefaultUsageAlertThresholdPercent = 80.0
	// DefaultUsageAlertCooldownMinutes spaces repeat notifications apart.
	DefaultUsageAlertCooldownMinutes = 360
)

var notifyFn = sendOSNotification

func MaybeSendUsageAlerts(results []usage.UsageResult, cfg UsageAlertConfig, now time.Time) error {
	if !cfg.Enabled {
		return nil
	}
	cfg = normalizeConfig(cfg)

	// Serialize the read-modify-write below across processes: monitor, the
	// menubar's usage --notify, and the scheduled task can run concurrently
	// and would otherwise clobber each other's LastSent bookkeeping.
	unlock, lockErr := lockStateFile(cfg.StatePath)
	if lockErr != nil {
		// Proceed unlocked but say so: a held/unwritable lock means the
		// read-modify-write below can clobber a concurrent run's LastSent.
		log.Printf("usage alert: state lock unavailable (%v); continuing unlocked", lockErr)
	} else {
		defer unlock()
	}
	st, err := loadState(cfg.StatePath)
	if err != nil {
		return err
	}
	var failures []error
	stateChanged := cleanupExpiredSnooze(&st, now)

	cooldown := time.Duration(cfg.CooldownMinutes) * time.Minute
	var sentAny bool
	for _, r := range results {
		hits := overThresholdKeys(r, cfg)
		for _, h := range hits {
			if isSnoozed(st, r.Provider, h.Window, now) {
				continue
			}
			key := strings.ToLower(r.Provider) + ":" + h.Window
			lastSent, hasSent := st.LastSent[key]
			lastThreshold := st.LastThreshold[key]

			if hasSent && now.Sub(lastSent) < cooldown {
				// Allow immediate notification if higher threshold crossed.
				if h.Threshold <= lastThreshold {
					continue
				}
			}

			if cfg.QuietUntil.After(now) {
				continue
			}

			priority := computeAlertPriority(h.Value)
			msg := fmt.Sprintf("[%s] %s %s usage %.1f%% (threshold %.1f%%)", strings.ToUpper(string(priority)), r.Provider, h.Window, h.Value, h.Threshold)
			if err := notifyFn("oct usage alert", msg); err == nil {
				st.LastSent[key] = now
				st.LastThreshold[key] = h.Threshold
				sentAny = true
			} else {
				failures = append(failures, fmt.Errorf("notify %s: %w", key, err))
			}
		}
	}
	if sentAny || stateChanged {
		if err := saveState(cfg.StatePath, st); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func normalizeConfig(cfg UsageAlertConfig) UsageAlertConfig {
	if cfg.ThresholdPct <= 0 {
		cfg.ThresholdPct = DefaultUsageAlertThresholdPercent
	}
	if cfg.CooldownMinutes <= 0 {
		cfg.CooldownMinutes = DefaultUsageAlertCooldownMinutes
	}
	if cfg.StatePath == "" {
		home, _ := os.UserHomeDir()
		cfg.StatePath = filepath.Join(home, ".oct", "state", "usage-alert-state.json")
	}
	if cfg.GlobalThresholds == nil {
		cfg.GlobalThresholds = map[string]float64{}
	}
	if _, ok := cfg.GlobalThresholds["default"]; !ok {
		cfg.GlobalThresholds["default"] = cfg.ThresholdPct
	}
	if cfg.ProviderThreshold == nil {
		cfg.ProviderThreshold = map[string]map[string]float64{}
	}
	return cfg
}

func overThresholdKeys(r usage.UsageResult, cfg UsageAlertConfig) []alertHit {
	var hits []alertHit
	if strings.ToLower(strings.TrimSpace(r.Unit)) != "percent" {
		return hits
	}

	collect := func(window string, v float64) {
		thr := thresholdFor(cfg, r.Provider, window)
		if v >= thr {
			hits = append(hits, alertHit{Window: window, Value: v, Threshold: thr})
		}
	}

	// Most fetchers mirror a bucket (usually "5h") into Used for display.
	// Alerting both keys would send two OS notifications per cycle for the
	// same number, so "current" only alerts when it carries its own value.
	current, hasCurrent := parsePercent(r.Used)
	for _, raw := range r.Buckets {
		if bucket, ok := parsePercent(raw); ok && hasCurrent && bucket == current {
			hasCurrent = false
			break
		}
	}
	if hasCurrent {
		collect("current", current)
	}
	keys := make([]string, 0, len(r.Buckets))
	for k := range r.Buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := parsePercent(r.Buckets[k]); ok {
			collect(k, v)
		}
	}
	return hits
}

func thresholdFor(cfg UsageAlertConfig, provider, window string) float64 {
	p := strings.ToLower(strings.TrimSpace(provider))
	// Thresholds may be stored under any provider alias; canonicalize so the
	// lookup matches UsageResult.Provider.
	if canonical, ok := usage.CanonicalProviderName(p); ok {
		p = canonical
	}
	w := strings.ToLower(strings.TrimSpace(window))

	if pm, ok := cfg.ProviderThreshold[p]; ok {
		if v, ok := pm[w]; ok && v > 0 {
			return v
		}
		if v, ok := pm["default"]; ok && v > 0 {
			return v
		}
	}
	if v, ok := cfg.GlobalThresholds[w]; ok && v > 0 {
		return v
	}
	if v, ok := cfg.GlobalThresholds["default"]; ok && v > 0 {
		return v
	}
	return cfg.ThresholdPct
}

func snoozeKey(provider, window string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	window = strings.ToLower(strings.TrimSpace(window))
	if provider == "" && window == "" {
		return "global"
	}
	if provider != "" && window == "" {
		return "provider:" + provider
	}
	if provider == "" {
		return "window:" + window
	}
	return "provider:" + provider + ":window:" + window
}

func isSnoozed(st alertState, provider, window string, now time.Time) bool {
	keys := []string{snoozeKey(provider, window), snoozeKey(provider, ""), snoozeKey("", window), snoozeKey("", "")}
	for _, k := range keys {
		if until, ok := st.SnoozedUntil[k]; ok && now.Before(until) {
			return true
		}
	}
	return false
}

func cleanupExpiredSnooze(st *alertState, now time.Time) bool {
	if st == nil || st.SnoozedUntil == nil {
		return false
	}
	changed := false
	for k, until := range st.SnoozedUntil {
		if !now.Before(until) {
			delete(st.SnoozedUntil, k)
			changed = true
		}
	}
	return changed
}

func SetSnooze(path, provider, window string, until time.Time) error {
	// Serialize with MaybeSendUsageAlerts so a concurrent alert check cannot
	// overwrite the snooze it just read past.
	if unlock, err := lockStateFile(path); err == nil {
		defer unlock()
	}
	st, err := loadState(path)
	if err != nil {
		return err
	}
	st.SnoozedUntil[snoozeKey(provider, window)] = until
	return saveState(path, st)
}

func ClearSnooze(path, provider, window string) error {
	if unlock, err := lockStateFile(path); err == nil {
		defer unlock()
	}
	st, err := loadState(path)
	if err != nil {
		return err
	}
	delete(st.SnoozedUntil, snoozeKey(provider, window))
	return saveState(path, st)
}

func GetSnooze(path string) (map[string]time.Time, error) {
	st, err := loadState(path)
	return st.SnoozedUntil, err
}

func parsePercent(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// computeAlertPriority grades a hit. Hits only exist at or over their
// threshold (overThresholdKeys filters below-threshold windows), so the
// meaningful escalation is exhaustion: crossing the threshold is a normal
// heads-up, a window at 100% is high.
func computeAlertPriority(value float64) alertPriority {
	if value >= 100 {
		return alertPriorityHigh
	}
	return alertPriorityNormal
}

func loadState(path string) (alertState, error) {
	b, err := os.ReadFile(path)
	var st alertState
	if err == nil {
		if err := json.Unmarshal(b, &st); err != nil {
			return alertState{}, fmt.Errorf("decode alert state %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return alertState{}, err
	}
	if st.LastSent == nil {
		st.LastSent = map[string]time.Time{}
	}
	if st.LastThreshold == nil {
		st.LastThreshold = map[string]float64{}
	}
	if st.SnoozedUntil == nil {
		st.SnoozedUntil = map[string]time.Time{}
	}
	return st, nil
}

func saveState(path string, st alertState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	// 0600: the state exposes per-provider usage patterns to other local users.
	return fsutil.WriteFileAtomic(path, b, 0600)
}

// notifyCommandTimeout bounds the OS notification subprocess (osascript can
// otherwise block indefinitely on a permission dialog).
var notifyCommandTimeout = 15 * time.Second

func sendOSNotification(title, message string) error {
	ctx, cancel := context.WithTimeout(context.Background(), notifyCommandTimeout)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "osascript", "-e", fmt.Sprintf("display notification %q with title %q", message, title)).Run()
	case "linux":
		return exec.CommandContext(ctx, "notify-send", title, message).Run()
	case "windows":
		ps := fmt.Sprintf("[System.Reflection.Assembly]::LoadWithPartialName('System.Windows.Forms') | Out-Null; [System.Windows.Forms.MessageBox]::Show(%q,%q)", message, title)
		return exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", ps).Run()
	default:
		return fmt.Errorf("unsupported OS for notification")
	}
}
