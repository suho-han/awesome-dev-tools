package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/feedback"
	"github.com/suho-han/one-click-ai-tools/internal/telemetry"
)

const (
	feedbackToServer = "server"
	feedbackToGitHub = "github"
	feedbackToFile   = "file"
)

// Seams for tests; production values talk to the real system.
var (
	feedbackInteractive = isTerminalPrompt
	feedbackHTTPClient  = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	feedbackLookPath    = exec.LookPath
	feedbackRunGH       = runGHCommand
	feedbackOpenBrowser = openBrowser
	feedbackOSVersion   = detectOSVersion
	feedbackNow         = time.Now
)

var feedbackCmd = &cobra.Command{
	Use:     "feedback [message]",
	GroupID: "help",
	Short:   "💬 Send feedback with compressed, redacted oct logs",
	Long: `Send feedback to the oct maintainers, optionally with recent oct logs.

The logs in ~/.oct/logs (run history, scheduled agent-update/session-refresh
output and the macOS menubar log) are trimmed to their newest lines, redacted
(home paths, user names, e-mail addresses, API keys and tokens) and compressed
into a zip saved under ~/.oct/feedback. You can review that file before
anything is sent.

Destinations:
  server  the oct feedback server (private; message + zip upload)
  github  a public GitHub issue (via the gh CLI when signed in, otherwise a
          prefilled issue page in your browser to attach the zip to)
  file    only save the zip locally`,
	Example: `  oct feedback
  oct feedback "agent-update fails on npm" --to server
  oct feedback -m "usage shows 0% for codex" --to github
  oct feedback --to file              # just build the zip
  oct feedback --no-logs -m "Love it" -y`,
	RunE: runFeedback,
}

func init() {
	addFeedbackFlags(feedbackCmd)
	rootCmd.AddCommand(feedbackCmd)
}

func addFeedbackFlags(c *cobra.Command) {
	c.Flags().StringP("message", "m", "", "feedback message (also accepted as arguments or piped on stdin)")
	c.Flags().String("to", "", "destination: server, github or file (asks when interactive; default server)")
	c.Flags().Bool("no-logs", false, "send the message without logs")
	c.Flags().BoolP("yes", "y", false, "send without the confirmation prompt")
}

