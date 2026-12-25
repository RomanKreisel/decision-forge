package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func covTwoADRs(t *testing.T) (string, *FSAdrRepository, string, string) {
	t.Helper()
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"
	for _, a := range []*adrdom.ADR{
		coverageADR(id1, "Existing One", "## Context\n\nOne.\n"),
		coverageADR(id2, "Existing Two", "## Context\n\nTwo.\n"),
	} {
		if _, err := repo.Create(a); err != nil {
			t.Fatalf("Create %s: %v", a.Title, err)
		}
	}
	return dir, repo, id1, id2
}

func TestCoverage100PlanChangeSetRemainingBranches(t *testing.T) {
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id2 = "22222222-2222-4222-8222-222222222222"
	const id3 = "33333333-3333-4333-8333-333333333333"

	t.Run("load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		if _, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(id3, "New", "Body")}}); err == nil || !strings.Contains(err.Error(), "load failed") {
			t.Fatalf("PlanChangeSet load error = %v", err)
		}
	})

	t.Run("damaged corpus", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{{ADR: *coverageADR(id1, "Bad", "Body"), Path: filepath.Join("root", "bad.md")}}, nil, nil
			}
		})
		if _, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(id3, "New", "Body")}}); !errors.As(err, new(*adrdom.ErrIdentityDamaged)) {
			t.Fatalf("PlanChangeSet damaged corpus = %v", err)
		}
	})

	_, repo, _, _ := covTwoADRs(t)
	get := func(id string) *adrdom.ADR {
		a, _, err := repo.GetByUUID(id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	u1 := *get(id1)
	u1.Title = "New One"
	u2 := *get(id2)
	u2.Title = "New Two"

	t.Run("targeted twice", func(t *testing.T) {
		second := u1
		second.Body = "changed again"
		_, err := repo.PlanChangeSet([]adrdom.Change{
			{Operation: adrdom.OpUpdate, UUID: id1, ADR: &u1},
			{Operation: adrdom.OpUpdate, UUID: id1, ADR: &second},
		})
		if err == nil || !strings.Contains(err.Error(), "targeted twice") {
			t.Fatalf("targeted twice error = %v", err)
		}
	})

	t.Run("update title planned duplicate", func(t *testing.T) {
		a := u1
		b := u2
		b.Title = "New One"
		_, err := repo.PlanChangeSet([]adrdom.Change{
			{Operation: adrdom.OpUpdate, UUID: id1, ADR: &a},
			{Operation: adrdom.OpUpdate, UUID: id2, ADR: &b},
		})
		if !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("planned duplicate title error = %v", err)
		}
	})

	t.Run("update title matches other existing", func(t *testing.T) {
		a := u1
		a.Title = "Existing Two"
		_, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpUpdate, UUID: id1, ADR: &a}})
		if !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
			t.Fatalf("existing duplicate title error = %v", err)
		}
	})

	t.Run("supersededBy normalized", func(t *testing.T) {
		created := coverageADR(id3, "New Decision", "Body")
		created.Frontmatter.SupersededBy = "adr://" + id1 + "/existing-one.md"
		plan, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpCreate, ADR: created}})
		if err != nil {
			t.Fatalf("PlanChangeSet supersededBy = %v", err)
		}
		if len(plan.Resulting) != 1 || plan.Resulting[0].Frontmatter.SupersededBy != "existing-one_"+id1+".md" {
			t.Fatalf("normalized supersededBy = %+v", plan.Resulting)
		}
	})

	t.Run("nil cached data fallback success", func(t *testing.T) {
		path, err := repo.FilePath(id1)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := adrdom.ParseBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		entry := &FSAdr{ADR: *parsed, Path: path}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		updated := *parsed
		updated.Body = "changed body"
		plan, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpUpdate, UUID: id1, ADR: &updated}})
		if err != nil {
			t.Fatalf("PlanChangeSet nil data = %v", err)
		}
		if len(plan.Files) != 1 || entry.data == nil {
			t.Fatalf("plan = %+v entry.data nil=%v", plan, entry.data == nil)
		}
	})

	t.Run("nil cached data read error", func(t *testing.T) {
		parsed := coverageADR(id1, "Existing One", "Body")
		missingPath := filepath.Join(t.TempDir(), "existing-one_"+id1+".md")
		entry := &FSAdr{ADR: *parsed, Path: missingPath}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		updated := *parsed
		updated.Body = "changed"
		if _, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpUpdate, UUID: id1, ADR: &updated}}); err == nil || !strings.Contains(err.Error(), "existing-one") {
			t.Fatalf("PlanChangeSet missing data error = %v", err)
		}
	})

	t.Run("marshal error", func(t *testing.T) {
		emptyRepo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.newYAMLEncoder = func(io.Writer) yamlEncoder { return &covYAMLEncoder{encodeErr: errors.New("encode")} }
		})
		if _, err := emptyRepo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(id3, "Marshal Error", "Body")}}); err == nil || !strings.Contains(err.Error(), "marshal change") {
			t.Fatalf("PlanChangeSet marshal error = %v", err)
		}
	})
	if got := slugOfFilename("plain.md"); got != "plain" {
		t.Fatalf("slugOfFilename(plain.md) = %q", got)
	}
}

