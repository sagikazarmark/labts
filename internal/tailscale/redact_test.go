package tailscale

import (
	"strings"
	"testing"
)

func TestRedactorScrubsKnownSecrets(t *testing.T) {
	redactor := NewRedactor("tskey-auth-direct", "tskey-client-generated", "client-id-123", "client-secret-456")

	got := redactor.Redact("auth tskey-auth-direct generated tskey-client-generated id client-id-123 secret client-secret-456")

	for _, secret := range []string{"tskey-auth-direct", "tskey-client-generated", "client-id-123", "client-secret-456"} {
		if strings.Contains(got, secret) {
			t.Fatalf("Redact() leaked %q in %q", secret, got)
		}
	}

	if strings.Count(got, "[redacted]") != 4 {
		t.Fatalf("Redact() = %q, want four redaction markers", got)
	}
}

func TestRedactorIgnoresEmptySecrets(t *testing.T) {
	redactor := NewRedactor("")

	got := redactor.Redact("public error")
	if got != "public error" {
		t.Fatalf("Redact() = %q, want unchanged message", got)
	}
}
