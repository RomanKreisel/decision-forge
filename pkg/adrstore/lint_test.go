package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintAll_CleanDir(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)
	if len(adrFindings) != 0 {
		for _, af := range adrFindings {
			for _, f := range af.Findings {
				t.Errorf("%s: %s: %s", filepath.Base(entries[af.Index].Path), f.Severity, f.Message)
			}
		}
	}
}

func TestLintAll_DuplicateID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	writeADRFile(t, dir, "duplicate-1", "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Duplicate 1", "accepted", "2026-06-01")
	writeADRFile(t, dir, "duplicate-2", "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Duplicate 2", "accepted", "2026-06-02")

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)
	found := false
	for _, af := range adrFindings {
		for _, f := range af.Findings {
			if strings.Contains(f.Message, "duplicate ID") {
				found = true
			}
		}
	}
	if !found {
		t.Error("expected duplicate ID finding")
	}
}

func TestLintAll_DuplicateTitle(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Same Decision", "accepted", "", ""),
		buildADR("22222222-2222-4222-8222-222222222222", "  same decision  ", "accepted", "", ""),
	}

	results := adrdom.LintAll(adrs)
	if len(results) != 2 {
		t.Fatalf("expected both side of the duplicate to be reported, got %d entries", len(results))
	}
	for _, result := range results {
		f := findFinding(t, result.Findings, "duplicateTitle")
		if f == nil {
			t.Fatalf("expected duplicateTitle for %q", result.ADR.Title)
		}
		if f.Severity != adrdom.SeverityError || f.Field != "title" {
			t.Errorf("finding = %+v, want a title error", f)
		}
	}
}

func TestLintAll_UniqueTitlesAreClean(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "First Decision", "accepted", "", ""),
		buildADR("22222222-2222-4222-8222-222222222222", "Second Decision", "accepted", "", ""),
	}

	if results := adrdom.LintAll(adrs); len(results) != 0 {
		t.Fatalf("expected no findings for unique titles, got %+v", results)
	}
}

func TestLintAll_ReadmeIgnored(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)
	for _, af := range adrFindings {
		filename := filepath.Base(entries[af.Index].Path)
		if filename == "README.md" {
			t.Errorf("README.md should be silently ignored, but got finding for %s", filename)
		}
	}
}

func TestLintAll_InvalidADRContent(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	content := "---\nid: \"11111111-1111-4111-8111-111111111111\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\n# Bad ADR\n\nBody.\n"
	os.WriteFile(filepath.Join(dir, "bad-adr_11111111-1111-4111-8111-111111111111.md"), []byte(content), 0644)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)
	if len(adrFindings) == 0 {
		t.Fatal("expected findings for invalid ADR content")
	}

	hasInvalidStatus := false
	hasFutureDate := false
	hasInvalidEmail := false
	hasNameRequired := false
	for _, af := range adrFindings {
		for _, f := range af.Findings {
			if strings.Contains(f.Message, "invalid status") {
				hasInvalidStatus = true
			}
			if strings.Contains(f.Message, "future") {
				hasFutureDate = true
			}
			if strings.Contains(f.Message, "invalid email") {
				hasInvalidEmail = true
			}
			if f.Code == "roleMemberNameRequired" {
				hasNameRequired = true
			}
		}
	}
	if !hasInvalidStatus {
		t.Error("missing invalid status finding")
	}
	if !hasFutureDate {
		t.Error("missing future date finding")
	}
	if !hasInvalidEmail {
		t.Error("missing invalid email finding")
	}
	if !hasNameRequired {
		t.Error("missing role member name finding")
	}
}

func TestLintAll_TemplatesDirExcluded(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)
	for _, af := range adrFindings {
		filename := filepath.Base(entries[af.Index].Path)
		if strings.Contains(filename, "templates") {
			t.Errorf("templates/ should be excluded from lint, but got finding for %s", filename)
		}
	}
}

func TestLintAll_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)
	if len(adrFindings) != 0 {
		t.Errorf("expected no findings for empty dir, got %d", len(adrFindings))
	}
}

