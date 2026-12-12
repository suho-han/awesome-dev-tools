package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// stubMenubarBundleSigning keeps tests from shelling out to codesign.
func stubMenubarBundleSigning(t *testing.T) {
	t.Helper()
	orig := signMenubarHelperBundle
	signMenubarHelperBundle = func(string) error { return nil }
	t.Cleanup(func() { signMenubarHelperBundle = orig })
}

func writeFakeHelper(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestInstallMenubarHelperBundleLayout(t *testing.T) {
	skipMenubarBundleOnWindows(t)
	stubMenubarBundleSigning(t)
	dir := t.TempDir()
	src := filepath.Join(t.TempDir(), "OctMenubarApp")
	writeFakeHelper(t, src, "HELPER "+menubarHelperVersionMarker+"0.1.12-beta.1\x00")

	exe, err := installMenubarHelperBundle(src, dir, betaHelperName)
	if err != nil {
		t.Fatalf("installMenubarHelperBundle: %v", err)
	}
	want := filepath.Join(dir, "OctMenubarApp-beta.app", "Contents", "MacOS", "OctMenubarApp-beta")
	if exe != want {
		t.Fatalf("executable = %q, want %q", exe, want)
	}
	if info, err := os.Stat(exe); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("bundle executable missing or not executable: %v", err)
	}
	plist, err := os.ReadFile(filepath.Join(dir, "OctMenubarApp-beta.app", "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{
		"<key>CFBundleIdentifier</key>\n    <string>OctMenubarApp-beta</string>",
		"<key>CFBundleExecutable</key>\n    <string>OctMenubarApp-beta</string>",
		"<key>CFBundleShortVersionString</key>\n    <string>0.1.12-beta.1</string>",
		"<key>LSUIElement</key>\n    <true/>",
		"oct menubar (beta)",
	} {
		if !strings.Contains(string(plist), needle) {
			t.Fatalf("Info.plist missing %q:\n%s", needle, plist)
		}
	}
	// No staging or backup directories left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("install dir entries = %v, want only the bundle", entries)
	}
}

// TestInstallMenubarHelperBundleReplacesBareExecutable pins the migration:
// the identity-less bare helper an older install left must not survive,
// or discovery and the daemon could keep launching it.
func TestInstallMenubarHelperBundleReplacesBareExecutable(t *testing.T) {
	stubMenubarBundleSigning(t)
	dir := t.TempDir()
	writeFakeHelper(t, filepath.Join(dir, stableHelperName), "OLD-BARE")
	writeFakeHelper(t, menubarHelperBundleExecutable(dir, stableHelperName), "OLD-BUNDLE")
	src := filepath.Join(t.TempDir(), "OctMenubarApp")
	writeFakeHelper(t, src, "NEW")

	exe, err := installMenubarHelperBundle(src, dir, stableHelperName)
	if err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(exe); string(content) != "NEW" {
		t.Fatalf("bundle executable = %q, want the new helper", content)
	}
	if _, err := os.Stat(filepath.Join(dir, stableHelperName)); !os.IsNotExist(err) {
		t.Fatalf("bare helper still present (err=%v)", err)
	}
}

// skipMenubarBundleOnWindows skips assertions about the macOS-only .app
// bundle that rely on POSIX paths and executable bits.
func skipMenubarBundleOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the menubar helper bundle is macOS-only")
	}
}

func TestMenubarHelperBundlePathAndInstallDir(t *testing.T) {
	skipMenubarBundleOnWindows(t)
	exe := "/Users/me/.local/bin/OctMenubarApp-beta.app/Contents/MacOS/OctMenubarApp-beta"
	if got := menubarHelperBundlePath(exe); got != "/Users/me/.local/bin/OctMenubarApp-beta.app" {
		t.Fatalf("bundle path = %q", got)
	}
	if got := menubarHelperInstallDir(exe); got != "/Users/me/.local/bin" {
		t.Fatalf("install dir = %q", got)
	}
	bare := "/Users/me/.local/bin/OctMenubarApp"
	if got := menubarHelperBundlePath(bare); got != "" {
		t.Fatalf("bare helper bundle path = %q, want empty", got)
	}
	if got := menubarHelperInstallDir(bare); got != "/Users/me/.local/bin" {
		t.Fatalf("bare install dir = %q", got)
	}
}

func TestMenubarHelperCandidatesPreferBundleOverBareExecutable(t *testing.T) {
	stubMenubarTrack(t, "0.1.6-beta.1")
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	writeFakeHelper(t, filepath.Join(binDir, betaHelperName), "BARE")
	writeFakeHelper(t, menubarHelperBundleExecutable(binDir, betaHelperName), "BUNDLE")

	resolved, _ := resolveMenubarHelperPath(map[string]string{"HOME": home}, filepath.Join(binDir, "oct-beta"), "")
	if want := menubarHelperBundleExecutable(binDir, betaHelperName); resolved != want {
		t.Fatalf("resolved = %q, want the bundle executable %q", resolved, want)
	}
}

// A bundled helper's ps command line is its Contents/MacOS executable; it
// must still count as a running instance in the right track.
func TestBundledHelperIsMenubarInstance(t *testing.T) {
	cmd := "/Users/me/.local/bin/OctMenubarApp-beta.app/Contents/MacOS/OctMenubarApp-beta"
	if !isMenubarStopTarget(200, 42, cmd) {
		t.Fatal("bundled beta helper not recognized as a menubar instance")
	}
	if got := menubarProcessTrack(cmd); got != menubarTrackBeta {
		t.Fatalf("track = %q, want beta", got)
	}
}

// Reinstalling over an existing bundle must keep the executable path
// present throughout and leave no staging directories behind.
func TestInstallMenubarHelperBundleReinstallInPlace(t *testing.T) {
	stubMenubarBundleSigning(t)
	dir := t.TempDir()
	src := filepath.Join(t.TempDir(), "OctMenubarApp")
	writeFakeHelper(t, src, "V1")
	if _, err := installMenubarHelperBundle(src, dir, stableHelperName); err != nil {
		t.Fatal(err)
	}
	exe := menubarHelperBundleExecutable(dir, stableHelperName)
	before, err := os.Stat(filepath.Dir(exe))
	if err != nil {
		t.Fatal(err)
	}

	writeFakeHelper(t, src, "V2")
	if _, err := installMenubarHelperBundle(src, dir, stableHelperName); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(exe); string(content) != "V2" {
		t.Fatalf("executable = %q, want V2", content)
	}
	after, err := os.Stat(filepath.Dir(exe))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("Contents/MacOS was replaced as a directory; the executable path would briefly vanish")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("install dir entries = %v, want only the bundle", entries)
	}
}
