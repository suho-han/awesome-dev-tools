package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacOSDisablePreservesPlistOnFailure(t *testing.T) {
	home := t.TempDir()
	oldHome, oldList := homeDirPath, launchctlList
	t.Cleanup(func() { homeDirPath, launchctlList = oldHome, oldList })
	homeDirPath = func() (string, error) { return home, nil }
	t.Setenv("PATH", home)
	m := &MacOS{LabelPrefix: "com.oct"}
	path := launchAgentPath(home, m.LabelPrefix, AgentUpdateTask)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, failure := range []error{errors.New("query denied"), nil} {
		launchctlList = func(string) (bool, error) { return true, failure }
		if err := m.Disable(AgentUpdateTask); err == nil {
			t.Fatal("expected query or unload error")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "fixture" {
			t.Fatalf("lost plist: %v", err)
		}
	}
	launchctlList = func(string) (bool, error) { return false, nil }
	if err := m.Disable(AgentUpdateTask); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale plist: %v", err)
	}
}

func TestWindowsScheduleFailuresAndRemoval(t *testing.T) {
	w := &Windows{}
	denied := errors.New("denied")
	var calls []string
	w.run = func(args ...string) ([]byte, error) {
		calls = append(calls, args[0])
		return nil, denied
	}
	if err := w.Enable(AgentUpdateTask, DailyInterval, 9); !errors.Is(err, denied) {
		t.Fatalf("create: %v", err)
	}
	if err := w.Disable(AgentUpdateTask); !errors.Is(err, denied) {
		t.Fatalf("query: %v", err)
	}
	if got := strings.Join(calls, ","); got != "/Create,/Query" {
		t.Fatalf("unexpected destructive call: %v", calls)
	}
	registered := true
	deleteWorks := false
	w.run = func(args ...string) ([]byte, error) {
		switch args[0] {
		case "/Query":
			if registered {
				return []byte(`"\OneClickToolsUpdate","N/A","Ready"`), nil
			}
			return []byte(`"\Other\OneClickToolsUpdate","N/A","Ready"`), nil
		case "/Delete":
			if !registered {
				t.Fatal("deleted missing task")
			}
			registered = !deleteWorks
			return nil, nil
		default:
			t.Fatalf("unexpected command: %v", args)
			return nil, nil
		}
	}
	if err := w.Disable(AgentUpdateTask); err == nil {
		t.Fatal("task still registered")
	}
	deleteWorks = true
	for range 2 {
		if err := w.Disable(AgentUpdateTask); err != nil {
			t.Fatal(err)
		}
	}
}
