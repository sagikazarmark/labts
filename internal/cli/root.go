package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/iximiuz/labctl/api"
	"github.com/sagikazarmark/labts/internal/config"
	"github.com/sagikazarmark/labts/internal/iximiuz/labcli"
	"github.com/sagikazarmark/labts/internal/iximiuz/labconfig"
	startpkg "github.com/sagikazarmark/labts/internal/start"
	labtstailscale "github.com/sagikazarmark/labts/internal/tailscale"
	"github.com/spf13/cobra"
	tailscaleapi "tailscale.com/client/tailscale/v2"
)

type commandOptions struct {
	home    string
	env     map[string]string
	stdin   io.ReadCloser
	stdout  io.Writer
	stderr  io.Writer
	version string
}

// Execute runs the labts command-line interface.
func Execute() error {
	return newRootCommand(commandOptions{}).Execute()
}

func newRootCommand(opts commandOptions) *cobra.Command {
	opts = opts.withDefaults()
	lab := labcli.NewCLI(opts.stdin, opts.stdout, opts.stderr, opts.version)
	labCfg, cfgErr := labconfig.Load(opts.home, opts.env)
	if cfgErr == nil {
		lab.SetConfig(labCfg)
		lab.SetClient(api.NewClient(api.ClientOptions{
			BaseURL:     labCfg.BaseURL,
			APIBaseURL:  labCfg.APIBaseURL,
			SessionID:   labCfg.SessionID,
			AccessToken: labCfg.AccessToken,
			UserAgent:   "labts/" + lab.Version(),
		}))
	}

	rootCmd := &cobra.Command{
		Use:           "labts",
		Short:         "Manage Tailscale-enabled playgrounds",
		SilenceErrors: true,
		SilenceUsage:  true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return cfgErr
		},
	}
	rootCmd.SetIn(opts.stdin)
	rootCmd.SetOut(opts.stdout)
	rootCmd.SetErr(opts.stderr)

	rootCmd.AddCommand(startpkg.NewCommand(lab, startpkg.CommandOptions{Home: opts.home, Env: opts.env}))
	rootCmd.AddCommand(newConfigCommand(opts))

	return rootCmd
}

func (opts commandOptions) withDefaults() commandOptions {
	if opts.home == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			opts.home = home
		}
	}
	if opts.env == nil {
		opts.env = environMap(os.Environ())
	}
	if opts.stdin == nil {
		opts.stdin = os.Stdin
	}
	if opts.stdout == nil {
		opts.stdout = os.Stdout
	}
	if opts.stderr == nil {
		opts.stderr = os.Stderr
	}
	if opts.version == "" {
		opts.version = "dev"
	}
	return opts
}

func environMap(values []string) map[string]string {
	env := make(map[string]string, len(values))
	for _, value := range values {
		key, val, ok := strings.Cut(value, "=")
		if ok {
			env[key] = val
		}
	}
	return env
}

func newConfigCommand(opts commandOptions) *cobra.Command {
	var flags config.TailscaleFlags
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage labts configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			flags.Tags = cleanStringList(flags.Tags)
			path := config.DefaultPath(opts.home)
			file, err := config.Load(path)
			if err != nil {
				return err
			}
			if !anyConfigFlagSet(flags) {
				redacted, err := config.RedactedYAML(file)
				if err != nil {
					return err
				}
				_, err = io.WriteString(opts.stdout, redacted)
				return err
			}
			updated, err := config.ApplyUpdate(file.Tailscale, flags)
			if err != nil {
				return err
			}
			if shouldVerify(flags, updated) {
				if err := verifyOAuth(cmd.Context(), updated); err != nil {
					redactor := labtstailscale.NewRedactor(updated.ClientID, updated.ClientSecret)
					return errors.New(redactor.Redact(err.Error()))
				}
			}
			file.Tailscale = updated
			return config.Save(path, file)
		},
	}
	cmd.Flags().StringVar(&flags.ClientID, "tailscale-client-id", "", "Tailscale OAuth client ID")
	cmd.Flags().StringVar(&flags.ClientSecret, "tailscale-client-secret", "", "Tailscale OAuth client secret")
	cmd.Flags().StringSliceVar(&flags.Tags, "tailscale-tags", nil, "Comma-separated Tailscale tags")
	cmd.Flags().StringVar(&flags.AuthKeyExpiry, "tailscale-auth-key-expiry", "", "Generated Tailscale auth key expiry")
	cmd.Flags().StringVar(&flags.AuthKey, "tailscale-auth-key", "", "Direct Tailscale auth key (not stored)")
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		flags.ClientIDSet = cmd.Flags().Changed("tailscale-client-id")
		flags.ClientSecretSet = cmd.Flags().Changed("tailscale-client-secret")
		flags.TagsSet = cmd.Flags().Changed("tailscale-tags")
		flags.AuthKeyExpirySet = cmd.Flags().Changed("tailscale-auth-key-expiry")
		flags.AuthKeySet = cmd.Flags().Changed("tailscale-auth-key")
	}
	return cmd
}

func verifyOAuth(ctx context.Context, updated config.TailscaleConfig) error {
	req, err := labtstailscale.NewCreateKeyRequest(updated.Tags, time.Minute)
	if err != nil {
		return err
	}
	client := &tailscaleapi.Client{
		Tailnet: "-",
		Auth: &tailscaleapi.OAuth{
			ClientID:     updated.ClientID,
			ClientSecret: updated.ClientSecret,
			Scopes:       []string{labtstailscale.OAuthScopeAuthKeys},
		},
	}
	_, err = client.Keys().CreateAuthKey(ctx, req)
	return err
}

func cleanStringList(values []string) []string {
	if len(values) == 0 {
		return values
	}
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			cleaned = append(cleaned, value)
		}
	}
	return cleaned
}

func anyConfigFlagSet(flags config.TailscaleFlags) bool {
	return flags.ClientIDSet || flags.ClientSecretSet || flags.TagsSet || flags.AuthKeyExpirySet || flags.AuthKeySet
}

func shouldVerify(flags config.TailscaleFlags, updated config.TailscaleConfig) bool {
	if !(flags.ClientIDSet || flags.ClientSecretSet || flags.TagsSet) {
		return false
	}
	return updated.ClientID != "" && updated.ClientSecret != "" && len(updated.Tags) > 0
}
