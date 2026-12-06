package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type menubarHelperLaunch struct {
	Executable string
	Args       []string
	ProjectDir string
	Mode       string
}

type menubarStopResult struct {
	Stopped int
	PIDs    []string
}

func resolveMenubarHelperLaunch(env map[string]string, execPath string, workingDir string) (menubarHelperLaunch, []string) {
	helperPath, searched := resolveMenubarHelperPath(env, execPath, workingDir)
	if helperPath != "" {
		return menubarHelperLaunch{Executable: helperPath, Mode: "swift-helper"}, searched
	}

	// The swift-package fallback runs the product named OctMenubarApp — a
	// stable-track process — so the beta track skips it and falls through to
	// the legacy Go menubar (its own process, correctly in the beta track).
	if currentMenubarTrack() == menubarTrackBeta {
		return menubarHelperLaunch{}, searched
	}

	projectDir, projectSearched, err := resolveMenubarProjectDir(execPath, workingDir)
	searched = append(searched, projectSearched...)
	if err != nil {
		return menubarHelperLaunch{}, searched
	}
	swiftPath, swiftSearched := resolveSwiftExecutablePath(env)
	searched = append(searched, swiftSearched...)
	if swiftPath == "" {
		return menubarHelperLaunch{}, searched
	}
	return menubarHelperLaunch{
		Executable: swiftPath,
		Args:       menubarSwiftRunArgs(projectDir),
		ProjectDir: projectDir,
		Mode:       "swift-package",
	}, searched
}

func resolveMenubarHelperPath(env map[string]string, execPath string, workingDir string) (string, []string) {
	candidates := menubarHelperCandidates(env, execPath, workingDir)
	searched := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		cleaned := filepath.Clean(candidate)
		searched = append(searched, cleaned)
		if info, err := os.Stat(cleaned); err == nil && !info.IsDir() {
			if runtime.GOOS == "windows" {
				return cleaned, searched
			}
			mode := info.Mode()
			if mode&0o111 != 0 {
				return cleaned, searched
			}
		}
	}
	return "", searched
}

func menubarHelperCandidates(env map[string]string, execPath string, workingDir string) []string {
	var candidates []string
	seen := map[string]struct{}{}
	appendCandidate := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		cleaned := filepath.Clean(path)
		if _, ok := seen[cleaned]; ok {
			return
		}
		seen[cleaned] = struct{}{}
		candidates = append(candidates, cleaned)
	}

	if explicit := strings.TrimSpace(env["OCT_MENUBAR_HELPER_PATH"]); explicit != "" {
		appendCandidate(explicit)
	}

	track := currentMenubarTrack()
	helperName := menubarHelperNameForTrack(track)

	baseDirs := []string{}
	if workingDir = strings.TrimSpace(workingDir); workingDir != "" {
		baseDirs = append(baseDirs, workingDir)
	}
	if execPath = strings.TrimSpace(execPath); execPath != "" {
		baseDirs = append(baseDirs, filepath.Dir(execPath))
	}

	// Source-tree build artifacts carry the Swift package product name
	// (OctMenubarApp), a stable-track process, so only the stable track
	// ever resolves them; an installed beta looks for its own helper name
	// in the install locations only.
	if track == menubarTrackStable {
		for _, base := range baseDirs {
			cursor := filepath.Clean(base)
			for i := 0; i < 6; i++ {
				appendCandidate(filepath.Join(cursor, stableHelperName))
				appendCandidate(filepath.Join(cursor, "macos", "OctMenubar", ".build", "debug", stableHelperName))
				// Release-config builds (used by the release workflow) land in
				// .build/release; checked after debug so dev worktrees keep
				// preferring the freshly-built debug helper.
				appendCandidate(filepath.Join(cursor, "macos", "OctMenubar", ".build", "release", stableHelperName))
				parent := filepath.Dir(cursor)
				if parent == cursor {
					break
				}
				cursor = parent
			}
		}
	}

	// Install locations hold the helper as <name>.app (see
	// menubar_bundle.go); the bare <name> executable is what installs before
	// the bundle layout left behind, still honored so an un-updated install
	// keeps working.
	appendInstalled := func(dir string) {
		appendCandidate(menubarHelperBundleExecutable(dir, helperName))
		appendCandidate(filepath.Join(dir, helperName))
	}

	// Self-update places the bundled helper beside the executable, including
	// custom OCT_INSTALL_DIR installs that are absent from PATH.
	if execPath = strings.TrimSpace(execPath); execPath != "" {
		appendInstalled(filepath.Dir(execPath))
	}

	if rawPath := strings.TrimSpace(env["PATH"]); rawPath != "" {
		for _, dir := range filepath.SplitList(rawPath) {
			if strings.TrimSpace(dir) == "" {
				continue
			}
			appendInstalled(dir)
		}
	}

	home := strings.TrimSpace(env["HOME"])
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = strings.TrimSpace(h)
		}
	}
	if home != "" {
		appendInstalled(filepath.Join(home, ".local", "bin"))
	}

	return candidates
}

