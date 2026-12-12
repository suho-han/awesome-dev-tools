package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"golang.org/x/sync/errgroup"
)

type UsageResult struct {
	Provider     string            `json:"provider"`
	Plan         string            `json:"plan,omitempty"`
	PlanSource   string            `json:"plan_source,omitempty"`
	Period       string            `json:"period"`
	Used         string            `json:"used"`
	Limit        string            `json:"limit"`
	Unit         string            `json:"unit"`
	Source       string            `json:"source"`
	Status       string            `json:"status"`
	AuthRequired bool              `json:"auth_required,omitempty"`
	Message      string            `json:"message"`
	SourceDetail string            `json:"source_detail"`
	Buckets      map[string]string `json:"buckets"`                 // e.g. {"5h": "10", "7d": "20"}
	BucketResets map[string]string `json:"bucket_resets,omitempty"` // e.g. {"5h": "2026-07-22T06:09:59Z"}
	// ResetCredits counts unused rate-limit reset credits; nil means unavailable.
	ResetCredits         *int                `json:"reset_credits,omitempty"`
	ResetCreditTarget    string              `json:"reset_credit_target,omitempty"`
	ResetCreditDetails   []ResetCreditDetail `json:"reset_credit_details,omitempty"`
	ResetCreditsCachedAt string              `json:"reset_credits_cached_at,omitempty"`
}

