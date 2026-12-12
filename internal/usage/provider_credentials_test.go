package usage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/netclient"
)

func TestTokenCredentialPrecedence(t *testing.T) {
	home := isolateCredentialHome(t)
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("PATH", t.TempDir()) // Never run the real gh CLI.
	files := map[string]string{
		".commandcode/auth.json":                `{"apiKey":"file-key"}`,
		".kimi-code/credentials/kimi-code.json": `{"access_token":"file-key"}`,
		".local/share/opencode/auth.json":       `{"zai":{"key":"file-key"}}`,
		".grok/auth.json":                       `{"https://auth.x.ai":{"key":"file-key"}}`,
	}
	for path, data := range files {
		path = filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range TokenProviders() {
		t.Run(p.Name, func(t *testing.T) {
			env := strings.Split(p.Env, " / ")[0]
			t.Setenv(env, "env-key")
			path := ProviderCredentialConfigPath(p.Name)
			viper.Set(path, "config-key")
			key, source := resolveTokenCredential(context.Background(), p.Name)
			if key != "config-key" || source != "config:"+p.Name {
				t.Fatalf("config did not win: %q", source)
			}
			status, _ := DescribeProviderCredentials(p.Name)
			if status.Sources[0].Kind != CredentialKindConfig || status.Sources[0].Location != path || !status.Sources[0].Found {
				t.Fatalf("config source missing: %+v", status)
			}
			viper.Set(path, "")
			key, source = resolveTokenCredential(context.Background(), p.Name)
			if key != "env-key" || source != "env:"+env {
				t.Fatalf("env did not win: %q", source)
			}
			t.Setenv(env, "")
			key, _ = resolveTokenCredential(context.Background(), p.Name)
			want := ""
			if p.Name == "commandcode" || p.Name == "kimi" || p.Name == "zai" || p.Name == "grok" {
				want = "file-key"
			}
			if key != want {
				t.Fatal("file fallback mismatch")
			}
		})
	}
	// Explicit account homes must never inherit the default row's config key.
	viper.Set("provider_api_keys.kimi", "config-key")
	viper.Set("provider_api_keys.grok", "config-key")
	if key, _, _ := resolveKimiTokenForHome(filepath.Join(home, ".kimi-code")); key != "file-key" {
		t.Fatal("kimi account overridden")
	}
	if key, _ := resolveGrokTokenForHome(filepath.Join(home, ".grok")); key != "file-key" {
		t.Fatal("grok account overridden")
	}
}

func TestMaskCredential(t *testing.T) {
	for _, tc := range []struct{ key, want string }{{"", "****"}, {"a", "****"}, {"12345678", "****"}, {"123456789", "****6789"}, {"long-secret-1234", "****1234"}} {
		if got := MaskCredential(tc.key); got != tc.want {
			t.Errorf("length %d: got %s", len(tc.key), got)
		}
	}
}

type credentialTransport func(*http.Request) (*http.Response, error)

func (f credentialTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCredentialNetworkProbe(t *testing.T) {
	isolateCredentialHome(t)
	t.Setenv("PATH", t.TempDir())
	viper.Reset()
	t.Cleanup(viper.Reset)
	secret := "test-secret-never-output-1234"
	viper.Set("provider_api_keys.deepseek", secret)
	history := filepath.Join(t.TempDir(), "history.jsonl")
	t.Setenv("OCT_USAGE_HISTORY", history)
	original := netclient.DefaultClient
	t.Cleanup(func() { netclient.DefaultClient = original })
	for _, tc := range []struct {
		name string
		code int
		want string
	}{{"success", 200, "ok"}, {"unauthorized", 401, "fail"}, {"timeout", 0, "fail"}} {
		t.Run(tc.name, func(t *testing.T) {
			netclient.DefaultClient = &netclient.Client{HTTPClient: &http.Client{Transport: credentialTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer "+secret {
					t.Fatal("missing auth header")
				}
				if strings.Contains(r.URL.String(), secret) {
					t.Fatal("key in URL")
				}
				if _, ok := r.Context().Deadline(); !ok {
					t.Fatal("probe lacks deadline")
				}
				if tc.code == 0 {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				body := `{"is_available":true,"balance_infos":[{"currency":"USD","total_balance":"10"}]}`
				if tc.code == 401 {
					body = secret
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})}}
			ctx := context.Background()
			if tc.code == 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 10*time.Millisecond)
				defer cancel()
			}
			result := TestTokenCredential(ctx, "deepseek")
			data, _ := json.Marshal(result)
			if result.Status != tc.want || result.Source != "config:deepseek" {
				t.Fatalf("unexpected result: %s", data)
			}
			if strings.Contains(string(data), secret) {
				t.Fatal("probe leaked secret")
			}
		})
	}
	if _, err := os.Stat(history); !os.IsNotExist(err) {
		t.Fatalf("probe wrote history: %v", err)
	}
	rows, _ := json.Marshal(ListTokenCredentials(context.Background()))
	if strings.Contains(string(rows), secret) || strings.Contains(string(rows), "test-secret") || !strings.Contains(string(rows), "****1234") {
		t.Fatal("unsafe credential summary")
	}
	result := TestTokenCredential(context.Background(), "claude")
	if result.Status != "unsupported" {
		t.Fatal("unsupported probe claimed success")
	}
}

func TestCredentialMessageRedaction(t *testing.T) {
	secret := "secret/with+special&chars-1234"
	for _, message := range []string{secret, "API error: " + secret, "secret%2Fwith%2Bspecial%26chars-1234", `secret/with+special\u0026chars-1234`} {
		got := redactCredentialMessage(message, secret)
		if strings.Contains(got, "secret") {
			t.Fatal("encoded credential leaked")
		}
	}
}

func TestRegisteredCredentialsNeverSpawnOrWrite(t *testing.T) {
	home := isolateCredentialHome(t)
	viper.Reset()
	t.Cleanup(viper.Reset)
	// Any process would be unexpected when every provider has an oct key.
	previousCommand := execCommand
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		t.Fatalf("unexpected credential subprocess: %s", name)
		return nil
	}
	t.Cleanup(func() { execCommand = previousCommand })
	for _, p := range TokenProviders() {
		viper.Set(ProviderCredentialConfigPath(p.Name), "secret-never-arg-1234")
	}
	previousClient := netclient.DefaultClient
	t.Cleanup(func() { netclient.DefaultClient = previousClient })
	netclient.DefaultClient = &netclient.Client{HTTPClient: &http.Client{Transport: credentialTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("unauthorized")), Header: make(http.Header)}, nil
	})}}
	_ = ListTokenCredentials(context.Background())
	for _, p := range TokenProviders() {
		_ = TestTokenCredential(context.Background(), p.Name)
	}
	// Direct probes must leave no history, plist, cache or other secret file.
	if err := filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			t.Errorf("probe unexpectedly wrote %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
