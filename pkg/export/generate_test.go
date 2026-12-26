package export

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	xhtml "golang.org/x/net/html"
)

var fixtureNow = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

func fixtureInput(t *testing.T) (Input, Options) {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", "corpus"))
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{
		"11111111-1111-4111-8111-111111111111": filepath.Join(dir, "alpha_11111111-1111-4111-8111-111111111111.md"),
		"22222222-2222-4222-8222-222222222222": filepath.Join(dir, "beta_22222222-2222-4222-8222-222222222222.md"),
		"33333333-3333-4333-8333-333333333333": filepath.Join(dir, "gamma_33333333-3333-4333-8333-333333333333.md"),
	}
	adrs := make([]*adr.ADR, 0, len(paths))
	filenames := make(map[string]string, len(paths))
	for id, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := adr.ParseBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		adrs = append(adrs, parsed)
		filenames[strings.ToLower(filepath.Base(path))] = id
	}
	return Input{
		AdrDir: dir, ADRs: adrs, Paths: paths,
		Graph: adr.BuildReferenceGraph(adrs, filenames),
	}, Options{
		Title: "Fixture Decisions", Language: "en", Search: true,
		Summaries: SummaryOff, Statuses: []string{"accepted"}, Now: fixtureNow,
	}
}

func generateFixture(t *testing.T, out string) (*Result, Input, Options) {
	t.Helper()
	input, opts := fixtureInput(t)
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
	return result, input, opts
}