func resolveSwiftExecutablePath(env map[string]string) (string, []string) {
	candidates := swiftExecutableCandidates(env)
	searched := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		cleaned := filepath.Clean(candidate)
		searched = append(searched, cleaned)
		if info, err := os.Stat(cleaned); err == nil && !info.IsDir() {
			if runtime.GOOS == "windows" || info.Mode()&0o111 != 0 {
				return cleaned, searched
			}
		}
	}
	return "", searched
}

func swiftExecutableCandidates(env map[string]string) []string {
	var candidates []string
	seen := map[string]struct{}{}
	appendCandidate := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		cleaned := filepath.Clean(path)
		if _, ok := seen[cleaned]; ok {
			return
		}
		seen[cleaned] = struct{}{}
		candidates = append(candidates, cleaned)
	}

	if explicit := strings.TrimSpace(env["OCT_MENUBAR_SWIFT_PATH"]); explicit != "" {
		appendCandidate(explicit)
	}
	// Building the SwiftUI helper needs the macro plugins that full Xcode
	// toolchains ship; the standalone CLT swift often lacks them (fails with
	// "SwiftUIMacros ... not found"), so prefer discovered Xcode toolchains
	// over PATH.
	if devDir := strings.TrimSpace(env["DEVELOPER_DIR"]); devDir != "" {
		appendCandidate(filepath.Join(devDir, "usr", "bin", "swift"))
	}
	for _, candidate := range xcodeToolchainSwiftCandidates(env) {
		appendCandidate(candidate)
	}
	if rawPath := strings.TrimSpace(env["PATH"]); rawPath != "" {
		for _, dir := range filepath.SplitList(rawPath) {
			if strings.TrimSpace(dir) == "" {
				continue
			}
			appendCandidate(filepath.Join(dir, "swift"))
		}
	}
	appendCandidate("/usr/bin/swift")
	return candidates
}

// xcodeAppSearchRoots lists the directories scanned for Xcode.app bundles.
// Package-level seam: tests override it so candidate order is isolated from
// whatever Xcode installs the host happens to have. ~/Downloads is
// deliberately excluded — probing it trips the macOS Downloads-folder TCC
// prompt on every helper launch. A Downloads-resident Xcode can still be
// pinned with OCT_MENUBAR_SWIFT_PATH.
var xcodeAppSearchRoots = func(env map[string]string) []string {
	roots := []string{"/Applications"}
	if home := strings.TrimSpace(env["HOME"]); home != "" {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	return roots
}

// xcodeToolchainSwiftCandidates finds swift front-ends inside installed
// Xcode.app bundles under the standard Applications locations. Two layouts
// are probed (Xcode ≤15 puts swift directly under Developer/usr/bin; newer
// ones nest it in Toolchains/XcodeDefault.xctoolchain).
func xcodeToolchainSwiftCandidates(env map[string]string) []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	roots := xcodeAppSearchRoots(env)

	var candidates []string
	for _, root := range roots {
		for _, pattern := range []string{
			filepath.Join(root, "Xcode*.app", "Contents", "Developer", "usr", "bin", "swift"),
			filepath.Join(root, "Xcode*.app", "Contents", "Developer", "Toolchains", "*.xctoolchain", "usr", "bin", "swift"),
		} {
			if matches, _ := filepath.Glob(pattern); len(matches) > 0 {
				candidates = append(candidates, matches...)
			}
		}
	}
	return candidates
}

