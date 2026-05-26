package tailscale

import (
	"testing"
	"time"
)

func TestNewCreateKeyRequestBuildsReusableEphemeralPreauthorizedTaggedKey(t *testing.T) {
	req, err := NewCreateKeyRequest([]string{"lab", "tag:db"}, 30*time.Minute)
	if err != nil {
		t.Fatalf("NewCreateKeyRequest returned error: %v", err)
	}

	create := req.Capabilities.Devices.Create
	if !create.Reusable || !create.Ephemeral || !create.Preauthorized {
		t.Fatalf("capabilities = %#v, want reusable ephemeral preauthorized", create)
	}
	if len(create.Tags) != 2 || create.Tags[0] != "tag:lab" || create.Tags[1] != "tag:db" {
		t.Fatalf("tags = %#v, want API tags", create.Tags)
	}
	if req.ExpirySeconds != 1800 {
		t.Fatalf("ExpirySeconds = %d, want 1800", req.ExpirySeconds)
	}
}

func TestNewCreateKeyRequestAllowsNoExpiry(t *testing.T) {
	req, err := NewCreateKeyRequest([]string{"lab"}, 0)
	if err != nil {
		t.Fatalf("NewCreateKeyRequest returned error: %v", err)
	}
	if req.ExpirySeconds != 0 {
		t.Fatalf("ExpirySeconds = %d, want zero", req.ExpirySeconds)
	}
}

func TestNewCreateKeyRequestRejectsInvalidTagsAndSubsecondExpiry(t *testing.T) {
	if _, err := NewCreateKeyRequest([]string{"Bad"}, 0); err == nil {
		t.Fatal("NewCreateKeyRequest accepted invalid tag")
	}
	if _, err := NewCreateKeyRequest([]string{"lab"}, 500*time.Millisecond); err == nil {
		t.Fatal("NewCreateKeyRequest accepted subsecond expiry")
	}
}
