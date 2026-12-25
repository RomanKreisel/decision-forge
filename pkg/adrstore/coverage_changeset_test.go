package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func coverageADR(id, title, body string) *adrdom.ADR {
	return &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:     id,
			Status: "accepted",
			Date:   "2026-01-01",
			DecisionMakers: []adrdom.RoleMember{
				{Name: "Ada Example", Email: "ada@example.com"},
			},
		},
		Title: title,
		Body:  body,
	}
}

func TestPlanAndApplyChangeSetResolvesInSetReferences(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const existingID = "11111111-1111-4111-8111-111111111111"
	const createdID = "22222222-2222-4222-8222-222222222222"
	if _, err := repo.Create(coverageADR(existingID, "Existing Decision", "## Context\n\nBody.\n")); err != nil {
		t.Fatalf("Create existing: %v", err)
	}
	existing, etag, err := repo.GetByUUID(existingID)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	updated := *existing
	updated.Title = "Updated Decision"
	updated.Body = "## Context\n\nSee [new](adr://" + createdID + "/stale.md).\n"
	created := coverageADR(createdID, "New Decision", "## Context\n\nCreated.\n")

	plan, err := repo.PlanChangeSet([]adrdom.Change{
		{Operation: adrdom.OpCreate, ADR: created},
		{Operation: adrdom.OpUpdate, UUID: existingID, ADR: &updated},
	})
	if err != nil {
		t.Fatalf("PlanChangeSet: %v", err)
	}
	if len(plan.Files) != 2 || len(plan.Resulting) != 2 {
		t.Fatalf("plan = %+v, want create and update", plan)
	}
	byOperation := map[string]adrdom.PlannedFile{}
	for _, file := range plan.Files {
		byOperation[file.Operation] = file
	}
	createFile := byOperation[adrdom.OpCreate]
	updateFile := byOperation[adrdom.OpUpdate]
	if createFile.Path != adrdom.CanonicalFilename(created) || createFile.BaselineETag != "" || createFile.AppliedETag == "" {
		t.Fatalf("create file = %+v", createFile)
	}
	if updateFile.Path != adrdom.CanonicalFilename(existing) || updateFile.BaselineETag != string(etag) {
		t.Fatalf("update file = %+v", updateFile)
	}
	if !strings.Contains(updateFile.NewContent, "new-decision_"+createdID+".md") {
		t.Fatalf("planned update did not relativize the new reference:\n%s", updateFile.NewContent)
	}

	var writes []ContentWrite
	repo.SetContentWriteObserver(func(event ContentWrite) { writes = append(writes, event) })
	if err := repo.ApplyChangeSet(plan); err != nil {
		t.Fatalf("ApplyChangeSet: %v", err)
	}
	if len(writes) != 2 {
		t.Fatalf("observer writes = %+v, want two", writes)
	}
	appliedExisting, _, err := repo.GetByUUID(existingID)
	if err != nil || appliedExisting.Title != "Updated Decision" || !strings.Contains(appliedExisting.Body, "new-decision_"+createdID+".md") {
		t.Fatalf("applied existing = %+v, err=%v", appliedExisting, err)
	}
	appliedCreated, _, err := repo.GetByUUID(createdID)
	if err != nil || appliedCreated.Title != "New Decision" {
		t.Fatalf("applied created = %+v, err=%v", appliedCreated, err)
	}

	// Unchanged content produces no plan.
	if _, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpUpdate, UUID: existingID, ADR: appliedExisting}}); !errors.Is(err, adrdom.ErrNoChanges) {
		t.Fatalf("unchanged plan error = %v, want ErrNoChanges", err)
	}

	// A stale baseline is rejected before any write.
	updated2 := *appliedExisting
	updated2.Title = "Later Decision"
	plan2, err := repo.PlanChangeSet([]adrdom.Change{{Operation: adrdom.OpUpdate, UUID: existingID, ADR: &updated2}})
	if err != nil {
		t.Fatalf("second PlanChangeSet: %v", err)
	}
	path := filepath.Join(dir, plan2.Files[0].Path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read existing: %v", err)
	}
	if err := os.WriteFile(path, append(data, []byte("\n<!-- external -->\n")...), 0o644); err != nil {
		t.Fatalf("write existing: %v", err)
	}
	if err := repo.ApplyChangeSet(plan2); err == nil {
		t.Fatal("ApplyChangeSet accepted a stale baseline")
	} else {
		var conflict *adrdom.ConflictError
		if !errors.As(err, &conflict) {
			t.Fatalf("ApplyChangeSet error = %v, want ConflictError", err)
		}
	}
}

