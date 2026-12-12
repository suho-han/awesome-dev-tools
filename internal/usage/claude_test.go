package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/netclient"
)

// mockSecurityCommand replaces the security command with a test function
func mockSecurityCommand(t *testing.T, mockOutput string) func() {
	t.Helper()
	origCommand := execCommand
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if name == "security" {
			cs := []string{"-test.run=TestSecurityHelper", "--"}
			cs = append(cs, args...)
			cmd := exec.Command(os.Args[0], cs...)
			cmd.Env = []string{"GO_WANT_SECURITY_OUTPUT=" + mockOutput}
			return cmd
		}
		return exec.Command(name, args...)
	}
	return func() { execCommand = origCommand }
}

// TestSecurityHelper is used by mockSecurityCommand
func TestSecurityHelper(t *testing.T) {
	if mockOutput := os.Getenv("GO_WANT_SECURITY_OUTPUT"); mockOutput != "" {
		fmt.Print(mockOutput)
		os.Exit(0)
	}
}

func mockClaudeUsageCommand(t *testing.T, output string, err error) func() {
	t.Helper()
	orig := claudeUsageCommandOutput
	claudeUsageCommandOutput = func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
		if timeout != 20*time.Second {
			t.Fatalf("timeout = %v, want 20s", timeout)
		}
		if name != "claude" {
			t.Fatalf("command = %q, want claude", name)
		}
		want := []string{"--print", "/usage", "--output-format", "json"}
		if len(args) != len(want) {
			t.Fatalf("args = %v, want %v", args, want)
		}
		for i := range want {
			if args[i] != want[i] {
				t.Fatalf("args = %v, want %v", args, want)
			}
		}
		return output, err
	}
	return func() { claudeUsageCommandOutput = orig }
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFetchClaudeUsageBuckets(t *testing.T) {
	oldClient := netclient.DefaultClient.HTTPClient
	oldRetries := netclient.DefaultClient.MaxRetries

	// A successful OAuth fetch now records a last-good cache; keep that
	// write out of the real user cache directory.
	tmp := t.TempDir()
	origCachePath := claudeUsageCachePath
	claudeUsageCachePath = func() string { return filepath.Join(tmp, "claude-usage.json") }
	defer func() { claudeUsageCachePath = origCachePath }()

	t.Setenv("CLAUDE_API_TOKEN", "dummy-token")
	stubClaudeResetVersion(t)

	netclient.DefaultClient.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet || req.URL.Path != "/api/oauth/usage" || req.URL.Query().Get("cedar_ember") != "1" || req.URL.Query().Get("skip_spend") != "1" {
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
			}
			if got := req.UserAgent(); got != "claude-cli/2.1.322 (external, cli)" {
				t.Fatalf("unexpected user agent: %s", got)
			}
			if got := req.Header.Get("Authorization"); got == "" || !strings.HasPrefix(got, "Bearer ") {
				t.Fatalf("missing or invalid auth header: %s", got)
			}

			body := `{
				"five_hour":{"utilization":42.5},"seven_day":{"utilization":77.7},
				"limits":[{"kind":"weekly_scoped","scope":{"model":{"display_name":"Fable"}}}],
				"cedar_ember":{"eligible":true,"grants":[
					{"label":"New model launch: one Fable reset for Max","resets_left":2,"ends_at":"2099-03-09T07:59:00Z","usable_now":false,"clears":["seven_day_overage_included"]},
					{"label":"One full limit reset (November 2026)","resets_left":1,"clears":["seven_day","seven_day_overage_included"]},
					{"label":"Launch week","resets_left":1,"clears":["five_hour","seven_day_overage_included"]},
					{"label":"Future scope format","resets_left":1,"clears":{}},
					{"label":"Expired","resets_left":1,"ends_at":"2000-01-01T00:00:00Z"},
					{"label":"Paused","resets_left":1,"paused":true},
					{"label":"Future","resets_left":1,"starts_at":"2099-03-09T07:59:00Z"}
				]}
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	netclient.DefaultClient.MaxRetries = 0
	defer func() {
		netclient.DefaultClient.HTTPClient = oldClient
		netclient.DefaultClient.MaxRetries = oldRetries
	}()

	result := FetchClaudeUsage(t.Context())

	if result.Status != "ok" {
		t.Fatalf("expected status ok, got %s (message=%s)", result.Status, result.Message)
	}
	if result.Used != "42.5" {
		t.Fatalf("expected used=42.5 from 5h bucket, got %s", result.Used)
	}
	if result.Buckets == nil {
		t.Fatalf("expected buckets map to be populated")
	}
	if got := result.Buckets["5h"]; got != "42.5" {
		t.Fatalf("expected 5h bucket 42.5, got %s", got)
	}
	if got := result.Buckets["7d"]; got != "77.7" {
		t.Fatalf("expected 7d bucket 77.7, got %s", got)
	}
	if result.ResetCredits == nil || *result.ResetCredits != 5 {
		t.Fatalf("expected five reset credits across four grants, got %+v", result.ResetCreditDetails)
	}
	if len(result.ResetCreditDetails) != 4 ||
		result.ResetCreditDetails[0] != (ResetCreditDetail{Title: "New model launch: one Fable reset for Max", Scope: "Fable · Weekly", Count: 2, ExpiresAt: "2099-03-09T07:59:00Z"}) ||
		result.ResetCreditDetails[1].Scope != "All models · Weekly" ||
		result.ResetCreditDetails[2].Scope != "All models · 5h + Fable · Weekly" ||
		result.ResetCreditDetails[3].Scope != "" {
		t.Fatalf("unexpected detail list: %+v", result.ResetCreditDetails)
	}
}

// Right after a weekly reset the API reports an active window at 0%. That is
// a real "100% left" reading and must stay a bucket; dropping it left Claude
// with no 5h/7d quota at all whenever reset credits skipped the CLI fallback.
func TestFetchClaudeUsageKeepsZeroUtilizationWindows(t *testing.T) {
	inventory := `"cedar_ember":{"eligible":true,"grants":[{"label":"Launch","resets_left":1,"clears":["five_hour","seven_day"]}]}`
	cases := []struct {
		name        string
		body        string
		wantUsed    string
		wantBuckets map[string]string
		wantResets  map[string]string
	}{
		{
			name: "weekly reset to zero",
			body: `{"five_hour":{"utilization":1.0,"resets_at":"2099-12-12T08:50:00+00:00"},"seven_day":{"utilization":0.0,"resets_at":"2099-12-18T23:00:00+00:00"},` +
				`"limits":[{"kind":"session","percent":1,"resets_at":"2099-12-12T08:50:00+00:00","scope":null},` +
				`{"kind":"weekly_scoped","percent":0,"percent_precise":12.5,"resets_at":"2099-12-18T23:00:00+00:00","scope":{"model":{"id":null,"display_name":"Fable"}}}],` + inventory + `}`,
			wantUsed:    "1.0",
			wantBuckets: map[string]string{"5h": "1.0", "7d": "0.0", "7d:Fable": "12.5"},
			wantResets:  map[string]string{"5h": "2099-12-12T08:50:00+00:00", "7d": "2099-12-18T23:00:00+00:00", "7d:Fable": "2099-12-18T23:00:00+00:00"},
		},
		{
			name:        "both windows at zero",
			body:        `{"five_hour":{"utilization":0,"resets_at":"2099-12-12T08:50:00+00:00"},"seven_day":{"utilization":0},` + inventory + `}`,
			wantUsed:    "0.0",
			wantBuckets: map[string]string{"5h": "0.0", "7d": "0.0"},
			wantResets:  map[string]string{"5h": "2099-12-12T08:50:00+00:00"},
		},
		{
			name:        "null windows stay absent",
			body:        `{"five_hour":null,"seven_day":{"utilization":null},` + inventory + `}`,
			wantUsed:    "0",
			wantBuckets: map[string]string{},
			wantResets:  map[string]string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			origCachePath := claudeUsageCachePath
			claudeUsageCachePath = func() string { return filepath.Join(tmp, "claude-usage.json") }
			t.Cleanup(func() { claudeUsageCachePath = origCachePath })
			oldClient := netclient.DefaultClient.HTTPClient
			oldRetries := netclient.DefaultClient.MaxRetries
			t.Cleanup(func() {
				netclient.DefaultClient.HTTPClient = oldClient
				netclient.DefaultClient.MaxRetries = oldRetries
			})

			t.Setenv("CLAUDE_API_TOKEN", "dummy-token-"+tc.name)
			stubClaudeResetVersion(t)
			netclient.DefaultClient.HTTPClient = &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(tc.body)),
						Header:     make(http.Header),
					}, nil
				}),
			}
			netclient.DefaultClient.MaxRetries = 0

			result := FetchClaudeUsage(t.Context())
			if result.Status != "ok" || result.Source != "oauth" {
				t.Fatalf("expected ok oauth result, got status=%s source=%s message=%s", result.Status, result.Source, result.Message)
			}
			if result.Used != tc.wantUsed {
				t.Fatalf("used = %q, want %q", result.Used, tc.wantUsed)
			}
			if !reflect.DeepEqual(result.Buckets, tc.wantBuckets) {
				t.Fatalf("buckets = %v, want %v", result.Buckets, tc.wantBuckets)
			}
			if !reflect.DeepEqual(result.BucketResets, tc.wantResets) {
				t.Fatalf("bucket resets = %v, want %v", result.BucketResets, tc.wantResets)
			}
		})
	}
}

func TestParseClaudeCLIUsageKeepsScopedWeeklySeparate(t *testing.T) {
	out := "Current session: 3% used · resets Dec 12 at 5:50pm (Asia/Seoul)\n" +
		"Current week (all models): 20% used · resets Dec 19 at 8am (Asia/Seoul)\n" +
		"Current week (Fable): 7.5% used · resets Dec 19 at 8am (Asia/Seoul)\n"
	got := map[string]float64{}
	for _, window := range parseClaudeCLIUsage(out) {
		got[window.Bucket] = window.Used
	}
	want := map[string]float64{"5h": 3, "7d": 20, "7d:Fable": 7.5}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("windows = %v, want %v", got, want)
	}
}

func stubClaudeResetVersion(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\nprintf '2.1.322 (Claude Code)\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestClaudeResetInventoryRejectedKeepsUsage(t *testing.T) {
	claudeCacheTestSetup(t)
	stubClaudeResetVersion(t)
	original := netclient.DefaultClient.HTTPClient
	t.Cleanup(func() { netclient.DefaultClient.HTTPClient = original })
	var queries []string
	netclient.DefaultClient.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			queries = append(queries, req.URL.RawQuery)
			if req.URL.RawQuery != "" {
				return &http.Response{StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"seven_day":{"utilization":37.5}}`))}, nil
		}),
	}
	result := FetchClaudeUsage(t.Context())
	if result.Buckets["7d"] != "37.5" || result.ResetCredits != nil || len(result.ResetCreditDetails) != 0 {
		t.Fatalf("expected regular quota with unknown reset inventory, got %+v", result)
	}
	if len(queries) != 2 || queries[0] == "" || queries[1] != "" {
		t.Fatalf("expected one optional request then one plain request, got %v", queries)
	}
}

