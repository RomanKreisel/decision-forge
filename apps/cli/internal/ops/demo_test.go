package ops

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/demopacks"
)

func countMarkdown(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == demoReadmeName {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".md") {
			count++
		}
	}
	return count
}

func TestRunInit_DemoListWritesNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, stdout, _ := fakeEnv(t, root)

	if err := RunInit(env, InitOptions{ProjectRoot: root, Demo: "list"}); err != nil {
		t.Fatalf("RunInit: %v", err)
	}
	if config.Exists(root) {
		t.Error("--demo=list created a project")
	}
	for _, want := range []string{"recipe-box", "expenses", "livescores", "marketplace", "none", "ADRS"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestRunInit_DemoUnknownPack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, _, _ := fakeEnv(t, root)

	err := RunInit(env, InitOptions{ProjectRoot: root, Demo: "php"})
	if err == nil {
		t.Fatal("expected an error for an unknown pack")
	}
	for _, want := range []string{"unknown demo pack", "recipe-box", "--demo=list"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
	if config.Exists(root) {
		t.Error("unknown pack created a project")
	}
}

func TestRunInit_DemoSeedsPack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, stdout, _ := fakeEnv(t, root)

	pack, err := demopacks.Get("recipe-box")
	if err != nil {
		t.Fatalf("get pack: %v", err)
	}
	if err := RunInit(env, InitOptions{ProjectRoot: root, Demo: pack.ID}); err != nil {
		t.Fatalf("RunInit: %v", err)
	}

	adrDir := filepath.Join(root, "docs", "adr")
	if got := countMarkdown(t, adrDir); got != pack.ADRCount {
		t.Errorf("seeded %d ADRs, want %d", got, pack.ADRCount)
	}
	for _, want := range []string{"Initialized DecisionForge project", "Demo pack:", "ADRs", "fictional", "Next: dfcli web"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output missing %q:\n%s", want, stdout.String())
		}
	}
	readme, err := os.ReadFile(filepath.Join(adrDir, demoReadmeName))
	if err != nil || !strings.Contains(string(readme), "Do not treat these ADRs as real architecture decisions") {
		t.Errorf("demo README = %q, error = %v", readme, err)
	}
	if _, err := os.Stat(filepath.Join(config.ConfigDir(root), "local", demoStagingDir)); !os.IsNotExist(err) {
		t.Errorf("staging directory was not removed (stat err = %v)", err)
	}
}

func TestRunInit_DemoUsesCustomAdrDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, _, _ := fakeEnv(t, root)

	if err := RunInit(env, InitOptions{ProjectRoot: root, AdrDir: "custom/decisions", Demo: "expenses"}); err != nil {
		t.Fatalf("RunInit: %v", err)
	}
	if got := countMarkdown(t, filepath.Join(root, "custom", "decisions")); got != 18 {
		t.Errorf("seeded %d ADRs into custom/decisions, want 18", got)
	}
}

func TestRunInit_DemoRefusesNonEmptyAdrDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, _, _ := fakeEnv(t, root)

	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(adrDir, "keep.md"), []byte("# Existing\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	err := RunInit(env, InitOptions{ProjectRoot: root, Demo: "recipe-box"})
	if err == nil || !strings.Contains(err.Error(), "already contains ADRs") {
		t.Fatalf("error = %v, want a non-empty directory refusal", err)
	}
	if config.Exists(root) {
		t.Error("refused seeding still wrote a project config")
	}
	if got := countMarkdown(t, adrDir); got != 1 {
		t.Errorf("ADR directory has %d files, want the original one only", got)
	}
}

func TestRunInit_DemoRefusesInitializedProject(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, _, _ := fakeEnv(t, root)

	if err := RunInit(env, InitOptions{ProjectRoot: root}); err != nil {
		t.Fatalf("first init: %v", err)
	}
	err := RunInit(env, InitOptions{ProjectRoot: root, Demo: "recipe-box"})
	if err == nil || !strings.Contains(err.Error(), "project already initialized") {
		t.Fatalf("error = %v, want an already-initialized refusal", err)
	}
}

func TestSeedDemoPackRollsBack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	pack, err := demopacks.Get("livescores")
	if err != nil {
		t.Fatalf("get pack: %v", err)
	}
	files, err := pack.Files()
	if err != nil || len(files) == 0 {
		t.Fatalf("files: %v", err)
	}
	// A directory with the first ADR's name makes the rename fail.
	if err := os.Mkdir(filepath.Join(adrDir, files[0].Name), 0o755); err != nil {
		t.Fatalf("mkdir collision: %v", err)
	}

	if err := seedDemoPack(root, adrDir, pack, io.Discard); err == nil {
		t.Fatal("expected seeding to fail")
	}
	if got := countMarkdown(t, adrDir); got != 0 {
		t.Errorf("rollback left %d ADR files behind", got)
	}
	if _, err := os.Stat(filepath.Join(config.ConfigDir(root), "local", demoStagingDir)); !os.IsNotExist(err) {
		t.Errorf("staging directory was not removed (stat err = %v)", err)
	}
}

func TestEnsureEmptyADRDirIgnoresSubdirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "templates"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := ensureEmptyADRDir(dir); err != nil {
		t.Fatalf("ensureEmptyADRDir: %v", err)
	}
}
