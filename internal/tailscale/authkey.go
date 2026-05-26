package tailscale

import (
	"errors"
	"time"

	tailscaleapi "tailscale.com/client/tailscale/v2"
)

const OAuthScopeAuthKeys = "auth_keys"

func NewCreateKeyRequest(tags []string, expiry time.Duration) (tailscaleapi.CreateKeyRequest, error) {
	normalizedTags, err := ParseTags(tags)
	if err != nil {
		return tailscaleapi.CreateKeyRequest{}, err
	}
	if len(normalizedTags) == 0 {
		return tailscaleapi.CreateKeyRequest{}, errors.New("Tailscale OAuth credentials require tags")
	}

	var req tailscaleapi.CreateKeyRequest
	req.Capabilities.Devices.Create.Reusable = true
	req.Capabilities.Devices.Create.Ephemeral = true
	req.Capabilities.Devices.Create.Preauthorized = true
	req.Capabilities.Devices.Create.Tags = TagsForAPI(normalizedTags)

	if expiry != 0 {
		seconds, err := AuthKeyExpirySeconds(expiry)
		if err != nil {
			return tailscaleapi.CreateKeyRequest{}, err
		}
		req.ExpirySeconds = seconds
	}

	return req, nil
}

func AuthKeyExpirySeconds(expiry time.Duration) (int64, error) {
	if expiry < time.Second {
		return 0, errors.New("invalid Tailscale auth key expiry: must be at least 1s")
	}
	if expiry%time.Second != 0 {
		return 0, errors.New("invalid Tailscale auth key expiry: must use whole seconds")
	}
	return int64(expiry / time.Second), nil
}
