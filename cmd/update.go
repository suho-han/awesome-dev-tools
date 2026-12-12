package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/update"
)

const selfUpdateRepo = "suho-han/one-click-ai-tools"

type selfUpdateOptions struct {
	yes       bool
	check     bool
	json      bool
	noRestart bool
}

type githubLatestRelease struct {
	TagName    string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}

type releaseAsset struct {
	Name string
	URL  string
}

// selfUpdateHTTPClient is the client for GitHub release downloads. Timeout is
// zero because archive bodies are large; per-call deadlines are applied in
// release lookups / installReleaseAsset / verifyReleaseAssetChecksum
// and connection phases are bounded by the transport below.
var (
	selfUpdateCommandContext = exec.CommandContext
	selfUpdateAPIBaseURL     = "https://api.github.com"
	checksumBaseURL          = "https://github.com"
	selfUpdateHTTPClient     = &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
		},
	}
)

var selfUpdateOpts selfUpdateOptions

var updateCmd = &cobra.Command{
	Use:     "update",
	GroupID: "maintenance",
	Short:   "⬆️ Update oct package",
	Long:    `Update oct (one-click-tools) itself to the latest GitHub Release version.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSelfUpdate(cmd, selfUpdateOpts)
	},
}

func runSelfUpdate(cmd *cobra.Command, opts selfUpdateOptions) error {
	if opts.json && !opts.check {
		return errors.New("--json requires --check")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	betaTrack := selfUpdateBetaTrack(rootCmd.Version, executable)
	if runtime.GOOS == "darwin" && !betaTrack && !opts.check && installedViaBrew() {
		// Match the tarball path's ask-before-installing behavior: a plain
		// `oct update` must not launch a long brew upgrade unannounced.
		// Non-interactive callers (menubar, scripts) pass --yes explicitly.
		if !opts.yes {
			ok, err := confirmBrewUpgrade(cmd)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(cmd.OutOrStdout(), "oct update skipped. Run `brew upgrade one-click-tools` when ready.")
				return nil
			}
		}
		// A stuck brew upgrade would otherwise hang `oct update` forever.
		brewCtx, cancelBrew := context.WithTimeout(cmd.Context(), 10*time.Minute)
		defer cancelBrew()
		brew := selfUpdateCommandContext(brewCtx, "brew", "upgrade", "one-click-tools")
		brew.Stdout = cmd.OutOrStdout()
		brew.Stderr = cmd.ErrOrStderr()
		if err := brew.Run(); err != nil {
			return err
		}
		maybeRestartMenubarAfterUpdate(cmd, opts)
		return nil
	}

	current := normalizeReleaseTag(rootCmd.Version)
	var latest string
	if betaTrack {
		latest, err = fetchLatestPrereleaseTag(cmd.Context(), selfUpdateRepo, current)
	} else {
		latest, err = fetchLatestReleaseTag(cmd.Context(), selfUpdateRepo)
	}
	if err != nil {
		return err
	}

	cmp := compareReleaseVersions(current, latest)
	if opts.json {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
			Available bool   `json:"available"`
			Latest    string `json:"latest"`
		}{cmp < 0, latest})
	}
	if cmp >= 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "oct is up to date (%s).\n", current)
		return nil
	}

	fmt.Fprintf(cmd.OutOrStdout(), "oct update available: %s -> %s\n", current, latest)
	if opts.check {
		fmt.Fprintf(cmd.OutOrStdout(), "Run `%s update --yes` to install it non-interactively.\n", selfUpdateCommandName(executable))
		return nil
	}

	if !opts.yes {
		ok, err := confirmSelfUpdate(cmd, current, latest)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(cmd.OutOrStdout(), "oct update skipped.")
			return nil
		}
	}

	asset, err := releaseAssetFor(runtime.GOOS, runtime.GOARCH, latest)
	if err != nil {
		return err
	}
	if err := installReleaseAsset(cmd.Context(), selfUpdateRepo, asset); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "oct updated successfully to %s.\n", latest)
	maybeRestartMenubarAfterUpdate(cmd, opts)
	return nil
}

// maybeRestartMenubarAfterUpdate restarts the running menubar so it picks up
// the new build. Failures only warn; they never fail the update.
func maybeRestartMenubarAfterUpdate(cmd *cobra.Command, opts selfUpdateOptions) {
	if opts.noRestart || os.Getenv("OCT_UPDATE_NO_MENUBAR_RESTART") == "1" {
		return
	}
	// The menubar helper runs `oct update --yes` itself and then offers its
	// own Restart/Later dialog; restarting under it would kill the app that
	// is still waiting for this command's output. Its OCT_TELEMETRY_SOURCE
	// marker is inherited by the child, which is how we tell the two apart.
	if os.Getenv("OCT_TELEMETRY_SOURCE") == "menubar" {
		return
	}
	restarted, err := restartMenubarAfterUpdateCmd(cmd.OutOrStdout())
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: menubar restart failed: %v\n", err)
		return
	}
	if restarted {
		fmt.Fprintln(cmd.OutOrStdout(), "menubar restarted to use the new build")
	}
}

// installedViaBrew reports whether Homebrew manages this install by checking
// the Cellar formula directory directly; spawning `brew list` costs a full
// Ruby startup (often 0.5-2s) on every `oct update`.
func installedViaBrew() bool {
	if _, err := exec.LookPath("brew"); err != nil {
		return false
	}
	for _, dir := range brewCellarDirs() {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// brewCellarDirs lists candidate Cellar formula paths, honoring
// HOMEBREW_PREFIX before the platform defaults.
func brewCellarDirs() []string {
	if prefix := strings.TrimSpace(os.Getenv("HOMEBREW_PREFIX")); prefix != "" {
		return []string{filepath.Join(prefix, "Cellar", "one-click-tools")}
	}
	return []string{
		"/opt/homebrew/Cellar/one-click-tools",
		"/usr/local/Cellar/one-click-tools",
	}
}

func selfUpdateCommandName(executable string) string {
	if strings.TrimSuffix(strings.ToLower(filepath.Base(executable)), ".exe") == "oct-beta" {
		return "oct-beta"
	}
	return "oct"
}

func selfUpdateBetaTrack(version, executable string) bool {
	return selfUpdateCommandName(executable) == "oct-beta" || strings.Contains(strings.TrimPrefix(version, "v"), "-")
}

func fetchLatestReleaseTag(ctx context.Context, repo string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/repos/%s/releases/latest", selfUpdateAPIBaseURL, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "one-click-ai-tools")

	resp, err := selfUpdateHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub latest release lookup failed: HTTP %d", resp.StatusCode)
	}

	var release githubLatestRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}
	if strings.TrimSpace(release.TagName) == "" {
		return "", errors.New("GitHub latest release response did not include tag_name")
	}
	return normalizeReleaseTag(release.TagName), nil
}

func fetchLatestPrereleaseTag(ctx context.Context, repo, current string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/repos/%s/releases?per_page=100", selfUpdateAPIBaseURL, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "one-click-ai-tools")
	resp, err := selfUpdateHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub prerelease lookup failed: HTTP %d", resp.StatusCode)
	}
	var releases []githubLatestRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return "", err
	}
	latest := current
	for _, release := range releases {
		tag := normalizeReleaseTag(release.TagName)
		if release.Draft || !release.Prerelease || !strings.Contains(tag, "-") {
			continue
		}
		if update.VersionIsNewer(latest, tag) {
			latest = tag
		}
	}
	return latest, nil
}

func confirmSelfUpdate(cmd *cobra.Command, current, latest string) (bool, error) {
	in := cmd.InOrStdin()
	out := cmd.OutOrStdout()
	if !isTerminalPrompt(in, out) {
		fmt.Fprintln(out, "Non-interactive shell detected. Run `oct update --yes` to install it.")
		return false, nil
	}

	fmt.Fprintf(out, "Update oct from %s to %s? [y/N]: ", current, latest)
	reader := bufio.NewReader(in)
	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes", nil
}

// confirmBrewUpgrade guards the brew track's implicit upgrade: the tarball
// path asks before installing, and so should the path that shells out to
// brew. Non-interactive callers (menubar, scripts) pass --yes explicitly.
func confirmBrewUpgrade(cmd *cobra.Command) (bool, error) {
	out := cmd.OutOrStdout()
	if !isTerminalPrompt(cmd.InOrStdin(), out) {
		fmt.Fprintln(out, "Non-interactive shell detected. Run `oct update --yes` to upgrade via Homebrew.")
		return false, nil
	}

	fmt.Fprintln(out, "oct is managed by Homebrew — this runs `brew upgrade one-click-tools`.")
	fmt.Fprint(out, "Proceed? [y/N]: ")
	reader := bufio.NewReader(cmd.InOrStdin())
	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes", nil
}

func isTerminalPrompt(in io.Reader, out io.Writer) bool {
	inFile, inOK := in.(*os.File)
	outFile, outOK := out.(*os.File)
	if !inOK || !outOK {
		return false
	}
	inInfo, err := inFile.Stat()
	if err != nil {
		return false
	}
	outInfo, err := outFile.Stat()
	if err != nil {
		return false
	}
	return inInfo.Mode()&os.ModeCharDevice != 0 && outInfo.Mode()&os.ModeCharDevice != 0
}

func normalizeReleaseTag(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return "v0.0.0"
	}
	if strings.HasPrefix(version, "v") {
		return version
	}
	return "v" + version
}

func compareReleaseVersions(a, b string) int {
	if update.VersionIsNewer(a, b) {
		return -1
	}
	if update.VersionIsNewer(b, a) {
		return 1
	}
	return 0
}

func init() {
	updateCmd.Flags().BoolVarP(&selfUpdateOpts.yes, "yes", "y", false, "Install the latest release without prompting")
	updateCmd.Flags().BoolVar(&selfUpdateOpts.noRestart, "no-restart", false, "Do not restart the running menubar after updating")
	updateCmd.Flags().BoolVar(&selfUpdateOpts.check, "check", false, "Check for a newer release without installing")
	updateCmd.Flags().BoolVar(&selfUpdateOpts.json, "json", false, "Output the update check as JSON (requires --check)")
	rootCmd.AddCommand(updateCmd)
}