func menubarSwiftRunArgs(projectDir string) []string {
	args := []string{"run", "--package-path", projectDir}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		args = append(args, "--scratch-path", filepath.Join(cacheDir, "one-click-tools", "OctMenubar"))
	}
	return append(args, "OctMenubarApp")
}

func isMenubarStopTarget(pid int, currentPID int, command string) bool {
	if pid == 0 || pid == currentPID {
		return false
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return false
	}

	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}

	executableName := filepath.Base(fields[0])
	if executableName == stableHelperName || executableName == betaHelperName {
		return true
	}
	if strings.Contains(fields[0], "/"+stableHelperName) || strings.Contains(fields[0], "/"+betaHelperName) {
		return true
	}
	if executableName == "swift" && len(fields) >= 2 && fields[1] == "run" && fields[len(fields)-1] == stableHelperName {
		return true
	}
	return isOctMenubarInstanceCommand(fields)
}

// isOctMenubarInstanceCommand reports whether a command line is a running
// oct menubar instance: the process itself must be oct (fields[0]), its
// subcommand must be `menubar`, and nothing but flags (--legacy, --daemon,
// --foreground) may follow. Anything looser misfires:
//   - `oct menubar <subcommand>` (stop, daemon enable, reconnect, doctor)
//     is a short-lived CLI call, often spawned by the helper itself; counted
//     as an instance, bare `oct menubar` skipped starting the helper.
//   - a shell or script that merely mentions oct and menubar in its
//     arguments (`zsh -c '... oct menubar --daemon'`) is not oct at all;
//     counted as an instance, `oct menubar stop` killed the calling shell.
func isOctMenubarInstanceCommand(fields []string) bool {
	if len(fields) < 2 || fields[1] != "menubar" || !isOctExecutablePath(fields[0]) {
		return false
	}
	for _, arg := range fields[2:] {
		if !strings.HasPrefix(arg, "-") {
			return false
		}
	}
	return true
}

// isOctExecutablePath matches the installed oct binaries, a repo-local
// build, and the temporary binary `go run main.go` executes.
func isOctExecutablePath(path string) bool {
	switch filepath.Base(path) {
	case "oct", betaExecutableName, "one-click-tools":
		return true
	case "main":
		return strings.Contains(path, "/go-build")
	}
	return strings.Contains(path, "one-click-tools")
}

// Menubar instances run in one of two tracks: beta installs (the oct-beta
// command install.sh creates for pre-release versions) and stable installs
// (oct). The single-instance observation and stop targets only ever cover
// the caller's own track, so a beta menubar and the stable one coexist
// without offering to replace each other.
const (
	menubarTrackBeta   = "beta"
	menubarTrackStable = "stable"
)

const betaExecutableName = "oct-beta"

// Each track owns its own helper binary name, so an installed beta and the
// stable oct launch, observe, and stop separate menubar apps.
const (
	stableHelperName = "OctMenubarApp"
	betaHelperName   = "OctMenubarApp-beta"
)

func menubarHelperNameForTrack(track string) string {
	if track == menubarTrackBeta {
		return betaHelperName
	}
	return stableHelperName
}

// menubarProcessTrack classifies a process command line by track. The beta
// executable and the beta helper name belong to the beta track; everything
// else — including the shared-name Swift package product — is stable.
func menubarProcessTrack(command string) string {
	for _, field := range strings.Fields(command) {
		base := filepath.Base(field)
		if base == betaExecutableName || base == betaHelperName {
			return menubarTrackBeta
		}
	}
	return menubarTrackStable
}

