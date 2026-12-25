package app_test

import (
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/app"
)

const (
	idTarget  = "11111111-1111-4111-8111-111111111111"
	idDraft   = "22222222-2222-4222-8222-222222222222"
	idUnknown = "99999999-9999-4999-8999-999999999999"
)

func testADR(id, title, body string) *adr.ADR {
	return &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:             id,
			Status:         "proposed",
			Date:           "2026-01-01",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: title,
		Body:  body,
	}
}

func newRepo(t *testing.T, adrs ...*adr.ADR) *adrstore.FSAdrRepository {
	t.Helper()
	repo := adrstore.NewFSAdrRepository(t.TempDir())
	for _, a := range adrs {
		if _, err := repo.Create(a); err != nil {
			t.Fatalf("create %s: %v", a.Title, err)
		}
	}
	return repo
}

func findingByCode(findings []adr.Finding, code string) *adr.Finding {
	for i := range findings {
		if findings[i].Code == code {
			return &findings[i]
		}
	}
	return nil
}

func TestRelativizeDraftResolvesCorpusSelfAndAttachmentRefs(t *testing.T) {
	repo := newRepo(t, testADR(idTarget, "Target Decision", "## Context\n\nTarget.\n"))
	draft := testADR(idDraft, "New Decision",
		"See [target](adr://"+idTarget+"/target-decision.md), [self](adr://"+idDraft+"/new-decision.md), and ![pic](adr://attachment/"+idDraft+"/pic.png).\n")
	draft.Frontmatter.Status = "superseded"
	draft.Frontmatter.SupersededBy = "adr://" + idTarget + "/target-decision.md"

	if err := app.RelativizeDraft(repo, bodylinks.Adapter{}, draft); err != nil {
		t.Fatalf("RelativizeDraft: %v", err)
	}
	wantTarget := "target-decision_" + idTarget + ".md"
	wantSelf := "new-decision_" + idDraft + ".md"
	wantAttachment := "attachments/" + idDraft + "/pic.png"
	for _, want := range []string{"](" + wantTarget + ")", "](" + wantSelf + ")", "](" + wantAttachment + ")"} {
		if !strings.Contains(draft.Body, want) {
			t.Errorf("body = %q, want %q", draft.Body, want)
		}
	}
	if draft.Frontmatter.SupersededBy != wantTarget {
		t.Errorf("supersededBy = %q, want %q", draft.Frontmatter.SupersededBy, wantTarget)
	}
}

func TestRelativizeDraftUsesOtherDraftsInTheSet(t *testing.T) {
	repo := newRepo(t)
	draft := testADR(idDraft, "Draft Decision", "See [target](adr://"+idTarget+"/target-decision.md).\n")
	other := testADR(idTarget, "Target Decision", "## Context\n\nTarget.\n")

	if err := app.RelativizeDraft(repo, bodylinks.Adapter{}, draft, other); err != nil {
		t.Fatalf("RelativizeDraft: %v", err)
	}
	want := "target-decision_" + idTarget + ".md"
	if !strings.Contains(draft.Body, "]("+want+")") {
		t.Errorf("body = %q, want link to %q", draft.Body, want)
	}
}

func TestRelativizeDraftLeavesUnresolvedRefsForLint(t *testing.T) {
	repo := newRepo(t)
	draft := testADR(idDraft, "Draft Decision", "See [gone](adr://"+idUnknown+"/gone.md).\n")

	if err := app.RelativizeDraft(repo, bodylinks.Adapter{}, draft); err != nil {
		t.Fatalf("RelativizeDraft must not fail on an unresolved link: %v", err)
	}
	if !strings.Contains(draft.Body, "adr://"+idUnknown+"/gone.md") {
		t.Fatalf("unresolved link = %q, want it left for lint", draft.Body)
	}
	findings, err := app.LintDraft(repo, draft, false, adr.AttachmentInventory{}, []string{"Security"})
	if err != nil {
		t.Fatalf("LintDraft: %v", err)
	}
	if f := findingByCode(findings, "referenceTargetNotFound"); f == nil || !app.IsBlockingFinding(*f) {
		t.Fatalf("findings = %+v, want a blocking referenceTargetNotFound finding", findings)
	}
}

func TestLintDraftsSeesOtherDraftsInTheSet(t *testing.T) {
	repo := newRepo(t)
	first := testADR(idDraft, "First New", "See [second](adr://"+idTarget+"/second-new.md).\n")
	second := testADR(idTarget, "Second New", "## Context\n\nSecond.\n")

	alone, err := app.LintDraft(repo, first, false, adr.AttachmentInventory{}, []string{"Security"})
	if err != nil {
		t.Fatalf("LintDraft alone: %v", err)
	}
	if findingByCode(alone, "referenceTargetNotFound") == nil {
		t.Fatalf("findings = %+v, want referenceTargetNotFound when the target is not on disk", alone)
	}

	results, err := app.LintDrafts(repo, []app.Draft{{ADR: first}, {ADR: second}}, adr.AttachmentInventory{}, []string{"Security"})
	if err != nil {
		t.Fatalf("LintDrafts: %v", err)
	}
	if findingByCode(results[0], "referenceTargetNotFound") != nil {
		t.Fatalf("findings = %+v, want the in-flight target to resolve", results[0])
	}
}

