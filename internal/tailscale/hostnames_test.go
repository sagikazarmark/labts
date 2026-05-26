package tailscale

import "testing"

func TestValidateHostnameAcceptsConservativeDNSLabels(t *testing.T) {
	for _, name := range []string{"lab", "lab-1", "a123", "x"} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateHostname(name); err != nil {
				t.Fatalf("ValidateHostname(%q) returned error: %v", name, err)
			}
		})
	}
}

func TestValidateHostnameRejectsInvalidLabels(t *testing.T) {
	for _, name := range []string{"", "-lab", "lab-", "lab.tail", "lab_tail", "lab tail", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateHostname(name); err == nil {
				t.Fatal("ValidateHostname returned nil error")
			}
		})
	}
}
