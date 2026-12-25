package adrstore

import (
	"errors"
	"fmt"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
)

var _ adrdom.AdrRepository = (*FSAdrRepository)(nil)
var _ FSAdrOps = (*FSAdrRepository)(nil)

func TestNewFSAdrRepository(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	if repo == nil {
		t.Fatal("NewFSAdrRepository returned nil")
	}
	if repo.dir != dir {
		t.Errorf("dir = %q, want %q", repo.dir, dir)
	}
}

func TestFSAdrRepository_All(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	if len(adrs) != 4 {
		t.Errorf("len(adrs) = %d, want 4", len(adrs))
	}

	for _, a := range adrs {
		if a.Frontmatter.ID == "" {
			t.Error("ADR has empty ID")
		}
		if a.Title == "" {
			t.Error("ADR has empty Title")
		}
	}
}

func TestFSAdrRepository_AllWithPaths(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	if len(entries) != 4 {
		t.Errorf("len(entries) = %d, want 4", len(entries))
	}

	for _, e := range entries {
		if e.Frontmatter.ID == "" {
			t.Error("FSAdr has empty ID")
		}
		if e.Title == "" {
			t.Error("FSAdr has empty Title")
		}
		if e.Path == "" {
			t.Error("FSAdr has empty Path")
		}
	}
}

func TestFSAdrRepository_All_SkipsREADME(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	for _, e := range entries {
		if strings.HasSuffix(e.Path, "README.md") {
			t.Error("All should skip README.md")
		}
	}
}

func TestFSAdrRepository_All_SkipsNonMarkdown(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("some notes"), 0644)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	for _, e := range entries {
		if strings.HasSuffix(e.Path, ".txt") {
			t.Error("All should skip non-.md files")
		}
	}
}

func TestFSAdrRepository_GetByUUID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adr, etag, err := repo.GetByUUID("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b")
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}

	if adr.Frontmatter.ID != "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b" {
		t.Errorf("ID = %q", adr.Frontmatter.ID)
	}
	if adr.Title != "Go for Backend and CLI" {
		t.Errorf("Title = %q", adr.Title)
	}
	if etag == "" {
		t.Error("ETag is empty")
	}
}

func TestFSAdrRepository_GetByUUID_NotFound(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	_, _, err := repo.GetByUUID("00000000-0000-0000-0000-000000000000")
	if err == nil {
		t.Fatal("expected error for non-existent UUID")
	}
	if !errors.Is(err, adrdom.ErrNotFound) {
		t.Errorf("error = %v, want wrapped ErrNotFound", err)
	}
}

func TestFSAdrRepository_Create(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	adr := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "proposed",
			Date:   "2026-06-22",
			DecisionMakers: []adrdom.RoleMember{
				{Name: "Test User", Email: "test@example.com"},
			},
		},
		Title: "Test Decision",
		Body:  "## Context\n\nTest context.\n",
	}

	created, err := repo.Create(adr)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	createdPath, err := repo.FilePath(created.Frontmatter.ID)
	if err != nil {
		t.Fatalf("FilePath: %v", err)
	}

	if createdPath == "" {
		t.Error("created ADR has empty path")
	}

	if _, err := os.Stat(createdPath); err != nil {
		t.Errorf("file not created: %v", err)
	}

	filename := filepath.Base(createdPath)
	if !strings.HasPrefix(filename, "test-decision_") {
		t.Errorf("filename = %q, want prefix 'test-decision_'", filename)
	}
	if !strings.HasSuffix(filename, ".md") {
		t.Errorf("filename = %q, want suffix '.md'", filename)
	}
}

func TestFSAdrRepository_Create_AlreadyExists(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	adr := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "proposed",
			Date:   "2026-06-22",
		},
		Title: "Test Decision",
		Body:  "## Context\n\nTest.\n",
	}

	if _, err := repo.Create(adr); err != nil {
		t.Fatalf("first Create: %v", err)
	}

	if _, err := repo.Create(adr); err == nil {
		t.Fatal("expected error for duplicate create")
	} else {
		var duplicate *adrdom.ErrDuplicateIdentity
		if !errors.As(err, &duplicate) {
			t.Errorf("error = %v, want *ErrDuplicateIdentity (409)", err)
		}
	}
}