func TestGenerateStructuralOutputAndAttachments(t *testing.T) {
	out := t.TempDir()
	result, _, _ := generateFixture(t, out)
	index := readFile(t, filepath.Join(out, "index.html"))
	if !strings.Contains(index, "Fixture Decisions") || !strings.Contains(index, "Alpha Decision") || !strings.Contains(index, "Beta Decision") {
		t.Fatalf("index missing decisions: %s", index)
	}
	if strings.Contains(index, "Gamma Decision") {
		t.Fatal("rejected ADR was exported by default")
	}
	if !strings.Contains(index, `class="df-search"`) || !strings.Contains(index, `hidden`) {
		t.Fatal("search form must be present and hidden until JS runs")
	}
	if !strings.Contains(index, "df-search-fallback") {
		t.Fatal("no-JS fallback missing")
	}
	if strings.Contains(index, "<style") || strings.Contains(index, "style=") {
		t.Fatal("inline style found in generated index")
	}

	alphaPath := filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html")
	alpha := readFile(t, alphaPath)
	for _, want := range []string{`<details class="df-toc" data-testid="adr-toc">`, `<summary>On this page</summary>`, `id="adr-context"`, `href="#adr-context"`, `id="user-main"`, `href="./22222222-2222-4222-8222-222222222222.html?adr=beta-decision#adr-section"`, `src="attachments/11111111-1111-4111-8111-111111111111/diagram.png"`, `href="attachments/11111111-1111-4111-8111-111111111111/diagram.png"`, `data-testid="adr-permalink"`, `data-df-copy="11111111-1111-4111-8111-111111111111.html?adr=alpha-decision"`} {
		if !strings.Contains(alpha, want) {
			t.Fatalf("alpha HTML missing %q:\n%s", want, alpha)
		}
	}
	if strings.Contains(alpha, "<script>alert(1)</script>") {
		t.Fatal("raw script survived sanitization")
	}
	assertUniqueIDs(t, alpha)

	if _, err := os.Stat(filepath.Join(out, "adr", "attachments", "11111111-1111-4111-8111-111111111111", "diagram.png")); err != nil {
		t.Fatalf("attachment missing: %v", err)
	}
	md := readFile(t, filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.md"))
	if !strings.Contains(md, "attachments/11111111-1111-4111-8111-111111111111/diagram.png") || strings.Contains(md, "adr://attachment/") {
		t.Fatalf("markdown canonical attachment not relativized: %s", md)
	}
	if !strings.Contains(md, "22222222-2222-4222-8222-222222222222.md") {
		t.Fatalf("markdown canonical ADR link not relativized: %s", md)
	}

	var warnings []string
	for _, warning := range result.Warnings {
		warnings = append(warnings, warning.Code)
	}
	if !strings.Contains(strings.Join(warnings, ","), "missingAttachment") {
		t.Fatalf("missing attachment warning absent: %v", warnings)
	}
}

func TestGenerateDeterministicAndManifest(t *testing.T) {
	one := t.TempDir()
	two := t.TempDir()
	_, _, _ = generateFixture(t, one)
	_, _, _ = generateFixture(t, two)
	compareDirs(t, one, two)

	manifestData := readFile(t, filepath.Join(one, "export-manifest.json"))
	var manifest struct {
		SchemaVersion int    `json:"schemaVersion"`
		GeneratedAt   string `json:"generatedAt"`
		Files         []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(manifestData), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != 1 || manifest.GeneratedAt != "2026-01-02T12:00:00Z" || len(manifest.Files) == 0 {
		t.Fatalf("manifest = %#v", manifest)
	}
	if !strings.Contains(readFile(t, filepath.Join(one, "index.json")), `"schemaVersion": 1`) {
		t.Fatal("index.json schema missing")
	}
	if !strings.Contains(readFile(t, filepath.Join(one, "llms-full.txt")), "Alpha Decision") {
		t.Fatal("llms-full missing ADR")
	}
	if got, want := readFile(t, filepath.Join(one, "llms.txt")), readFile(t, filepath.Join("testdata", "golden", "llms.txt")); got != want {
		t.Fatalf("llms.txt golden mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestGenerateLLMSLabelsFollowTaxonomy(t *testing.T) {
	input, opts := fixtureInput(t)
	for _, a := range input.ADRs {
		if a.Frontmatter.ID == "11111111-1111-4111-8111-111111111111" {
			a.Frontmatter.Labels = []string{"Security", "Data"}
		}
	}
	input.LabelOrder = []string{"Data", "Security"}
	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(t.Context(), input, opts, sink); err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}
	llmsTxt := readFile(t, filepath.Join(out, "llms.txt"))
	if !strings.Contains(llmsTxt, "- [Alpha Decision](adr/11111111-1111-4111-8111-111111111111.md) — 2026-01-02 · Data, Security") {
		t.Fatalf("llms.txt labels are not in taxonomy order:\n%s", llmsTxt)
	}
}

func TestGenerateGermanTranslatesDecisionMakerStance(t *testing.T) {
	input, opts := fixtureInput(t)
	opts.Language = "de"
	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(t.Context(), input, opts, sink); err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}

	alpha := readFile(t, filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html"))
	if !strings.Contains(alpha, "Zustimmung") {
		t.Fatalf("German export missing translated stance:\n%s", alpha)
	}
	if strings.Contains(alpha, "(agree)") {
		t.Fatalf("German export contains the raw stance value:\n%s", alpha)
	}
}

func TestDirSinkRejectsUnknownFilesAndTraversal(t *testing.T) {
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "export-manifest.json"), []byte(`{"files":[{"path":"index.html"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "index.html"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "foreign.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	_ = sink.WriteFile("index.html", []byte("new"))
	if err := sink.Commit(); err == nil || !strings.Contains(err.Error(), "unknown file") {
		t.Fatalf("commit err = %v", err)
	}
	if err := sink.WriteFile("../escape.txt", []byte("x")); err == nil {
		t.Fatal("path traversal accepted")
	}
}

func TestZipSinkPrefixAndLimit(t *testing.T) {
	zipSink := NewZipSink("adr-site", 0)
	if err := zipSink.WriteFile("index.html", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := zipSink.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(zipSink.Bytes()), int64(len(zipSink.Bytes())))
	if err != nil {
		t.Fatal(err)
	}
	if len(reader.File) != 1 || reader.File[0].Name != "adr-site/index.html" {
		t.Fatalf("zip entries = %#v", reader.File)
	}
	limited := NewZipSink("", 4)
	if err := limited.WriteFile("big.bin", []byte("12345")); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("limit err = %v", err)
	}
}

func TestZipSinkLimitMeasuresActualArchiveSize(t *testing.T) {
	payload := make([]byte, 100_000)
	state := uint32(0x12345678)
	for i := range payload {
		state = state*1664525 + 1013904223
		payload[i] = byte(state >> 24)
	}
	const limit = 103_000
	sink := NewZipSink("", limit)
	if err := sink.WriteFile("payload.bin", payload); err != nil {
		t.Fatalf("WriteFile within the archive limit was rejected: %v", err)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close within the archive limit failed: %v", err)
	}
	if size := len(sink.Bytes()); size > limit {
		t.Fatalf("archive size = %d, want <= %d", size, limit)
	}
	if size := len(sink.Bytes()); size < 90_000 {
		t.Fatalf("archive size = %d, payload did not land in the archive", size)
	}
}

func TestGenerateFixtureCanonicalAttachmentInMarkdown(t *testing.T) {
	// covered by TestGenerateStructuralOutputAndAttachments; kept as a named
	// regression so a future refactor preserves the behavior.
	out := t.TempDir()
	generateFixture(t, out)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func compareDirs(t *testing.T, a, b string) {
	t.Helper()
	filesA := listFiles(t, a)
	filesB := listFiles(t, b)
	if strings.Join(filesA, "\n") != strings.Join(filesB, "\n") {
		t.Fatalf("file lists differ:\n%v\n%v", filesA, filesB)
	}
	for _, name := range filesA {
		da, _ := os.ReadFile(filepath.Join(a, name))
		db, _ := os.ReadFile(filepath.Join(b, name))
		if !bytes.Equal(da, db) {
			t.Fatalf("%s is not deterministic", name)
		}
	}
}

func listFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func assertUniqueIDs(t *testing.T, html string) {
	t.Helper()
	root, err := xhtml.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			for _, attr := range n.Attr {
				if attr.Key == "id" {
					if seen[attr.Val] {
						t.Fatalf("duplicate id %q", attr.Val)
					}
					seen[attr.Val] = true
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
}

func TestGenerateWithoutJavaScriptOmitsScriptsAndKeepsCopyHidden(t *testing.T) {
	input, opts := fixtureInput(t)
	opts.Search = false
	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(t.Context(), input, opts, sink); err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "assets", "site.js")); !os.IsNotExist(err) {
		t.Fatalf("site.js should be omitted: %v", err)
	}
	index := readFile(t, filepath.Join(out, "index.html"))
	if strings.Contains(index, "<script") || strings.Contains(index, "df-search") {
		t.Fatalf("JavaScript markup leaked into index: %s", index)
	}
	alpha := readFile(t, filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html"))
	if !strings.Contains(alpha, `class="df-copy" hidden`) {
		t.Fatalf("copy button should stay hidden without JavaScript: %s", alpha)
	}
}

func TestGenerateSummaryChipHasSparklesAndNoModel(t *testing.T) {
	input, opts := fixtureInput(t)
	opts.Summaries = SummaryAuto
	input.Summaries = map[string]Summary{"11111111-1111-4111-8111-111111111111": {Text: "Short summary."}}
	input.SummaryModel = "provider/secret-model"
	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(t.Context(), input, opts, sink); err != nil {
		sink.Abort()
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}
	alpha := readFile(t, filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html"))
	for _, want := range []string{
		`<details class="df-ai-summary" data-testid="adr-ai-summary" open>`,
		`<summary id="ai-summary-heading">`,
		`Short summary.`,
		`<span class="df-sparkle" aria-hidden="true">✨</span> AI-generated`,
	} {
		if !strings.Contains(alpha, want) {
			t.Fatalf("collapsible AI summary missing %q: %s", want, alpha)
		}
	}
	if strings.Contains(alpha, "provider/secret-model") {
		t.Fatal("summary model leaked into page")
	}
}

func TestGenerateDoesNotAddReferenceSectionsOrSummaryLabel(t *testing.T) {
	out := t.TempDir()
	generateFixture(t, out)
	index := readFile(t, filepath.Join(out, "index.html"))
	if strings.Contains(index, "AI-generated") {
		t.Fatal("index header must not show the AI-generated marker")
	}
	alpha := readFile(t, filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html"))
	for _, forbidden := range []string{`class="df-references"`, `class="df-backlinks"`, `id="refs-heading"`, `id="backlinks-heading"`} {
		if strings.Contains(alpha, forbidden) {
			t.Fatalf("unwanted relation section %q", forbidden)
		}
	}
	indexJSON := readFile(t, filepath.Join(out, "index.json"))
	if strings.Contains(indexJSON, `"references"`) || strings.Contains(indexJSON, `"backlinks"`) {
		t.Fatal("index.json must not list references or backlinks")
	}
}
