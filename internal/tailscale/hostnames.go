package tailscale

import "fmt"

// ValidateHostname checks custom hostnames using conservative DNS-label rules.
func ValidateHostname(name string) error {
	if !validNameBody(name, 63) {
		return fmt.Errorf("invalid hostname %q", name)
	}

	return nil
}