// ResetCreditDetail describes one grant, which can contain multiple credits.
type ResetCreditDetail struct {
	Title     string `json:"title"`
	Scope     string `json:"scope,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Count     int    `json:"count"`
}

func SelectedTools() []update.Tool {
	order := viper.GetStringSlice("agent_order")
	if len(order) == 0 {
		order = defaultProviderOrder()
	}
	enabledTools := viper.GetStringSlice("enabled_tools")
	orderedTools := update.GetOrderedTools(order)
	return update.GetFilteredTools(enabledTools, orderedTools)
}

// usageFetchTimeout bounds the whole provider fan-out. It is kept below the
// Swift menubar's 20s process timeout (OctCLIService) so the menubar receives
// partial results instead of a killed subprocess. OCT_USAGE_FETCH_TIMEOUT
// (e.g. "8s") overrides it; effectiveFetchTimeout clamps the override so even
// a mistuned value keeps that invariant. Swappable in tests.
var usageFetchTimeout = 15 * time.Second

const (
	fetchTimeoutFloor   = 5 * time.Second
	fetchTimeoutCeiling = 18 * time.Second
)

// effectiveFetchTimeout resolves the fan-out deadline: the in-code default,
// overridden by the OCT_USAGE_FETCH_TIMEOUT env var (e.g. "8s"). Read from
// the environment directly rather than through viper so the override works
// identically everywhere, including tests that never run the CLI's config
// bootstrap. Only the user-facing override is clamped — tests and future
// retuning of the default may set the package var freely.
func effectiveFetchTimeout() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("OCT_USAGE_FETCH_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil {
			if parsed < fetchTimeoutFloor {
				return fetchTimeoutFloor
			}
			if parsed > fetchTimeoutCeiling {
				return fetchTimeoutCeiling
			}
			return parsed
		}
	}
	return usageFetchTimeout
}

// fetchJob pairs a provider label with its fetch entrypoint for the
// concurrent fan-out in GetUsage.
type fetchJob struct {
	label string
	fetch func(context.Context) UsageResult
}

// GetUsage fans provider fetches out concurrently under a single deadline.
// Fetchers never fail outright: providers still running when the deadline
// fires get an error UsageResult while finished results are preserved, so
// callers always receive a usable payload (and `oct usage --json` always
// emits the full structure).
// providerFetchers (registry.go) maps binary names and aliases to fetchers;
// it derives from the provider registry. Package-level var so tests can
// substitute fetchers wholesale.

func GetUsage(ctx context.Context) ([]UsageResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	selectedTools := SelectedTools()

	// Installable-tool jobs keep the SelectedTools order (agent_order or the
	// registry default). Standalone providers have no update.Tool entry, so
	// they are fetched only when the user explicitly listed them (by name or
	// alias) in agent_order or enabled_tools — an unconfigured service must
	// never add a permanent "not configured" row to the default table. They
	// are interleaved at the position their name occupies in those lists, so
	// agent_order like [zai, codex] is honored instead of standalone rows
	// always landing last.
	toolJobs := make([]fetchJob, 0, len(selectedTools))
	toolIndex := make(map[string]int, len(selectedTools))
	for _, t := range selectedTools {
		if fetcher, ok := providerFetchers[strings.ToLower(t.BinaryName)]; ok {
			toolIndex[update.NormalizeToolName(t.BinaryName)] = len(toolJobs)
			toolJobs = append(toolJobs, fetchJob{label: t.BinaryName, fetch: fetcher})
		}
	}

	standaloneJobs := make(map[string]fetchJob)
	standaloneSeen := make(map[string]bool)
	for _, p := range providers {
		if !p.Standalone {
			continue
		}
		job := fetchJob{label: p.Name, fetch: p.Fetch}
		standaloneJobs[strings.ToLower(p.Name)] = job
		for _, alias := range p.Aliases {
			standaloneJobs[strings.ToLower(alias)] = job
		}
	}

	// Configured <provider>:<name> account rows replace their base provider
	// row: once accounts are configured they are the definitive list of
	// logins to show for that provider. Several accounts keep their alias
	// suffix ("codex:work", "codex:personal"); a single account renders
	// under the plain provider name ("codex") because there is nothing to
	// disambiguate. Providers without accounts keep the base row. Listing
	// "<provider>:<name>" in agent_order acts like the base provider name.
	accountJobs := make(map[string][]fetchJob)
	for _, p := range providers {
		if p.AccountKind == AccountKindNone || p.FetchForAccount == nil {
			continue
		}
		accountJobs[p.Name] = append(accountJobs[p.Name], accountFetchJobs(p)...)
	}

	jobs := make([]fetchJob, 0, len(toolJobs)+len(standaloneJobs)+len(accountJobs)*2)
	accountEmitted := make(map[string]bool)
	// emitAccountRows appends the account rows of one base provider (in
	// config order) and reports whether it has any. The rows still ride the
	// base's membership in this fetch -- callers only reach them after the
	// base provider itself was selected; they replace it, never duplicate
	// it.
	emitAccountRows := func(base string) bool {
		key := strings.ToLower(strings.TrimSpace(base))
		rows := accountJobs[key]
		for _, job := range rows {
			if !accountEmitted[job.label] {
				accountEmitted[job.label] = true
				jobs = append(jobs, job)
			}
		}
		return len(rows) > 0
	}
	toolEmitted := make([]bool, len(toolJobs))
	emitTool := func(i int) {
		if toolEmitted[i] {
			return
		}
		toolEmitted[i] = true
		if emitAccountRows(update.NormalizeToolName(toolJobs[i].label)) {
			return
		}
		jobs = append(jobs, toolJobs[i])
	}
	allowedStandalone := standaloneAllowedJobs(standaloneJobs)
	for _, name := range orderedRequestedNames() {
		if job, ok := standaloneJobs[name]; ok {
			if !standaloneSeen[job.label] && allowedStandalone[job.label] {
				standaloneSeen[job.label] = true
				if !emitAccountRows(job.label) {
					jobs = append(jobs, job)
				}
			}
			continue
		}
		base := name
		if provider, _, ok := SplitAccountProviderLabel(name); ok {
			base = provider
		}
		if i, ok := toolIndex[update.NormalizeToolName(base)]; ok {
			emitTool(i)
		}
	}
	for i := range toolJobs {
		emitTool(i)
	}

	results := make([]UsageResult, len(jobs))
	g, gctx := errgroup.WithContext(ctx)
	gctx, cancel := context.WithTimeout(gctx, effectiveFetchTimeout())
	defer cancel()

	for i, job := range jobs {
		i, job := i, job // Capture for goroutine
		g.Go(func() error {
			results[i] = fetchWithDeadline(gctx, job.label, job.fetch)
			return nil
		})
	}

	// Fetchers report problems via their UsageResult, so g.Wait() carries no
	// error; the deadline above is what bounds the wait.
	_ = g.Wait()

	// Filter out empty results if any tools were skipped
	var filtered []UsageResult
	for _, r := range results {
		if r.Provider != "" {
			filtered = append(filtered, r)
		}
	}

	return filtered, nil
}

// accountFetchJobs builds the fetch jobs for one account-capable provider's
// configured accounts, in config order. The rows replace the provider's base
// row, so a single account keeps the plain provider label ("codex"), while
// several accounts carry their alias suffix ("codex:work", "codex:personal")
// to stay distinguishable.
func accountFetchJobs(p Provider) []fetchJob {
	accounts := AccountsForProvider(p.Name)
	if len(accounts) == 0 {
		return nil
	}
	suffixed := len(accounts) > 1
	jobs := make([]fetchJob, 0, len(accounts))
	for _, account := range accounts {
		account := account
		label := p.Name
		if suffixed {
			label = AccountProviderName(p.Name, account.Name)
		}
		base := p
		jobs = append(jobs, fetchJob{
			label: label,
			fetch: func(ctx context.Context) UsageResult {
				// FetchForAccount stamps the <provider>:<name> label itself;
				// the job label wins so a single account renders under the
				// plain provider name.
				result := base.FetchForAccount(ctx, account)
				result.Provider = label
				return result
			},
		})
	}
	return jobs
}

// viperSliceCopy returns a fresh slice holding the string values of the given
// viper keys, in order. viper returns its cached slices without copying, so
// appending one onto the other directly could write into viper's backing
// array and mutate the cached value.
func viperSliceCopy(keys ...string) []string {
	var out []string
	for _, key := range keys {
		out = append(out, viper.GetStringSlice(key)...)
	}
	return out
}

// requestedProviderNames lowercases and splits the raw agent_order and
// enabled_tools config values (comma-separated entries allowed, matching
// splitToolNames in internal/update) into a lookup set.
func requestedProviderNames() map[string]bool {
	raw := viperSliceCopy("agent_order", "enabled_tools")
	requested := make(map[string]bool, len(raw))
	for _, entry := range raw {
		for _, part := range strings.Split(strings.ToLower(entry), ",") {
			if part = strings.TrimSpace(part); part != "" {
				requested[part] = true
			}
		}
	}
	return requested
}

// orderedRequestedNames lists the same entries as requestedProviderNames but
// order-preserving and deduplicated: agent_order entries first, then
// enabled_tools.
func orderedRequestedNames() []string {
	raw := viperSliceCopy("agent_order", "enabled_tools")
	var names []string
	seen := make(map[string]bool)
	for _, entry := range raw {
		for _, part := range strings.Split(strings.ToLower(entry), ",") {
			if part = strings.TrimSpace(part); part != "" && !seen[part] {
				seen[part] = true
				names = append(names, part)
			}
		}
	}
	return names
}

// standaloneAllowedJobs resolves which standalone providers are opted in.
// A non-empty enabled_tools list is authoritative (the settings UI unchecks a
// provider by removing it from enabled_tools while keeping agent_order
// intact); with enabled_tools empty, listing the provider in agent_order opts
// it in. Returns a set of job labels.
func standaloneAllowedJobs(standaloneJobs map[string]fetchJob) map[string]bool {
	allowed := make(map[string]bool, len(standaloneJobs))
	for name := range standaloneAllowedNames() {
		if job, ok := standaloneJobs[name]; ok {
			allowed[job.label] = true
		}
	}
	return allowed
}

// standaloneAllowedNames returns the canonical names of opted-in standalone
// providers, using the same authority rule as standaloneAllowedJobs.
func standaloneAllowedNames() map[string]bool {
	source := viper.GetStringSlice("enabled_tools")
	if len(source) == 0 {
		source = viper.GetStringSlice("agent_order")
	}
	allowed := make(map[string]bool)
	for _, entry := range source {
		for _, part := range strings.Split(strings.ToLower(entry), ",") {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			if p, ok := LookupStandalone(part); ok {
				allowed[p.Name] = true
			}
		}
	}
	return allowed
}

// SelectedStandaloneNames lists the canonical names of the standalone
// providers GetUsage will fetch, in requested order. Display surfaces (the
// legacy menubar's loading rows) use it so their row list matches what a
// refresh actually returns.
func SelectedStandaloneNames() []string {
	allowed := standaloneAllowedNames()
	var names []string
	seen := make(map[string]bool)
	for _, name := range orderedRequestedNames() {
		p, ok := LookupStandalone(name)
		if !ok || seen[p.Name] || !allowed[p.Name] {
			continue
		}
		seen[p.Name] = true
		names = append(names, p.Name)
	}
	return names
}

// providerRequested reports whether a standalone provider was listed by name
// or one of its aliases.
func providerRequested(p Provider, requested map[string]bool) bool {
	if requested[strings.ToLower(p.Name)] {
		return true
	}
	for _, alias := range p.Aliases {
		if requested[strings.ToLower(alias)] {
			return true
		}
	}
	return false
}

// fetchWithDeadline guarantees a result even when a fetcher ignores ctx and
// hangs (e.g. a stuck helper process): the abandoned goroutine eventually
// exits on its own internal timeouts while the caller gets a timeout entry.
func fetchWithDeadline(ctx context.Context, provider string, fetcher func(context.Context) UsageResult) UsageResult {
	type outcome struct{ result UsageResult }
	done := make(chan outcome, 1)
	go func() { done <- outcome{fetcher(ctx)} }()

	select {
	case o := <-done:
		return o.result
	case <-ctx.Done():
		return UsageResult{
			Provider: provider,
			Status:   "error",
			Message:  fmt.Sprintf("fetch timed out: %v", ctx.Err()),
			Source:   "oct",
		}
	}
}

func PrintTable(results []UsageResult) {
	RenderTable(os.Stdout, results)
}

func RenderTable(w io.Writer, results []UsageResult) {
	RenderTableWithTrends(w, results, nil, time.Time{})
}

// PrintTableWithTrends renders cards with an ETA row (trends[i] for results[i]).
func PrintTableWithTrends(results []UsageResult, trends []*HistoryTrend, now time.Time) {
	RenderTableWithTrends(os.Stdout, results, trends, now)
}

// RenderTableWithTrends adds an ETA row to each card when trends is non-nil.
func RenderTableWithTrends(w io.Writer, results []UsageResult, trends []*HistoryTrend, now time.Time) {
	width := terminalWidth()

	cardWidth := tableCardWidth(width)
	for i, r := range results {
		if i > 0 {
			fmt.Fprintln(w)
		}
		eta := ""
		if trends != nil || !now.IsZero() {
			var t *HistoryTrend
			if i < len(trends) {
				t = trends[i]
			}
			eta = formatETA(t, now)
		}
		renderProviderCard(w, r, cardWidth, eta)
	}
}

func colorizeProvider(label string, provider string) string {
	entry, ok := matchProvider(provider)
	if !ok || entry.ColorCode == "" {
		return label
	}
	return "\x1b[1;" + entry.ColorCode + "m" + label + "\x1b[0m"
}

func colorizeStatus(label string, status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "ok":
		return "\x1b[1;92m" + label + "\x1b[0m"
	case "warn":
		return "\x1b[1;93m" + label + "\x1b[0m"
	default:
		return "\x1b[1;91m" + label + "\x1b[0m"
	}
}

func colorizeMessage(message string, status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "warn":
		return "\x1b[93m" + message + "\x1b[0m"
	case "error":
		return "\x1b[91m" + message + "\x1b[0m"
	default:
		return message
	}
}

func providerDisplayLabel(provider string) string {
	if !supportsProviderIcons() {
		return provider
	}
	if entry, ok := matchProvider(provider); ok && entry.Label != "" {
		return entry.Label + provider
	}
	return provider
}

func supportsProviderIcons() bool {
	if isTruthy(os.Getenv("OCT_NO_ICONS")) {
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

func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func terminalWidth() int {
	if raw := strings.TrimSpace(os.Getenv("COLUMNS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 40 {
			return n
		}
	}
	return 100
}

func tableMessageWidth(width int) int {
	switch {
	case width <= 80:
		return 10
	case width <= 100:
		return 20
	case width <= 120:
		return 28
	default:
		return 40
	}
}

func truncateText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	if max <= 3 {
		return truncateAtRuneBoundary(s, max)
	}
	return truncateAtRuneBoundary(s, max-3) + "..."
}

// truncateAtRuneBoundary cuts s to at most max bytes without splitting a
// multi-byte rune.
func truncateAtRuneBoundary(s string, max int) string {
	if max >= len(s) {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

func tableCardWidth(width int) int {
	switch {
	case width < 56:
		return 56
	case width > 92:
		return 92
	default:
		return width
	}
}

func renderProviderCard(w io.Writer, r UsageResult, cardWidth int, eta string) {
	innerWidth := cardWidth - 2
	providerLabel := providerDisplayLabel(r.Provider)
	statusLabel := strings.ToUpper(strings.TrimSpace(r.Status))
	if statusLabel == "" {
		statusLabel = "UNKNOWN"
	}

	fmt.Fprintf(w, "╭%s╮\n", strings.Repeat("─", innerWidth))
	fmt.Fprintln(w, cardTitleLine(providerLabel, r.Provider, statusLabel, r.Status, innerWidth))
	fmt.Fprintf(w, "├%s┤\n", strings.Repeat("─", innerWidth))
	fmt.Fprintln(w, cardKeyValueLine("Plan", tablePlanLabel(r.Plan), innerWidth, ""))
	for i, line := range usageSummaryLines(r) {
		key := ""
		if i == 0 {
			key = "Quota"
		}
		fmt.Fprintln(w, cardKeyValueLine(key, line, innerWidth, ""))
	}
	if eta != "" {
		fmt.Fprintln(w, cardKeyValueLine("ETA", eta, innerWidth, ""))
	}
	fmt.Fprintln(w, cardKeyValueLine("Source", tableSourceLabel(r.Source), innerWidth, ""))
	if msg := strings.TrimSpace(r.Message); msg != "" {
		fmt.Fprintln(w, cardKeyValueLine("Note", truncateText(msg, innerWidth-10), innerWidth, r.Status))
	}
	fmt.Fprintf(w, "╰%s╯\n", strings.Repeat("─", innerWidth))
}

func cardTitleLine(providerLabel, provider, statusLabel, status string, innerWidth int) string {
	left := " " + providerLabel
	right := statusLabel + " "
	gap := innerWidth - utf8.RuneCountInString(left) - utf8.RuneCountInString(right)
	if gap < 1 {
		gap = 1
	}
	return "│" +
		colorizeProvider(left, provider) +
		strings.Repeat(" ", gap) +
		colorizeStatus(right, status) +
		"│"
}

func cardKeyValueLine(key, value string, innerWidth int, statusForValue string) string {
	keyLabel := fmt.Sprintf(" %-7s", key)
	value = strings.TrimSpace(value)
	if value == "" {
		value = "—"
	}
	maxValueWidth := innerWidth - utf8.RuneCountInString(keyLabel) - 1
	if maxValueWidth < 1 {
		maxValueWidth = 1
	}
	value = truncateText(value, maxValueWidth)
	padding := innerWidth - utf8.RuneCountInString(keyLabel) - 1 - utf8.RuneCountInString(value)
	if padding < 0 {
		padding = 0
	}
	if statusForValue != "" {
		value = colorizeMessage(value, statusForValue)
	}
	return "│" + keyLabel + " " + value + strings.Repeat(" ", padding) + "│"
}

func tableSourceLabel(source string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return "—"
	}
	return source
}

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

func PrintJSON(results []UsageResult) error {
	return PrintJSONWithTrends(results, nil)
}

// PrintJSONWithTrends is PrintJSON plus an optional per-result "history"
// object; trends[i] belongs to results[i] (nil entries/slice omit it).
func PrintJSONWithTrends(results []UsageResult, trends []*HistoryTrend) error {
	type UsageResultCompact struct {
		Provider             string              `json:"provider"`
		Plan                 string              `json:"plan,omitempty"`
		PlanSource           string              `json:"plan_source,omitempty"`
		Status               string              `json:"status"`
		AuthRequired         bool                `json:"auth_required,omitempty"`
		Used                 string              `json:"used"`
		Unit                 string              `json:"unit"`
		Buckets              map[string]string   `json:"buckets,omitempty"`
		BucketResets         map[string]string   `json:"bucket_resets,omitempty"`
		ResetCredits         *int                `json:"reset_credits,omitempty"`
		ResetCreditTarget    string              `json:"reset_credit_target,omitempty"`
		ResetCreditDetails   []ResetCreditDetail `json:"reset_credit_details,omitempty"`
		ResetCreditsCachedAt string              `json:"reset_credits_cached_at,omitempty"`
		SourceDetail         string              `json:"source_detail,omitempty"`
		Message              string              `json:"message,omitempty"`
		History              *HistoryTrend       `json:"history,omitempty"`
	}
	type UsageSummary struct {
		Total int `json:"total"`
		OK    int `json:"ok"`
		Warn  int `json:"warn"`
		Error int `json:"error"`
	}
	payload := struct {
		Summary UsageSummary         `json:"summary"`
		Results []UsageResultCompact `json:"results"`
	}{
		Summary: UsageSummary{Total: len(results)},
		Results: make([]UsageResultCompact, 0, len(results)),
	}

	for i, r := range results {
		var hist *HistoryTrend
		if i < len(trends) {
			hist = trends[i]
		}
		payload.Results = append(payload.Results, UsageResultCompact{
			History:              hist,
			Provider:             r.Provider,
			Plan:                 r.Plan,
			PlanSource:           r.PlanSource,
			Status:               r.Status,
			AuthRequired:         r.AuthRequired,
			Used:                 r.Used,
			Unit:                 r.Unit,
			Buckets:              r.Buckets,
			BucketResets:         r.BucketResets,
			ResetCredits:         r.ResetCredits,
			ResetCreditTarget:    r.ResetCreditTarget,
			ResetCreditDetails:   r.ResetCreditDetails,
			ResetCreditsCachedAt: r.ResetCreditsCachedAt,
			SourceDetail:         r.SourceDetail,
			Message:              truncateText(r.Message, 48),
		})

		switch classifySummaryStatus(r) {
		case "ok":
			payload.Summary.OK++
		case "warn":
			payload.Summary.Warn++
		default:
			payload.Summary.Error++
		}
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func classifySummaryStatus(r UsageResult) string {
	status := strings.ToLower(strings.TrimSpace(r.Status))
	if status != "ok" {
		if status == "warn" {
			return "warn"
		}
		return "error"
	}

	used := strings.ToLower(strings.TrimSpace(r.Used))
	if used == "" || used == "n/a" {
		return "warn"
	}

	msg := strings.ToLower(strings.TrimSpace(r.Message))
	if hasNoDataSignal(msg) || hasPartialSignal(msg) {
		return "warn"
	}
	if used == "0" && hasNoDataSignal(msg) {
		return "warn"
	}

	return "ok"
}

func hasNoDataSignal(msg string) bool {
	return strings.HasPrefix(msg, "no data:") ||
		strings.HasPrefix(msg, "no ") ||
		strings.Contains(msg, "not found") ||
		strings.Contains(msg, "no configured") ||
		strings.Contains(msg, "no usage metrics")
}

func hasPartialSignal(msg string) bool {
	return strings.HasPrefix(msg, "partial:") || strings.Contains(msg, "partial data")
}