func TestFetchClaudeUsageFallsBackToCLIWhenAPINoUtilization(t *testing.T) {
	// Isolate the last-good cache file: parallel test packages may fetch real
	// claude usage and write the user-level cache, which this test assumes is
	// absent.
	tmp := t.TempDir()
	origPath := claudeUsageCachePath
	claudeUsageCachePath = func() string { return filepath.Join(tmp, "claude-usage.json") }
	t.Cleanup(func() { claudeUsageCachePath = origPath })

	oldClient := netclient.DefaultClient.HTTPClient
	oldRetries := netclient.DefaultClient.MaxRetries
	defer func() {
		netclient.DefaultClient.HTTPClient = oldClient
		netclient.DefaultClient.MaxRetries = oldRetries
	}()

	t.Setenv("CLAUDE_API_TOKEN", "dummy-token")
	cliOutput := `{"result":"You are currently using your subscription to power your Claude Code usage\n\nCurrent session: 12% used · resets Sep 4 at 7:40am (Asia/Seoul)\nCurrent week (all models): 34.5% used · resets Sep 5 at 8am (Asia/Seoul)"}`
	restoreCLI := mockClaudeUsageCommand(t, cliOutput, nil)
	defer restoreCLI()

	netclient.DefaultClient.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"five_hour":{"utilization":0},"seven_day":{"utilization":0}}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	netclient.DefaultClient.MaxRetries = 0

	result := FetchClaudeUsage(t.Context())
	if result.Status != "ok" {
		t.Fatalf("expected status ok, got %s", result.Status)
	}
	if result.Source != "claude-cli" {
		t.Fatalf("expected claude-cli source, got %s", result.Source)
	}
	if result.Used != "34.5" {
		t.Fatalf("expected used=34.5 from max CLI bucket, got %s", result.Used)
	}
	if got := result.Buckets["5h"]; got != "12.0" {
		t.Fatalf("expected 5h bucket 12.0, got %s", got)
	}
	if got := result.Buckets["7d"]; got != "34.5" {
		t.Fatalf("expected 7d bucket 34.5, got %s", got)
	}
}

