package cmd

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

type feedbackHarness struct {
	home        string
	interactive bool
	ghPath      bool
	ghErr       error
	ghBody      string
	opened      string
}

func newFeedbackHarness(t *testing.T) *feedbackHarness {
	t.Helper()
	h := &feedbackHarness{home: t.TempDir()}
	t.Setenv("HOME", h.home)
	t.Setenv("USERPROFILE", h.home)
	t.Setenv("OCT_FEEDBACK_ENDPOINT", "")
	logs := filepath.Join(h.home, ".oct", "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	run := `{"command":"oct agent-update","exit_code":1,"error":"npm failed for ` + filepath.Join(h.home, "x") + ` api_key=SENTINEL"}` + "\n"
	if err := os.WriteFile(filepath.Join(logs, "oct-run.log"), []byte(run), 0o600); err != nil {
		t.Fatal(err)
	}

	saved := []any{feedbackInteractive, feedbackLookPath, feedbackRunGH, feedbackOpenBrowser, feedbackOSVersion, feedbackNow, feedbackHTTPClient}
	t.Cleanup(func() {
		feedbackInteractive = saved[0].(func(io.Reader, io.Writer) bool)
		feedbackLookPath = saved[1].(func(string) (string, error))
		feedbackRunGH = saved[2].(func(context.Context, string, string) (string, error))
		feedbackOpenBrowser = saved[3].(func(string) error)
		feedbackOSVersion = saved[4].(func() string)
		feedbackNow = saved[5].(func() time.Time)
		feedbackHTTPClient = saved[6].(*http.Client)
	})
	feedbackInteractive = func(io.Reader, io.Writer) bool { return h.interactive }
	feedbackLookPath = func(string) (string, error) {
		if h.ghPath {
			return "/usr/bin/gh", nil
		}
		return "", errors.New("not found")
	}
	feedbackRunGH = func(_ context.Context, _ string, body string) (string, error) {
		h.ghBody = body
		if h.ghErr != nil {
			return "", h.ghErr
		}
		return "https://github.com/suho-han/one-click-ai-tools/issues/999", nil
	}
	feedbackOpenBrowser = func(u string) error { h.opened = u; return nil }
	feedbackOSVersion = func() string { return "TestOS 1" }
	feedbackNow = func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }
	return h
}

func runFeedbackCmd(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	c := &cobra.Command{Use: "feedback", RunE: runFeedback, SilenceErrors: true, SilenceUsage: true}
	addFeedbackFlags(c)
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetIn(strings.NewReader(stdin))
	c.SetArgs(args)
	err := c.Execute()
	return out.String(), err
}

func (h *feedbackHarness) bundlePath() string {
	return filepath.Join(h.home, ".oct", "feedback", "oct-feedback-20261212-100000.zip")
}

func readZipEntries(t *testing.T, path string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(data)
	}
	return got
}

func TestFeedbackToFileSavesRedactedBundle(t *testing.T) {
	h := newFeedbackHarness(t)
	out, err := runFeedbackCmd(t, "", "--to", "file", "-m", "local only")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	entries := readZipEntries(t, h.bundlePath())
	run := entries["logs/oct-run.log"]
	if entries["message.txt"] != "local only" || !strings.Contains(run, "npm failed") || strings.Contains(run, "SENTINEL") || strings.Contains(run, h.home) {
		t.Fatalf("zip entries = %v", entries)
	}
	if !strings.Contains(out, "oct-run.log") || !strings.Contains(out, "Saved") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestFeedbackToServerUploadsMessageAndZip(t *testing.T) {
	h := newFeedbackHarness(t)
	var message string
	var zipBytes []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/feedback/report" {
			http.NotFound(w, r)
			return
		}
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(p)
			if p.FormName() == "message" {
				message = string(data)
			} else {
				zipBytes = data
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	t.Setenv("OCT_FEEDBACK_ENDPOINT", srv.URL+"/v1/feedback")

	out, err := runFeedbackCmd(t, "", "agent-update", "fails", "--to", "server", "--yes")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	saved, _ := os.ReadFile(h.bundlePath())
	if message != "agent-update fails" || len(zipBytes) == 0 || !bytes.Equal(zipBytes, saved) || !strings.Contains(out, "logs sent") {
		t.Fatalf("message=%q zip=%d out:\n%s", message, len(zipBytes), out)
	}
}

func TestFeedbackNoLogsSendsMessageOnly(t *testing.T) {
	h := newFeedbackHarness(t)
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	t.Setenv("OCT_FEEDBACK_ENDPOINT", srv.URL+"/v1/feedback")
	out, err := runFeedbackCmd(t, "", "--no-logs", "-m", "thanks", "-y")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(paths) != 1 || paths[0] != "/v1/feedback" {
		t.Fatalf("paths = %v", paths)
	}
	if _, err := os.Stat(h.bundlePath()); !os.IsNotExist(err) {
		t.Fatalf("bundle written with --no-logs: %v", err)
	}
}

func TestFeedbackNonInteractiveRequiresYes(t *testing.T) {
	newFeedbackHarness(t)
	t.Setenv("OCT_FEEDBACK_ENDPOINT", "http://127.0.0.1:1/v1/feedback")
	out, err := runFeedbackCmd(t, "piped message\n")
	var ue *usageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Feedback summary") {
		t.Fatalf("summary not shown:\n%s", out)
	}
}

