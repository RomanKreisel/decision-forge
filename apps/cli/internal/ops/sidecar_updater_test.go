package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

func TestSidecarUpdaterCreatesOnlyMissingOrOutdatedSidecars(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	root := t.TempDir()
	writeProjectConfig(t, root, `version: 1
adr_dir: docs/adr
sidecar_auto_update: true
ai_enabled: true
ai_provider: fake
ai_summary_model: e2e/summary
ai_embedding_model: test/embed
`)
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, title := range []string{"First", "Second"} {
		id := []string{"11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"}[i]
		content := "---\nid: " + id + "\nstatus: accepted\ndate: 2026-01-01\n---\n\n# " + title + "\n\nBody.\n"
		if err := os.WriteFile(filepath.Join(adrDir, strings.ToLower(title)+"_"+id+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	handler := NewAPIHandler(adrstore.NewFSAdrRepository(adrDir), WithProjectConfig(root), WithSecretStore(secrets.NewMemoryStore()))
	updater := &sidecarUpdater{handler: handler}
	if err := updater.update(context.Background()); err != nil {
		t.Fatalf("first update: %v", err)
	}
	summaries := countJSONFiles(t, filepath.Join(adrDir, ".summaries"))
	embeddings := countJSONFiles(t, filepath.Join(adrDir, ".embeddings"))
	if summaries != 2 || embeddings != 2 {
		t.Fatalf("sidecars = %d summaries, %d embeddings, want 2 each", summaries, embeddings)
	}

	removeFirstJSON(t, filepath.Join(adrDir, ".summaries"))
	removeFirstJSON(t, filepath.Join(adrDir, ".embeddings"))
	if err := updater.update(context.Background()); err != nil {
		t.Fatalf("second update: %v", err)
	}
	if got := countJSONFiles(t, filepath.Join(adrDir, ".summaries")); got != 2 {
		t.Fatalf("summaries after update = %d, want 2", got)
	}
	if got := countJSONFiles(t, filepath.Join(adrDir, ".embeddings")); got != 2 {
		t.Fatalf("embeddings after update = %d, want 2", got)
	}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	cfg.SidecarAutoUpdate = &off
	if err := config.Save(cfg, root); err != nil {
		t.Fatal(err)
	}
	removeFirstJSON(t, filepath.Join(adrDir, ".summaries"))
	if err := updater.update(context.Background()); err != nil {
		t.Fatalf("disabled update: %v", err)
	}
	if got := countJSONFiles(t, filepath.Join(adrDir, ".summaries")); got != 1 {
		t.Fatalf("summaries with auto-update off = %d, want 1", got)
	}
}

func countJSONFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			count++
		}
	}
	return count
}

func removeFirstJSON(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			t.Fatalf("remove %s: %v", entry.Name(), err)
		}
		return
	}
	t.Fatalf("no JSON file in %s", dir)
}
