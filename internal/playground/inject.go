package playground

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/iximiuz/labctl/api"

	"github.com/sagikazarmark/labts/internal/tailscale"
)

type InjectionOptions struct {
	Machines  []string
	Hostnames map[string]string
	AuthKey   string
	Tags      []string
}

func SelectMachines(m api.PlaygroundManifest, selected []string) ([]string, error) {
	if len(selected) == 0 {
		machines := make([]string, 0, len(m.Playground.Machines))
		for _, machine := range m.Playground.Machines {
			machines = append(machines, machine.Name)
		}
		sort.Strings(machines)
		return machines, nil
	}

	available := make(map[string]bool, len(m.Playground.Machines))
	for _, machine := range m.Playground.Machines {
		available[machine.Name] = true
	}

	machines := make([]string, len(selected))
	for i, name := range selected {
		if !available[name] {
			return nil, fmt.Errorf("unknown machine %q", name)
		}
		machines[i] = name
	}
	return machines, nil
}

func ValidateHostnames(enabled []string, hostnames map[string]string) error {
	enabledSet := make(map[string]bool, len(enabled))
	for _, machine := range enabled {
		enabledSet[machine] = true
	}

	for machine, hostname := range hostnames {
		if !enabledSet[machine] {
			return fmt.Errorf("hostname configured for non-enabled machine %q", machine)
		}
		if err := tailscale.ValidateHostname(hostname); err != nil {
			return err
		}
	}
	return nil
}

func InjectTailscaleSetup(m api.PlaygroundManifest, opts InjectionOptions) (api.PlaygroundManifest, error) {
	if opts.AuthKey == "" {
		return api.PlaygroundManifest{}, fmt.Errorf("Tailscale auth key is required for setup task injection")
	}

	machines, err := SelectMachines(m, opts.Machines)
	if err != nil {
		return api.PlaygroundManifest{}, err
	}
	if err := ValidateHostnames(machines, opts.Hostnames); err != nil {
		return api.PlaygroundManifest{}, err
	}

	enhanced, err := CloneManifest(m)
	if err != nil {
		return api.PlaygroundManifest{}, err
	}
	if enhanced.Playground.InitTasks == nil {
		enhanced.Playground.InitTasks = map[string]api.InitTask{}
	}

	for _, machine := range machines {
		taskName := SetupTaskName(machine)
		if _, ok := enhanced.Playground.InitTasks[taskName]; ok {
			return api.PlaygroundManifest{}, fmt.Errorf("generated task name %q collides with existing task", taskName)
		}

		script, err := tailscale.RenderSetupScript(tailscale.SetupScriptOptions{
			AuthKey:       opts.AuthKey,
			Hostname:      opts.Hostnames[machine],
			AdvertiseTags: opts.Tags,
		})
		if err != nil {
			return api.PlaygroundManifest{}, err
		}

		enhanced.Playground.InitTasks[taskName] = api.InitTask{
			Name:    taskName,
			Machine: machine,
			Init:    true,
			User:    "root",
			Run:     script,
		}
	}

	return enhanced, nil
}

func CloneManifest(m api.PlaygroundManifest) (api.PlaygroundManifest, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return api.PlaygroundManifest{}, err
	}
	var clone api.PlaygroundManifest
	if err := json.Unmarshal(data, &clone); err != nil {
		return api.PlaygroundManifest{}, err
	}
	return clone, nil
}

func SetupTaskName(machine string) string {
	var b strings.Builder
	lastUnderscore := false

	for _, r := range strings.ToLower(machine) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if b.Len() > 0 && !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}

	sanitized := strings.Trim(b.String(), "_")
	if sanitized == "" {
		sanitized = "machine"
	}
	return "labts_setup_" + sanitized
}