func TestFSAdrRepository_Create_EmptyTitle(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	adr := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "proposed",
			Date:   "2026-06-22",
		},
		Title: "!!!",
		Body:  "## Context\n\nTest.\n",
	}

	if _, err := repo.Create(adr); err == nil {
		t.Fatal("expected error for title that produces empty kebab")
	}
}

func TestFSAdrRepository_Create_WithTemplate(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	rendered := adrtemplate.Render(adrtemplate.Content, []adrtemplate.Replacement{
		{Token: "<uuid-v4>", Value: "22222222-2222-4222-8222-222222222222"},
		{Token: "<concise statement of what was decided>", Value: "Use Go for Backend"},
		{Token: "<status>", Value: "proposed"},
		{Token: "<YYYY-MM-DD>", Value: "2026-06-22"},
	})

	adr, err := adrdom.ParseBytes(rendered)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	created, err := repo.Create(adr)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	createdPath, err := repo.FilePath(created.Frontmatter.ID)
	if err != nil {
		t.Fatalf("FilePath: %v", err)
	}

	data, err := os.ReadFile(createdPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	content := string(data)
	if strings.Contains(content, "<uuid-v4>") {
		t.Error("content still contains <uuid-v4> placeholder")
	}
	if !strings.Contains(content, "Use Go for Backend") {
		t.Error("content missing title")
	}
}

func TestFSAdrRepository_ResolveByUUIDPrefix(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adr, err := repo.ResolveByUUIDPrefix("8a")
	if err != nil {
		t.Fatalf("ResolveByUUIDPrefix: %v", err)
	}

	if adr.Frontmatter.ID != "8a0de2ea-df9c-42b1-9d8f-a018989b425f" {
		t.Errorf("ID = %q", adr.Frontmatter.ID)
	}
	if adr.Title != "Angular with Signals for Frontend" {
		t.Errorf("Title = %q", adr.Title)
	}
}

func TestFSAdrRepository_ResolveByUUIDPrefix_FullUUID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adr, err := repo.ResolveByUUIDPrefix("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b")
	if err != nil {
		t.Fatalf("ResolveByUUIDPrefix: %v", err)
	}

	if adr.Frontmatter.ID != "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b" {
		t.Errorf("ID = %q", adr.Frontmatter.ID)
	}
}

func TestFSAdrRepository_ResolveByUUIDPrefix_Ambiguous(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	_, err := repo.ResolveByUUIDPrefix("1")
	if err == nil {
		t.Fatal("expected error for ambiguous prefix")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("error = %q, want 'ambiguous'", err.Error())
	}
}

func TestFSAdrRepository_ResolveByUUIDPrefix_NotFound(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	_, err := repo.ResolveByUUIDPrefix("zzz")
	if err == nil {
		t.Fatal("expected error for non-matching prefix")
	}
	if !strings.Contains(err.Error(), "no ADR") {
		t.Errorf("error = %q, want 'no ADR'", err.Error())
	}
}

func TestFSAdrRepository_ResolveByUUIDPrefix_CaseInsensitive(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adr, err := repo.ResolveByUUIDPrefix("8A")
	if err != nil {
		t.Fatalf("ResolveByUUIDPrefix: %v", err)
	}

	if adr.Frontmatter.ID != "8a0de2ea-df9c-42b1-9d8f-a018989b425f" {
		t.Errorf("ID = %q", adr.Frontmatter.ID)
	}
}

func TestFSAdrRepository_FilePath(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	path, err := repo.FilePath("8a0de2ea-df9c-42b1-9d8f-a018989b425f")
	if err != nil {
		t.Fatalf("FilePath: %v", err)
	}

	expected := filepath.Join(dir, "angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md")
	if path != expected {
		t.Errorf("path = %q, want %q", path, expected)
	}
}

func TestFSAdrRepository_FilePath_NotFound(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	_, err := repo.FilePath("00000000-0000-0000-0000-000000000000")
	if err == nil {
		t.Fatal("expected error for non-existent UUID")
	}
}

func TestFSAdrRepository_Filename(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	filename, err := repo.Filename("8a0de2ea-df9c-42b1-9d8f-a018989b425f")
	if err != nil {
		t.Fatalf("Filename: %v", err)
	}

	expected := "angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md"
	if filename != expected {
		t.Errorf("filename = %q, want %q", filename, expected)
	}
}

