package update

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/ui"
)

type Options struct {
	DryRun  bool
	Explain bool
	// JSON switches stdout to newline-delimited updateEvent records instead
	// of human-readable lines. JSON mode never prompts: missing tools are
	// skipped (see SkipMissing) unless InstallMissing is set.
	JSON bool
	// SkipMissing declines the "install now?" offer for enabled-but-not-
	// installed tools without prompting instead of waiting on stdin.
	SkipMissing bool
	// InstallMissing includes enabled-but-not-installed tools without
	// prompting, installing them through their default manager. Wins over
	// SkipMissing when both are set.
	InstallMissing bool
	// Only restricts the run to the named tools (binary names or aliases,
	// comma-separated entries allowed). When set, enabled_tools is ignored:
	// an explicit selection is stronger than the enable list, so a disabled
	// tool can still be updated on demand. Empty means no restriction.
	Only   []string
	Input  io.Reader
	Output io.Writer
}

type Plan struct {
	Tool           Tool
	Manager        Manager
	Reason         string
	ActiveBinary   string
	ActivePath     string
	VersionBefore  string
	InstallCommand []string
}

var confirmInstallPrompt = defaultConfirmInstallPrompt

// installTimeout caps the install loop itself — installs and their
// post-install version checks. Detection probes and the `brew update`
// refresh run before the clock starts (uncapped: they are read-only and
// typically fast), as does the interactive confirmation prompt. Swappable
// in tests.
var installTimeout = 10 * time.Minute

// ErrUpdateFailed marks a run where at least one tool failed to update;
// callers can match it with errors.Is.
var ErrUpdateFailed = errors.New("update failed")