func TestLintDraftAppliesAttachmentsLabelsAndFilenameFindings(t *testing.T) {
	repo := newRepo(t, testADR(idTarget, "Target Decision", "## Context\n\nTarget.\n"))
	draft := testADR(idTarget, "Renamed Decision", "## Context\n\nSee [att](attachments/"+idTarget+"/missing.png).\n")
	draft.Frontmatter.Labels = []string{"Bogus"}

	inventory := adr.AttachmentInventory{Owners: map[string]map[string]bool{}}
	findings, err := app.LintDraft(repo, draft, true, inventory, []string{"Security"})
	if err != nil {
		t.Fatalf("LintDraft: %v", err)
	}

	unknownLabel := findingByCode(findings, "unknownLabel")
	if unknownLabel == nil || !app.IsBlockingFinding(*unknownLabel) {
		t.Fatalf("findings = %+v, want a blocking unknownLabel finding", findings)
	}
	missingAttachment := findingByCode(findings, "attachmentTargetNotFound")
	if missingAttachment == nil || !app.IsBlockingFinding(*missingAttachment) {
		t.Fatalf("findings = %+v, want a blocking attachmentTargetNotFound finding", findings)
	}
	filename := findingByCode(findings, "filenameTitleMismatch")
	if filename == nil || app.IsBlockingFinding(*filename) {
		t.Fatalf("findings = %+v, want a non-blocking filenameTitleMismatch finding", findings)
	}
	if !app.HasBlockingError(findings) {
		t.Fatal("HasBlockingError = false, want true")
	}
	if blocking := app.BlockingErrors(findings); len(blocking) != 2 {
		t.Fatalf("BlockingErrors = %+v, want the label and attachment errors", blocking)
	}
}

func TestFilenameFindingsDoNotBlockWrites(t *testing.T) {
	repo := newRepo(t, testADR(idTarget, "Target Decision", "## Context\n\nTarget.\n"))
	renamed := testADR(idTarget, "Renamed Decision", "## Context\n\nTarget.\n")

	findings, err := app.LintDraft(repo, renamed, true, adr.AttachmentInventory{}, []string{"Security"})
	if err != nil {
		t.Fatalf("LintDraft: %v", err)
	}
	if findingByCode(findings, "filenameTitleMismatch") == nil {
		t.Fatalf("findings = %+v, want filenameTitleMismatch", findings)
	}
	if app.HasBlockingError(findings) {
		t.Fatalf("HasBlockingError = true for findings %+v, want filename findings non-blocking", findings)
	}
}

func TestFindingPolicyDuplicateConflict(t *testing.T) {
	duplicate := []adr.Finding{{Severity: adr.SeverityError, Code: "duplicateTitle", Field: "title", Message: "duplicate"}}
	warning := []adr.Finding{{Severity: adr.SeverityWarning, Code: "bodyLinkTargetNotFound", Field: "body", Message: "warning"}}
	corpusAttachment := []adr.Finding{{Severity: adr.SeverityError, Code: "attachmentUnreferenced", Field: "attachment", Message: "unreferenced"}}

	if !app.IsDuplicateConflict(duplicate) {
		t.Fatal("IsDuplicateConflict = false for duplicateTitle")
	}
	if app.IsDuplicateConflict(warning) {
		t.Fatal("IsDuplicateConflict = true for a warning")
	}
	if app.HasBlockingError(warning) {
		t.Fatal("HasBlockingError = true for a warning")
	}
	if app.HasBlockingError(corpusAttachment) {
		t.Fatal("HasBlockingError = true for a corpus-level attachment finding")
	}
}

func TestDraftsFromChangeSetMarksUpdateAndCreate(t *testing.T) {
	updated := testADR(idTarget, "Updated", "## Context\n\nUpdated.\n")
	created := testADR(idDraft, "Created", "## Context\n\nCreated.\n")
	plan := &adr.ChangeSetPlan{
		Resulting: []*adr.ADR{updated, created},
		Files: []adr.PlannedFile{
			{UUID: idTarget, Operation: adr.OpUpdate},
			{UUID: idDraft, Operation: adr.OpCreate},
		},
	}
	drafts := app.DraftsFromChangeSet(plan)
	if len(drafts) != 2 {
		t.Fatalf("drafts = %+v, want two", drafts)
	}
	if !drafts[0].Replace {
		t.Error("update draft Replace = false, want true")
	}
	if drafts[1].Replace {
		t.Error("create draft Replace = true, want false")
	}
}
