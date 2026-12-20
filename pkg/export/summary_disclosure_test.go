package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func generateWithSummaries(t *testing.T, mode SummaryMode, summary string) (string, Input, Options) {
	t.Helper()
	input, opts := fixtureInput(t)
	opts.Summaries = mode
	if summary != "" {
		input.Summaries = map[string]Summary{
			"11111111-1111-4111-8111-111111111111": {Text: summary},
		}
		input.SummaryModel = "test-model"
	}
	out := t.TempDir()
	sink, err := NewDirSink(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(t.Context(), input, opts, sink); err != nil {
		t.Fatal(err)
	}
	if err := sink.Commit(); err != nil {
		t.Fatal(err)
	}
	return out, input, opts
}

func TestSummaryOffSuppressesProvidedSummariesEverywhere(t *testing.T) {
	out, _, _ := generateWithSummaries(t, SummaryOff, "UNIQUE-OFF-SUMMARY")
	for _, rel := range []string{"index.html", "index.json", "assets/search-index.js", "adr/11111111-1111-4111-8111-111111111111.html"} {
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if strings.Contains(string(data), "UNIQUE-OFF-SUMMARY") {
			t.Errorf("SummaryOff leaked supplied summary into %s", rel)
		}
	}
}

func TestAISummaryIsLabelledInSiteAndMachineOutputs(t *testing.T) {
	out, _, _ := generateWithSummaries(t, SummaryAuto, "UNIQUE-AI-SUMMARY")
	indexHTML, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(indexHTML), "UNIQUE-AI-SUMMARY") || !strings.Contains(string(indexHTML), "AI-generated") {
		t.Fatalf("index card summary lacks AI label: %s", indexHTML)
	}
	indexJSON, err := os.ReadFile(filepath.Join(out, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(indexJSON), `"summaryIsAIGenerated": true`) || !strings.Contains(string(indexJSON), `"summaryLabel": "AI-generated"`) {
		t.Fatalf("index.json summary lacks AI label: %s", indexJSON)
	}
	searchIndex, err := os.ReadFile(filepath.Join(out, "assets", "search-index.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(searchIndex), `"xa":true`) || !strings.Contains(string(searchIndex), `"xl":"AI-generated"`) {
		t.Fatalf("search index summary lacks AI label: %s", searchIndex)
	}
	page, err := os.ReadFile(filepath.Join(out, "adr", "11111111-1111-4111-8111-111111111111.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), `<meta name="description" content="UNIQUE-AI-SUMMARY`) {
		t.Fatal("meta description used unlabelled AI summary")
	}
}

func TestSourceErrorDetailOmitsAbsolutePath(t *testing.T) {
	_, err := os.ReadFile(filepath.Join(t.TempDir(), "missing-unique-file.md"))
	if err == nil {
		t.Fatal("expected read error")
	}
	detail := sourceErrorDetail(err)
	if strings.Contains(detail, "missing-unique-file.md") {
		t.Fatalf("source error detail leaked a path: %q", detail)
	}
}
