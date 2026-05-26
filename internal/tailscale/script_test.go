package tailscale

import (
	"strings"
	"testing"
)

func TestRenderSetupScriptUsesAuthKeyEnvironmentVariable(t *testing.T) {
	script, err := RenderSetupScript(SetupScriptOptions{AuthKeyEnv: "TAILSCALE_AUTH_KEY"})
	if err != nil {
		t.Fatalf("RenderSetupScript returned error: %v", err)
	}

	for _, want := range []string{
		"curl -fsSL https://tailscale.com/install.sh | sh",
		"systemctl enable --now tailscaled",
		"service tailscaled start 2>/dev/null || (tailscaled >/tmp/tailscaled.log 2>&1 &)",
		"tailscale up --auth-key=\"${TAILSCALE_AUTH_KEY}\"",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q:\n%s", want, script)
		}
	}

	if strings.Contains(script, "--hostname=") {
		t.Fatalf("script included hostname flag by default:\n%s", script)
	}
}

func TestRenderSetupScriptIncludesOptionalHostnameAndTags(t *testing.T) {
	script, err := RenderSetupScript(SetupScriptOptions{
		AuthKeyEnv:    "TAILSCALE_AUTH_KEY",
		Hostname:      "lab-1",
		AdvertiseTags: []string{"web", "tag:db"},
	})
	if err != nil {
		t.Fatalf("RenderSetupScript returned error: %v", err)
	}

	for _, want := range []string{
		"--hostname=lab-1",
		"--advertise-tags=tag:web,tag:db",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q:\n%s", want, script)
		}
	}
}

func TestRenderSetupScriptEmbedsAuthKeyWhenNoEnvironmentVariableIsProvided(t *testing.T) {
	script, err := RenderSetupScript(SetupScriptOptions{AuthKey: "tskey-auth-direct'with-quote"})
	if err != nil {
		t.Fatalf("RenderSetupScript returned error: %v", err)
	}

	if !strings.Contains(script, "--auth-key='tskey-auth-direct'\"'\"'with-quote'") {
		t.Fatalf("script did not shell-quote embedded auth key correctly:\n%s", script)
	}
}

func TestRenderSetupScriptRejectsInvalidInputs(t *testing.T) {
	for _, opts := range []SetupScriptOptions{
		{},
		{AuthKeyEnv: "TAILSCALE_AUTH_KEY", Hostname: "bad host"},
		{AuthKeyEnv: "TAILSCALE_AUTH_KEY", AdvertiseTags: []string{"bad tag"}},
	} {
		if _, err := RenderSetupScript(opts); err == nil {
			t.Fatalf("RenderSetupScript(%#v) returned nil error", opts)
		}
	}
}
