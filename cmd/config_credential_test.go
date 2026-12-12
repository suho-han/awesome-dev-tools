package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/netclient"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func credentialConfigForTest(t *testing.T) string {
	t.Helper()
	viperResetForTest(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	path := filepath.Join(home, ".oct", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("enabled_tools: [deepseek]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	viper.SetConfigFile(path)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	return path
}
func executeCredential(t *testing.T, input string, args ...string) (string, string, error) {
	t.Helper()
	cmd := newConfigCredentialCmd()
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	var out, errout bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errout)
	cmd.SetIn(strings.NewReader(input))
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errout.String(), err
}
func TestCredentialSetRemoveRoundTrip(t *testing.T) {
	path := credentialConfigForTest(t)
	secret := "secret-never-print-1234"
	for _, p := range usage.TokenProviders() {
		out, stderr, err := executeCredential(t, secret+"\n", "set", p.Name, "--stdin")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out+stderr, secret) {
			t.Fatal("set leaked secret")
		}
	}
	viper.Reset()
	viper.SetConfigFile(path)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	for _, p := range usage.TokenProviders() {
		if viper.GetString(usage.ProviderCredentialConfigPath(p.Name)) != secret {
			t.Fatal("round trip lost key")
		}
	}
	for _, p := range usage.TokenProviders() {
		removed, err := removeProviderCredential(p.Name)
		if err != nil || !removed {
			t.Fatalf("remove %s: %v", p.Name, err)
		}
		data, _ := os.ReadFile(path)
		persisted := viper.New()
		persisted.SetConfigFile(path)
		if err := persisted.ReadInConfig(); err != nil {
			t.Fatal(err)
		}
		if persisted.IsSet(usage.ProviderCredentialConfigPath(p.Name)) {
			t.Fatalf("key not deleted: %s", p.Name)
		}
		if p.Name == "commandcode" && !bytes.Contains(data, []byte("deepseek:")) {
			t.Fatal("removed other provider")
		}
		if len(persisted.GetStringSlice("enabled_tools")) != 1 {
			t.Fatal("removed unrelated setting")
		}
		if removed, err := removeProviderCredential(p.Name); err != nil || removed {
			t.Fatal("absent removal mismatch")
		}
		// Windows has no POSIX permission bits to assert.
		for file, want := range map[string]os.FileMode{path: 0600, filepath.Dir(path): 0700} {
			info, err := os.Stat(file)
			if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != want) {
				t.Fatalf("wrong mode: %s", file)
			}
		}
	}
	// Empty keys never modify the file; --key warns but does not echo.
	before, _ := os.ReadFile(path)
	if _, _, err := executeCredential(t, " \n", "set", "kimi", "--stdin"); err == nil {
		t.Fatal("accepted empty key")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("empty key modified config")
	}
	out, stderr, err := executeCredential(t, "", "set", "kimi", "--key", secret)
	if err != nil || !strings.Contains(stderr, "shell history") || strings.Contains(out+stderr, secret) {
		t.Fatal("unsafe --key output")
	}
	for _, args := range [][]string{{"set", "unknown", "--key", secret}, {"remove", "unknown"}, {"test", "unknown"}} {
		out, stderr, err := executeCredential(t, "", args...)
		if err == nil || exitCodeFor(err) != 2 || !strings.Contains(err.Error(), "commandcode") || strings.Contains(out+stderr+err.Error(), secret) {
			t.Fatal("invalid provider handling")
		}
	}
}
func TestCredentialListAndConfigAllowlist(t *testing.T) {
	credentialConfigForTest(t)
	secret := "private-key-never-print-9876"
	for _, p := range usage.TokenProviders() {
		if err := saveProviderCredential(p.Name, secret); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, err := executeCredential(t, "", "list", "--json")
	if err != nil || strings.Contains(out+stderr, secret) || strings.Contains(out, "private-key") || !strings.Contains(out, "****9876") {
		t.Fatal("unsafe list JSON")
	}
	var rows []usage.TokenCredentialSummary
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 8 {
		t.Fatal("invalid credential JSON")
	}
	snapshot := mustBuildConfigSnapshot(t, "config.yaml")
	data, _ := json.Marshal(snapshot)
	if bytes.Contains(data, []byte(secret)) || bytes.Contains(data, []byte("provider_api_keys")) || bytes.Contains(data, []byte("github_api_token")) {
		t.Fatal("snapshot exposes credentials")
	}
	payload, err := parseConfigUpdatePayload(`{"provider_api_keys":{"deepseek":"replaced"},"github_api_token":"replaced"}`)
	if err == nil {
		if err := applyConfigUpdate(payload); err != nil {
			t.Fatal(err)
		}
	}
	if viper.GetString("provider_api_keys.deepseek") != secret || viper.GetString("github_api_token") != secret {
		t.Fatal("update payload changed credentials")
	}
}

type configCredentialTransport func(*http.Request) (*http.Response, error)

func (f configCredentialTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func stubCredentialHTTP(t *testing.T, code int, secret string) *int {
	t.Helper()
	count := 0
	previous := netclient.DefaultClient
	t.Cleanup(func() { netclient.DefaultClient = previous })
	netclient.DefaultClient = &netclient.Client{HTTPClient: &http.Client{Transport: configCredentialTransport(func(r *http.Request) (*http.Response, error) {
		count++
		if r.Header.Get("Authorization") != "Bearer "+secret {
			t.Fatal("missing credential header")
		}
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("missing deadline")
		}
		if code == 0 {
			return nil, context.DeadlineExceeded
		}
		body := `{"is_available":true,"balance_infos":[{"currency":"USD","total_balance":"10"}]}`
		if code != 200 {
			body = secret
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	return &count
}
func TestCredentialTestCommandOutput(t *testing.T) {
	for _, tc := range []struct {
		code int
		want string
	}{{200, "ok"}, {401, "fail"}, {0, "fail"}} {
		for _, jsonMode := range []bool{false, true} {
			t.Run(tc.want+strconv.Itoa(tc.code), func(t *testing.T) {
				credentialConfigForTest(t)
				secret := "never-output-this-key-1234"
				if err := saveProviderCredential("deepseek", secret); err != nil {
					t.Fatal(err)
				}
				stubCredentialHTTP(t, tc.code, secret)
				args := []string{"test", "deepseek"}
				if jsonMode {
					args = append(args, "--json")
				}
				out, stderr, err := executeCredential(t, "", args...)
				if (err == nil) != (tc.want == "ok") {
					t.Fatalf("incorrect exit: %v", err)
				}
				errorText := ""
				if err != nil {
					errorText = err.Error()
				}
				if strings.Contains(out+stderr+errorText, secret) || !strings.Contains(out, tc.want) || !strings.Contains(out, "config:deepseek") {
					t.Fatal("unsafe/missing test output")
				}
			})
		}
	}
}
func TestInteractiveProviderCredentialFlow(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		existing    bool
		wantKey     string
		calls       int
	}{{"skip", "\n", false, "", 0}, {"keep", "n\nn\n", true, "old-key-9876", 0}, {"replace-skip", "y\n\n", true, "old-key-9876", 0}, {"set", "new-key-1234\nn\n", false, "new-key-1234", 0}, {"test", "y\nnew-key-1234\ny\n", true, "new-key-1234", 1}, {"failed-test", "new-key-1234\ny\n", false, "new-key-1234", 1}} {
		t.Run(tc.name, func(t *testing.T) {
			credentialConfigForTest(t)
			if tc.existing {
				if err := saveProviderCredential("deepseek", "old-key-9876"); err != nil {
					t.Fatal(err)
				}
			}
			code := 200
			if tc.name == "failed-test" {
				code = 401
			}
			calls := stubCredentialHTTP(t, code, "new-key-1234")
			oldReader := configPromptReader
			configPromptReader = bufio.NewReader(strings.NewReader(tc.input))
			t.Cleanup(func() { configPromptReader = oldReader })
			// Capture the actual prompt stream and make stdin nonterminal.
			oldOut, oldIn := os.Stdout, os.Stdin
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			inR, inW, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			inW.Close()
			os.Stdout = w
			os.Stdin = inR
			err = setupTokens([]string{"deepseek"})
			os.Stdout = oldOut
			os.Stdin = oldIn
			w.Close()
			inR.Close()
			out, _ := io.ReadAll(r)
			r.Close()
			if err != nil || *calls != tc.calls || viper.GetString("provider_api_keys.deepseek") != tc.wantKey {
				t.Fatalf("unexpected setup: calls=%d err=%v", *calls, err)
			}
			if bytes.Contains(out, []byte("new-key-1234")) || bytes.Contains(out, []byte("old-key-9876")) {
				t.Fatal("prompt leaked key")
			}
		})
	}
}
