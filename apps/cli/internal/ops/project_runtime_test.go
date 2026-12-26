package ops

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
)

type recordingWatcherDirs struct{ last []string }

func (r *recordingWatcherDirs) SetDirs(dirs []string) { r.last = append([]string(nil), dirs...) }

func TestProjectRuntimeReusesRepoUntilConfigChanges(t *testing.T) {
	root, orgDir := setupProject(t)
	handler := NewAPIHandler(adrstore.NewFSAdrRepository(orgDir), WithProjectConfig(root))

	repo1, err := handler.projectRepo()
	if err != nil {
		t.Fatalf("projectRepo: %v", err)
	}
	repo2, err := handler.projectRepo()
	if err != nil {
		t.Fatalf("projectRepo second call: %v", err)
	}
	if repo1 != repo2 {
		t.Fatal("expected the cached runtime repository to be reused while config is unchanged")
	}

	other := filepath.Join(root, "other-adr")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatalf("mkdir other adr dir: %v", err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	cfg.AdrDir = "other-adr"
	if err := config.Save(cfg, root); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	repo3, err := handler.projectRepo()
	if err != nil {
		t.Fatalf("projectRepo after config change: %v", err)
	}
	if repo3 == repo1 {
		t.Fatal("expected a new repository after adr_dir changed")
	}
	if got := filepath.Clean(repo3.Dir()); got != filepath.Clean(other) {
		t.Fatalf("repo dir = %q, want %q", got, other)
	}
}

func TestApplyRuntimeConfigChangeInvalidatesChatAndUpdatesWatcher(t *testing.T) {
	root, _ := setupProject(t)
	handler := NewAPIHandler(adrstore.NewFSAdrRepository(filepath.Join(root, "docs", "adr")), WithProjectConfig(root))
	watcher := &recordingWatcherDirs{}
	handler.setWatcherDirs(watcher)
	handler.chat = &chatWiring{}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	handler.applyRuntimeConfigChange(cfg)

	if handler.chat != nil {
		t.Fatal("expected chat wiring to be invalidated after config change")
	}
	if len(watcher.last) == 0 || !reflect.DeepEqual(watcher.last[0], cfg.AdrDirAbs(root)) {
		t.Fatalf("watcher dirs = %v, want first dir %q", watcher.last, cfg.AdrDirAbs(root))
	}
}

func TestChatServiceAndRunGuardSurviveConfigSave(t *testing.T) {
	root, _ := setupProject(t)
	handler := NewAPIHandler(adrstore.NewFSAdrRepository(filepath.Join(root, "docs", "adr")), WithProjectConfig(root))
	first, err := handler.chatService()
	if err != nil {
		t.Fatalf("first chatService: %v", err)
	}

	other := filepath.Join(root, "other-adr")
	if err := os.MkdirAll(other, 0o775); err != nil {
		t.Fatalf("mkdir other adr dir: %v", err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	cfg.AdrDir = "other-adr"
	if err := config.Save(cfg, root); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	handler.applyRuntimeConfigChange(cfg)

	second, err := handler.chatService()
	if err != nil {
		t.Fatalf("second chatService: %v", err)
	}
	if second.service != first.service {
		t.Fatal("config change replaced the chat service and its single-run guard")
	}
	if second.repo == first.repo {
		t.Fatal("expected the derived repository wiring to be rebuilt after adr_dir changed")
	}
	if !handler.chatRecovered {
		t.Fatal("startup recovery flag was not retained across the config change")
	}
}
