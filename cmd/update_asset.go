package cmd

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
)

func releaseAssetFor(goos, goarch, tag string) (releaseAsset, error) {
	platform, ok := map[string]string{
		"darwin":  "darwin",
		"linux":   "linux",
		"windows": "windows",
	}[goos]
	if !ok {
		return releaseAsset{}, fmt.Errorf("unsupported OS for self-update: %s", goos)
	}

	arch, ok := map[string]string{
		"amd64": "amd64",
		"arm64": "arm64",
	}[goarch]
	if !ok {
		return releaseAsset{}, fmt.Errorf("unsupported architecture for self-update: %s", goarch)
	}

	ext := ".tar.gz"
	if platform == "windows" {
		ext = ".zip"
	}
	name := fmt.Sprintf("one-click-ai-tools_%s_%s%s", platform, arch, ext)
	base := fmt.Sprintf("https://github.com/%s/releases/download/%s", selfUpdateRepo, tag)
	return releaseAsset{Name: name, URL: base + "/" + name}, nil
}

// selfUpdateGOOS is a seam so tests can exercise the darwin-only helper
// install path on any host.
var selfUpdateGOOS = runtime.GOOS

// menubarHelperBinaryName is the Swift menubar helper bundled at the root of
// darwin release tarballs (see the darwin-assets job in release.yml).
const menubarHelperBinaryName = "OctMenubarApp"

// installMenubarHelperFromArchive best-effort installs the Swift menubar
// helper shipped in the same release archive as the oct binary. Unlike the
// oct replacement (fail-closed), helper failures only produce a warning:
// the legacy menubar keeps working, and archives from older releases do not
// contain a helper at all. The temp+rename copy (copyExecutableFile) leaves
// a running helper's inode intact.
func installMenubarHelperFromArchive(archivePath, extractDir, octPath string) error {
	if selfUpdateGOOS != "darwin" {
		return nil
	}
	if err := extractTarGzBinary(archivePath, extractDir, menubarHelperBinaryName); err != nil {
		return fmt.Errorf("helper not bundled in release archive: %w", err)
	}
	_, err := installMenubarHelperBundle(
		filepath.Join(extractDir, menubarHelperBinaryName),
		filepath.Dir(octPath),
		menubarHelperNameForTrack(currentMenubarTrack()),
	)
	return err
}