func TestFSAdrRepository_ValidateFilename(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	tests := []struct {
		filename string
		wantErr  bool
	}{
		{"go-for-backend-and-cli_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md", false},
		{"adr-structure-definition_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.md", false},
		{"a_00000000-0000-4000-8000-000000000000.md", false},
		{"README.md", true},
		{"organization-config.yml", true},
		{"adr-template.md", true},
		{"notes.md", true},
		{"Go for Backend.md", true},
		{"no-uuid.md", true},
		{"uppercase_ABCDEF12-1234-4123-8123-123456789abc.md", true},
	}

	for _, tt := range tests {
		err := repo.ValidateFilename(tt.filename)
		if tt.wantErr && err == nil {
			t.Errorf("ValidateFilename(%q) succeeded, want error", tt.filename)
		}
		if !tt.wantErr && err != nil {
			t.Errorf("ValidateFilename(%q) failed: %v", tt.filename, err)
		}
	}
}

func TestFSAdrRepository_ValidateFilenameConsistency(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	t.Run("conforming filename with matching frontmatter", func(t *testing.T) {
		fsAdr := &FSAdr{
			ADR: adrdom.ADR{
				Frontmatter: adrdom.Frontmatter{
					ID: "11111111-1111-4111-8111-111111111111",
				},
				Title: "Test Decision",
			},
			Path: filepath.Join(dir, "test-decision_11111111-1111-4111-8111-111111111111.md"),
		}
		findings := repo.ValidateFilenameConsistency(fsAdr)
		if len(findings) != 0 {
			for _, f := range findings {
				t.Errorf("unexpected finding: %s", f.Message)
			}
		}
	})

	t.Run("conforming filename but frontmatter ID mismatch", func(t *testing.T) {
		fsAdr := &FSAdr{
			ADR: adrdom.ADR{
				Frontmatter: adrdom.Frontmatter{
					ID: "22222222-2222-4222-8222-222222222222",
				},
				Title: "Test Decision",
			},
			Path: filepath.Join(dir, "test-decision_11111111-1111-4111-8111-111111111111.md"),
		}
		findings := repo.ValidateFilenameConsistency(fsAdr)
		hasUUIDMismatch := false
		for _, f := range findings {
			if strings.Contains(f.Message, "filename UUID") {
				hasUUIDMismatch = true
			}
		}
		if !hasUUIDMismatch {
			t.Error("expected filename UUID mismatch finding")
		}
	})

	t.Run("non-conforming filename notes.md", func(t *testing.T) {
		fsAdr := &FSAdr{
			ADR: adrdom.ADR{
				Frontmatter: adrdom.Frontmatter{
					ID: "11111111-1111-4111-8111-111111111111",
				},
				Title: "Some Title",
			},
			Path: filepath.Join(dir, "notes.md"),
		}
		findings := repo.ValidateFilenameConsistency(fsAdr)
		hasConventionFinding := false
		hasKebabFinding := false
		for _, f := range findings {
			if strings.Contains(f.Message, "does not match ADR convention") {
				hasConventionFinding = true
			}
			if strings.Contains(f.Message, "filename title portion") {
				hasKebabFinding = true
			}
		}
		if !hasConventionFinding {
			t.Error("expected filename convention finding")
		}
		if hasKebabFinding {
			t.Error("should not have kebab finding for non-conforming filename without _")
		}
	})
}

func TestFSAdrRepository_Update_Success(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	uuid := "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	adr, etag, err := repo.GetByUUID(uuid)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}

	updated := &adrdom.ADR{
		Frontmatter: adr.Frontmatter,
		Title:       adr.Title,
		Body:        adr.Body + "\n\nUpdated content.\n",
	}

	result, newETag, err := repo.Update(uuid, updated, etag)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	if result.Body != updated.Body {
		t.Errorf("body = %q, want %q", result.Body, updated.Body)
	}
	if newETag == "" || newETag == etag {
		t.Error("new ETag should differ from old ETag")
	}
}

func TestFSAdrRepository_Update_Conflict(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	uuid := "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	adr, _, err := repo.GetByUUID(uuid)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}

	_, _, err = repo.Update(uuid, adr, adrdom.ETag("wrong-etag"))
	if err == nil {
		t.Fatal("expected ConflictError for mismatched ETag")
	}
	var conflict *adrdom.ConflictError
	if !errors.As(err, &conflict) {
		t.Errorf("error type = %T, want *ConflictError", err)
	}
	if conflict.UUID != uuid {
		t.Errorf("conflict.UUID = %q, want %q", conflict.UUID, uuid)
	}
}