func runFeedback(cmd *cobra.Command, args []string) error {
	out := cmd.OutOrStdout()
	interactive := feedbackInteractive(cmd.InOrStdin(), out)
	reader := bufio.NewReader(cmd.InOrStdin())
	flagMessage, _ := cmd.Flags().GetString("message")
	to, _ := cmd.Flags().GetString("to")
	noLogs, _ := cmd.Flags().GetBool("no-logs")
	yes, _ := cmd.Flags().GetBool("yes")

	to = strings.ToLower(strings.TrimSpace(to))
	switch to {
	case "", feedbackToServer, feedbackToGitHub, feedbackToFile:
	default:
		return &usageError{msg: fmt.Sprintf("invalid --to %q (use server, github or file)", to)}
	}

	message := strings.TrimSpace(strings.Join(append([]string{flagMessage}, args...), " "))
	if message == "" && to != feedbackToFile {
		var err error
		message, err = readFeedbackMessage(reader, out, interactive)
		if err != nil {
			return err
		}
	}
	if to != feedbackToFile {
		if err := feedback.ValidateMessage(message); err != nil {
			return &usageError{msg: err.Error()}
		}
	}

	if to == "" {
		if interactive {
			choice, err := promptFeedbackDestination(reader, out)
			if err != nil {
				return err
			}
			to = choice
		} else {
			to = feedbackToServer
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	now := feedbackNow()
	bundle, err := feedback.Collect(feedback.CollectOptions{
		Home:      home,
		Version:   rootCmd.Version,
		OSVersion: feedbackOSVersion(),
		SkipLogs:  noLogs,
		Now:       now,
	})
	if err != nil {
		return err
	}
	bundle.Message = message

	var zipPath string
	var zipData []byte
	if !noLogs || to == feedbackToFile {
		zipData, err = bundle.Zip()
		if err != nil {
			return fmt.Errorf("compress logs: %w", err)
		}
		zipPath, err = feedback.Save(filepath.Join(home, ".oct", "feedback"), zipData, now)
		if err != nil {
			return fmt.Errorf("save log bundle: %w", err)
		}
	}

	printFeedbackSummary(out, bundle, to, zipPath, len(zipData))
	if to == feedbackToFile {
		fmt.Fprintf(out, "\n✓ Saved %s\n", zipPath)
		return nil
	}
	if !yes {
		if !interactive {
			return &usageError{msg: "non-interactive shell: review the summary above and rerun with --yes to send"}
		}
		ok, err := feedbackConfirm(reader, out, "Send this feedback? [y/N]: ")
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(out, "Cancelled; nothing was sent.")
			if zipPath != "" {
				fmt.Fprintf(out, "The bundle stays at %s\n", zipPath)
			}
			return nil
		}
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	switch to {
	case feedbackToServer:
		return sendFeedbackToServer(ctx, out, message, zipData, zipPath)
	default:
		return sendFeedbackToGitHub(ctx, out, bundle, zipPath)
	}
}

func readFeedbackMessage(reader *bufio.Reader, out io.Writer, interactive bool) (string, error) {
	if !interactive {
		data, err := io.ReadAll(io.LimitReader(reader, feedback.MaxMessageBytes+1))
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(data)), nil
	}
	fmt.Fprintln(out, "Describe the problem or idea. Finish with an empty line.")
	fmt.Fprintln(out, "Do not include passwords, API keys or other personal information.")
	var lines []string
	for {
		fmt.Fprint(out, "> ")
		line, err := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if line == "" && (err != nil || len(lines) > 0) {
			break
		}
		if line != "" || len(lines) > 0 {
			lines = append(lines, line)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", err
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}

func promptFeedbackDestination(reader *bufio.Reader, out io.Writer) (string, error) {
	fmt.Fprintln(out, "\nWhere should it go?")
	fmt.Fprintln(out, "  1) oct feedback server (private)")
	fmt.Fprintln(out, "  2) GitHub issue (public)")
	fmt.Fprintln(out, "  3) Save the zip only")
	for {
		fmt.Fprint(out, "Choose [1]: ")
		answer, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "", "1", feedbackToServer:
			return feedbackToServer, nil
		case "2", feedbackToGitHub:
			return feedbackToGitHub, nil
		case "3", feedbackToFile:
			return feedbackToFile, nil
		}
		if errors.Is(err, io.EOF) {
			return "", errors.New("no destination chosen")
		}
	}
}

func feedbackConfirm(reader *bufio.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprint(out, question)
	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}

func printFeedbackSummary(out io.Writer, b *feedback.Bundle, to, zipPath string, zipSize int) {
	fmt.Fprintln(out, "\nFeedback summary")
	switch to {
	case feedbackToServer:
		fmt.Fprintln(out, "  Destination: oct feedback server (private, kept 90 days)")
	case feedbackToGitHub:
		fmt.Fprintf(out, "  Destination: GitHub issue on %s (PUBLIC)\n", feedback.Repo)
	case feedbackToFile:
		fmt.Fprintln(out, "  Destination: local file only")
	}
	if b.Message != "" {
		fmt.Fprintf(out, "  Message:     %d bytes\n", len(b.Message))
	}
	fmt.Fprintf(out, "  System:      oct %s, %s/%s", b.System.Version, b.System.OS, b.System.Arch)
	if b.System.OSVersion != "" {
		fmt.Fprintf(out, " (%s)", b.System.OSVersion)
	}
	fmt.Fprintln(out)
	if zipPath == "" {
		fmt.Fprintln(out, "  Logs:        not included")
		return
	}
	if len(b.Logs) == 0 {
		fmt.Fprintln(out, "  Logs:        none found in ~/.oct/logs")
	} else {
		fmt.Fprintln(out, "  Logs (redacted):")
		for _, l := range b.Logs {
			note := ""
			if l.Truncated {
				note = ", newest part only"
			}
			fmt.Fprintf(out, "    - %s (%s%s)\n", l.Name, humanBytes(l.Bytes), note)
		}
	}
	fmt.Fprintf(out, "  Bundle:      %s (%s)\n", zipPath, humanBytes(zipSize))
	if to == feedbackToGitHub {
		fmt.Fprintln(out, "  Note: GitHub issues are public. Review the bundle before posting.")
	}
}

func humanBytes(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func sendFeedbackToServer(ctx context.Context, out io.Writer, message string, zipData []byte, zipPath string) error {
	endpoint, err := feedback.Endpoint(telemetry.Endpoint, os.Getenv)
	if err != nil {
		if errors.Is(err, feedback.ErrNoEndpoint) && zipPath != "" {
			fmt.Fprintf(out, "The bundle stays at %s\n", zipPath)
		}
		return err
	}
	result, err := feedback.SubmitServer(ctx, feedbackHTTPClient, endpoint, message, zipData)
	if err != nil {
		if zipPath != "" {
			fmt.Fprintf(out, "The bundle stays at %s\n", zipPath)
		}
		return err
	}
	switch {
	case result.LogsAccepted:
		fmt.Fprintln(out, "\n✓ Feedback and logs sent. Thank you!")
	case len(zipData) > 0:
		fmt.Fprintln(out, "\n✓ Feedback sent, but this server does not accept log uploads yet.")
		fmt.Fprintf(out, "  The bundle stays at %s — attach it to a GitHub issue with `oct feedback --to github` if needed.\n", zipPath)
	default:
		fmt.Fprintln(out, "\n✓ Feedback sent. Thank you!")
	}
	return nil
}

func sendFeedbackToGitHub(ctx context.Context, out io.Writer, b *feedback.Bundle, zipPath string) error {
	title := feedback.IssueTitle(b.Message)
	if _, err := feedbackLookPath("gh"); err == nil {
		body := feedback.IssueBody(b, 0, zipPath)
		issueURL, err := feedbackRunGH(ctx, title, body)
		if err == nil {
			fmt.Fprintf(out, "\n✓ Created %s\n", issueURL)
			if zipPath != "" {
				fmt.Fprintf(out, "  Redacted log excerpts are in the issue; the full bundle is %s (drag it into a comment if asked).\n", zipPath)
			}
			return nil
		}
		fmt.Fprintf(out, "gh could not create the issue (%v); opening the browser instead.\n", err)
	}
	// Without gh, logs cannot be uploaded by the API: prefill the text and
	// let the user drag the zip into the page.
	lite := *b
	lite.Logs = nil
	issueURL := feedback.NewIssueURL(feedback.Repo, title, feedback.IssueBody(&lite, 0, zipPath))
	if err := feedbackOpenBrowser(issueURL); err != nil {
		fmt.Fprintf(out, "\nOpen this URL to file the issue:\n%s\n", issueURL)
	} else {
		fmt.Fprintln(out, "\n✓ Opened a prefilled GitHub issue in your browser.")
	}
	if zipPath != "" {
		fmt.Fprintf(out, "  Drag %s into the issue to attach the logs, then submit.\n", zipPath)
	}
	return nil
}

func runGHCommand(ctx context.Context, title, body string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "gh", "auth", "status").Run(); err != nil {
		return "", errors.New("gh is not signed in (run `gh auth login`)")
	}
	c := exec.CommandContext(ctx, "gh", "issue", "create", "--repo", feedback.Repo, "--title", title, "--body-file", "-")
	c.Stdin = strings.NewReader(body)
	var stderr strings.Builder
	c.Stderr = &stderr
	output, err := c.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("%w: %s", err, msg)
		}
		return "", err
	}
	lines := strings.Fields(strings.TrimSpace(string(output)))
	if len(lines) == 0 {
		return "", errors.New("gh returned no issue URL")
	}
	return lines[len(lines)-1], nil
}

func openBrowser(target string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", target)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		c = exec.Command("xdg-open", target)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// detectOSVersion is best-effort and never blocks for long.
func detectOSVersion() string {
	switch runtime.GOOS {
	case "linux":
		data, err := os.ReadFile("/etc/os-release")
		if err != nil {
			return ""
		}
		for _, line := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				return strings.Trim(strings.TrimSpace(v), `"`)
			}
		}
		return ""
	case "darwin":
		return commandOutput("sw_vers", "-productVersion")
	case "windows":
		return commandOutput("cmd", "/c", "ver")
	}
	return ""
}

func commandOutput(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