func TestFetchClaudeUsageRateLimitedBuckets(t *testing.T) {
	// The simulated 429 records a backoff via markClaudeRateLimited. On
	// Windows os.UserCacheDir ignores HOME/USERPROFILE, so without this
	// redirect the backoff lands in the real user cache and poisons later
	// tests in the same process.
	tmp := t.TempDir()
	origPath := claudeUsageCachePath
	claudeUsageCachePath = func() string { return filepath.Join(tmp, "claude-usage.json") }
	t.Cleanup(func() { claudeUsageCachePath = origPath })

	oldClient := netclient.DefaultClient.HTTPClient
	oldRetries := netclient.DefaultClient.MaxRetries

	t.Setenv("CLAUDE_API_TOKEN", "dummy-token")
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	cache := `{
		"cachedUsageUtilization": {
			"fetchedAtMs": 1784687082111,
			"utilization": {
				"five_hour": {"utilization": 12, "resets_at": "2026-07-22T06:09:59Z"},
				"seven_day": {"utilization": 41, "resets_at": "2026-07-24T22:59:59Z"},
				"limits": [{"kind": "weekly_scoped", "percent": 5, "resets_at": "2026-07-24T22:59:59Z", "scope": {"model": {"display_name": "Fable"}}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(tmp, ".claude.json"), []byte(cache), 0o600); err != nil {
		t.Fatalf("write cache failed: %v", err)
	}

	netclient.DefaultClient.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	netclient.DefaultClient.MaxRetries = 0
	defer func() {
		netclient.DefaultClient.HTTPClient = oldClient
		netclient.DefaultClient.MaxRetries = oldRetries
	}()

	result := FetchClaudeUsage(t.Context())
	if result.Status != "ok" {
		t.Fatalf("expected status ok, got %s", result.Status)
	}
	if result.Source != "cache" {
		t.Fatalf("expected cache source, got %s", result.Source)
	}
	if result.Used != "12.0" {
		t.Fatalf("expected used=12.0 from cache, got %s", result.Used)
	}
	if got := result.Buckets["5h"]; got != "12.0" {
		t.Fatalf("expected 5h bucket 12.0, got %s", got)
	}
	if got := result.Buckets["7d"]; got != "41.0" {
		t.Fatalf("expected 7d bucket 41.0, got %s", got)
	}
	if got := result.Buckets["7d:Fable"]; got != "5.0" {
		t.Fatalf("expected Fable weekly bucket 5.0 from ~/.claude.json limits, got %s", got)
	}
}

func TestFetchClaudeUsage_ExpiredTokenWithRefreshAvailable(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("CLAUDE_API_TOKEN", "")

	// Mock Keychain with expired token but valid refresh token
	expiredCreds := map[string]interface{}{
		"claudeAiOauth": map[string]interface{}{
			"accessToken":           "",
			"refreshToken":          "valid-refresh-token",
			"expiresAt":             time.Now().Add(-24 * time.Hour).UnixMilli(),
			"refreshTokenExpiresAt": time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
			"subscriptionType":      "pro",
		},
	}
	credsJSON, _ := json.Marshal(expiredCreds)

	// Mock the security command
	restore := mockSecurityCommand(t, string(credsJSON))
	defer restore()
	restoreCLI := mockClaudeUsageCommand(t, "", errors.New("claude unavailable"))
	defer restoreCLI()

	result := FetchClaudeUsage(t.Context())

	if result.Status != "warn" || !result.AuthRequired {
		t.Fatalf("expected an actionable warning for expired token, got %+v", result)
	}
	if result.Used != "0" {
		t.Fatalf("expected used=0 for expired token, got %s", result.Used)
	}
	if !strings.Contains(result.Message, "expired") {
		t.Fatalf("expected message to contain 'expired', got: %s", result.Message)
	}
	if !strings.Contains(result.Message, "claude auth login") {
		t.Fatalf("expected message to suggest 'claude auth login', got: %s", result.Message)
	}
	// Should still detect subscription type
	if result.Plan != "pro" {
		t.Fatalf("expected plan=pro from keychain, got %s", result.Plan)
	}
	if !strings.Contains(result.PlanSource, "keychain") {
		t.Fatalf("expected planSource to indicate keychain, got %s", result.PlanSource)
	}
}

func TestFetchClaudeUsage_ExpiredTokenWithoutRefresh(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	// Mock Keychain with expired token and expired refresh token
	expiredCreds := map[string]interface{}{
		"claudeAiOauth": map[string]interface{}{
			"accessToken":           "",
			"refreshToken":          "expired-refresh-token",
			"expiresAt":             time.Now().Add(-24 * time.Hour).UnixMilli(),
			"refreshTokenExpiresAt": time.Now().Add(-1 * time.Hour).UnixMilli(),
		},
	}
	credsJSON, _ := json.Marshal(expiredCreds)

	restore := mockSecurityCommand(t, string(credsJSON))
	defer restore()
	restoreCLI := mockClaudeUsageCommand(t, "", errors.New("claude unavailable"))
	defer restoreCLI()

	result := FetchClaudeUsage(t.Context())

	if result.Status != "error" {
		t.Fatalf("expected status error for fully expired credentials, got %s", result.Status)
	}
	if !strings.Contains(result.Message, "expired") {
		t.Fatalf("expected message to contain 'expired', got: %s", result.Message)
	}
}

func TestFetchClaudeUsage_NoOAuthDoesNotRequireReconnect(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_API_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "fixture")
	// An existing Keychain item without a usable OAuth session is not
	// proof that the user's Claude login has expired.
	emptyTokenCreds := map[string]interface{}{
		"claudeAiOauth": map[string]interface{}{
			"accessToken":           "",
			"refreshToken":          "valid-refresh-token",
			"expiresAt":             0,
			"refreshTokenExpiresAt": time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
			"subscriptionType":      "max",
		},
	}
	credsJSON, _ := json.Marshal(emptyTokenCreds)

	restore := mockSecurityCommand(t, string(credsJSON))
	defer restore()
	restoreCLI := mockClaudeUsageCommand(t, "", errors.New("claude unavailable"))
	defer restoreCLI()

	result := FetchClaudeUsage(t.Context())

	if result.AuthRequired || !strings.Contains(result.Message, "No Claude OAuth token") {
		t.Fatalf("missing OAuth token must not offer reconnect: %+v", result)
	}
	if result.Plan != "max" {
		t.Fatalf("expected plan=max from keychain, got %s", result.Plan)
	}
}

func TestFetchClaudeUsage_FallbackToCredentialsFile(t *testing.T) {
	oldClient := netclient.DefaultClient.HTTPClient
	oldRetries := netclient.DefaultClient.MaxRetries
	defer func() {
		netclient.DefaultClient.HTTPClient = oldClient
		netclient.DefaultClient.MaxRetries = oldRetries
	}()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	// Keep the backoff lookup off the real user cache (see the rate-limit
	// test above): a stray backoff entry would turn this into a warn.
	origPath := claudeUsageCachePath
	claudeUsageCachePath = func() string { return filepath.Join(tmp, "claude-usage.json") }
	t.Cleanup(func() { claudeUsageCachePath = origPath })

	// Create .claude directory and credentials file
	claudeDir := filepath.Join(tmp, ".claude")
	os.MkdirAll(claudeDir, 0755)
	credsFile := filepath.Join(claudeDir, ".credentials.json")
	credsContent := map[string]interface{}{
		"access_token": "file-based-token",
	}
	credsJSON, _ := json.Marshal(credsContent)
	os.WriteFile(credsFile, credsJSON, 0600)

	// Mock API response
	netclient.DefaultClient.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Authorization") != "Bearer file-based-token" {
				t.Fatalf("expected token from credentials file, got: %s", req.Header.Get("Authorization"))
			}
			body := `{"five_hour":{"utilization":25.5}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	netclient.DefaultClient.MaxRetries = 0

	result := FetchClaudeUsage(t.Context())

	if result.Status != "ok" {
		t.Fatalf("expected status ok, got %s (message=%s)", result.Status, result.Message)
	}
	if result.Used != "25.5" {
		t.Fatalf("expected used=25.5, got %s", result.Used)
	}
}

func TestParseClaudeCLIResetTime(t *testing.T) {
	// An IANA zone in the output resolves against that zone.
	if got := parseClaudeCLIResetTime("Jan 2 at 3pm (America/Los_Angeles)"); got.IsZero() {
		t.Fatal("expected a parsed reset time for an IANA zone, got zero")
	} else if got.Location().String() != "America/Los_Angeles" {
		t.Fatalf("location = %s, want America/Los_Angeles", got.Location().String())
	}

	// A zone name that cannot be loaded (e.g. an abbreviation) must yield
	// zero: parsing against the local zone can be off by an hour across a
	// DST boundary, and an absent reset beats a wrong one.
	if got := parseClaudeCLIResetTime("Jan 2 at 3pm (PST)"); !got.IsZero() {
		t.Fatalf("expected zero for an unresolvable zone, got %v", got)
	}
	if got := parseClaudeCLIResetTime(""); !got.IsZero() {
		t.Fatalf("expected zero for empty input, got %v", got)
	}
}