func TestFeedbackRejectsBadInput(t *testing.T) {
	newFeedbackHarness(t)
	if _, err := runFeedbackCmd(t, "", "--to", "slack", "-m", "x"); err == nil || !strings.Contains(err.Error(), "invalid --to") {
		t.Fatalf("bad destination: %v", err)
	}
	if _, err := runFeedbackCmd(t, "", "--to", "server", "-y"); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty message: %v", err)
	}
	if _, err := runFeedbackCmd(t, "", "-m", strings.Repeat("a", 4001), "-y"); err == nil {
		t.Fatal("oversized message accepted")
	}
}

func TestFeedbackInteractivePromptsForMessageDestinationAndConfirm(t *testing.T) {
	h := newFeedbackHarness(t)
	h.interactive = true
	h.ghPath = true
	out, err := runFeedbackCmd(t, "first line\nsecond line\n\n2\ny\n")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(h.ghBody, "first line\nsecond line") || !strings.Contains(h.ghBody, "<details><summary>oct-run.log") || strings.Contains(h.ghBody, "SENTINEL") {
		t.Fatalf("gh body:\n%s", h.ghBody)
	}
	if !strings.Contains(out, "PUBLIC") || !strings.Contains(out, "issues/999") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestFeedbackInteractiveDeclineSendsNothing(t *testing.T) {
	h := newFeedbackHarness(t)
	h.interactive = true
	h.ghPath = true
	out, err := runFeedbackCmd(t, "", "-m", "x", "--to", "github")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if h.ghBody != "" || h.opened != "" || !strings.Contains(out, "nothing was sent") {
		t.Fatalf("sent despite decline:\n%s", out)
	}
}

func TestFeedbackGitHubWithoutGHOpensPrefilledIssue(t *testing.T) {
	h := newFeedbackHarness(t)
	out, err := runFeedbackCmd(t, "", "-m", "browser path", "--to", "github", "-y")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.HasPrefix(h.opened, "https://github.com/suho-han/one-click-ai-tools/issues/new?") || !strings.Contains(h.opened, "browser+path") {
		t.Fatalf("opened %q", h.opened)
	}
	if strings.Contains(h.opened, "SENTINEL") || !strings.Contains(out, "Drag") {
		t.Fatalf("output:\n%s\nurl: %s", out, h.opened)
	}
}

func TestFeedbackGitHubFallsBackWhenGHFails(t *testing.T) {
	h := newFeedbackHarness(t)
	h.ghPath = true
	h.ghErr = errors.New("not signed in")
	out, err := runFeedbackCmd(t, "", "-m", "fallback", "--to", "github", "-y")
	if err != nil || h.opened == "" || !strings.Contains(out, "not signed in") {
		t.Fatalf("err=%v opened=%q\n%s", err, h.opened, out)
	}
}

func TestRunLogWorthySkipsPolledSuccesses(t *testing.T) {
	jsonCmd := &cobra.Command{Use: "usage"}
	jsonCmd.Flags().Bool("json", false, "")
	_ = jsonCmd.Flags().Set("json", "true")
	rootCmd.AddCommand(jsonCmd)
	defer rootCmd.RemoveCommand(jsonCmd)
	plain := &cobra.Command{Use: "agent-update-test"}
	rootCmd.AddCommand(plain)
	defer rootCmd.RemoveCommand(plain)

	if runLogWorthy(jsonCmd, nil) {
		t.Fatal("successful --json run logged")
	}
	if !runLogWorthy(jsonCmd, errors.New("boom")) {
		t.Fatal("failed --json run skipped")
	}
	if !runLogWorthy(plain, nil) {
		t.Fatal("plain successful run skipped")
	}
	if runLogWorthy(nil, nil) {
		t.Fatal("nil command logged")
	}
}