func TestLintOne_CleanFile(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintOne(adrs, "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b")
	if len(adrFindings) != 0 {
		for _, af := range adrFindings {
			for _, f := range af.Findings {
				t.Errorf("unexpected finding: %s: %s", f.Severity, f.Message)
			}
		}
	}
}

func TestLintOne_DirtyFile(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	content := "---\nid: \"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee\"\ntitle: \"Dirty\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(dir, "dirty_aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.md"), []byte(content), 0644)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintOne(adrs, "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee")
	hasInvalidStatus := false
	hasFutureDate := false
	for _, af := range adrFindings {
		for _, f := range af.Findings {
			if strings.Contains(f.Message, "invalid status") {
				hasInvalidStatus = true
			}
			if strings.Contains(f.Message, "future") {
				hasFutureDate = true
			}
		}
	}
	if !hasInvalidStatus {
		t.Error("missing invalid status finding")
	}
	if !hasFutureDate {
		t.Error("missing future date finding")
	}
}

func TestLintOne_DuplicateID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	writeADRFile(t, dir, "dup-target", "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Dup Target", "accepted", "2026-06-01")

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintOne(adrs, "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b")
	found := false
	for _, af := range adrFindings {
		if af.ADR.Frontmatter.ID == "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b" {
			for _, f := range af.Findings {
				if strings.Contains(f.Message, "duplicate ID") {
					found = true
				}
			}
		}
	}
	if !found {
		t.Error("expected duplicate ID finding for target ADR")
	}
}

func TestLintOne_ThreeDuplicateIDs(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	uuid := "11111111-1111-4111-8111-111111111111"
	writeADRFile(t, dir, "dup-1", uuid, "Duplicate 1", "accepted", "2026-06-01")
	writeADRFile(t, dir, "dup-2", uuid, "Duplicate 2", "accepted", "2026-06-02")
	writeADRFile(t, dir, "dup-3", uuid, "Duplicate 3", "accepted", "2026-06-03")

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintOne(adrs, uuid)
	dupCount := 0
	for _, af := range adrFindings {
		for _, f := range af.Findings {
			if strings.Contains(f.Message, "duplicate ID") {
				dupCount++
			}
		}
	}
	if dupCount != 2 {
		t.Errorf("expected 2 duplicate findings (n-1 = 3-1 = 2), got %d", dupCount)
	}
}

func TestLintAll_SetsIndex(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	content1 := "---\nid: \"\"\ntitle: \"Notes\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nBody.\n"
	content2 := "---\nid: \"\"\ntitle: \"Draft\"\nstatus: \"accepted\"\ndate: 2026-06-02\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nBody.\n"

	os.WriteFile(filepath.Join(dir, "notes.md"), []byte(content1), 0644)
	os.WriteFile(filepath.Join(dir, "draft.md"), []byte(content2), 0644)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)

	for _, af := range adrFindings {
		if af.Index < 0 || af.Index >= len(entries) {
			t.Errorf("Index %d out of range [0, %d)", af.Index, len(entries))
		}
		if af.ADR != &entries[af.Index].ADR {
			t.Errorf("ADR at Index %d does not match", af.Index)
		}
	}
}

func TestLintOne_SetsIndex(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	uuid := "11111111-1111-4111-8111-111111111111"
	content := "---\nid: \"" + uuid + "\"\ntitle: \"Dirty\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(dir, "dirty_"+uuid+".md"), []byte(content), 0644)
	writeADRFile(t, dir, "clean", "22222222-2222-4222-8222-222222222222", "Clean", "accepted", "2026-06-02")

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintOne(adrs, uuid)
	if len(adrFindings) == 0 {
		t.Fatal("expected findings")
	}

	af := adrFindings[0]
	if af.Index < 0 || af.Index >= len(entries) {
		t.Errorf("Index %d out of range [0, %d)", af.Index, len(entries))
	}
	if filepath.Base(entries[af.Index].Path) == "" {
		t.Error("expected non-empty path at Index")
	}
}

