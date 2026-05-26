package start

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/iximiuz/labctl/api"
	labtstailscale "github.com/sagikazarmark/labts/internal/tailscale"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	tailscaleapi "tailscale.com/client/tailscale/v2"

	"github.com/sagikazarmark/labts/internal/config"
	"github.com/sagikazarmark/labts/internal/iximiuz/browser"
	"github.com/sagikazarmark/labts/internal/iximiuz/completion"
	"github.com/sagikazarmark/labts/internal/iximiuz/labcli"
	"github.com/sagikazarmark/labts/internal/iximiuz/portforward"
	"github.com/sagikazarmark/labts/internal/iximiuz/safety"
	sshcmd "github.com/sagikazarmark/labts/internal/iximiuz/sshcmd"
	"github.com/sagikazarmark/labts/internal/iximiuz/sshproxy"
	"github.com/sagikazarmark/labts/internal/playground"
)

const startPlaygroundTimeout = 10 * time.Minute

type startOptions struct {
	playground string
	machine    string
	user       string

	file string
	open bool
	ssh  bool
	ide  string

	forwardAgent     bool
	skipWaitInit     bool
	withPortForwards bool

	safetyDisclaimerConsent bool

	asFreeTierUser bool

	backend string

	initConditions map[string]string

	quiet bool

	tailscaleFlags     config.TailscaleFlags
	tailscaleMachines  []string
	tailscaleHostnames map[string]string
	home               string
	env                map[string]string
}

type CommandOptions struct {
	Home string
	Env  map[string]string
}

