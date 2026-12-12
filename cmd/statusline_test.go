package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func runStatusline(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	viperResetForTest(t)
	for _, c := range []*cobra.Command{statuslineCmd, statuslineInstallCmd} {
		c.Flags().VisitAll(func(f *pflag.Flag) { _ = f.Value.Set(f.DefValue); f.Changed = false })
	}
	statuslineCmd.PersistentFlags().VisitAll(func(f *pflag.Flag) { _ = f.Value.Set(f.DefValue); f.Changed = false })
	var out, errb bytes.Buffer
	code := runCLI(append([]string{"--config", writeTempConfig(t)}, args...), &out, &errb)
	return out.String(), errb.String(), code
}

func TestStatuslineParentPrintsTargets(t *testing.T) {
	out, _, code := runStatusline(t, "statusline")
	if code != 0 || !strings.Contains(out, "waybar, polybar, swiftbar, xbar") || !strings.Contains(out, "Example: oct statusline config waybar") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestStatuslineConfigGolden(t *testing.T) {
	golden := map[string]string{
		"waybar":  "\"custom/oct\": {\n  \"exec\": \"/opt/bin/oct usage --format waybar\",\n  \"return-type\": \"json\",\n  \"interval\": 60,\n  \"escape\": false\n}\n",
		"polybar": "[module/oct]\ntype = custom/script\ninterval = 60\nexec = /opt/bin/oct usage --format polybar\n",
	}
	for target, want := range golden {
		out, _, code := runStatusline(t, "statusline", "config", target, "--path", "/opt/bin/oct")
		if code != 0 || out != want {
			t.Errorf("%s: code=%d out=%q", target, code, out)
		}
	}
	for _, target := range []string{"swiftbar", "xbar"} {
		out, errOut, code := runStatusline(t, "statusline", "config", target)
		want := "#!/bin/bash\n# <bitbar.title>oct usage</bitbar.title>\n# <bitbar.version>v1.0</bitbar.version>\n# <bitbar.desc>AI CLI quota usage from one-click-ai-tools</bitbar.desc>\n# <bitbar.dependencies>oct</bitbar.dependencies>\noct usage --format swiftbar\n"
		if code != 0 || out != want {
			t.Errorf("%s: code=%d out=%q", target, code, out)
		}
		if strings.Contains(out, errOut) && errOut != "" {
			t.Errorf("explanation leaked to stdout")
		}
	}
}

// skipStatuslineInstallOnWindows skips install round trips where
// runStatuslineInstall refuses by design; TestStatuslineInstallRefusedOnWindows
// covers that refusal on every platform.
func skipStatuslineInstallOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("statusline install is not supported on windows")
	}
}

func TestStatuslineInstallRefusedOnWindows(t *testing.T) {
	for _, target := range []string{"xbar", "swiftbar", "zsh"} {
		err := runStatuslineInstall(io.Discard, target, "/x/oct", t.TempDir(), false, "windows")
		if err == nil || !strings.Contains(err.Error(), "not supported on windows") {
			t.Fatalf("%s: err = %v, want windows refusal", target, err)
		}
	}
}