func TestCoverage100ApplyChangeSetRemainingBranches(t *testing.T) {
	const id1 = "11111111-1111-4111-8111-111111111111"
	const id3 = "33333333-3333-4333-8333-333333333333"

	t.Run("load error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return nil, nil, errors.New("load failed")
			}
		})
		plan := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{UUID: id3, Operation: adrdom.OpCreate, Path: "new_" + id3 + ".md", ADR: coverageADR(id3, "New", "Body")}}}
		if err := repo.ApplyChangeSet(plan); err == nil || !strings.Contains(err.Error(), "load failed") {
			t.Fatalf("ApplyChangeSet load error = %v", err)
		}
	})

	t.Run("damaged corpus", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{{ADR: *coverageADR(id1, "Bad", "Body"), Path: filepath.Join("root", "bad.md")}}, nil, nil
			}
		})
		plan := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{UUID: id3, Operation: adrdom.OpCreate, Path: "new_" + id3 + ".md", ADR: coverageADR(id3, "New", "Body")}}}
		if err := repo.ApplyChangeSet(plan); !errors.As(err, new(*adrdom.ErrIdentityDamaged)) {
			t.Fatalf("ApplyChangeSet damaged corpus = %v", err)
		}
	})

	t.Run("nil cached data update success", func(t *testing.T) {
		_, repo, _, _ := covTwoADRs(t)
		path, err := repo.FilePath(id1)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := adrdom.ParseBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		entry := &FSAdr{ADR: *parsed, Path: path}
		updated := *parsed
		updated.Body = "applied body"
		newContent, err := Marshal(&updated)
		if err != nil {
			t.Fatal(err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		plan := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{
			UUID: id1, Operation: adrdom.OpUpdate, Path: filepath.Base(path),
			BaselineETag: string(adrdom.ComputeETag(data)), NewContent: string(newContent), ADR: &updated,
		}}}
		if err := repo.ApplyChangeSet(plan); err != nil {
			t.Fatalf("ApplyChangeSet nil data = %v", err)
		}
		if entry.data == nil {
			t.Fatal("entry.data not populated from stable read")
		}
	})

	t.Run("nil cached data read error", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		missingPath := filepath.Join(t.TempDir(), "missing_"+id1+".md")
		parsed := coverageADR(id1, "Missing", "Body")
		entry := &FSAdr{ADR: *parsed, Path: missingPath}
		withCovHooks(t, func(h *adrHooks) {
			h.loadRepository = func(*FSAdrRepository) ([]*FSAdr, []adrdom.Diagnostic, error) {
				return []*FSAdr{entry}, nil, nil
			}
		})
		plan := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{
			UUID: id1, Operation: adrdom.OpUpdate, Path: filepath.Base(missingPath),
			BaselineETag: "x", NewContent: "content", ADR: parsed,
		}}}
		if err := repo.ApplyChangeSet(plan); err == nil || !strings.Contains(err.Error(), "before apply") {
			t.Fatalf("ApplyChangeSet missing data error = %v", err)
		}
	})

	validPlan := func(operation, id, path string) *adrdom.ChangeSetPlan {
		return &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{
			UUID: id, Operation: operation, Path: path,
			BaselineETag: "baseline", NewContent: "new content",
			ADR: coverageADR(id, "Decision", "Body"),
		}}}
	}

	t.Run("create exists partial", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(string, string, []byte, os.FileMode) error { return os.ErrExist }
		})
		err := repo.ApplyChangeSet(validPlan(adrdom.OpCreate, id3, "new_"+id3+".md"))
		var partial *adrdom.PartialApplyError
		if !errors.As(err, &partial) || !errors.Is(partial, adrdom.ErrAlreadyExists) {
			t.Fatalf("create exists error = %v", err)
		}
		if len(partial.Pending) != 1 || partial.Pending[0] != "new_"+id3+".md" {
			t.Fatalf("partial pending = %+v", partial)
		}
	})

	t.Run("create write error partial", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("disk full") }
		})
		err := repo.ApplyChangeSet(validPlan(adrdom.OpCreate, id3, "new_"+id3+".md"))
		var partial *adrdom.PartialApplyError
		if !errors.As(err, &partial) || !strings.Contains(err.Error(), "disk full") {
			t.Fatalf("create write error = %v", err)
		}
	})

	t.Run("create verify error partial", func(t *testing.T) {
		repo := NewFSAdrRepository(t.TempDir())
		removed := false
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileExclusiveWithinRoot = func(_ string, path string, _ []byte, _ os.FileMode) error {
				return os.WriteFile(path, []byte("not an ADR"), 0o644)
			}
			h.removeWithinRoot = func(string, string) error { removed = true; return nil }
		})
		err := repo.ApplyChangeSet(validPlan(adrdom.OpCreate, id3, "new_"+id3+".md"))
		var partial *adrdom.PartialApplyError
		if !errors.As(err, &partial) || !strings.Contains(err.Error(), "verify") {
			t.Fatalf("create verify error = %v", err)
		}
		if !removed {
			t.Fatal("verify failure did not remove the bad created file")
		}
	})

	t.Run("update replace error partial", func(t *testing.T) {
		_, repo, _, _ := covTwoADRs(t)
		original, _, err := repo.GetByUUID(id1)
		if err != nil {
			t.Fatal(err)
		}
		updated := *original
		updated.Body = "new body"
		plan, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpUpdate, UUID: id1, ADR: &updated}})
		if err != nil {
			t.Fatalf("PlanChangeSet = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("write failed") }
		})
		err = repo.ApplyChangeSet(plan)
		var partial *adrdom.PartialApplyError
		if !errors.As(err, &partial) || !strings.Contains(err.Error(), "write failed") {
			t.Fatalf("update replace error = %v", err)
		}
	})

	t.Run("partial records earlier applied create", func(t *testing.T) {
		_, repo, _, _ := covTwoADRs(t)
		original, _, err := repo.GetByUUID(id1)
		if err != nil {
			t.Fatal(err)
		}
		updated := *original
		updated.Body = "body two"
		plan, err := repo.PlanChangeSet([]adrdom.Change{
			{Operation: adrdom.OpCreate, ADR: coverageADR(id3, "Created First", "Body")},
			{Operation: adrdom.OpUpdate, UUID: id1, ADR: &updated},
		})
		if err != nil {
			t.Fatalf("PlanChangeSet = %v", err)
		}
		withCovHooks(t, func(h *adrHooks) {
			h.writeFileAtomicWithinRoot = func(string, string, []byte, os.FileMode) error { return errors.New("late failure") }
		})
		err = repo.ApplyChangeSet(plan)
		var partial *adrdom.PartialApplyError
		if !errors.As(err, &partial) {
			t.Fatalf("partial apply error = %v", err)
		}
		if len(partial.Applied) != 1 || len(partial.Pending) == 0 {
			t.Fatalf("partial = %+v", partial)
		}
	})
}
