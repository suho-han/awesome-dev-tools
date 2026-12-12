package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/netclient"
)

// xAI SuperGrok credits. Tokens are issued by `grok login` (the xAI CLI
// refreshes them itself; oct only reads the cached credential) and the billing
// proxy exposes the plan's credit usage as a monthly window.
//
// Endpoints:
//
//	GET https://cli-chat-proxy.grok.com/v1/billing?format=credits
//	GET https://cli-chat-proxy.grok.com/v1/settings   (plan tier enrichment)
//	Auth: Authorization: Bearer <token>, x-xai-token-auth: xai-grok-cli
//
// Billing response: {"config": {"creditUsagePercent": 42,
//
//	"currentPeriod": {"end": "..."}, "billingPeriodEnd": "..."}}
//
// Credentials: GROK_OAUTH_TOKEN env, or ~/.grok/auth.json whose top-level keys
// are OIDC scope URLs ("https://auth.x.ai::<client-id>" preferred,
// "https://accounts.x.ai/sign-in" fallback) and whose values carry "key".
const (
	grokBillingURL    = "https://cli-chat-proxy.grok.com/v1/billing?format=credits"
	grokSettingsURL   = "https://cli-chat-proxy.grok.com/v1/settings"
	grokTokenAuthHdr  = "xai-grok-cli"
	grokAuthPreferred = "auth.x.ai"
	grokAuthFallback  = "accounts.x.ai/sign-in"
)

// grokBillingEndpoint allows overriding the API URL for testing. The settings
// enrichment gets its own short budget so a slow /v1/settings can never hold
// the billing result until the shared usage deadline replaces it entirely.
var (
	grokBillingEndpoint  = grokBillingURL
	grokSettingsEndpoint = grokSettingsURL
	grokSettingsTimeout  = 3 * time.Second
)

type grokBillingResponse struct {
	Config struct {
		CreditUsagePercent *flexNum `json:"creditUsagePercent"`
		CurrentPeriod      struct {
			End string `json:"end"`
		} `json:"currentPeriod"`
		BillingPeriodEnd string `json:"billingPeriodEnd"`
	} `json:"config"`
}

type grokSettingsResponse struct {
	SubscriptionTierDisplay string `json:"subscription_tier_display"`
	Settings                struct {
		SubscriptionTierDisplay string `json:"subscription_tier_display"`
	} `json:"settings"`
}

// resolveGrokToken finds the SuperGrok bearer token.
// Priority: oct config -> GROK_OAUTH_TOKEN env -> ~/.grok/auth.json (cached `grok login`
// credential; oct never refreshes it).
func resolveGrokToken() (string, string) {
	if key := providerConfigKey("grok"); key != "" {
		return key, "config:grok"
	}

	if key := os.Getenv("GROK_OAUTH_TOKEN"); key != "" {
		return key, "env:GROK_OAUTH_TOKEN"
	}

	home := os.Getenv("GROK_HOME")
	if home != "" {
		// GROK_HOME replaces the ~/.grok directory entirely, matching the CLI.
	} else {
		home, _ = userHomeDir()
		if home == "" {
			return "", ""
		}
		home = filepath.Join(home, ".grok")
	}

	return grokTokenFromAuthFile(filepath.Join(home, "auth.json"))
}

// resolveGrokTokenForHome resolves the token for an explicit credential home
// (a grok:<name> account row). The global GROK_OAUTH_TOKEN env is skipped so
// two rows can never report the same account.
func resolveGrokTokenForHome(home string) (string, string) {
	if strings.TrimSpace(home) == "" {
		return resolveGrokToken()
	}
	return grokTokenFromAuthFile(filepath.Join(home, "auth.json"))
}

// grokTokenFromAuthFile reads a Grok auth.json map (OIDC scope URLs ->
// {key}), preferring the auth.x.ai scope.
func grokTokenFromAuthFile(path string) (string, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}

	var auths map[string]struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &auths); err != nil {
		return "", ""
	}

	lookup := func(substr string) string {
		for scope, auth := range auths {
			if strings.Contains(scope, substr) && auth.Key != "" {
				return auth.Key
			}
		}
		return ""
	}
	if key := lookup(grokAuthPreferred); key != "" {
		return key, "grok:auth.json"
	}
	if key := lookup(grokAuthFallback); key != "" {
		return key, "grok:auth.json"
	}
	return "", ""
}

// describeGrokCredential probes the SuperGrok token chain in fetch priority
// order: oct config -> GROK_OAUTH_TOKEN -> auth.json under $GROK_HOME (or ~/.grok).
func describeGrokCredential() CredentialStatus {
	return describeGrokCredentialForHome("")
}

// describeGrokCredentialForHome probes one credential home; an explicit home
// (grok:<name> account row) skips the global env source.
func describeGrokCredentialForHome(home string) CredentialStatus {
	if strings.TrimSpace(home) != "" {
		authPath := filepath.Join(home, "auth.json")
		status := credentialStatus([]CredentialSource{
			{
				Kind:     CredentialKindFile,
				Location: authPath,
				Found:    grokAuthFileHasToken(authPath),
				Note:     "cached `grok login` credential (auth.x.ai scope)",
			},
		})
		if status.Status == CredentialStatusMissing {
			status.Note = "run 'grok login' with GROK_HOME pointing at this directory"
		}
		return status
	}

	home = os.Getenv("GROK_HOME")
	if home == "" {
		home = credentialHomePath(".grok")
	}
	authPath := filepath.Join(home, "auth.json")
	status := credentialStatus([]CredentialSource{
		providerConfigSource("grok"),
		{
			Kind:     CredentialKindEnv,
			Location: "GROK_OAUTH_TOKEN",
			Found:    credentialEnvFound("GROK_OAUTH_TOKEN"),
		},
		{
			Kind:     CredentialKindFile,
			Location: authPath,
			Found:    grokAuthFileHasToken(authPath),
			Note:     "cached `grok login` credential (auth.x.ai scope)",
		},
	})
	if status.Status == CredentialStatusMissing {
		status.Note = "run 'grok login' or set GROK_OAUTH_TOKEN"
	}
	return status
}

