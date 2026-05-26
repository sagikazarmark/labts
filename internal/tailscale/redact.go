package tailscale

import (
	"sort"
	"strings"
)

type Redactor struct {
	secrets []string
}

func NewRedactor(secrets ...string) Redactor {
	filtered := make([]string, 0, len(secrets))
	seen := make(map[string]struct{}, len(secrets))
	for _, secret := range secrets {
		if secret == "" {
			continue
		}

		if _, ok := seen[secret]; ok {
			continue
		}

		seen[secret] = struct{}{}
		filtered = append(filtered, secret)
	}

	sort.Slice(filtered, func(i, j int) bool {
		return len(filtered[i]) > len(filtered[j])
	})

	return Redactor{secrets: filtered}
}

func (r Redactor) Redact(message string) string {
	redacted := message
	for _, secret := range r.secrets {
		redacted = strings.ReplaceAll(redacted, secret, "[redacted]")
	}

	return redacted
}