func TestLintAll_EmptyIDFindingsHaveCorrectPath(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	content1 := "---\nid: \"\"\ntitle: \"Notes\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nBody.\n"
	content2 := "---\nid: \"\"\ntitle: \"Draft\"\nstatus: \"accepted\"\ndate: 2026-06-02\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nBody.\n"

	os.WriteFile(filepath.Join(dir, "notes.md"), []byte(content1), 0644)
	os.WriteFile(filepath.Join(dir, "draft.md"), []byte(content2), 0644)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)

	hasNotes := false
	hasDraft := false
	for _, af := range adrFindings {
		if filepath.Base(entries[af.Index].Path) == "notes.md" {
			hasNotes = true
		}
		if filepath.Base(entries[af.Index].Path) == "draft.md" {
			hasDraft = true
		}
	}

	if !hasNotes {
		t.Error("expected findings with Path containing 'notes.md'")
	}
	if !hasDraft {
		t.Error("expected findings with Path containing 'draft.md'")
	}
}

func TestLintAll_ReturnsADRFindings(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	content1 := "---\nid: \"\"\ntitle: \"Notes\"\nstatus: \"accepted\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nBody.\n"
	content2 := "---\nid: \"\"\ntitle: \"Draft\"\nstatus: \"accepted\"\ndate: 2026-06-02\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nBody.\n"

	os.WriteFile(filepath.Join(dir, "notes.md"), []byte(content1), 0644)
	os.WriteFile(filepath.Join(dir, "draft.md"), []byte(content2), 0644)

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintAll(adrs)

	hasNotes := false
	hasDraft := false
	for _, af := range adrFindings {
		if filepath.Base(entries[af.Index].Path) == "notes.md" && len(af.Findings) > 0 {
			for _, f := range af.Findings {
				if strings.Contains(f.Message, "id is required") {
					hasNotes = true
				}
			}
		}
		if filepath.Base(entries[af.Index].Path) == "draft.md" && len(af.Findings) > 0 {
			for _, f := range af.Findings {
				if strings.Contains(f.Message, "id is required") {
					hasDraft = true
				}
			}
		}
	}

	if !hasNotes {
		t.Error("expected ADRFindings for notes.md with 'id is required' finding")
	}
	if !hasDraft {
		t.Error("expected ADRFindings for draft.md with 'id is required' finding")
	}
}

func TestLintOne_ReturnsADRFindings_PreservesADRs(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	uuid := "11111111-1111-4111-8111-111111111111"
	writeADRFile(t, dir, "dup-1", uuid, "Duplicate 1", "accepted", "2026-06-01")
	writeADRFile(t, dir, "dup-2", uuid, "Duplicate 2", "accepted", "2026-06-02")
	writeADRFile(t, dir, "dup-3", uuid, "Duplicate 3", "accepted", "2026-06-03")

	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatalf("AllWithPaths: %v", err)
	}

	adrs := make([]*adrdom.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}

	adrFindings := adrdom.LintOne(adrs, uuid)
	if len(adrFindings) != 1 {
		t.Fatalf("expected exactly 1 ADRFindings entry, got %d", len(adrFindings))
	}

	af := adrFindings[0]
	if af.ADR.Frontmatter.ID != uuid {
		t.Errorf("ADRFindings.ADR.Frontmatter.ID = %q, want %q", af.ADR.Frontmatter.ID, uuid)
	}

	dupCount := 0
	for _, f := range af.Findings {
		if strings.Contains(f.Message, "duplicate ID") {
			dupCount++
		}
	}
	if dupCount != 2 {
		t.Errorf("expected 2 duplicate findings (n-1 = 3-1 = 2), got %d", dupCount)
	}
}

func findFinding(t *testing.T, findings []adrdom.Finding, code string) *adrdom.Finding {
	t.Helper()
	for i := range findings {
		if findings[i].Code == code {
			return &findings[i]
		}
	}
	return nil
}

func buildADR(id, title, status, supersededBy, body string) *adrdom.ADR {
	return &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:           id,
			Status:       status,
			SupersededBy: supersededBy,
			Date:         "2026-06-01",
			DecisionMakers: []adrdom.RoleMember{
				{Name: "Test", Email: "test@test.com"},
			},
		},
		Title: title,
		Body:  body,
	}
}

