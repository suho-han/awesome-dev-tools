package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
	"golang.org/x/term"
)

func credentialProvider(raw string) (string, error) {
	for _, p := range usage.TokenProviders() {
		if raw == p.Name {
			return raw, nil
		}
	}
	names := []string{}
	for _, p := range usage.TokenProviders() {
		names = append(names, p.Name)
	}
	return "", &usageError{msg: "unsupported credential provider; supported: " + strings.Join(names, ", ")}
}
func saveProviderCredential(provider, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("API key must not be empty")
	}
	path := usage.ProviderCredentialConfigPath(provider)
	previous := viper.Get(path)
	viper.Set(path, key)
	if err := writeConfig(); err != nil {
		viper.Set(path, previous)
		return errors.New("failed to save credential config")
	}
	return nil
}
func removeProviderCredential(provider string) (bool, error) {
	path := usage.ProviderCredentialConfigPath(provider)
	if strings.TrimSpace(viper.GetString(path)) == "" {
		return false, nil
	}
	settings := viper.AllSettings()
	if provider == "copilot" {
		delete(settings, "github_api_token")
	} else if keys, ok := settings["provider_api_keys"].(map[string]any); ok {
		delete(keys, provider)
	}
	clean := viper.New()
	clean.SetConfigType("yaml")
	if err := clean.MergeConfigMap(settings); err != nil {
		return false, errors.New("failed to prepare credential config")
	}
	configPath := configPathForDisplay()
	if err := writeViperConfigAtomicFrom(configPath, clean); err != nil {
		return false, errors.New("failed to save credential config")
	}
	// Drop an in-process Set override, then reload the same config, preserving
	// the global instance's flags, bindings and defaults.
	viper.Set(path, nil)
	viper.SetConfigFile(configPath)
	if err := viper.ReadInConfig(); err != nil {
		return true, errors.New("failed to reload credential config")
	}
	return true, nil
}
func printCredentialTest(w io.Writer, result usage.CredentialTestResult, jsonMode bool) error {
	if jsonMode {
		return json.NewEncoder(w).Encode(result)
	}
	_, err := fmt.Fprintf(w, "%s %s %dms source=%s: %s\n", result.Provider, result.Status, result.LatencyMS, result.Source, result.Message)
	return err
}
func newConfigCredentialCmd() *cobra.Command {
	group := &cobra.Command{Use: "credential", Aliases: []string{"credentials"}, Short: "Register and test provider API keys"}
	list := &cobra.Command{Use: "list", Short: "List masked provider credentials", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		rows := usage.ListTokenCredentials(cmd.Context())
		jsonMode, _ := cmd.Flags().GetBool("json")
		if jsonMode {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(rows)
		}
		for _, row := range rows {
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s source=%s key=%s env=%s\n", row.Provider, row.Status, row.Source, row.MaskedKey, row.Env)
		}
		return nil
	}}
	list.Flags().Bool("json", false, "print masked credentials as JSON")
	set := &cobra.Command{Use: "set <provider>", Short: "Register or replace an API key", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		provider, err := credentialProvider(args[0])
		if err != nil {
			return err
		}
		key, _ := cmd.Flags().GetString("key")
		stdin, _ := cmd.Flags().GetBool("stdin")
		if cmd.Flags().Changed("key") && stdin {
			return &usageError{msg: "use only one of --key or --stdin"}
		}
		switch {
		case cmd.Flags().Changed("key"):
			fmt.Fprintln(cmd.ErrOrStderr(), "Warning: --key values may reach shell history; prefer --stdin or the secret prompt.")
		case stdin:
			data, readErr := io.ReadAll(cmd.InOrStdin())
			if readErr != nil {
				return errors.New("failed to read API key")
			}
			key = string(data)
		default:
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				return &usageError{msg: "use --stdin or --key when stdin is not a terminal"}
			}
			key, err = promptSecret("Enter API key: ")
			if err != nil {
				return errors.New("failed to read API key")
			}
		}
		if err := saveProviderCredential(provider, key); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s credential saved.\n", provider)
		return nil
	}}
	set.Flags().String("key", "", "API key (may reach shell history)")
	set.Flags().Bool("stdin", false, "read API key from stdin")
	remove := &cobra.Command{Use: "remove <provider>", Short: "Remove only the oct config key", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		provider, err := credentialProvider(args[0])
		if err != nil {
			return err
		}
		removed, err := removeProviderCredential(provider)
		if err != nil {
			return err
		}
		if removed {
			fmt.Fprintf(cmd.OutOrStdout(), "%s credential removed.\n", provider)
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "%s config credential was absent.\n", provider)
		}
		return nil
	}}
	test := &cobra.Command{Use: "test <provider>", Short: "Test usage API access (15 second timeout, no history)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		provider, err := credentialProvider(args[0])
		if err != nil {
			return err
		}
		jsonMode, _ := cmd.Flags().GetBool("json")
		result := usage.TestTokenCredential(cmd.Context(), provider)
		if err := printCredentialTest(cmd.OutOrStdout(), result, jsonMode); err != nil {
			return err
		}
		if result.Status == "fail" {
			return errors.New("credential connection test failed")
		}
		return nil
	}}
	test.Flags().Bool("json", false, "print test result as JSON")
	group.AddCommand(list, set, remove, test)
	return group
}
func init() { configCmd.AddCommand(newConfigCredentialCmd()) }

// Optional setup is deliberately best effort: declining prompts or a failed
// connection test never prevents saving the selected tools.
func setupProviderCredentials(tools []string) {
	seen := map[string]bool{}
	for _, raw := range splitConfigEntries(tools) {
		provider, ok := usage.CanonicalProviderName(raw)
		if !ok || seen[provider] {
			continue
		}
		if _, err := credentialProvider(provider); err != nil {
			continue
		}
		seen[provider] = true
		existing := strings.TrimSpace(viper.GetString(usage.ProviderCredentialConfigPath(provider))) != ""
		updateKey := true
		if existing {
			yes, err := promptYesNo(provider+": API key already registered, update?", false)
			if err != nil {
				continue
			}
			updateKey = yes
		}
		if updateKey {
			key, err := promptSecret(provider + ": Enter API key (leave empty to skip): ")
			if err != nil {
				continue
			}
			if key != "" {
				if provider == "copilot" {
					user, err := promptToken("Enter GitHub Username: ")
					if err == nil && user != "" {
						viper.Set("github_user", user)
					}
				}
				if err := saveProviderCredential(provider, key); err != nil {
					fmt.Println("Could not save credential.")
					continue
				}
				existing = true
				fmt.Printf("%s credential saved.\n", provider)
			}
		}
		if !existing {
			continue
		}
		yes, err := promptYesNo("Test "+provider+" connection?", false)
		if err == nil && yes {
			_ = printCredentialTest(os.Stdout, usage.TestTokenCredential(context.Background(), provider), false)
		}
	}
}
