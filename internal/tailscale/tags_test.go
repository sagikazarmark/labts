package tailscale

import (
	"reflect"
	"testing"
)

func TestParseTagsAcceptsBareAndPrefixedTags(t *testing.T) {
	got, err := ParseTags([]string{"web", "tag:db"})
	if err != nil {
		t.Fatalf("ParseTags returned error: %v", err)
	}

	want := []string{"web", "db"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseTags() = %#v, want %#v", got, want)
	}
}

func TestParseTagsRejectsMalformedBodies(t *testing.T) {
	for _, input := range [][]string{
		{""},
		{"tag:"},
		{"tag:bad space"},
		{"bad:tag"},
		{"-bad"},
		{"bad-"},
		{"bad_tag"},
	} {
		t.Run(input[0], func(t *testing.T) {
			if _, err := ParseTags(input); err == nil {
				t.Fatal("ParseTags returned nil error")
			}
		})
	}
}

func TestTagsForAPIAddsTagPrefix(t *testing.T) {
	got := TagsForAPI([]string{"web", "tag:db"})
	want := []string{"tag:web", "tag:db"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TagsForAPI() = %#v, want %#v", got, want)
	}
}