func TestFSAdrRepository_Update_IDImmutable(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	uuid := "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	adr, etag, err := repo.GetByUUID(uuid)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}

	adr.Frontmatter.ID = "00000000-0000-0000-0000-000000000000"

	_, _, err = repo.Update(uuid, adr, etag)
	if err == nil {
		t.Fatal("expected error for changing id")
	}
	if !strings.Contains(err.Error(), "immutable") {
		t.Errorf("error = %q, want 'immutable'", err.Error())
	}
}

func TestFSAdrRepository_Update_TitleChange(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	uuid := "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	adr, etag, err := repo.GetByUUID(uuid)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	oldFilename := "go-for-backend-and-cli_" + uuid + ".md"
	cacheDir := filepath.Join(dir, ".embeddings")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("mkdir embeddings dir: %v", err)
	}
	cachePath := filepath.Join(cacheDir, oldFilename+".embedding.openai-text-embedding-3-small-abcd1234.json")
	if err := os.WriteFile(cachePath, []byte("cache"), 0o644); err != nil {
		t.Fatalf("write embedding sidecar: %v", err)
	}
	summaryDir := filepath.Join(dir, ".summaries")
	if err := os.MkdirAll(summaryDir, 0o755); err != nil {
		t.Fatalf("mkdir summaries dir: %v", err)
	}
	summaryPath := filepath.Join(summaryDir, oldFilename+".summary.openai-gpt-abcd1234.json")
	if err := os.WriteFile(summaryPath, []byte("summary"), 0o644); err != nil {
		t.Fatalf("write summary sidecar: %v", err)
	}

	adr.Title = "Renamed Decision"

	result, newETag, err := repo.Update(uuid, adr, etag)
	if err != nil {
		t.Fatalf("Update with title change: %v", err)
	}

	if result.Title != "Renamed Decision" {
		t.Errorf("title = %q, want 'Renamed Decision'", result.Title)
	}
	if newETag == "" {
		t.Error("new ETag is empty")
	}

	// A title change is content-only: the file keeps its name until the fixer
	// runs, so the sidecars stay valid.
	if _, err := os.Stat(filepath.Join(dir, oldFilename)); err != nil {
		t.Errorf("old file should still exist after an in-place title change: %v", err)
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Errorf("embedding sidecar should survive an in-place title change: %v", err)
	}
	if _, err := os.Stat(summaryPath); err != nil {
		t.Errorf("summary sidecar should survive an in-place title change: %v", err)
	}
	newFilename := "renamed-decision_" + uuid + ".md"
	if _, err := os.Stat(filepath.Join(dir, newFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("renamed file must not exist before the fixer runs, stat error = %v", err)
	}

	entryPath := filepath.Join(dir, oldFilename)
	data, err := os.ReadFile(entryPath)
	if err != nil {
		t.Fatalf("read updated file: %v", err)
	}
	parsed, err := adrdom.ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	findings := repo.ValidateFilenameConsistency(&FSAdr{ADR: *parsed, Path: entryPath})
	found := false
	for _, f := range findings {
		if f.Code == "filenameTitleMismatch" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected filenameTitleMismatch after title change, got %v", findings)
	}

	report, err := repo.FixCorpus(adrdom.FixOptions{})
	if err != nil {
		t.Fatalf("FixCorpus: %v", err)
	}
	if len(report.Renamed) != 1 || report.Renamed[0].To != newFilename {
		t.Fatalf("FixCorpus renamed = %+v, want %s", report.Renamed, newFilename)
	}
	if _, err := os.Stat(filepath.Join(dir, oldFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old file should be removed by the fixer, stat error = %v", err)
	}
	if _, err := os.Stat(cachePath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("embedding sidecar should be removed by the fixer, stat error = %v", err)
	}
	if _, err := os.Stat(summaryPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("summary sidecar should be removed by the fixer, stat error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, newFilename)); err != nil {
		t.Errorf("new file should exist after the fixer: %v", err)
	}
}

func TestFSAdrRepository_Delete_Success(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	uuid := "8a0de2ea-df9c-42b1-9d8f-a018989b425f"
	adrPath := filepath.Join(dir, "angular-with-signals-for-frontend_"+uuid+".md")
	cacheDir := filepath.Join(dir, ".embeddings")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("mkdir embeddings dir: %v", err)
	}
	cachePath := filepath.Join(cacheDir, filepath.Base(adrPath)+".embedding.openai-text-embedding-3-small-abcd1234.json")
	if err := os.WriteFile(cachePath, []byte("cache"), 0o644); err != nil {
		t.Fatalf("write embedding sidecar: %v", err)
	}
	summaryDir := filepath.Join(dir, ".summaries")
	if err := os.MkdirAll(summaryDir, 0o755); err != nil {
		t.Fatalf("mkdir summaries dir: %v", err)
	}
	summaryPath := filepath.Join(summaryDir, filepath.Base(adrPath)+".summary.openai-gpt-abcd1234.json")
	if err := os.WriteFile(summaryPath, []byte("summary"), 0o644); err != nil {
		t.Fatalf("write summary sidecar: %v", err)
	}
	_, etag, err := repo.GetByUUID(uuid)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}

	err = repo.Delete(uuid, etag)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, _, err = repo.GetByUUID(uuid)
	if err == nil {
		t.Error("ADR should not be found after Delete")
	}
	if _, err := os.Stat(cachePath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("embedding sidecar should be removed, stat error = %v", err)
	}
	if _, err := os.Stat(summaryPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("summary sidecar should be removed, stat error = %v", err)
	}
}

