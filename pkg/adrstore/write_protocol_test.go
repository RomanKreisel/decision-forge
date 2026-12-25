package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func seedADR(t *testing.T, repo *FSAdrRepository, id, title, body string) *adrdom.ADR {
	t.Helper()
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: id, Status: "proposed", Date: "2026-11-18"},
		Title:       title,
		Body:        body,
	}
	if _, err := repo.Create(a); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return a
}

func TestUpdate_StaleETagLeavesBytesUntouched(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "First", "## Context\n\nOld.\n")

	path := filepath.Join(dir, "first_11111111-1111-4111-8111-111111111111.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	updated := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: "11111111-1111-4111-8111-111111111111", Status: "accepted", Date: "2026-11-18"},
		Title:       "First",
		Body:        "## Context\n\nNew.\n",
	}
	_, _, err = repo.Update(updated.Frontmatter.ID, updated, "deadbeef")
	var conflict *adrdom.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("Update error = %v, want *ConflictError", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("stale update changed bytes")
	}
}

func TestUpdate_MissingETagIsRejected(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "First", "Body.\n")

	updated := &adrdom.ADR{Frontmatter: adrdom.Frontmatter{ID: "11111111-1111-4111-8111-111111111111", Date: "2026-11-18"}, Title: "First", Body: "changed\n"}
	if _, _, err := repo.Update(updated.Frontmatter.ID, updated, ""); !errors.Is(err, adrdom.ErrPreconditionRequired) {
		t.Fatalf("error = %v, want ErrPreconditionRequired", err)
	}
}

func TestUpdate_ExternalWriteInsideReplaceWindowIsDocumentedLoss(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "First", "Old.\n")
	path := filepath.Join(dir, "first_11111111-1111-4111-8111-111111111111.md")
	_, etag, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}

	restore := fsutil.SetBeforeReplaceHookForTest(func(string) {
		// The external write lands after the final hash check, inside the
		// residual CAS window. Without locks the design cannot prevent this;
		// the test asserts the documented limit instead of a recovery.
		_ = os.WriteFile(path, []byte("external"), 0o644)
	})
	defer restore()

	updated := &adrdom.ADR{Frontmatter: adrdom.Frontmatter{ID: "11111111-1111-4111-8111-111111111111", Date: "2026-11-18"}, Title: "First", Body: "New.\n"}
	if _, _, err := repo.Update(updated.Frontmatter.ID, updated, etag); err != nil {
		t.Fatalf("Update: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "external") {
		t.Errorf("unexpected 412 path: external bytes survived")
	}
}

func TestCreate_RejectsDuplicateUUIDAndTitle(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "First", "Body.\n")

	other := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: "11111111-1111-4111-8111-111111111111", Status: "proposed", Date: "2026-11-18"},
		Title:       "Second",
		Body:        "Body.\n",
	}
	var duplicate *adrdom.ErrDuplicateIdentity
	if _, err := repo.Create(other); !errors.As(err, &duplicate) {
		t.Fatalf("duplicate UUID error = %v, want *ErrDuplicateIdentity", err)
	}

	otherID := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: "22222222-2222-4222-8222-222222222222", Status: "proposed", Date: "2026-11-18"},
		Title:       "First",
		Body:        "Body.\n",
	}
	if _, err := repo.Create(otherID); !errors.As(err, &duplicate) {
		t.Fatalf("duplicate title error = %v, want *ErrDuplicateIdentity", err)
	}
}

func TestGetByUUID_AmbiguousCorpusIsAnError(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "First", "Body.\n")
	// A copy with the same id but a different title and filename.
	copied := filepath.Join(dir, "copy_11111111-1111-4111-8111-111111111111.md")
	original, err := os.ReadFile(filepath.Join(dir, "first_11111111-1111-4111-8111-111111111111.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, original, 0o644); err != nil {
		t.Fatal(err)
	}
	// The repository trusts its metadata snapshot until a watcher hint or
	// explicit reload; apply the external addition before reading.
	repo.Invalidate()

	var ambiguous *adrdom.ErrAmbiguousID
	if _, _, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111"); !errors.As(err, &ambiguous) {
		t.Fatalf("error = %v, want *ErrAmbiguousID", err)
	}
}

func TestLoadWithDiagnostics_ReportsUnusableEntries(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "First", "Body.\n")
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.md"), []byte("no frontmatter"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("---\nstatus: proposed\n---\n\n# Notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo.Invalidate()

	adrs, diagnostics, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("LoadWithDiagnostics: %v", err)
	}
	if len(adrs) != 2 {
		t.Errorf("adrs = %d, want 2 (the valid ADR and the id-less note)", len(adrs))
	}
	kinds := map[adrdom.DiagnosticKind]int{}
	for _, d := range diagnostics {
		kinds[d.Kind]++
	}
	if kinds[adrdom.DiagnosticSubdirectory] != 1 || kinds[adrdom.DiagnosticUnparseable] != 1 || kinds[adrdom.DiagnosticNonADRFile] != 1 {
		t.Errorf("diagnostics = %+v, want one of each kind", diagnostics)
	}
}

func TestUpdate_PreservesUnknownKeysCommentsCRLFAndBOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "first_11111111-1111-4111-8111-111111111111.md")
	content := "\uFEFF---\r\nid: 11111111-1111-4111-8111-111111111111\r\nstatus: proposed\r\n# keep this comment\r\ncustomField: external-value\r\ndate: 2026-11-18\r\n---\r\n\r\n# First\r\n\r\nOld body.\r\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := NewFSAdrRepository(dir)
	_, etag, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}
	updated := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: "11111111-1111-4111-8111-111111111111", Status: "accepted", Date: "2026-11-18"},
		Title:       "First",
		Body:        "New body.\n",
	}
	if _, _, err := repo.Update(updated.Frontmatter.ID, updated, etag); err != nil {
		t.Fatalf("Update: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"\uFEFF", "customField: external-value", "# keep this comment", "status: accepted", "New body."} {
		if !strings.Contains(text, want) {
			t.Errorf("saved file lost %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "\r\n") < 5 {
		t.Errorf("line endings were normalized away:\n%q", text)
	}

	// The second write must be byte-identical: preservation normalizes once.
	_, etag2, err := repo.GetByUUID(updated.Frontmatter.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Update(updated.Frontmatter.ID, updated, etag2); err != nil {
		t.Fatalf("second Update: %v", err)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != text {
		t.Errorf("second write was not byte-identical:\n--- first ---\n%q\n--- second ---\n%q", text, again)
	}
}

func TestGeneration_IsProcessWide(t *testing.T) {
	first := NewFSAdrRepository(t.TempDir())
	second := NewFSAdrRepository(t.TempDir())
	start := first.Generation()
	if _, _, err := first.LoadWithDiagnostics(); err != nil {
		t.Fatal(err)
	}
	afterFirst := first.Generation()
	if _, _, err := second.LoadWithDiagnostics(); err != nil {
		t.Fatal(err)
	}
	if second.Generation() <= afterFirst || afterFirst <= start {
		t.Fatalf("generation must keep increasing across repositories: %d -> %d -> %d", start, afterFirst, second.Generation())
	}
}
