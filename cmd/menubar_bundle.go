package cmd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// The Swift menubar helper is installed as a minimal .app bundle
// (<dir>/<name>.app/Contents/MacOS/<name>) rather than a bare executable.
//
// macOS 26+ gates every status item through the "Allow in Menu Bar" list,
// keyed by the app the item belongs to. A bare executable has no bundle
// identity, so macOS files its items under whatever app launched it — e.g.
// the IDE whose integrated terminal ran `oct menubar` — and the item
// inherits that app's allow/deny state. Observed in the field: the beta
// helper got filed under an IDE that was denied in the menu bar, so the
// helper ran normally while its status item was never drawn
// (MenuBarAgent: "Creating status item …, isAllowed: false"). A bundle with
// its own identifier gets its own entry, and launching it through
// LaunchServices (`open`) or launchd keeps it from being attributed to the
// launching terminal.
//
// The release tarball still ships the bare executable; the bundle is
// assembled at install time (self-update, install-helper, install.sh).

// menubarHelperBundleExecutable is the helper's executable inside its bundle
// in dir.
func menubarHelperBundleExecutable(dir, name string) string {
	return filepath.Join(dir, name+".app", "Contents", "MacOS", name)
}

// menubarHelperBundlePath returns the .app directory when helperPath is a
// bundle executable (<x>.app/Contents/MacOS/<y>), else "".
func menubarHelperBundlePath(helperPath string) string {
	macOSDir := filepath.Dir(filepath.Clean(helperPath))
	contentsDir := filepath.Dir(macOSDir)
	bundleDir := filepath.Dir(contentsDir)
	if filepath.Base(macOSDir) != "MacOS" || filepath.Base(contentsDir) != "Contents" || !strings.HasSuffix(bundleDir, ".app") {
		return ""
	}
	return bundleDir
}

// menubarHelperInstallDir is the directory the helper was installed into:
// the bundle's parent for a bundled helper, the file's directory otherwise.
func menubarHelperInstallDir(helperPath string) string {
	if bundle := menubarHelperBundlePath(helperPath); bundle != "" {
		return filepath.Dir(bundle)
	}
	return filepath.Dir(helperPath)
}

// menubarHelperBundleInfoPlist renders the bundle's Info.plist.
//
// CFBundleIdentifier is deliberately the helper name ("OctMenubarApp" /
// "OctMenubarApp-beta"), not a reverse-DNS id: the bare executable used its
// name as its UserDefaults domain and Caches directory, so keeping it as the
// identifier carries the user's menubar settings across the move into a
// bundle. LSUIElement keeps it out of the Dock (the app also switches to the
// accessory policy itself, but only after launch).
func menubarHelperBundleInfoPlist(name, version string) []byte {
	if strings.TrimSpace(version) == "" {
		version = "0"
	}
	displayName := "oct menubar"
	if name == betaHelperName {
		displayName = "oct menubar (beta)"
	}
	esc := func(s string) string {
		var buf bytes.Buffer
		_ = xml.EscapeText(&buf, []byte(s))
		return buf.String()
	}
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleIdentifier</key>
    <string>%[1]s</string>
    <key>CFBundleName</key>
    <string>%[1]s</string>
    <key>CFBundleDisplayName</key>
    <string>%[2]s</string>
    <key>CFBundleExecutable</key>
    <string>%[1]s</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>%[3]s</string>
    <key>CFBundleVersion</key>
    <string>%[3]s</string>
    <key>LSMinimumSystemVersion</key>
    <string>14.0</string>
    <key>LSUIElement</key>
    <true/>
    <key>NSHighResolutionCapable</key>
    <true/>
</dict>
</plist>
`, esc(name), esc(displayName), esc(version)))
}

// signMenubarHelperBundle ad-hoc signs the assembled bundle so its signature
// covers Info.plist (identifier = CFBundleIdentifier). Best-effort: the
// executable keeps its own linker signature, which is enough to run. A
// package var so tests never shell out to codesign.
var signMenubarHelperBundle = func(bundleDir string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", bundleDir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("codesign: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// installMenubarHelperBundle installs src as <dir>/<name>.app and returns the
// bundle executable path. The bundle is assembled (and signed) beside the
// destination, then swapped in (swapInMenubarHelperBundle). A legacy bare executable <dir>/<name> left by
// older installs is removed so discovery and the daemon cannot fall back to
// the identity-less binary.
func installMenubarHelperBundle(src, dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(dir, "."+name+".app.tmp-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)

	macOSDir := filepath.Join(staging, "Contents", "MacOS")
	if err := os.MkdirAll(macOSDir, 0o755); err != nil {
		return "", err
	}
	if err := copyExecutableFile(src, filepath.Join(macOSDir, name)); err != nil {
		return "", err
	}
	version := probeMenubarHelperVersion(src)
	if err := os.WriteFile(filepath.Join(staging, "Contents", "Info.plist"), menubarHelperBundleInfoPlist(name, version), 0o644); err != nil {
		return "", err
	}
	if err := os.Chmod(staging, 0o755); err != nil {
		return "", err
	}
	if err := signMenubarHelperBundle(staging); err != nil {
		fmt.Fprintf(os.Stderr, "warning: menubar helper bundle not re-signed (%v); it still runs with the executable's own signature\n", err)
	}

	bundleDir := filepath.Join(dir, name+".app")
	if err := swapInMenubarHelperBundle(staging, bundleDir); err != nil {
		return "", err
	}

	legacy := filepath.Join(dir, name)
	if info, err := os.Lstat(legacy); err == nil && !info.IsDir() {
		_ = os.Remove(legacy)
	}
	executable := menubarHelperBundleExecutable(dir, name)
	// A launch-at-login daemon registered before the bundle layout points at
	// the bare executable just removed.
	if err := refreshMenubarDaemonProgram(executable); err != nil {
		fmt.Fprintf(os.Stderr, "warning: menubar daemon not repointed at %s: %v (run 'oct menubar daemon enable')\n", executable, err)
	}
	return executable, nil
}

// swapInMenubarHelperBundle moves a fully assembled bundle into place. A
// fresh install renames the whole directory. Over an existing bundle it
// renames file by file instead, so the executable path never disappears:
// a directory-level swap leaves a window where a concurrent `oct menubar
// restart` or launchd finds no helper (observed when the helper's own
// auto-update reinstalled it mid-restart). Each rename keeps a running
// helper's unlinked executable intact.
func swapInMenubarHelperBundle(staging, bundleDir string) error {
	if _, err := os.Lstat(bundleDir); os.IsNotExist(err) {
		return os.Rename(staging, bundleDir)
	}
	return filepath.WalkDir(staging, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(staging, path)
		if err != nil {
			return err
		}
		target := filepath.Join(bundleDir, rel)
		if d.IsDir() {
			if info, err := os.Lstat(target); err == nil && !info.IsDir() {
				if err := os.Remove(target); err != nil {
					return err
				}
			}
			return os.MkdirAll(target, 0o755)
		}
		return os.Rename(path, target)
	})
}