func TestFSAdrRepository_Delete_Conflict(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	uuid := "8a0de2ea-df9c-42b1-9d8f-a018989b425f"

	err := repo.Delete(uuid, adrdom.ETag("wrong-etag"))
	if err == nil {
		t.Fatal("expected ConflictError for mismatched ETag")
	}
	var conflict *adrdom.ConflictError
	if !errors.As(err, &conflict) {
		t.Errorf("error type = %T, want *ConflictError", err)
	}
}

func TestFSAdrRepository_Delete_NotFound(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	err := repo.Delete("00000000-0000-0000-0000-000000000000", adrdom.ETag("some-etag"))
	if err == nil {
		t.Fatal("expected error for non-existent ADR")
	}
	if !errors.Is(err, adrdom.ErrNotFound) {
		t.Errorf("error = %v, want wrapped ErrNotFound", err)
	}
}

func TestConflictError_ErrorsAs(t *testing.T) {
	t.Run("direct conflict", func(t *testing.T) {
		orig := &adrdom.ConflictError{UUID: "test-uuid"}
		var got *adrdom.ConflictError
		if !errors.As(orig, &got) {
			t.Fatal("errors.As should match *ConflictError")
		}
		if got.UUID != "test-uuid" {
			t.Errorf("UUID = %q, want 'test-uuid'", got.UUID)
		}
	})

	t.Run("wrapped via %w", func(t *testing.T) {
		inner := &adrdom.ConflictError{UUID: "wrapped-uuid"}
		err := fmt.Errorf("outer: %w", inner)
		var got *adrdom.ConflictError
		if !errors.As(err, &got) {
			t.Fatal("errors.As should unwrap %w and match *ConflictError")
		}
		if got.UUID != "wrapped-uuid" {
			t.Errorf("UUID = %q, want 'wrapped-uuid'", got.UUID)
		}
	})

	t.Run("errors.Is ErrUnsupported is false (I4 regression guard)", func(t *testing.T) {
		err := &adrdom.ConflictError{UUID: "regression-test"}
		if errors.Is(err, errors.ErrUnsupported) {
			t.Error("ConflictError should no longer unwrap to errors.ErrUnsupported (I4)")
		}
	})
}

