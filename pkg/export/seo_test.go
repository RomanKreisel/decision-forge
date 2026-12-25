package export

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestADRPageMetaDescriptionSkipsHeadings(t *testing.T) {
	out := t.TempDir()
	generateFixture(t, out)
	page := readFile(t, filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html"))
	const marker = `<meta name="description" content="`
	start := strings.Index(page, marker)
	if start < 0 {
		t.Fatal("meta description missing")
	}
	rest := page[start+len(marker):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatal("meta description is not terminated")
	}
	description := rest[:end]
	if strings.Contains(description, "Alpha Decision") || strings.Contains(description, "Context") {
		t.Fatalf("meta description starts with heading text: %q", description)
	}
	if !strings.HasPrefix(description, "See Beta") {
		t.Fatalf("meta description = %q, want body prose", description)
	}
}

func TestMetaDescriptionTruncatesAtWordBoundary(t *testing.T) {
	got := metaDescription("", strings.Repeat("decision ", 30))
	if runes := []rune(got); len(runes) > 160 {
		t.Fatalf("meta description length = %d, want <= 160", len(runes))
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("meta description = %q, want ellipsis", got)
	}
	body := strings.TrimSuffix(got, "…")
	for _, word := range strings.Fields(body) {
		if word != "decision" {
			t.Fatalf("meta description truncated mid-word: %q", got)
		}
	}
	if got := metaDescription("", "  short \n\n text  "); got != "short text" {
		t.Fatalf("short meta description = %q", got)
	}
	if got := metaDescription("", strings.Repeat("x", 200)); len([]rune(got)) != 160 || !strings.HasSuffix(got, "…") {
		t.Fatalf("unbroken meta description length = %d, value = %q", len([]rune(got)), got)
	}
}
