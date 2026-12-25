package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	xhtml "golang.org/x/net/html"
)

func TestRenderMarkdownSanitizesMermaidStyleDirectiveInjection(t *testing.T) {
	var warnings []Warning
	got, err := RenderMarkdown("```mermaid\nflowchart LR\n  A-->B\n  style A fill:red\"onmouseover=\"alert(1)\n```\n", RenderContext{
		CurrentID: "self",
		Warnings:  &warnings,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(got.HTML), "onmouseover") {
		t.Fatalf("event handler attribute survived Mermaid style directive:\n%s", got.HTML)
	}
	if !strings.Contains(got.HTML, "<svg") {
		t.Fatalf("diagram did not render after dropping the unsafe style directive: %s", got.HTML)
	}
	doc, err := xhtml.Parse(strings.NewReader(got.HTML))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			for _, a := range n.Attr {
				if strings.HasPrefix(strings.ToLower(a.Key), "on") {
					t.Fatalf("unsafe event handler attribute %q in %s", a.Key, got.HTML)
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
}

func TestSanitizeMermaidSVGDropsUnsafeElementsAndAttributes(t *testing.T) {
	raw := `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)">` +
		`<script>alert(1)</script>` +
		`<foreignObject><div xmlns="http://www.w3.org/1999/xhtml">html</div></foreignObject>` +
		`<style>rect{fill:url(https://evil.example/x)}</style>` +
		`<defs><marker id="m"><path d="M0 0" fill="url(javascript:alert(1))" onclick="alert(1)"/></marker></defs>` +
		`<g>` +
		`<use href="https://evil.example/use.svg#x"/>` +
		`<use href="#m"/>` +
		`<a href="javascript:alert(1)">bad link</a>` +
		`<a href="https://ok.example" target="_blank" rel="noopener">ok link</a>` +
		`<animate attributeName="x" values="0;1" dur="1s"/>` +
		`<rect width="10" height="10" fill="url(#m)" onmouseover="alert(1)" style="fill:url(https://evil.example/x)"/>` +
		`</g></svg>`
	doc, err := xhtml.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	svgNode := findElement(doc, "svg")
	if svgNode == nil {
		t.Fatal("fixture has no svg")
	}
	if err := sanitizeMermaidSVG(svgNode); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := xhtml.Render(&out, svgNode); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	lower := strings.ToLower(html)
	for _, forbidden := range []string{
		"onload", "onclick", "onmouseover", "<script", "foreignobject", "<style",
		"evil.example", "javascript:", "<animate", "style=", "url(javascript",
	} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("sanitized SVG contains forbidden %q:\n%s", forbidden, html)
		}
	}
	for _, want := range []string{`href="#m"`, `fill="url(#m)"`, `href="https://ok.example"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("sanitized SVG lost safe content %q:\n%s", want, html)
		}
	}
}

func TestExportPagesIncludeContentSecurityPolicyMeta(t *testing.T) {
	out := t.TempDir()
	generateFixture(t, out)
	for _, rel := range []string{"index.html", filepath.Join("adr", printAlphaID+".html")} {
		html := readFile(t, filepath.Join(out, rel))
		meta := contentSecurityPolicyMeta(t, html)
		if !strings.Contains(meta, "default-src") || !strings.Contains(meta, "script-src") {
			t.Fatalf("%s CSP meta = %q, want default-src and script-src directives", rel, meta)
		}
		if strings.Contains(meta, "unsafe-eval") || strings.Contains(meta, "script-src 'unsafe-inline'") {
			t.Fatalf("%s CSP meta allows unsafe script execution: %q", rel, meta)
		}
	}
	input, opts := fixtureInput(t)
	html, _, err := GeneratePrint(t.Context(), input, opts)
	if err != nil {
		t.Fatal(err)
	}
	meta := contentSecurityPolicyMeta(t, string(html))
	if !strings.Contains(meta, "script-src 'none'") && !strings.Contains(meta, "script-src &#39;none&#39;") {
		t.Fatalf("print CSP meta = %q, want script-src 'none'", meta)
	}
}

func contentSecurityPolicyMeta(t *testing.T, html string) string {
	t.Helper()
	doc, err := xhtml.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	var meta string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && strings.EqualFold(n.Data, "meta") {
			httpEquiv := ""
			content := ""
			for _, a := range n.Attr {
				switch strings.ToLower(a.Key) {
				case "http-equiv":
					httpEquiv = a.Val
				case "content":
					content = a.Val
				}
			}
			if strings.EqualFold(httpEquiv, "Content-Security-Policy") {
				meta = content
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if meta == "" {
		t.Fatal("page has no Content-Security-Policy meta tag")
	}
	return meta
}

func TestGenerateExportsOnlyIncludedADRAttachments(t *testing.T) {
	dir := t.TempDir()
	accepted := &adr.ADR{
		Frontmatter: adr.Frontmatter{ID: printAlphaID, Status: "accepted", Date: "2026-01-02"},
		Title:       "Accepted Decision",
		Body:        "## Context\n\n![diagram](attachments/" + printAlphaID + "/accepted.png)\n",
	}
	rejected := &adr.ADR{
		Frontmatter: adr.Frontmatter{ID: printBetaID, Status: "rejected", Date: "2026-01-02"},
		Title:       "Rejected Decision",
		Body:        "## Context\n\n![secret](attachments/" + printBetaID + "/secret.png)\n",
	}
	adrs := []*adr.ADR{accepted, rejected}
	paths := map[string]string{}
	filenames := map[string]string{}
	for _, a := range adrs {
		ownerDir := filepath.Join(dir, adr.AttachmentsDirName, a.Frontmatter.ID)
		if err := os.MkdirAll(ownerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		name := "accepted.png"
		if a.Frontmatter.ID == printBetaID {
			name = "secret.png"
		}
		if err := os.WriteFile(filepath.Join(ownerDir, name), []byte("PNGDATA-"+a.Frontmatter.ID), 0o644); err != nil {
			t.Fatal(err)
		}
		data, err := adrstore.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, adr.CanonicalFilename(a))
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		paths[a.Frontmatter.ID] = path
		filenames[strings.ToLower(filepath.Base(path))] = a.Frontmatter.ID
	}
	input := Input{
		AdrDir: dir, ADRs: adrs, Paths: paths,
		Graph: adr.BuildReferenceGraph(adrs, filenames),
	}
	opts := Options{
		Title: "Selection", Language: "en", Summaries: SummaryOff,
		Statuses: []string{"accepted"}, Now: fixtureNow,
	}
	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Generate(t.Context(), input, opts, sink)
	if err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}
	if result.Attachments != 1 {
		t.Fatalf("exported attachments = %d, want 1 (accepted ADR only)", result.Attachments)
	}
	if _, err := os.Stat(filepath.Join(out, "adr", "attachments", printAlphaID, "accepted.png")); err != nil {
		t.Fatalf("accepted ADR attachment missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "adr", "attachments", printBetaID, "secret.png")); !os.IsNotExist(err) {
		t.Fatalf("attachment of an unselected/rejected ADR was exported: %v", err)
	}
}

func TestGenerateRejectsCrossOwnerAttachmentDirectoryLink(t *testing.T) {
	dir := t.TempDir()
	attachmentsDir := filepath.Join(dir, adr.AttachmentsDirName)
	ownerBDir := filepath.Join(attachmentsDir, printBetaID)
	if err := os.MkdirAll(ownerBDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ownerBDir, "secret.png"), []byte("PNG-SECRET-OWNER-B"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForExportTest(t, ownerBDir, filepath.Join(attachmentsDir, printAlphaID))

	a := &adr.ADR{
		Frontmatter: adr.Frontmatter{ID: printAlphaID, Status: "accepted", Date: "2026-01-02"},
		Title:       "Cross Owner Link",
		Body:        "## Context\n\n![secret](attachments/" + printAlphaID + "/secret.png)\n",
	}
	data, err := adrstore.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, adr.CanonicalFilename(a))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	input := Input{
		AdrDir: dir, ADRs: []*adr.ADR{a}, Paths: map[string]string{a.Frontmatter.ID: path},
	}
	opts := Options{
		Title: "Owner Boundary", Language: "en", Summaries: SummaryOff,
		Statuses: []string{"accepted"}, Now: fixtureNow,
	}

	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Generate(t.Context(), input, opts, sink)
	if err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "adr", "attachments", printAlphaID, "secret.png")); !os.IsNotExist(err) {
		t.Fatalf("site export followed a cross-owner attachment directory link: %v", err)
	}
	if !hasWarning(result.Warnings, "missingAttachment") {
		t.Fatalf("site warnings = %+v, want missingAttachment", result.Warnings)
	}

	printHTML, printResult, err := GeneratePrint(t.Context(), input, opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(printHTML), "data:image/png") || strings.Contains(string(printHTML), "PNG-SECRET-OWNER-B") {
		t.Fatal("print export inlined a cross-owner attachment directory link")
	}
	if !hasWarning(printResult.Warnings, "missingAttachment") {
		t.Fatalf("print warnings = %+v, want missingAttachment", printResult.Warnings)
	}
}
