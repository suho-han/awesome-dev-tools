package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubWindowsSwap makes renames onto target fail while target exists, the
// way Windows rejects overwriting a running .exe, and forces the Windows
// swap path on any host.
func stubWindowsSwap(t *testing.T, target string, failSecondInstall bool) {
	t.Helper()
	origGOOS, origRename := replaceExecutableGOOS, renameFile
	t.Cleanup(func() { replaceExecutableGOOS, renameFile = origGOOS, origRename })
	replaceExecutableGOOS = "windows"
	installs := 0
	renameFile = func(from, to string) error {
		if to == target && !strings.Contains(from, staleExecutableSuffix) {
			installs++
			if _, err := os.Stat(target); err == nil {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("Access is denied.")}
			}
			if failSecondInstall && installs == 2 {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("disk full")}
			}
		}
		return os.Rename(from, to)
	}
}

func writeSwapFixture(t *testing.T) (dir, src, target string) {
	t.Helper()
	dir = t.TempDir()
	src = filepath.Join(dir, "src-oct.exe")
	target = filepath.Join(dir, "oct.exe")
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, src, target
}

func TestReplaceExecutableMovesLockedTargetAsideOnWindows(t *testing.T) {
	dir, src, target := writeSwapFixture(t)
	// A leftover from an earlier update must be cleaned up, not block it.
	stale := target + staleExecutableSuffix + "1"
	if err := os.WriteFile(stale, []byte("older"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubWindowsSwap(t, target, false)

	if err := replaceExecutable(src, target); err != nil {
		t.Fatalf("replaceExecutable() error = %v", err)
	}
	if data, _ := os.ReadFile(target); string(data) != "new" {
		t.Fatalf("target content = %q, want new", data)
	}
	// Outside Windows nothing locks the aside copy, so it is removed at once.
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "oct.exe"+staleExecutableSuffix+"*")); len(leftovers) != 0 {
		t.Fatalf("aside copies left behind: %v", leftovers)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "oct.exe.tmp-*")); len(leftovers) != 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestReplaceExecutableRestoresTargetWhenWindowsSwapFails(t *testing.T) {
	dir, src, target := writeSwapFixture(t)
	stubWindowsSwap(t, target, true)

	if err := replaceExecutable(src, target); err == nil {
		t.Fatal("replaceExecutable() = nil, want error")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "old" {
		t.Fatalf("target = %q (err %v), want the previous executable restored", data, err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "oct.exe"+staleExecutableSuffix+"*")); len(leftovers) != 0 {
		t.Fatalf("aside copies left behind: %v", leftovers)
	}
}

func TestReplaceExecutableDoesNotSwapOutsideWindows(t *testing.T) {
	_, src, target := writeSwapFixture(t)
	origGOOS, origRename := replaceExecutableGOOS, renameFile
	t.Cleanup(func() { replaceExecutableGOOS, renameFile = origGOOS, origRename })
	replaceExecutableGOOS = "linux"
	calls := 0
	renameFile = func(from, to string) error {
		calls++
		return errors.New("permission denied")
	}

	if err := replaceExecutable(src, target); err == nil {
		t.Fatal("replaceExecutable() = nil, want the rename error")
	}
	if calls != 1 {
		t.Fatalf("rename calls = %d, want 1 (no aside fallback outside Windows)", calls)
	}
	if data, _ := os.ReadFile(target); string(data) != "old" {
		t.Fatalf("target content = %q, want untouched", data)
	}
}
