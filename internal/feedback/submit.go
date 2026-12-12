package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	// EndpointEnv overrides the feedback endpoint (…/v1/feedback); the same
	// variable the macOS menubar helper honours.
	EndpointEnv = "OCT_FEEDBACK_ENDPOINT"
	// Repo receives GitHub issue feedback.
	Repo = "suho-han/one-click-ai-tools"
	// reportSuffix is appended to the feedback endpoint for log uploads.
	reportSuffix = "/report"
	// issueBodyLimit stays under GitHub's 65,536-character issue body cap.
	issueBodyLimit = 60000
	// issueURLBodyLimit keeps a prefilled new-issue URL within browser and
	// GitHub request-line limits.
	issueURLBodyLimit = 6000
)

// ErrNoEndpoint means this build has no feedback server configured.
var ErrNoEndpoint = errors.New("feedback server is not configured in this build (set " + EndpointEnv + " or use --to github)")

// Endpoint resolves the feedback endpoint. An explicit override wins and is
// never replaced by the release server when invalid; otherwise the endpoint
// is derived from the stamped analytics endpoint ending in /v1/events.
func Endpoint(analyticsEndpoint string, getenv func(string) string) (string, error) {
	if override, ok := lookup(getenv, EndpointEnv); ok {
		if !validEndpoint(override) {
			return "", fmt.Errorf("%s is not a valid https endpoint", EndpointEnv)
		}
		return strings.TrimRight(override, "/"), nil
	}
	if !validEndpoint(analyticsEndpoint) || !strings.HasSuffix(analyticsEndpoint, "/v1/events") {
		return "", ErrNoEndpoint
	}
	return strings.TrimSuffix(analyticsEndpoint, "/v1/events") + "/v1/feedback", nil
}

func lookup(getenv func(string) string, key string) (string, bool) {
	if getenv == nil {
		return "", false
	}
	v := strings.TrimSpace(getenv(key))
	return v, v != ""
}

func validEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return true
	case "http":
		ip := net.ParseIP(u.Hostname())
		return ip != nil && ip.IsLoopback()
	}
	return false
}

// ValidateMessage enforces the server's message rules locally.
func ValidateMessage(message string) error {
	if strings.TrimSpace(message) == "" {
		return errors.New("feedback message is empty")
	}
	if !utf8.ValidString(message) {
		return errors.New("feedback message is not valid UTF-8")
	}
	if len(message) > MaxMessageBytes {
		return fmt.Errorf("feedback message is %d bytes; the limit is %d", len(message), MaxMessageBytes)
	}
	return nil
}

// ServerResult reports what the server stored.
type ServerResult struct {
	// LogsAccepted is false when only the message was delivered, either
	// because no bundle was given or the server predates log uploads.
	LogsAccepted bool
}

// SubmitServer posts the message, and the zip when given, to the server.
// A server without the log-upload route receives the message alone.
func SubmitServer(ctx context.Context, client *http.Client, endpoint, message string, zipData []byte) (ServerResult, error) {
	if err := ValidateMessage(message); err != nil {
		return ServerResult{}, err
	}
	if client == nil {
		client = http.DefaultClient
	}
	if len(zipData) > 0 {
		if len(zipData) > MaxBundleBytes {
			return ServerResult{}, fmt.Errorf("log bundle is %d bytes; the server limit is %d", len(zipData), MaxBundleBytes)
		}
		status, err := postReport(ctx, client, endpoint+reportSuffix, message, zipData)
		if err != nil {
			return ServerResult{}, err
		}
		switch {
		case status == http.StatusAccepted || status == http.StatusOK || status == http.StatusCreated:
			return ServerResult{LogsAccepted: true}, nil
		case status != http.StatusNotFound && status != http.StatusMethodNotAllowed:
			return ServerResult{}, statusError(status)
		}
	}
	body, _ := json.Marshal(map[string]string{"message": message})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ServerResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	status, err := do(client, req)
	if err != nil {
		return ServerResult{}, err
	}
	if status != http.StatusAccepted && status != http.StatusOK && status != http.StatusCreated {
		return ServerResult{}, statusError(status)
	}
	return ServerResult{}, nil
}

func postReport(ctx context.Context, client *http.Client, target, message string, zipData []byte) (int, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("message", message); err != nil {
		return 0, err
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="logs"; filename="oct-feedback.zip"`)
	h.Set("Content-Type", "application/zip")
	part, err := mw.CreatePart(h)
	if err != nil {
		return 0, err
	}
	if _, err := part.Write(zipData); err != nil {
		return 0, err
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, &buf)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return do(client, req)
}

func do(client *http.Client, req *http.Request) (int, error) {
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("send feedback: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

func statusError(status int) error {
	switch status {
	case http.StatusTooManyRequests:
		return errors.New("feedback server is rate limited; try again in a minute")
	case http.StatusRequestEntityTooLarge:
		return errors.New("feedback server rejected the bundle as too large; retry with --no-logs")
	}
	return fmt.Errorf("feedback server returned HTTP %d", status)
}

// IssueTitle derives a short issue title from the message's first line.
func IssueTitle(message string) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(message), "\n", 2)[0])
	const max = 70
	if utf8.RuneCountInString(line) > max {
		r := []rune(line)
		line = strings.TrimSpace(string(r[:max])) + "…"
	}
	return "[feedback] " + line
}

// IssueBody renders the message, the system summary and, within limit
// bytes, the newest lines of each log in collapsed blocks.
func IssueBody(b *Bundle, limit int, zipPath string) string {
	if limit <= 0 {
		limit = issueBodyLimit
	}
	var head strings.Builder
	head.WriteString(strings.TrimSpace(b.Message))
	head.WriteString("\n\n### Environment\n")
	head.WriteString(b.System.Summary())
	head.WriteString("\n\n_Submitted with `oct feedback`._")
	if zipPath != "" {
		head.WriteString(" The full log bundle was saved locally as `" + displayPath(zipPath) + "`; attach it here if it helps.")
	}
	head.WriteString("\n")
	out := head.String()
	if len(b.Logs) == 0 {
		return truncateUTF8(out, limit)
	}
	const blockOverhead = 120
	remaining := limit - len(out) - len("\n### Logs (redacted, newest lines)\n")
	if remaining <= blockOverhead {
		return truncateUTF8(out, limit)
	}
	per := remaining/len(b.Logs) - blockOverhead
	var logs strings.Builder
	logs.WriteString("\n### Logs (redacted, newest lines)\n")
	for _, l := range b.Logs {
		if per <= 0 {
			break
		}
		content := tailUTF8(strings.TrimRight(l.Content, "\n"), per)
		content = strings.ReplaceAll(content, "```", "``​`")
		fmt.Fprintf(&logs, "\n<details><summary>%s</summary>\n\n```text\n%s\n```\n</details>\n", l.Name, content)
	}
	return truncateUTF8(out+logs.String(), limit)
}

// NewIssueURL builds a prefilled GitHub new-issue URL. The body is trimmed
// to keep the URL usable; logs belong in the attached zip instead.
func NewIssueURL(repo, title, body string) string {
	body = truncateUTF8(body, issueURLBodyLimit)
	q := url.Values{}
	q.Set("title", title)
	q.Set("body", body)
	return "https://github.com/" + repo + "/issues/new?" + q.Encode()
}

// displayPath hides the user's home directory in paths shown publicly.
func displayPath(path string) string {
	return NewRedactor("").Redact(path)
}

func tailUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[len(s)-max:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 && i+1 < len(s) {
		s = s[i+1:]
	}
	return "…\n" + s
}

func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
