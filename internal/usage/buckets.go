package usage

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// formatBucketDisplay renders a raw bucket value for the card table. Every
// surface now shows remaining quota, so a percent bucket is inverted
// (used -> remaining) before display.
func formatBucketDisplay(r UsageResult, rawValue string) string {
	value := rawValue
	if strings.EqualFold(r.Unit, "percent") {
		if rem, ok := RemainingFromUsedPercent(rawValue); ok {
			value = rem
		}
	}

	if strings.EqualFold(r.Unit, "percent") {
		return value + "%"
	}
	// Antigravity alias compatibility keeps count-style numbers unmodified in table output.
	if strings.Contains(strings.ToLower(r.Provider), "antigravity") || strings.Contains(strings.ToLower(r.Provider), "gemini") {
		return value
	}
	return value
}

func tablePlanLabel(plan string) string {
	plan = strings.TrimSpace(plan)
	if plan == "" || strings.EqualFold(plan, "unknown") || strings.EqualFold(plan, "n/a") {
		return "—"
	}
	return plan
}

// usageSummaryLines splits the quota summary across card lines: providers
// with per-model buckets (Antigravity) get one line per bucket so none are
// truncated, and model-scoped weekly buckets (Claude's Fable window) go on
// their own line under the 5h/7d/1m line; everything else stays one line.
func usageSummaryLines(r UsageResult) []string {
	for _, bucket := range []string{"5h", "7d", "1m"} {
		if _, ok := visibleBucketValue(r, bucket); ok {
			scoped := ScopedWeeklyBucketKeys(r)
			if len(scoped) == 0 {
				return []string{usageSummaryDisplay(r)}
			}
			timeOnly := r
			timeOnly.Buckets = make(map[string]string, len(r.Buckets))
			for key, value := range r.Buckets {
				if !strings.HasPrefix(key, ScopedWeeklyBucketPrefix) {
					timeOnly.Buckets[key] = value
				}
			}
			lines := []string{usageSummaryDisplay(timeOnly)}
			for _, key := range scoped {
				if val, ok := visibleBucketValue(r, key); ok {
					lines = append(lines, ScopedWeeklyBucketLabel(key)+" "+val)
				}
			}
			return lines
		}
	}
	if modelParts := modelBucketDisplays(r); len(modelParts) > 0 {
		return modelParts
	}
	return []string{usageSummaryDisplay(r)}
}

func usageSummaryDisplay(r UsageResult) string {
	var parts []string
	if val, ok := visibleBucketValue(r, "5h"); ok {
		parts = append(parts, "5h "+val)
	}
	if val, ok := visibleBucketValue(r, "7d"); ok {
		parts = append(parts, "7d "+val)
	}
	for _, key := range ScopedWeeklyBucketKeys(r) {
		if val, ok := visibleBucketValue(r, key); ok {
			parts = append(parts, ScopedWeeklyBucketLabel(key)+" "+val)
		}
	}
	if val, ok := visibleBucketValue(r, "1m"); ok {
		parts = append(parts, "1m "+val)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " · ")
	}

	if modelParts := modelBucketDisplays(r); len(modelParts) > 0 {
		return strings.Join(modelParts, " · ")
	}

	used := strings.TrimSpace(r.Used)
	msg := strings.ToLower(strings.TrimSpace(r.Message))
	if used == "" || strings.EqualFold(used, "n/a") || hasNoDataSignal(msg) {
		return "—"
	}
	if strings.EqualFold(r.Unit, "percent") {
		if rem, ok := RemainingFromUsedPercent(used); ok {
			used = rem
		}
	}
	if strings.EqualFold(r.Unit, "percent") {
		return used + "%"
	}
	unit := strings.TrimSpace(r.Unit)
	if unit == "" || strings.EqualFold(unit, "n/a") {
		return used
	}
	limit := strings.TrimSpace(r.Limit)
	if limit != "" && !strings.EqualFold(limit, "n/a") {
		if quota := strings.TrimSpace(r.Buckets["quota"]); quota != "" {
			// "quota" (e.g. Copilot) is always a pre-computed used-percentage
			// even though r.Unit is a count unit like "AIC", not "percent" --
			// it still gets the remaining inversion like every other
			// percent-based bucket.
			return used + "/" + limit + " " + unit + " (" + quotaModeLabel(quota) + ")"
		}
		return used + "/" + limit + " " + unit
	}
	return used + " " + unit
}

func quotaModeLabel(quota string) string {
	if rem, ok := RemainingFromUsedPercent(quota); ok {
		return rem + "% left"
	}
	return quota + "% used"
}