func TestToKebab(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"Go for Backend and CLI", "go-for-backend-and-cli"},
		{"API Versioning: Date-based per Endpoint", "api-versioning-date-based-per-endpoint"},
		{"Angular with Signals for Frontend", "angular-with-signals-for-frontend"},
		{"CLI Scope and Local Server Pattern", "cli-scope-and-local-server-pattern"},
		{"  Leading and trailing spaces  ", "leading-and-trailing-spaces"},
		{"Multiple   Spaces", "multiple-spaces"},
		{"UPPER CASE", "upper-case"},
		{"MixedCaseString", "mixedcasestring"},
		{"Numbers 123 and Symbols !@#", "numbers-123-and-symbols"},
		{"---Leading dashes---", "leading-dashes"},
		{"Trailing-dashes---", "trailing-dashes"},
		{"", ""},
		{"!!!", ""},
		{"a", "a"},
		{"A B C", "a-b-c"},
	}

	for _, tc := range cases {
		got := adrdom.KebabCase(tc.input)
		if got != tc.want {
			t.Errorf("adrdom.KebabCase(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestToKebab_MatchesExistingFilenames(t *testing.T) {
	cases := []struct {
		title    string
		filename string
	}{
		{"Go for Backend and CLI", "go-for-backend-and-cli"},
		{"CLI Scope and Local Server Pattern", "cli-scope-and-local-server-pattern"},
		{"ADR Structure Definition", "adr-structure-definition"},
		{"API Versioning: Date-based per Endpoint", "api-versioning-date-based-per-endpoint"},
		{"Organization-based Isolation for ADR Workspaces", "organization-based-isolation-for-adr-workspaces"},
		{"UUID Version Policy", "uuid-version-policy"},
	}

	for _, tc := range cases {
		got := adrdom.KebabCase(tc.title)
		if got != tc.filename {
			t.Errorf("adrdom.KebabCase(%q) = %q, want %q", tc.title, got, tc.filename)
		}
	}
}

func TestSummarize(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	summaries := adrdom.Summarize(adrs)

	if len(summaries) != 4 {
		t.Fatalf("len(summaries) = %d, want 4", len(summaries))
	}

	for _, s := range summaries {
		if s.UUID == "" {
			t.Error("summary has empty UUID")
		}
		if s.ShortID == "" {
			t.Error("summary has empty ShortID")
		}
		if s.Title == "" {
			t.Error("summary has empty Title")
		}
	}
}

func TestSummarize_SortedByDate(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}

	summaries := adrdom.Summarize(adrs)

	if len(summaries) < 2 {
		t.Fatalf("need at least 2 summaries")
	}

	for i := 1; i < len(summaries); i++ {
		if summaries[i-1].Date < summaries[i].Date {
			t.Errorf("not sorted by date desc: %q < %q", summaries[i-1].Date, summaries[i].Date)
		}
	}
}

func TestFSAdrRepository_Create_NormalizesAdrBodyLinks(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const targetID = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	const newID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: newID, Status: "proposed", Date: "2026-11-01"},
		Title:       "New Decision",
		Body:        "See [Go](adr://" + targetID + "/stale.md).\n",
	}

	created, err := repo.Create(a)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := "See [Go](go-for-backend-and-cli_" + targetID + ".md).\n"
	if created.Body != want {
		t.Errorf("created body = %q, want %q", created.Body, want)
	}

	data, err := os.ReadFile(filepath.Join(dir, "new-decision_"+newID+".md"))
	if err != nil {
		t.Fatalf("read stored ADR: %v", err)
	}
	if !strings.Contains(string(data), want) {
		t.Errorf("stored body does not contain the relative link:\n%s", data)
	}
	if strings.Contains(string(data), "adr://") {
		t.Errorf("stored body must not contain adr://:\n%s", data)
	}
}

func TestFSAdrRepository_Update_NormalizesAdrBodyLinks(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const targetID = "8a0de2ea-df9c-42b1-9d8f-a018989b425f"
	const id = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	existing, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	existing.Body = "See [Angular](adr://" + targetID + "/old-slug.md).\n"

	updated, _, err := repo.Update(id, existing, etag)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	want := "See [Angular](angular-with-signals-for-frontend_" + targetID + ".md).\n"
	if updated.Body != want {
		t.Errorf("updated body = %q, want %q", updated.Body, want)
	}

	stored, _, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if stored.Body != want {
		t.Errorf("stored body = %q, want %q", stored.Body, want)
	}
}

func TestFSAdrRepository_Create_RejectsUnresolvedAdrLink(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const unknownID = "99999999-9999-4999-8999-999999999999"
	const newID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: newID, Status: "proposed", Date: "2026-11-01"},
		Title:       "Broken Decision",
		Body:        "See [unknown](adr://" + unknownID + "/x.md).\n",
	}

	_, err := repo.Create(a)
	if !errors.Is(err, adrdom.ErrUnresolvedBodyLink) {
		t.Fatalf("Create error = %v, want ErrUnresolvedBodyLink", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "broken-decision_"+newID+".md")); !os.IsNotExist(statErr) {
		t.Error("a rejected ADR must not be written to disk")
	}
}