func Run(ctx context.Context, opts ...Options) error {
	if ctx == nil {
		ctx = context.Background()
	}
	config := Options{}
	if len(opts) > 0 {
		config = opts[0]
	}
	out := config.Output
	if out == nil {
		out = os.Stdout
	}
	in := config.Input
	if in == nil {
		in = os.Stdin
	}
	if config.JSON && (config.Explain || config.DryRun) {
		return fmt.Errorf("--json cannot be combined with --explain or --dry-run")
	}
	emit := newEventEmitter(config.JSON, out)

	enabledTools := viper.GetStringSlice("enabled_tools")
	agentOrder := viper.GetStringSlice("agent_order")

	orderedTools := GetOrderedTools(agentOrder)
	toolsToUpdate := GetFilteredTools(enabledTools, orderedTools)
	if onlyTools, err := resolveOnlyTools(config.Only, orderedTools); err != nil {
		return err
	} else if onlyTools != nil {
		toolsToUpdate = onlyTools
	}

	if len(toolsToUpdate) == 0 {
		if config.JSON {
			emit.runStart(0)
			emit.runDone(0)
			return nil
		}
		fmt.Fprintln(out, "No tools selected for update.")
		return nil
	}

	// Detection probes the same manager commands from multiple entry points;
	// share one memoized cache for the detection phase only. The install loop
	// below keeps the memo-free ctx so post-install version checks re-probe.
	detectCtx := withProbeMemo(ctx)
	plans := ExplainPlans(detectCtx, toolsToUpdate)
	if config.Explain || config.DryRun {
		printPlans(out, plans)
	}
	if config.DryRun {
		fmt.Fprintf(out, "\nDry-run complete: %d tool(s) planned, 0 executed.\n", len(plans))
		return nil
	}

	confirmedTools, confirmedPlans, err := confirmMissingToolInstalls(in, out, toolsToUpdate, plans, config.SkipMissing || config.JSON, config.InstallMissing, emit)
	if err != nil {
		return err
	}
	toolsToUpdate = confirmedTools
	plans = confirmedPlans
	if len(toolsToUpdate) == 0 {
		if config.JSON {
			emit.runStart(0)
			emit.runDone(0)
			return nil
		}
		fmt.Fprintln(out, "No tools selected for update.")
		return nil
	}

	if runtime.GOOS == "darwin" && anyBrewManaged(detectCtx, toolsToUpdate) {
		if !config.JSON {
			fmt.Fprintln(out, "Updating Homebrew...")
		}
		if brewOut, err := commandContextWithEnv(ctx, "brew", "update").CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "brew update failed: %v\n%s\n", err, brewOut)
		}
	}

	total := len(toolsToUpdate)
	if config.JSON {
		emit.runStart(total)
	} else {
		fmt.Fprintf(out, "Updating %d tools...\n", total)
	}

	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	failureCount := 0

	for i, plan := range plans {
		tool := plan.Tool
		manager := plan.Manager
		current := i + 1

		if config.JSON {
			emit.toolStart(tool, manager, current, total, plan.VersionBefore)
		} else {
			lines := ui.InlineIconLines(tool.LobeIcon, 6, 3)
			if len(lines) >= 3 {
				fmt.Fprintf(out, "      %s\n", lines[0])
				fmt.Fprintf(out, "[%d/%d] %s %s: Updating... (using %s)\n", current, total, lines[1], tool.Colorize(tool.Name), manager)
				fmt.Fprintf(out, "      %s\n", lines[2])
			} else {
				fmt.Fprintf(out, "[%d/%d] %s: Updating... (using %s)\n", current, total, tool.Colorize(tool.Name), manager)
			}
		}

		// A canceled ceiling must not start new installs or recovery work.
		if err := ctx.Err(); err != nil {
			if config.JSON {
				emit.toolDone(tool, EventStatusSkipped, "", 0, err.Error())
			} else {
				fmt.Fprintf(out, "[%d/%d] %s ✗ Skipped: %v\n", current, total, tool.Colorize(tool.Name), err)
			}
			failureCount++
			continue
		}
		// A manager whose backing binary (npm, brew, ...) is itself absent
		// can only fail with a cryptic exec error — guide instead of running.
		if missing := manager.missingBinary(); missing != "" {
			guidance := missingManagerGuidance(missing, tool)
			if config.JSON {
				status := EventStatusSkipped
				if missing == "npm" || missing == "pnpm" || missing == "yarn" {
					// The Node.js toolchain as a whole is absent; consumers
					// surface a Node.js install link for these.
					status = EventStatusNpmMissing
				}
				emit.toolDone(tool, status, "", 0, guidance)
			} else {
				fmt.Fprintf(out, "[%d/%d] %s ✗ Skipped: %s\n", current, total, tool.Colorize(tool.Name), guidance)
			}
			failureCount++
			continue
		}
		versionBefore := plan.VersionBefore
		start := time.Now()
		output, err := runInstallWithFallback(ctx, manager, tool)
		duration := time.Since(start).Round(time.Second)
		durationSec := duration.Seconds()
		versionAfter := manager.GetInstalledVersion(ctx, tool)

		versionSummary := formatVersionSummary(versionBefore, versionAfter)
		if err != nil {
			if manager.IsNoChangeOutput(string(output)) {
				if config.JSON {
					emit.toolDone(tool, EventStatusUpToDate, versionAfter, durationSec, "")
				} else {
					fmt.Fprintf(out, "[%d/%d] %s ✓ Already up to date in %v%s\n", current, total, tool.Colorize(tool.Name), duration, versionSummary)
				}
				continue
			}
			if config.JSON {
				emit.toolDone(tool, EventStatusFailed, versionAfter, durationSec, failureDetail(err, output))
			} else {
				fmt.Fprintf(out, "[%d/%d] %s ✗ Failed after %v%s: %v\nOutput: %s\n", current, total, tool.Colorize(tool.Name), duration, versionSummary, err, string(output))
			}
			failureCount++
			continue
		}

		alreadyUpToDate := isAlreadyUpToDate(manager, versionBefore, versionAfter, string(output))
		if config.JSON {
			if alreadyUpToDate {
				emit.toolDone(tool, EventStatusUpToDate, versionAfter, durationSec, "")
			} else {
				emit.toolDone(tool, EventStatusUpdated, versionAfter, durationSec, "")
			}
		} else if alreadyUpToDate {
			fmt.Fprintf(out, "[%d/%d] %s ✓ Already up to date in %v%s\n", current, total, tool.Colorize(tool.Name), duration, versionSummary)
		} else {
			fmt.Fprintf(out, "[%d/%d] %s ✓ Updated successfully in %v%s\n", current, total, tool.Colorize(tool.Name), duration, versionSummary)
		}
	}
	if config.JSON {
		emit.runDone(failureCount)
	}
	if failureCount == 0 {
		if !config.JSON {
			fmt.Fprintln(out, "\nAll tools updated successfully!")
		}
		return nil
	}
	return fmt.Errorf("%w: %d tool(s) failed", ErrUpdateFailed, failureCount)
}