// BucketValue resolves a single bucket's display value, applying the
// used -> remaining inversion and "% left" labeling used by the `oct usage`
// card table. `oct monitor` and the legacy menubar's fixed-width surfaces
// intentionally use their own terser bucketVal (cmd/monitor.go) instead --
// see its doc comment -- but both apply the identical numeric inversion, so
// the two never disagree on the underlying number, only on whether it's
// labeled.
// ok is false when there's no usable value for this bucket.
func BucketValue(r UsageResult, bucket string) (string, bool) {
	raw := ""
	if r.Buckets != nil {
		raw = strings.TrimSpace(r.Buckets[bucket])
	}
	if raw == "" || raw == "-" || strings.EqualFold(raw, "n/a") || strings.EqualFold(raw, "unavailable") {
		return "", false
	}
	value := formatBucketDisplay(r, raw)
	if strings.EqualFold(r.Unit, "percent") {
		value += " left"
	}
	return value, true
}

func visibleBucketValue(r UsageResult, bucket string) (string, bool) {
	value, ok := BucketValue(r, bucket)
	if !ok {
		return "", false
	}
	if resetLabel := bucketResetDisplay(r, bucket); resetLabel != "" {
		value += " (" + resetLabel + ")"
	}
	return value, true
}

func bucketResetDisplay(r UsageResult, bucket string) string {
	if r.BucketResets == nil {
		return ""
	}
	reset := strings.TrimSpace(r.BucketResets[bucket])
	if reset == "" {
		return ""
	}
	t, ok := parseBucketResetTime(reset)
	if !ok {
		return ""
	}
	d := time.Until(t)
	if d <= 0 {
		return "resets now"
	}
	return "resets in " + compactDuration(d)
}

func parseBucketResetTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, true
	}
	if sec, err := strconv.ParseInt(raw, 10, 64); err == nil && sec > 0 {
		if sec > 10_000_000_000 {
			return time.UnixMilli(sec), true
		}
		return time.Unix(sec, 0), true
	}
	return time.Time{}, false
}

func compactDuration(d time.Duration) string {
	minutes := int(d.Round(time.Minute).Minutes())
	if minutes < 1 {
		return "<1m"
	}
	days := minutes / (24 * 60)
	hours := (minutes % (24 * 60)) / 60
	mins := minutes % 60
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case hours > 0 && mins > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}

// ScopedWeeklyBucketPrefix marks a model-scoped weekly window, such as
// Claude's "7d:Fable" bucket. It sits next to the all-models "7d" bucket and
// is displayed under the model name alone.
const ScopedWeeklyBucketPrefix = "7d:"

// ScopedWeeklyBucketKeys returns the result's model-scoped weekly bucket keys
// in a stable order.
func ScopedWeeklyBucketKeys(r UsageResult) []string {
	var keys []string
	for key := range r.Buckets {
		if strings.HasPrefix(key, ScopedWeeklyBucketPrefix) && len(key) > len(ScopedWeeklyBucketPrefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// ScopedWeeklyBucketLabel is the display label of a scoped weekly bucket key.
func ScopedWeeklyBucketLabel(key string) string {
	return strings.TrimPrefix(key, ScopedWeeklyBucketPrefix)
}

func modelBucketDisplays(r UsageResult) []string {
	if len(r.Buckets) == 0 {
		return nil
	}
	keys := make([]string, 0, len(r.Buckets))
	for key := range r.Buckets {
		if strings.HasPrefix(key, "model:") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	out := make([]string, 0, len(keys))
	for _, key := range keys {
		value, ok := visibleBucketValue(r, key)
		if !ok {
			continue
		}
		label := strings.TrimPrefix(key, "model:")
		if label == "" {
			label = "model"
		}
		out = append(out, label+" "+value)
	}
	return out
}

// FallbackMetricsSummary returns a display string for providers that don't
// populate the 5h/7d/1m buckets: Copilot's single pre-computed "quota"
// percentage, or Antigravity's per-model "model:*" buckets. ok is false when
// neither applies, meaning the caller has nothing to show here.
//
// This exists so every UI surface -- the `oct usage` table (via
// usageSummaryDisplay), the legacy menubar's provider line/details
// (cmd/menubar_state.go), and the Swift menubar's popover (mirrored in
// visibleMetrics) -- falls back to the same value instead of some surfaces
// showing real numbers while others show blank/dashed buckets for the exact
// same result.
func FallbackMetricsSummary(r UsageResult) (string, bool) {
	if quota := strings.TrimSpace(r.Buckets["quota"]); quota != "" {
		return "quota " + quotaModeLabel(quota), true
	}
	if modelParts := modelBucketDisplays(r); len(modelParts) > 0 {
		return strings.Join(modelParts, " · "), true
	}
	return "", false
}
