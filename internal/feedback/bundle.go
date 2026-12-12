// Package feedback builds a redacted, compressed bundle of local oct logs and
// submits it, with a user-written message, to the oct feedback server or a
// GitHub issue. Nothing is collected or sent unless the user runs
// `oct feedback`.
package feedback

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	// MaxMessageBytes matches the server's message limit.
	MaxMessageBytes = 4000
	// perFileTailBytes keeps only the newest part of each log file.
	perFileTailBytes = 256 * 1024
	// maxTotalLogBytes bounds the uncompressed log content in one bundle.
	maxTotalLogBytes = 1536 * 1024
	// MaxBundleBytes is the largest zip the server accepts.
	MaxBundleBytes = 1 << 20
)

// LogFile is one log captured into the bundle, already redacted.
type LogFile struct {
	Name      string `json:"name"`
	Bytes     int    `json:"bytes"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"-"`
}

// Bundle is the material a feedback submission carries.
type Bundle struct {
	Message string    `json:"-"`
	System  System    `json:"system"`
	Logs    []LogFile `json:"logs"`
	Created string    `json:"created"`
}

// System is the non-identifying environment summary attached to feedback.
type System struct {
	Version   string `json:"version"`
	OS        string `json:"os"`
	OSVersion string `json:"os_version,omitempty"`
	Arch      string `json:"arch"`
	GoVersion string `json:"go_version"`
}

// CollectOptions controls what Collect reads.
type CollectOptions struct {
	Home      string
	Version   string
	OSVersion string
	// LogDir defaults to ~/.oct/logs.
	LogDir string
	// SkipLogs collects only the system summary.
	SkipLogs bool
	Now      time.Time
}

// Collect reads and redacts the newest part of every oct log file.
func Collect(opts CollectOptions) (*Bundle, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	b := &Bundle{
		System: System{
			Version:   opts.Version,
			OS:        runtime.GOOS,
			OSVersion: opts.OSVersion,
			Arch:      runtime.GOARCH,
			GoVersion: runtime.Version(),
		},
		Created: now.UTC().Format(time.RFC3339),
		Logs:    []LogFile{},
	}
	if opts.SkipLogs {
		return b, nil
	}
	dir := opts.LogDir
	if dir == "" {
		dir = filepath.Join(opts.Home, ".oct", "logs")
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return b, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read log directory: %w", err)
	}
	type candidate struct {
		name string
		mod  time.Time
	}
	var files []candidate
	for _, e := range entries {
		if !e.Type().IsRegular() || !isLogName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, candidate{e.Name(), info.ModTime()})
	}
	// Newest first, so the total budget favours recent activity.
	sort.Slice(files, func(i, j int) bool {
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.After(files[j].mod)
		}
		return files[i].name < files[j].name
	})
	redactor := NewRedactor(opts.Home)
	budget := maxTotalLogBytes
	for _, f := range files {
		if budget <= 0 {
			break
		}
		limit := perFileTailBytes
		if limit > budget {
			limit = budget
		}
		content, truncated, err := readTail(filepath.Join(dir, f.name), limit)
		if err != nil {
			continue
		}
		content = redactor.Redact(content)
		budget -= len(content)
		b.Logs = append(b.Logs, LogFile{Name: f.name, Bytes: len(content), Truncated: truncated, Content: content})
	}
	return b, nil
}

func isLogName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".log") || strings.HasSuffix(lower, ".log.1") || strings.HasSuffix(lower, ".txt")
}

// readTail returns at most limit bytes from the end of path, starting at a
// line boundary when the file was cut.
func readTail(path string, limit int) (string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	size := info.Size()
	truncated := size > int64(limit)
	if truncated {
		if _, err := f.Seek(size-int64(limit), io.SeekStart); err != nil {
			return "", false, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)))
	if err != nil {
		return "", false, err
	}
	if truncated {
		if i := bytes.IndexByte(data, '\n'); i >= 0 && i+1 < len(data) {
			data = data[i+1:]
		}
	}
	return strings.ToValidUTF8(string(data), "�"), truncated, nil
}

// Zip encodes the bundle: message.txt, system.json, manifest and logs/.
func (b *Bundle) Zip() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := add("message.txt", []byte(b.Message)); err != nil {
		return nil, err
	}
	manifest, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := add("manifest.json", manifest); err != nil {
		return nil, err
	}
	for _, l := range b.Logs {
		if err := add("logs/"+l.Name, []byte(l.Content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save writes the zip to dir (created 0700) and returns its path.
func Save(dir string, data []byte, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "oct-feedback-"+now.Format("20060102-150405")+".zip")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// Summary renders System as short Markdown-friendly lines.
func (s System) Summary() string {
	osLine := s.OS + "/" + s.Arch
	if s.OSVersion != "" {
		osLine += " (" + s.OSVersion + ")"
	}
	return fmt.Sprintf("- oct: %s\n- OS: %s\n- Go: %s", s.Version, osLine, s.GoVersion)
}