func TestLintSupersededByTarget_NotFound(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Old", "superseded",
			"new-adr_22222222-2222-4222-8222-222222222222.md", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "referenceTargetNotFound")
	if f == nil {
		t.Fatal("expected referenceTargetNotFound finding")
	}
	if f.Severity != adrdom.SeverityError {
		t.Errorf("Severity = %q, want %q", f.Severity, adrdom.SeverityError)
	}
	if f.Field != "supersededBy" {
		t.Errorf("Field = %q, want supersededBy", f.Field)
	}
}

func TestLintSupersededByTarget_Found(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Old", "superseded",
			"new_22222222-2222-4222-8222-222222222222.md", ""),
		buildADR("22222222-2222-4222-8222-222222222222", "New", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 0 {
		t.Errorf("expected no findings, got %d", len(findings))
	}
}

func TestLintSupersededByTarget_SlugStale(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Old", "superseded",
			"old-slug_22222222-2222-4222-8222-222222222222.md", ""),
		buildADR("22222222-2222-4222-8222-222222222222", "Renamed Target", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "referenceSlugStale")
	if f == nil {
		t.Fatal("expected referenceSlugStale finding")
	}
	if f.Severity != adrdom.SeverityWarning {
		t.Errorf("Severity = %q, want %q", f.Severity, adrdom.SeverityWarning)
	}
}

func TestLintSupersededByTarget_Ambiguous(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Old", "superseded",
			"new_22222222-2222-4222-8222-222222222222.md", ""),
		buildADR("22222222-2222-4222-8222-222222222222", "New", "accepted", "", ""),
		buildADR("22222222-2222-4222-8222-222222222222", "New Copy", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	for _, af := range findings {
		if findFinding(t, af.Findings, "referenceAmbiguous") != nil {
			return
		}
	}
	t.Error("expected referenceAmbiguous finding for a UUID that maps to two ADRs")
}

func TestLintSupersededByTarget_SkipsNonSuperseded(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Active", "accepted",
			"new-adr_22222222-2222-4222-8222-222222222222.md", ""),
	}

	findings := adrdom.LintAll(adrs)
	if findFinding(t, findings[0].Findings, "referenceTargetNotFound") != nil {
		t.Error("expected no referenceTargetNotFound finding for non-superseded ADR")
	}
}

func TestLintSupersededByTarget_SkipsMalformed(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "Old", "superseded",
			"22222222-2222-4222-8222-222222222222", ""),
	}

	findings := adrdom.LintAll(adrs)
	if findFinding(t, findings[0].Findings, "referenceTargetNotFound") != nil {
		t.Error("expected no referenceTargetNotFound finding for a malformed reference")
	}
	if findFinding(t, findings[0].Findings, "supersededByFormat") == nil {
		t.Error("expected supersededByFormat finding for a malformed reference")
	}
}

func TestLintBodyLinks_TargetNotFound(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other](other-adr_22222222-2222-4222-8222-222222222222.md) for details.\n"),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "bodyLinkTargetNotFound")
	if f == nil {
		t.Fatal("expected bodyLinkTargetNotFound finding")
	}
	if f.Severity != adrdom.SeverityWarning {
		t.Errorf("Severity = %q, want %q", f.Severity, adrdom.SeverityWarning)
	}
	if f.Field != "body" {
		t.Errorf("Field = %q, want body", f.Field)
	}
	if f.Target != "other-adr_22222222-2222-4222-8222-222222222222.md" {
		t.Errorf("Target = %q, want the bare filename", f.Target)
	}
	if !strings.HasPrefix(f.Message, "link to ") {
		t.Errorf("Message = %q, want a sentence starting with %q", f.Message, "link to ")
	}
}

func TestLintBodyLinks_TargetFound(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other](other-adr_22222222-2222-4222-8222-222222222222.md) for details.\n"),
		buildADR("22222222-2222-4222-8222-222222222222", "Other ADR", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 0 {
		t.Errorf("expected no findings, got %d", len(findings))
	}
}

func TestLintBodyLinks_ReferenceStyle(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"[other]: other-adr_22222222-2222-4222-8222-222222222222.md\n\nSee [other].\n"),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "bodyLinkTargetNotFound")
	if f == nil {
		t.Fatal("expected bodyLinkTargetNotFound finding for reference-style link")
	}
	if f.Target != "other-adr_22222222-2222-4222-8222-222222222222.md" {
		t.Errorf("Target = %q, want the bare filename", f.Target)
	}
}

