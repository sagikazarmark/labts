package playground

import (
	"strings"
	"testing"

	"github.com/iximiuz/labctl/api"
)

func TestSelectMachinesDefaultsToAllEffectiveMachinesIncludingNoSSH(t *testing.T) {
	manifest := api.PlaygroundManifest{Playground: api.PlaygroundSpec{Machines: []api.PlaygroundMachine{
		{Name: "web", NoSSH: true},
		{Name: "db"},
	}}}

	machines, err := SelectMachines(manifest, nil)
	if err != nil {
		t.Fatalf("SelectMachines returned error: %v", err)
	}

	assertStringSet(t, machines, []string{"db", "web"})
}

func TestSelectMachinesRejectsUnknownMachine(t *testing.T) {
	manifest := api.PlaygroundManifest{Playground: api.PlaygroundSpec{Machines: []api.PlaygroundMachine{{Name: "web"}}}}

	_, err := SelectMachines(manifest, []string{"web", "missing"})
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("SelectMachines error = %v, want missing machine error", err)
	}
}

func TestValidateHostnamesRejectsInvalidHostnamesAndNonEnabledMachines(t *testing.T) {
	if err := ValidateHostnames([]string{"web"}, map[string]string{"web": "bad host"}); err == nil {
		t.Fatal("ValidateHostnames accepted invalid hostname")
	}

	err := ValidateHostnames([]string{"web"}, map[string]string{"db": "db-host"})
	if err == nil || !strings.Contains(err.Error(), "db") {
		t.Fatalf("ValidateHostnames error = %v, want non-enabled machine error", err)
	}
}

func TestInjectTailscaleSetupAddsTasksForSelectedMachines(t *testing.T) {
	manifest := api.PlaygroundManifest{Playground: api.PlaygroundSpec{
		Machines: []api.PlaygroundMachine{{Name: "Web-1"}, {Name: "db.2"}},
		InitTasks: map[string]api.InitTask{
			"user-task": {Name: "User task", Machine: "Web-1", Needs: []string{"db-ready"}, Run: "echo user"},
		},
	}}

	enhanced, err := InjectTailscaleSetup(manifest, InjectionOptions{
		Machines:  []string{"Web-1", "db.2"},
		Hostnames: map[string]string{"Web-1": "web-one"},
		AuthKey:   "tskey-auth-generated",
		Tags:      []string{"lab"},
	})
	if err != nil {
		t.Fatalf("InjectTailscaleSetup returned error: %v", err)
	}

	webTask, ok := enhanced.Playground.InitTasks["labts_setup_web_1"]
	if !ok {
		t.Fatalf("missing sanitized Web-1 setup task: %#v", enhanced.Playground.InitTasks)
	}
	if !webTask.Init || webTask.Machine != "Web-1" || webTask.User != "root" || !strings.Contains(webTask.Run, "--hostname=web-one") || !strings.Contains(webTask.Run, "--advertise-tags=tag:lab") || !strings.Contains(webTask.Run, "--auth-key='tskey-auth-generated'") {
		t.Fatalf("web setup task not populated correctly: %#v", webTask)
	}

	dbTask, ok := enhanced.Playground.InitTasks["labts_setup_db_2"]
	if !ok {
		t.Fatalf("missing sanitized db.2 setup task: %#v", enhanced.Playground.InitTasks)
	}
	if strings.Contains(dbTask.Run, "--hostname=") {
		t.Fatalf("db setup task unexpectedly got hostname: %q", dbTask.Run)
	}

	userTask := enhanced.Playground.InitTasks["user-task"]
	if len(userTask.Needs) != 1 || userTask.Needs[0] != "db-ready" {
		t.Fatalf("user task dependencies were rewritten: %#v", userTask)
	}
}

func TestInjectTailscaleSetupRejectsTaskNameCollision(t *testing.T) {
	manifest := api.PlaygroundManifest{Playground: api.PlaygroundSpec{
		Machines:  []api.PlaygroundMachine{{Name: "web"}},
		InitTasks: map[string]api.InitTask{"labts_setup_web": {Name: "existing"}},
	}}

	_, err := InjectTailscaleSetup(manifest, InjectionOptions{AuthKey: "tskey-auth-generated"})
	if err == nil || !strings.Contains(err.Error(), "labts_setup_web") {
		t.Fatalf("InjectTailscaleSetup error = %v, want collision error", err)
	}
}

func TestInjectTailscaleSetupDoesNotMutateInputManifest(t *testing.T) {
	manifest := api.PlaygroundManifest{Playground: api.PlaygroundSpec{
		Machines: []api.PlaygroundMachine{{Name: "web"}},
		InitTasks: map[string]api.InitTask{
			"user-task": {Needs: []string{"before"}},
		},
	}}

	enhanced, err := InjectTailscaleSetup(manifest, InjectionOptions{Machines: []string{"web"}, AuthKey: "tskey-auth-generated"})
	if err != nil {
		t.Fatalf("InjectTailscaleSetup returned error: %v", err)
	}

	if _, ok := manifest.Playground.InitTasks["labts_setup_web"]; ok {
		t.Fatalf("input manifest was mutated: %#v", manifest.Playground.InitTasks)
	}

	enhanced.Playground.InitTasks["user-task"] = api.InitTask{Needs: []string{"after"}}
	if got := manifest.Playground.InitTasks["user-task"].Needs[0]; got != "before" {
		t.Fatalf("input manifest shares task data with enhanced manifest: %q", got)
	}
}

func assertStringSet(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	seen := map[string]bool{}
	for _, value := range got {
		seen[value] = true
	}
	for _, value := range want {
		if !seen[value] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