func installReleaseAsset(ctx context.Context, repo string, asset releaseAsset) error {
	tmpDir, err := os.MkdirTemp("", "oct-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, asset.Name)
	downloadCtx, cancelDownload := context.WithTimeout(ctx, 2*time.Minute)
	err = downloadReleaseFile(downloadCtx, asset.URL, archivePath)
	cancelDownload()
	if err != nil {
		return err
	}

	if err := verifyReleaseAssetChecksum(ctx, repo, asset, archivePath); err != nil {
		return err
	}
	if err := verifyReleaseAttestation(ctx, repo, archivePath); err != nil {
		return err
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}
	if strings.HasSuffix(asset.Name, ".zip") {
		if err := extractZipBinary(archivePath, extractDir, executableName()); err != nil {
			return err
		}
	} else {
		if err := extractTarGzBinary(archivePath, extractDir, executableName()); err != nil {
			return err
		}
	}

	binaryPath := filepath.Join(extractDir, executableName())
	targetPath, err := currentExecutablePath()
	if err != nil {
		return err
	}
	if err := replaceExecutable(binaryPath, targetPath); err != nil {
		return err
	}
	// The oct replacement above is the critical step and has already
	// succeeded; a helper install failure from here on must not fail the
	// update, so warn instead.
	if err := installMenubarHelperFromArchive(archivePath, extractDir, targetPath); err != nil {
		fmt.Fprintf(os.Stderr, "warning: menubar helper not updated: %v\n", err)
	}
	return nil
}

func downloadReleaseFile(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "one-click-ai-tools")

	resp, err := selfUpdateHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %d for %s", resp.StatusCode, url)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, resp.Body)
	// A close-time flush error would leave a truncated archive or
	// checksums.txt; surface it instead of dropping it via defer.
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// verifyReleaseAssetChecksum is fail-closed: any failure to obtain or match
// the published checksum aborts the install.
func verifyReleaseAssetChecksum(ctx context.Context, repo string, asset releaseAsset, archivePath string) error {
	checksumURL := fmt.Sprintf("%s/%s/releases/download/%s/checksums.txt", checksumBaseURL, repo, releaseTagFromAssetURL(asset.URL))
	checksumPath := archivePath + ".checksums.txt"
	checksumCtx, cancelChecksum := context.WithTimeout(ctx, 30*time.Second)
	err := downloadReleaseFile(checksumCtx, checksumURL, checksumPath)
	cancelChecksum()
	if err != nil {
		return fmt.Errorf("checksums.txt unavailable for %s: %w (refusing to install without verification)", asset.Name, err)
	}

	data, err := os.ReadFile(checksumPath)
	if err != nil {
		return fmt.Errorf("checksums.txt unreadable for %s: %w", asset.Name, err)
	}
	expected := checksumForAsset(string(data), asset.Name)
	if expected == "" {
		return fmt.Errorf("checksum entry not found for %s (refusing to install)", asset.Name)
	}

	actual, err := fileSHA256(archivePath)
	if err != nil {
		return fmt.Errorf("checksum computation failed for %s: %w", asset.Name, err)
	}
	if actual != expected {
		return fmt.Errorf("checksum mismatch for %s", asset.Name)
	}
	return nil
}

// errAttestationUnsupported marks an installed gh CLI that predates the
// `gh attestation` command; it is a skip condition, not a verification failure.
var errAttestationUnsupported = errors.New("gh CLI predates attestation support")

var (
	// Seams so tests can fake the gh lookup and the verification subprocess.
	attestationGhLookup  = func() (string, error) { return exec.LookPath("gh") }
	runAttestationVerify = func(ctx context.Context, ghPath, artifactPath, repo string) error {
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, ghPath, "attestation", "verify", artifactPath,
			"-R", repo, "--digest-alg", "sha256")
		var stderr bytes.Buffer
		cmd.Stdout = io.Discard
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.ToLower(stderr.String())
			if strings.Contains(msg, "unknown command") || strings.Contains(msg, "did you mean") {
				return errAttestationUnsupported
			}
			return err
		}
		return nil
	}
)

// verifyReleaseAttestation adds a Sigstore provenance check on top of the
// checksum: it proves the artifact was built by this repository's GitHub
// Actions, not merely that the download matches what was published (a
// checksum proves nothing when the release itself is compromised).
//
// Full verification needs the gh CLI, which is not a runtime dependency of
// oct, so a missing or too-old gh is a skip with a warning -- unless
// OCT_UPDATE_REQUIRE_ATTESTATION=1 turns the skip into an error, or
// OCT_UPDATE_SKIP_ATTESTATION=1 silences it entirely. An actual verification
// failure always aborts the install.
func verifyReleaseAttestation(ctx context.Context, repo, artifactPath string) error {
	if os.Getenv("OCT_UPDATE_SKIP_ATTESTATION") == "1" {
		fmt.Fprintln(os.Stderr, "warning: artifact attestation verification skipped (OCT_UPDATE_SKIP_ATTESTATION=1)")
		return nil
	}
	ghPath, err := attestationGhLookup()
	if err != nil {
		return skipReleaseAttestation("gh CLI not found")
	}
	if err := runAttestationVerify(ctx, ghPath, artifactPath, repo); err != nil {
		if errors.Is(err, errAttestationUnsupported) {
			return skipReleaseAttestation("installed gh CLI predates attestation support")
		}
		return fmt.Errorf("artifact attestation verification failed for %s: %w (set OCT_UPDATE_SKIP_ATTESTATION=1 to override)",
			filepath.Base(artifactPath), err)
	}
	return nil
}

func skipReleaseAttestation(reason string) error {
	if os.Getenv("OCT_UPDATE_REQUIRE_ATTESTATION") == "1" {
		return fmt.Errorf("attestation verification required (OCT_UPDATE_REQUIRE_ATTESTATION=1) but unavailable: %s", reason)
	}
	fmt.Fprintf(os.Stderr, "warning: skipping artifact attestation verification (%s); continuing with SHA-256 checksum verification only\n", reason)
	return nil
}

func checksumForAsset(checksums, assetName string) string {
	for _, line := range strings.Split(checksums, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == assetName {
			return fields[0]
		}
	}
	return ""
}