func (p Plan) IsInstalled() bool {
	if strings.TrimSpace(p.ActivePath) != "" {
		return true
	}
	if strings.TrimSpace(p.VersionBefore) != "" {
		return true
	}
	return p.Reason == "active binary path" || p.Reason == "installed package lookup"
}

func confirmMissingToolInstalls(in io.Reader, out io.Writer, tools []Tool, plans []Plan, skipMissing bool, installMissing bool, emit *eventEmitter) ([]Tool, []Plan, error) {
	confirmedTools := make([]Tool, 0, len(tools))
	confirmedPlans := make([]Plan, 0, len(plans))
	// One reader shared by every prompt in the run so buffered input is never
	// dropped between prompts.
	reader := bufio.NewReader(in)

	for i, plan := range plans {
		if plan.IsInstalled() {
			confirmedTools = append(confirmedTools, tools[i])
			confirmedPlans = append(confirmedPlans, plan)
			continue
		}

		if installMissing {
			// The caller already asked the user (e.g. the menu bar app's
			// confirmation dialog); install through the default manager.
			confirmedTools = append(confirmedTools, tools[i])
			confirmedPlans = append(confirmedPlans, plan)
			continue
		}

		if skipMissing {
			// No-stdin callers cannot answer a prompt; declining is the safe
			// default, and the event stream — not prose — reports the skip in
			// JSON mode.
			if emit.active() {
				emit.skippedNotInstalled(plan)
			} else {
				fmt.Fprintf(out, "Skipping %s (not installed).\n", plan.Tool.Name)
			}
			continue
		}

		install, err := confirmInstallPrompt(reader, out, plan)
		if err != nil {
			return nil, nil, err
		}
		if !install {
			fmt.Fprintf(out, "Skipping %s (not installed).\n", plan.Tool.Name)
			continue
		}
		confirmedTools = append(confirmedTools, tools[i])
		confirmedPlans = append(confirmedPlans, plan)
	}

	return confirmedTools, confirmedPlans, nil
}

// defaultConfirmInstallPrompt reads the answer from the shared prompt reader
// passed in: a fresh bufio.Reader per prompt would buffer ahead and silently
// swallow answers meant for later prompts when stdin is piped (the same bug
// class the config flow's shared prompt reader fixes).
func defaultConfirmInstallPrompt(in *bufio.Reader, out io.Writer, plan Plan) (bool, error) {
	cmd := strings.Join(plan.InstallCommand, " ")
	if cmd == "" {
		cmd = string(plan.Manager)
	}
	fmt.Fprintf(out, "%s is not installed. Install now?\nCommand: %s\n[Y/n]: ", plan.Tool.Name, cmd)

	answer, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	// Enter accepts the default. A closed stdin (including older scheduled
	// jobs) must never authorize installation without an answer.
	return (answer == "" && err == nil) || answer == "y" || answer == "yes", nil
}

// missingManagerGuidance explains why an install cannot run when the
// manager's backing executable is itself absent, pointing at the lightest
// way to get it back.
func missingManagerGuidance(missing string, t Tool) string {
	switch missing {
	case "npm", "pnpm", "yarn":
		return fmt.Sprintf("%s not found in PATH. %s installs via npm and has no standalone installer — install Node.js first (e.g. `brew install node`, nvm, or mise), then re-run `oct agent-update`.", missing, t.Name)
	case "brew":
		return "brew not found in PATH. Install Homebrew from https://brew.sh, then re-run `oct agent-update`."
	default:
		return fmt.Sprintf("%s not found in PATH — install it first, then re-run `oct agent-update`.", missing)
	}
}

