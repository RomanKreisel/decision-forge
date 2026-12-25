package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"
)

func TestUUIDVersion(t *testing.T) {
	tests := []struct {
		id   string
		want int
	}{
		{"11111111-1111-4111-8111-111111111111", 4},
		{"11111111-1111-7111-8111-111111111111", 7},
	}
	for _, test := range tests {
		if got := adrdom.UUIDVersion(uuid.MustParse(test.id)); got != test.want {
			t.Errorf("UUIDVersion(%q) = %d, want %d", test.id, got, test.want)
		}
	}
}

func TestEnsureWritableCorpus_Classification(t *testing.T) {
	dir := t.TempDir()
	titleMismatch := filepath.Join(dir, "old-slug_11111111-1111-4111-8111-111111111111.md")
	writeFile(t, titleMismatch, "11111111-1111-4111-8111-111111111111", "Different Title")
	repo := NewFSAdrRepository(dir)
	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}
	if err := EnsureWritableCorpus(entries); err != nil {
		t.Fatalf("title mismatch must be repairable, got %v", err)
	}

	uuidMismatch := filepath.Join(dir, "wrong-uuid_22222222-2222-4222-8222-222222222222.md")
	writeFile(t, uuidMismatch, "33333333-3333-4333-8333-333333333333", "Wrong UUID")
	// External edits are observed after the cache is invalidated (watcher or
	// manual refresh); the resident metadata index trusts its snapshot.
	repo.Invalidate()
	entries, err = repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}
	var damaged *adrdom.ErrIdentityDamaged
	if err := EnsureWritableCorpus(entries); !errors.As(err, &damaged) {
		t.Fatalf("filename UUID mismatch must be refused, got %v", err)
	}

	if err := os.Remove(uuidMismatch); err != nil {
		t.Fatal(err)
	}
	badName := filepath.Join(dir, "not canonical_44444444-4444-4444-8444-444444444444.md")
	writeFile(t, badName, "44444444-4444-4444-8444-444444444444", "Bad Name")
	repo.Invalidate()
	entries, err = repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}
	if err := EnsureWritableCorpus(entries); !errors.As(err, &damaged) {
		t.Fatalf("non-conventional filename must be refused, got %v", err)
	}
}

func TestFixCorpus_RenamesAndRewritesByUUID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	const targetID = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	target, etag, err := repo.GetByUUID(targetID)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	retitled := *target
	retitled.Title = "Go Everywhere"
	if _, _, err := repo.Update(targetID, &retitled, etag); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go-for-backend-and-cli_"+targetID+".md")); err != nil {
		t.Fatalf("content-only update must keep the filename: %v", err)
	}

	// Point another ADR at the target by its old filename and supersede link.
	sourcePath := filepath.Join(dir, "angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md")
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(data), "## Context", "See [the target](go-for-backend-and-cli_"+targetID+".md).\n\n## Context", 1)
	if err := os.WriteFile(sourcePath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := repo.FixCorpus(adrdom.FixOptions{})
	if err != nil {
		t.Fatalf("FixCorpus: %v", err)
	}
	if len(report.Renamed) != 1 || report.Renamed[0].To != "go-everywhere_"+targetID+".md" {
		t.Fatalf("renamed = %+v", report.Renamed)
	}
	rewritten, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rewritten), "go-everywhere_"+targetID+".md") {
		t.Fatalf("source link not rewritten:\n%s", rewritten)
	}
	if _, err := os.Stat(filepath.Join(dir, "go-for-backend-and-cli_"+targetID+".md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old file should be gone, stat = %v", err)
	}

	// Idempotent: the second run changes nothing.
	second, err := repo.FixCorpus(adrdom.FixOptions{})
	if err != nil {
		t.Fatalf("second FixCorpus: %v", err)
	}
	if !second.Empty() {
		t.Fatalf("fixer must be idempotent, got %+v", second)
	}

	// README is not an ADR and is never rewritten.
	readme := filepath.Join(dir, "README.md")
	before, _ := os.ReadFile(readme)
	if err := os.WriteFile(readme, append(before, []byte("\n[broken](missing_11111111-1111-4111-8111-111111111111.md)\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FixCorpus(adrdom.FixOptions{}); err != nil {
		t.Fatalf("FixCorpus with README: %v", err)
	}
	after, _ := os.ReadFile(readme)
	if !strings.Contains(string(after), "missing_11111111-1111-4111-8111-111111111111.md") {
		t.Fatalf("README must not be rewritten:\n%s", after)
	}
}

func TestFixCorpus_RefusesIdentityDamageWithoutWriting(t *testing.T) {
	dir := setupOrgDir(t)
	broken := filepath.Join(dir, "go-everywhere_11111111-1111-4111-8111-111111111111.md")
	writeFile(t, broken, "22222222-2222-4222-8222-222222222222", "Mismatched")
	repo := NewFSAdrRepository(dir)
	before, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FixCorpus(adrdom.FixOptions{}); err == nil {
		t.Fatal("expected the identity guard to refuse the fix")
	}
	after, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("identity guard wrote files: %d -> %d", len(before), len(after))
	}
}

func writeFile(t *testing.T, path, id, title string) {
	t.Helper()
	content := "---\nid: \"" + id + "\"\nstatus: \"accepted\"\nsupersededBy: \"\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Roman\"\n    email: \"mail@example.com\"\n\n---\n\n# " + title + "\n\n## Context\n\nText.\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
