package ops

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

func TestResolvingSummariesWritesSidecarsWithFakeProvider(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	root := t.TempDir()
	writeProjectConfig(t, root, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\nai_summary_model: e2e/summary\n")
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nid: 11111111-1111-4111-8111-111111111111\nstatus: accepted\ndate: 2026-01-01\n---\n\n# One\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(adrDir, "one.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewAPIHandler(adrstore.NewFSAdrRepository(adrDir), WithProjectConfig(root), WithSecretStore(secrets.NewMemoryStore()))
	_ = cfg
	summaries, err := (&resolvingAdrSummaries{handler: handler}).Summarize(context.Background())
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("summaries = %+v", summaries)
	}
	entries, err := os.ReadDir(filepath.Join(adrDir, ".summaries"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("sidecars = %v, err = %v", entries, err)
	}
}
