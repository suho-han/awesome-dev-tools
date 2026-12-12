// Package runlog keeps a small, local-only record of oct invocations so a
// user can attach recent run history to `oct feedback`. It is the only log
// oct writes on Windows (scheduled tasks there do not redirect output).
//
// Entries carry the command path, outcome, timing and the returned error
// text. Arguments and command output are never recorded. Nothing in this
// package sends data anywhere.
package runlog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// FileName is the active log; the previous generation is FileName + ".1".
	FileName = "oct-run.log"
	// MaxBytes rotates the active log once it reaches this size, bounding
	// disk use to about twice this value.
	MaxBytes = 1 << 20
	// maxErrorBytes bounds a single entry's error text.
	maxErrorBytes = 2000
	// DisableEnv turns run logging off when set to 0/false/off/no.
	DisableEnv = "OCT_RUN_LOG"
)

// Entry is one JSON line in the run log.
type Entry struct {
	Time       string `json:"time"`
	Version    string `json:"version"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	Command    string `json:"command"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// Dir is the directory that holds every oct log file.
func Dir(home string) string { return filepath.Join(home, ".oct", "logs") }

// Path is the active run-log file.
func Path(home string) string { return filepath.Join(Dir(home), FileName) }

// Enabled reports whether run logging is allowed by the environment.
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(DisableEnv))) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

// NewEntry builds an entry stamped with the current platform.
func NewEntry(version, command string, started time.Time, exitCode int, err error) Entry {
	e := Entry{
		Time:       started.UTC().Format(time.RFC3339),
		Version:    version,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		Command:    command,
		ExitCode:   exitCode,
		DurationMS: time.Since(started).Milliseconds(),
	}
	if err != nil {
		e.Error = truncateUTF8(err.Error(), maxErrorBytes)
	}
	return e
}

// Append writes one entry, rotating the file first when it is full.
func Append(home string, e Entry) error {
	if home == "" {
		return errors.New("runlog: empty home directory")
	}
	if err := os.MkdirAll(Dir(home), 0o755); err != nil {
		return err
	}
	path := Path(home)
	if info, err := os.Stat(path); err == nil && info.Size() >= MaxBytes {
		// Windows cannot rename over an existing file.
		_ = os.Remove(path + ".1")
		_ = os.Rename(path, path+".1")
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	// One write per line keeps concurrent appends from interleaving.
	_, werr := f.Write(append(line, '\n'))
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s + "…"
}