func TestLintBodyLinks_SkipsCrossOrgLinks(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other](../org2/other-adr_22222222-2222-4222-8222-222222222222.md) for details.\n"),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 0 {
		t.Errorf("expected no findings for cross-org link, got %d", len(findings))
	}
}

func TestLintBodyLinks_SkipsCodeFences(t *testing.T) {
	body := "```markdown\n[related-decision](some-adr_00000000-0000-4000-8000-000000000000.md)\n```\n"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "", body),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 0 {
		t.Errorf("expected no findings for links inside code fences, got %d", len(findings))
	}
}

func TestLintBodyLinks_DeduplicatesSameTarget(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [a](missing_22222222-2222-4222-8222-222222222222.md) and [b](missing_22222222-2222-4222-8222-222222222222.md).\n"),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	count := 0
	for _, f := range findings[0].Findings {
		if f.Code == "bodyLinkTargetNotFound" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected 1 deduplicated bodyLinkTargetNotFound finding, got %d", count)
	}
}

func TestLintOneInFlight_CreateClean(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "New ADR", "accepted", "",
		"See [related](some-adr_00000000-0000-4000-8000-000000000000.md).\n")

	findings := adrdom.LintOneInFlight(corpus, a, false)
	if len(findings) != 0 {
		for _, f := range findings {
			t.Errorf("unexpected finding: %s: %s", f.Severity, f.Message)
		}
	}
}

func TestLintOneInFlight_CreateDuplicateID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Duplicate", "accepted", "", "")

	findings := adrdom.LintOneInFlight(corpus, a, false)
	if findFinding(t, findings, "duplicateId") == nil {
		t.Error("expected duplicateId finding for in-flight create")
	}
}

func TestLintOneInFlight_CreateDuplicateTitle(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "go for backend and cli", "accepted", "", "")

	findings := adrdom.LintOneInFlight(corpus, a, false)
	f := findFinding(t, findings, "duplicateTitle")
	if f == nil {
		t.Fatal("expected duplicateTitle finding for in-flight create")
	}
	if f.Severity != adrdom.SeverityError || f.Field != "title" {
		t.Errorf("finding = %+v, want a title error", f)
	}
}

func TestLintOneInFlight_UpdateKeepingOwnTitle(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Go for Backend and CLI", "accepted", "", "")

	findings := adrdom.LintOneInFlight(corpus, a, true)
	if findFinding(t, findings, "duplicateTitle") != nil {
		t.Error("expected no duplicateTitle finding when an update keeps its own title")
	}
}

func TestLintOneInFlight_UpdateToExistingTitle(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Angular with Signals for Frontend", "accepted", "", "")

	findings := adrdom.LintOneInFlight(corpus, a, true)
	if findFinding(t, findings, "duplicateTitle") == nil {
		t.Error("expected duplicateTitle finding when an update takes another ADR's title")
	}
}

func TestLintOneInFlight_UpdateReplacesTarget(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	// The in-flight ADR shares the UUID of an existing corpus ADR but links to
	// itself by its own (derived) filename; replace-by-UUID must not flag it.
	a := buildADR("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Go for Backend and CLI", "accepted", "",
		"See [self](go-for-backend-and-cli_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md).\n")

	findings := adrdom.LintOneInFlight(corpus, a, true)
	if findFinding(t, findings, "duplicateId") != nil {
		t.Error("expected no duplicateId finding after replace-by-UUID")
	}
	if findFinding(t, findings, "bodyLinkTargetNotFound") != nil {
		t.Error("expected no bodyLinkTargetNotFound finding for self-link")
	}
}

func TestLintOneInFlight_SupersededByTargetNotFound(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "Old", "superseded",
		"adr://22222222-2222-4222-8222-222222222222/missing.md", "")

	findings := adrdom.LintOneInFlight(corpus, a, false)
	if findFinding(t, findings, "referenceTargetNotFound") == nil {
		t.Error("expected referenceTargetNotFound finding")
	}
}

