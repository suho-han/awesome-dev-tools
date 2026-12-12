package runlog

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAppendWritesJSONLines(t *testing.T) {
	home := t.TempDir()
	started := time.Now().Add(-1500 * time.Millisecond)
	if err := Append(home, NewEntry("1.2.3", "oct agent-update", started, 1, errors.New("npm failed"))); err != nil {
		t.Fatal(err)
	}
	if err := Append(home, NewEntry("1.2.3", "oct usage", started, 0, nil)); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(Path(home))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []Entry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		entries = append(entries, e)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d", len(entries))
	}
	if e := entries[0]; e.Command != "oct agent-update" || e.ExitCode != 1 || e.Error != "npm failed" || e.DurationMS < 1000 || e.Version != "1.2.3" || e.OS == "" {
		t.Fatalf("first entry = %+v", e)
	}
	if entries[1].Error != "" {
		t.Fatalf("success entry has error %q", entries[1].Error)
	}
}

func TestAppendRotatesFullLog(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(Dir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(home), []byte(strings.Repeat("x", MaxBytes)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(home)+".1", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Append(home, NewEntry("v", "oct", time.Now(), 0, nil)); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(Path(home) + ".1"); err != nil || info.Size() != MaxBytes {
		t.Fatalf("rotated file: %v %v", info, err)
	}
	if info, err := os.Stat(Path(home)); err != nil || info.Size() >= MaxBytes {
		t.Fatalf("active file not reset: %v %v", info, err)
	}
}

func TestNewEntryTruncatesLongErrors(t *testing.T) {
	e := NewEntry("v", "oct", time.Now(), 1, errors.New(strings.Repeat("한", 2000)))
	if len(e.Error) > maxErrorBytes+len("…") || !strings.HasSuffix(e.Error, "…") {
		t.Fatalf("error length %d", len(e.Error))
	}
}

func TestEnabledHonoursEnv(t *testing.T) {
	for value, want := range map[string]bool{"": true, "1": true, "0": false, "false": false, "OFF": false, "no": false} {
		t.Setenv(DisableEnv, value)
		if got := Enabled(); got != want {
			t.Fatalf("%q: got %v", value, got)
		}
	}
}
