package export

import (
	"strings"
	"testing"
)

const testAttachmentOwner = "11111111-1111-4111-8111-111111111111"

func TestRenderMarkdownSanitizesAndKeepsExternalLinks(t *testing.T) {
	got, err := RenderMarkdown("# Body\n\n[Wikipedia](https://example.com) [bad](javascript:alert(1))\n\n<script>alert(1)</script>\n\n## Section\n", RenderContext{CurrentID: "self"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, "<script") || strings.Contains(strings.ToLower(got.HTML), "javascript:") {
		t.Fatalf("unsafe HTML survived: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `href="https://example.com"`) || !strings.Contains(got.HTML, `rel="noopener noreferrer"`) {
		t.Fatalf("external link missing or unsafe: %s", got.HTML)
	}
	if len(got.Headings) != 1 || got.Headings[0].ID != "adr-section" {
		t.Fatalf("headings = %#v", got.Headings)
	}
	for _, forbidden := range []string{"<html", "<head", "<body"} {
		if strings.Contains(got.HTML, forbidden) {
			t.Fatalf("rendered body leaked document markup %q: %s", forbidden, got.HTML)
		}
	}
}

func TestRenderMarkdownNamespacesReservedAndAuthorIDs(t *testing.T) {
	got, err := RenderMarkdown("<div id=\"main\">A</div>\n\n<span id=\"notes\">B</span>\n\n## Section\n\n[main](#main) [notes](#notes) [section](#section)\n", RenderContext{CurrentID: "self"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, `id="main"`) {
		t.Fatalf("author id collided with page main: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `id="user-main"`) || !strings.Contains(got.HTML, `id="user-notes"`) {
		t.Fatalf("author ids not namespaced: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `href="#user-main"`) || !strings.Contains(got.HTML, `href="#user-notes"`) {
		t.Fatalf("author fragment links not rewritten: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `href="#adr-section"`) {
		t.Fatalf("heading fragment link not rewritten: %s", got.HTML)
	}
	if len(got.Headings) != 1 || got.Headings[0].ID != "adr-section" {
		t.Fatalf("headings = %#v", got.Headings)
	}
}

func TestRenderMarkdownRendersMermaidToSVG(t *testing.T) {
	var warnings []Warning
	got, err := RenderMarkdown("```mermaid\nflowchart LR\n  A[Author writes Markdown] --> B[Renderer draws the diagram]\n```\n", RenderContext{
		CurrentID: "self",
		Warnings:  &warnings,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, `<figure class="df-mermaid">`) || !strings.Contains(got.HTML, "<svg") {
		t.Fatalf("mermaid diagram missing: %s", got.HTML)
	}
	if strings.Contains(got.HTML, `language-mermaid`) {
		t.Fatalf("mermaid fence survived rendering: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `id="df-mermaid-1-arrow"`) ||
		!strings.Contains(got.HTML, `marker-end="url(#df-mermaid-1-arrow)"`) {
		t.Fatalf("SVG marker id and reference do not match: %s", got.HTML)
	}
	if strings.Contains(got.HTML, `id="user-arrow"`) {
		t.Fatalf("SVG id was namespaced as author content: %s", got.HTML)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", warnings)
	}
}

func TestRenderMarkdownKeepsMermaidMarkerReferencesPerDiagram(t *testing.T) {
	got, err := RenderMarkdown("```mermaid\nflowchart LR\n  A-->B\n```\n\n```mermaid\nflowchart LR\n  C-->D\n```\n", RenderContext{CurrentID: "self"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`id="df-mermaid-1-arrow"`,
		`marker-end="url(#df-mermaid-1-arrow)"`,
		`id="df-mermaid-2-arrow"`,
		`marker-end="url(#df-mermaid-2-arrow)"`,
	} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("missing %q in: %s", want, got.HTML)
		}
	}
}

func TestRenderMarkdownKeepsInvalidMermaidAndWarns(t *testing.T) {
	var warnings []Warning
	got, err := RenderMarkdown("```mermaid\nnot a diagram\n```\n", RenderContext{
		CurrentID: "self",
		Warnings:  &warnings,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, `language-mermaid`) || !strings.Contains(got.HTML, "not a diagram") {
		t.Fatalf("invalid mermaid source not preserved: %s", got.HTML)
	}
	if len(warnings) != 1 || warnings[0].Code != "mermaidRenderFailed" || warnings[0].ADRID != "self" {
		t.Fatalf("warnings = %#v", warnings)
	}
}

func TestRenderMarkdownRejectsUnsafeMermaidClickTargets(t *testing.T) {
	var warnings []Warning
	got, err := RenderMarkdown("```mermaid\nflowchart LR\n  A-->B\n  click A \"javascript:alert(1)\"\n```\n", RenderContext{
		CurrentID: "self",
		Warnings:  &warnings,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(got.HTML), "javascript:") {
		t.Fatalf("unsafe click target survived: %s", got.HTML)
	}
}

func TestRenderMarkdownPrintPrefixesIDsAndUsesAnchors(t *testing.T) {
	current := "11111111-1111-4111-8111-111111111111"
	target := "22222222-2222-4222-8222-222222222222"
	attachment := testAttachmentOwner + "/"
	got, err := RenderMarkdown(
		"## Section\n\n[target](adr://"+target+"/b.md#section) [self](#section) [top](adr://"+target+"/b.md)\n\n"+
			"![img](attachments/"+attachment+"diagram.png)\n\n[file](attachments/"+attachment+"notes.txt)\n",
		RenderContext{
			CurrentID:      current,
			Included:       map[string]bool{current: true, target: true},
			Print:          true,
			IDPrefix:       printIDPrefix(current),
			AttachmentURLs: map[string]string{"attachments/" + attachment + "diagram.png": "data:image/png;base64,AAAA"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`id="print-11111111-1111-4111-8111-111111111111-adr-section"`,
		`href="#print-22222222-2222-4222-8222-222222222222-adr-section"`,
		`href="#print-11111111-1111-4111-8111-111111111111-adr-section"`,
		`href="#print-22222222-2222-4222-8222-222222222222"`,
		`src="data:image/png;base64,AAAA"`,
		`(attachment: attachments/` + attachment + `notes.txt)`,
	} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("missing %q in: %s", want, got.HTML)
		}
	}
	if strings.Contains(got.HTML, `href="attachments/`+attachment+`notes.txt"`) {
		t.Fatalf("non-image attachment kept a destination: %s", got.HTML)
	}
}

func TestRenderMarkdownPrintIDsAreUniqueAcrossADRs(t *testing.T) {
	body := "## Section\n\n```mermaid\nflowchart LR\n  A-->B\n```\n"
	one, err := RenderMarkdown(body, RenderContext{CurrentID: "one", Print: true, IDPrefix: printIDPrefix("one")})
	if err != nil {
		t.Fatal(err)
	}
	two, err := RenderMarkdown(body, RenderContext{CurrentID: "two", Print: true, IDPrefix: printIDPrefix("two")})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`id="print-one-adr-section"`,
		`id="print-one-df-mermaid-1-arrow"`,
	} {
		if !strings.Contains(one.HTML, want) {
			t.Fatalf("one missing %q: %s", want, one.HTML)
		}
	}
	for _, want := range []string{
		`id="print-two-adr-section"`,
		`id="print-two-df-mermaid-1-arrow"`,
	} {
		if !strings.Contains(two.HTML, want) {
			t.Fatalf("two missing %q: %s", want, two.HTML)
		}
	}
	if strings.Contains(one.HTML, "print-two-") || strings.Contains(two.HTML, "print-one-") {
		t.Fatal("print prefixes leaked across ADRs")
	}
}

func TestRenderMarkdownPrintMissingImageFallsBackToAltText(t *testing.T) {
	got, err := RenderMarkdown("![A diagram](attachments/"+testAttachmentOwner+"/missing.png)\n", RenderContext{
		CurrentID: "self",
		Print:     true,
		IDPrefix:  printIDPrefix("self"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, "<img") {
		t.Fatalf("missing image survived: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, "A diagram") {
		t.Fatalf("alt text missing: %s", got.HTML)
	}
}

func TestRenderMarkdownRewritesIncludedAndAttachmentLinks(t *testing.T) {
	attachment := "attachments/" + testAttachmentOwner + "/diagram.png"
	got, err := RenderMarkdown("[B](adr://22222222-2222-4222-8222-222222222222/b.md#part) ![img]("+attachment+")\n", RenderContext{
		CurrentID:   "11111111-1111-4111-8111-111111111111",
		Included:    map[string]bool{"22222222-2222-4222-8222-222222222222": true},
		PageNames:   map[string]string{"22222222-2222-4222-8222-222222222222": "b.html"},
		Attachments: map[string]bool{attachment: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, `href="./b.html#adr-part"`) {
		t.Fatalf("internal link not rewritten: %s", got.HTML)
	}
	if !strings.Contains(got.HTML, `src="`+attachment+`"`) {
		t.Fatalf("attachment not rewritten: %s", got.HTML)
	}
}
