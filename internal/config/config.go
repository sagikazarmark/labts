package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sagikazarmark/labts/internal/tailscale"
	"gopkg.in/yaml.v3"
)

type TailscaleConfig struct {
	ClientID      string   `yaml:"client_id,omitempty"`
	ClientSecret  string   `yaml:"client_secret,omitempty"`
	Tags          []string `yaml:"tags,omitempty"`
	AuthKeyExpiry string   `yaml:"auth_key_expiry,omitempty"`
}

type File struct {
	Tailscale TailscaleConfig `yaml:"tailscale"`
}

type Inputs struct {
	Stored TailscaleConfig
	Env    map[string]string
	Flags  TailscaleFlags
}

type TailscaleFlags struct {
	ClientID      string
	ClientSecret  string
	AuthKey       string
	AuthKeyExpiry string
	Tags          []string

	ClientIDSet      bool
	ClientSecretSet  bool
	AuthKeySet       bool
	AuthKeyExpirySet bool
	TagsSet          bool
}

type Resolved struct {
	DirectAuthKey string
	ClientID      string
	ClientSecret  string
	Tags          []string
	AuthKeyExpiry string
}

func DefaultPath(home string) string {
	return filepath.Join(home, ".iximiuz", "labctl", "labts.yaml")
}

func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return File{}, nil
	}
	if err != nil {
		return File{}, err
	}

	var raw struct {
		Tailscale map[string]any `yaml:"tailscale"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return File{}, err
	}
	if _, ok := raw.Tailscale["auth_key"]; ok {
		return File{}, errors.New("direct Tailscale auth keys cannot be stored in config")
	}

	var file File
	err = yaml.Unmarshal(data, &file)
	if err != nil {
		return File{}, err
	}
	file.Tailscale.Tags, err = tailscale.ParseTags(file.Tailscale.Tags)
	if err != nil {
		return File{}, err
	}
	if err := validateStored(file.Tailscale); err != nil {
		return File{}, err
	}

	return file, nil
}

func Save(path string, file File) error {
	tags, err := tailscale.ParseTags(file.Tailscale.Tags)
	if err != nil {
		return err
	}
	file.Tailscale.Tags = tags
	if err := validateStored(file.Tailscale); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	data, err := yaml.Marshal(file)
	if err != nil {
		return err
	}
	return writeFile0600(path, data)
}

func Resolve(inputs Inputs) (Resolved, error) {
	directAuthKey := choose(inputs.Flags.AuthKey, inputs.Flags.AuthKeySet, inputs.Env["TAILSCALE_AUTH_KEY"], "")
	if directAuthKey != "" {
		if hasRuntimeTags(inputs.Flags, inputs.Env) || hasRuntimeExpiry(inputs.Flags, inputs.Env) {
			return Resolved{}, errors.New("direct auth key cannot be combined with tags or generated-key expiry")
		}

		return Resolved{DirectAuthKey: directAuthKey}, nil
	}
	if inputs.Flags.AuthKeySet {
		return Resolved{}, errors.New("direct auth key cannot be empty")
	}

	clientID := choose(inputs.Flags.ClientID, inputs.Flags.ClientIDSet, inputs.Env["TAILSCALE_CLIENT_ID"], inputs.Stored.ClientID)
	clientSecret := choose(inputs.Flags.ClientSecret, inputs.Flags.ClientSecretSet, inputs.Env["TAILSCALE_CLIENT_SECRET"], inputs.Stored.ClientSecret)
	authKeyExpiry := choose(inputs.Flags.AuthKeyExpiry, inputs.Flags.AuthKeyExpirySet, inputs.Env["TAILSCALE_AUTH_KEY_EXPIRY"], inputs.Stored.AuthKeyExpiry)
	tags, err := chooseTags(inputs.Flags, inputs.Env, inputs.Stored)
	if err != nil {
		return Resolved{}, err
	}

	resolved := Resolved{ClientID: clientID, ClientSecret: clientSecret, Tags: tags, AuthKeyExpiry: authKeyExpiry}
	if err := validateResolved(resolved); err != nil {
		return Resolved{}, err
	}

	return resolved, nil
}

func ApplyUpdate(existing TailscaleConfig, flags TailscaleFlags) (TailscaleConfig, error) {
	if flags.AuthKeySet {
		return TailscaleConfig{}, errors.New("direct Tailscale auth keys are not stored in config")
	}

	updated := existing
	if flags.ClientIDSet {
		updated.ClientID = flags.ClientID
	}
	if flags.ClientSecretSet {
		updated.ClientSecret = flags.ClientSecret
	}
	if flags.AuthKeyExpirySet {
		updated.AuthKeyExpiry = flags.AuthKeyExpiry
	}
	if flags.TagsSet {
		tags, err := tailscale.ParseTags(flags.Tags)
		if err != nil {
			return TailscaleConfig{}, err
		}
		updated.Tags = tags
	}

	if err := validateStored(updated); err != nil {
		return TailscaleConfig{}, err
	}

	return updated, nil
}

func RedactedYAML(file File) (string, error) {
	tags, err := tailscale.ParseTags(file.Tailscale.Tags)
	if err != nil {
		return "", err
	}
	file.Tailscale.Tags = tags
	file.Tailscale.ClientID = redactClientID(file.Tailscale.ClientID)
	if file.Tailscale.ClientSecret != "" {
		file.Tailscale.ClientSecret = "[redacted]"
	}

	data, err := yaml.Marshal(file)
	if err != nil {
		return "", err
	}

	return string(data), nil
}

func choose(flag string, flagSet bool, env string, stored string) string {
	if flagSet {
		return flag
	}
	if env != "" {
		return env
	}
	return stored
}

func chooseTags(flags TailscaleFlags, env map[string]string, stored TailscaleConfig) ([]string, error) {
	if flags.TagsSet {
		return tailscale.ParseTags(flags.Tags)
	}
	if env["TAILSCALE_TAGS"] != "" {
		return parseTagString(env["TAILSCALE_TAGS"])
	}
	return tailscale.ParseTags(stored.Tags)
}

func hasRuntimeTags(flags TailscaleFlags, env map[string]string) bool {
	if flags.TagsSet {
		return len(flags.Tags) > 0
	}
	return env["TAILSCALE_TAGS"] != ""
}

func hasRuntimeExpiry(flags TailscaleFlags, env map[string]string) bool {
	if flags.AuthKeyExpirySet {
		return flags.AuthKeyExpiry != ""
	}
	return env["TAILSCALE_AUTH_KEY_EXPIRY"] != ""
}

func parseTagString(value string) ([]string, error) {
	parts := strings.Split(value, ",")
	tags := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tags = append(tags, part)
	}

	return tailscale.ParseTags(tags)
}

func validateResolved(config Resolved) error {
	hasOAuthInput := config.ClientID != "" || config.ClientSecret != "" || len(config.Tags) > 0 || config.AuthKeyExpiry != ""
	if !hasOAuthInput {
		return nil
	}
	if config.ClientID == "" || config.ClientSecret == "" {
		return errors.New("Tailscale OAuth credentials require both client ID and client secret")
	}
	if len(config.Tags) == 0 {
		return errors.New("Tailscale OAuth credentials require tags")
	}
	if config.AuthKeyExpiry != "" {
		if _, err := ParseAuthKeyExpiry(config.AuthKeyExpiry); err != nil {
			return err
		}
	}

	return nil
}

func validateStored(config TailscaleConfig) error {
	if _, err := tailscale.ParseTags(config.Tags); err != nil {
		return err
	}
	if config.ClientID == "" && config.ClientSecret == "" && config.AuthKeyExpiry == "" {
		return nil
	}
	if config.ClientID == "" || config.ClientSecret == "" {
		return errors.New("Tailscale OAuth credentials require both client ID and client secret")
	}
	if len(config.Tags) == 0 {
		return errors.New("Tailscale OAuth credentials require tags")
	}
	if config.AuthKeyExpiry != "" {
		if _, err := ParseAuthKeyExpiry(config.AuthKeyExpiry); err != nil {
			return err
		}
	}

	return nil
}

func ParseAuthKeyExpiry(value string) (time.Duration, error) {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid Tailscale auth key expiry: %w", err)
	}
	if duration < time.Second {
		return 0, errors.New("invalid Tailscale auth key expiry: must be at least 1s")
	}
	if duration%time.Second != 0 {
		return 0, errors.New("invalid Tailscale auth key expiry: must use whole seconds")
	}

	return duration, nil
}

func writeFile0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".labts-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false

	return os.Chmod(path, 0o600)
}

func redactClientID(value string) string {
	if value == "" {
		return ""
	}
	if len(value) <= 10 {
		return value[:1] + "..." + value[len(value)-1:]
	}

	return value[:6] + "..." + value[len(value)-4:]
}
