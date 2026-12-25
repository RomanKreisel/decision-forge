package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
)

func writeLabeledADR(t *testing.T, dir, filename, id, title, status, labels, body string) {
	t.Helper()
	content := "---\nid: " + id + "\nstatus: " + status + "\ndate: 2026-01-01\nlabels:\n" + labels + "decision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# " + title + "\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSemanticSearchUsesIndexMetadataForLabelsAndReferences(t *testing.T) {
	root, adrDir := setupProject(t)
	writeLabeledADR(t, adrDir, "alpha-storage_"+fallbackAlpha+".md", fallbackAlpha, "Alpha storage decision", "accepted", "  - Data\n  - Performance\n", "Alpha body uses SQLite.")
	writeLabeledADR(t, adrDir, "beta-storage_"+fallbackBeta+".md", fallbackBeta, "Beta storage decision", "accepted", "  - Data\n", "Beta body uses SQLite too.")
	writeLabeledADR(t, adrDir, "gamma-logging_"+fallbackGamma+".md", fallbackGamma, "Gamma logging decision", "accepted", "  - Technology\n", "Gamma body uses structured logs.")
	writeLabeledADR(t, adrDir, "delta-proposed_"+fallbackDelta+".md", fallbackDelta, "Delta proposed decision", "proposed", "  - Data\n", "Delta body is not eligible.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank-prompt\nai_search_answer_prompt: answer-prompt\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	prov := &fallbackTestProvider{selectionJSON: fallbackSelectionJSON(), answer: "Use Gamma logging decision."}
	rt := &aiRuntime{Provider: prov, Embedder: prov, Config: cfg}

	result, err := runSemanticSearch(context.Background(), root, cfg, rt, "Which logging decision should we use?", []string{"accepted"}, semanticSearchOptions{})
	if err != nil {
		t.Fatalf("semantic search: %v", err)
	}
	if len(result.Hits) != 3 {
		t.Fatalf("hits = %d, want all three accepted candidates (ranked + omitted cosine tail)", len(result.Hits))
	}
	byID := map[string]struct {
		reference string
		labels    []string
	}{}
	for _, hit := range result.Hits {
		if hit.ID == fallbackGamma || hit.ID == fallbackAlpha {
			byID[hit.ID] = struct {
				reference string
				labels    []string
			}{reference: hit.Reference, labels: result.Labels[hit.ID]}
		}
	}
	gamma := byID[fallbackGamma]
	if gamma.reference != "adr://"+fallbackGamma+"/gamma-logging.md" {
		t.Errorf("Gamma reference = %q, want canonical adr:// reference from metadata", gamma.reference)
	}
	if len(gamma.labels) != 1 || gamma.labels[0] != "Technology" {
		t.Errorf("Gamma labels = %v, want [Technology]", gamma.labels)
	}
	alpha := byID[fallbackAlpha]
	if alpha.reference != "adr://"+fallbackAlpha+"/alpha-storage.md" {
		t.Errorf("Alpha reference = %q, want canonical adr:// reference from metadata", alpha.reference)
	}
	if len(alpha.labels) != 2 || alpha.labels[0] != "Data" || alpha.labels[1] != "Performance" {
		t.Errorf("Alpha labels = %v, want [Data Performance]", alpha.labels)
	}
	if !strings.Contains(result.Answer, "Gamma") {
		t.Errorf("answer = %q, want answer retained", result.Answer)
	}
}
