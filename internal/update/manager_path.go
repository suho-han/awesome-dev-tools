package update

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

func detectManagerFromBinaryPath(ctx context.Context, t Tool) (Manager, bool) {
	for _, binary := range preferredBinaries(t) {
		path, err := binaryLookup(binary)
		if err != nil || strings.TrimSpace(path) == "" {
			continue
		}
		candidates := classifyManagersFromBinaryPath(ctx, path)
		candidates = appendManagerIfMissing(candidates, detectNodePackageManagerFromInstalledBinary(path))
		if len(candidates) == 0 {
			continue
		}
		if len(candidates) == 1 {
			return candidates[0], true
		}
		if manager, ok := resolveAmbiguousPathManagers(ctx, t, candidates); ok {
			return manager, true
		}
		return candidates[0], true
	}
	return Unknown, false
}

func classifyManagersFromBinaryPath(ctx context.Context, path string) []Manager {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." {
		return nil
	}

	checks := []struct {
		manager  Manager
		prefixes []string
		contains []string
	}{
		{manager: Brew, prefixes: commandPrefixes(ctx, "brew", "--prefix", "bin"), contains: []string{filepath.Clean("/Cellar/")}},
		{manager: Pnpm, prefixes: commandPrefixes(ctx, "pnpm", "bin", ""), contains: nil},
		{manager: Yarn, prefixes: commandPrefixes(ctx, "yarn", "global", "bin"), contains: nil},
		{manager: Npm, prefixes: npmGlobalBinaryPrefixes(ctx), contains: nil},
		{manager: Cargo, prefixes: cargoBinaryPrefixes(), contains: nil},
		{manager: GoInstall, prefixes: goInstallBinaryPrefixes(ctx), contains: nil},
		{manager: Pip, prefixes: pipBinaryPrefixes(ctx), contains: nil},
	}

	var matches []Manager
	for _, check := range checks {
		for _, prefix := range check.prefixes {
			if hasPathPrefix(path, prefix) {
				matches = appendManagerIfMissing(matches, check.manager)
				break
			}
		}
		for _, marker := range check.contains {
			if marker != "" && strings.Contains(path, marker) {
				matches = appendManagerIfMissing(matches, check.manager)
				break
			}
		}
	}

	return matches
}

func appendManagerIfMissing(managers []Manager, manager Manager) []Manager {
	for _, existing := range managers {
		if existing == manager {
			return managers
		}
	}
	return append(managers, manager)
}

func resolveAmbiguousPathManagers(ctx context.Context, t Tool, candidates []Manager) (Manager, bool) {
	for _, manager := range candidates {
		if matchesInstalledPackage(ctx, manager, t) {
			return manager, true
		}
	}

	if preferred, ok := defaultManagerForTool(t); ok {
		for _, manager := range candidates {
			if manager == preferred {
				return manager, true
			}
		}
	}

	return Unknown, false
}

func matchesInstalledPackage(ctx context.Context, m Manager, t Tool) bool {
	if m != Brew && strings.TrimSpace(t.Package) == "" {
		return false
	}
	out, err := packageListCommand(ctx, m, t)
	if err != nil {
		return false
	}
	if m == Brew {
		return true
	}
	return strings.Contains(string(out), t.Package)
}

func packageListCommand(ctx context.Context, m Manager, t Tool) ([]byte, error) {
	switch m {
	case Brew:
		return memoizedCommandOutput(ctx, "brew", "list", t.BrewTarget())
	case Pnpm:
		return memoizedCommandOutput(ctx, "pnpm", "list", "-g", t.Package)
	case Yarn:
		return memoizedCommandOutput(ctx, "yarn", "global", "list", t.Package)
	case Npm:
		return memoizedCommandOutput(ctx, "npm", "list", "-g", t.Package)
	default:
		return nil, errExecutableNotFound
	}
}

