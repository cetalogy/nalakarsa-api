package discussionservice

import "testing"

func TestSplitTagsReturnsArrayForStoredCommaSeparatedTags(t *testing.T) {
	got := splitTags("iot, mesin produksi,  ")
	if len(got) != 2 || got[0] != "iot" || got[1] != "mesin produksi" {
		t.Fatalf("unexpected tags: %#v", got)
	}
}

func TestNormalizeDiscussionVisibilityUsesContractValues(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{input: "", want: "open"},
		{input: "public", want: "open"},
		{input: "OPEN", want: "open"},
		{input: "private", want: "private"},
	} {
		got, err := normalizeDiscussionVisibility(tc.input)
		if err != nil || got != tc.want {
			t.Fatalf("normalizeDiscussionVisibility(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}

func TestNormalizeDiscussionVisibilityRejectsUnsupportedValue(t *testing.T) {
	if _, err := normalizeDiscussionVisibility("friends-only"); err == nil {
		t.Fatal("expected unsupported visibility to be rejected")
	}
}