func TestFSAdrRepository_NormalizeFile(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const targetID = "8a0de2ea-df9c-42b1-9d8f-a018989b425f"
	const id = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	path := filepath.Join(dir, "go-for-backend-and-cli_"+id+".md")
	a, _, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	a.Body = "See [Angular](adr://" + targetID + "/stale.md).\n"
	content, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	if err := repo.NormalizeFile(path); err != nil {
		t.Fatalf("NormalizeFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	want := "angular-with-signals-for-frontend_" + targetID + ".md"
	if !strings.Contains(string(data), want) {
		t.Errorf("normalized file does not contain %q:\n%s", want, data)
	}
	if strings.Contains(string(data), "adr://") {
		t.Errorf("normalized file must not contain adr://:\n%s", data)
	}
}

func TestFSAdrRepository_NormalizeFile_RejectsUnresolvedLink(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const id = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	path := filepath.Join(dir, "go-for-backend-and-cli_"+id+".md")
	a, _, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	a.Body = "See [unknown](adr://99999999-9999-4999-8999-999999999999/x.md).\n"
	content, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	if err := repo.NormalizeFile(path); !errors.Is(err, adrdom.ErrUnresolvedBodyLink) {
		t.Fatalf("NormalizeFile error = %v, want ErrUnresolvedBodyLink", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if !strings.Contains(string(data), "adr://99999999") {
		t.Error("a rejected normalization must leave the file untouched")
	}
}

func TestFSAdrRepository_Create_NormalizesSupersededBy(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const targetID = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	const newID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:           newID,
			Status:       "superseded",
			SupersededBy: "adr://" + targetID + "/stale-slug.md",
			Date:         "2026-11-01",
		},
		Title: "Old Decision",
		Body:  "## Context\n\nText.\n",
	}

	created, err := repo.Create(a)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := "go-for-backend-and-cli_" + targetID + ".md"
	if created.Frontmatter.SupersededBy != want {
		t.Errorf("returned supersededBy = %q, want %q", created.Frontmatter.SupersededBy, want)
	}
	data, err := os.ReadFile(filepath.Join(dir, "old-decision_"+newID+".md"))
	if err != nil {
		t.Fatalf("read stored ADR: %v", err)
	}
	if !strings.Contains(string(data), "supersededBy: "+want) {
		t.Errorf("stored supersededBy is not relative:\n%s", data)
	}
	if strings.Contains(string(data), "adr://") {
		t.Errorf("stored file must not contain adr://:\n%s", data)
	}
}

func TestFSAdrRepository_Create_RejectsUnresolvedSupersededBy(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	const newID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:           newID,
			Status:       "superseded",
			SupersededBy: "adr://99999999-9999-4999-8999-999999999999/gone.md",
			Date:         "2026-11-01",
		},
		Title: "Orphan Decision",
		Body:  "## Context\n\nText.\n",
	}

	_, err := repo.Create(a)
	if !errors.Is(err, adrdom.ErrUnresolvedSupersededBy) {
		t.Fatalf("Create error = %v, want ErrUnresolvedSupersededBy", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "orphan-decision_"+newID+".md")); !os.IsNotExist(statErr) {
		t.Error("a rejected ADR must not be written to disk")
	}
}

func TestContentWriteObserverIsSuppressedForUndo(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	adrs, err := repo.All()
	if err != nil || len(adrs) == 0 {
		t.Fatalf("All: %v, adrs=%d", err, len(adrs))
	}
	target := adrs[0]
	var events []ContentWrite
	repo.SetContentWriteObserver(func(event ContentWrite) { events = append(events, event) })

	_, etag, err := repo.GetByUUID(target.Frontmatter.ID)
	if err != nil {
		t.Fatal(err)
	}
	suppressed := *target
	suppressed.Body = "## Context\n\nSuppressed write.\n"
	if err := repo.WithContentWritesSuppressed(func() error {
		_, _, updateErr := repo.Update(target.Frontmatter.ID, &suppressed, etag)
		return updateErr
	}); err != nil {
		t.Fatalf("suppressed Update: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("observer fired %d time(s) during suppressed undo write", len(events))
	}

	_, etag, err = repo.GetByUUID(target.Frontmatter.ID)
	if err != nil {
		t.Fatal(err)
	}
	observed := *target
	observed.Body = "## Context\n\nObserved write.\n"
	if _, _, err := repo.Update(target.Frontmatter.ID, &observed, etag); err != nil {
		t.Fatalf("observed Update: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("observer fired %d time(s), want 1 for a normal app write", len(events))
	}
}