// grokAuthFileHasToken reports whether an auth.json map file carries a
// non-empty key under an auth.x.ai (or sign-in fallback) scope.
func grokAuthFileHasToken(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var auths map[string]struct {
		Key string `json:"key"`
	}
	if json.Unmarshal(data, &auths) != nil {
		return false
	}
	for _, substr := range []string{grokAuthPreferred, grokAuthFallback} {
		for scope, auth := range auths {
			if strings.Contains(scope, substr) && strings.TrimSpace(auth.Key) != "" {
				return true
			}
		}
	}
	return false
}

// FetchGrokUsage reports SuperGrok credit usage over its billing period.
func FetchGrokUsage(ctx context.Context) UsageResult {
	return fetchGrokUsageForHome(ctx, "", "grok")
}

// fetchGrokUsageForHome is FetchGrokUsage for one credential home; an empty
// home resolves the default token chain, a grok:<name> account row passes its
// own directory.
func fetchGrokUsageForHome(ctx context.Context, home string, provider string) UsageResult {
	result := UsageResult{
		Provider: provider,
		Period:   "1m",
		Unit:     "percent",
		Source:   "remote",
		Status:   "warn",
		Message:  "No data: xAI token not found (run 'grok login' or set GROK_OAUTH_TOKEN)",
	}

	token, source := resolveGrokTokenForHome(home)
	if token == "" {
		return result
	}
	result.SourceDetail = fmt.Sprintf("auth_source=%s", source)

	billingEndpoint := os.Getenv("OCT_GROK_USAGE_ENDPOINT")
	if billingEndpoint == "" {
		billingEndpoint = grokBillingEndpoint
	}

	billing, err := fetchGrokBilling(ctx, billingEndpoint, token)
	if err != nil {
		result.Status = "error"
		result.Used = "n/a"
		result.Message = fmt.Sprintf("API error: %v", err)
		return result
	}

	percent := billing.Config.CreditUsagePercent
	if percent == nil {
		result.Status = "warn"
		result.Message = "No creditUsagePercent in Grok billing response"
		if osDebugEnabled() {
			result.SourceDetail = fmt.Sprintf("auth_source=%s endpoint=%s", source, billingEndpoint)
		}
		return result
	}

	result.Status = "ok"
	result.Buckets = map[string]string{"1m": fmt.Sprintf("%.0f", float64(*percent))}
	result.Used = result.Buckets["1m"]

	reset := billing.Config.CurrentPeriod.End
	if reset == "" {
		reset = billing.Config.BillingPeriodEnd
	}
	if reset != "" {
		result.BucketResets = map[string]string{"1m": reset}
	}

	// Plan tier is enrichment only: a settings failure must not fail the row.
	settingsEndpoint := os.Getenv("OCT_GROK_SETTINGS_ENDPOINT")
	if settingsEndpoint == "" {
		settingsEndpoint = grokSettingsEndpoint
	}
	settingsCtx, cancelSettings := context.WithTimeout(ctx, grokSettingsTimeout)
	settings, err := fetchGrokSettings(settingsCtx, settingsEndpoint, token)
	cancelSettings()
	if err == nil {
		if tier := settings.tier(); tier != "" {
			result.Plan = tier
			result.PlanSource = "remote_api"
		}
	}

	result.Message = "Fetched from Grok billing API"
	if osDebugEnabled() {
		result.SourceDetail = fmt.Sprintf("auth_source=%s endpoint=%s", source, billingEndpoint)
	}

	return result
}

func (s grokSettingsResponse) tier() string {
	if s.SubscriptionTierDisplay != "" {
		return s.SubscriptionTierDisplay
	}
	return s.Settings.SubscriptionTierDisplay
}

// grokHeaders builds the auth headers both grok endpoints share.
func grokHeaders(token string) map[string]string {
	return map[string]string{
		"Authorization":    "Bearer " + token,
		"x-xai-token-auth": grokTokenAuthHdr,
		"Accept":           "application/json",
		"User-Agent":       "one-click-tools/1.0",
	}
}

func fetchGrokBilling(ctx context.Context, endpoint, token string) (*grokBillingResponse, error) {
	var parsed grokBillingResponse
	if err := netclient.DefaultClient.GetJSON(ctx, endpoint, grokHeaders(token), &parsed); err != nil {
		return nil, err
	}
	return &parsed, nil
}

func fetchGrokSettings(ctx context.Context, endpoint, token string) (*grokSettingsResponse, error) {
	var parsed grokSettingsResponse
	if err := netclient.DefaultClient.GetJSON(ctx, endpoint, grokHeaders(token), &parsed); err != nil {
		return nil, err
	}
	return &parsed, nil
}
