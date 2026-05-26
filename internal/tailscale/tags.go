package tailscale

import (
	"fmt"
	"strings"
)

// ParseTags normalizes user-supplied tags to bare tag names.
func ParseTags(input []string) ([]string, error) {
	tags := make([]string, 0, len(input))
	for _, tag := range input {
		body := strings.TrimPrefix(tag, "tag:")
		if !validNameBody(body, 63) {
			return nil, fmt.Errorf("invalid tag %q", tag)
		}

		tags = append(tags, body)
	}

	return tags, nil
}

// TagsForAPI formats bare tag names for the Tailscale API boundary.
func TagsForAPI(tags []string) []string {
	apiTags := make([]string, 0, len(tags))
	for _, tag := range tags {
		body := strings.TrimPrefix(tag, "tag:")
		apiTags = append(apiTags, "tag:"+body)
	}

	return apiTags
}

func validNameBody(body string, maxLen int) bool {
	if len(body) == 0 || len(body) > maxLen {
		return false
	}

	for i, r := range body {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			continue
		}

		if r == '-' && i != 0 && i != len(body)-1 {
			continue
		}

		return false
	}

	return true
}
