package adr

import "testing"

const (
	refUUID = "115e5844-3282-4851-b646-b0697c0786c2"
	refSlug = "current-title"
)

func TestParseAdrFilename(t *testing.T) {
	ref, ok := ParseAdrFilename("current-title_" + refUUID + ".md")
	if !ok {
		t.Fatal("expected a valid filename reference")
	}
	if ref.UUID != refUUID || ref.Slug != refSlug {
		t.Errorf("ref = %+v, want uuid=%s slug=%s", ref, refUUID, refSlug)
	}
	for _, invalid := range []string{
		"current-title.md",
		"_" + refUUID + ".md",
		"Current_Title_" + refUUID + ".md",
		"current-title_" + refUUID + ".txt",
		"adr://" + refUUID + "/current-title.md",
	} {
		if _, ok := ParseAdrFilename(invalid); ok {
			t.Errorf("ParseAdrFilename(%q) = ok, want invalid", invalid)
		}
	}
}

func TestParseAdrRefValue(t *testing.T) {
	for _, value := range []string{
		"current-title_" + refUUID + ".md",
		"adr://" + refUUID + "/current-title.md",
	} {
		ref, ok := ParseAdrRefValue(value)
		if !ok || ref.UUID != refUUID || ref.Slug != refSlug {
			t.Errorf("ParseAdrRefValue(%q) = %+v, %v", value, ref, ok)
		}
	}
}

func TestRelativizeSupersededBy(t *testing.T) {
	lookup := SlugLookup{refUUID: refSlug}
	tests := []struct {
		value string
		want  string
		ok    bool
	}{
		{"", "", true},
		{"adr://" + refUUID + "/stale.md", refSlug + "_" + refUUID + ".md", true},
		{"stale_" + refUUID + ".md", refSlug + "_" + refUUID + ".md", true},
		{"adr://99999999-9999-4999-8999-999999999999/gone.md", "", false},
		{"not-a-reference", "", false},
	}
	for _, tt := range tests {
		got, ok := RelativizeSupersededBy(tt.value, lookup)
		if ok != tt.ok || got != tt.want {
			t.Errorf("RelativizeSupersededBy(%q) = %q, %v; want %q, %v", tt.value, got, ok, tt.want, tt.ok)
		}
	}
}

func TestCanonicalizeSupersededBy(t *testing.T) {
	lookup := SlugLookup{refUUID: refSlug}
	tests := []struct {
		value string
		want  string
	}{
		{"", ""},
		{"stale_" + refUUID + ".md", "adr://" + refUUID + "/" + refSlug + ".md"},
		{"adr://" + refUUID + "/stale.md", "adr://" + refUUID + "/" + refSlug + ".md"},
		{"gone_99999999-9999-4999-8999-999999999999.md", "adr://99999999-9999-4999-8999-999999999999/gone.md"},
		{"not-a-reference", "not-a-reference"},
	}
	for _, tt := range tests {
		if got := CanonicalizeSupersededBy(tt.value, lookup); got != tt.want {
			t.Errorf("CanonicalizeSupersededBy(%q) = %q, want %q", tt.value, got, tt.want)
		}
	}
}