func TestLintOneInFlight_BodyLinkUsesOnDiskFilenames(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	// some-adr_00000000-0000-4000-8000-000000000000.md exists on disk; a body
	// link to it must not be flagged even though the kebab-case of its title
	// ("Some ADR") is "some-adr".
	a := buildADR("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "New ADR", "accepted", "",
		"See [related](some-adr_00000000-0000-4000-8000-000000000000.md).\n")

	findings := adrdom.LintOneInFlight(corpus, a, false)
	if findFinding(t, findings, "bodyLinkTargetNotFound") != nil {
		t.Error("expected no bodyLinkTargetNotFound finding for on-disk target")
	}
}

func TestLintBodyLinks_AdrURLValidSlug(t *testing.T) {
	const target = "22222222-2222-4222-8222-222222222222"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other](adr://"+target+"/other-adr.md).\n"),
		buildADR(target, "Other ADR", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	if findFinding(t, findings[0].Findings, "referenceTargetNotFound") != nil {
		t.Error("a resolvable adr:// link must not report referenceTargetNotFound")
	}
	f := findFinding(t, findings[0].Findings, "bodyLinkNotRelative")
	if f == nil {
		t.Fatal("expected bodyLinkNotRelative for a stored adr:// link")
	}
	if f.Severity != adrdom.SeverityWarning || f.Field != "body" {
		t.Errorf("finding = %+v, want a body warning", f)
	}
}

func TestLintBodyLinks_AdrURLMissingTarget(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [gone](adr://33333333-3333-4333-8333-333333333333/gone.md).\n"),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "referenceTargetNotFound")
	if f == nil {
		t.Fatal("expected referenceTargetNotFound for an unknown adr:// UUID")
	}
	if f.Severity != adrdom.SeverityError || f.Field != "body" {
		t.Errorf("finding = %+v, want a body error", f)
	}
	if findFinding(t, findings[0].Findings, "bodyLinkNotRelative") == nil {
		t.Error("expected bodyLinkNotRelative alongside the target error")
	}
}

func TestLintBodyLinks_AdrURLStaleSlug(t *testing.T) {
	const target = "22222222-2222-4222-8222-222222222222"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other](adr://"+target+"/old-title.md).\n"),
		buildADR(target, "Other ADR", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	f := findFinding(t, findings[0].Findings, "referenceSlugStale")
	if f == nil {
		t.Fatal("expected referenceSlugStale for a stale adr:// slug")
	}
	if f.Severity != adrdom.SeverityWarning || f.Field != "body" {
		t.Errorf("finding = %+v, want a body warning", f)
	}
}

func TestLintBodyLinks_AdrURLInsideFenceIsIgnored(t *testing.T) {
	body := "```md\n[gone](adr://33333333-3333-4333-8333-333333333333/gone.md)\n```\n"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "", body),
	}

	if findings := adrdom.LintAll(adrs); len(findings) != 0 {
		t.Errorf("expected no findings for an adr:// example inside a code fence, got %d", len(findings))
	}
}

func TestLintBodyLinks_MalformedAdrURLIsStillReported(t *testing.T) {
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [bad](adr://not-a-uuid/x.md).\n"),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "bodyLinkNotRelative")
	if f == nil {
		t.Fatal("a malformed adr:// body link must still be reported as non-relative")
	}
	if f.Severity != adrdom.SeverityWarning || f.Field != "body" {
		t.Errorf("finding = %+v, want a body warning", f)
	}
}

func TestLintBodyLinks_WebURLToOwnAdr(t *testing.T) {
	const target = "22222222-2222-4222-8222-222222222222"
	dest := "http://127.0.0.1:59792/adrs/" + target + "_other-adr"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other]("+dest+").\n"),
		buildADR(target, "Other ADR", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "bodyLinkUsesHttpAdrUrl")
	if f == nil {
		t.Fatal("expected bodyLinkUsesHttpAdrUrl for a web URL to an own ADR")
	}
	if f.Severity != adrdom.SeverityWarning || f.Field != "body" || f.Target != dest {
		t.Errorf("finding = %+v, want a body warning targeting %q", f, dest)
	}
	if !strings.Contains(f.Message, "adr://"+target+"/other-adr.md") {
		t.Errorf("message = %q, want the canonical suggestion", f.Message)
	}
}

func TestLintBodyLinks_WebURLToOwnAdrAutolink(t *testing.T) {
	const target = "22222222-2222-4222-8222-222222222222"
	dest := "https://adr.example.com/adr/" + target + ".html"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See <"+dest+">.\n"),
		buildADR(target, "Other ADR", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	if f := findFinding(t, findings[0].Findings, "bodyLinkUsesHttpAdrUrl"); f == nil {
		t.Fatal("expected bodyLinkUsesHttpAdrUrl for an HTTP autolink")
	}
}

func TestLintBodyLinks_WebURLToForeignAdrIsAllowed(t *testing.T) {
	const foreign = "33333333-3333-4333-8333-333333333333"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [other](https://other.example.com/adrs/"+foreign+"_foreign).\n"),
	}

	if findings := adrdom.LintAll(adrs); len(findings) != 0 {
		t.Fatalf("a foreign UUID must not be flagged, got %+v", findings)
	}
}

func TestLintBodyLinks_WebAttachmentURLIsAllowed(t *testing.T) {
	const owner = "11111111-1111-4111-8111-111111111111"
	adrs := []*adrdom.ADR{
		buildADR(owner, "One", "accepted", "",
			"![d](https://adr.example.com/adr/attachments/diagram_"+owner+".png)\n"+
				"![d](https://adr.example.com/api/adrs/"+owner+"/attachments/diagram_"+owner+".png)\n"),
	}

	if findings := adrdom.LintAll(adrs); len(findings) != 0 {
		t.Fatalf("attachment URLs must not be flagged as ADR links, got %+v", findings)
	}
}

func TestLintBodyLinks_WebURLWithTwoCorpusAdrsIsAmbiguous(t *testing.T) {
	const target = "22222222-2222-4222-8222-222222222222"
	dest := "https://example.com/compare?left=11111111-1111-4111-8111-111111111111&right=" + target
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "",
			"See [both]("+dest+").\n"),
		buildADR(target, "Other ADR", "accepted", "", ""),
	}

	findings := adrdom.LintAll(adrs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 ADRFindings entry, got %d", len(findings))
	}
	f := findFinding(t, findings[0].Findings, "bodyLinkAmbiguousAdrUrl")
	if f == nil {
		t.Fatal("expected bodyLinkAmbiguousAdrUrl for a URL with two corpus UUIDs")
	}
	if f.Severity != adrdom.SeverityWarning || f.Field != "body" {
		t.Errorf("finding = %+v, want a body warning", f)
	}
	if findFinding(t, findings[0].Findings, "bodyLinkUsesHttpAdrUrl") != nil {
		t.Error("an ambiguous URL must not also be reported as a single self-reference")
	}
}

