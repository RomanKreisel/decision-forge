package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	fixSelfTargetID = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	fixSelfSourceID = "8a0de2ea-df9c-42b1-9d8f-a018989b425f"
)

func TestClassifyFix_HttpAdrURLIsBodyLink(t *testing.T) {
	fixable, kind := adrdom.ClassifyFix(0, adrdom.Finding{Code: "bodyLinkUsesHttpAdrUrl", Field: "body"})
	if !fixable || kind != adrdom.FixBodyLink {
		t.Fatalf("ClassifyFix() = %v, %q; want true, %q", fixable, kind, adrdom.FixBodyLink)
	}
}

func TestFixCorpus_RewritesHttpSelfReference(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	sourcePath := filepath.Join(dir, "angular-with-signals-for-frontend_"+fixSelfSourceID+".md")
	targetFilename := "go-for-backend-and-cli_" + fixSelfTargetID + ".md"

	data, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	foreign := "https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign"
	attachment := "https://adr.example.com/adr/attachments/diagram_" + fixSelfTargetID + ".png"
	ambiguous := "https://example.com/compare?left=" + fixSelfSourceID + "&right=" + fixSelfTargetID
	body := "See [target](http://127.0.0.1:59792/adrs/" + fixSelfTargetID + "_go-for-backend-and-cli#decision).\n\n" +
		"[foreign](" + foreign + ")\n\n" +
		"![diagram](" + attachment + ")\n\n" +
		"[compare](" + ambiguous + ")\n"
	updated := strings.Replace(string(data), "## Context", body+"## Context", 1)
	if err := os.WriteFile(sourcePath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := repo.FixCorpus(adrdom.FixOptions{})
	if err != nil {
		t.Fatalf("FixCorpus: %v", err)
	}
	if !slices.Contains(report.ReferencesRewritten, filepath.Base(sourcePath)) {
		t.Fatalf("ReferencesRewritten = %+v, want %s", report.ReferencesRewritten, filepath.Base(sourcePath))
	}

	rewritten, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(rewritten)
	if !strings.Contains(got, "[target]("+targetFilename+"#decision)") {
		t.Errorf("self URL was not rewritten:\n%s", got)
	}
	if !strings.Contains(got, foreign) {
		t.Errorf("foreign URL must stay unchanged:\n%s", got)
	}
	if !strings.Contains(got, attachment) {
		t.Errorf("attachment URL must stay unchanged:\n%s", got)
	}
	if !strings.Contains(got, ambiguous) {
		t.Errorf("multi-UUID URL must stay unchanged:\n%s", got)
	}

	// The fixer is idempotent: a second pass changes nothing.
	second, err := repo.FixCorpus(adrdom.FixOptions{})
	if err != nil {
		t.Fatalf("second FixCorpus: %v", err)
	}
	if !second.Empty() {
		t.Fatalf("fixer must be idempotent, got %+v", second)
	}
}

func TestFixCorpus_RewritesCanonicalAdrLinkWithFragment(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	sourcePath := filepath.Join(dir, "angular-with-signals-for-frontend_"+fixSelfSourceID+".md")
	targetFilename := "go-for-backend-and-cli_" + fixSelfTargetID + ".md"

	data, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	link := "See [target](adr://" + fixSelfTargetID + "/go-for-backend-and-cli.md#decision).\n"
	updated := strings.Replace(string(data), "## Context", link+"\n## Context", 1)
	if err := os.WriteFile(sourcePath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := repo.FixCorpus(adrdom.FixOptions{})
	if err != nil {
		t.Fatalf("FixCorpus: %v", err)
	}
	if !slices.Contains(report.ReferencesRewritten, filepath.Base(sourcePath)) {
		t.Fatalf("ReferencesRewritten = %+v, want %s", report.ReferencesRewritten, filepath.Base(sourcePath))
	}
	rewritten, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(rewritten)
	if !strings.Contains(got, "[target]("+targetFilename+"#decision)") {
		t.Errorf("canonical adr link with fragment was not rewritten:\n%s", got)
	}
	if strings.Contains(got, "adr://"+fixSelfTargetID) {
		t.Errorf("canonical adr link remains after fix:\n%s", got)
	}
}
