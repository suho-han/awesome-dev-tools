//go:build windows

package cmd

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestReplaceExecutableReplacesRunningExe reproduces the real failure: a
// plain rename onto a running .exe is "Access is denied" on Windows.
func TestReplaceExecutableReplacesRunningExe(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "oct.exe")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyFileForTest(t, self, target)

	// Run the copied test binary as a child that blocks on stdin, so Windows
	// holds an image lock on target for the duration of the swap.
	cmd := exec.Command(target, "-test.run=^TestHelperBlockOnStdin$")
	cmd.Env = append(os.Environ(), "OCT_SWAP_TEST_HELPER=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		_ = cmd.Wait()
		cleanupStaleExecutables(target)
	})
	time.Sleep(500 * time.Millisecond)

	src := filepath.Join(dir, "new-oct.exe")
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(src, target); err != nil {
		t.Fatalf("replaceExecutable() on a running exe: %v", err)
	}
	if data, _ := os.ReadFile(target); string(data) != "new" {
		t.Fatalf("target content = %q, want new", data)
	}
}

// TestHelperBlockOnStdin is the child process for the test above; it is a
// no-op in normal runs.
func TestHelperBlockOnStdin(t *testing.T) {
	if os.Getenv("OCT_SWAP_TEST_HELPER") != "1" {
		t.Skip("helper process only")
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func copyFileForTest(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}
