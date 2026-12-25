package export

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
)

func linkDirectoryForExportTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	// Windows blocks symlinks without administrator or Developer Mode, but
	// directory junctions are available to normal users and Go follows them.
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("directory symlinks and junctions are unavailable: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func symlinkedAttachmentFixture(t *testing.T) (Input, Options) {
	t.Helper()
	base := t.TempDir()
	adrDir := filepath.Join(base, "corpus")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(adrDir, adr.AttachmentsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "diagram.png"), []byte("PNG-OUTSIDE-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForExportTest(t, outside, filepath.Join(adrDir, adr.AttachmentsDirName, printAlphaID))

	a := &adr.ADR{
		Frontmatter: adr.Frontmatter{ID: printAlphaID, Status: "accepted", Date: "2026-01-02"},
		Title:       "Linked Attachment",
		Body:        "## Context\n\n![diagram](attachments/" + printAlphaID + "/diagram.png)\n",
	}
	data, err := adrstore.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(adrDir, adr.CanonicalFilename(a))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err := adr.ParseBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	filenames := map[string]string{strings.ToLower(filepath.Base(path)): printAlphaID}
	return Input{
		AdrDir: adrDir, ADRs: []*adr.ADR{parsed}, Paths: map[string]string{printAlphaID: path},
		Graph: adr.BuildReferenceGraph([]*adr.ADR{parsed}, filenames),
	}, Options{
		Title: "Symlink Export", Language: "en", Summaries: SummaryOff,
		Statuses: []string{"accepted"}, Now: fixtureNow,
	}
}

func TestGenerateDoesNotExportSymlinkedAttachmentDirectory(t *testing.T) {
	input, opts := symlinkedAttachmentFixture(t)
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
	exported := filepath.Join(out, "adr", "attachments", printAlphaID, "diagram.png")
	if data, statErr := os.ReadFile(exported); statErr == nil {
		t.Fatalf("Generate exported a file through a symlinked attachments directory: %q", data)
	}
	if !hasWarning(result.Warnings, "missingAttachment") {
		t.Fatalf("warnings = %+v, want missingAttachment", result.Warnings)
	}
}

func TestGeneratePrintDoesNotInlineSymlinkedAttachmentDirectory(t *testing.T) {
	input, opts := symlinkedAttachmentFixture(t)
	html, result, err := GeneratePrint(t.Context(), input, opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), "data:image/png") || strings.Contains(string(html), "PNG-OUTSIDE-SECRET") {
		t.Fatalf("GeneratePrint inlined a file through a symlinked attachments directory")
	}
	if !hasWarning(result.Warnings, "missingAttachment") {
		t.Fatalf("warnings = %+v, want missingAttachment", result.Warnings)
	}
}
