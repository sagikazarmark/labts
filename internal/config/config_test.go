package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultPath(t *testing.T) {
	got := DefaultPath("/home/alice")
	want := filepath.Join("/home/alice", ".iximiuz", "labctl", "labts.yaml")
	if got != want {
		t.Fatalf("DefaultPath() = %q, want %q", got, want)
	}
}

func TestResolveUsesFlagEnvStoredPrecedence(t *testing.T) {
	got, err := Resolve(Inputs{
		Stored: TailscaleConfig{
			ClientID:      "stored-id",
			ClientSecret:  "stored-secret",
			Tags:          []string{"stored"},
			AuthKeyExpiry: "1h",
		},
		Env: map[string]string{
			"TAILSCALE_CLIENT_ID":       "env-id",
			"TAILSCALE_CLIENT_SECRET":   "env-secret",
			"TAILSCALE_TAGS":            "env,tag:cache",
			"TAILSCALE_AUTH_KEY_EXPIRY": "2h",
		},
		Flags: TailscaleFlags{
			ClientID:         "flag-id",
			ClientIDSet:      true,
			Tags:             []string{"flag", "tag:api"},
			TagsSet:          true,
			AuthKeyExpiry:    "3h",
			AuthKeyExpirySet: true,
		},
	})
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}

	if got.DirectAuthKey != "" {
		t.Fatalf("DirectAuthKey = %q, want empty", got.DirectAuthKey)
	}
	if got.ClientID != "flag-id" || got.ClientSecret != "env-secret" || got.AuthKeyExpiry != "3h" {
		t.Fatalf("Resolve() = %#v, want flag/env precedence", got)
	}
	assertStrings(t, got.Tags, []string{"flag", "api"})
}

func TestResolveDirectAuthKeyTakesPrecedenceOverOAuth(t *testing.T) {
	got, err := Resolve(Inputs{
		Stored: TailscaleConfig{
			ClientID:      "stored-id",
			ClientSecret:  "stored-secret",
			Tags:          []string{"stored"},
			AuthKeyExpiry: "24h",
		},
		Env: map[string]string{
			"TAILSCALE_CLIENT_ID":     "env-id",
			"TAILSCALE_CLIENT_SECRET": "env-secret",
			"TAILSCALE_AUTH_KEY":      "tskey-auth-direct",
		},
	})
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if got.DirectAuthKey != "tskey-auth-direct" {
		t.Fatalf("DirectAuthKey = %q, want direct key", got.DirectAuthKey)
	}
	if got.ClientID != "" || got.ClientSecret != "" || len(got.Tags) != 0 {
		t.Fatalf("Resolve() = %#v, want direct key only", got)
	}
}

func TestResolveRejectsDirectAuthKeyWithTagsOrExpiry(t *testing.T) {
	tests := map[string]TailscaleFlags{
		"tags":   {AuthKey: "tskey-auth-direct", AuthKeySet: true, Tags: []string{"web"}, TagsSet: true},
		"expiry": {AuthKey: "tskey-auth-direct", AuthKeySet: true, AuthKeyExpiry: "1h", AuthKeyExpirySet: true},
	}

	for name, flags := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Resolve(Inputs{Flags: flags})
			if err == nil {
				t.Fatal("Resolve returned nil error")
			}
		})
	}
}

func TestResolveValidatesOAuthRequirementsAndExpiry(t *testing.T) {
	tests := map[string]Inputs{
		"missing secret":   {Flags: TailscaleFlags{ClientID: "client-id", ClientIDSet: true, Tags: []string{"web"}, TagsSet: true}},
		"missing id":       {Flags: TailscaleFlags{ClientSecret: "client-secret", ClientSecretSet: true, Tags: []string{"web"}, TagsSet: true}},
		"missing tags":     {Flags: TailscaleFlags{ClientID: "client-id", ClientIDSet: true, ClientSecret: "client-secret", ClientSecretSet: true}},
		"bad expiry":       {Flags: TailscaleFlags{ClientID: "client-id", ClientIDSet: true, ClientSecret: "client-secret", ClientSecretSet: true, Tags: []string{"web"}, TagsSet: true, AuthKeyExpiry: "tomorrow", AuthKeyExpirySet: true}},
		"negative expiry":  {Flags: TailscaleFlags{ClientID: "client-id", ClientIDSet: true, ClientSecret: "client-secret", ClientSecretSet: true, Tags: []string{"web"}, TagsSet: true, AuthKeyExpiry: "-1h", AuthKeyExpirySet: true}},
		"subsecond expiry": {Flags: TailscaleFlags{ClientID: "client-id", ClientIDSet: true, ClientSecret: "client-secret", ClientSecretSet: true, Tags: []string{"web"}, TagsSet: true, AuthKeyExpiry: "500ms", AuthKeyExpirySet: true}},
	}

	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Resolve(input)
			if err == nil {
				t.Fatal("Resolve returned nil error")
			}
		})
	}
}

func TestApplyUpdateAllowsTagsAloneAndValidatesResultingConfig(t *testing.T) {
	got, err := ApplyUpdate(TailscaleConfig{}, TailscaleFlags{Tags: []string{"tag:web", "db"}, TagsSet: true})
	if err != nil {
		t.Fatalf("ApplyUpdate returned error: %v", err)
	}
	assertConfig(t, got, TailscaleConfig{Tags: []string{"web", "db"}})

	_, err = ApplyUpdate(TailscaleConfig{ClientID: "client-id", Tags: []string{"web"}}, TailscaleFlags{})
	if err == nil {
		t.Fatal("ApplyUpdate returned nil error for invalid resulting config")
	}
}

func TestApplyUpdateRejectsDirectAuthKey(t *testing.T) {
	_, err := ApplyUpdate(TailscaleConfig{}, TailscaleFlags{AuthKey: "tskey-auth-direct", AuthKeySet: true})
	if err == nil {
		t.Fatal("ApplyUpdate returned nil error")
	}
}

func TestRedactedYAMLRedactsStoredSecretsAndNormalizesTags(t *testing.T) {
	got, err := RedactedYAML(File{Tailscale: TailscaleConfig{
		ClientID:      "client-id-123456",
		ClientSecret:  "client-secret-abcdef",
		Tags:          []string{"tag:web"},
		AuthKeyExpiry: "24h",
	}})
	if err != nil {
		t.Fatalf("RedactedYAML returned error: %v", err)
	}

	for _, forbidden := range []string{"client-secret-abcdef", "tag:web"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("RedactedYAML() leaked %q in:\n%s", forbidden, got)
		}
	}
	for _, required := range []string{"client_id: client...3456", "client_secret: '[redacted]'", "- web", "auth_key_expiry: 24h"} {
		if !strings.Contains(got, required) {
			t.Fatalf("RedactedYAML() missing %q in:\n%s", required, got)
		}
	}
}

func assertConfig(t *testing.T, got, want TailscaleConfig) {
	t.Helper()
	if got.ClientID != want.ClientID || got.ClientSecret != want.ClientSecret || got.AuthKeyExpiry != want.AuthKeyExpiry {
		t.Fatalf("config = %#v, want %#v", got, want)
	}
	assertStrings(t, got.Tags, want.Tags)
}

func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("strings = %#v, want %#v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("strings = %#v, want %#v", got, want)
		}
	}
}