func releaseTagFromAssetURL(url string) string {
	marker := "/releases/download/"
	idx := strings.Index(url, marker)
	if idx < 0 {
		return "latest"
	}
	rest := url[idx+len(marker):]
	if slash := strings.Index(rest, "/"); slash >= 0 {
		return rest[:slash]
	}
	return rest
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func extractTarGzBinary(archivePath, destDir, binaryName string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()

	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != binaryName {
			continue
		}
		return writeExtractedBinary(filepath.Join(destDir, binaryName), tr, header.FileInfo().Mode())
	}
	return fmt.Errorf("binary %q not found in archive", binaryName)
}

func extractZipBinary(archivePath, destDir, binaryName string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()

	for _, file := range zr.File {
		if file.FileInfo().IsDir() || filepath.Base(file.Name) != binaryName {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		return writeExtractedBinary(filepath.Join(destDir, binaryName), rc, file.FileInfo().Mode())
	}
	return fmt.Errorf("binary %q not found in archive", binaryName)
}

func writeExtractedBinary(path string, src io.Reader, mode os.FileMode) error {
	// Perm() strips any setuid/setgid bits from the archive entry; masking
	// to 0o755 keeps a world-writable archive entry (0o777) from producing a
	// world-writable binary, and |0o500 keeps the owner able to execute.
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode.Perm()&0o755|0o500)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, src)
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "oct.exe"
	}
	return "oct"
}

func currentExecutablePath() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved, nil
	}
	return path, nil
}

func replaceExecutable(src, target string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	// A unique temp name instead of target+".new" so two concurrent updates
	// cannot interleave writes into the same file.
	tmp, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Perm() strips setuid/setgid from the source; masking to 0o755 avoids
	// preserving group/other write bits, and |0o500 keeps it executable.
	if err := os.Chmod(tmpName, info.Mode().Perm()&0o755|0o500); err != nil {
		return err
	}
	return swapExecutable(tmpName, target)
}

var (
	// Seams so tests can drive the Windows swap path on any host.
	replaceExecutableGOOS = runtime.GOOS
	renameFile            = os.Rename
)

// staleExecutableSuffix marks a previous oct image moved aside by
// swapExecutable; cleanupStaleExecutables deletes them on a later run.
const staleExecutableSuffix = ".old-"

// swapExecutable moves the fully written tmp into place. On Unix a rename
// over the running binary is atomic and leaves the running inode intact.
// Windows refuses to overwrite or delete a running .exe ("Access is
// denied") but does allow renaming it, so there the running image is moved
// aside first and the new one renamed into the freed path.
func swapExecutable(tmp, target string) error {
	err := renameFile(tmp, target)
	if err == nil || replaceExecutableGOOS != "windows" {
		return err
	}
	cleanupStaleExecutables(target)
	// Unique per attempt: an older aside copy may still be locked by another
	// running oct process (monitor, statusline, schedule).
	old := fmt.Sprintf("%s%s%d", target, staleExecutableSuffix, time.Now().UnixNano())
	if moveErr := renameFile(target, old); moveErr != nil {
		return fmt.Errorf("replace %s: %w (moving the running executable aside also failed: %v)", target, err, moveErr)
	}
	if err := renameFile(tmp, target); err != nil {
		if restoreErr := renameFile(old, target); restoreErr != nil {
			return fmt.Errorf("replace %s: %w (restoring the previous executable from %s also failed: %v)", target, err, old, restoreErr)
		}
		return err
	}
	// Best effort: this fails while the old image is still running and is
	// retried by cleanupStaleExecutables on the next run.
	_ = os.Remove(old)
	return nil
}

// cleanupStaleExecutables best-effort removes images left beside target by
// an earlier Windows self-update. Entries still locked by a running process
// are skipped silently.
func cleanupStaleExecutables(target string) {
	matches, err := filepath.Glob(target + staleExecutableSuffix + "*")
	if err != nil {
		return
	}
	for _, path := range matches {
		_ = os.Remove(path)
	}
}

// cleanupStaleSelfUpdateArtifacts is called once per run on Windows so a
// previous update's aside copy does not linger until the next update.
func cleanupStaleSelfUpdateArtifacts() {
	if runtime.GOOS != "windows" {
		return
	}
	if target, err := currentExecutablePath(); err == nil {
		cleanupStaleExecutables(target)
	}
}