func defaultManagerForTool(t Tool) (Manager, bool) {
	if m, ok := managerFromPackagePrefix(t.Package); ok {
		return m, true
	}
	if isAntigravityTool(t) {
		return AntigravityInstaller, true
	}
	if isCursorTool(t) {
		return CursorAgent, true
	}
	if strings.TrimSpace(t.Package) != "" {
		return Npm, true
	}
	if strings.TrimSpace(t.BrewPackage) != "" {
		return Brew, true
	}
	return Unknown, false
}

func commandPrefixes(ctx context.Context, name string, firstArg string, mode string) []string {
	var args []string
	switch {
	case name == "brew" && firstArg == "--prefix":
		args = []string{"--prefix"}
	case name == "pnpm" && firstArg == "bin":
		args = []string{"bin", "-g"}
	case name == "yarn" && firstArg == "global":
		args = []string{"global", "bin"}
	default:
		args = []string{firstArg}
	}
	out, err := memoizedCommandOutput(ctx, name, args...)
	if err != nil {
		return nil
	}
	prefix := strings.TrimSpace(string(out))
	if prefix == "" {
		return nil
	}
	prefix = filepath.Clean(prefix)
	if mode == "bin" {
		return []string{prefix}
	}
	return []string{prefix, filepath.Join(prefix, "bin")}
}

func npmGlobalBinaryPrefixes(ctx context.Context) []string {
	out, err := memoizedCommandOutput(ctx, "npm", "prefix", "-g")
	if err != nil {
		return nil
	}
	prefix := strings.TrimSpace(string(out))
	if prefix == "" {
		return nil
	}
	prefix = filepath.Clean(prefix)
	return []string{filepath.Join(prefix, "bin"), prefix}
}

func detectNodePackageManagerFromInstalledBinary(path string) Manager {
	resolved, err := filepath.EvalSymlinks(strings.TrimSpace(path))
	if err != nil || strings.TrimSpace(resolved) == "" {
		return Unknown
	}
	resolved = filepath.Clean(resolved)
	libNodeModules := string(os.PathSeparator) + filepath.Join("lib", "node_modules") + string(os.PathSeparator)
	if strings.Contains(resolved, libNodeModules) {
		return Npm
	}
	return Unknown
}

func versionFromBinary(ctx context.Context, t Tool) string {
	for _, binary := range preferredBinaries(t) {
		out, err := commandContextWithEnv(ctx, binary, "--version").Output()
		if err == nil {
			return firstNonEmptyLine(string(out))
		}
	}
	return ""
}

func firstNonEmptyLine(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func cargoBinaryPrefixes() []string {
	if home := strings.TrimSpace(os.Getenv("CARGO_HOME")); home != "" {
		return []string{filepath.Join(filepath.Clean(home), "bin")}
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return []string{filepath.Join(filepath.Clean(home), ".cargo", "bin")}
	}
	return nil
}

func goInstallBinaryPrefixes(ctx context.Context) []string {
	out, err := memoizedCommandOutput(ctx, "go", "env", "GOPATH")
	if err != nil {
		return nil
	}
	prefix := strings.TrimSpace(string(out))
	if prefix == "" {
		return nil
	}
	return []string{filepath.Join(filepath.Clean(prefix), "bin")}
}

func pipBinaryPrefixes(ctx context.Context) []string {
	out, err := memoizedCommandOutput(ctx, "python3", "-m", "site", "--user-base")
	if err != nil {
		return nil
	}
	base := strings.TrimSpace(string(out))
	if base == "" {
		return nil
	}
	return []string{filepath.Join(filepath.Clean(base), "bin"), filepath.Join(filepath.Clean(base), "Scripts")}
}

func hasPathPrefix(path, prefix string) bool {
	path = filepath.Clean(strings.TrimSpace(path))
	prefix = filepath.Clean(strings.TrimSpace(prefix))
	if path == "" || prefix == "" || path == "." || prefix == "." {
		return false
	}
	if path == prefix {
		return true
	}
	return strings.HasPrefix(path, prefix+string(os.PathSeparator))
}