func formatVersionSummary(before, after string) string {
	before = strings.TrimSpace(before)
	after = strings.TrimSpace(after)
	switch {
	case before != "" && after != "" && before != after:
		return fmt.Sprintf(" (%s → %s)", before, after)
	case after != "":
		return fmt.Sprintf(" (%s)", after)
	case before != "":
		return fmt.Sprintf(" (%s)", before)
	default:
		return ""
	}
}

func isAlreadyUpToDate(manager Manager, before, after, output string) bool {
	before = strings.TrimSpace(before)
	after = strings.TrimSpace(after)
	if before != "" && after != "" && before != after {
		return false
	}
	return (before != "" && before == after) || manager.IsNoChangeOutput(output)
}

// failureDetail packs the exec error plus a tail of the installer output into
// a tool_done(failed) error field. `exit status 1` alone tells the menu bar
// app's failure dialog — and its user — nothing about why the install died;
// the manager's own error lines do. The tail is capped so one noisy installer
// cannot balloon the event stream.
func failureDetail(err error, output []byte) string {
	detail := strings.TrimSpace(string(output))
	const maxTail = 600
	if len(detail) > maxTail {
		detail = "…" + detail[len(detail)-maxTail:]
	}
	if detail == "" {
		return err.Error()
	}
	return err.Error() + "\n" + detail
}

func ExplainPlans(ctx context.Context, tools []Tool) []Plan {
	plans := make([]Plan, 0, len(tools))
	for _, tool := range tools {
		manager, reason := explainResolvedManager(ctx, tool)
		binary, path := firstResolvedBinary(tool)
		cmd := manager.InstallCommandCtx(ctx, tool)
		version := manager.GetInstalledVersion(ctx, tool)
		plans = append(plans, Plan{
			Tool:           tool,
			Manager:        manager,
			Reason:         reason,
			ActiveBinary:   binary,
			ActivePath:     path,
			VersionBefore:  version,
			InstallCommand: append([]string{cmd.Path}, cmd.Args[1:]...),
		})
	}
	return plans
}

func explainResolvedManager(ctx context.Context, t Tool) (Manager, string) {
	if m, reason := detectManagerWithReason(ctx, t); m != Unknown {
		return m, reason
	}
	m, ok := defaultManagerForTool(t)
	if !ok {
		return Unknown, "unknown"
	}
	if m == Npm && m.missingBinary() != "" {
		if installer, ok := npmFreeInstallerFor(t); ok {
			return installer, "official install script (npm not found)"
		}
		return m, "npm not found"
	}
	return m, "default fallback"
}

func firstResolvedBinary(t Tool) (string, string) {
	for _, binary := range preferredBinaries(t) {
		if path, err := binaryLookup(binary); err == nil && strings.TrimSpace(path) != "" {
			return binary, path
		}
	}
	return "", ""
}

func printPlans(w io.Writer, plans []Plan) {
	fmt.Fprintln(w, "update plan")
	for _, plan := range plans {
		fmt.Fprintf(w, "- %s\n", plan.Tool.Name)
		fmt.Fprintf(w, "  manager: %s (%s)\n", plan.Manager, plan.Reason)
		if plan.ActiveBinary != "" {
			fmt.Fprintf(w, "  active binary: %s -> %s\n", plan.ActiveBinary, plan.ActivePath)
		}
		if plan.VersionBefore != "" {
			fmt.Fprintf(w, "  version before: %s\n", plan.VersionBefore)
		}
		fmt.Fprintf(w, "  package: %s\n", plan.Tool.Package)
		fmt.Fprintf(w, "  command: %s\n", strings.Join(plan.InstallCommand, " "))
	}
}

func anyBrewManaged(ctx context.Context, tools []Tool) bool {
	for _, t := range tools {
		if ResolveManagerForInstall(ctx, t) == Brew {
			return true
		}
	}
	return false
}

