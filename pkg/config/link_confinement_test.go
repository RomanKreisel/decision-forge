package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func linkFileForConfigTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
}

func TestAllowLinkedAdrDirOptIn(t *testing.T) {
	root := t.TempDir()
	shared := t.TempDir()
	if err := os.MkdirAll(filepath.Join(shared, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "templates", "adr-template.md"), []byte("# tpl\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForConfigTest(t, shared, filepath.Join(root, "docs", "adr"))
	writeConfig(t, root, "version: 1\nadr_dir: docs/adr\nallow_linked_adr_dir: true\ntemplates:\n  - name: Default\n    path: templates/adr-template.md\n")

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load with allow_linked_adr_dir: %v", err)
	}
	if !cfg.AllowLinkedAdrDir {
		t.Fatal("AllowLinkedAdrDir = false, want true")
	}
	wantResolved, err := filepath.EvalSymlinks(shared)
	if err != nil {
		t.Fatal(err)
	}
	gotResolved, err := filepath.EvalSymlinks(cfg.AdrDirAbs(root))
	if err != nil {
		t.Fatal(err)
	}
	if gotResolved != wantResolved {
		t.Fatalf("AdrDirAbs = %q (resolved %q), want %q", cfg.AdrDirAbs(root), gotResolved, wantResolved)
	}

	if err := Save(cfg, root); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), "allow_linked_adr_dir: true") {
		t.Fatalf("saved config lost allow_linked_adr_dir:\n%s", saved)
	}
	reloaded, err := Load(root)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.AllowLinkedAdrDir {
		t.Fatal("reloaded AllowLinkedAdrDir = false")
	}
}

func TestAllowLinkedAdrDirStillRejectsNestedLinksAndUnsafeTargets(t *testing.T) {
	t.Run("nested template link", func(t *testing.T) {
		root := t.TempDir()
		shared := t.TempDir()
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "escape.md"), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDirectoryForConfigTest(t, shared, filepath.Join(root, "docs", "adr"))
		linkDirectoryForConfigTest(t, outside, filepath.Join(shared, "templates"))
		writeConfig(t, root, "version: 1\nadr_dir: docs/adr\nallow_linked_adr_dir: true\ntemplates:\n  - name: Default\n    path: templates/adr-template.md\n")
		if _, err := Load(root); err == nil {
			t.Fatal("Load accepted a nested link inside an opted-in linked corpus")
		}
	})

	t.Run("resolves to project root", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDirectoryForConfigTest(t, root, filepath.Join(root, "docs", "adr"))
		writeConfig(t, root, "version: 1\nadr_dir: docs/adr\nallow_linked_adr_dir: true\n")
		if _, err := Load(root); err == nil {
			t.Fatal("Load accepted an adr_dir resolving to the project root")
		}
	})

	t.Run("resolves into state dir", func(t *testing.T) {
		root := t.TempDir()
		state := ConfigDir(root)
		if err := os.MkdirAll(filepath.Join(state, "shared"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDirectoryForConfigTest(t, filepath.Join(state, "shared"), filepath.Join(root, "docs", "adr"))
		writeConfig(t, root, "version: 1\nadr_dir: docs/adr\nallow_linked_adr_dir: true\n")
		if _, err := Load(root); err == nil {
			t.Fatal("Load accepted an adr_dir resolving inside .decision-forge")
		}
	})
}

func TestStateRootLinksFailClosed(t *testing.T) {
	t.Run("linked state directory", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "config.yml"), []byte("version: 1\nadr_dir: docs/adr\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		linkDirectoryForConfigTest(t, outside, ConfigDir(root))
		if _, err := Load(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Load err = %v, want ErrUnsafePath", err)
		}
		if err := Save((&Config{Version: 1, AdrDir: "docs/adr"}), root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Save err = %v, want ErrUnsafePath", err)
		}
		if err := WriteDefaultConfig(root, "docs/adr"); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("WriteDefaultConfig err = %v, want ErrUnsafePath", err)
		}
		if _, err := EnsureProjectID(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("EnsureProjectID err = %v, want ErrUnsafePath", err)
		}
		if err := EnsureAISettings(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("EnsureAISettings err = %v, want ErrUnsafePath", err)
		}
		if err := SaveAISettings(&AISettings{Version: 1}, root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("SaveAISettings err = %v, want ErrUnsafePath", err)
		}
		entries, err := os.ReadDir(outside)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yml" {
			t.Fatalf("failed writes modified the linked outside directory: %v", entries)
		}
	})

	t.Run("linked config file", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(ConfigDir(root), 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "config.yml")
		if err := os.WriteFile(outside, []byte("version: 1\nadr_dir: docs/adr\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		linkFileForConfigTest(t, outside, ConfigPath(root))
		if _, err := Load(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Load err = %v, want ErrUnsafePath", err)
		}
	})

	t.Run("linked personal ai-settings file", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(ConfigDir(root), 0o755); err != nil {
			t.Fatal(err)
		}
		projectID := "11111111-1111-4111-8111-111111111111"
		if err := os.WriteFile(ConfigPath(root), []byte("version: 1\nadr_dir: docs/adr\nproject_id: "+projectID+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		aiPath, err := AISettingsPath(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(aiPath), 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "ai-settings.yml")
		if err := os.WriteFile(outside, []byte("version: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		linkFileForConfigTest(t, outside, aiPath)
		if _, err := Load(root); !errors.Is(err, fsutil.ErrUnsafePath) {
			t.Fatalf("Load err = %v, want ErrUnsafePath", err)
		}
	})
}

func TestLoadFromDirWithRootFailsClosedOnLinkedStateDirectory(t *testing.T) {
	parent := t.TempDir()
	if err := os.MkdirAll(filepath.Join(parent, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, parent, "version: 1\nadr_dir: docs/adr\n")
	child := filepath.Join(parent, "nested")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForConfigTest(t, t.TempDir(), filepath.Join(child, ".decision-forge"))
	if _, _, err := LoadFromDirWithRoot(child); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("LoadFromDirWithRoot err = %v, want ErrUnsafePath instead of walking to parent", err)
	}
}