func NewCommand(cli labcli.CLI, commandOpts CommandOptions) *cobra.Command {
	var opts startOptions
	opts.home = commandOpts.Home
	opts.env = commandOpts.Env

	cmd := &cobra.Command{
		Use:               "start [flags] <playground-name>",
		Short:             `Start a new Tailscale-enabled playground session, possibly opening it in a browser`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completion.PlaygroundNames(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(opts.quiet)

			if len(args) == 0 {
				return labcli.NewStatusError(1,
					"playground name is required\n\nAvailable playgrounds:\n%s",
					listKnownPlaygrounds(cmd.Context(), cli))
			}

			if cmd.Flags().Changed("ide") && opts.ide == "" {
				opts.ide = sshproxy.IDEVSCode
			}

			if opts.ide != "" && opts.ssh {
				return labcli.NewStatusError(1, "can't use --ide and --ssh flags at the same time")
			}

			if opts.backend != "" && opts.file != "" {
				return labcli.NewStatusError(1, "can't use --backend and --file flags at the same time")
			}

			if opts.backend != "" && !api.IsValidMachineBackend(api.MachineBackend(opts.backend)) {
				return labcli.NewStatusError(1, "unsupported backend %q (supported: %v)", opts.backend, api.MachineBackends)
			}

			opts.playground = args[0]

			return labcli.WrapStatusError(runStartPlayground(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(
		&opts.file,
		"file",
		"f",
		"",
		`Path to a manifest file with playground configuration (machines, tabs, custom init tasks, etc.)`,
	)
	flags.StringVarP(
		&opts.machine,
		"machine",
		"m",
		"",
		`SSH into the machine with the given name (requires --ssh flag, default to the first machine)`,
	)
	flags.StringVarP(
		&opts.user,
		"user",
		"u",
		"",
		`SSH user (default: the machine's default login user)`,
	)
	flags.BoolVarP(
		&opts.open,
		"open",
		"o",
		false,
		`Open the playground page in a browser`,
	)
	flags.BoolVar(
		&opts.ssh,
		"ssh",
		false,
		`SSH into the playground immediately after it's started`,
	)
	flags.StringVar(
		&opts.ide,
		"ide",
		"",
		`Open the playground in the IDE by specifying the IDE name (supported: "code", "cursor", "windsurf")`,
	)
	flags.BoolVar(
		&opts.asFreeTierUser,
		"as-free-tier-user",
		false,
		`Run this playground as a free tier user (handy for testing that the playground works on all tiers)`,
	)
	flags.BoolVar(
		&opts.safetyDisclaimerConsent,
		"safety-disclaimer-consent",
		false,
		`Acknowledge the safety disclaimer`,
	)
	flags.BoolVar(
		&opts.skipWaitInit,
		"skip-wait-init",
		false,
		`Skip waiting for the playground initialization (useful for debugging)`,
	)
	flags.BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Only print playground's ID`,
	)
	flags.BoolVar(
		&opts.forwardAgent,
		"forward-agent",
		false,
		`INSECURE: Forward the SSH agent to the playground VM (use at your own risk)`,
	)
	flags.StringToStringVarP(
		&opts.initConditions,
		"init-condition",
		"i",
		nil,
		`Set init conditions as key-value pairs (can be used multiple times)`,
	)
	flags.StringVar(
		&opts.backend,
		"backend",
		"",
		fmt.Sprintf(`Use the specified backend for all playground VMs (supported: %v)`, api.MachineBackends),
	)
	flags.BoolVar(
		&opts.withPortForwards,
		"with-port-forwards",
		false,
		`Automatically forward ports specified in the playground's config`,
	)
	flags.StringVar(&opts.tailscaleFlags.ClientID, "tailscale-client-id", "", "Tailscale OAuth client ID")
	flags.StringVar(&opts.tailscaleFlags.ClientSecret, "tailscale-client-secret", "", "Tailscale OAuth client secret")
	flags.StringSliceVar(&opts.tailscaleFlags.Tags, "tailscale-tags", nil, "Comma-separated Tailscale tags")
	flags.StringVar(&opts.tailscaleFlags.AuthKey, "tailscale-auth-key", "", "Direct Tailscale auth key")
	flags.StringVar(&opts.tailscaleFlags.AuthKeyExpiry, "tailscale-auth-key-expiry", "", "Generated Tailscale auth key expiry")
	flags.StringSliceVar(&opts.tailscaleMachines, "tailscale-machines", nil, "Comma-separated Tailscale machine names")
	flags.StringToStringVar(&opts.tailscaleHostnames, "tailscale-hostnames", nil, "Comma-separated machine=hostname values")
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		markTailscaleFlagSets(cmd, &opts.tailscaleFlags)
	}

	return cmd
}

func runStartPlayground(ctx context.Context, cli labcli.CLI, opts *startOptions) error {
	var err error
	opts.safetyDisclaimerConsent, err = showSafetyDisclaimerIfNeeded(ctx, opts.playground, cli, opts.safetyDisclaimerConsent)
	if err != nil {
		return err
	}

	stored, err := config.Load(config.DefaultPath(opts.home))
	if err != nil {
		return err
	}
	opts.tailscaleFlags.Tags = cleanStringList(opts.tailscaleFlags.Tags)
	opts.tailscaleMachines = cleanStringList(opts.tailscaleMachines)
	resolved, err := config.Resolve(config.Inputs{Stored: stored.Tailscale, Env: opts.env, Flags: opts.tailscaleFlags})
	if err != nil {
		return err
	}

	var manifest *api.PlaygroundManifest
	if opts.file != "" {
		manifest, err = readManifestFile(opts.file)
		if err != nil {
			return fmt.Errorf("couldn't read manifest file: %w", err)
		}
	} else {
		p, err := cli.Client().GetPlayground(ctx, opts.playground, &api.GetPlaygroundOptions{Format: "extended"})
		if err != nil {
			return fmt.Errorf("couldn't get the playground: %w", err)
		}
		effective := manifestFromPlayground(p)
		manifest = &effective
	}

	if opts.backend != "" {
		for i := range manifest.Playground.Machines {
			manifest.Playground.Machines[i].Backend = api.MachineBackend(opts.backend)
		}
	}

	if err := validateSetupPlan(*manifest, opts); err != nil {
		return err
	}
	authKey, redactor, err := resolveTailscaleAuthKey(ctx, resolved)
	if err != nil {
		return errors.New(redactor.Redact(err.Error()))
	}
	injected, err := playground.InjectTailscaleSetup(*manifest, playground.InjectionOptions{
		Machines:  opts.tailscaleMachines,
		Hostnames: opts.tailscaleHostnames,
		AuthKey:   authKey,
	})
	if err != nil {
		return errors.New(redactor.Redact(err.Error()))
	}

	req := api.CreatePlayRequest{
		Playground:              opts.playground,
		Tabs:                    injected.Playground.Tabs,
		Networks:                injected.Playground.Networks,
		Machines:                injected.Playground.Machines,
		InitTasks:               injected.Playground.InitTasks,
		InitConditions:          opts.initConditions,
		SafetyDisclaimerConsent: opts.safetyDisclaimerConsent,
		AsFreeTierUser:          opts.asFreeTierUser,
	}

	play, err := cli.Client().CreatePlay(ctx, req)
	if err != nil {
		return errors.New(redactor.Redact(fmt.Sprintf("couldn't start the playground: %v", err)))
	}

	if opts.machine, err = play.ResolveMachine(opts.machine); err != nil {
		return err
	}
	if opts.user, err = play.ResolveUser(opts.machine, opts.user); err != nil {
		return err
	}

	cli.PrintAux("New %s playground started with ID %s\n", opts.playground, play.ID)

	if opts.open {
		browser.OpenWithFallbackMessage(cli, play.PageURL)
	}

	if opts.ide != "" {
		return sshproxy.RunSSHProxy(ctx, cli, &sshproxy.Options{
			PlayID:  play.ID,
			Machine: opts.machine,
			User:    opts.user,
			IDE:     opts.ide,
		})
	}

	if opts.skipWaitInit {
		cli.PrintAux("WARNING: Not waiting for the playground initialization tasks to complete...\n")
	} else if len(play.Tasks) > 0 {
		playConn := api.NewPlayConn(ctx, play, cli.Client(), cli.Config().WebSocketOrigin())
		if err := playConn.Start(); err != nil {
			return fmt.Errorf("couldn't start play connection: %w", err)
		}

		spin := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
		spin.Writer = cli.AuxStream()
		if err := playConn.WaitPlayReady(startPlaygroundTimeout, spin); err != nil {
			return fmt.Errorf("playground initialization failed: %w", err)
		}
	}

	// Start port forwarding if requested.
	// If combined with --ide or --ssh, run in background; otherwise block.
	var portForwardErrCh <-chan error
	if opts.withPortForwards {
		var err error
		portForwardErrCh, err = portforward.RestoreSavedForwards(ctx, cli.Client(), play.ID, cli)
		if err != nil {
			return err
		}
	}

	if opts.ssh {
		cli.PrintAux("SSH-ing into %s machine...\n", opts.machine)

		sess, errCh, err := sshcmd.StartSSHSession(ctx, cli, play, opts.machine, opts.user, nil, opts.forwardAgent)
		if err != nil {
			return fmt.Errorf("couldn't start SSH session: %w", err)
		}

		if err := <-errCh; err != nil {
			return fmt.Errorf("SSH session error: %w", err)
		}

		if err := sess.Wait(); err != nil {
			slog.Debug("SSH session wait said: " + err.Error())
		}

		return nil
	}

	cli.PrintOut("%s\n", play.ID)

	// If only --with-port-forwards was provided (no --ide or --ssh), wait for it.
	if portForwardErrCh != nil {
		return <-portForwardErrCh
	}

	return nil
}

func listKnownPlaygrounds(ctx context.Context, cli labcli.CLI) string {
	playgrounds, err := cli.Client().ListPlaygrounds(ctx, nil)
	if err != nil {
		cli.PrintErr("Couldn't list known playgrounds: %v\n", err)
		return ""
	}

	var res []string
	for _, p := range playgrounds {
		res = append(res, fmt.Sprintf("  - %s - %s", p.Name, p.Description))
	}

	return strings.Join(res, "\n")
}

func showSafetyDisclaimerIfNeeded(ctx context.Context, playgroundName string, cli labcli.CLI, consent bool) (bool, error) {
	if consent {
		return true, nil
	}

	playground, err := cli.Client().GetPlayground(ctx, playgroundName, nil)
	if err != nil {
		return false, fmt.Errorf("couldn't get the playground: %w", err)
	}

	if playground.Owner == "" { // official playgrounds don't need consent
		return true, nil
	}

	me, err := cli.Client().GetMe(ctx)
	if err != nil {
		return false, fmt.Errorf("couldn't get the current user info: %w", err)
	}

	if me.ID == playground.Owner {
		return true, nil
	}

	return safety.ShowSafetyDisclaimer(cli)
}

func readManifestFile(path string) (*api.PlaygroundManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("manifest file is empty")
	}
	var manifest api.PlaygroundManifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func manifestFromPlayground(p *api.Playground) api.PlaygroundManifest {
	return api.PlaygroundManifest{
		Kind:        "playground",
		Name:        p.Name,
		Base:        p.Base,
		Title:       p.Title,
		Description: p.Description,
		Cover:       p.Cover,
		Categories:  p.Categories,
		Markdown:    p.Markdown,
		Playground: api.PlaygroundSpec{
			Networks:       p.Networks,
			Machines:       p.Machines,
			Tabs:           p.Tabs,
			InitTasks:      p.InitTasks,
			InitConditions: p.InitConditions,
			RegistryAuth:   p.RegistryAuth,
			PortForwards:   p.PortForwards,
			AccessControl:  p.AccessControl,
		},
	}
}

func resolveTailscaleAuthKey(ctx context.Context, resolved config.Resolved) (string, labtstailscale.Redactor, error) {
	redactor := labtstailscale.NewRedactor(resolved.DirectAuthKey, resolved.ClientID, resolved.ClientSecret)
	if resolved.DirectAuthKey != "" {
		return resolved.DirectAuthKey, redactor, nil
	}

	expiry, err := config.ParseAuthKeyExpiry(resolved.AuthKeyExpiry)
	if err != nil && resolved.AuthKeyExpiry != "" {
		return "", redactor, err
	}
	req, err := labtstailscale.NewCreateKeyRequest(resolved.Tags, expiry)
	if err != nil {
		return "", redactor, err
	}
	client := &tailscaleapi.Client{
		Tailnet: "-",
		Auth: &tailscaleapi.OAuth{
			ClientID:     resolved.ClientID,
			ClientSecret: resolved.ClientSecret,
			Scopes:       []string{labtstailscale.OAuthScopeAuthKeys},
		},
	}
	key, err := client.Keys().CreateAuthKey(ctx, req)
	if err != nil {
		return "", redactor, err
	}
	if key.Key == "" {
		return "", redactor, errors.New("create Tailscale auth key failed: response missing key")
	}
	redactor = labtstailscale.NewRedactor(resolved.DirectAuthKey, resolved.ClientID, resolved.ClientSecret, key.Key)
	return key.Key, redactor, nil
}

func markTailscaleFlagSets(cmd *cobra.Command, flags *config.TailscaleFlags) {
	flags.ClientIDSet = cmd.Flags().Changed("tailscale-client-id")
	flags.ClientSecretSet = cmd.Flags().Changed("tailscale-client-secret")
	flags.TagsSet = cmd.Flags().Changed("tailscale-tags")
	flags.AuthKeyExpirySet = cmd.Flags().Changed("tailscale-auth-key-expiry")
	flags.AuthKeySet = cmd.Flags().Changed("tailscale-auth-key")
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

func validateSetupPlan(manifest api.PlaygroundManifest, opts *startOptions) error {
	machines, err := playground.SelectMachines(manifest, opts.tailscaleMachines)
	if err != nil {
		return err
	}
	if err := playground.ValidateHostnames(machines, opts.tailscaleHostnames); err != nil {
		return err
	}
	generatedTasks := make(map[string]string, len(machines))
	for _, machine := range machines {
		taskName := playground.SetupTaskName(machine)
		if _, ok := manifest.Playground.InitTasks[taskName]; ok {
			return fmt.Errorf("generated task name %q collides with existing task", taskName)
		}
		if otherMachine, ok := generatedTasks[taskName]; ok {
			return fmt.Errorf("generated task name %q for machine %q collides with machine %q", taskName, machine, otherMachine)
		}
		generatedTasks[taskName] = machine
	}
	return nil
}
