package feedback

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedactMasksSecretsAndIdentity(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"Users", "alice")
	r := NewRedactor(home)
	in := strings.Join([]string{
		"config at " + filepath.Join(home, ".oct", "config.yaml"),
		`windows C:\Users\bob\AppData\npm`,
		"linux /home/carol/.local/bin",
		"account dev@example.com failed",
		"api_key=abc123secret token: zzz999",
		"Authorization: Bearer abcdefghijklmnop",
		"key sk-ant-REDACTMEREDACTMEREDACTME",
		"gh ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123",
		"jwt eyJhbGciOiJIUzI1.eyJzdWIiOiIxMjM0.SflKxwRJSMeKKF2QT4",
	}, "\n")
	out := r.Redact(in)
	for _, leaked := range []string{"alice", "bob", "carol", "dev@example.com", "abc123secret", "zzz999", "abcdefghijklmnop", "REDACTME", "ghp_ABC", "SflKxwRJ"} {
		if strings.Contains(out, leaked) {
			t.Errorf("leaked %q in:\n%s", leaked, out)
		}
	}
	for _, kept := range []string{"~", "AppData", ".local/bin", "failed", "api_key=", "config.yaml"} {
		if !strings.Contains(out, kept) {
			t.Errorf("lost %q in:\n%s", kept, out)
		}
	}
}

func writeLog(t *testing.T, dir, name, content string, mod time.Time) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestCollectTailsRedactsAndOrdersLogs(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".oct", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	big := strings.Repeat("old line\n", perFileTailBytes/9+100) + "NEWEST " + filepath.Join(home, "x") + "\n"
	writeLog(t, dir, "agent-update.log", big, now.Add(-time.Hour))
	writeLog(t, dir, "oct-run.log", `{"error":"token=s3cr3t"}`+"\n", now)
	writeLog(t, dir, "notes.bin", "ignored", now)
	if err := os.Mkdir(filepath.Join(dir, "sub.log"), 0o755); err != nil {
		t.Fatal(err)
	}

	b, err := Collect(CollectOptions{Home: home, Version: "9.9.9", OSVersion: "Test OS"})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Logs) != 2 || b.Logs[0].Name != "oct-run.log" || b.Logs[1].Name != "agent-update.log" {
		t.Fatalf("logs = %+v", b.Logs)
	}
	run, update := b.Logs[0], b.Logs[1]
	if strings.Contains(run.Content, "s3cr3t") || run.Truncated {
		t.Fatalf("run log = %+v", run)
	}
	if !update.Truncated || len(update.Content) > perFileTailBytes || !strings.HasPrefix(update.Content, "old line") || !strings.Contains(update.Content, "NEWEST ~") {
		t.Fatalf("agent-update log truncated=%v len=%d head=%q", update.Truncated, len(update.Content), update.Content[:20])
	}
	if b.System.Version != "9.9.9" || b.System.OSVersion != "Test OS" || b.System.OS == "" {
		t.Fatalf("system = %+v", b.System)
	}
}

func TestCollectWithoutLogDirOrWithSkip(t *testing.T) {
	home := t.TempDir()
	b, err := Collect(CollectOptions{Home: home})
	if err != nil || len(b.Logs) != 0 {
		t.Fatalf("missing dir: %+v %v", b, err)
	}
	dir := filepath.Join(home, ".oct", "logs")
	_ = os.MkdirAll(dir, 0o755)
	writeLog(t, dir, "a.log", "x\n", time.Now())
	b, err = Collect(CollectOptions{Home: home, SkipLogs: true})
	if err != nil || len(b.Logs) != 0 {
		t.Fatalf("skip: %+v %v", b, err)
	}
}

func TestZipContainsMessageManifestAndLogs(t *testing.T) {
	b := &Bundle{Message: "hello", System: System{Version: "1"}, Logs: []LogFile{{Name: "oct-run.log", Content: "line\n", Bytes: 5}}}
	data, err := b.Zip()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		content, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(content)
	}
	if got["message.txt"] != "hello" || got["logs/oct-run.log"] != "line\n" {
		t.Fatalf("zip = %v", got)
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(got["manifest.json"]), &manifest); err != nil || manifest["system"] == nil {
		t.Fatalf("manifest %q: %v", got["manifest.json"], err)
	}
	path, err := Save(filepath.Join(t.TempDir(), "fb"), data, time.Date(2026, 12, 12, 9, 8, 7, 0, time.UTC))
	if err != nil || filepath.Base(path) != "oct-feedback-20261212-090807.zip" {
		t.Fatalf("save %q: %v", path, err)
	}
}