func TestPlanChangeSetValidationErrors(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const existingID = "11111111-1111-4111-8111-111111111111"
	if _, err := repo.Create(coverageADR(existingID, "Existing Decision", "## Context\n\nBody.\n")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	existing, _, err := repo.GetByUUID(existingID)
	if err != nil {
		t.Fatal(err)
	}
	missingID := "99999999-9999-4999-8999-999999999999"
	newID := "22222222-2222-4222-8222-222222222222"

	cases := []struct {
		name    string
		changes []adrdom.Change
		wantErr error
		check   func(error) bool
	}{
		{name: "empty", changes: nil, check: func(err error) bool { return errors.As(err, new(*adrdom.ErrInvalidChangeSet)) }},
		{name: "nil adr", changes: []adrdom.Change{{Operation: adrdom.OpCreate}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "create missing id", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR("", "Title", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "create whitespace title", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "   ", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "create empty slug title", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "!!!", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "create duplicate existing uuid", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(existingID, "Different", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrDuplicateIdentity))
		}},
		{name: "create duplicate existing title", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(newID, " existing decision ", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrDuplicateIdentity))
		}},
		{name: "create duplicate in set", changes: []adrdom.Change{
			{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "New One", "Body")},
			{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "New Two", "Body")},
		}, check: func(err error) bool { return errors.As(err, new(*adrdom.ErrInvalidChangeSet)) }},
		{name: "create duplicate title in set", changes: []adrdom.Change{
			{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "Same Title", "Body")},
			{Operation: adrdom.OpCreate, ADR: coverageADR("33333333-3333-4333-8333-333333333333", "same title", "Body")},
		}, check: func(err error) bool { return errors.As(err, new(*adrdom.ErrDuplicateIdentity)) }},
		{name: "update missing uuid", changes: []adrdom.Change{{Operation: adrdom.OpUpdate, UUID: missingID, ADR: coverageADR(missingID, "Title", "Body")}}, wantErr: adrdom.ErrNotFound},
		{name: "update id immutable", changes: []adrdom.Change{{Operation: adrdom.OpUpdate, UUID: existingID, ADR: coverageADR(newID, "Title", "Body")}}, wantErr: adrdom.ErrIDImmutable},
		{name: "update missing uuid field", changes: []adrdom.Change{{Operation: adrdom.OpUpdate, ADR: coverageADR("", "Title", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "update title empty", changes: []adrdom.Change{{Operation: adrdom.OpUpdate, UUID: existingID, ADR: coverageADR(existingID, "   ", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "update duplicate title in set", changes: []adrdom.Change{
			{Operation: adrdom.OpUpdate, UUID: existingID, ADR: func() *adrdom.ADR {
				a := *existing
				a.Title = "Same"
				return &a
			}()},
			{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "Same", "Body")},
		}, check: func(err error) bool { return errors.As(err, new(*adrdom.ErrDuplicateIdentity)) }},
		{name: "unknown operation", changes: []adrdom.Change{{Operation: "delete", ADR: coverageADR(newID, "Title", "Body")}}, check: func(err error) bool {
			return errors.As(err, new(*adrdom.ErrInvalidChangeSet))
		}},
		{name: "unresolved body link", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: coverageADR(newID, "Link", "See [x](adr://"+missingID+"/x.md).")}}, wantErr: adrdom.ErrUnresolvedBodyLink},
		{name: "unresolved supersededBy", changes: []adrdom.Change{{Operation: adrdom.OpCreate, ADR: func() *adrdom.ADR {
			a := coverageADR(newID, "Supersedes", "Body")
			a.Frontmatter.SupersededBy = "adr://" + missingID + "/gone.md"
			return a
		}()}}, wantErr: adrdom.ErrUnresolvedSupersededBy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := repo.PlanChangeSet(tc.changes)
			if err == nil {
				t.Fatal("PlanChangeSet succeeded, want error")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if tc.check != nil && !tc.check(err) {
				t.Fatalf("error = %v, failed shape check", err)
			}
		})
	}
}

func TestApplyChangeSetGuards(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	const existingID = "11111111-1111-4111-8111-111111111111"
	if _, err := repo.Create(coverageADR(existingID, "Existing Decision", "## Context\n\nBody.\n")); err != nil {
		t.Fatal(err)
	}

	if err := repo.ApplyChangeSet(nil); !errors.As(err, new(*adrdom.ErrInvalidChangeSet)) {
		t.Fatalf("nil plan error = %v", err)
	}
	if err := repo.ApplyChangeSet(&adrdom.ChangeSetPlan{}); !errors.As(err, new(*adrdom.ErrInvalidChangeSet)) {
		t.Fatalf("empty plan error = %v", err)
	}
	if err := repo.ApplyChangeSet(&adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{Operation: adrdom.OpCreate, Path: "../escape.md", ADR: coverageADR("22222222-2222-4222-8222-222222222222", "Escape", "Body")}}}); !errors.As(err, new(*adrdom.ErrInvalidChangeSet)) {
		t.Fatalf("escape path error = %v", err)
	}
	if err := repo.ApplyChangeSet(&adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{Operation: "delete", Path: "x.md"}}}); !errors.As(err, new(*adrdom.ErrInvalidChangeSet)) {
		t.Fatalf("unknown operation error = %v", err)
	}
	duplicateUUID := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{
		UUID: existingID, Operation: adrdom.OpCreate, Path: "different_11111111-1111-4111-8111-111111111111.md",
		ADR: coverageADR(existingID, "Different", "Body"),
	}}}
	if err := repo.ApplyChangeSet(duplicateUUID); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
		t.Fatalf("duplicate uuid error = %v", err)
	}
	duplicateName := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{
		UUID: "22222222-2222-4222-8222-222222222222", Operation: adrdom.OpCreate,
		Path: "existing-decision_11111111-1111-4111-8111-111111111111.md",
		ADR:  coverageADR("22222222-2222-4222-8222-222222222222", "Existing Decision", "Body"),
	}}}
	if err := repo.ApplyChangeSet(duplicateName); !errors.As(err, new(*adrdom.ErrDuplicateIdentity)) {
		t.Fatalf("duplicate filename error = %v", err)
	}
	missingUpdate := &adrdom.ChangeSetPlan{Files: []adrdom.PlannedFile{{
		UUID: "99999999-9999-4999-8999-999999999999", Operation: adrdom.OpUpdate, Path: "missing.md", BaselineETag: "x", ADR: coverageADR("99999999-9999-4999-8999-999999999999", "Missing", "Body"),
	}}}
	if err := repo.ApplyChangeSet(missingUpdate); !errors.Is(err, adrdom.ErrNotFound) {
		t.Fatalf("missing update error = %v, want ErrNotFound", err)
	}
}