// currentMenubarTrack classifies the running oct itself. An installed beta
// is recognized by its basename; a dev binary (go run main.go) falls back
// to its version string, which carries the -beta suffix.
func currentMenubarTrack() string {
	if execPath, err := os.Executable(); err == nil && filepath.Base(execPath) == betaExecutableName {
		return menubarTrackBeta
	}
	if strings.Contains(rootCmd.Version, "beta") {
		return menubarTrackBeta
	}
	return menubarTrackStable
}

func buildMenubarHelper(ctx context.Context, projectDir string, stdout, stderr io.Writer) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("menubar helper build is supported only on macOS")
	}
	env := map[string]string{}
	for _, entry := range os.Environ() {
		if key, value, ok := strings.Cut(entry, "="); ok {
			env[key] = value
		}
	}
	swiftPath, searched := resolveSwiftExecutablePath(env)
	if swiftPath == "" {
		return fmt.Errorf("swift not found (searched: %s)", strings.Join(searched, ", "))
	}
	cmd := exec.CommandContext(ctx, swiftPath, "build")
	cmd.Dir = projectDir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	// A toolchain swift invoked directly still picks its SDK via
	// xcode-select (often the CLT SDK, whose SwiftUI lacks the macro
	// plugins). Point DEVELOPER_DIR at the discovered Xcode so the driver
	// uses that toolchain's SDK too.
	if developerDir := xcodeDeveloperDirForSwift(swiftPath); developerDir != "" {
		cmd.Env = append(os.Environ(), "DEVELOPER_DIR="+developerDir)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("swift build failed (%s): %w", swiftPath, err)
	}
	return nil
}

func xcodeDeveloperDirForSwift(swiftPath string) string {
	normalized := filepath.Clean(swiftPath)
	if idx := strings.Index(normalized, "/Contents/Developer/"); idx >= 0 {
		return normalized[:idx+len("/Contents/Developer")]
	}
	return ""
}

func installMenubarHelper(projectDir string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("menubar helper install is supported only on macOS")
	}
	src := filepath.Join(projectDir, ".build", "debug", "OctMenubarApp")
	if info, err := os.Stat(src); err != nil || info.IsDir() {
		return "", fmt.Errorf("built helper not found at %s (run 'oct menubar build-helper' first)", src)
	}
	dst, err := defaultMenubarInstallPath()
	if err != nil {
		return "", err
	}
	return installMenubarHelperBundle(src, filepath.Dir(dst), menubarHelperNameForTrack(currentMenubarTrack()))
}

// menubarHelperVersionMarker is the literal BuildVersion.swift embeds in the
// helper binary; doctor scans for it instead of executing the helper.
const menubarHelperVersionMarker = "oct-menubar-helper-version="

// probeMenubarHelperVersion extracts the helper's stamped build version by
// scanning the binary for menubarHelperVersionMarker. It deliberately never
// executes the helper: running an older helper with --version would launch
// its status item (pre-version helpers do not parse arguments) and hang
// until a probe timeout, flashing a menubar icon at the user. Returns ""
// when the file is unreadable or predates version stamping.
// Package var so tests can stub the scan.
var probeMenubarHelperVersion = func(helperPath string) string {
	data, err := os.ReadFile(helperPath)
	if err != nil {
		return ""
	}
	idx := bytes.Index(data, []byte(menubarHelperVersionMarker))
	if idx < 0 {
		return ""
	}
	start := idx + len(menubarHelperVersionMarker)
	end := start
	for end < len(data) && data[end] >= 0x21 && data[end] <= 0x7e { // printable ASCII run
		end++
	}
	version := string(data[start:end])
	if version == "" {
		return ""
	}
	return strings.TrimPrefix(version, "v")
}

func copyExecutableFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	// Write to a unique temp file and rename: replacing the destination in
	// place (O_TRUNC) can crash a helper process that is already running
	// from it, while rename leaves the old inode intact for the running
	// process. A fixed ".new" name would let two concurrent copies interleave
	// into one file, so take a CreateTemp name like replaceExecutable does.
	out, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpDst := out.Name()
	defer os.Remove(tmpDst)
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Chmod(0o755); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmpDst, dst)
}
