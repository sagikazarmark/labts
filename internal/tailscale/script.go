package tailscale

import (
	"errors"
	"fmt"
	"strings"
)

type SetupScriptOptions struct {
	AuthKeyEnv    string
	AuthKey       string
	Hostname      string
	AdvertiseTags []string
}

func RenderSetupScript(opts SetupScriptOptions) (string, error) {
	authKeyArg, err := authKeyArgument(opts)
	if err != nil {
		return "", err
	}

	if opts.Hostname != "" {
		if err := ValidateHostname(opts.Hostname); err != nil {
			return "", err
		}
	}

	tags, err := ParseTags(opts.AdvertiseTags)
	if err != nil {
		return "", err
	}

	args := []string{"tailscale", "up", authKeyArg}
	if opts.Hostname != "" {
		args = append(args, "--hostname="+opts.Hostname)
	}

	if len(tags) > 0 {
		args = append(args, "--advertise-tags="+strings.Join(TagsForAPI(tags), ","))
	}

	lines := []string{
		"#!/bin/sh",
		"set -eu",
		"curl -fsSL https://tailscale.com/install.sh | sh",
		"if command -v systemctl >/dev/null 2>&1; then",
		"  systemctl enable --now tailscaled",
		"else",
		"  service tailscaled start 2>/dev/null || (tailscaled >/tmp/tailscaled.log 2>&1 &)",
		"fi",
		strings.Join(args, " "),
		"",
	}

	return strings.Join(lines, "\n"), nil
}

func authKeyArgument(opts SetupScriptOptions) (string, error) {
	if opts.AuthKeyEnv != "" {
		if !validEnvName(opts.AuthKeyEnv) {
			return "", fmt.Errorf("invalid auth key environment variable %q", opts.AuthKeyEnv)
		}

		return fmt.Sprintf("--auth-key=\"${%s}\"", opts.AuthKeyEnv), nil
	}
	if opts.AuthKey != "" {
		return "--auth-key=" + shellQuote(opts.AuthKey), nil
	}

	return "", errors.New("Tailscale auth key or auth key environment variable is required")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}

	for i, r := range name {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_' {
			continue
		}

		if i > 0 && r >= '0' && r <= '9' {
			continue
		}

		return false
	}

	return true
}
