package bodylinks

import (
	"strings"
	"testing"
)

func TestCoverage100ParseAttachmentRefEdges(t *testing.T) {
	ref, ok := ParseAttachmentRef("attachments/" + uuidA + "/file.png?download=1#frag")
	if !ok || ref.Owner != uuidA || ref.Name != "file.png" {
		t.Fatalf("fragment/query parse = %+v, %v", ref, ok)
	}
	ref, ok = ParseAttachmentRef("adr://attachment/" + uuidA + "/pic.png#x")
	if !ok || ref.Name != "pic.png" {
		t.Fatalf("adr ref fragment parse = %+v, %v", ref, ok)
	}
	for _, bad := range []string{
		"attachments/" + uuidA + "/",
		"attachments/" + uuidA + "/.",
		"attachments/" + uuidA + "/..",
		"attachments/" + uuidA + "/.hidden",
		"attachments/" + uuidA + "/a/b",
		"adr://attachment/" + uuidA + `/a\b`,
	} {
		if _, ok := ParseAttachmentRef(bad); ok {
			t.Errorf("ParseAttachmentRef(%q) accepted invalid name", bad)
		}
	}
}

func TestCoverage100WalkTildeFenceAndEmpty(t *testing.T) {
	if got := Walk("", func(m LinkMatch) (string, bool) { return m.Destination, true }); got != "" {
		t.Fatalf("Walk empty = %q", got)
	}
	if got := fenceMarker("  ~~~go"); got != "~~~" {
		t.Fatalf("fenceMarker tilde = %q", got)
	}
	body := "before [a](old_" + uuidA + ".md)\n~~~\n[a](old_" + uuidA + ".md)\n~~~\nafter [b](old_" + uuidB + ".md)"
	got := Walk(body, func(m LinkMatch) (string, bool) { return "REPLACED", true })
	if strings.Count(got, "REPLACED") != 2 || !strings.Contains(got, "~~~\n[a](old_"+uuidA+".md)") {
		t.Fatalf("Walk tilde fence = %q", got)
	}
}

func TestCoverage100Scan(t *testing.T) {
	calls := 0
	Scan("", func(LinkMatch) { calls++ })
	if calls != 0 {
		t.Fatalf("Scan empty called callback %d times", calls)
	}
	var dests []string
	body := "[a](one.md)\n```\n[skip](two.md)\n```\n[r]: three.md\n<https://example.com/x.md>\n<span>"
	Scan(body, func(m LinkMatch) { dests = append(dests, m.Destination) })
	want := []string{"one.md", "three.md", "https://example.com/x.md"}
	if strings.Join(dests, "|") != strings.Join(want, "|") {
		t.Fatalf("Scan destinations = %v, want %v", dests, want)
	}
}

func TestCoverage100WebURLHelpers(t *testing.T) {
	if isAttachmentWebURL("http://[::1") {
		t.Fatal("malformed URL reported as attachment URL")
	}
	dup := strings.ToUpper(uuidA)
	ids := WebURLUUIDs("https://example.com/" + uuidA + "/" + dup + "#x")
	if len(ids) != 1 || ids[0] != uuidA {
		t.Fatalf("WebURLUUIDs duplicate = %v", ids)
	}
	if uuid, slug, ok := ResolveWebURL("https://example.com/"+uuidA, nil); ok || uuid != "" || slug != "" {
		t.Fatalf("ResolveWebURL(nil) = %q %q %v", uuid, slug, ok)
	}
	// Two corpus UUIDs in one URL is ambiguous.
	lookup := fakeLookup{uuidA: "a", uuidB: "b"}
	if _, _, ok := ResolveWebURL("https://example.com/"+uuidA+"/"+uuidB, lookup); ok {
		t.Fatal("ResolveWebURL accepted two corpus UUIDs")
	}
}

func TestCoverage100CanonicalizeAndRelativizeBranches(t *testing.T) {
	lookup := fakeLookup{uuidA: "alpha", uuidB: "beta"}
	if got := Canonicalize("", lookup); got != "" {
		t.Fatalf("Canonicalize empty = %q", got)
	}
	if got := Canonicalize("[x](a.md)", nil); got != "[x](a.md)" {
		t.Fatalf("Canonicalize nil lookup = %q", got)
	}
	if got := Relativize("", lookup); got != "" {
		t.Fatalf("Relativize empty = %q", got)
	}
	if got := Relativize("[x](adr://a/b.md)", nil); got != "[x](adr://a/b.md)" {
		t.Fatalf("Relativize nil lookup = %q", got)
	}

	canonicalBody := strings.Join([]string{
		"[already](adr://" + uuidA + "/alpha.md)",
		"[web](https://example.com/page)",
		"[mail](mailto:user@example.com)",
		"[path](docs/file.md)",
		"[image](image.png)",
		"[attachment](attachments/" + uuidA + "/pic.png)",
	}, "\n")
	got := Canonicalize(canonicalBody, lookup)
	if !strings.Contains(got, "[already](adr://"+uuidA+"/alpha.md)") {
		t.Errorf("Canonicalize changed adr link: %s", got)
	}
	if !strings.Contains(got, "[web](https://example.com/page)") ||
		!strings.Contains(got, "[mail](mailto:user@example.com)") ||
		!strings.Contains(got, "[path](docs/file.md)") ||
		!strings.Contains(got, "[image](image.png)") {
		t.Errorf("Canonicalize changed preserved links: %s", got)
	}
	if !strings.Contains(got, "[attachment](adr://attachment/"+uuidA+"/pic.png)") {
		t.Errorf("Canonicalize did not convert attachment: %s", got)
	}

	relBody := strings.Join([]string{
		"[mail](mailto:user@example.com)",
		"[badattachment](adr://attachment/not-a-uuid/pic.png)",
		"[relative](other.md)",
		"[web](https://example.com/" + uuidA + ")",
	}, "\n")
	rel := Relativize(relBody, lookup)
	if !strings.Contains(rel, "[mail](mailto:user@example.com)") ||
		!strings.Contains(rel, "[badattachment](adr://attachment/not-a-uuid/pic.png)") ||
		!strings.Contains(rel, "[relative](other.md)") {
		t.Errorf("Relativize changed preserved links: %s", rel)
	}
	if !strings.Contains(rel, "[web](alpha_"+uuidA+".md)") {
		t.Errorf("Relativize did not map web URL: %s", rel)
	}
	attachment := Relativize("[attachment](adr://attachment/"+uuidA+"/pic.png)", lookup)
	if attachment != "[attachment](attachments/"+uuidA+"/pic.png)" {
		t.Fatalf("Relativize attachment = %q", attachment)
	}
}
