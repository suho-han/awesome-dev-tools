//go:build unix

package usage

import (
	"os/exec"
	"syscall"
)

// detachCommandTTY isolates a subprocess from the caller's controlling
// terminal: the child runs in a new session (Setsid) with no controlling
// terminal, and stdin stays at exec.Cmd's /dev/null default, so a CLI that
// prompts on the terminal cannot steal the caller's TTY.
//
// Detaching does not stop a browser-based login: `agy --print /usage`
// (agy 1.5.22) still runs xdg-open/open on its OAuth URL and waits for the
// code without a controlling terminal. Antigravity usage therefore uses the
// login-free `agy usage` subcommand instead (see gemini.go).
func detachCommandTTY(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}