func TestReferenceGraphResolvesEdgesAndUnresolvedReferences(t *testing.T) {
	const firstID = "11111111-1111-4111-8111-111111111111"
	const secondID = "22222222-2222-4222-8222-222222222222"
	first := coverageADR(firstID, "First Decision", strings.Join([]string{
		"See [other](adr://" + secondID + "/stale.md#anchor).",
		"Also [relative](second-saved-name_" + secondID + ".md).",
		"[external](https://example.com/x.md)",
		"[mail](mailto:test@example.com)",
		"[attachment](adr://attachment/" + firstID + "/img.png)",
		"[missing](missing_" + "99999999-9999-4999-8999-999999999999.md)",
		"[anchor](#local)",
	}, "\n"))
	first.Frontmatter.SupersededBy = "adr://" + secondID + "/superseded.md"
	second := coverageADR(secondID, "Second Decision", "## Context\n\nBody.\n")
	second.Frontmatter.SupersededBy = "adr://" + "99999999-9999-4999-8999-999999999999" + "/gone.md"

	graph := adrdom.BuildReferenceGraph([]*adrdom.ADR{nil, {Frontmatter: adrdom.Frontmatter{}}, first, second}, map[string]string{
		"second-saved-name_" + secondID + ".md": secondID,
	})
	if got := graph.Outgoing(firstID); len(got) != 3 {
		t.Fatalf("outgoing = %+v, want canonical, filename, and superseded edges", got)
	}
	if got := graph.Incoming(secondID); len(got) != 3 {
		t.Fatalf("incoming = %+v, want three edges", got)
	}
	var sawBody, sawSuperseded bool
	for _, edge := range graph.Outgoing(firstID) {
		switch edge.Kind {
		case adrdom.RefBody:
			sawBody = true
			if edge.Anchor == "anchor" {
				if edge.To != secondID {
					t.Errorf("anchored edge = %+v", edge)
				}
			}
		case adrdom.RefSupersededBy:
			sawSuperseded = true
			if edge.To != secondID {
				t.Errorf("superseded edge = %+v", edge)
			}
		}
	}
	if !sawBody || !sawSuperseded {
		t.Fatalf("edges = %+v, want body and superseded kinds", graph.Outgoing(firstID))
	}
	if len(graph.Unresolved) != 2 {
		t.Fatalf("unresolved = %+v, want body and superseded gaps", graph.Unresolved)
	}

	var nilGraph *adrdom.ReferenceGraph
	if nilGraph.Outgoing(firstID) != nil || nilGraph.Incoming(firstID) != nil {
		t.Fatal("nil graph accessors must return nil")
	}
	// Canonical filenames work without an explicit filename map.
	canonical := adrdom.BuildReferenceGraph([]*adrdom.ADR{first, second}, nil)
	if len(canonical.Outgoing(firstID)) != 3 {
		t.Fatalf("canonical graph outgoing = %+v", canonical.Outgoing(firstID))
	}
}