func runInstallWithFallback(ctx context.Context, manager Manager, t Tool) ([]byte, error) {
	if manager != Npm {
		cmd := manager.InstallCommandCtx(ctx, t)
		output, err := cmd.CombinedOutput()
		if err == nil {
			return output, nil
		}
		return output, err
	}

	output, err := runNpmInstallRecoveringConflicts(ctx, t.Package, "")
	if err == nil {
		return output, nil
	}
	if isNpmConflictError(string(output)) {
		forceOut, forceErr := runNpmInstallRecoveringConflicts(ctx, t.Package, "", "--force")
		if forceErr == nil {
			return forceOut, nil
		}
		if !isNpmPermissionError(string(forceOut)) {
			return forceOut, forceErr
		}
		return runLocalNpmInstall(ctx, t, forceOut, forceErr)
	}
	if !isNpmPermissionError(string(output)) {
		return output, err
	}
	return runLocalNpmInstall(ctx, t, output, err)
}

func runLocalNpmInstall(ctx context.Context, t Tool, originalOutput []byte, originalErr error) ([]byte, error) {
	home, homeErr := os.UserHomeDir()
	if homeErr != nil || strings.TrimSpace(home) == "" {
		return originalOutput, originalErr
	}

	localPrefix := home + "/.local"
	fallbackOut, fallbackErr := runNpmInstallRecoveringConflicts(ctx, t.Package, localPrefix)
	if fallbackErr != nil {
		if isNpmConflictError(string(fallbackOut)) {
			return runNpmInstallRecoveringConflicts(ctx, t.Package, localPrefix, "--force")
		}
		return fallbackOut, fallbackErr
	}
	return fallbackOut, nil
}

func isNpmPermissionError(output string) bool {
	o := strings.ToLower(output)
	return strings.Contains(o, "npm err! code eacces") || strings.Contains(o, "permission denied")
}

func isNpmConflictError(output string) bool {
	o := strings.ToLower(output)
	return strings.Contains(o, "npm err! code eexist") ||
		strings.Contains(o, "file already exists") ||
		strings.Contains(o, "npm err! code enotempty") ||
		strings.Contains(o, "directory not empty")
}

func runNpmInstall(ctx context.Context, pkg, prefix string, extraArgs ...string) ([]byte, error) {
	args := []string{"install", "-g"}
	if prefix != "" {
		args = append(args, "--prefix", prefix)
	}
	args = append(args, extraArgs...)
	args = append(args, pkg)
	cmd := commandContextWithEnv(ctx, "npm", args...)
	return cmd.CombinedOutput()
}

func runNpmInstallRecoveringConflicts(ctx context.Context, pkg, prefix string, extraArgs ...string) ([]byte, error) {
	output, err := runNpmInstall(ctx, pkg, prefix, extraArgs...)
	if err == nil || !isNpmConflictError(string(output)) {
		return output, err
	}
	if !cleanupNpmConflictDest(string(output)) {
		return output, err
	}
	return runNpmInstall(ctx, pkg, prefix, extraArgs...)
}

func cleanupNpmConflictDest(output string) bool {
	dest := extractNpmDestPath(output)
	if dest == "" {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false
	}
	if !shouldRemoveNpmConflictDest(dest, home) {
		return false
	}
	return os.RemoveAll(dest) == nil
}

func extractNpmDestPath(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "npm ERR! dest "):
			return strings.TrimSpace(strings.TrimPrefix(line, "npm ERR! dest "))
		case strings.HasPrefix(line, "error dest "):
			return strings.TrimSpace(strings.TrimPrefix(line, "error dest "))
		}
	}
	return ""
}

func shouldRemoveNpmConflictDest(dest, home string) bool {
	cleanDest := filepath.Clean(dest)
	cleanHome := filepath.Clean(home)
	if cleanDest == "." || cleanHome == "." {
		return false
	}
	if !strings.HasPrefix(cleanDest, cleanHome+string(os.PathSeparator)) {
		return false
	}
	if !strings.Contains(cleanDest, string(os.PathSeparator)+"node_modules"+string(os.PathSeparator)) {
		return false
	}
	return strings.HasPrefix(filepath.Base(cleanDest), ".")
}
