package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryRestoreAndStampHelpers(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const id = "11111111-1111-4111-8111-111111111111"
	a := coverageADR(id, "Restore Decision", "## Context\n\nOriginal.\n")
	created, err := repo.Create(a)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	originalBytes, err := Marshal(created)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := adrdom.ParseBytes(originalBytes)
	if err != nil || parsed.Frontmatter.ID != id {
		t.Fatalf("ParseBytes(Marshal) = %+v, err=%v", parsed, err)
	}
	_, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	updated := *created
	updated.Body = "## Context\n\nChanged.\n"
	_, newETag, err := repo.Update(id, &updated, etag)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, err := repo.Restore(id, originalBytes, ""); !errors.Is(err, adrdom.ErrPreconditionRequired) {
		t.Fatalf("Restore without If-Match = %v, want ErrPreconditionRequired", err)
	}
	if _, err := repo.Restore(id, []byte("not an ADR"), newETag); err == nil || !strings.Contains(err.Error(), "parse ADR") {
		t.Fatalf("Restore malformed = %v", err)
	}
	other := coverageADR("22222222-2222-4222-8222-222222222222", "Other", "Body")
	otherBytes, err := Marshal(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Restore(id, otherBytes, newETag); err == nil || !strings.Contains(err.Error(), "belongs to") {
		t.Fatalf("Restore wrong id = %v", err)
	}
	restoredETag, err := repo.Restore(id, originalBytes, newETag)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if restoredETag == "" {
		t.Fatal("Restore returned an empty ETag")
	}
	restored, _, err := repo.GetByUUID(id)
	if err != nil || !strings.Contains(restored.Body, "Original.") {
		t.Fatalf("restored = %+v, err=%v", restored, err)
	}
	missing := coverageADR("99999999-9999-4999-8999-999999999999", "Missing", "Body")
	missingBytes, err := Marshal(missing)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Restore("99999999-9999-4999-8999-999999999999", missingBytes, restoredETag); !errors.Is(err, adrdom.ErrNotFound) {
		t.Fatalf("Restore missing = %v, want ErrNotFound", err)
	}

	repo.Invalidate()
	if repo.Dir() != dir {
		t.Fatalf("Dir = %q, want %q", repo.Dir(), dir)
	}
}

func TestRepositoryRecreateAndRestorePath(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const id = "11111111-1111-4111-8111-111111111111"
	a := coverageADR(id, "Recreate Decision", "## Context\n\nBody.\n")
	if _, err := repo.Create(a); err != nil {
		t.Fatalf("Create: %v", err)
	}
	filename, err := repo.Filename(id)
	if err != nil {
		t.Fatalf("Filename: %v", err)
	}
	path := filepath.Join(dir, filename)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	_, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(id, etag); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if _, err := repo.Recreate(id, filepath.Base(path), data); err != nil {
		t.Fatalf("Recreate: %v", err)
	}
	restored, _, err := repo.GetByUUID(id)
	if err != nil || restored.Title != "Recreate Decision" {
		t.Fatalf("recreated = %+v, err=%v", restored, err)
	}
	if _, err := repo.Recreate(id, filepath.Base(path), data); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
		t.Fatalf("duplicate Recreate = %v, want ErrDuplicateIdentity", err)
	}
	if _, err := repo.Recreate(id, filepath.Base(path), []byte("not an ADR")); err == nil || !strings.Contains(err.Error(), "parse ADR") {
		t.Fatalf("malformed Recreate = %v", err)
	}
	other := coverageADR("22222222-2222-4222-8222-222222222222", "Other", "Body")
	otherBytes, err := Marshal(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Recreate(id, filepath.Base(path), otherBytes); err == nil || !strings.Contains(err.Error(), "belongs to") {
		t.Fatalf("wrong-id Recreate = %v", err)
	}

	// RestorePath keeps a recorded valid filename (even with a stale slug) and
	// otherwise falls back to the canonical title filename.
	recorded := "stale-title_" + id + ".md"
	got, err := repo.RestorePath(recorded, a)
	if err != nil || filepath.Base(got) != recorded {
		t.Fatalf("RestorePath(valid) = %q, %v", got, err)
	}
	fallback, err := repo.RestorePath("unrelated.md", a)
	if err != nil || filepath.Base(fallback) != adrdom.CanonicalFilename(a) {
		t.Fatalf("RestorePath(fallback) = %q, %v", fallback, err)
	}
	invalid := coverageADR(id, "!!!", "Body")
	if _, err := repo.RestorePath("unrelated.md", invalid); err == nil {
		t.Fatal("RestorePath accepted a title with no filename slug")
	}
}