func TestStatuslineConfigUnknownTarget(t *testing.T) {
	out, errOut, code := runStatusline(t, "statusline", "config", "nope")
	if code != 2 || out != "" || !strings.Contains(errOut, "supported: waybar") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestStatuslineInstallCreateRefuseForce(t *testing.T) {
	skipStatuslineInstallOnWindows(t)
	dir := t.TempDir()
	dest := filepath.Join(dir, "oct.5m.sh")
	out, errOut, code := runStatusline(t, "statusline", "install", "xbar", "--dir", dir)
	if code != 0 || !strings.Contains(out, dest) {
		t.Fatalf("install: code=%d out=%q err=%q", code, out, errOut)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(dest); err != nil || fi.Mode().Perm() != 0o755 {
			t.Fatalf("stat=%v err=%v", fi, err)
		}
	}
	if err := os.WriteFile(dest, []byte("custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, errOut, code = runStatusline(t, "statusline", "install", "xbar", "--dir", dir)
	if code == 0 || !strings.Contains(errOut, "--force") {
		t.Fatalf("expected refusal: code=%d err=%q", code, errOut)
	}
	if b, _ := os.ReadFile(dest); string(b) != "custom" {
		t.Fatalf("file overwritten without --force")
	}
	if _, _, code = runStatusline(t, "statusline", "install", "xbar", "--dir", dir, "--force"); code != 0 {
		t.Fatalf("force failed")
	}
	if b, _ := os.ReadFile(dest); !strings.Contains(string(b), "usage --format swiftbar") {
		t.Fatalf("force did not overwrite: %q", b)
	}
}

func TestStatuslineInstallRejectsUnsupported(t *testing.T) {
	_, errOut, code := runStatusline(t, "statusline", "install", "waybar", "--dir", t.TempDir())
	if code != 2 || !strings.Contains(errOut, "unsupported install target") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	dir := t.TempDir()
	err := runStatuslineInstall(&bytes.Buffer{}, "xbar", "oct", dir, false, "windows")
	if err == nil || !strings.Contains(err.Error(), "windows") {
		t.Fatalf("err=%v", err)
	}
	if _, serr := os.Stat(filepath.Join(dir, "oct.5m.sh")); serr == nil {
		t.Fatal("file written on windows")
	}
	if err := runStatuslineInstall(&bytes.Buffer{}, "swiftbar", "oct", "", false, "linux"); err == nil {
		t.Fatal("swiftbar default dir on linux should error")
	}
}

func TestStatuslinePickerModel(t *testing.T) {
	var m tea.Model = statuslinePickerModel{targets: []string{"a", "b"}}
	key := func(s string) tea.KeyMsg {
		if s == "esc" {
			return tea.KeyMsg{Type: tea.KeyEsc}
		}
		if s == "enter" {
			return tea.KeyMsg{Type: tea.KeyEnter}
		}
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	m, _ = m.Update(key("j"))
	m, _ = m.Update(key("j"))
	m, _ = m.Update(key("enter"))
	if got := m.(statuslinePickerModel).selected; got != "b" {
		t.Fatalf("selected=%q", got)
	}
	m = statuslinePickerModel{targets: []string{"a", "b"}}
	m, _ = m.Update(key("esc"))
	if !m.(statuslinePickerModel).cancelled {
		t.Fatal("esc should cancel")
	}
}

func TestStatuslineNoArgNonTTY(t *testing.T) {
	for _, verb := range []string{"config", "install"} {
		out, errs, code := runStatusline(t, "statusline", verb)
		if code != 2 || out != "" || !strings.Contains(errs, "Example: oct statusline "+verb) {
			t.Fatalf("%s: code=%d out=%q err=%q", verb, code, out, errs)
		}
	}
}

func TestStatuslineTooManyArgs(t *testing.T) {
	if _, _, code := runStatusline(t, "statusline", "config", "waybar", "xbar"); code == 0 {
		t.Fatal("expected failure")
	}
}

func TestStatuslineZshTarget(t *testing.T) {
	has := func(list []string, v string) bool {
		for _, x := range list {
			if x == v {
				return true
			}
		}
		return false
	}
	if !has(statuslineConfigTargets, "zsh") || !has(statuslineInstallTargets, "zsh") {
		t.Fatalf("config=%v install=%v", statuslineConfigTargets, statuslineInstallTargets)
	}
	snip, err := statuslineSnippet("zsh", "/usr/local/bin/oct")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"oct completion zsh", "usage --format compact --from-snapshot", "OCT_PROMPT", "add-zsh-hook precmd", "/usr/local/bin/oct"} {
		if !strings.Contains(snip, want) {
			t.Fatalf("snippet missing %q", want)
		}
	}
	out, errs, code := runStatusline(t, "statusline", "config", "zsh", "--path", "/usr/local/bin/oct")
	if code != 0 || out != snip || !strings.Contains(errs, "# zsh snippet") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestStatuslineZshDefaultDir(t *testing.T) {
	home := t.TempDir()
	isolateTestHome(t, home)
	t.Setenv("ZSH_CUSTOM", "")
	if _, err := statuslineDefaultDir("zsh", "linux"); err == nil || !strings.Contains(err.Error(), "--dir") {
		t.Fatalf("expected --dir error, got %v", err)
	}
	custom := filepath.Join(home, ".oh-my-zsh", "custom")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	if d, err := statuslineDefaultDir("zsh", "linux"); err != nil || d != filepath.Join(custom, "plugins", "oct") {
		t.Fatalf("d=%q err=%v", d, err)
	}
	zc := t.TempDir()
	t.Setenv("ZSH_CUSTOM", zc)
	if d, err := statuslineDefaultDir("zsh", "linux"); err != nil || d != filepath.Join(zc, "plugins", "oct") {
		t.Fatalf("d=%q err=%v", d, err)
	}
}

func TestStatuslineInstallZsh(t *testing.T) {
	skipStatuslineInstallOnWindows(t)
	dir := t.TempDir()
	dest := filepath.Join(dir, "oct.plugin.zsh")
	out, errOut, code := runStatusline(t, "statusline", "install", "zsh", "--dir", dir, "--path", "/x/oct")
	if code != 0 || !strings.Contains(out, dest) || !strings.Contains(out, "plugins=(...)") || !strings.Contains(out, "OCT_PROMPT=1") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	want, _ := statuslineSnippet("zsh", "/x/oct")
	if b, _ := os.ReadFile(dest); string(b) != want {
		t.Fatalf("content mismatch")
	}
	if fi, err := os.Stat(dest); err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("stat=%v err=%v", fi, err)
	}
	if _, errOut, code = runStatusline(t, "statusline", "install", "zsh", "--dir", dir); code == 0 || !strings.Contains(errOut, "--force") {
		t.Fatalf("expected refusal: code=%d err=%q", code, errOut)
	}
	if err := os.WriteFile(dest, []byte("custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code = runStatusline(t, "statusline", "install", "zsh", "--dir", dir, "--force"); code != 0 {
		t.Fatalf("force failed")
	}
	if b, _ := os.ReadFile(dest); string(b) == "custom" {
		t.Fatalf("not overwritten")
	}
}