func TestLintBodyLinks_WebURLInsideFenceIsIgnored(t *testing.T) {
	const target = "22222222-2222-4222-8222-222222222222"
	body := "```md\nhttps://adr.example.com/adr/" + target + ".html\n```\n"
	adrs := []*adrdom.ADR{
		buildADR("11111111-1111-4111-8111-111111111111", "One", "accepted", "", body),
		buildADR(target, "Other ADR", "accepted", "", ""),
	}

	if findings := adrdom.LintAll(adrs); len(findings) != 0 {
		t.Errorf("fenced web URL must not produce findings, got %+v", findings)
	}
}

// A supersede proposal carries both documents in flight: the old ADR's
// supersededBy then resolves against the new ADR from the same proposal.
func TestLintInFlightWith_SupersedePairClean(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := adrdom.NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	newID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	created := buildADR(newID, "Use SQLite for analytics", "accepted", "", "")
	created.Body = "## Context\n\nAnalytics.\n\n## Decision\n\nUse SQLite."

	old := buildADR("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "Old storage", "superseded",
		"use-sqlite-for-analytics_"+newID+".md", created.Body)

	if findings := adrdom.LintInFlightWith(corpus, old, false, []*adrdom.ADR{created}); len(findings) != 0 {
		t.Fatalf("supersede pair should lint clean, got %+v", findings)
	}

	// Without the companion the reference cannot resolve (previous behaviour).
	if findFinding(t, adrdom.LintOneInFlight(corpus, old, false), "referenceTargetNotFound") == nil {
		t.Error("expected referenceTargetNotFound without the companion ADR")
	}
}