func TestEndpointResolution(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	got, err := Endpoint("https://oct.example/v1/events", env(nil))
	if err != nil || got != "https://oct.example/v1/feedback" {
		t.Fatalf("derived %q %v", got, err)
	}
	got, err = Endpoint("", env(map[string]string{EndpointEnv: "http://127.0.0.1:8843/v1/feedback/"}))
	if err != nil || got != "http://127.0.0.1:8843/v1/feedback" {
		t.Fatalf("override %q %v", got, err)
	}
	if _, err := Endpoint("", env(nil)); err != ErrNoEndpoint {
		t.Fatalf("unconfigured: %v", err)
	}
	for _, bad := range []string{"http://example.com/v1/feedback", "https://u:p@x/v1/feedback", "https://x/v1/feedback?q=1", "ftp://x"} {
		if _, err := Endpoint("https://oct.example/v1/events", env(map[string]string{EndpointEnv: bad})); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestValidateMessage(t *testing.T) {
	if ValidateMessage("ok") != nil || ValidateMessage(strings.Repeat("a", MaxMessageBytes)) != nil {
		t.Fatal("valid message rejected")
	}
	for _, bad := range []string{"", " \n", strings.Repeat("a", MaxMessageBytes+1), "\xff"} {
		if ValidateMessage(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSubmitServerUploadsReport(t *testing.T) {
	var gotMessage string
	var gotZip []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/feedback/report" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(p)
			switch p.FormName() {
			case "message":
				gotMessage = string(data)
			case "logs":
				gotZip = data
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	res, err := SubmitServer(context.Background(), srv.Client(), srv.URL+"/v1/feedback", "msg", []byte("PK\x03\x04zip"))
	if err != nil || !res.LogsAccepted || gotMessage != "msg" || string(gotZip) != "PK\x03\x04zip" {
		t.Fatalf("res=%+v err=%v msg=%q zip=%q", res, err, gotMessage, gotZip)
	}
}

func TestSubmitServerFallsBackToMessageOnOldServer(t *testing.T) {
	var paths []string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != "/v1/feedback" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	res, err := SubmitServer(context.Background(), srv.Client(), srv.URL+"/v1/feedback", "msg", []byte("zip"))
	if err != nil || res.LogsAccepted || body["message"] != "msg" || len(paths) != 2 {
		t.Fatalf("res=%+v err=%v body=%v paths=%v", res, err, body, paths)
	}
}

func TestSubmitServerReportsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	if _, err := SubmitServer(context.Background(), srv.Client(), srv.URL+"/v1/feedback", "msg", []byte("zip")); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("err = %v", err)
	}
	if _, err := SubmitServer(context.Background(), srv.Client(), srv.URL, "msg", make([]byte, MaxBundleBytes+1)); err == nil {
		t.Fatal("oversized bundle accepted")
	}
}

func TestIssueTitleAndBody(t *testing.T) {
	if got := IssueTitle("  first line\nsecond"); got != "[feedback] first line" {
		t.Fatalf("title %q", got)
	}
	if got := IssueTitle(strings.Repeat("가", 100)); !strings.HasSuffix(got, "…") {
		t.Fatalf("long title %q", got)
	}
	b := &Bundle{
		Message: "it broke",
		System:  System{Version: "1.0", OS: "windows", Arch: "amd64", GoVersion: "go1.26"},
		Logs: []LogFile{
			{Name: "oct-run.log", Content: strings.Repeat("run line\n", 20000) + "LAST RUN\n"},
			{Name: "agent-update.log", Content: "```fence```\nLAST UPDATE\n"},
		},
	}
	body := IssueBody(b, 20000, filepath.Join(string(filepath.Separator)+"Users", "alice", ".oct", "feedback", "x.zip"))
	if len(body) > 20000 {
		t.Fatalf("body %d bytes", len(body))
	}
	for _, want := range []string{"it broke", "windows/amd64", "LAST RUN", "LAST UPDATE", "<details><summary>oct-run.log", "x.zip"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if strings.Contains(body, "alice") || strings.Contains(body, "```fence") {
		t.Fatalf("body leaked home or fence:\n%s", body[:500])
	}
	u := NewIssueURL(Repo, "t", strings.Repeat("x", 20000))
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host != "github.com" || len(parsed.Query().Get("body")) > issueURLBodyLimit {
		t.Fatalf("url %v %v", parsed, err)
	}
}
